package aestheticapi

import (
	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/model"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type requestPrincipal struct {
	projectID int64
	actor     aesthetic.Actor
	token     string
	user      model.User
}

func (s *Server) requestPrincipal(w http.ResponseWriter, r *http.Request) (requestPrincipal, bool) {
	projectID, err := identity.ProjectID(r.PathValue("projectId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", "项目标识无效")
		return requestPrincipal{}, false
	}
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "需要有效的 Bearer 访问令牌")
		return requestPrincipal{}, false
	}
	if s.verifier == nil {
		writeError(w, http.StatusServiceUnavailable, "IDENTITY_SERVICE_UNAVAILABLE", "身份认证服务暂时不可用")
		return requestPrincipal{}, false
	}
	principal, err := s.verifier.Verify(r.Context(), token)
	user := model.UserFromPrincipal(principal)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "访问令牌无效或已失效")
		return requestPrincipal{}, false
	}
	if !identity.HasProjectAccess(principal, projectID) {
		writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "无权访问该项目")
		return requestPrincipal{}, false
	}
	// 三期当前院区：X-Campus-ID 头优先、campusId/campus_id 参数兼容，
	// 按 Principal 院区归属校验（无归属不限），注入 r context 供 store 读取。
	if _, err := campusctx.Attach(r, principal.CampusIDs, principal.DefaultCampusID); err != nil {
		code := "CAMPUS_ACCESS_DENIED"
		if errors.Is(err, campusctx.ErrInvalidCampusID) {
			code = "INVALID_CAMPUS_ID"
		}
		writeError(w, http.StatusForbidden, code, err.Error())
		return requestPrincipal{}, false
	}
	if module, permission := routePermission(r); module != "" && !authz.HasBusinessPermission(user, projectID, module, permission) {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有执行该操作的业务权限")
		return requestPrincipal{}, false
	}
	return requestPrincipal{
		projectID: projectID,
		actor:     aesthetic.Actor{ProjectID: projectID, UserID: user.ID, Name: user.RealName},
		token:     token,
		user:      user,
	}, true
}

func (s *Server) requestActor(w http.ResponseWriter, r *http.Request) (int64, aesthetic.Actor, string, bool) {
	principal, ok := s.requestPrincipal(w, r)
	return principal.projectID, principal.actor, principal.token, ok
}

func routePermission(r *http.Request) (string, uint64) {
	path := r.URL.Path
	module := ""
	switch {
	case strings.Contains(path, "/orders/") && strings.HasSuffix(path, "/payments/offline"):
		module = "AESTHETIC_CASHIER"
	case strings.Contains(path, "/consent-templates"):
		module = "AESTHETIC_TREATMENT"
	case strings.Contains(path, "/organizations") || strings.Contains(path, "/stores") || strings.Contains(path, "/platform-store-mappings") || strings.Contains(path, "/departments") || strings.Contains(path, "/employees") || strings.Contains(path, "/customer-ownerships") || strings.Contains(path, "/customer-service-relations") || strings.Contains(path, "/customer-service-assignments"):
		module = "AESTHETIC_CUSTOMER"
	case strings.Contains(path, "/visit-receptions") || strings.Contains(path, "/shift-definitions") || strings.Contains(path, "/employee-schedules") || strings.Contains(path, "/department-schedules"):
		module = "AESTHETIC_APPOINTMENT"
	case strings.Contains(path, "/customers"):
		module = "AESTHETIC_CUSTOMER"
	case strings.Contains(path, "/catalog") || strings.Contains(path, "/packages") || strings.Contains(path, "/customer-packages") || strings.Contains(path, "/resources"):
		module = "AESTHETIC_CATALOG"
	case strings.Contains(path, "/work-schedules") || strings.Contains(path, "/appointments"):
		module = "AESTHETIC_APPOINTMENT"
	case strings.Contains(path, "/consultations") || strings.Contains(path, "/treatment-plans"):
		module = "AESTHETIC_CONSULTATION"
	case strings.Contains(path, "/orders"):
		module = "AESTHETIC_ORDER"
	case strings.Contains(path, "/payments") || strings.Contains(path, "/refunds") || strings.Contains(path, "/daily-closes") || strings.Contains(path, "/daily-close-reopen-requests"):
		module = "AESTHETIC_CASHIER"
	case strings.Contains(path, "/dashboard") || strings.Contains(path, "/reports"):
		module = "AESTHETIC_REPORT"
	case strings.Contains(path, "/treatments") || strings.Contains(path, "/consents"):
		module = "AESTHETIC_TREATMENT"
	case strings.Contains(path, "/followups"):
		module = "AESTHETIC_FOLLOWUP"
	case strings.Contains(path, "/imports"):
		module = "AESTHETIC_IMPORT"
	}
	if module == "" {
		return "", 0
	}
	if r.Method == http.MethodGet {
		return module, authz.PermQuery
	}
	if strings.Contains(path, "/treatment-plans/") && strings.HasSuffix(path, "/transitions") {
		return module, authz.PermApprove
	}
	if strings.Contains(path, "/imports") {
		if strings.HasSuffix(path, "/commit") {
			return module, authz.PermApprove
		}
		return module, authz.PermImport
	}
	if strings.Contains(path, "/daily-closes") {
		return module, authz.PermApprove
	}
	if strings.Contains(path, "/refunds") || strings.Contains(path, "/corrections") {
		return module, authz.PermApprove
	}
	if strings.HasSuffix(path, "/transitions") || strings.Contains(path, "/signatures") || strings.Contains(path, "/corrections") || strings.Contains(path, "/attachments") {
		return module, authz.PermUpdate
	}
	if r.Method == http.MethodDelete {
		return module, authz.PermDelete
	}
	if r.Method == http.MethodPut || r.Method == http.MethodPatch {
		return module, authz.PermUpdate
	}
	return module, authz.PermCreate
}

