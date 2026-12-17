// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：knowledge_dictionary.go
// 功能说明：负责知识库字典相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"bytes"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/knowledgebaseexcel"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

type knowledgeDictionaryDefinition struct {
	Resource           string
	Path               string
	Title              string
	Description        string
	BaseCode           string
	NodeCode           string
	PermissionResource string
}

var (
	surgeryDictionaryDefinition = knowledgeDictionaryDefinition{
		Resource: "surgery-dictionary", Path: "/surgery-dictionary", Title: "手术字典",
		Description: "手术编码维护", BaseCode: "SURGERY_DICTIONARY", NodeCode: "SURGERY_DICTIONARY_ITEMS",
		PermissionResource: "knowledge-base",
	}
	diseaseDictionaryDefinition = knowledgeDictionaryDefinition{
		Resource: "disease-dictionary", Path: "/disease-dictionary", Title: "疾病字典",
		Description: "疾病编码维护", BaseCode: "DISEASE_DICTIONARY", NodeCode: "DISEASE_DICTIONARY_ITEMS",
		PermissionResource: "knowledge-base",
	}
)

// pageSurgeryDictionary 处理手术字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageSurgeryDictionary(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionary(w, r, surgeryDictionaryDefinition)
}

// pageDiseaseDictionary 处理疾病字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDiseaseDictionary(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionary(w, r, diseaseDictionaryDefinition)
}

// pageKnowledgeDictionary 处理知识库字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeDictionary(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	data := s.knowledgeDictionaryPageData(r, user, definition)
	if data.ProjectID > 0 && !data.Permissions.Read {
		http.Error(w, "没有访问"+definition.Title+"的权限", http.StatusForbidden)
		return
	}
	writeComponent(w, http.StatusOK, views.KnowledgeDictionaryPage(data), r)
}

// knowledgeDictionaryPageData 构建知识库字典页面数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) knowledgeDictionaryPageData(r *http.Request, user model.User, definition knowledgeDictionaryDefinition) views.KnowledgeDictionaryPageData {
	query := r.URL.Query()
	data := views.KnowledgeDictionaryPageData{
		User: user, UserInitial: userInitial(user), Resource: definition.Resource, Path: definition.Path,
		Title: definition.Title, Description: definition.Description, Query: strings.TrimSpace(query.Get("q")),
		Status: strings.TrimSpace(query.Get("status")), Page: int(int64Value(query.Get("page"))),
		PageSize: int(int64Value(query.Get("page_size"))), FormMode: strings.TrimSpace(query.Get("form")),
		Notice: strings.TrimSpace(query.Get("notice")), Error: strings.TrimSpace(query.Get("error")),
		FormEntry: model.KnowledgeDictionaryEntry{Status: "0", Version: 1},
	}
	groups, err := s.portalMenuGroups(r.Context(), user)
	if err != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, "平台菜单加载失败")
	} else {
		data.MenuGroups = filterMenuGroups(groups, "settings")
	}
	projects, err := s.store.ListProjects(r.Context())
	if err != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, "项目列表加载失败")
		return data
	}
	data.Projects = accessibleProjects(user, projects)
	selectedProjectID := int64Value(query.Get("project_id"))
	for _, project := range data.Projects {
		if project.ID == selectedProjectID {
			data.ProjectID = project.ID
			break
		}
	}
	if data.ProjectID == 0 && len(data.Projects) > 0 {
		data.ProjectID = data.Projects[0].ID
	}
	if data.ProjectID == 0 {
		data.Error = appendKnowledgeBasePageError(data.Error, "暂无可管理项目")
		return data
	}
	data.Permissions = resourcePermissionsForProject(user, definition.PermissionResource, data.ProjectID)
	if !data.Permissions.Read {
		return data
	}
	library, node, err := s.store.EnsureKnowledgeDictionary(r.Context(), data.ProjectID, definition.BaseCode, definition.NodeCode)
	if err != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, definition.Title+"尚未初始化")
		return data
	}
	data.Library = library
	data.Node = node
	page, err := s.store.ListKnowledgeDictionaryEntries(r.Context(), data.ProjectID, definition.BaseCode, definition.NodeCode, model.KnowledgeDictionaryQuery{
		Keyword: data.Query, Status: data.Status, Page: data.Page, PageSize: data.PageSize,
	})
	if err != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, definition.Title+"加载失败")
		return data
	}
	data.Entries = page.Entries
	data.Page = page.Page
	data.PageSize = page.PageSize
	data.Total = page.Total
	data.ActiveCount = page.ActiveCount
	data.InactiveCount = page.InactiveCount
	data.TotalPages = knowledgeDictionaryTotalPages(page.Total, page.PageSize)
	if data.FormMode == "create" && !data.Permissions.Create {
		data.FormMode = ""
	}
	if data.FormMode == "edit" {
		if !data.Permissions.Update {
			data.FormMode = ""
			return data
		}
		entryID := int64Value(query.Get("entry_id"))
		entry, entryErr := s.store.GetKnowledgeDictionaryEntry(r.Context(), data.ProjectID, definition.BaseCode, definition.NodeCode, entryID)
		if entryErr != nil {
			data.FormMode = ""
			data.Error = appendKnowledgeBasePageError(data.Error, "字典条目不存在或已被删除")
		} else {
			data.FormEntry = entry
		}
	}
	if data.FormMode != "create" && data.FormMode != "edit" {
		data.FormMode = ""
	}
	return data
}

