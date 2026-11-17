// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：knowledge_base_management_test.go
// 功能说明：验证知识库管理端 JSON 接口的权限、校验、部门授权和导入导出，并确认业务只读查询未被改动。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-11-17 13:38:56 +0800
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/knowledgebaseexcel"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

type knowledgeBaseManagementStub struct {
	libraries        []model.KnowledgeBase
	nodes            map[int64][]model.KnowledgeBaseNode
	departments      []model.Department
	dictionaryTypes  []string
	grants           map[int64][]int64
	createdLibrary   model.KnowledgeBase
	updatedLibrary   model.KnowledgeBase
	createdNode      model.KnowledgeBaseNode
	updatedNode      model.KnowledgeBaseNode
	importResult     model.KnowledgeBaseImportResult
	importKind       string
	lastIDs          []int64
	createLibraryErr error
	updateLibraryErr error
	deleteLibraryErr error
	createNodeErr    error
	updateNodeErr    error
	deleteNodeErr    error
	setGrantsErr     error
	importErr        error
}

func newKnowledgeBaseManagementStub() *knowledgeBaseManagementStub {
	return &knowledgeBaseManagementStub{
		libraries: []model.KnowledgeBase{
			{ID: 9, ProjectID: 12, Code: "VITAL", Name: "生命体征", Status: "0", Version: 2, OrderNum: 1},
			{ID: 10, ProjectID: 12, Code: "INACTIVE", Name: "已停用库", Status: "1", Version: 1, OrderNum: 2},
		},
		nodes: map[int64][]model.KnowledgeBaseNode{
			9: {
				{ID: 21, ProjectID: 12, KnowledgeBaseID: 9, Code: "TEMP", Name: "体温", ValueType: "number", Status: "0", Version: 3},
				{ID: 22, ProjectID: 12, KnowledgeBaseID: 9, Code: "CONSCIOUS", Name: "意识", ValueType: "multiple", Status: "1", Version: 1, Options: []model.KnowledgeBaseNodeOption{
					{ID: 31, Text: "意识正常", Value: "1", Status: "0", OrderNum: 1},
					{ID: 32, Text: "嗜睡", Value: "2", Status: "1", OrderNum: 2},
				}},
			},
		},
		departments: []model.Department{
			{ID: 4, ProjectID: 12, Name: "急诊科", Code: "ER"},
			{ID: 5, ProjectID: 12, Name: "抢救室", Code: "ICU"},
		},
		dictionaryTypes: []string{"gender", "nation"},
		grants:          map[int64][]int64{4: {9}, 5: {}},
		importResult:    model.KnowledgeBaseImportResult{KnowledgeBaseID: 9, NodeID: 22, NodeCount: 0, OptionCount: 2},
	}
}

func (stub *knowledgeBaseManagementStub) ListKnowledgeBases(context.Context, int64, bool) ([]model.KnowledgeBase, error) {
	return append([]model.KnowledgeBase(nil), stub.libraries...), nil
}

func (stub *knowledgeBaseManagementStub) GetKnowledgeBase(_ context.Context, _, knowledgeBaseID int64) (model.KnowledgeBase, error) {
	for _, library := range stub.libraries {
		if library.ID == knowledgeBaseID {
			return library, nil
		}
	}
	return model.KnowledgeBase{}, store.ErrNotFound
}

func (stub *knowledgeBaseManagementStub) CreateKnowledgeBase(_ context.Context, projectID, _ int64, input model.KnowledgeBase) (model.KnowledgeBase, error) {
	if stub.createLibraryErr != nil {
		return model.KnowledgeBase{}, stub.createLibraryErr
	}
	if strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" {
		return model.KnowledgeBase{}, store.ErrInvalidKnowledgeBase
	}
	stub.createdLibrary = model.KnowledgeBase{ID: 11, ProjectID: projectID, Code: input.Code, Name: input.Name, Description: input.Description, OrderNum: input.OrderNum, Status: input.Status, Version: 1}
	return stub.createdLibrary, nil
}

