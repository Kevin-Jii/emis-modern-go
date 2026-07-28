// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：knowledge_base_test.go
// 功能说明：验证知识库的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
)

type knowledgeBaseNodeSearchStoreStub struct {
	summaryCalls int
	searchCalls  int
	projectID    int64
	libraryID    int64
	keyword      string
	activeOnly   bool
	limit        int
}

// ListKnowledgeBaseNodeSummaries 查询知识库节点汇总，并保持调用方约定的输入、输出和错误边界。
func (stub *knowledgeBaseNodeSearchStoreStub) ListKnowledgeBaseNodeSummaries(_ context.Context, projectID, libraryID int64, activeOnly bool) ([]model.KnowledgeBaseNode, error) {
	stub.summaryCalls++
	stub.projectID = projectID
	stub.libraryID = libraryID
	stub.activeOnly = activeOnly
	return []model.KnowledgeBaseNode{
		{ID: 11, ValueType: "single"},
		{ID: 12, ValueType: "text"},
		{ID: 13, ValueType: "multiple"},
	}, nil
}

// SearchKnowledgeBaseOptions 检索知识库选项，并保持调用方约定的输入、输出和错误边界。
func (stub *knowledgeBaseNodeSearchStoreStub) SearchKnowledgeBaseOptions(_ context.Context, projectID, libraryID int64, keyword string, activeOnly bool, limit int) (map[int64][]model.KnowledgeBaseNodeOption, error) {
	stub.searchCalls++
	stub.projectID = projectID
	stub.libraryID = libraryID
	stub.keyword = keyword
	stub.activeOnly = activeOnly
	stub.limit = limit
	return map[int64][]model.KnowledgeBaseNodeOption{
		11: {{ID: 101, Text: "阑尾切除术", Value: "47.01"}},
		12: {{ID: 102, Text: "不应挂载", Value: "ignored"}},
		13: {{ID: 103, Text: "腹腔镜手术", Value: "54.21"}},
	}, nil
}

// TestKnowledgeBaseRoutesRequireAuthentication 验证知识库路由认证的预期行为、异常边界和回归约束。
func TestKnowledgeBaseRoutesRequireAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	apiResponse := httptest.NewRecorder()
	handler.ServeHTTP(apiResponse, httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/knowledge-base/libraries", nil))
	if apiResponse.Code != http.StatusUnauthorized || !strings.Contains(apiResponse.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected API response: status=%d body=%s", apiResponse.Code, apiResponse.Body.String())
	}

	pageResponse := httptest.NewRecorder()
	handler.ServeHTTP(pageResponse, httptest.NewRequest(http.MethodGet, "/knowledge-base", nil))
	if pageResponse.Code != http.StatusSeeOther || !strings.HasPrefix(pageResponse.Header().Get("Location"), "/login") {
		t.Fatalf("unexpected page response: status=%d location=%q", pageResponse.Code, pageResponse.Header().Get("Location"))
	}

	for _, target := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/knowledge-base/import"},
		{http.MethodGet, "/knowledge-base/libraries/9/export?project_id=101"},
		{http.MethodGet, "/knowledge-base/nodes/7/options/export?project_id=101&knowledge_base_id=9"},
		{http.MethodGet, "/surgery-dictionary"},
		{http.MethodPost, "/surgery-dictionary/import"},
		{http.MethodGet, "/disease-dictionary/export?project_id=101"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(target.method, target.path, nil))
		if response.Code != http.StatusSeeOther || !strings.HasPrefix(response.Header().Get("Location"), "/login") {
			t.Fatalf("route %s %s did not require authentication: status=%d location=%q", target.method, target.path, response.Code, response.Header().Get("Location"))
		}
	}
}

// TestKnowledgeBaseNodeFromValuesKeepsParallelOptionRows 验证知识库节点选项的预期行为、异常边界和回归约束。
func TestKnowledgeBaseNodeFromValuesKeepsParallelOptionRows(t *testing.T) {
	input := knowledgeBaseNodeFromValues(url.Values{
		"parentId":        {"2"},
		"code":            {"7"},
		"name":            {"意识"},
		"valueType":       {"multiple"},
		"version":         {"3"},
		"optionsProvided": {"1"},
		"businessDomain":  {"physical_exam"},
		"maxLength":       {"32"},
		"optionText":      {"意识正常", "嗜睡"},
		"optionValue":     {"1", "2"},
		"optionOrder":     {"1", "2"},
		"optionStatus":    {"0", "1"},
	})
	if input.ParentID != 2 || input.Version != 3 || !input.OptionsProvided || input.BusinessDomain != "physical_exam" || input.MaxLength != 32 || len(input.Options) != 2 {
		t.Fatalf("unexpected node input: %#v", input)
	}
	if input.Options[1].Text != "嗜睡" || input.Options[1].Value != "2" || input.Options[1].Status != "1" {
		t.Fatalf("option columns lost their row alignment: %#v", input.Options)
	}
}

