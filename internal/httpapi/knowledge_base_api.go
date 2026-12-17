// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：knowledge_base_api.go
// 功能说明：负责知识库管理端 JSON 接口，覆盖目录、节点、部门授权和导入导出，且不改变业务只读查询契约。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-11-17 13:38:56 +0800
package httpapi

import (
	"bytes"
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/knowledgebaseexcel"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

type knowledgeBaseManagementStore interface {
	ListKnowledgeBases(ctx context.Context, projectID int64, activeOnly bool) ([]model.KnowledgeBase, error)
	GetKnowledgeBase(ctx context.Context, projectID, knowledgeBaseID int64) (model.KnowledgeBase, error)
	CreateKnowledgeBase(ctx context.Context, projectID, userID int64, input model.KnowledgeBase) (model.KnowledgeBase, error)
	UpdateKnowledgeBase(ctx context.Context, projectID, knowledgeBaseID, userID int64, input model.KnowledgeBase) (model.KnowledgeBase, error)
	DeleteKnowledgeBase(ctx context.Context, projectID, knowledgeBaseID int64) error
	ListKnowledgeBaseNodes(ctx context.Context, projectID, knowledgeBaseID int64, activeOnly bool) ([]model.KnowledgeBaseNode, error)
	GetKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, nodeID int64) (model.KnowledgeBaseNode, error)
	CreateKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, userID int64, input model.KnowledgeBaseNodeMutation) (model.KnowledgeBaseNode, error)
	UpdateKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, nodeID, userID int64, input model.KnowledgeBaseNodeMutation) (model.KnowledgeBaseNode, error)
	DeleteKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, nodeID int64) error
	DepartmentKnowledgeBaseIDs(ctx context.Context, projectID, departmentID int64) (map[int64]bool, error)
	SetDepartmentKnowledgeBases(ctx context.Context, projectID, departmentID, userID int64, knowledgeBaseIDs []int64) error
	ListKnowledgeBaseDictionaryTypes(ctx context.Context) ([]string, error)
	ListDepartments(ctx context.Context, projectID int64) ([]model.Department, error)
	ImportKnowledgeBasePackage(ctx context.Context, projectID, knowledgeBaseID, userID int64, pkg model.KnowledgeBaseImportPackage) (model.KnowledgeBaseImportResult, error)
	ImportKnowledgeBaseOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID, userID int64, nodeName, suggestedCode string, options []model.KnowledgeBaseNodeOption) (model.KnowledgeBaseImportResult, error)
}

type knowledgeBaseDepartmentPermissionsInput struct {
	KnowledgeBaseIDs []int64 `json:"knowledgeBaseIds"`
}