func (stub *knowledgeBaseManagementStub) UpdateKnowledgeBase(_ context.Context, _, knowledgeBaseID, _ int64, input model.KnowledgeBase) (model.KnowledgeBase, error) {
	if stub.updateLibraryErr != nil {
		return model.KnowledgeBase{}, stub.updateLibraryErr
	}
	library, err := stub.GetKnowledgeBase(context.Background(), 0, knowledgeBaseID)
	if err != nil {
		return model.KnowledgeBase{}, err
	}
	if input.Version != library.Version {
		return model.KnowledgeBase{}, store.ErrConflict
	}
	library.Code, library.Name, library.Description, library.OrderNum, library.Status, library.Version = input.Code, input.Name, input.Description, input.OrderNum, input.Status, input.Version+1
	stub.updatedLibrary = library
	return library, nil
}

func (stub *knowledgeBaseManagementStub) DeleteKnowledgeBase(_ context.Context, _, knowledgeBaseID int64) error {
	if stub.deleteLibraryErr != nil {
		return stub.deleteLibraryErr
	}
	if _, err := stub.GetKnowledgeBase(context.Background(), 0, knowledgeBaseID); err != nil {
		return err
	}
	return nil
}

func (stub *knowledgeBaseManagementStub) ListKnowledgeBaseNodes(_ context.Context, _, knowledgeBaseID int64, _ bool) ([]model.KnowledgeBaseNode, error) {
	if _, err := stub.GetKnowledgeBase(context.Background(), 0, knowledgeBaseID); err != nil {
		return nil, err
	}
	return append([]model.KnowledgeBaseNode(nil), stub.nodes[knowledgeBaseID]...), nil
}

func (stub *knowledgeBaseManagementStub) GetKnowledgeBaseNode(_ context.Context, _, knowledgeBaseID, nodeID int64) (model.KnowledgeBaseNode, error) {
	for _, node := range stub.nodes[knowledgeBaseID] {
		if node.ID == nodeID {
			return node, nil
		}
	}
	return model.KnowledgeBaseNode{}, store.ErrNotFound
}

func (stub *knowledgeBaseManagementStub) CreateKnowledgeBaseNode(_ context.Context, projectID, knowledgeBaseID, _ int64, input model.KnowledgeBaseNodeMutation) (model.KnowledgeBaseNode, error) {
	if stub.createNodeErr != nil {
		return model.KnowledgeBaseNode{}, stub.createNodeErr
	}
	if strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" {
		return model.KnowledgeBaseNode{}, store.ErrInvalidKnowledgeBase
	}
	stub.createdNode = model.KnowledgeBaseNode{
		ID: 23, ProjectID: projectID, KnowledgeBaseID: knowledgeBaseID, ParentID: input.ParentID,
		Identifier: input.Identifier, Code: input.Code, Name: input.Name, BusinessDomain: input.BusinessDomain,
		MaxLength: input.MaxLength, ValueType: input.ValueType, DictionaryType: input.DictionaryType,
		OrderNum: input.OrderNum, Status: input.Status, Version: 1, Options: input.Options,
	}
	return stub.createdNode, nil
}

func (stub *knowledgeBaseManagementStub) UpdateKnowledgeBaseNode(_ context.Context, _, knowledgeBaseID, nodeID, _ int64, input model.KnowledgeBaseNodeMutation) (model.KnowledgeBaseNode, error) {
	if stub.updateNodeErr != nil {
		return model.KnowledgeBaseNode{}, stub.updateNodeErr
	}
	node, err := stub.GetKnowledgeBaseNode(context.Background(), 0, knowledgeBaseID, nodeID)
	if err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	if input.Version != node.Version {
		return model.KnowledgeBaseNode{}, store.ErrConflict
	}
	node.Code, node.Name, node.ValueType, node.Status, node.Version = input.Code, input.Name, input.ValueType, input.Status, input.Version+1
	if input.OptionsProvided {
		node.Options = input.Options
	}
	stub.updatedNode = node
	return node, nil
}

func (stub *knowledgeBaseManagementStub) DeleteKnowledgeBaseNode(_ context.Context, _, knowledgeBaseID, nodeID int64) error {
	if stub.deleteNodeErr != nil {
		return stub.deleteNodeErr
	}
	if _, err := stub.GetKnowledgeBaseNode(context.Background(), 0, knowledgeBaseID, nodeID); err != nil {
		return err
	}
	return nil
}

func (stub *knowledgeBaseManagementStub) DepartmentKnowledgeBaseIDs(_ context.Context, _, departmentID int64) (map[int64]bool, error) {
	ids, ok := stub.grants[departmentID]
	if !ok {
		return nil, store.ErrNotFound
	}
	grants := make(map[int64]bool, len(ids))
	for _, id := range ids {
		grants[id] = true
	}
	return grants, nil
}

