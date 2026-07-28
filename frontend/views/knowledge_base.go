// Package views（业务模块）提供的能力包括：服务端页面数据准备与视图辅助能力。
//
// 文件名称：knowledge_base.go
// 功能说明：实现知识库相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package views

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"emis-unified-go/internal/model"
)

type KnowledgeBaseNodeTreeNode struct {
	Node     model.KnowledgeBaseNode
	Depth    int
	Children []KnowledgeBaseNodeTreeNode
}

type KnowledgeBaseDepartmentTreeNode struct {
	Department model.Department
	Depth      int
	Children   []KnowledgeBaseDepartmentTreeNode
}

type KnowledgeBasePageData struct {
	User                 model.User
	UserInitial          string
	MenuGroups           []MenuGroup
	Projects             []model.Project
	ProjectID            int64
	SelectedProjectName  string
	Permissions          ResourcePermissions
	Libraries            []model.KnowledgeBase
	SelectedLibrary      model.KnowledgeBase
	Nodes                []model.KnowledgeBaseNode
	NodeTree             []KnowledgeBaseNodeTreeNode
	SelectedNode         model.KnowledgeBaseNode
	HasSelectedNode      bool
	Departments          []model.Department
	DepartmentTree       []KnowledgeBaseDepartmentTreeNode
	SelectedDepartmentID int64
	SelectedDepartment   string
	DepartmentGrants     map[int64]bool
	DictionaryTypes      []string
	View                 string
	FormMode             string
	ParentID             int64
	LibraryForm          model.KnowledgeBase
	NodeForm             model.KnowledgeBaseNodeMutation
	OptionsTruncated     bool
	OptionEditLimit      int
	Notice               string
	Error                string
}

// BuildKnowledgeBaseNodeTree 构建知识库节点，并保持调用方约定的输入、输出和错误边界。
func BuildKnowledgeBaseNodeTree(nodes []model.KnowledgeBaseNode) []KnowledgeBaseNodeTreeNode {
	byParent := make(map[int64][]model.KnowledgeBaseNode)
	known := make(map[int64]bool, len(nodes))
	for _, node := range nodes {
		known[node.ID] = true
	}
	for _, node := range nodes {
		parentID := node.ParentID
		if parentID == node.ID || (parentID > 0 && !known[parentID]) {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], node)
	}
	visited := make(map[int64]bool, len(nodes))
	var build func(int64, int) []KnowledgeBaseNodeTreeNode
	build = func(parentID int64, depth int) []KnowledgeBaseNodeTreeNode {
		result := make([]KnowledgeBaseNodeTreeNode, 0)
		for _, node := range byParent[parentID] {
			if visited[node.ID] {
				continue
			}
			visited[node.ID] = true
			result = append(result, KnowledgeBaseNodeTreeNode{Node: node, Depth: depth, Children: build(node.ID, depth+1)})
		}
		return result
	}
	result := build(0, 1)
	for _, node := range nodes {
		if !visited[node.ID] {
			result = append(result, KnowledgeBaseNodeTreeNode{Node: node, Depth: 1})
		}
	}
	return result
}

// BuildKnowledgeBaseDepartmentTree 构建知识库部门，并保持调用方约定的输入、输出和错误边界。
func BuildKnowledgeBaseDepartmentTree(departments []model.Department) []KnowledgeBaseDepartmentTreeNode {
	byParent := make(map[int64][]model.Department)
	known := make(map[int64]bool, len(departments))
	for _, department := range departments {
		known[department.ID] = true
	}
	for _, department := range departments {
		parentID := department.ParentID
		if parentID == department.ID || (parentID > 0 && !known[parentID]) {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], department)
	}
	visited := make(map[int64]bool, len(departments))
	var build func(int64, int) []KnowledgeBaseDepartmentTreeNode
	build = func(parentID int64, depth int) []KnowledgeBaseDepartmentTreeNode {
		result := make([]KnowledgeBaseDepartmentTreeNode, 0)
		for _, department := range byParent[parentID] {
			if visited[department.ID] {
				continue
			}
			visited[department.ID] = true
			result = append(result, KnowledgeBaseDepartmentTreeNode{Department: department, Depth: depth, Children: build(department.ID, depth+1)})
		}
		return result
	}
	result := build(0, 1)
	for _, department := range departments {
		if !visited[department.ID] {
			result = append(result, KnowledgeBaseDepartmentTreeNode{Department: department, Depth: 1})
		}
	}
	return result
}

// knowledgeBasePath 生成知识库，并保持调用方约定的输入、输出和错误边界。
func knowledgeBasePath(projectID, knowledgeBaseID, nodeID int64) string {
	values := url.Values{}
	if projectID > 0 {
		values.Set("project_id", strconv.FormatInt(projectID, 10))
	}
	if knowledgeBaseID > 0 {
		values.Set("knowledge_base_id", strconv.FormatInt(knowledgeBaseID, 10))
	}
	if nodeID > 0 {
		values.Set("node_id", strconv.FormatInt(nodeID, 10))
	}
	if len(values) == 0 {
		return "/knowledge-base"
	}
	return "/knowledge-base?" + values.Encode()
}

// knowledgeBasePermissionPath 生成知识库权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func knowledgeBasePermissionPath(data KnowledgeBasePageData, departmentID int64) string {
	values := url.Values{"project_id": {strconv.FormatInt(data.ProjectID, 10)}, "view": {"permissions"}}
	if departmentID > 0 {
		values.Set("department_id", strconv.FormatInt(departmentID, 10))
	}
	return "/knowledge-base?" + values.Encode()
}

