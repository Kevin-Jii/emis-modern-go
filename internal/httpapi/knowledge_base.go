// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：knowledge_base.go
// 功能说明：负责知识库相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	knowledgeBaseInlineOptionLimit = 200
	knowledgeBaseAPIMaxOptionLimit = 200
)

// pageKnowledgeBase 处理知识库页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBase(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	selectedProjectID := int64Value(r.URL.Query().Get("project_id"))
	data := s.knowledgeBasePageData(r.Context(), user, selectedProjectID, r.URL.Query())
	if data.ProjectID > 0 && !data.Permissions.Read {
		http.Error(w, "没有访问知识库的权限", http.StatusForbidden)
		return
	}
	writeComponent(w, http.StatusOK, views.KnowledgeBasePage(data), r)
}

// knowledgeBasePageData 构建知识库页面数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) knowledgeBasePageData(ctx context.Context, user model.User, selectedProjectID int64, query url.Values) views.KnowledgeBasePageData {
	data := views.KnowledgeBasePageData{
		User:             user,
		UserInitial:      userInitial(user),
		View:             strings.TrimSpace(query.Get("view")),
		DepartmentGrants: make(map[int64]bool),
		LibraryForm:      model.KnowledgeBase{Status: "0"},
		NodeForm:         model.KnowledgeBaseNodeMutation{ValueType: "text", Status: "0"},
		OptionEditLimit:  knowledgeBaseInlineOptionLimit,
		Notice:           strings.TrimSpace(query.Get("notice")),
		Error:            strings.TrimSpace(query.Get("error")),
	}
	if data.View != "permissions" {
		data.View = "content"
	}
	groups, err := s.portalMenuGroups(ctx, user)
	if err != nil {
		data.Error = "平台菜单加载失败"
	} else {
		data.MenuGroups = filterMenuGroups(groups, "settings")
	}
	projects, err := s.store.ListProjects(ctx)
	if err != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, "项目列表加载失败")
		return data
	}
	data.Projects = accessibleProjects(user, projects)
	for _, project := range data.Projects {
		if project.ID == selectedProjectID {
			data.ProjectID = project.ID
			data.SelectedProjectName = project.Name
			break
		}
	}
	if data.ProjectID == 0 && len(data.Projects) > 0 {
		data.ProjectID = data.Projects[0].ID
		data.SelectedProjectName = data.Projects[0].Name
	}
	if data.ProjectID == 0 {
		data.Error = appendKnowledgeBasePageError(data.Error, "暂无可管理项目")
		return data
	}
	data.Permissions = resourcePermissionsForProject(user, "knowledge-base", data.ProjectID)
	if !data.Permissions.Read {
		return data
	}
	libraries, err := s.store.ListKnowledgeBases(ctx, data.ProjectID, false)
	if err != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, "知识库加载失败")
		return data
	}
	data.Libraries = libraries
	selectedKnowledgeBaseID := int64Value(query.Get("knowledge_base_id"))
	for _, library := range libraries {
		if library.ID == selectedKnowledgeBaseID {
			data.SelectedLibrary = library
			break
		}
	}
	if data.SelectedLibrary.ID == 0 && len(libraries) > 0 {
		data.SelectedLibrary = libraries[0]
	}
	data.FormMode = strings.TrimSpace(query.Get("form"))
	if data.FormMode == "library-create" && !data.Permissions.Create {
		data.FormMode = ""
	}
	if data.FormMode == "library-edit" {
		if !data.Permissions.Update || data.SelectedLibrary.ID == 0 {
			data.FormMode = ""
		} else {
			data.LibraryForm = data.SelectedLibrary
		}
	}
	if data.SelectedLibrary.ID > 0 {
		nodes, nodeErr := s.store.ListKnowledgeBaseNodeSummaries(ctx, data.ProjectID, data.SelectedLibrary.ID, false)
		if nodeErr != nil {
			data.Error = appendKnowledgeBasePageError(data.Error, "知识库节点加载失败")
		} else {
			data.Nodes = nodes
			data.NodeTree = views.BuildKnowledgeBaseNodeTree(nodes)
			selectedNodeID := int64Value(query.Get("node_id"))
			for _, node := range nodes {
				if node.ID == selectedNodeID {
					data.SelectedNode = node
					data.HasSelectedNode = true
					break
				}
			}
			if !data.HasSelectedNode && len(nodes) > 0 {
				data.SelectedNode = nodes[0]
				data.HasSelectedNode = true
			}
			if data.HasSelectedNode && knowledgeBaseNodeSupportsOptions(data.SelectedNode.ValueType) {
				if data.SelectedNode.OptionCount > knowledgeBaseInlineOptionLimit {
					data.OptionsTruncated = true
				} else {
					options, optionErr := s.store.ListKnowledgeBaseNodeOptions(ctx, data.ProjectID, data.SelectedLibrary.ID, data.SelectedNode.ID, false, knowledgeBaseInlineOptionLimit)
					if optionErr != nil {
						data.Error = appendKnowledgeBasePageError(data.Error, "节点选项加载失败")
					} else {
						data.SelectedNode.Options = options
					}
				}
			}
		}
	}
	if data.FormMode == "node-create" {
		if !data.Permissions.Create || data.SelectedLibrary.ID == 0 {
			data.FormMode = ""
		} else {
			data.ParentID = int64Value(query.Get("parent_id"))
			data.NodeForm.ParentID = data.ParentID
		}
	} else if data.HasSelectedNode {
		data.NodeForm = knowledgeBaseNodeMutationFromModel(data.SelectedNode)
	}
	dictionaryTypes, dictionaryErr := s.store.ListKnowledgeBaseDictionaryTypes(ctx)
	if dictionaryErr != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, "系统字典加载失败")
	} else {
		data.DictionaryTypes = dictionaryTypes
	}
	departments, departmentErr := s.store.ListDepartments(ctx, data.ProjectID)
	if departmentErr != nil {
		data.Error = appendKnowledgeBasePageError(data.Error, "部门加载失败")
		return data
	}
	data.Departments = departmentsAssignableByUser(user, data.ProjectID, departments)
	data.DepartmentTree = views.BuildKnowledgeBaseDepartmentTree(data.Departments)
	selectedDepartmentID := int64Value(query.Get("department_id"))
	for _, department := range data.Departments {
		if department.ID == selectedDepartmentID {
			data.SelectedDepartmentID = department.ID
			data.SelectedDepartment = department.Name
			break
		}
	}
	if data.SelectedDepartmentID == 0 && len(data.Departments) > 0 {
		data.SelectedDepartmentID = data.Departments[0].ID
		data.SelectedDepartment = data.Departments[0].Name
	}
	if data.SelectedDepartmentID > 0 {
		grants, grantErr := s.store.DepartmentKnowledgeBaseIDs(ctx, data.ProjectID, data.SelectedDepartmentID)
		if grantErr != nil {
			data.Error = appendKnowledgeBasePageError(data.Error, "部门知识库权限加载失败")
		} else {
			data.DepartmentGrants = grants
		}
	}
	return data
}

