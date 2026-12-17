package formsapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestHandlerHealthAndNotFound 验证 forms 独立进程装配：healthz 标识
// emis-forms、未知路径 404、动态表单路由未登录 401。
func TestHandlerHealthAndNotFound(t *testing.T) {
	handler := Handler(nil, nil, nil)

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"emis-forms"`) {
		t.Fatalf("healthz: status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Request-ID") == "" || !strings.Contains(response.Body.String(), `"timestamp"`) {
		t.Fatalf("healthz must carry httpresponse envelope: header=%v body=%s", response.Header(), response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/1/first-aid/patients", nil))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "SERVICE_ROUTE_NOT_FOUND") {
		t.Fatalf("unknown route: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/dynamic-forms", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("global forms without token: status=%d body=%s", response.Code, response.Body.String())
	}
}