// registerKnowledgeBaseManagementRoutes 注册知识库管理端 JSON 接口，路径与业务只读 GET 隔离。
func (s *Server) registerKnowledgeBaseManagementRoutes(project chi.Router) {
	// GET /knowledge-base/management：加载知识库管理页所需的目录、部门和权限。
	project.Get("/knowledge-base/management", s.apiProjectKnowledgeBaseManagement)
	// GET /knowledge-base/management/libraries：列出项目下全部知识库目录，含停用项。
	project.Get("/knowledge-base/management/libraries", s.apiProjectKnowledgeBaseManagementLibraries)
	// POST /knowledge-base/management/libraries：创建知识库目录。
	project.Post("/knowledge-base/management/libraries", s.apiProjectKnowledgeBaseManagementLibraries)
	// POST /knowledge-base/management/import：导入知识库或节点选项 Excel。
	project.Post("/knowledge-base/management/import", s.apiProjectKnowledgeBaseManagementImport)
	// GET /knowledge-base/management/libraries/{knowledgeBaseId}：查询知识库目录。
	project.Get("/knowledge-base/management/libraries/{knowledgeBaseId}", s.apiProjectKnowledgeBaseManagementLibrary)
	// PUT /knowledge-base/management/libraries/{knowledgeBaseId}：更新知识库目录。
	project.Put("/knowledge-base/management/libraries/{knowledgeBaseId}", s.apiProjectKnowledgeBaseManagementLibrary)
	// DELETE /knowledge-base/management/libraries/{knowledgeBaseId}：删除知识库目录。
	project.Delete("/knowledge-base/management/libraries/{knowledgeBaseId}", s.apiProjectKnowledgeBaseManagementLibrary)
	// GET /knowledge-base/management/libraries/{knowledgeBaseId}/export：导出知识库目录 Excel。
	project.Get("/knowledge-base/management/libraries/{knowledgeBaseId}/export", s.apiProjectKnowledgeBaseManagementLibraryExport)
	// GET /knowledge-base/management/libraries/{knowledgeBaseId}/nodes：列出知识库全部节点，含停用项和选项。
	project.Get("/knowledge-base/management/libraries/{knowledgeBaseId}/nodes", s.apiProjectKnowledgeBaseManagementNodes)
	// POST /knowledge-base/management/libraries/{knowledgeBaseId}/nodes：创建知识库节点。
	project.Post("/knowledge-base/management/libraries/{knowledgeBaseId}/nodes", s.apiProjectKnowledgeBaseManagementNodes)
	// GET /knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}：查询知识库节点。
	project.Get("/knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}", s.apiProjectKnowledgeBaseManagementNode)
	// PUT /knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}：更新知识库节点。
	project.Put("/knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}", s.apiProjectKnowledgeBaseManagementNode)
	// DELETE /knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}：删除知识库节点。
	project.Delete("/knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}", s.apiProjectKnowledgeBaseManagementNode)
	// GET /knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}/options/export：导出节点选项 Excel。
	project.Get("/knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}/options/export", s.apiProjectKnowledgeBaseManagementNodeOptionsExport)
	// GET /knowledge-base/management/departments/{departmentId}/permissions：读取部门已授权的知识库。
	project.Get("/knowledge-base/management/departments/{departmentId}/permissions", s.apiProjectKnowledgeBaseManagementDepartmentPermissions)
	// PUT /knowledge-base/management/departments/{departmentId}/permissions：保存部门知识库授权。
	project.Put("/knowledge-base/management/departments/{departmentId}/permissions", s.apiProjectKnowledgeBaseManagementDepartmentPermissions)
}

// apiProjectKnowledgeBaseManagement 返回知识库管理页所需的目录、部门、字典类型和当前用户权限。
func (s *Server) apiProjectKnowledgeBaseManagement(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "read")
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	libraries, err := dataStore.ListKnowledgeBases(r.Context(), projectID, false)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库加载失败")
		return
	}
	departments, err := dataStore.ListDepartments(r.Context(), projectID)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "部门加载失败")
		return
	}
	dictionaryTypes, err := dataStore.ListKnowledgeBaseDictionaryTypes(r.Context())
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "系统字典加载失败")
		return
	}
	payload := map[string]any{
		"libraries":       libraries,
		"departments":     departmentsAssignableByUser(user, projectID, departments),
		"dictionaryTypes": dictionaryTypes,
		"permissions":     knowledgeBaseManagementPermissions(user, projectID),
	}
	if departmentID := int64Value(r.URL.Query().Get("departmentId")); departmentID > 0 {
		grants, grantErr := dataStore.DepartmentKnowledgeBaseIDs(r.Context(), projectID, departmentID)
		if grantErr != nil {
			s.writeKnowledgeBaseManagementAPIError(w, grantErr, "部门知识库权限加载失败")
			return
		}
		payload["departmentId"] = departmentID
		payload["knowledgeBaseIds"] = knowledgeBaseIDList(grants)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": payload})
}

// apiProjectKnowledgeBaseManagementLibraries 处理知识库目录的列表或创建请求。
func (s *Server) apiProjectKnowledgeBaseManagementLibraries(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.apiProjectKnowledgeBaseManagementListLibraries(w, r)
		return
	}
	s.apiProjectKnowledgeBaseManagementCreateLibrary(w, r)
}

// apiProjectKnowledgeBaseManagementListLibraries 列出项目下全部知识库目录，包含停用项。
func (s *Server) apiProjectKnowledgeBaseManagementListLibraries(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "read")
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	libraries, err := dataStore.ListKnowledgeBases(r.Context(), projectID, false)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库加载失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"libraries":   libraries,
		"permissions": knowledgeBaseManagementPermissions(user, projectID),
	}})
}