// pageKnowledgeBaseLibraryCreate 处理知识库目录页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseLibraryCreate(w http.ResponseWriter, r *http.Request) {
	values, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "create")
	if !ok {
		return
	}
	created, err := s.store.CreateKnowledgeBase(r.Context(), projectID, user.ID, knowledgeBaseFromValues(values))
	if err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, 0, 0, ""), err)
		return
	}
	s.audit(r, user, "knowledge-base", "create", "创建知识库")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, created.ID, 0, ""), "知识库创建成功"), http.StatusSeeOther)
}

// pageKnowledgeBaseLibraryUpdate 处理知识库目录页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseLibraryUpdate(w http.ResponseWriter, r *http.Request) {
	values, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "update")
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(chi.URLParam(r, "knowledgeBaseId"))
	input := knowledgeBaseFromValues(values)
	input.Version = int64Value(values.Get("version"))
	if _, err := s.store.UpdateKnowledgeBase(r.Context(), projectID, knowledgeBaseID, user.ID, input); err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, knowledgeBaseID, 0, ""), err)
		return
	}
	s.audit(r, user, "knowledge-base", "update", "更新知识库")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, knowledgeBaseID, 0, ""), "知识库保存成功"), http.StatusSeeOther)
}

// pageKnowledgeBaseLibraryDelete 处理知识库目录页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseLibraryDelete(w http.ResponseWriter, r *http.Request) {
	_, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "delete")
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(chi.URLParam(r, "knowledgeBaseId"))
	if err := s.store.DeleteKnowledgeBase(r.Context(), projectID, knowledgeBaseID); err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, knowledgeBaseID, 0, ""), err)
		return
	}
	s.audit(r, user, "knowledge-base", "delete", "删除知识库")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, 0, 0, ""), "知识库删除成功"), http.StatusSeeOther)
}

