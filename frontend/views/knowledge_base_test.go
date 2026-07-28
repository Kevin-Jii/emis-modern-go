// Package views（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：knowledge_base_test.go
// 功能说明：验证知识库的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package views

import (
	"context"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestBuildKnowledgeBaseNodeTreeKeepsHierarchy 验证知识库节点的预期行为、异常边界和回归约束。
func TestBuildKnowledgeBaseNodeTreeKeepsHierarchy(t *testing.T) {
	nodes := []model.KnowledgeBaseNode{
		{ID: 1, Name: "一般情况"},
		{ID: 2, ParentID: 1, Name: "状态"},
		{ID: 3, ParentID: 2, Name: "意识"},
		{ID: 4, ParentID: 999, Name: "游离节点"},
	}
	tree := BuildKnowledgeBaseNodeTree(nodes)
	if len(tree) != 2 || tree[0].Node.ID != 1 || tree[1].Node.ID != 4 {
		t.Fatalf("unexpected roots: %#v", tree)
	}
	if len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 1 || tree[0].Children[0].Children[0].Depth != 3 {
		t.Fatalf("unexpected knowledge node hierarchy: %#v", tree[0])
	}
}

// TestKnowledgeBasePageExposesExcelImportAndExport 验证知识库页面表格导入导出的预期行为、异常边界和回归约束。
func TestKnowledgeBasePageExposesExcelImportAndExport(t *testing.T) {
	library := model.KnowledgeBase{ID: 10, ProjectID: 101, Code: "VITAL_SIGNS", Name: "体征", Status: "0", Version: 1}
	node := model.KnowledgeBaseNode{ID: 20, ProjectID: 101, KnowledgeBaseID: 10, Code: "7", Name: "意识", ValueType: "multiple", Status: "0", Version: 1}
	data := KnowledgeBasePageData{
		User:            model.User{ID: 1, RealName: "管理员"},
		UserInitial:     "管",
		ProjectID:       101,
		Projects:        []model.Project{{ID: 101, Code: "EMIS", Name: "急诊综合系统"}},
		Permissions:     ResourcePermissions{Read: true, Create: true, Update: true, Delete: true},
		Libraries:       []model.KnowledgeBase{library},
		SelectedLibrary: library,
		Nodes:           []model.KnowledgeBaseNode{node},
		NodeTree:        BuildKnowledgeBaseNodeTree([]model.KnowledgeBaseNode{node}),
		SelectedNode:    node,
		HasSelectedNode: true,
		NodeForm:        model.KnowledgeBaseNodeMutation{Code: "7", Name: "意识", ValueType: "multiple", Status: "0", Version: 1},
	}
	var rendered strings.Builder
	if err := KnowledgeBasePage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, expected := range []string{"知识库分类", "修改知识库节点", "部门权限", "节点选项", "导入 Excel", "导出知识库", "导出选项", "图片"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("knowledge base page is missing %q", expected)
		}
	}
	if !strings.Contains(html, "multiple required") || !strings.Contains(html, "enctype=\"multipart/form-data\"") {
		t.Fatalf("knowledge base import must accept multiple Excel files: %s", html)
	}
}

// TestKnowledgeBasePageProtectsLargeOptionSets 验证知识库页面选项的预期行为、异常边界和回归约束。
func TestKnowledgeBasePageProtectsLargeOptionSets(t *testing.T) {
	library := model.KnowledgeBase{ID: 10, ProjectID: 101, Code: "CM3", Name: "手术编码数据", Status: "0", Version: 1}
	node := model.KnowledgeBaseNode{ID: 20, ProjectID: 101, KnowledgeBaseID: 10, Code: "cm3", Name: "手术编码数据", ValueType: "list", OptionCount: 23040, Status: "0", Version: 1}
	data := KnowledgeBasePageData{
		User: model.User{ID: 1, RealName: "管理员"}, UserInitial: "管", ProjectID: 101,
		Projects:    []model.Project{{ID: 101, Code: "EMIS", Name: "急诊综合系统"}},
		Permissions: ResourcePermissions{Read: true, Create: true, Update: true}, Libraries: []model.KnowledgeBase{library},
		SelectedLibrary: library, Nodes: []model.KnowledgeBaseNode{node}, NodeTree: BuildKnowledgeBaseNodeTree([]model.KnowledgeBaseNode{node}),
		SelectedNode: node, HasSelectedNode: true, NodeForm: model.KnowledgeBaseNodeMutation{Code: "cm3", Name: "手术编码数据", ValueType: "list", Status: "0", Version: 1},
		OptionsTruncated: true, OptionEditLimit: 200,
	}
	var rendered strings.Builder
	if err := KnowledgeBasePage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	if !strings.Contains(html, "23040 条选项") || !strings.Contains(html, "页面编辑上限 200 条") || !strings.Contains(html, "name=\"optionsProvided\" value=\"0\"") {
		t.Fatalf("large option protection is missing: %s", html)
	}
}

// TestBuildKnowledgeBaseDepartmentTreeKeepsProjectHierarchy 验证知识库部门的预期行为、异常边界和回归约束。
func TestBuildKnowledgeBaseDepartmentTreeKeepsProjectHierarchy(t *testing.T) {
	departments := []model.Department{
		{ID: 1, Name: "急诊科"},
		{ID: 2, ParentID: 1, Name: "抢救室"},
	}
	tree := BuildKnowledgeBaseDepartmentTree(departments)
	if len(tree) != 1 || len(tree[0].Children) != 1 || tree[0].Children[0].Department.ID != 2 {
		t.Fatalf("unexpected department tree: %#v", tree)
	}
}
