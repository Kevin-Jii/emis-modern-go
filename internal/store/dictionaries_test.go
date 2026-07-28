// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：dictionaries_test.go
// 功能说明：验证字典的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProjectDictionaryMigrationSeparatesSystemAndProjectData 验证字典数据库迁移系统数据的预期行为、异常边界和回归约束。
func TestProjectDictionaryMigrationSeparatesSystemAndProjectData(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "007_project_dictionaries.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS project_dictionary_types",
		"CREATE TABLE IF NOT EXISTS project_dictionary_items",
		"UNIQUE KEY uk_project_dictionary_types_code (project_id, type_code)",
		"UNIQUE KEY uk_project_dictionary_items_code (project_id, type_code, info_code)",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("project dictionary migration is missing %q", required)
		}
	}
}