func (stub *knowledgeBaseManagementStub) SetDepartmentKnowledgeBases(_ context.Context, _, departmentID, _ int64, knowledgeBaseIDs []int64) error {
	if stub.setGrantsErr != nil {
		return stub.setGrantsErr
	}
	if _, ok := stub.grants[departmentID]; !ok {
		return store.ErrNotFound
	}
	stub.lastIDs = append([]int64(nil), knowledgeBaseIDs...)
	stub.grants[departmentID] = append([]int64(nil), knowledgeBaseIDs...)
	return nil
}

func (stub *knowledgeBaseManagementStub) ListKnowledgeBaseDictionaryTypes(context.Context) ([]string, error) {
	return append([]string(nil), stub.dictionaryTypes...), nil
}

func (stub *knowledgeBaseManagementStub) ListDepartments(context.Context, int64) ([]model.Department, error) {
	return append([]model.Department(nil), stub.departments...), nil
}

func (stub *knowledgeBaseManagementStub) ImportKnowledgeBasePackage(context.Context, int64, int64, int64, model.KnowledgeBaseImportPackage) (model.KnowledgeBaseImportResult, error) {
	if stub.importErr != nil {
		return model.KnowledgeBaseImportResult{}, stub.importErr
	}
	stub.importKind = knowledgebaseexcel.KindLibrary
	return stub.importResult, nil
}

func (stub *knowledgeBaseManagementStub) ImportKnowledgeBaseOptions(context.Context, int64, int64, int64, int64, string, string, []model.KnowledgeBaseNodeOption) (model.KnowledgeBaseImportResult, error) {
	if stub.importErr != nil {
		return model.KnowledgeBaseImportResult{}, stub.importErr
	}
	stub.importKind = knowledgebaseexcel.KindOptions
	return stub.importResult, nil
}

func newKnowledgeBaseManagementTestHandler(dataStore knowledgeBaseManagementStore, user model.User) http.Handler {
	server := &Server{knowledgeBaseManagementAPI: dataStore, identityVerifier: dictionaryTestVerifier{user: user}}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", func(project chi.Router) {
		project.Get("/knowledge-base/libraries", server.apiProjectKnowledgeBaseLibraries)
		project.Get("/knowledge-base/libraries/{knowledgeBaseId}/nodes", server.apiProjectKnowledgeBaseNodes)
		server.registerKnowledgeBaseManagementRoutes(project)
	})
	return router
}

func knowledgeBaseAdminUser() model.User {
	return model.User{ID: 1, Username: "admin", Permissions: []string{"system:knowledge-base:*"}, ProjectAdmins: map[int64]bool{0: true}}
}

func knowledgeBaseDeniedUser() model.User {
	return model.User{ID: 2, Username: "nurse", ProjectRoles: map[int64][]string{12: {"nurse"}}}
}

func TestKnowledgeBaseManagementAndBusinessRoutesRequireAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	for _, target := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/libraries"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/libraries/9/nodes"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/management"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/management/libraries"},
		{http.MethodPost, "/api/v1/projects/101/knowledge-base/management/libraries"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/management/libraries/9"},
		{http.MethodPut, "/api/v1/projects/101/knowledge-base/management/libraries/9"},
		{http.MethodDelete, "/api/v1/projects/101/knowledge-base/management/libraries/9"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/management/libraries/9/nodes"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/management/libraries/9/nodes/22"},
		{http.MethodPost, "/api/v1/projects/101/knowledge-base/management/import"},
		{http.MethodGet, "/api/v1/projects/101/knowledge-base/management/libraries/9/export"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(target.method, target.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", target.method, target.path, response.Code, response.Body.String())
		}
	}
}

func TestKnowledgeBaseManagementJSONRejectsUnauthorizedActions(t *testing.T) {
	handler := newKnowledgeBaseManagementTestHandler(newKnowledgeBaseManagementStub(), knowledgeBaseDeniedUser())
	for _, target := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/projects/12/knowledge-base/management", ""},
		{http.MethodPost, "/api/v1/projects/12/knowledge-base/management/libraries", `{"code":"X","name":"X"}`},
		{http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9", ""},
		{http.MethodPut, "/api/v1/projects/12/knowledge-base/management/libraries/9", `{"code":"X","name":"X","version":2}`},
		{http.MethodDelete, "/api/v1/projects/12/knowledge-base/management/libraries/9", ""},
		{http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/22", ""},
		{http.MethodPut, "/api/v1/projects/12/knowledge-base/management/departments/4/permissions", `{"knowledgeBaseIds":[9]}`},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, authorizedDictionaryRequest(target.method, target.path, target.body))
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "PERMISSION_DENIED") {
			t.Fatalf("%s %s: expected permission error, status=%d body=%s", target.method, target.path, response.Code, response.Body.String())
		}
	}
}