func moduleForResource(resource string) string {
	switch resource {
	case "customers", "organizations", "stores", "platform-store-mappings", "departments", "employees", "customer-ownerships", "customer-service-relations", "customer-service-assignments":
		return "AESTHETIC_CUSTOMER"
	case "catalog", "packages", "customer-packages", "resources":
		return "AESTHETIC_CATALOG"
	case "work-schedules", "appointments", "visit-receptions", "shift-definitions", "employee-schedules", "department-schedules":
		return "AESTHETIC_APPOINTMENT"
	case "consultations", "treatment-plans":
		return "AESTHETIC_CONSULTATION"
	case "orders":
		return "AESTHETIC_ORDER"
	case "payments", "daily-close-reopen-requests":
		return "AESTHETIC_CASHIER"
	case "treatments", "consent-templates", "consents":
		return "AESTHETIC_TREATMENT"
	case "followups":
		return "AESTHETIC_FOLLOWUP"
	case "imports":
		return "AESTHETIC_IMPORT"
	default:
		return ""
	}
}

func permissionsForModule(user model.User, projectID int64, module string, readExportOnly bool) aesthetic.Permissions {
	permissions := aesthetic.Permissions{
		Query:  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		Export: authz.HasBusinessPermission(user, projectID, module, authz.PermExport),
	}
	if readExportOnly {
		return permissions
	}
	permissions.Create = authz.HasBusinessPermission(user, projectID, module, authz.PermCreate)
	permissions.Update = authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate)
	permissions.Delete = authz.HasBusinessPermission(user, projectID, module, authz.PermDelete)
	permissions.Import = authz.HasBusinessPermission(user, projectID, module, authz.PermImport)
	permissions.Approve = authz.HasBusinessPermission(user, projectID, module, authz.PermApprove)
	return permissions
}

func (s *Server) repositoryAvailable(w http.ResponseWriter) bool {
	if s.service == nil || s.service.Repository() == nil {
		writeError(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "医美数据库暂时不可用")
		return false
	}
	return true
}

func (s *Server) writeResult(w http.ResponseWriter, status int, value any, version int64, err error) {
	if err != nil {
		s.handleError(w, err)
		return
	}
	if version > 0 {
		w.Header().Set("ETag", `"`+strconv.FormatInt(version, 10)+`"`)
	}
	writeJSON(w, status, responseEnvelope{Data: value})
}

func (s *Server) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, aesthetic.ErrInvalidInput), errors.Is(err, aesthetic.ErrSignatureEvidence), errors.Is(err, aesthetic.ErrFileEvidence), errors.Is(err, aesthetic.ErrInvalidProject):
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求参数无效")
	case errors.Is(err, aesthetic.ErrNotFound):
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "记录不存在")
	case errors.Is(err, aesthetic.ErrVersionConflict):
		writeError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他请求更新")
	case errors.Is(err, aesthetic.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "INVALID_TRANSITION", "当前状态不允许该操作")
	case errors.Is(err, aesthetic.ErrAppointmentConflict):
		writeError(w, http.StatusConflict, "APPOINTMENT_CONFLICT", "资源时段已被占用")
	case errors.Is(err, aesthetic.ErrIdempotencyConflict):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "幂等键已用于其他请求")
	case errors.Is(err, aesthetic.ErrRefundExceedsPayment):
		writeError(w, http.StatusConflict, "REFUND_EXCEEDS_PAYMENT", "退款金额超过可退余额")
	case errors.Is(err, aesthetic.ErrDailyCloseLocked):
		writeError(w, http.StatusConflict, "DAILY_CLOSE_LOCKED", "该业务日期已日结锁定")
	case errors.Is(err, aesthetic.ErrConflict):
		writeError(w, http.StatusConflict, "RESOURCE_CONFLICT", "记录冲突")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
	}
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求体无效")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "资源标识无效")
		return 0, false
	}
	return id, true
}

func ifMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r.Header.Get("If-Match")), "W/"))
	value = strings.Trim(value, `"`)
	version, err := strconv.ParseInt(value, 10, 64)
	if err != nil || version <= 0 {
		writeError(w, http.StatusPreconditionRequired, "VERSION_REQUIRED", "写操作必须提供有效的 If-Match 版本")
		return 0, false
	}
	return version, true
}

func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if err := aesthetic.RequireIdempotencyKey(key); err != nil {
		writeError(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "必须提供有效的 Idempotency-Key")
		return "", false
	}
	return key, true
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); forwarded != "" {
		return forwarded
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: apiError{Code: code, Message: message, Details: map[string]any{}}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
