// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：first_aid_test.go
// 功能说明：验证院前急救的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package firstaidstore

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFirstAidMigrationKeepsAppliedChecksumAndHistoricalPermissions 验证院前急救数据库迁移校验和权限的预期行为、异常边界和回归约束。
func TestFirstAidMigrationKeepsAppliedChecksumAndHistoricalPermissions(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "075_first_aid_web.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"first_aid_dynamic_forms", "first_aid_dynamic_form_records",
		"FIRST_AID_APP", "FIRST_AID_FORM_DESIGN", "FIRST_AID_FORM_RECORD",
		"version", "project_id", "role_menu_permissions",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("first aid migration is missing %q", required)
		}
	}
	const appliedChecksum = "5c502f6dc0a4b5a752a3f1afb38ba32cdc8ffaa382a42d016081442fd57fefcd"
	if checksum := fmt.Sprintf("%x", sha256.Sum256(content)); checksum != appliedChecksum {
		t.Fatalf("applied migration 075 must remain immutable: got %s", checksum)
	}
}

// TestFirstAidAndDynamicFormProjectsMigrationDefinesIndependentProjects 验证院前急救动态表单项目数据库迁移项目的预期行为、异常边界和回归约束。
func TestFirstAidAndDynamicFormProjectsMigrationDefinesIndependentProjects(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "077_first_aid_dynamic_form_projects.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"急救中心", "first-aid-web", "http://127.0.0.1:8711",
		"动态表单平台", "dynamic-form-web", "http://127.0.0.1:8712",
		"FIRST_AID_FORM_DESIGN", "FIRST_AID_FORM_RECORD",
		"DYNAMIC_FORM_DESIGNER", "DYNAMIC_FORM_RECORD", "campus_projects",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("project migration is missing %q", required)
		}
	}
}

// TestGlobalDynamicFormMigrationSeparatesDefinitionsFromProjectRecords 验证表单定义全局共享而填报记录继续按项目隔离。
func TestGlobalDynamicFormMigrationSeparatesDefinitionsFromProjectRecords(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "081_global_dynamic_form_definitions.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"referenced_table_name='first_aid_dynamic_forms'",
		"ADD PRIMARY KEY (form_id)",
		"ADD UNIQUE KEY uk_first_aid_form_code (form_code)",
		"FOREIGN KEY (form_id) REFERENCES first_aid_dynamic_forms(form_id)",
		"idx_first_aid_record_global_form",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("global dynamic form migration is missing %q", required)
		}
	}
}
