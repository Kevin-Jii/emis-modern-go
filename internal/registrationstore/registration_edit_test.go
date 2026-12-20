// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：registration_edit_test.go
// 功能说明：验证登记编辑的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationstore

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestRegistrationEditMigrationDefinesScopedVersionedAggregate 验证登记编辑数据库迁移的预期行为、异常边界和回归约束。
func TestRegistrationEditMigrationDefinesScopedVersionedAggregate(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "046_registration_edit.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS registration_edit_details",
		"CREATE TABLE IF NOT EXISTS registration_outcomes",
		"FOREIGN KEY (project_id, emg_seq)",
		"REFERENCES patients(project_id, emg_seq)",
		"version BIGINT NOT NULL DEFAULT 1",
		"status IN ('ACTIVE', 'DELETED')",
		"STR_TO_DATE(p.sql_dat",
		"CONCAT(pm.project_id, ':REGISTRATION_EDIT:0000')",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("registration edit migration is missing %q", required)
		}
	}
}

// TestRegistrationEditMigrationRegistersVueComponent 验证登记编辑菜单切换到 Vue 3 组件键。
func TestRegistrationEditMigrationRegistersVueComponent(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "091_register_edit_application.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"component_key = 'register-edit'",
		"'/registration-edit/records'",
		"patient_context_required = 1",
		"REGISTRATION_EDIT",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("register edit application migration is missing %q", required)
		}
	}
}

// TestMissingRelationErrorDetectsAbsentCatalogTables 验证拆库后平台表缺失时的识别边界。
func TestMissingRelationErrorDetectsAbsentCatalogTables(t *testing.T) {
	if !isMissingRelationError(errors.New("Error 1146: Table 'emis_emergency.departments' doesn't exist")) {
		t.Fatal("MySQL missing table must be treated as absent catalog")
	}
	if !isMissingRelationError(errors.New("no such table: project_dictionary_items")) {
		t.Fatal("SQLite missing table must be treated as absent catalog")
	}
	if isMissingRelationError(errors.New("connection refused")) {
		t.Fatal("unrelated errors must not be treated as missing tables")
	}
}

// TestRegistrationEditDictionaryKeysMapLegacyControls 验证登记编辑字典旧版兼容的预期行为、异常边界和回归约束。
func TestRegistrationEditDictionaryKeysMapLegacyControls(t *testing.T) {
	tests := map[string]string{
		"CST_DSP_COD": "brqx",
		"EMG_FK_COD":  "fenke",
		"CMP_PSN_COD": "psry",
		"NRS_TTBW":    "nrs_ttbw",
	}
	for input, expected := range tests {
		if actual := registrationEditDictionaryKey(input); actual != expected {
			t.Fatalf("%s mapped to %s, want %s", input, actual, expected)
		}
	}
	if validRegistrationEditTypeCode("bad/type") {
		t.Fatal("dictionary type path separators must be rejected")
	}
}

// TestMergeRegistrationEditPatientFieldsUsesCanonicalPatientBoundary 验证登记编辑患者字段患者的预期行为、异常边界和回归约束。
func TestMergeRegistrationEditPatientFieldsUsesCanonicalPatientBoundary(t *testing.T) {
	fields := map[string]any{"cstNam": "stale", "ownerUserId": int64(999), "mewsSco": 3}
	mergeRegistrationEditPatientFields(fields, registrationEditPatient{
		Name: "canonical", VisitCard: "V-1", DepartmentID: 20, OwnerUserID: 7,
	})
	if fields["cstNam"] != "canonical" || fields["vstCad"] != "V-1" || fields["mewsSco"] != 3 {
		t.Fatalf("patient/detail merge crossed the canonical field boundary: %#v", fields)
	}
}

type registrationEditAuditFailingExecutor struct{ called bool }

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (executor *registrationEditAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	executor.called = true
	return nil, errors.New("audit insert failed")
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (*registrationEditAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

// TestRegistrationEditAuditFailureIsReturnedToTransactionCaller 验证登记编辑审计事务的预期行为、异常边界和回归约束。
func TestRegistrationEditAuditFailureIsReturnedToTransactionCaller(t *testing.T) {
	executor := &registrationEditAuditFailingExecutor{}
	err := writeRegistrationEditAudit(context.Background(), executor, model.User{ID: 8, Username: "operator"},
		model.RegistrationEditAuditEvent{
			Module: model.RegistrationEditPermissionModule, Action: "update", Method: "PUT", Path: "/registrations/emg-info",
		}, "registration", 41, 2)
	if !executor.called || err == nil {
		t.Fatalf("audit failure must abort the business transaction: called=%v err=%v", executor.called, err)
	}
}