// pageSurgeryDictionaryCreate 处理手术字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageSurgeryDictionaryCreate(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryCreate(w, r, surgeryDictionaryDefinition)
}

// pageDiseaseDictionaryCreate 处理疾病字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDiseaseDictionaryCreate(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryCreate(w, r, diseaseDictionaryDefinition)
}

// pageKnowledgeDictionaryCreate 处理知识库字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeDictionaryCreate(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	values, user, projectID, ok := s.knowledgeDictionaryMutationContext(w, r, definition, "create")
	if !ok {
		return
	}
	entry, err := s.store.CreateKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, knowledgeDictionaryMutationFromValues(values))
	if err != nil {
		s.redirectKnowledgeDictionaryError(w, r, definition, projectID, err)
		return
	}
	s.audit(r, user, definition.Resource, "create", "新增"+definition.Title+"条目 "+entry.Code)
	http.Redirect(w, r, redirectWithNotice(knowledgeDictionaryProjectPath(definition.Path, projectID), "字典条目新增成功"), http.StatusSeeOther)
}

// pageSurgeryDictionaryUpdate 处理手术字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageSurgeryDictionaryUpdate(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryUpdate(w, r, surgeryDictionaryDefinition)
}

// pageDiseaseDictionaryUpdate 处理疾病字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDiseaseDictionaryUpdate(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryUpdate(w, r, diseaseDictionaryDefinition)
}

// pageKnowledgeDictionaryUpdate 处理知识库字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeDictionaryUpdate(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	values, user, projectID, ok := s.knowledgeDictionaryMutationContext(w, r, definition, "update")
	if !ok {
		return
	}
	entryID := int64Value(chi.URLParam(r, "entryId"))
	entry, err := s.store.UpdateKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, entryID, knowledgeDictionaryMutationFromValues(values))
	if err != nil {
		s.redirectKnowledgeDictionaryError(w, r, definition, projectID, err)
		return
	}
	s.audit(r, user, definition.Resource, "update", "更新"+definition.Title+"条目 "+entry.Code)
	http.Redirect(w, r, redirectWithNotice(knowledgeDictionaryProjectPath(definition.Path, projectID), "字典条目保存成功"), http.StatusSeeOther)
}

// pageSurgeryDictionaryDelete 处理手术字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageSurgeryDictionaryDelete(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryDelete(w, r, surgeryDictionaryDefinition)
}

// pageDiseaseDictionaryDelete 处理疾病字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDiseaseDictionaryDelete(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryDelete(w, r, diseaseDictionaryDefinition)
}