// apiProjectKnowledgeBaseManagementCreateLibrary 创建知识库目录。
func (s *Server) apiProjectKnowledgeBaseManagementCreateLibrary(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "create")
	if !ok {
		return
	}
	input, ok := s.decodeKnowledgeBaseLibraryMutation(w, r, false)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	created, err := dataStore.CreateKnowledgeBase(r.Context(), projectID, user.ID, input)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "创建知识库失败")
		return
	}
	s.audit(r, user, "knowledge-base", "create", "创建知识库")
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
}

// apiProjectKnowledgeBaseManagementLibrary 查询、更新或删除知识库目录。
func (s *Server) apiProjectKnowledgeBaseManagementLibrary(w http.ResponseWriter, r *http.Request) {
	action := "update"
	switch r.Method {
	case http.MethodDelete:
		action = "delete"
	case http.MethodGet:
		action = "read"
	}
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, action)
	if !ok {
		return
	}
	knowledgeBaseID, ok := positiveKnowledgeBaseID(w, r, s)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		library, err := dataStore.GetKnowledgeBase(r.Context(), projectID, knowledgeBaseID)
		if err != nil {
			s.writeKnowledgeBaseManagementAPIError(w, err, "知识库、节点或部门不存在")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": library})
		return
	}
	if r.Method == http.MethodDelete {
		if err := dataStore.DeleteKnowledgeBase(r.Context(), projectID, knowledgeBaseID); err != nil {
			s.writeKnowledgeBaseManagementAPIError(w, err, "删除知识库失败")
			return
		}
		s.audit(r, user, "knowledge-base", "delete", "删除知识库")
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "删除成功"})
		return
	}
	input, ok := s.decodeKnowledgeBaseLibraryMutation(w, r, true)
	if !ok {
		return
	}
	updated, err := dataStore.UpdateKnowledgeBase(r.Context(), projectID, knowledgeBaseID, user.ID, input)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "更新知识库失败")
		return
	}
	s.audit(r, user, "knowledge-base", "update", "更新知识库")
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": updated})
}

// apiProjectKnowledgeBaseManagementNodes 处理知识库节点的列表或创建请求。
func (s *Server) apiProjectKnowledgeBaseManagementNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.apiProjectKnowledgeBaseManagementListNodes(w, r)
		return
	}
	s.apiProjectKnowledgeBaseManagementCreateNode(w, r)
}

// apiProjectKnowledgeBaseManagementListNodes 列出指定知识库的全部节点，包含停用项和选项。
func (s *Server) apiProjectKnowledgeBaseManagementListNodes(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.knowledgeBaseManagementAPIContext(w, r, "read")
	if !ok {
		return
	}
	knowledgeBaseID, ok := positiveKnowledgeBaseID(w, r, s)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	library, err := dataStore.GetKnowledgeBase(r.Context(), projectID, knowledgeBaseID)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库、节点或部门不存在")
		return
	}
	nodes, err := dataStore.ListKnowledgeBaseNodes(r.Context(), projectID, knowledgeBaseID, false)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库节点加载失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"knowledgeBase":   library,
		"nodes":           limitKnowledgeBaseManagementNodeOptions(nodes),
		"optionEditLimit": knowledgeBaseInlineOptionLimit,
	}})
}

// apiProjectKnowledgeBaseManagementCreateNode 创建知识库节点。
func (s *Server) apiProjectKnowledgeBaseManagementCreateNode(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "create")
	if !ok {
		return
	}
	knowledgeBaseID, ok := positiveKnowledgeBaseID(w, r, s)
	if !ok {
		return
	}
	input, ok := s.decodeKnowledgeBaseNodeMutation(w, r, false)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	created, err := dataStore.CreateKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, user.ID, input)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "创建知识库节点失败")
		return
	}
	s.audit(r, user, "knowledge-base", "create", "创建知识库节点")
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
}