// pageKnowledgeBaseNodeCreate 处理知识库节点页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseNodeCreate(w http.ResponseWriter, r *http.Request) {
	values, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "create")
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(values.Get("knowledgeBaseId"))
	created, err := s.store.CreateKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, user.ID, knowledgeBaseNodeFromValues(values))
	if err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, knowledgeBaseID, 0, ""), err)
		return
	}
	s.audit(r, user, "knowledge-base", "create", "创建知识库节点")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, knowledgeBaseID, created.ID, ""), "节点创建成功"), http.StatusSeeOther)
}

// pageKnowledgeBaseNodeUpdate 处理知识库节点页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseNodeUpdate(w http.ResponseWriter, r *http.Request) {
	values, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "update")
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(values.Get("knowledgeBaseId"))
	nodeID := int64Value(chi.URLParam(r, "nodeId"))
	if _, err := s.store.UpdateKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID, user.ID, knowledgeBaseNodeFromValues(values)); err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, knowledgeBaseID, nodeID, ""), err)
		return
	}
	s.audit(r, user, "knowledge-base", "update", "更新知识库节点")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, knowledgeBaseID, nodeID, ""), "节点保存成功"), http.StatusSeeOther)
}

// pageKnowledgeBaseNodeDelete 处理知识库节点页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseNodeDelete(w http.ResponseWriter, r *http.Request) {
	values, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "delete")
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(values.Get("knowledgeBaseId"))
	nodeID := int64Value(chi.URLParam(r, "nodeId"))
	if err := s.store.DeleteKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID); err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, knowledgeBaseID, nodeID, ""), err)
		return
	}
	s.audit(r, user, "knowledge-base", "delete", "删除知识库节点")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, knowledgeBaseID, 0, ""), "节点删除成功"), http.StatusSeeOther)
}

// pageKnowledgeBaseDepartmentPermissions 处理知识库部门权限页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseDepartmentPermissions(w http.ResponseWriter, r *http.Request) {
	values, user, projectID, ok := s.knowledgeBaseMutationContext(w, r, "update")
	if !ok {
		return
	}
	departmentID := int64Value(chi.URLParam(r, "departmentId"))
	knowledgeBaseIDs := make([]int64, 0, len(values["knowledgeBaseId"]))
	for _, value := range values["knowledgeBaseId"] {
		knowledgeBaseIDs = append(knowledgeBaseIDs, int64Value(value))
	}
	if err := s.store.SetDepartmentKnowledgeBases(r.Context(), projectID, departmentID, user.ID, knowledgeBaseIDs); err != nil {
		s.redirectKnowledgeBaseError(w, r, knowledgeBasePageURL(projectID, 0, departmentID, "permissions"), err)
		return
	}
	s.audit(r, user, "knowledge-base", "update", "更新部门知识库权限")
	http.Redirect(w, r, redirectWithNotice(knowledgeBasePageURL(projectID, 0, departmentID, "permissions"), "部门知识库权限保存成功"), http.StatusSeeOther)
}

// knowledgeBaseMutationContext 执行知识库变更上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) knowledgeBaseMutationContext(w http.ResponseWriter, r *http.Request, action string) (url.Values, model.User, int64, bool) {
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
	if !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", action, projectID) {
		http.Error(w, "没有执行该操作的权限", http.StatusForbidden)
		return nil, model.User{}, 0, false
	}
	return values, user, projectID, true
}

// apiProjectKnowledgeBaseLibraries 处理知识库目录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectKnowledgeBaseLibraries(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseReadContext(w, r)
	if !ok {
		return
	}
	libraries, err := s.store.ListAvailableKnowledgeBases(r.Context(), projectID, user)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "查询知识库失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": libraries})
}