// TestKnowledgeBasePageURLSeparatesNodeAndDepartmentSelection 验证知识库页面地址节点部门的预期行为、异常边界和回归约束。
func TestKnowledgeBasePageURLSeparatesNodeAndDepartmentSelection(t *testing.T) {
	contentURL := knowledgeBasePageURL(101, 9, 7, "")
	if contentURL != "/knowledge-base?knowledge_base_id=9&node_id=7&project_id=101" {
		t.Fatalf("unexpected content URL: %s", contentURL)
	}
	permissionURL := knowledgeBasePageURL(101, 9, 7, "permissions")
	if permissionURL != "/knowledge-base?department_id=7&project_id=101&view=permissions" {
		t.Fatalf("unexpected permission URL: %s", permissionURL)
	}
}

// TestKnowledgeBaseAPIOptionQueryEnablesBoundedSearch 验证知识库选项查询检索的预期行为、异常边界和回归约束。
func TestKnowledgeBaseAPIOptionQueryEnablesBoundedSearch(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?keyword=appendectomy&optionLimit=80", nil)
	keyword, limit, limited, err := knowledgeBaseAPIOptionQuery(request)
	if err != nil || keyword != "appendectomy" || limit != 80 || !limited {
		t.Fatalf("unexpected bounded option query: keyword=%q limit=%d limited=%t err=%v", keyword, limit, limited, err)
	}

	request = httptest.NewRequest(http.MethodGet, "/?keyword=阑尾", nil)
	keyword, limit, limited, err = knowledgeBaseAPIOptionQuery(request)
	if err != nil || keyword != "阑尾" || limit != 100 || !limited {
		t.Fatalf("keyword searches should use the default bound: keyword=%q limit=%d limited=%t err=%v", keyword, limit, limited, err)
	}

	request = httptest.NewRequest(http.MethodGet, "/", nil)
	_, limit, limited, err = knowledgeBaseAPIOptionQuery(request)
	if err != nil || limit != 0 || limited {
		t.Fatalf("legacy full-node requests should stay unchanged: limit=%d limited=%t err=%v", limit, limited, err)
	}

	request = httptest.NewRequest(http.MethodGet, "/?optionLimit=201", nil)
	if _, _, _, err = knowledgeBaseAPIOptionQuery(request); err == nil {
		t.Fatal("optionLimit above the API maximum must fail")
	}
}

// TestLoadKnowledgeBaseNodeSearchUsesTwoQueriesAndGroupsOptions 验证知识库节点检索查询选项的预期行为、异常边界和回归约束。
func TestLoadKnowledgeBaseNodeSearchUsesTwoQueriesAndGroupsOptions(t *testing.T) {
	stub := &knowledgeBaseNodeSearchStoreStub{}
	nodes, err := loadKnowledgeBaseNodeSearch(context.Background(), stub, 101, 9, " 阑尾 ", 80)
	if err != nil {
		t.Fatal(err)
	}
	if stub.summaryCalls != 1 || stub.searchCalls != 1 {
		t.Fatalf("bounded knowledge search must use one node query and one option query: summaries=%d options=%d", stub.summaryCalls, stub.searchCalls)
	}
	if stub.projectID != 101 || stub.libraryID != 9 || stub.keyword != " 阑尾 " || stub.limit != 80 || !stub.activeOnly {
		t.Fatalf("bounded search arguments were not preserved: %#v", stub)
	}
	if len(nodes) != 3 || len(nodes[0].Options) != 1 || nodes[0].Options[0].ID != 101 {
		t.Fatalf("single-choice options were not grouped by node id: %#v", nodes)
	}
	if len(nodes[1].Options) != 0 {
		t.Fatalf("text nodes must not receive stale option rows: %#v", nodes[1])
	}
	if len(nodes[2].Options) != 1 || nodes[2].Options[0].ID != 103 {
		t.Fatalf("multiple-choice options were not grouped by node id: %#v", nodes[2])
	}
}
