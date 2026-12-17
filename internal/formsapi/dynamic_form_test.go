package formsapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/model"
)

// TestFormsProjectRoutesRequireAuthentication 验证动态表单路由认证的预期行为、异常边界和回归约束。
func TestFormsProjectRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	server.RegisterGlobalRoutes(router)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/dynamic-forms"},
		{http.MethodPut, "/api/v1/projects/12/dynamic-forms/form_1"},
		{http.MethodGet, "/api/v1/projects/12/dynamic-form-records"},
		{http.MethodPost, "/api/v1/projects/12/dynamic-form-records"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/dynamic-forms"},
		{http.MethodPut, "/api/v1/projects/12/first-aid/dynamic-forms/form_1"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/dynamic-form-records"},
		{http.MethodPost, "/api/v1/projects/12/first-aid/dynamic-form-records"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestGlobalDynamicFormRoutesRequireAuthentication 验证平台级动态表单定义接口必须登录。
func TestGlobalDynamicFormRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil)
	router := chi.NewRouter()
	server.RegisterGlobalRoutes(router)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/dynamic-forms"},
		{http.MethodPut, "/api/v1/dynamic-forms/form_1"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestFormsPermissionIsProjectScoped 验证动态表单权限的预期行为、异常边界和回归约束。
func TestFormsPermissionIsProjectScoped(t *testing.T) {
	server := New(nil, nil, nil)
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, forms.DynamicFormDesignModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requirePermission(httptest.NewRecorder(), user, 12, forms.DynamicFormDesignModule, authz.PermQuery) {
		t.Fatal("query permission should be accepted")
	}
	if server.requirePermission(httptest.NewRecorder(), user, 12, forms.DynamicFormDesignModule, authz.PermCreate) {
		t.Fatal("query/update mask must not authorize create")
	}
	if server.requirePermission(httptest.NewRecorder(), user, 13, forms.DynamicFormDesignModule, authz.PermQuery) {
		t.Fatal("permission must not cross projects")
	}
}

// TestGlobalDynamicFormPermissionAcceptsAnyAuthorizedProject 验证平台级设计权限可由任一项目授权。
func TestGlobalDynamicFormPermissionAcceptsAnyAuthorizedProject(t *testing.T) {
	server := New(nil, nil, nil)
	user := model.User{ProjectPermissions: map[int64][]string{
		21: {authz.BusinessCode(21, forms.DynamicFormDesignModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	projectID, ok := server.requireGlobalDynamicFormPermission(httptest.NewRecorder(), user, authz.PermUpdate)
	if !ok || projectID != 21 {
		t.Fatalf("global designer permission should resolve project 21, got project=%d ok=%v", projectID, ok)
	}
	if _, ok := server.requireGlobalDynamicFormPermission(httptest.NewRecorder(), user, authz.PermCreate); ok {
		t.Fatal("query/update mask must not authorize global form creation")
	}
}

// TestDecodeDynamicFormValidatesIdentityAndShape 验证动态表单动态表单校验的预期行为、异常边界和回归约束。
func TestDecodeDynamicFormValidatesIdentityAndShape(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{
		"id":"form_1","code":"CHEST_PAIN","name":"胸痛评估","status":"draft",
		"fields":[],"settings":{"columns":2},"storageVersion":3
	}`))
	definition, form, err := decodeDynamicForm(request, 12, "form_1", model.User{Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if form.Code != "CHEST_PAIN" || form.StorageVersion != 3 || !strings.Contains(string(definition), `"projectId":"12"`) {
		t.Fatalf("unexpected normalized form: form=%+v definition=%s", form, definition)
	}

	invalid := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"id":"other","code":"bad code","name":"","status":"active","fields":{},"settings":{}}`))
	if _, _, err := decodeDynamicForm(invalid, 12, "form_1", model.User{}); err == nil {
		t.Fatal("invalid dynamic form must be rejected")
	}
}