// apiProjectKnowledgeBaseNodes 处理知识库节点接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectKnowledgeBaseNodes(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseReadContext(w, r)
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(chi.URLParam(r, "knowledgeBaseId"))
	if knowledgeBaseID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "知识库 ID 无效")
		return
	}
	allowed, err := s.store.KnowledgeBaseAllowed(r.Context(), projectID, knowledgeBaseID, user)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "校验知识库权限失败")
		return
	}
	if !allowed {
		s.writeAPIError(w, http.StatusForbidden, "KNOWLEDGE_BASE_ACCESS_DENIED", "当前部门没有该知识库的使用权限")
		return
	}
	library, err := s.store.GetKnowledgeBase(r.Context(), projectID, knowledgeBaseID)
	if err != nil || library.Status != "0" {
		s.writeKnowledgeBaseAPIError(w, store.ErrNotFound, "知识库不存在或已停用")
		return
	}
	keyword, optionLimit, limitedOptions, queryErr := knowledgeBaseAPIOptionQuery(r)
	if queryErr != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", queryErr.Error())
		return
	}
	var nodes []model.KnowledgeBaseNode
	if limitedOptions {
		nodes, err = loadKnowledgeBaseNodeSearch(r.Context(), s.store, projectID, knowledgeBaseID, keyword, optionLimit)
	} else {
		nodes, err = s.store.ListKnowledgeBaseNodes(r.Context(), projectID, knowledgeBaseID, true)
	}
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "查询知识库节点失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{"knowledgeBase": library, "nodes": nodes}})
}

type knowledgeBaseNodeSearchStore interface {
	ListKnowledgeBaseNodeSummaries(context.Context, int64, int64, bool) ([]model.KnowledgeBaseNode, error)
	SearchKnowledgeBaseOptions(context.Context, int64, int64, string, bool, int) (map[int64][]model.KnowledgeBaseNodeOption, error)
}

// loadKnowledgeBaseNodeSearch 加载知识库节点检索，并保持调用方约定的输入、输出和错误边界。
func loadKnowledgeBaseNodeSearch(ctx context.Context, dataStore knowledgeBaseNodeSearchStore, projectID, knowledgeBaseID int64, keyword string, optionLimit int) ([]model.KnowledgeBaseNode, error) {
	nodes, err := dataStore.ListKnowledgeBaseNodeSummaries(ctx, projectID, knowledgeBaseID, true)
	if err != nil {
		return nil, err
	}
	optionsByNode, err := dataStore.SearchKnowledgeBaseOptions(ctx, projectID, knowledgeBaseID, keyword, true, optionLimit)
	if err != nil {
		return nil, err
	}
	for index := range nodes {
		if knowledgeBaseNodeSupportsOptions(nodes[index].ValueType) {
			nodes[index].Options = optionsByNode[nodes[index].ID]
		}
	}
	return nodes, nil
}

// knowledgeBaseAPIOptionQuery 执行知识库选项查询，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseAPIOptionQuery(r *http.Request) (string, int, bool, error) {
	keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
	rawLimit := strings.TrimSpace(r.URL.Query().Get("optionLimit"))
	if keyword == "" && rawLimit == "" {
		return "", 0, false, nil
	}
	limit := 100
	if rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 || parsed > knowledgeBaseAPIMaxOptionLimit {
			return "", 0, false, fmt.Errorf("optionLimit 必须在 1 至 %d 之间", knowledgeBaseAPIMaxOptionLimit)
		}
		limit = parsed
	}
	return keyword, limit, true, nil
}

// knowledgeBaseReadContext 执行知识库上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) knowledgeBaseReadContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID := int64Value(chi.URLParam(r, "projectId"))
	if projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !apihelper.UserCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限")
		return 0, model.User{}, false
	}
	// 三期平台隔离：注入当前院区（X-Campus-ID 优先），汇总权限显式放行。
	if !apihelper.AttachCampusContextForProject(w, r, user, projectID) {
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// writeKnowledgeBaseAPIError 写入知识库错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeKnowledgeBaseAPIError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrInvalidKnowledgeBase):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "知识库数据无效")
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", fallback)
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "VERSION_CONFLICT", "数据已被其他用户修改，请刷新后重试")
	case errors.Is(err, store.ErrKnowledgeBaseAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "KNOWLEDGE_BASE_ACCESS_DENIED", "当前部门没有该知识库的使用权限")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// redirectKnowledgeBaseError 执行知识库错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) redirectKnowledgeBaseError(w http.ResponseWriter, r *http.Request, destination string, err error) {
	message := knowledgeBaseMutationError(err)
	separator := "?"
	if strings.Contains(destination, "?") {
		separator = "&"
	}
	http.Redirect(w, r, destination+separator+"error="+url.QueryEscape(message), http.StatusSeeOther)
}

// knowledgeBaseMutationError 执行知识库变更错误，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseMutationError(err error) string {
	switch {
	case errors.Is(err, store.ErrInvalidKnowledgeBase):
		return "知识库数据不完整或格式无效"
	case errors.Is(err, store.ErrNotFound):
		return "知识库、节点或部门不存在"
	case errors.Is(err, store.ErrConflict):
		return "数据已被其他用户修改，请刷新后重试"
	default:
		return mutationFailureMessage("update", err)
	}
}

