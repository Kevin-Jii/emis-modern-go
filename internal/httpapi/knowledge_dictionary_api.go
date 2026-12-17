// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：knowledge_dictionary_api.go
// 功能说明：负责手术字典和疾病字典的平台 JSON 列表、筛选、分页、CRUD 以及导入导出接口。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-11-16 23:59:14 +0800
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
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type knowledgeDictionaryStore interface {
	EnsureKnowledgeDictionary(ctx context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error)
	ResolveKnowledgeDictionary(ctx context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error)
	ListKnowledgeDictionaryEntries(ctx context.Context, projectID int64, baseCode, nodeCode string, query model.KnowledgeDictionaryQuery) (model.KnowledgeDictionaryPage, error)
	GetKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, entryID int64) (model.KnowledgeDictionaryEntry, error)
	CreateKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, input model.KnowledgeDictionaryMutation) (model.KnowledgeDictionaryEntry, error)
	UpdateKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, entryID int64, input model.KnowledgeDictionaryMutation) (model.KnowledgeDictionaryEntry, error)
	DeleteKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, entryID int64) error
	ImportKnowledgeBaseOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID, userID int64, nodeName, suggestedCode string, options []model.KnowledgeBaseNodeOption) (model.KnowledgeBaseImportResult, error)
	ListKnowledgeBaseNodeOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID int64, activeOnly bool, limit int) ([]model.KnowledgeBaseNodeOption, error)
}

// registerKnowledgeDictionaryRoutes 注册手术字典和疾病字典的项目级 JSON 接口。
func (s *Server) registerKnowledgeDictionaryRoutes(project chi.Router) {
	// GET /surgery-dictionary：分页查询手术字典。
	project.Get("/surgery-dictionary", s.apiProjectSurgeryDictionary)
	// POST /surgery-dictionary：创建手术字典条目。
	project.Post("/surgery-dictionary", s.apiProjectSurgeryDictionary)
	// POST /surgery-dictionary/import：导入手术字典 Excel。
	project.Post("/surgery-dictionary/import", s.apiProjectSurgeryDictionaryImport)
	// GET /surgery-dictionary/export：导出手术字典 Excel。
	project.Get("/surgery-dictionary/export", s.apiProjectSurgeryDictionaryExport)
	// GET /surgery-dictionary/{entryId}：查询手术字典条目。
	project.Get("/surgery-dictionary/{entryId}", s.apiProjectSurgeryDictionaryEntry)
	// PUT /surgery-dictionary/{entryId}：更新手术字典条目。
	project.Put("/surgery-dictionary/{entryId}", s.apiProjectSurgeryDictionaryEntry)
	// DELETE /surgery-dictionary/{entryId}：删除手术字典条目。
	project.Delete("/surgery-dictionary/{entryId}", s.apiProjectSurgeryDictionaryEntry)

	// GET /disease-dictionary：分页查询疾病字典。
	project.Get("/disease-dictionary", s.apiProjectDiseaseDictionary)
	// POST /disease-dictionary：创建疾病字典条目。
	project.Post("/disease-dictionary", s.apiProjectDiseaseDictionary)
	// POST /disease-dictionary/import：导入疾病字典 Excel。
	project.Post("/disease-dictionary/import", s.apiProjectDiseaseDictionaryImport)
	// GET /disease-dictionary/export：导出疾病字典 Excel。
	project.Get("/disease-dictionary/export", s.apiProjectDiseaseDictionaryExport)
	// GET /disease-dictionary/{entryId}：查询疾病字典条目。
	project.Get("/disease-dictionary/{entryId}", s.apiProjectDiseaseDictionaryEntry)
	// PUT /disease-dictionary/{entryId}：更新疾病字典条目。
	project.Put("/disease-dictionary/{entryId}", s.apiProjectDiseaseDictionaryEntry)
	// DELETE /disease-dictionary/{entryId}：删除疾病字典条目。
	project.Delete("/disease-dictionary/{entryId}", s.apiProjectDiseaseDictionaryEntry)
}

// apiProjectSurgeryDictionary 处理手术字典集合接口请求。
func (s *Server) apiProjectSurgeryDictionary(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionary(w, r, surgeryDictionaryDefinition)
}

// apiProjectDiseaseDictionary 处理疾病字典集合接口请求。
func (s *Server) apiProjectDiseaseDictionary(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionary(w, r, diseaseDictionaryDefinition)
}

// apiProjectSurgeryDictionaryEntry 处理手术字典条目更新或删除请求。
func (s *Server) apiProjectSurgeryDictionaryEntry(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionaryEntry(w, r, surgeryDictionaryDefinition)
}

