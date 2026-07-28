// Package views（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：knowledge_dictionary_test.go
// 功能说明：验证知识库字典的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package views

import (
	"context"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestKnowledgeDictionaryPageRendersPaginatedMaintenanceSurface 验证知识库字典页面渲染维护的预期行为、异常边界和回归约束。
func TestKnowledgeDictionaryPageRendersPaginatedMaintenanceSurface(t *testing.T) {
	data := KnowledgeDictionaryPageData{
		User: model.User{ID: 1, RealName: "管理员"}, UserInitial: "管", Resource: "disease-dictionary",
		Path: "/disease-dictionary", Title: "疾病字典", ProjectID: 1,
		Projects:    []model.Project{{ID: 1, Code: "EMIS", Name: "急诊综合系统"}},
		Permissions: ResourcePermissions{Read: true, Create: true, Update: true, Delete: true},
		Entries:     []model.KnowledgeDictionaryEntry{{ID: 9, Code: "A00.001", Name: "霍乱", PinyinCode: "HL", WubiCode: "AI", Status: "0", Version: 1}},
		Page:        2, PageSize: 50, Total: 101, TotalPages: 3, ActiveCount: 100, InactiveCount: 1,
	}
	var rendered strings.Builder
	if err := KnowledgeDictionaryPage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, expected := range []string{"疾病字典", "A00.001", "霍乱", "导入 Excel", "导出 Excel", "新增条目", "第 2 / 3 页", "搜索编码、名称、拼音码、五笔码"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("dictionary page is missing %q", expected)
		}
	}
	if strings.Contains(html, "multiple required") {
		t.Fatal("scoped dictionary import must accept exactly one workbook")
	}
}

// TestKnowledgeDictionaryURLPreservesFilters 验证知识库字典地址筛选的预期行为、异常边界和回归约束。
func TestKnowledgeDictionaryURLPreservesFilters(t *testing.T) {
	data := KnowledgeDictionaryPageData{Path: "/surgery-dictionary", ProjectID: 1, Query: "38.86", Status: "0", PageSize: 100}
	path := knowledgeDictionaryPageURL(data, 3)
	for _, expected := range []string{"project_id=1", "q=38.86", "status=0", "page_size=100", "page=3"} {
		if !strings.Contains(path, expected) {
			t.Fatalf("pagination URL lost %q: %s", expected, path)
		}
	}
}
