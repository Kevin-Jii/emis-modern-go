// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：document_center_test.go
// 功能说明：验证文档中心的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/docs"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type documentTemplateReaderStub struct {
	item       model.DocumentTemplate
	err        error
	projectID  int64
	templateID int64
}

// GetDocumentTemplate 读取文档模板，并保持调用方约定的输入、输出和错误边界。
func (stub *documentTemplateReaderStub) GetDocumentTemplate(_ context.Context, projectID, templateID int64) (model.DocumentTemplate, error) {
	stub.projectID = projectID
	stub.templateID = templateID
	return stub.item, stub.err
}

// TestDocumentCenterPermissionStaysInsideProject 验证文档中心权限的预期行为、异常边界和回归约束。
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

// TestDocumentCenterCustomActionsAreProjectScoped 验证文档中心操作的预期行为、异常边界和回归约束。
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

// TestDocumentCenterRoutesRequireAuthentication 验证文档中心路由认证的预期行为、异常边界和回归约束。
func TestDocumentCenterRoutesRequireAuthentication(t *testing.T) {
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", New(nil, integration.Adapters{}, nil, nil).RegisterProjectRoutes)
	handler := router
	paths := []string{
		"/api/v1/projects/12/document-center/templates",
		"/api/v1/projects/12/document-center/templates/1",
		"/api/v1/projects/12/document-center/templates/1/publish",
		"/api/v1/projects/12/document-center/templates/1/permissions",
		"/api/v1/projects/12/document-center/documents",
		"/api/v1/projects/12/document-center/documents/1",
		"/api/v1/projects/12/document-center/documents/1/render",
		"/api/v1/projects/12/document-center/render-jobs",
		"/api/v1/projects/12/document-center/render-jobs/1",
		"/api/v1/projects/12/document-center/render-jobs/1/file",
		"/api/v1/projects/12/document-center/editor/bootstrap",
		"/api/v1/projects/12/document-center/documents/1/draft",
		"/api/v1/projects/12/document-center/documents/1/sign",
		"/api/v1/projects/12/document-center/documents/1/versions",
		"/api/v1/projects/12/document-center/documents/1/versions/1",
	}
	for _, path := range paths {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("unexpected unauthenticated response for %s: status=%d body=%s", path, recorder.Code, recorder.Body.String())
		}
	}
}

// TestDocumentTemplateDetailOpenAPIContract 验证文档模板详情OpenAPI契约的预期行为、异常边界和回归约束。
func TestDocumentTemplateDetailOpenAPIContract(t *testing.T) {
	contract := string(docs.OpenAPI)
	path := "  /v1/projects/{projectId}/document-center/templates/{templateId}:"
	start := strings.Index(contract, path)
	if start < 0 {
		t.Fatalf("OpenAPI is missing %s", strings.TrimSpace(path))
	}
	end := strings.Index(contract[start+len(path):], "\n  /v1/projects/")
	if end < 0 {
		t.Fatal("OpenAPI template detail operation boundary is missing")
	}
	operation := contract[start : start+len(path)+end]
	for _, required := range []string{"\n    get:", "DocumentTemplateResponse", "AuthenticationRequired", "Forbidden", "NotFound"} {
		if !strings.Contains(operation, required) {
			t.Fatalf("OpenAPI template detail operation is missing %q", required)
		}
	}
	for _, required := range []string{
		"templateType:", "departmentId:", "departmentName:", "sortOrder:", "enabled:",
		"protectedFields:", "headerHtml:", "footerHtml:",
	} {
		if !strings.Contains(contract, required) {
			t.Fatalf("OpenAPI document template schema is missing %q", required)
		}
	}
}

