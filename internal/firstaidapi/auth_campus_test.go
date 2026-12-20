package firstaidapi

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

// TestFirstAidRequestContextCampus 验证急救认证入口三期院区注入：
// 请求头优先、context 可读；越界/非法 403。
func TestFirstAidRequestContextCampus(t *testing.T) {
	user := model.User{ID: 7, CampusIDs: []int64{1, 2}, DefaultCampusID: 2,
		ProjectRoles: map[int64][]string{12: {"staff"}}}
	server := New(nil, func(*http.Request) (model.User, bool) { return user, true }, nil)
	newRequest := func(header string) *http.Request {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/patients?campusId=2", nil)
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add("projectId", "12")
		request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
		if header != "" {
			request.Header.Set(campusctx.Header, header)
		}
		return request
	}

	request := newRequest("1")
	if _, _, ok := server.firstAidRequestContext(httptest.NewRecorder(), request); !ok {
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
		if _, _, ok := server.firstAidRequestContext(response, newRequest(tc.header)); ok {
			t.Fatalf("header %q must be rejected", tc.header)
		}
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), tc.code) {
			t.Fatalf("header %q: status=%d body=%s, want 403 %s", tc.header, response.Code, response.Body.String(), tc.code)
		}
	}
}