// apiProjectKnowledgeBaseManagementNode 查询、更新或删除知识库节点。
func (s *Server) apiProjectKnowledgeBaseManagementNode(w http.ResponseWriter, r *http.Request) {
	action := "update"
	switch r.Method {
	case http.MethodDelete:
		action = "delete"
	case http.MethodGet:
		action = "read"
	}
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, action)
	if !ok {
		return
	}
	knowledgeBaseID, ok := positiveKnowledgeBaseID(w, r, s)
	if !ok {
		return
	}
	nodeID, ok := positiveKnowledgeBaseNodeID(w, r, s)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		node, err := dataStore.GetKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID)
		if err != nil {
			s.writeKnowledgeBaseManagementAPIError(w, err, "知识库、节点或部门不存在")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": limitKnowledgeBaseManagementNode(node)})
		return
	}
	if r.Method == http.MethodDelete {
		if err := dataStore.DeleteKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID); err != nil {
			s.writeKnowledgeBaseManagementAPIError(w, err, "删除知识库节点失败")
			return
		}
		s.audit(r, user, "knowledge-base", "delete", "删除知识库节点")
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "删除成功"})
		return
	}
	input, ok := s.decodeKnowledgeBaseNodeMutation(w, r, true)
	if !ok {
		return
	}
	updated, err := dataStore.UpdateKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID, user.ID, input)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "更新知识库节点失败")
		return
	}
	s.audit(r, user, "knowledge-base", "update", "更新知识库节点")
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": updated})
}

// apiProjectKnowledgeBaseManagementDepartmentPermissions 读取或保存部门知识库授权。
func (s *Server) apiProjectKnowledgeBaseManagementDepartmentPermissions(w http.ResponseWriter, r *http.Request) {
	action := "read"
	if r.Method == http.MethodPut {
		action = "update"
	}
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, action)
	if !ok {
		return
	}
	departmentID := int64Value(chi.URLParam(r, "departmentId"))
	if departmentID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "部门 ID 无效")
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		grants, err := dataStore.DepartmentKnowledgeBaseIDs(r.Context(), projectID, departmentID)
		if err != nil {
			s.writeKnowledgeBaseManagementAPIError(w, err, "部门知识库权限加载失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"departmentId":     departmentID,
			"knowledgeBaseIds": knowledgeBaseIDList(grants),
		}})
		return
	}
	var input knowledgeBaseDepartmentPermissionsInput
	if err := httpresponse.DecodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := dataStore.SetDepartmentKnowledgeBases(r.Context(), projectID, departmentID, user.ID, input.KnowledgeBaseIDs); err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "保存部门知识库权限失败")
		return
	}
	s.audit(r, user, "knowledge-base", "update", "更新部门知识库权限")
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "部门知识库权限保存成功", "data": map[string]any{
		"departmentId":     departmentID,
		"knowledgeBaseIds": input.KnowledgeBaseIDs,
	}})
}

// apiProjectKnowledgeBaseManagementImport 导入知识库目录包或节点选项 Excel，规则与 HTML 页一致。
func (s *Server) apiProjectKnowledgeBaseManagementImport(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "update")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, knowledgeBaseExcelMaxRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Excel 上传内容过大或格式无效")
		return
	}
	knowledgeBaseID := int64Value(r.FormValue("knowledgeBaseId"))
	nodeID := int64Value(r.FormValue("nodeId"))
	headers := r.MultipartForm.File["file"]
	if len(headers) == 0 || len(headers) > knowledgeBaseExcelMaxFiles {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("请选择 1 到 %d 个 XLSX 文件", knowledgeBaseExcelMaxFiles))
		return
	}
	files := make([]knowledgebaseexcel.File, 0, len(headers))
	for _, header := range headers {
		if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("仅支持 XLSX 文件: %s", header.Filename))
			return
		}
		file, err := header.Open()
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "读取上传文件失败")
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(file, knowledgeBaseExcelMaxFileBytes+1))
		file.Close()
		if readErr != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "读取上传文件失败")
			return
		}
		if len(data) > knowledgeBaseExcelMaxFileBytes {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("文件超过 32 MB: %s", header.Filename))
			return
		}
		files = append(files, knowledgebaseexcel.File{Name: header.Filename, Data: data})
	}
	imports, err := knowledgebaseexcel.ParseFiles(files)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if len(imports) > 1 && !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", "create", projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "批量导入需要新增知识库权限")
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	totalNodes := 0
	totalOptions := 0
	lastResult := model.KnowledgeBaseImportResult{}
	for _, imported := range imports {
		targetKnowledgeBaseID := int64(0)
		targetNodeID := int64(0)
		if len(imports) == 1 {
			targetKnowledgeBaseID = knowledgeBaseID
			targetNodeID = nodeID
		}
		if imported.ForceNewLibrary {
			targetKnowledgeBaseID = 0
			targetNodeID = 0
		}
		needsCreatePermission := targetKnowledgeBaseID == 0 || (imported.Kind == knowledgebaseexcel.KindOptions && targetNodeID == 0)
		if needsCreatePermission && !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", "create", projectID) {
			s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有新增知识库或节点的权限")
			return
		}
		var result model.KnowledgeBaseImportResult
		if imported.Kind == knowledgebaseexcel.KindLibrary {
			result, err = dataStore.ImportKnowledgeBasePackage(r.Context(), projectID, targetKnowledgeBaseID, user.ID, imported.Package)
		} else {
			result, err = dataStore.ImportKnowledgeBaseOptions(r.Context(), projectID, targetKnowledgeBaseID, targetNodeID, user.ID, imported.SheetName, imported.SuggestedCode, imported.Options)
		}
		if err != nil {
			s.writeKnowledgeBaseManagementAPIError(w, err, "导入知识库失败")
			return
		}
		lastResult = result
		totalNodes += result.NodeCount
		totalOptions += result.OptionCount
	}
	s.audit(r, user, "knowledge-base", "import", fmt.Sprintf("Excel 导入：%d 个节点，%d 个选项", totalNodes, totalOptions))
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": fmt.Sprintf("Excel 导入成功：%d 组 Excel 数据，%d 个节点，%d 个选项", len(imports), totalNodes, totalOptions),
		"data":    lastResult,
	})
}