// pageKnowledgeDictionaryDelete 处理知识库字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeDictionaryDelete(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	_, user, projectID, ok := s.knowledgeDictionaryMutationContext(w, r, definition, "delete")
	if !ok {
		return
	}
	entryID := int64Value(chi.URLParam(r, "entryId"))
	if err := s.store.DeleteKnowledgeDictionaryEntry(r.Context(), projectID, definition.BaseCode, definition.NodeCode, entryID); err != nil {
		s.redirectKnowledgeDictionaryError(w, r, definition, projectID, err)
		return
	}
	s.audit(r, user, definition.Resource, "delete", "删除"+definition.Title+"条目")
	http.Redirect(w, r, redirectWithNotice(knowledgeDictionaryProjectPath(definition.Path, projectID), "字典条目删除成功"), http.StatusSeeOther)
}

// pageSurgeryDictionaryImport 处理手术字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageSurgeryDictionaryImport(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryImport(w, r, surgeryDictionaryDefinition)
}

// pageDiseaseDictionaryImport 处理疾病字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDiseaseDictionaryImport(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryImport(w, r, diseaseDictionaryDefinition)
}

// pageKnowledgeDictionaryImport 处理知识库字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeDictionaryImport(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, knowledgeBaseExcelMaxRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "Excel 上传内容过大或格式无效", http.StatusBadRequest)
		return
	}
	projectID := int64Value(r.FormValue("projectId"))
	destination := knowledgeDictionaryProjectPath(definition.Path, projectID)
	if projectID <= 0 {
		http.Error(w, "项目 ID 无效", http.StatusBadRequest)
		return
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, definition.PermissionResource, "update", projectID) {
		http.Error(w, "没有执行导入的权限", http.StatusForbidden)
		return
	}
	headers := r.MultipartForm.File["file"]
	if len(headers) != 1 {
		s.redirectKnowledgeBaseExcelError(w, r, destination, errors.New("请选择一个 XLSX 文件"))
		return
	}
	header := headers[0]
	if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
		s.redirectKnowledgeBaseExcelError(w, r, destination, errors.New("仅支持 XLSX 文件"))
		return
	}
	file, err := header.Open()
	if err != nil {
		s.redirectKnowledgeBaseExcelError(w, r, destination, err)
		return
	}
	data, readErr := io.ReadAll(io.LimitReader(file, knowledgeBaseExcelMaxFileBytes+1))
	file.Close()
	if readErr != nil {
		s.redirectKnowledgeBaseExcelError(w, r, destination, readErr)
		return
	}
	if len(data) > knowledgeBaseExcelMaxFileBytes {
		s.redirectKnowledgeBaseExcelError(w, r, destination, errors.New("文件超过 32 MB"))
		return
	}
	imported, err := knowledgebaseexcel.Parse(bytes.NewReader(data), header.Filename)
	if err != nil {
		s.redirectKnowledgeBaseExcelError(w, r, destination, err)
		return
	}
	if imported.Kind != knowledgebaseexcel.KindOptions {
		s.redirectKnowledgeBaseExcelError(w, r, destination, errors.New("请使用当前字典页面导出的单表 Excel 格式"))
		return
	}
	library, node, err := s.store.ResolveKnowledgeDictionary(r.Context(), projectID, definition.BaseCode, definition.NodeCode)
	if err != nil {
		s.redirectKnowledgeBaseExcelError(w, r, destination, err)
		return
	}
	result, err := s.store.ImportKnowledgeBaseOptions(r.Context(), projectID, library.ID, node.ID, user.ID, definition.Title, definition.NodeCode, imported.Options)
	if err != nil {
		s.redirectKnowledgeBaseExcelError(w, r, destination, err)
		return
	}
	s.audit(r, user, definition.Resource, "import", fmt.Sprintf("导入%s Excel：%d 条", definition.Title, result.OptionCount))
	http.Redirect(w, r, redirectWithNotice(destination, fmt.Sprintf("Excel 导入成功：%d 条记录", result.OptionCount)), http.StatusSeeOther)
}

// pageSurgeryDictionaryExport 处理手术字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageSurgeryDictionaryExport(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryExport(w, r, surgeryDictionaryDefinition)
}