// apiProjectDiseaseDictionaryEntry 处理疾病字典条目更新或删除请求。
func (s *Server) apiProjectDiseaseDictionaryEntry(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionaryEntry(w, r, diseaseDictionaryDefinition)
}

// apiProjectSurgeryDictionaryImport 处理手术字典 Excel 导入请求。
func (s *Server) apiProjectSurgeryDictionaryImport(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionaryImport(w, r, surgeryDictionaryDefinition)
}

// apiProjectDiseaseDictionaryImport 处理疾病字典 Excel 导入请求。
func (s *Server) apiProjectDiseaseDictionaryImport(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionaryImport(w, r, diseaseDictionaryDefinition)
}

// apiProjectSurgeryDictionaryExport 处理手术字典 Excel 导出请求。
func (s *Server) apiProjectSurgeryDictionaryExport(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionaryExport(w, r, surgeryDictionaryDefinition)
}

// apiProjectDiseaseDictionaryExport 处理疾病字典 Excel 导出请求。
func (s *Server) apiProjectDiseaseDictionaryExport(w http.ResponseWriter, r *http.Request) {
	s.apiProjectKnowledgeDictionaryExport(w, r, diseaseDictionaryDefinition)
}

// apiProjectKnowledgeDictionary 处理知识库字典集合接口，完成列表查询或条目创建。
func (s *Server) apiProjectKnowledgeDictionary(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	if r.Method == http.MethodGet {
		s.apiProjectKnowledgeDictionaryList(w, r, definition)
		return
	}
	s.apiProjectKnowledgeDictionaryCreate(w, r, definition)
}

// apiProjectKnowledgeDictionaryList 查询知识库字典条目，支持关键词、状态筛选和分页。
func (s *Server) apiProjectKnowledgeDictionaryList(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	projectID, _, ok := s.knowledgeDictionaryAPIContext(w, r, definition, "read")
	if !ok {
		return
	}
	dataStore, ok := s.prepareKnowledgeDictionaryStore(w, r, definition, projectID, "list", definition.Title+"加载失败")
	if !ok {
		return
	}
	page, err := dataStore.ListKnowledgeDictionaryEntries(r.Context(), projectID, definition.BaseCode, definition.NodeCode, knowledgeDictionaryQueryFromRequest(r))
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "list", definition.Title+"加载失败")
		return
	}
	page.TotalPages = knowledgeDictionaryTotalPages(page.Total, page.PageSize)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": s.knowledgeDictionaryPageResponse(r, projectID, definition, page)})
}

// apiProjectKnowledgeDictionaryCreate 创建知识库字典条目。
func (s *Server) apiProjectKnowledgeDictionaryCreate(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	projectID, user, ok := s.knowledgeDictionaryAPIContext(w, r, definition, "create")
	if !ok {
		return
	}
	input, ok := s.decodeKnowledgeDictionaryMutation(w, r, false)
	if !ok {
		return
	}
	dataStore, ok := s.prepareKnowledgeDictionaryStore(w, r, definition, projectID, "create", "创建字典条目失败")
	if !ok {
		return
	}
	created, err := dataStore.CreateKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, input)
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "create", "创建字典条目失败")
		return
	}
	s.audit(r, user, definition.Resource, "create", "新增"+definition.Title+"条目 "+created.Code)
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
}

// apiProjectKnowledgeDictionaryEntry 查询、更新或删除知识库字典条目。
func (s *Server) apiProjectKnowledgeDictionaryEntry(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	action := "update"
	switch r.Method {
	case http.MethodDelete:
		action = "delete"
	case http.MethodGet:
		action = "read"
	}
	projectID, user, ok := s.knowledgeDictionaryAPIContext(w, r, definition, action)
	if !ok {
		return
	}
	entryID, ok := positiveKnowledgeDictionaryEntryID(w, r, s)
	if !ok {
		return
	}
	dataStore := s.knowledgeDictionaryDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", definition.Title+"数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		entry, err := dataStore.GetKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, entryID)
		if err != nil {
			s.writeKnowledgeDictionaryAPIError(w, err, definition, "get", "字典条目不存在或已被删除")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": entry})
		return
	}
	if r.Method == http.MethodDelete {
		if err := dataStore.DeleteKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, entryID); err != nil {
			s.writeKnowledgeDictionaryAPIError(w, err, definition, "delete", "删除字典条目失败")
			return
		}
		s.audit(r, user, definition.Resource, "delete", "删除"+definition.Title+"条目")
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "删除成功"})
		return
	}
	input, ok := s.decodeKnowledgeDictionaryMutation(w, r, true)
	if !ok {
		return
	}
	updated, err := dataStore.UpdateKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, entryID, input)
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "update", "更新字典条目失败")
		return
	}
	s.audit(r, user, definition.Resource, "update", "更新"+definition.Title+"条目 "+updated.Code)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": updated})
}

