package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
)

func TestSwaggerUIAndOpenAPIDocument(t *testing.T) {
	handler := New(config.Config{}, nil)

	redirect := httptest.NewRecorder()
	handler.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, "/swagger", nil))
	if redirect.Code != http.StatusTemporaryRedirect || redirect.Header().Get("Location") != "/swagger/" {
		t.Fatalf("unexpected Swagger redirect: status=%d location=%q", redirect.Code, redirect.Header().Get("Location"))
	}

	ui := httptest.NewRecorder()
	handler.ServeHTTP(ui, httptest.NewRequest(http.MethodGet, "/swagger/", nil))
	if ui.Code != http.StatusOK || !strings.Contains(ui.Body.String(), "/docs/openapi.yaml") {
		t.Fatalf("Swagger UI did not load the OpenAPI document: status=%d", ui.Code)
	}

	document := httptest.NewRecorder()
	handler.ServeHTTP(document, httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil))
	if document.Code != http.StatusOK || !strings.Contains(document.Body.String(), "openapi: 3.0.3") {
		t.Fatalf("OpenAPI document was not served: status=%d", document.Code)
	}
}

func TestParsePayloadSupportsLegacyFormData(t *testing.T) {
	request := httptest.NewRequest("POST", "/cdr/emis/sso/check.json", strings.NewReader("access_token=abc&empid=admin"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	payload, err := parsePayload(request)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Get("access_token") != "abc" || payload.Get("empid") != "admin" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestLegacyMenuShape(t *testing.T) {
	menus := []model.Menu{
		{ID: 1, ParentID: 0, Name: "急救中心", Path: "emergency", Component: "Layout", MenuType: "M"},
		{ID: 2, ParentID: 1, Name: "患者列表", Path: "patientList", Component: "menu-patient/list", MenuType: "C", Permission: "patient:list"},
	}
	routes := buildLegacyMenus(menus)
	if len(routes) != 1 || routes[0]["path"] != "emergency" {
		t.Fatalf("unexpected routes: %#v", routes)
	}
	children, ok := routes[0]["children"].([]map[string]any)
	if !ok || len(children) != 1 || children[0]["componentType"] != "Import" {
		t.Fatalf("unexpected route children: %#v", routes)
	}
}

func TestRequirePermissionRestrictsCampusConfigurationToSuperAdmin(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/campuses", nil)
	recorder := httptest.NewRecorder()
	delegatedUser := model.User{Username: "operator", Roles: []string{"operator"}, Permissions: []string{"system:campuses:*"}}
	if server.requirePermission(recorder, request, delegatedUser, "campuses", "create") {
		t.Fatal("non-super user must not pass campus configuration authorization")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-super campus configuration, got %d", recorder.Code)
	}

	superAdmin := model.User{Username: "admin", Roles: []string{"admin"}, ProjectAdmins: map[int64]bool{0: true}}
	if !server.requirePermission(httptest.NewRecorder(), request, superAdmin, "campuses", "create") {
		t.Fatal("super admin should pass campus configuration authorization")
	}
}

func TestProjectFromPayloadIgnoresGeneratedIdentifiers(t *testing.T) {
	project := projectFromPayload(url.Values{
		"code":     {"client-code"},
		"systemId": {"client-system"},
		"name":     {"急诊项目"},
		"baseUrl":  {"https://east.example.test"},
		"enabled":  {"true"},
	})
	if project.Code != "" || project.SystemID != "" {
		t.Fatalf("client identifiers must be ignored: %+v", project)
	}
	if project.Name != "急诊项目" || project.BaseURL != "https://east.example.test" || !project.Enabled {
		t.Fatalf("unexpected mutable project values: %+v", project)
	}
}

func TestPayloadValuesJoinsJSONArraysForBindings(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/campuses", strings.NewReader(`{"code":"EAST","projectIds":[12,18]}`))
	request.Header.Set("Content-Type", "application/json")
	values, err := payloadValues(request)
	if err != nil {
		t.Fatal(err)
	}
	if values["projectIds"] != "12,18" {
		t.Fatalf("unexpected project binding values: %q", values["projectIds"])
	}
}
