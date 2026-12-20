package aestheticapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
)

// TestRequestPrincipalCampusContext 验证医美认证入口三期院区注入：
// X-Campus-ID 头优先于参数、context 可读；越界/非法 403。
func TestRequestPrincipalCampusContext(t *testing.T) {
	server := &Server{verifier: &fakeVerifier{user: model.User{
		ID: 7, CampusIDs: []int64{1, 2}, DefaultCampusID: 2,
		ProjectAdmins: map[int64]bool{12: true},
	}}}
	newRequest := func(target, header string) *http.Request {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.SetPathValue("projectId", "12")
		request.Header.Set("Authorization", "Bearer token")
		if header != "" {
			request.Header.Set(campusctx.Header, header)
		}
		return request
	}

	request := newRequest("/api/v1/projects/12/aesthetic/dashboard?campusId=2", "1")
	if _, ok := server.requestPrincipal(httptest.NewRecorder(), request); !ok {
		t.Fatal("valid campus declaration must pass")
	}
	if got := campusctx.CampusID(request.Context()); got != 1 {
		t.Fatalf("context campus=%d, want 1（请求头优先）", got)
	}

	for _, tc := range []struct{ header, code string }{
		{"3", "CAMPUS_ACCESS_DENIED"},
		{"abc", "INVALID_CAMPUS_ID"},
	} {
		response := httptest.NewRecorder()
		if _, ok := server.requestPrincipal(response, newRequest("/api/v1/projects/12/aesthetic/dashboard", tc.header)); ok {
			t.Fatalf("header %q must be rejected", tc.header)
		}
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), tc.code) {
			t.Fatalf("header %q: status=%d body=%s, want 403 %s", tc.header, response.Code, response.Body.String(), tc.code)
		}
	}
}