// apiProjectKnowledgeDictionaryImport 导入知识库字典 Excel，仅接受当前字典页面导出的单表选项格式。
func (s *Server) apiProjectKnowledgeDictionaryImport(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	projectID, user, ok := s.knowledgeDictionaryAPIContext(w, r, definition, "update")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, knowledgeBaseExcelMaxRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Excel 上传内容过大或格式无效")
		return
	}
	headers := r.MultipartForm.File["file"]
	if len(headers) != 1 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请选择一个 XLSX 文件")
		return
	}
	header := headers[0]
	if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "仅支持 XLSX 文件")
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
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "文件超过 32 MB")
		return
	}
	imported, err := knowledgebaseexcel.Parse(bytes.NewReader(data), header.Filename)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if imported.Kind != knowledgebaseexcel.KindOptions {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请使用当前字典页面导出的单表 Excel 格式")
		return
	}
	dataStore, ok := s.prepareKnowledgeDictionaryStore(w, r, definition, projectID, "import", definition.Title+"尚未初始化")
	if !ok {
		return
	}
	library, node, err := dataStore.ResolveKnowledgeDictionary(r.Context(), projectID, definition.BaseCode, definition.NodeCode)
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "import", definition.Title+"尚未初始化")
		return
	}
	result, err := dataStore.ImportKnowledgeBaseOptions(r.Context(), projectID, library.ID, node.ID, user.ID, definition.Title, definition.NodeCode, imported.Options)
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "import", "导入字典失败")
		return
	}
	s.audit(r, user, definition.Resource, "import", fmt.Sprintf("导入%s Excel：%d 条", definition.Title, result.OptionCount))
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": fmt.Sprintf("Excel 导入成功：%d 条记录", result.OptionCount), "data": result,
	})
}

// apiProjectKnowledgeDictionaryExport 导出知识库字典 Excel。
func (s *Server) apiProjectKnowledgeDictionaryExport(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	projectID, user, ok := s.knowledgeDictionaryAPIContext(w, r, definition, "read")
	if !ok {
		return
	}
	dataStore, ok := s.prepareKnowledgeDictionaryStore(w, r, definition, projectID, "export", definition.Title+"尚未初始化")
	if !ok {
		return
	}
	_, node, err := dataStore.ResolveKnowledgeDictionary(r.Context(), projectID, definition.BaseCode, definition.NodeCode)
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "export", definition.Title+"尚未初始化")
		return
	}
	options, err := dataStore.ListKnowledgeBaseNodeOptions(r.Context(), projectID, node.KnowledgeBaseID, node.ID, false, 0)
	if err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "export", definition.Title+"导出失败")
		return
	}
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(buffer, definition.Title, options); err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, "export", definition.Title+"导出失败")
		return
	}
	s.audit(r, user, definition.Resource, "export", "导出"+definition.Title+" Excel")
	writeKnowledgeBaseExcelDownload(w, knowledgeBaseExcelFilename(definition.Title, "数据"), buffer.Bytes())
}