func TestKnowledgeBaseManagementListsAllLibrariesIncludingDisabled(t *testing.T) {
	handler := newKnowledgeBaseManagementTestHandler(newKnowledgeBaseManagementStub(), knowledgeBaseAdminUser())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	payload := decodeDictionaryJSON(t, response)
	data, _ := payload["data"].(map[string]any)
	libraries, _ := data["libraries"].([]any)
	if len(libraries) != 2 {
		t.Fatalf("management list must include disabled libraries: %#v", data["libraries"])
	}
	codes := []string{}
	for _, item := range libraries {
		library, _ := item.(map[string]any)
		codes = append(codes, library["code"].(string))
	}
	if strings.Join(codes, ",") != "VITAL,INACTIVE" {
		t.Fatalf("unexpected libraries: %v", codes)
	}
	departments, _ := data["departments"].([]any)
	types, _ := data["dictionaryTypes"].([]any)
	permissions, _ := data["permissions"].(map[string]any)
	if len(departments) != 2 || len(types) != 2 || permissions["update"] != true {
		t.Fatalf("workspace payload incomplete: %#v", data)
	}
}

func TestKnowledgeBaseManagementLibraryAndNodeCRUD(t *testing.T) {
	stub := newKnowledgeBaseManagementStub()
	handler := newKnowledgeBaseManagementTestHandler(stub, knowledgeBaseAdminUser())

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/12/knowledge-base/management/libraries", `{"code":"EXAM","name":"体格检查","description":"检查项","orderNum":3,"status":"0"}`))
	if create.Code != http.StatusCreated || stub.createdLibrary.Code != "EXAM" {
		t.Fatalf("create library failed: status=%d body=%s library=%#v", create.Code, create.Body.String(), stub.createdLibrary)
	}

	missingVersion := httptest.NewRecorder()
	handler.ServeHTTP(missingVersion, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/knowledge-base/management/libraries/9", `{"code":"VITAL","name":"生命体征"}`))
	if missingVersion.Code != http.StatusBadRequest || !strings.Contains(missingVersion.Body.String(), "更新必须携带有效 version") {
		t.Fatalf("missing version: status=%d body=%s", missingVersion.Code, missingVersion.Body.String())
	}

	conflict := httptest.NewRecorder()
	handler.ServeHTTP(conflict, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/knowledge-base/management/libraries/9", `{"code":"VITAL","name":"生命体征","version":1}`))
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), "数据已被其他用户修改，请刷新后重试") {
		t.Fatalf("conflict: status=%d body=%s", conflict.Code, conflict.Body.String())
	}

	update := httptest.NewRecorder()
	handler.ServeHTTP(update, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/knowledge-base/management/libraries/9", `{"code":"VITAL","name":"生命体征（修订）","version":2}`))
	if update.Code != http.StatusOK || stub.updatedLibrary.Name != "生命体征（修订）" || stub.updatedLibrary.Version != 3 {
		t.Fatalf("update library failed: status=%d body=%s library=%#v", update.Code, update.Body.String(), stub.updatedLibrary)
	}

	nodes := httptest.NewRecorder()
	handler.ServeHTTP(nodes, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes", ""))
	if nodes.Code != http.StatusOK {
		t.Fatalf("list nodes: status=%d body=%s", nodes.Code, nodes.Body.String())
	}
	payload := decodeDictionaryJSON(t, nodes)
	data, _ := payload["data"].(map[string]any)
	listed, _ := data["nodes"].([]any)
	if len(listed) != 2 {
		t.Fatalf("management node list must include disabled nodes and options: %#v", data)
	}
	second, _ := listed[1].(map[string]any)
	if second["status"] != "1" || len(second["options"].([]any)) != 2 {
		t.Fatalf("disabled node or options missing: %#v", second)
	}
	if data["optionEditLimit"] != float64(knowledgeBaseInlineOptionLimit) {
		t.Fatalf("option edit limit missing: %#v", data)
	}

	getLibrary := httptest.NewRecorder()
	handler.ServeHTTP(getLibrary, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9", ""))
	if getLibrary.Code != http.StatusOK {
		t.Fatalf("get library: status=%d body=%s", getLibrary.Code, getLibrary.Body.String())
	}
	libraryPayload := decodeDictionaryJSON(t, getLibrary)["data"].(map[string]any)
	if libraryPayload["code"] != "VITAL" || libraryPayload["name"] != "生命体征" {
		t.Fatalf("unexpected library: %#v", libraryPayload)
	}

	getNode := httptest.NewRecorder()
	handler.ServeHTTP(getNode, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/22", ""))
	if getNode.Code != http.StatusOK {
		t.Fatalf("get node: status=%d body=%s", getNode.Code, getNode.Body.String())
	}
	nodePayload := decodeDictionaryJSON(t, getNode)["data"].(map[string]any)
	if nodePayload["code"] != "CONSCIOUS" || len(nodePayload["options"].([]any)) != 2 {
		t.Fatalf("unexpected node: %#v", nodePayload)
	}

	createNode := httptest.NewRecorder()
	handler.ServeHTTP(createNode, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes", `{"code":"BP","name":"血压","valueType":"text","status":"0"}`))
	if createNode.Code != http.StatusCreated || stub.createdNode.Code != "BP" {
		t.Fatalf("create node failed: status=%d body=%s node=%#v", createNode.Code, createNode.Body.String(), stub.createdNode)
	}

	updateNode := httptest.NewRecorder()
	handler.ServeHTTP(updateNode, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/22", `{"code":"CONSCIOUS","name":"意识","valueType":"multiple","version":1,"options":[{"text":"清醒","value":"awake","orderNum":1,"status":"0"}]}`))
	if updateNode.Code != http.StatusOK || !strings.Contains(updateNode.Body.String(), "清醒") || len(stub.updatedNode.Options) != 1 {
		t.Fatalf("update node with options failed: status=%d body=%s node=%#v", updateNode.Code, updateNode.Body.String(), stub.updatedNode)
	}

	missingNode := httptest.NewRecorder()
	handler.ServeHTTP(missingNode, authorizedDictionaryRequest(http.MethodDelete, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/99", ""))
	if missingNode.Code != http.StatusNotFound || !strings.Contains(missingNode.Body.String(), "知识库、节点或部门不存在") {
		t.Fatalf("missing node: status=%d body=%s", missingNode.Code, missingNode.Body.String())
	}

	deleteNode := httptest.NewRecorder()
	handler.ServeHTTP(deleteNode, authorizedDictionaryRequest(http.MethodDelete, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/21", ""))
	if deleteNode.Code != http.StatusOK {
		t.Fatalf("delete node failed: status=%d body=%s", deleteNode.Code, deleteNode.Body.String())
	}

	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/12/knowledge-base/management/libraries", `{"code":"","name":""}`))
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), "知识库数据不完整或格式无效") {
		t.Fatalf("invalid library: status=%d body=%s", invalid.Code, invalid.Body.String())
	}
}

func TestKnowledgeBaseManagementDepartmentPermissions(t *testing.T) {
	stub := newKnowledgeBaseManagementStub()
	handler := newKnowledgeBaseManagementTestHandler(stub, knowledgeBaseAdminUser())
	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/departments/4/permissions", ""))
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"knowledgeBaseIds":[9]`) {
		t.Fatalf("list grants: status=%d body=%s", listed.Code, listed.Body.String())
	}
	saved := httptest.NewRecorder()
	handler.ServeHTTP(saved, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/knowledge-base/management/departments/4/permissions", `{"knowledgeBaseIds":[9,10]}`))
	if saved.Code != http.StatusOK || len(stub.lastIDs) != 2 || stub.lastIDs[1] != 10 {
		t.Fatalf("save grants: status=%d body=%s ids=%v", saved.Code, saved.Body.String(), stub.lastIDs)
	}
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/knowledge-base/management/departments/8/permissions", `{"knowledgeBaseIds":[9]}`))
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "知识库、节点或部门不存在") {
		t.Fatalf("missing department: status=%d body=%s", missing.Code, missing.Body.String())
	}
}

func TestKnowledgeBaseManagementImportRejectsInvalidExcel(t *testing.T) {
	handler := newKnowledgeBaseManagementTestHandler(newKnowledgeBaseManagementStub(), knowledgeBaseAdminUser())
	body, contentType := knowledgeBaseImportForm(t, "invalid.xlsx", []byte("not-an-excel"))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/knowledge-base/management/import", body)
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid excel: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestKnowledgeBaseManagementImportAndExportOptionsWorkbook(t *testing.T) {
	stub := newKnowledgeBaseManagementStub()
	handler := newKnowledgeBaseManagementTestHandler(stub, knowledgeBaseAdminUser())
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(buffer, "意识", []model.KnowledgeBaseNodeOption{{Text: "清醒", Value: "awake", Status: "0"}}); err != nil {
		t.Fatal(err)
	}
	body, contentType := knowledgeBaseImportForm(t, "意识-选项.xlsx", buffer.Bytes())
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/knowledge-base/management/import?unused=1", body)
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("Content-Type", contentType)
	// Form values knowledgeBaseId/nodeId need to be in multipart; append by rebuilding.
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || stub.importKind != knowledgebaseexcel.KindOptions {
		t.Fatalf("import options: status=%d body=%s kind=%s", response.Code, response.Body.String(), stub.importKind)
	}

	exported := httptest.NewRecorder()
	handler.ServeHTTP(exported, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/22/options/export", ""))
	if exported.Code != http.StatusOK || !strings.Contains(exported.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("export options: status=%d type=%s body=%s", exported.Code, exported.Header().Get("Content-Type"), exported.Body.String())
	}

	libraryExport := httptest.NewRecorder()
	handler.ServeHTTP(libraryExport, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/export", ""))
	if libraryExport.Code != http.StatusOK || !strings.Contains(libraryExport.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("export library: status=%d type=%s", libraryExport.Code, libraryExport.Header().Get("Content-Type"))
	}
}

func knowledgeBaseImportForm(t *testing.T, filename string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("knowledgeBaseId", "9"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("nodeId", "22"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}

func TestKnowledgeBaseNodeMutationJSONMarksOptionsProvided(t *testing.T) {
	var input model.KnowledgeBaseNodeMutation
	if err := json.Unmarshal([]byte(`{"code":"CONSCIOUS","name":"意识","valueType":"multiple","version":1,"options":[]}`), &input); err != nil {
		t.Fatal(err)
	}
	if !input.OptionsProvided || input.Options == nil {
		t.Fatalf("options field must set OptionsProvided: %#v", input)
	}
	var plain model.KnowledgeBaseNodeMutation
	if err := json.Unmarshal([]byte(`{"code":"TEMP","name":"体温","valueType":"number","version":1}`), &plain); err != nil {
		t.Fatal(err)
	}
	if plain.OptionsProvided {
		t.Fatalf("omitted options must not mark OptionsProvided: %#v", plain)
	}
}

func TestKnowledgeBaseManagementOmitsOptionsWhenOverEditLimit(t *testing.T) {
	stub := newKnowledgeBaseManagementStub()
	options := make([]model.KnowledgeBaseNodeOption, knowledgeBaseInlineOptionLimit+1)
	for index := range options {
		options[index] = model.KnowledgeBaseNodeOption{Text: "选项", Value: "v", Status: "0", OrderNum: index + 1}
	}
	stub.nodes[9] = []model.KnowledgeBaseNode{{
		ID: 40, ProjectID: 12, KnowledgeBaseID: 9, Code: "BIG", Name: "大选项", ValueType: "list",
		Status: "0", Version: 1, OptionCount: len(options), Options: options,
	}}
	handler := newKnowledgeBaseManagementTestHandler(stub, knowledgeBaseAdminUser())

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("list: status=%d body=%s", response.Code, response.Body.String())
	}
	data := decodeDictionaryJSON(t, response)["data"].(map[string]any)
	listed := data["nodes"].([]any)
	node := listed[0].(map[string]any)
	if node["optionsTruncated"] != true || node["optionCount"] != float64(knowledgeBaseInlineOptionLimit+1) {
		t.Fatalf("truncated flag missing: %#v", node)
	}
	if _, ok := node["options"]; ok {
		t.Fatalf("over-limit options should be omitted: %#v", node)
	}

	getNode := httptest.NewRecorder()
	handler.ServeHTTP(getNode, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/knowledge-base/management/libraries/9/nodes/40", ""))
	got := decodeDictionaryJSON(t, getNode)["data"].(map[string]any)
	if got["optionsTruncated"] != true {
		t.Fatalf("get node should also omit over-limit options: %#v", got)
	}
}
