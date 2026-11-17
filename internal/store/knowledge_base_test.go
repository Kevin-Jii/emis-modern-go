// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：knowledge_base_test.go
// 功能说明：验证知识库的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestKnowledgeBaseMigrationDefinesDepartmentScopedContent 验证知识库数据库迁移部门的预期行为、异常边界和回归约束。
func TestKnowledgeBaseMigrationDefinesDepartmentScopedContent(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "064_knowledge_base.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, expected := range []string{
		"CREATE TABLE IF NOT EXISTS knowledge_bases",
		"CREATE TABLE IF NOT EXISTS knowledge_base_nodes",
		"CREATE TABLE IF NOT EXISTS knowledge_base_node_options",
		"CREATE TABLE IF NOT EXISTS department_knowledge_bases",
		"PRIMARY KEY (project_id, dept_id, knowledge_base_id)",
		"system:knowledge-base:*",
		"'/knowledge-base'",
	} {
		if !strings.Contains(sqlText, expected) {
			t.Fatalf("knowledge base migration is missing %q", expected)
		}
	}
}

// TestKnowledgeBaseExcelMigrationAddsSearchMetadataAndImageType 验证知识库表格数据库迁移检索元数据的预期行为、异常边界和回归约束。
func TestKnowledgeBaseExcelMigrationAddsSearchMetadataAndImageType(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "065_knowledge_base_excel_options.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, expected := range []string{"pinyin_code", "wubi_code", "comment", "business_domain", "max_length", "'image'"} {
		if !strings.Contains(sqlText, expected) {
			t.Fatalf("knowledge base Excel migration is missing %q", expected)
		}
	}
}

// TestKnowledgeBaseOptionValueMigrationPreservesCaseDistinctCodes 验证知识库选项数据库迁移编码的预期行为、异常边界和回归约束。
func TestKnowledgeBaseOptionValueMigrationPreservesCaseDistinctCodes(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "066_knowledge_base_option_value_case_sensitive.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "COLLATE utf8mb4_bin") {
		t.Fatal("knowledge base option values must use a case-sensitive collation")
	}
}

// TestClinicalDictionaryMigrationCreatesIndependentMaintenanceMenus 验证临床字典数据库迁移新增维护菜单的预期行为、异常边界和回归约束。
func TestClinicalDictionaryMigrationCreatesIndependentMaintenanceMenus(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "067_surgery_and_disease_dictionaries.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, expected := range []string{
		"SURGERY_DICTIONARY", "DISEASE_DICTIONARY", "SURGERY_DICTIONARY_ITEMS", "DISEASE_DICTIONARY_ITEMS",
		"'/surgery-dictionary'", "'/disease-dictionary'", "ADD COLUMN version", "idx_knowledge_options_value_search",
	} {
		if !strings.Contains(sqlText, expected) {
			t.Fatalf("clinical dictionary migration is missing %q", expected)
		}
	}
}

// TestNormalizeKnowledgeDictionaryMutation 验证知识库字典变更的预期行为、异常边界和回归约束。
func TestNormalizeKnowledgeDictionaryMutation(t *testing.T) {
	input := model.KnowledgeDictionaryMutation{
		Code: " A00.001 ", Name: " 霍乱 ", PinyinCode: " HL ", WubiCode: " AI ",
		Comment: " 备注 ", OrderNum: 3, Status: "1", Version: 2,
	}
	if err := normalizeKnowledgeDictionaryMutation(&input, true); err != nil {
		t.Fatal(err)
	}
	if input.Code != "A00.001" || input.Name != "霍乱" || input.PinyinCode != "HL" || input.Status != "1" {
		t.Fatalf("unexpected normalized dictionary entry: %#v", input)
	}
	input.Version = 0
	if err := normalizeKnowledgeDictionaryMutation(&input, true); !errors.Is(err, ErrInvalidKnowledgeBase) {
		t.Fatalf("updates must require a version, got %v", err)
	}
}

