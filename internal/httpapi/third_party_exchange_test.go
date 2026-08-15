package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type thirdPartyExchangeTestVerifier struct{ user model.User }

func (v thirdPartyExchangeTestVerifier) Verify(context.Context, string) (model.User, error) {
	return v.user, nil
}

type fakeThirdPartyExchangeClient struct {
	request integration.ThirdPartyExchangeRequest
	result  integration.ThirdPartyExchangeResult
	err     error
}

func (f *fakeThirdPartyExchangeClient) AuthorizeAndExchange(_ context.Context, request integration.ThirdPartyExchangeRequest) (integration.ThirdPartyExchangeResult, error) {
	f.request = request
	return f.result, f.err
}

func thirdPartyExchangeTestUser(projectID int64, permitted bool) model.User {
	permissions := []string{}
	if permitted {
		permissions = append(permissions, authz.BusinessCode(projectID, thirdPartyExchangeModule, thirdPartyExchangeAction))
	}
	return model.User{
		ID: 7, Username: "doctor", EmployeeNo: "D007",
		ProjectRoles:       map[int64][]string{projectID: {"project-member"}},
		ProjectPermissions: map[int64][]string{projectID: permissions},
	}
}

func newThirdPartyExchangeTestHandler(user model.User, client integration.ThirdPartyExchangeClient) http.Handler {
	return NewWithProfile(config.Config{}, nil, integration.Adapters{ThirdParty: client}, zap.NewNop(), ProfileUnified, thirdPartyExchangeTestVerifier{user: user})
}

func validThirdPartyExchangeBody() string {
	return `{"partnerCode":"regional-hie","subject":{"type":"PATIENT","id":"P-100"},"grant":{"scopes":["patient.basic:read","encounter:read"],"purpose":"诊疗协同","expiresInSeconds":300},"operation":"PATIENT_SUMMARY_QUERY","payload":{"encounterId":"E-200"}}`
}

func TestThirdPartyExchangeOrchestratesWithoutExposingPartnerToken(t *testing.T) {
	completedAt := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	client := &fakeThirdPartyExchangeClient{result: integration.ThirdPartyExchangeResult{
		ExchangeID: "EX-1", AuthorizationID: "GRANT-1", PartnerCode: "regional-hie",
		Operation: "PATIENT_SUMMARY_QUERY", Status: "SUCCEEDED",
		AuthorizedScopes: []string{"patient.basic:read", "encounter:read"}, CompletedAt: &completedAt,
		Data: json.RawMessage(`{"patientId":"P-100","name":"张三"}`),
	}}
	handler := newThirdPartyExchangeTestHandler(thirdPartyExchangeTestUser(101, true), client)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-party-exchanges", strings.NewReader(validThirdPartyExchangeBody()))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer emis-user-token")
	request.Header.Set("Idempotency-Key", "exchange-request-0001")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"exchangeId":"EX-1"`) {
		t.Fatalf("unexpected exchange response: status=%d body=%s", response.Code, response.Body.String())
	}
	for _, forbidden := range []string{"accessToken", "refreshToken", "emis-user-token"} {
		if strings.Contains(response.Body.String(), forbidden) {
			t.Fatalf("response exposed credential marker %q: %s", forbidden, response.Body.String())
		}
	}
	if client.request.ProjectID != 101 || client.request.ActorUserID != 7 || client.request.ActorEmployee != "D007" {
		t.Fatalf("server-derived exchange context missing: %+v", client.request)
	}
	if client.request.IdempotencyKey != "exchange-request-0001" || client.request.PartnerCode != "regional-hie" {
		t.Fatalf("exchange request contract changed: %+v", client.request)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("exchange response may be cached: %v", response.Header())
	}
}

func TestThirdPartyExchangeRejectsCredentialsInBusinessPayload(t *testing.T) {
	handler := newThirdPartyExchangeTestHandler(thirdPartyExchangeTestUser(101, true), &fakeThirdPartyExchangeClient{})
	for name, field := range map[string]string{
		"access token":  `"accessToken":"forbidden"`,
		"password":      `"nested":{"password":"forbidden"}`,
		"authorization": `"authorization":"Bearer forbidden"`,
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(validThirdPartyExchangeBody(), `"encounterId":"E-200"`, field, 1)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-party-exchanges", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer emis-user-token")
			request.Header.Set("Idempotency-Key", "exchange-request-0001")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
				t.Fatalf("credential field was accepted: status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestThirdPartyExchangeRequiresProjectPermissionAndIdempotencyKey(t *testing.T) {
	client := &fakeThirdPartyExchangeClient{}
	tests := map[string]struct {
		user   model.User
		key    string
		status int
	}{
		"permission":  {thirdPartyExchangeTestUser(101, false), "exchange-request-0001", http.StatusForbidden},
		"idempotency": {thirdPartyExchangeTestUser(101, true), "", http.StatusBadRequest},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handler := newThirdPartyExchangeTestHandler(test.user, client)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-party-exchanges", strings.NewReader(validThirdPartyExchangeBody()))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer emis-user-token")
			if test.key != "" {
				request.Header.Set("Idempotency-Key", test.key)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("unexpected status: got=%d want=%d body=%s", response.Code, test.status, response.Body.String())
			}
		})
	}
}

func TestThirdPartyExchangeRejectsUnsafeAdapterResponse(t *testing.T) {
	client := &fakeThirdPartyExchangeClient{result: integration.ThirdPartyExchangeResult{
		ExchangeID: "EX-1", AuthorizationID: "GRANT-1", PartnerCode: "regional-hie",
		Operation: "PATIENT_SUMMARY_QUERY", Status: "SUCCEEDED",
		Data: json.RawMessage(`{"accessToken":"must-not-leak"}`),
	}}
	handler := newThirdPartyExchangeTestHandler(thirdPartyExchangeTestUser(101, true), client)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-party-exchanges", strings.NewReader(validThirdPartyExchangeBody()))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer emis-user-token")
	request.Header.Set("Idempotency-Key", "exchange-request-0001")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadGateway || strings.Contains(response.Body.String(), "must-not-leak") {
		t.Fatalf("unsafe adapter response crossed boundary: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestThirdPartyExchangeUsesExplicitUnavailableErrorWithoutAdapter(t *testing.T) {
	handler := newThirdPartyExchangeTestHandler(thirdPartyExchangeTestUser(101, true), nil)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-party-exchanges", strings.NewReader(validThirdPartyExchangeBody()))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer emis-user-token")
	request.Header.Set("Idempotency-Key", "exchange-request-0001")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "EXTERNAL_SYSTEM_UNAVAILABLE") {
		t.Fatalf("missing adapter was not explicit: status=%d body=%s", response.Code, response.Body.String())
	}
}