// apiProjectKnowledgeBaseManagementLibraryExport 导出知识库目录及全部节点选项 Excel。
func (s *Server) apiProjectKnowledgeBaseManagementLibraryExport(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "read")
	if !ok {
		return
	}
	knowledgeBaseID, ok := positiveKnowledgeBaseID(w, r, s)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	library, err := dataStore.GetKnowledgeBase(r.Context(), projectID, knowledgeBaseID)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库不存在")
		return
	}
	nodes, err := dataStore.ListKnowledgeBaseNodes(r.Context(), projectID, knowledgeBaseID, false)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库导出失败")
		return
	}
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportLibrary(buffer, library, nodes); err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库导出失败")
		return
	}
	s.audit(r, user, "knowledge-base", "export", "导出知识库 Excel")
	writeKnowledgeBaseExcelDownload(w, knowledgeBaseExcelFilename(library.Name, "知识库"), buffer.Bytes())
}

// apiProjectKnowledgeBaseManagementNodeOptionsExport 导出指定节点的选项 Excel。
func (s *Server) apiProjectKnowledgeBaseManagementNodeOptionsExport(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseManagementAPIContext(w, r, "read")
	if !ok {
		return
	}
	knowledgeBaseID, ok := positiveKnowledgeBaseID(w, r, s)
	if !ok {
		return
	}
	nodeID, ok := positiveKnowledgeBaseNodeID(w, r, s)
	if !ok {
		return
	}
	dataStore := s.knowledgeBaseManagementDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "知识库数据存储不可用")
		return
	}
	node, err := dataStore.GetKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID)
	if err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "知识库节点不存在")
		return
	}
	if !knowledgeBaseNodeSupportsOptions(node.ValueType) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "当前节点不支持选项导出")
		return
	}
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(buffer, node.Name, node.Options); err != nil {
		s.writeKnowledgeBaseManagementAPIError(w, err, "节点选项导出失败")
		return
	}
	s.audit(r, user, "knowledge-base", "export", "导出知识库节点选项 Excel")
	writeKnowledgeBaseExcelDownload(w, knowledgeBaseExcelFilename(node.Name, "选项"), buffer.Bytes())
}

