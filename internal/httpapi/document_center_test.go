package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

func TestDocumentCenterPermissionStaysInsideProject(t *testing.T) {
	server := &Server{}
	user := model.User{
		ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, model.DocumentCenterModuleCode, authz.PermissionMaskCode(authz.PermQuery))},
		},
	}
	if !server.requireDocumentCenterPermission(httptest.NewRecorder(), user, 12, authz.PermQuery, "") {
		t.Fatal("document query permission should be granted in its project")
	}
	denied := httptest.NewRecorder()
	if server.requireDocumentCenterPermission(denied, user, 13, authz.PermQuery, "") {
		t.Fatal("document permission must not cross project boundaries")
	}
	if denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "PROJECT_ACCESS_DENIED") {
		t.Fatalf("unexpected cross-project response: status=%d body=%s", denied.Code, denied.Body.String())
	}
}

func TestDocumentCenterCustomActionsAreProjectScoped(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.DocumentCenterModuleCode, "PUBLISH")},
	}}
	if !server.requireDocumentCenterPermission(httptest.NewRecorder(), user, 12, 0, "PUBLISH") {
		t.Fatal("publish permission should be granted in its project")
	}
	if server.requireDocumentCenterPermission(httptest.NewRecorder(), user, 13, 0, "PUBLISH") {
		t.Fatal("custom action must not cross project boundaries")
	}
}

func TestDocumentCenterRoutesRequireAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	paths := []string{
		"/api/v1/projects/12/document-center/templates",
		"/api/v1/projects/12/document-center/templates/1/publish",
		"/api/v1/projects/12/document-center/templates/1/permissions",
		"/api/v1/projects/12/document-center/documents",
		"/api/v1/projects/12/document-center/documents/1",
		"/api/v1/projects/12/document-center/documents/1/render",
		"/api/v1/projects/12/document-center/render-jobs",
		"/api/v1/projects/12/document-center/render-jobs/1",
		"/api/v1/projects/12/document-center/render-jobs/1/file",
	}
	for _, path := range paths {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("unexpected unauthenticated response for %s: status=%d body=%s", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestRenderJobQueryValidatesPagination(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/render-jobs?pageNum=2&pageSize=50", nil)
	query, err := renderJobQuery(request)
	if err != nil || query.PageNum != 2 || query.PageSize != 50 {
		t.Fatalf("unexpected render job query: %#v err=%v", query, err)
	}
	request = httptest.NewRequest(http.MethodGet, "/render-jobs?pageSize=101", nil)
	if _, err := renderJobQuery(request); err == nil {
		t.Fatal("pageSize above 100 must fail")
	}
}

func TestDocumentCenterRenderDependencyNeverReturnsSyntheticPDF(t *testing.T) {
	_, err := integration.NewDisabledAdapters().Print.Render(nil, integration.PrintRequest{ProjectID: 12, TemplateCode: "T-1", DocumentID: "1"})
	if err == nil || integration.PublicErrorCode(err) != string(integration.ErrorUnavailable) || integration.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("disabled PDF adapter must fail explicitly: %v", err)
	}
	status, code, _ := documentRenderFailure(err)
	if status != http.StatusNotImplemented || code != "NOT_CONFIGURED" {
		t.Fatalf("unconfigured PDF adapter must map to 501 NOT_CONFIGURED: status=%d code=%s", status, code)
	}
}
