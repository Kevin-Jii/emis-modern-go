// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：medications_test.go
// 功能说明：验证药品的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMedicationManagementMigrationDefinesProjectScopedResource 验证药品管理数据库迁移资源的预期行为、异常边界和回归约束。
func TestMedicationManagementMigrationDefinesProjectScopedResource(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "069_medication_management.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, expected := range []string{
		"CREATE TABLE IF NOT EXISTS medications",
		"UNIQUE KEY uk_medications_project_code (project_id, drug_code)",
		"system:medications:*",
		"'药品管理'",
		"'/medications'",
	} {
		if !strings.Contains(sqlText, expected) {
			t.Fatalf("medication migration is missing %q", expected)
		}
	}
}

// TestMedicationAdminResourceIsRegistered 验证药品资源的预期行为、异常边界和回归约束。
func TestMedicationAdminResourceIsRegistered(t *testing.T) {
	resource, ok := AdminResource("medications")
	if !ok || resource.Permission != "medications" || resource.ReadOnly {
		t.Fatalf("unexpected medication resource registration: %#v, ok=%t", resource, ok)
	}
	if !strings.Contains(exposedTableQueries["medications"], "FROM medications") {
		t.Fatal("medication resource must expose the medication table query")
	}
}
