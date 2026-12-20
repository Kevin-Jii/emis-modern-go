package formsapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
)

// TestAuthenticatedUserCampusContext 验证动态表单认证入口三期院区
// 注入：请求头优先、context 可读；越界 403、未登录仍 401。
func TestAuthenticatedUserCampusContext(t *testing.T) {
	user := model.User{ID: 7, CampusIDs: []int64{1, 2}, DefaultCampusID: 2,
		ProjectRoles: map[int64][]string{12: {"staff"}}}
	server := New(nil, func(*http.Request) (model.User, bool) { return user, true }, nil)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/dynamic-forms?campus_id=2", nil)
	request.Header.Set(campusctx.Header, "1")
	if _, ok := server.authenticatedUser(httptest.NewRecorder(), request); !ok {
		t.Fatal("valid campus declaration must pass")
	}
	if got := campusctx.CampusID(request.Context()); got != 1 {
		t.Fatalf("context campus=%d, want 1（请求头优先）", got)
	}

	// 项目级入口 requestContext 同样注入。
	request = httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/dynamic-forms", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("projectId", "12")
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request.Header.Set(campusctx.Header, "3")
	response := httptest.NewRecorder()
	if _, _, ok := server.requestContext(response, request); ok {
		t.Fatal("foreign campus must be rejected")
	}
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "CAMPUS_ACCESS_DENIED") {
		t.Fatalf("status=%d body=%s, want 403 CAMPUS_ACCESS_DENIED", response.Code, response.Body.String())
	}

	anonymous := New(nil, nil, nil)
	response = httptest.NewRecorder()
	if _, ok := anonymous.authenticatedUser(response, httptest.NewRequest(http.MethodGet, "/", nil)); ok || response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: ok=%v status=%d, want 401", ok, response.Code)
	}
}