// knowledgeBaseManagementAPIContext 解析项目与登录用户，并校验知识库管理操作权限。
func (s *Server) knowledgeBaseManagementAPIContext(w http.ResponseWriter, r *http.Request, action string) (int64, model.User, bool) {
	projectID, user, ok := s.knowledgeBaseReadContext(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", action, projectID) {
		message := "没有执行该操作的权限"
		if action == "update" && strings.HasSuffix(r.URL.Path, "/import") {
			message = "没有执行导入的权限"
		}
		if action == "read" && strings.HasSuffix(r.URL.Path, "/export") {
			message = "没有导出知识库的权限"
		}
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", message)
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// knowledgeBaseManagementDataStore 返回知识库管理存储实现，测试可注入替代实现。
func (s *Server) knowledgeBaseManagementDataStore() knowledgeBaseManagementStore {
	if s != nil && s.knowledgeBaseManagementAPI != nil {
		return s.knowledgeBaseManagementAPI
	}
	if s == nil || s.store == nil {
		return nil
	}
	return s.store
}

// decodeKnowledgeBaseLibraryMutation 解码知识库目录变更请求。更新必须携带有效 version。
func (s *Server) decodeKnowledgeBaseLibraryMutation(w http.ResponseWriter, r *http.Request, requireVersion bool) (model.KnowledgeBase, bool) {
	var input model.KnowledgeBase
	if err := httpresponse.DecodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return model.KnowledgeBase{}, false
	}
	if requireVersion && input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "更新必须携带有效 version")
		return model.KnowledgeBase{}, false
	}
	return input, true
}

// decodeKnowledgeBaseNodeMutation 解码知识库节点变更请求。更新必须携带有效 version。
func (s *Server) decodeKnowledgeBaseNodeMutation(w http.ResponseWriter, r *http.Request, requireVersion bool) (model.KnowledgeBaseNodeMutation, bool) {
	var input model.KnowledgeBaseNodeMutation
	if err := httpresponse.DecodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return model.KnowledgeBaseNodeMutation{}, false
	}
	if requireVersion && input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "更新必须携带有效 version")
		return model.KnowledgeBaseNodeMutation{}, false
	}
	return input, true
}

// writeKnowledgeBaseManagementAPIError 将知识库存储错误映射为与 HTML 变更页一致的 JSON 错误响应。
func (s *Server) writeKnowledgeBaseManagementAPIError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrInvalidKnowledgeBase):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", knowledgeBaseMutationError(err))
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", knowledgeBaseMutationError(err))
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "VERSION_CONFLICT", knowledgeBaseMutationError(err))
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// knowledgeBaseManagementPermissions 返回当前用户在指定项目的知识库权限位。
func knowledgeBaseManagementPermissions(user model.User, projectID int64) map[string]bool {
	permissions := resourcePermissionsForProject(user, "knowledge-base", projectID)
	return map[string]bool{"read": permissions.Read, "create": permissions.Create, "update": permissions.Update, "delete": permissions.Delete}
}

// knowledgeBaseIDList 将部门授权映射转换为稳定有序的知识库 ID 列表。
func knowledgeBaseIDList(grants map[int64]bool) []int64 {
	ids := make([]int64, 0, len(grants))
	for id, allowed := range grants {
		if allowed && id > 0 {
			ids = append(ids, id)
		}
	}
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] < ids[i] {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	return ids
}

// positiveKnowledgeBaseID 解析路径中的知识库 ID。
func positiveKnowledgeBaseID(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	id := int64Value(chi.URLParam(r, "knowledgeBaseId"))
	if id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "知识库 ID 无效")
		return 0, false
	}
	return id, true
}

// positiveKnowledgeBaseNodeID 解析路径中的知识库节点 ID。
func positiveKnowledgeBaseNodeID(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	id := int64Value(chi.URLParam(r, "nodeId"))
	if id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "知识库节点 ID 无效")
		return 0, false
	}
	return id, true
}

// limitKnowledgeBaseManagementNodeOptions 在超过页面编辑上限时省略选项，避免管理页用残缺选项覆盖原数据。
func limitKnowledgeBaseManagementNodeOptions(nodes []model.KnowledgeBaseNode) []model.KnowledgeBaseNode {
	for index := range nodes {
		nodes[index] = limitKnowledgeBaseManagementNode(nodes[index])
	}
	return nodes
}

// limitKnowledgeBaseManagementNode 标记并清空超过页面编辑上限的节点选项。
func limitKnowledgeBaseManagementNode(node model.KnowledgeBaseNode) model.KnowledgeBaseNode {
	count := node.OptionCount
	if count < len(node.Options) {
		count = len(node.Options)
		node.OptionCount = count
	}
	if count > knowledgeBaseInlineOptionLimit {
		node.Options = nil
		node.OptionsTruncated = true
	}
	return node
}