// knowledgeBaseFromValues 执行知识库，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseFromValues(values url.Values) model.KnowledgeBase {
	return model.KnowledgeBase{
		Code:        strings.TrimSpace(values.Get("code")),
		Name:        strings.TrimSpace(values.Get("name")),
		Description: strings.TrimSpace(values.Get("description")),
		OrderNum:    int(int64Value(values.Get("orderNum"))),
		Status:      values.Get("status"),
	}
}

// knowledgeBaseNodeFromValues 执行知识库节点，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeFromValues(values url.Values) model.KnowledgeBaseNodeMutation {
	input := model.KnowledgeBaseNodeMutation{
		ParentID:        int64Value(values.Get("parentId")),
		Identifier:      values.Get("identifier"),
		Code:            values.Get("code"),
		Name:            values.Get("name"),
		BusinessDomain:  values.Get("businessDomain"),
		MaxLength:       int(int64Value(values.Get("maxLength"))),
		ValueType:       values.Get("valueType"),
		DictionaryType:  values.Get("dictionaryType"),
		OrderNum:        int(int64Value(values.Get("orderNum"))),
		Status:          values.Get("status"),
		Version:         int64Value(values.Get("version")),
		OptionsProvided: values.Get("optionsProvided") == "1",
	}
	texts := values["optionText"]
	valuesList := values["optionValue"]
	orders := values["optionOrder"]
	statuses := values["optionStatus"]
	pinyinCodes := values["optionPinyinCode"]
	wubiCodes := values["optionWubiCode"]
	comments := values["optionComment"]
	count := max(len(texts), len(valuesList), len(orders), len(statuses), len(pinyinCodes), len(wubiCodes), len(comments))
	for index := 0; index < count; index++ {
		input.Options = append(input.Options, model.KnowledgeBaseNodeOption{
			Text:       knowledgeBaseValueAt(texts, index),
			Value:      knowledgeBaseValueAt(valuesList, index),
			PinyinCode: knowledgeBaseValueAt(pinyinCodes, index),
			WubiCode:   knowledgeBaseValueAt(wubiCodes, index),
			Comment:    knowledgeBaseValueAt(comments, index),
			OrderNum:   int(int64Value(knowledgeBaseValueAt(orders, index))),
			Status:     knowledgeBaseValueAt(statuses, index),
		})
	}
	return input
}

// knowledgeBaseNodeMutationFromModel 执行知识库节点变更，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeMutationFromModel(node model.KnowledgeBaseNode) model.KnowledgeBaseNodeMutation {
	return model.KnowledgeBaseNodeMutation{
		ParentID: node.ParentID, Identifier: node.Identifier, Code: node.Code, Name: node.Name,
		BusinessDomain: node.BusinessDomain, MaxLength: node.MaxLength,
		ValueType: node.ValueType, DictionaryType: node.DictionaryType, OrderNum: node.OrderNum,
		Status: node.Status, Version: node.Version, OptionsProvided: true, Options: node.Options,
	}
}

// knowledgeBaseNodeSupportsOptions 构建知识库节点选项，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeSupportsOptions(valueType string) bool {
	return valueType == "list" || valueType == "single" || valueType == "multiple"
}

// knowledgeBaseValueAt 执行知识库，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseValueAt(values []string, index int) string {
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}

// knowledgeBasePageURL 生成知识库页面地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeBasePageURL(projectID, knowledgeBaseID, selectedID int64, view string) string {
	values := url.Values{}
	if projectID > 0 {
		values.Set("project_id", strconv.FormatInt(projectID, 10))
	}
	if view == "permissions" {
		values.Set("view", "permissions")
		if selectedID > 0 {
			values.Set("department_id", strconv.FormatInt(selectedID, 10))
		}
	} else {
		if knowledgeBaseID > 0 {
			values.Set("knowledge_base_id", strconv.FormatInt(knowledgeBaseID, 10))
		}
		if selectedID > 0 {
			values.Set("node_id", strconv.FormatInt(selectedID, 10))
		}
	}
	if len(values) == 0 {
		return "/knowledge-base"
	}
	return "/knowledge-base?" + values.Encode()
}

// appendKnowledgeBasePageError 追加知识库页面错误，并保持调用方约定的输入、输出和错误边界。
func appendKnowledgeBasePageError(current, next string) string {
	if current == "" {
		return next
	}
	return fmt.Sprintf("%s；%s", current, next)
}