// knowledgeBaseFormPath 生成知识库表单，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseFormPath(data KnowledgeBasePageData, mode string, parentID int64) string {
	base := knowledgeBasePath(data.ProjectID, data.SelectedLibrary.ID, data.SelectedNode.ID)
	separator := "?"
	if strings.Contains(base, "?") {
		separator = "&"
	}
	base += separator + "form=" + url.QueryEscape(mode)
	if parentID > 0 {
		base += "&parent_id=" + strconv.FormatInt(parentID, 10)
	}
	return base
}

// knowledgeBaseNodeTypeLabel 生成知识库节点标签，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeTypeLabel(value string) string {
	return map[string]string{
		"text": "文本", "date": "日期", "time": "时间", "number": "数值", "list": "列表",
		"single": "单选框", "multiple": "复选框", "system_dictionary": "系统字典",
		"image": "图片",
	}[value]
}

// knowledgeBaseNodeTypeOptions 构建知识库节点选项，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeTypeOptions() []ResourceOption {
	return []ResourceOption{
		{Value: "text", Label: "文本"},
		{Value: "date", Label: "日期"},
		{Value: "time", Label: "时间"},
		{Value: "number", Label: "数值"},
		{Value: "list", Label: "列表"},
		{Value: "single", Label: "单选框"},
		{Value: "multiple", Label: "复选框"},
		{Value: "system_dictionary", Label: "系统字典"},
		{Value: "image", Label: "图片"},
	}
}

// knowledgeBaseSupportsOptions 构建知识库选项，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseSupportsOptions(valueType string) bool {
	return valueType == "list" || valueType == "single" || valueType == "multiple"
}

// knowledgeBaseStatusLabel 生成知识库状态标签，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseStatusLabel(status string) string {
	if status == "1" {
		return "停用"
	}
	return "启用"
}

// knowledgeBaseStatusClass 生成知识库状态，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseStatusClass(status string) string {
	if status == "1" {
		return "knowledge-status is-disabled"
	}
	return "knowledge-status is-active"
}

// knowledgeBaseSelectedClass 生成知识库，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseSelectedClass(base string, selected bool) string {
	if selected {
		return base + " is-selected"
	}
	return base
}

// knowledgeBaseTabClass 生成知识库，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseTabClass(selected bool) string {
	if selected {
		return "is-active"
	}
	return ""
}

// knowledgeBaseLibraryAction 执行知识库目录操作，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseLibraryAction(data KnowledgeBasePageData) string {
	if data.FormMode == "library-edit" {
		return "/knowledge-base/libraries/" + strconv.FormatInt(data.SelectedLibrary.ID, 10) + "/update"
	}
	return "/knowledge-base/libraries/create"
}

// knowledgeBaseNodeAction 执行知识库节点操作，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeAction(data KnowledgeBasePageData) string {
	if data.FormMode == "node-create" {
		return "/knowledge-base/nodes/create"
	}
	return "/knowledge-base/nodes/" + strconv.FormatInt(data.SelectedNode.ID, 10) + "/update"
}

// knowledgeBaseLibraryExportPath 生成知识库目录导出，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseLibraryExportPath(data KnowledgeBasePageData) string {
	return "/knowledge-base/libraries/" + strconv.FormatInt(data.SelectedLibrary.ID, 10) + "/export?project_id=" + strconv.FormatInt(data.ProjectID, 10)
}

// knowledgeBaseNodeOptionsExportPath 生成知识库节点选项导出，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeOptionsExportPath(data KnowledgeBasePageData) string {
	return "/knowledge-base/nodes/" + strconv.FormatInt(data.SelectedNode.ID, 10) + "/options/export?knowledge_base_id=" + strconv.FormatInt(data.SelectedLibrary.ID, 10) + "&project_id=" + strconv.FormatInt(data.ProjectID, 10)
}

// knowledgeBaseOptionsProvided 执行知识库选项，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseOptionsProvided(data KnowledgeBasePageData) string {
	if data.OptionsTruncated {
		return "0"
	}
	return "1"
}

// knowledgeBaseOptionCountLabel 生成知识库选项数量标签，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseOptionCountLabel(data KnowledgeBasePageData) string {
	if data.HasSelectedNode {
		return fmt.Sprintf("%s · %d 条", knowledgeBaseNodeTypeLabel(data.NodeForm.ValueType), data.SelectedNode.OptionCount)
	}
	return knowledgeBaseNodeTypeLabel(data.NodeForm.ValueType)
}

// knowledgeBaseNodeFormHeading 生成知识库节点表单，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseNodeFormHeading(data KnowledgeBasePageData) string {
	if data.FormMode == "node-create" {
		return "新增知识库节点"
	}
	return "修改知识库节点"
}

// knowledgeBaseLibraryFormHeading 生成知识库目录表单，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseLibraryFormHeading(data KnowledgeBasePageData) string {
	if data.FormMode == "library-edit" {
		return "修改知识库"
	}
	return "新增知识库"
}

// knowledgeBaseOptionRows 构建知识库选项，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseOptionRows(data KnowledgeBasePageData) []model.KnowledgeBaseNodeOption {
	rows := append([]model.KnowledgeBaseNodeOption(nil), data.NodeForm.Options...)
	if knowledgeBaseSupportsOptions(data.NodeForm.ValueType) || data.FormMode == "node-create" {
		rows = append(rows, model.KnowledgeBaseNodeOption{OrderNum: len(rows) + 1, Status: "0"})
	}
	return rows
}