// TestAPIDocumentTemplateReturnsFullTemplate 验证文档模板的预期行为、异常边界和回归约束。
func TestAPIDocumentTemplateReturnsFullTemplate(t *testing.T) {
	reader := &documentTemplateReaderStub{item: model.DocumentTemplate{
		ID: 41, ProjectID: 12, Code: "ER-NOTE", Name: "急诊病历",
		HeaderHTML: `<header>院区</header>`, FooterHTML: `<footer>页码</footer>`,
		BodyHTML: `<article>模板正文</article>`, PrintCSS: `body{font-size:14px}`,
		ProtectedFields: []model.DocumentTemplateProtectedField{{"id": "patient-name", "locked": true}},
		Permissions:     []model.DocumentTemplatePermission{{RoleID: 7, PermissionMask: "001100"}},
	}}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.DocumentCenterModuleCode, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/templates/41", nil)
	(&Server{}).apiDocumentTemplateWithReader(recorder, request, 12, 41, user, reader)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected template detail status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data model.DocumentTemplate `json:"data"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if reader.projectID != 12 || reader.templateID != 41 || response.Data.Code != "ER-NOTE" || response.Data.BodyHTML != `<article>模板正文</article>` || len(response.Data.Permissions) != 1 {
		t.Fatalf("unexpected template detail response: reader=%#v data=%#v", reader, response.Data)
	}
}

// TestAPIDocumentTemplateReturnsNotFound 验证文档模板的预期行为、异常边界和回归约束。
func TestAPIDocumentTemplateReturnsNotFound(t *testing.T) {
	reader := &documentTemplateReaderStub{err: domainerr.ErrNotFound}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.DocumentCenterModuleCode, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/templates/999", nil)
	(&Server{}).apiDocumentTemplateWithReader(recorder, request, 12, 999, user, reader)

	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "RESOURCE_NOT_FOUND") {
		t.Fatalf("unexpected missing template response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestRenderJobQueryValidatesPagination 验证渲染任务查询校验的预期行为、异常边界和回归约束。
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

// TestDocumentTemplateQueryKeepsLegacyListAndParsesMaintenanceFilters 验证文档模板查询旧版兼容列表维护筛选的预期行为、异常边界和回归约束。
func TestDocumentTemplateQueryKeepsLegacyListAndParsesMaintenanceFilters(t *testing.T) {
	legacy, paginated, err := documentTemplateQuery(httptest.NewRequest(http.MethodGet, "/templates", nil))
	if err != nil || paginated || legacy.PageNum != 1 || legacy.PageSize != 20 {
		t.Fatalf("legacy template list must stay unpaged: query=%#v paginated=%t err=%v", legacy, paginated, err)
	}

	request := httptest.NewRequest(http.MethodGet, "/templates?keyword=%E7%97%85%E7%A8%8B&type=%E7%97%85%E7%A8%8B%E8%AE%B0%E5%BD%95&departmentId=3&status=PUBLISHED&enabled=true&pageNum=2&pageSize=10", nil)
	query, paginated, err := documentTemplateQuery(request)
	if err != nil || !paginated {
		t.Fatalf("maintenance template query failed: %#v paginated=%t err=%v", query, paginated, err)
	}
	if query.Keyword != "病程" || query.TemplateType != "病程记录" || query.DepartmentID != 3 || query.Status != "PUBLISHED" || query.Enabled == nil || !*query.Enabled || query.PageNum != 2 || query.PageSize != 10 {
		t.Fatalf("unexpected maintenance template query: %#v", query)
	}
}

// TestDocumentTemplateQueryMapsDisplayStatusAndRejectsConflicts 验证文档模板查询状态的预期行为、异常边界和回归约束。
func TestDocumentTemplateQueryMapsDisplayStatusAndRejectsConflicts(t *testing.T) {
	query, paginated, err := documentTemplateQuery(httptest.NewRequest(http.MethodGet, "/templates?status=disabled", nil))
	if err != nil || !paginated || query.Enabled == nil || *query.Enabled || query.Status != "" {
		t.Fatalf("disabled status should map to enabled=false: %#v paginated=%t err=%v", query, paginated, err)
	}
	for _, rawURL := range []string{
		"/templates?status=unknown",
		"/templates?departmentId=0",
		"/templates?pageSize=101",
		"/templates?status=enabled&enabled=false",
	} {
		if _, _, err := documentTemplateQuery(httptest.NewRequest(http.MethodGet, rawURL, nil)); err == nil {
			t.Fatalf("invalid template query must fail: %s", rawURL)
		}
	}
}

// TestDocumentCenterRenderDependencyNeverReturnsSyntheticPDF 验证文档中心渲染PDF的预期行为、异常边界和回归约束。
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

// TestDocumentPrintParametersIncludeTemplateRegionsAndHospital 验证文档打印参数模板的预期行为、异常边界和回归约束。
func TestDocumentPrintParametersIncludeTemplateRegionsAndHospital(t *testing.T) {
	parameters := documentPrintParameters(
		model.Document{
			Title:       "急诊病历",
			ContentHTML: `<p>患者文书</p>`,
			PatientName: "张三",
			VisitNo:     "V-100",
			UpdatedAt:   "2026-07-26T10:00:00",
		},
		model.DocumentTemplate{
			BodyHTML:    `<main>{{document.content}}</main>`,
			HeaderHTML:  `<div>{{hospital.name}}</div>`,
			FooterHTML:  `<div>医师：{{doctor.name}}</div>`,
			PrintCSS:    `main{font-size:14px}`,
			PaperSize:   "A4",
			Orientation: "PORTRAIT",
			Margins:     map[string]any{"top": 10},
		},
		model.User{RealName: "李医生", HospitalName: "惠亚医院"},
	)
	for key, expected := range map[string]string{
		"headerHtml":   `<div>{{hospital.name}}</div>`,
		"footerHtml":   `<div>医师：{{doctor.name}}</div>`,
		"hospitalName": "惠亚医院",
		"doctorName":   "李医生",
	} {
		if parameters[key] != expected {
			t.Fatalf("unexpected %s render parameter: %q", key, parameters[key])
		}
	}
	if !strings.Contains(parameters["margins"], `"top":10`) {
		t.Fatalf("margins were not serialized: %s", parameters["margins"])
	}
}

// TestDocumentCenterRequestAllowsEmbeddedImagePayloads 验证文档中心请求的预期行为、异常边界和回归约束。
func TestDocumentCenterRequestAllowsEmbeddedImagePayloads(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"contentHtml":"`+strings.Repeat("A", 2<<20)+`"}`))
	var input struct {
		ContentHTML string `json:"contentHtml"`
	}
	if !server.decodeDocumentCenterRequest(recorder, request, &input) {
		t.Fatalf("embedded image payload should be accepted: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if len(input.ContentHTML) != 2<<20 {
		t.Fatalf("embedded image payload was truncated: %d", len(input.ContentHTML))
	}
}