// knowledgeDictionaryAPIContext 解析项目、登录用户，并校验知识库字典操作权限。
func (s *Server) knowledgeDictionaryAPIContext(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition, action string) (int64, model.User, bool) {
	projectID, user, ok := s.knowledgeBaseReadContext(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, definition.PermissionResource, action, projectID) {
		message := "没有执行该操作的权限"
		if action == "update" && strings.HasSuffix(r.URL.Path, "/import") {
			message = "没有执行导入的权限"
		}
		if action == "read" && strings.HasSuffix(r.URL.Path, "/export") {
			message = "没有执行导出的权限"
		}
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", message)
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// ensureProjectKnowledgeDictionaries 在新建项目后初始化手术字典和疾病字典，失败只记录日志，不影响项目创建。
func (s *Server) ensureProjectKnowledgeDictionaries(ctx context.Context, projectID int64) {
	if s == nil || s.store == nil || projectID <= 0 {
		return
	}
	if err := s.store.EnsureProjectKnowledgeDictionaries(ctx, projectID); err != nil {
		s.zapLogger().Error("initialize project knowledge dictionaries", zap.Int64("project_id", projectID), zap.Error(err))
	}
}

// prepareKnowledgeDictionaryStore 取得字典存储，并确保当前项目已初始化对应字典库。
func (s *Server) prepareKnowledgeDictionaryStore(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition, projectID int64, operation, fallback string) (knowledgeDictionaryStore, bool) {
	dataStore := s.knowledgeDictionaryDataStore()
	if dataStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", definition.Title+"数据存储不可用")
		return nil, false
	}
	if _, _, err := dataStore.EnsureKnowledgeDictionary(r.Context(), projectID, definition.BaseCode, definition.NodeCode); err != nil {
		s.writeKnowledgeDictionaryAPIError(w, err, definition, operation, fallback)
		return nil, false
	}
	return dataStore, true
}

// knowledgeDictionaryDataStore 返回知识库字典存储实现，测试可注入替代实现。
func (s *Server) knowledgeDictionaryDataStore() knowledgeDictionaryStore {
	if s != nil && s.knowledgeDictionaryAPI != nil {
		return s.knowledgeDictionaryAPI
	}
	if s == nil || s.store == nil {
		return nil
	}
	return s.store
}

// knowledgeDictionaryQueryFromRequest 解析字典列表查询参数，兼容 q/keyword 与 pageSize/page_size。
func knowledgeDictionaryQueryFromRequest(r *http.Request) model.KnowledgeDictionaryQuery {
	query := r.URL.Query()
	keyword := strings.TrimSpace(query.Get("q"))
	if keyword == "" {
		keyword = strings.TrimSpace(query.Get("keyword"))
	}
	pageSize := strings.TrimSpace(query.Get("pageSize"))
	if pageSize == "" {
		pageSize = strings.TrimSpace(query.Get("page_size"))
	}
	return model.KnowledgeDictionaryQuery{
		Keyword:  keyword,
		Status:   strings.TrimSpace(query.Get("status")),
		Page:     int(int64Value(query.Get("page"))),
		PageSize: int(int64Value(pageSize)),
	}
}

// decodeKnowledgeDictionaryMutation 解码并校验字典变更请求。更新必须携带有效 version。
func (s *Server) decodeKnowledgeDictionaryMutation(w http.ResponseWriter, r *http.Request, requireVersion bool) (model.KnowledgeDictionaryMutation, bool) {
	var input model.KnowledgeDictionaryMutation
	if err := httpresponse.DecodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return model.KnowledgeDictionaryMutation{}, false
	}
	if requireVersion && input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "更新必须携带有效 version")
		return model.KnowledgeDictionaryMutation{}, false
	}
	return input, true
}

// knowledgeDictionaryPageResponse 组装字典列表响应，附带分页计数和当前用户权限。
func (s *Server) knowledgeDictionaryPageResponse(r *http.Request, projectID int64, definition knowledgeDictionaryDefinition, page model.KnowledgeDictionaryPage) map[string]any {
	user, _ := s.currentUser(r)
	permissions := resourcePermissionsForProject(user, definition.PermissionResource, projectID)
	return map[string]any{
		"entries":       page.Entries,
		"page":          page.Page,
		"pageSize":      page.PageSize,
		"total":         page.Total,
		"activeCount":   page.ActiveCount,
		"inactiveCount": page.InactiveCount,
		"totalPages":    page.TotalPages,
		"permissions":   map[string]bool{"read": permissions.Read, "create": permissions.Create, "update": permissions.Update, "delete": permissions.Delete},
	}
}

// positiveKnowledgeDictionaryEntryID 解析路径中的字典条目 ID。
func positiveKnowledgeDictionaryEntryID(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	id := int64Value(chi.URLParam(r, "entryId"))
	if id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "字典条目 ID 无效")
		return 0, false
	}
	return id, true
}

// writeKnowledgeDictionaryAPIError 将字典存储错误映射为与 HTML 页一致的 JSON 错误响应。
func (s *Server) writeKnowledgeDictionaryAPIError(w http.ResponseWriter, err error, definition knowledgeDictionaryDefinition, operation, fallback string) {
	switch {
	case errors.Is(err, store.ErrInvalidKnowledgeBase):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "编码、名称或其他字段格式无效")
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "数据已被其他用户修改，请刷新后重试")
	case errors.Is(err, store.ErrNotFound):
		message := "字典条目不存在或已被删除"
		if operation == "list" || operation == "import" || operation == "export" {
			message = definition.Title + "尚未初始化"
		}
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", message)
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