// TestNormalizeKnowledgeDictionaryQueryBoundsPagination 验证知识库字典查询的预期行为、异常边界和回归约束。
func TestNormalizeKnowledgeDictionaryQueryBoundsPagination(t *testing.T) {
	query := normalizeKnowledgeDictionaryQuery(model.KnowledgeDictionaryQuery{Keyword: "  A00 ", Status: "9", Page: -2, PageSize: 500})
	if query.Keyword != "A00" || query.Status != "" || query.Page != 1 || query.PageSize != 50 {
		t.Fatalf("unexpected normalized query: %#v", query)
	}
	if pages := knowledgeDictionaryTotalPages(101, 50); pages != 3 {
		t.Fatalf("unexpected total pages: %d", pages)
	}
}

// TestNormalizeKnowledgeBaseNodeMutationValidatesOptions 验证知识库节点变更校验选项的预期行为、异常边界和回归约束。
func TestNormalizeKnowledgeBaseNodeMutationValidatesOptions(t *testing.T) {
	input := model.KnowledgeBaseNodeMutation{
		Code: "7", Name: "意识", ValueType: "multiple", Status: "0",
		Options: []model.KnowledgeBaseNodeOption{
			{Text: "意识正常", Value: "1", OrderNum: 1},
			{Text: "", Value: "", OrderNum: 2},
			{Text: "嗜睡", Value: "2", OrderNum: 3},
		},
	}
	if err := normalizeKnowledgeBaseNodeMutation(&input); err != nil {
		t.Fatal(err)
	}
	if len(input.Options) != 2 || input.Options[1].Text != "嗜睡" {
		t.Fatalf("blank option rows should be ignored: %#v", input.Options)
	}

	input.Options = append(input.Options, model.KnowledgeBaseNodeOption{Text: "重复", Value: "2"})
	if err := normalizeKnowledgeBaseNodeMutation(&input); !errors.Is(err, ErrInvalidKnowledgeBase) {
		t.Fatalf("duplicate option values must be rejected, got %v", err)
	}
}

// TestNormalizeKnowledgeBaseNodeMutationClearsIrrelevantOptions 验证知识库节点变更选项的预期行为、异常边界和回归约束。
func TestNormalizeKnowledgeBaseNodeMutationClearsIrrelevantOptions(t *testing.T) {
	input := model.KnowledgeBaseNodeMutation{
		Code: "temperature", Name: "体温", ValueType: "number", DictionaryType: "SHOULD_CLEAR",
		Options: []model.KnowledgeBaseNodeOption{{Text: "异常", Value: "1"}},
	}
	if err := normalizeKnowledgeBaseNodeMutation(&input); err != nil {
		t.Fatal(err)
	}
	if input.DictionaryType != "" || len(input.Options) != 0 {
		t.Fatalf("number nodes must not retain dictionary or option data: %#v", input)
	}
}

// TestNormalizedPositiveIDsRemovesInvalidAndDuplicateValues 验证关联标识规范化会过滤非正数、去重并排序。
func TestNormalizedPositiveIDsRemovesInvalidAndDuplicateValues(t *testing.T) {
	ids := normalizedPositiveIDs([]int64{9, 0, 3, 9, -1, 5})
	if len(ids) != 3 || ids[0] != 3 || ids[1] != 5 || ids[2] != 9 {
		t.Fatalf("unexpected normalized ids: %#v", ids)
	}
}

func TestKnowledgeDictionarySeedSpecAcceptsOfficialCodes(t *testing.T) {
	if _, ok := knowledgeDictionarySeedSpec("SURGERY_DICTIONARY", "SURGERY_DICTIONARY_ITEMS"); !ok {
		t.Fatal("surgery dictionary seed spec missing")
	}
	if _, ok := knowledgeDictionarySeedSpec("DISEASE_DICTIONARY", "DISEASE_DICTIONARY_ITEMS"); !ok {
		t.Fatal("disease dictionary seed spec missing")
	}
	if _, ok := knowledgeDictionarySeedSpec("SURGERY_DICTIONARY", "WRONG"); ok {
		t.Fatal("unknown dictionary pair should be rejected")
	}
}