// TestDocumentCenterRequestRejectsOversizedPayloads 验证文档中心请求的预期行为、异常边界和回归约束。
func TestDocumentCenterRequestRejectsOversizedPayloads(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"contentHtml":"`+strings.Repeat("A", int(documentCenterMaxRequestBytes))+`"}`))
	var input struct {
		ContentHTML string `json:"contentHtml"`
	}
	if server.decodeDocumentCenterRequest(recorder, request, &input) {
		t.Fatal("payload above the document center limit must be rejected")
	}
	if recorder.Code != http.StatusRequestEntityTooLarge || !strings.Contains(recorder.Body.String(), "PAYLOAD_TOO_LARGE") {
		t.Fatalf("unexpected oversized payload response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestDocumentClassificationHasNoReviewedREST 验证文书分类在缺少分类目录契约时不会注册推断路由。
func TestDocumentClassificationHasNoReviewedREST(t *testing.T) {
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", New(nil, integration.Adapters{}, nil, nil).RegisterProjectRoutes)
	paths := make([]string, 0)
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method != "" {
			paths = append(paths, route)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, "\n")
	for _, required := range []string{
		"/document-center/templates",
		"/document-center/documents",
		"/document-center/render-jobs",
	} {
		if !strings.Contains(joined, required) {
			t.Fatalf("document center routes are missing %s", required)
		}
	}
	for _, blocked := range []string{
		"/document-center/classifications",
		"/document-center/classification",
		"/document-center/categories",
		"/document-center/template-types",
		"/document-classifications",
	} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("document center routes must not invent blocked path %s", blocked)
		}
	}
	openapi := string(docs.OpenAPI)
	for _, blocked := range []string{
		"/document-center/classifications",
		"/document-center/classification",
		"/document-center/categories",
		"/document-classifications",
	} {
		if strings.Contains(openapi, blocked) {
			t.Fatalf("openapi must not invent blocked contract %s", blocked)
		}
	}
}
