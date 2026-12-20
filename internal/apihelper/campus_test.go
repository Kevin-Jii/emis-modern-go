package apihelper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
)

// TestAttachCampusContext 验证认证入口注入：请求头优先、context
// 可读；非法/越界统一 403 且 errorCode 区分。
func TestAttachCampusContext(t *testing.T) {
	user := model.User{CampusIDs: []int64{1, 2}, DefaultCampusID: 2}
	request := httptest.NewRequest(http.MethodGet, "/?campusId=2", nil)
	request.Header.Set(campusctx.Header, "1")
	response := httptest.NewRecorder()
	if !AttachCampusContext(response, request, user) {
		t.Fatalf("attach failed: %d %s", response.Code, response.Body.String())
	}
	if got := campusctx.CampusID(request.Context()); got != 1 {
		t.Fatalf("context campus=%d, want 1（请求头优先）", got)
	}

	request = httptest.NewRequest(http.MethodGet, "/", nil)
	if !AttachCampusContext(httptest.NewRecorder(), request, user) || campusctx.CampusID(request.Context()) != 2 {
		t.Fatal("undeclared must use default campus 2")
	}

	for _, tc := range []struct{ header, code string }{
		{"3", "CAMPUS_ACCESS_DENIED"},
		{"abc", "INVALID_CAMPUS_ID"},
	} {
		request = httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set(campusctx.Header, tc.header)
		response = httptest.NewRecorder()
		if AttachCampusContext(response, request, user) {
			t.Fatalf("header %q must be rejected", tc.header)
		}
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), tc.code) {
			t.Fatalf("header %q: status=%d body=%s, want 403 %s", tc.header, response.Code, response.Body.String(), tc.code)
		}
	}

	// 无归属用户不限：声明任意院区放行，未声明为 0。
	request = httptest.NewRequest(http.MethodGet, "/?campus_id=9", nil)
	if !AttachCampusContext(httptest.NewRecorder(), request, model.User{}) || campusctx.CampusID(request.Context()) != 9 {
		t.Fatal("unscoped user declaring campus 9 must pass")
	}
}
