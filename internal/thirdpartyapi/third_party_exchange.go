// Package thirdpartyapi provides the protected HTTP boundary for third-party data exchange.
package thirdpartyapi

import (
	"bytes"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

const (
	thirdPartyExchangeModule       = "THIRD_PARTY_EXCHANGE"
	thirdPartyExchangeAction       = "EXECUTE"
	thirdPartyExchangeMaxBodyBytes = 256 << 10
)

var (
	thirdPartyPartnerCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)
	thirdPartyCodePattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)
	thirdPartyIdempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{15,127}$`)
	thirdPartyCredentialKeys     = map[string]struct{}{
		"authorization": {}, "token": {}, "accesstoken": {}, "refreshtoken": {},
		"clientsecret": {}, "password": {},
	}
	errThirdPartyUnsupportedMediaType = errors.New("third-party exchange requires application/json")
	errThirdPartyPayloadTooLarge      = errors.New("third-party exchange payload too large")
)

type thirdPartyExchangeCommand struct {
	PartnerCode string                        `json:"partnerCode"`
	Subject     integration.ThirdPartySubject `json:"subject"`
	Grant       integration.ThirdPartyGrant   `json:"grant"`
	Operation   string                        `json:"operation"`
	Payload     json.RawMessage               `json:"payload"`
}

func (s *Server) registerThirdPartyExchangeRoutes(project chi.Router) {
	project.Handle("/third-party-exchanges", http.HandlerFunc(s.apiProjectThirdPartyExchange))
}

func (s *Server) apiProjectThirdPartyExchange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if r.URL.RawQuery != "" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "交换接口不接受 URL 查询参数")
		return
	}
	token, ok := protectedExchangeAccessToken(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	user, ok := s.currentUserFromToken(r.Context(), token)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !canExecuteThirdPartyExchange(user, projectID) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该项目的第三方信息交换权限", "msg": "没有该项目的第三方信息交换权限",
			"errorCode": "PERMISSION_DENIED", "permission": authz.BusinessCode(projectID, thirdPartyExchangeModule, thirdPartyExchangeAction),
		})
		return
	}
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if !thirdPartyIdempotencyPattern.MatchString(idempotencyKey) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Idempotency-Key 必须为 16 到 128 位安全字符")
		return
	}
	command, err := decodeThirdPartyExchangeCommand(r)
	if err != nil {
		s.writeThirdPartyExchangeDecodeError(w, err)
		return
	}
	requestID := logging.RequestID(r.Context())
	result, err := s.client.AuthorizeAndExchange(r.Context(), integration.ThirdPartyExchangeRequest{
		ProjectID: projectID, PartnerCode: command.PartnerCode, Subject: command.Subject,
		Grant: command.Grant, Operation: command.Operation, Payload: command.Payload,
		IdempotencyKey: idempotencyKey, RequestID: requestID, ActorUserID: user.ID,
		ActorUsername: user.Username, ActorEmployee: user.EmployeeNo,
	})
	if err != nil {
		s.requestLogger(r).Warn("third-party exchange failed",
			zap.Int64("project_id", projectID), zap.String("partner_code", command.PartnerCode),
			zap.String("operation", command.Operation),
			zap.String("error_code", integration.PublicErrorCode(err)),
		)
		apihelper.WriteExternalError(w, err)
		return
	}
	if err := validateThirdPartyExchangeResult(command, result); err != nil {
		s.requestLogger(r).Error("third-party adapter returned unsafe result",
			zap.Int64("project_id", projectID), zap.String("partner_code", command.PartnerCode),
			zap.String("operation", command.Operation), zap.Error(err),
		)
		s.writeAPIError(w, http.StatusBadGateway, string(integration.ErrorUpstream), "第三方返回了无效结果")
		return
	}
	s.requestLogger(r).Info("third-party exchange completed",
		zap.Int64("project_id", projectID), zap.Int64("actor_user_id", user.ID),
		zap.String("partner_code", result.PartnerCode), zap.String("operation", result.Operation),
		zap.String("exchange_id", result.ExchangeID), zap.String("authorization_id", result.AuthorizationID),
		zap.String("status", result.Status),
	)
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": http.StatusOK, "message": "success", "msg": "success", "requestId": requestID, "data": result,
	})
}

func decodeThirdPartyExchangeCommand(r *http.Request) (thirdPartyExchangeCommand, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return thirdPartyExchangeCommand{}, errThirdPartyUnsupportedMediaType
	}
	if r.ContentLength > thirdPartyExchangeMaxBodyBytes {
		return thirdPartyExchangeCommand{}, errThirdPartyPayloadTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, thirdPartyExchangeMaxBodyBytes+1))
	if err != nil {
		return thirdPartyExchangeCommand{}, fmt.Errorf("read request: %w", err)
	}
	if len(body) > thirdPartyExchangeMaxBodyBytes {
		return thirdPartyExchangeCommand{}, errThirdPartyPayloadTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var command thirdPartyExchangeCommand
	if err := decoder.Decode(&command); err != nil {
		return thirdPartyExchangeCommand{}, fmt.Errorf("decode request: %w", err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return thirdPartyExchangeCommand{}, err
	}
	if err := validateThirdPartyExchangeCommand(command); err != nil {
		return thirdPartyExchangeCommand{}, err
	}
	return command, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("request contains trailing JSON")
		}
		return fmt.Errorf("decode trailing JSON: %w", err)
	}
	return nil
}

func validateThirdPartyExchangeCommand(command thirdPartyExchangeCommand) error {
	if !thirdPartyPartnerCodePattern.MatchString(command.PartnerCode) {
		return errors.New("invalid partnerCode")
	}
	if !thirdPartyCodePattern.MatchString(command.Subject.Type) || strings.TrimSpace(command.Subject.ID) == "" || len(command.Subject.ID) > 128 {
		return errors.New("invalid subject")
	}
	if !thirdPartyCodePattern.MatchString(command.Operation) {
		return errors.New("invalid operation")
	}
	if len(command.Grant.Scopes) == 0 || len(command.Grant.Scopes) > 16 {
		return errors.New("grant scopes must contain 1 to 16 values")
	}
	seenScopes := make(map[string]struct{}, len(command.Grant.Scopes))
	for _, scope := range command.Grant.Scopes {
		if !thirdPartyCodePattern.MatchString(scope) {
			return errors.New("invalid grant scope")
		}
		if _, exists := seenScopes[scope]; exists {
			return errors.New("duplicate grant scope")
		}
		seenScopes[scope] = struct{}{}
	}
	purpose := strings.TrimSpace(command.Grant.Purpose)
	if purpose == "" || len(purpose) > 200 || strings.IndexFunc(purpose, unicode.IsControl) >= 0 {
		return errors.New("invalid grant purpose")
	}
	if command.Grant.ExpiresInSeconds < 60 || command.Grant.ExpiresInSeconds > 3600 {
		return errors.New("grant expiry must be between 60 and 3600 seconds")
	}
	if err := validateCredentialFreeJSONObject(command.Payload); err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}
	return nil
}

func validateCredentialFreeJSONObject(payload json.RawMessage) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return errors.New("payload must be valid JSON")
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return err
	}
	object, ok := value.(map[string]any)
	if !ok || object == nil {
		return errors.New("payload must be a JSON object")
	}
	return rejectCredentialFields(object)
}

func rejectCredentialFields(value any) error {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			normalized := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(strings.TrimSpace(key)))
			if _, forbidden := thirdPartyCredentialKeys[normalized]; forbidden {
				return fmt.Errorf("credential field %q is forbidden", key)
			}
			if err := rejectCredentialFields(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range item {
			if err := rejectCredentialFields(child); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateThirdPartyExchangeResult(command thirdPartyExchangeCommand, result integration.ThirdPartyExchangeResult) error {
	if strings.TrimSpace(result.ExchangeID) == "" || len(result.ExchangeID) > 128 ||
		strings.TrimSpace(result.AuthorizationID) == "" || len(result.AuthorizationID) > 128 ||
		!thirdPartyCodePattern.MatchString(result.Status) {
		return errors.New("missing result references")
	}
	if result.PartnerCode != command.PartnerCode || result.Operation != command.Operation {
		return errors.New("result does not match request")
	}
	requestedScopes := make(map[string]struct{}, len(command.Grant.Scopes))
	for _, scope := range command.Grant.Scopes {
		requestedScopes[scope] = struct{}{}
	}
	if len(result.AuthorizedScopes) > len(command.Grant.Scopes) {
		return errors.New("result grants unexpected scopes")
	}
	for _, scope := range result.AuthorizedScopes {
		if _, requested := requestedScopes[scope]; !requested {
			return errors.New("result grants unexpected scope")
		}
	}
	if len(result.Data) == 0 || len(result.Data) > thirdPartyExchangeMaxBodyBytes {
		return errors.New("result data size is invalid")
	}
	return validateCredentialFreeJSONObject(result.Data)
}

func protectedExchangeAccessToken(r *http.Request) (string, bool) {
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		parts := strings.Fields(authorization)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			return "", false
		}
		return parts[1], true
	}
	cookie, err := r.Cookie("emis_access_token")
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return "", false
	}
	return strings.TrimSpace(cookie.Value), true
}

func canExecuteThirdPartyExchange(user model.User, projectID int64) bool {
	return apihelper.UserCanAccessProject(user, projectID) &&
		authz.HasCustomBusinessPermission(user, projectID, thirdPartyExchangeModule, thirdPartyExchangeAction)
}

func (s *Server) writeThirdPartyExchangeDecodeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errThirdPartyUnsupportedMediaType):
		s.writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type 必须是 application/json")
	case errors.Is(err, errThirdPartyPayloadTooLarge):
		s.writeAPIError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求体不能超过 256 KiB")
	default:
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "第三方交换请求不合法")
	}
}