// pageDiseaseDictionaryExport 处理疾病字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDiseaseDictionaryExport(w http.ResponseWriter, r *http.Request) {
	s.pageKnowledgeDictionaryExport(w, r, diseaseDictionaryDefinition)
}

// pageKnowledgeDictionaryExport 处理知识库字典页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeDictionaryExport(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	projectID := int64Value(r.URL.Query().Get("project_id"))
	if projectID <= 0 {
		http.Error(w, "项目 ID 无效", http.StatusBadRequest)
		return
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, definition.PermissionResource, "read", projectID) {
		http.Error(w, "没有执行导出的权限", http.StatusForbidden)
		return
	}
	_, node, err := s.store.ResolveKnowledgeDictionary(r.Context(), projectID, definition.BaseCode, definition.NodeCode)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, definition.Title+"不存在")
		return
	}
	options, err := s.store.ListKnowledgeBaseNodeOptions(r.Context(), projectID, node.KnowledgeBaseID, node.ID, false, 0)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, definition.Title+"导出失败")
		return
	}
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(buffer, definition.Title, options); err != nil {
		s.writeKnowledgeBaseAPIError(w, err, definition.Title+"导出失败")
		return
	}
	s.audit(r, user, definition.Resource, "export", "导出"+definition.Title+" Excel")
	writeKnowledgeBaseExcelDownload(w, knowledgeBaseExcelFilename(definition.Title, "数据"), buffer.Bytes())
}

// knowledgeDictionaryMutationContext 执行知识库字典变更上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) knowledgeDictionaryMutationContext(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition, action string) (url.Values, model.User, int64, bool) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil, model.User{}, 0, false
	}
	values, err := parsePayload(r)
	if err != nil {
		http.Error(w, "请求参数格式错误", http.StatusBadRequest)
		return nil, model.User{}, 0, false
	}
	projectID := int64Value(values.Get("projectId"))
	if projectID <= 0 {
		http.Error(w, "项目 ID 无效", http.StatusBadRequest)
		return nil, model.User{}, 0, false
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, definition.PermissionResource, action, projectID) {
		http.Error(w, "没有执行该操作的权限", http.StatusForbidden)
		return nil, model.User{}, 0, false
	}
	return values, user, projectID, true
}

// knowledgeDictionaryMutationFromValues 执行知识库字典变更，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryMutationFromValues(values url.Values) model.KnowledgeDictionaryMutation {
	return model.KnowledgeDictionaryMutation{
		Code: strings.TrimSpace(values.Get("code")), Name: strings.TrimSpace(values.Get("name")),
		PinyinCode: strings.TrimSpace(values.Get("pinyinCode")), WubiCode: strings.TrimSpace(values.Get("wubiCode")),
		Comment: strings.TrimSpace(values.Get("comment")), OrderNum: int(int64Value(values.Get("orderNum"))),
		Status: values.Get("status"), Version: int64Value(values.Get("version")),
	}
}

// redirectKnowledgeDictionaryError 执行知识库字典错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) redirectKnowledgeDictionaryError(w http.ResponseWriter, r *http.Request, definition knowledgeDictionaryDefinition, projectID int64, err error) {
	message := mutationFailureReason(err)
	switch {
	case errors.Is(err, store.ErrInvalidKnowledgeBase):
		message = "编码、名称或其他字段格式无效"
	case errors.Is(err, store.ErrConflict):
		message = "数据已被其他用户修改，请刷新后重试"
	case errors.Is(err, store.ErrNotFound):
		message = "字典条目不存在或已被删除"
	}
	http.Redirect(w, r, knowledgeDictionaryProjectPath(definition.Path, projectID)+"&error="+url.QueryEscape(message), http.StatusSeeOther)
}

// knowledgeDictionaryProjectPath 生成知识库字典，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryProjectPath(path string, projectID int64) string {
	return path + "?project_id=" + strconv.FormatInt(projectID, 10)
}

// knowledgeDictionaryTotalPages 计算知识库字典页面，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryTotalPages(total int64, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}
