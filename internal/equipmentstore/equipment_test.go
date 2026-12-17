// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：equipment_test.go
// 功能说明：验证设备的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package equipmentstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEquipmentMigrationDefinesScopedVersionedLifecycleTables 验证设备数据库迁移表格的预期行为、异常边界和回归约束。
func TestEquipmentMigrationDefinesScopedVersionedLifecycleTables(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "011_equipment_management.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS equipment_devices",
		"CREATE TABLE IF NOT EXISTS equipment_loans",
		"CREATE TABLE IF NOT EXISTS equipment_repairs",
		"project_id BIGINT NOT NULL",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
		"UNIQUE KEY uk_equipment_device_project (device_id, project_id)",
		"UNIQUE KEY uk_equipment_device_number (project_id, device_type_code, device_no, active_device)",
		"UNIQUE KEY uk_equipment_loan_active (project_id, device_id, active_loan)",
		"UNIQUE KEY uk_equipment_repair_active (project_id, device_id, active_repair)",
		"FOREIGN KEY (device_id, project_id) REFERENCES equipment_devices(device_id, project_id)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("equipment migration is missing %q", required)
		}
	}
	if !strings.Contains(equipmentDeviceSelect, "d.department_id") || !strings.Contains(equipmentDeviceSelect, "d.version") {
		t.Fatal("device queries must return row ownership and optimistic version fields")
	}
}

// TestEquipmentMutationsKeepAuditInsideTransaction 验证设备变更审计事务的预期行为、异常边界和回归约束。
func TestEquipmentMutationsKeepAuditInsideTransaction(t *testing.T) {
	source, err := os.ReadFile("equipment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, method := range []string{
		"CreateEquipmentDeviceAudited",
		"UpdateEquipmentDeviceAudited",
		"DeleteEquipmentDeviceAudited",
		"CreateEquipmentLoanAudited",
		"ReturnEquipmentLoanAudited",
		"CreateEquipmentRepairAudited",
		"CompleteEquipmentRepairAudited",
	} {
		start := strings.Index(text, "func (s *Store) "+method)
		if start < 0 {
			t.Fatalf("missing method %s", method)
		}
		section := text[start:]
		if next := strings.Index(section[len("func "):], "\nfunc "); next >= 0 {
			section = section[:len("func ")+next]
		}
		if !strings.Contains(section, "BeginTx") || !strings.Contains(section, "writeEquipmentAudit(ctx, tx") || !strings.Contains(section, "tx.Commit") {
			t.Fatalf("%s must mutate and audit in one transaction", method)
		}
	}
}

// TestEquipmentLeaseMenuSeedUsesLeaseModule 验证设备菜单模块的预期行为、异常边界和回归约束。
func TestEquipmentLeaseMenuSeedUsesLeaseModule(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "018_seed_equipment_lease_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'pre-triage/equipment'",
		"'PRE_TRIAGE_LEASE'",
		"':PRE_TRIAGE_LEASE:0000'",
		"menu-pre-examination-triage/pre-lease-record/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("equipment lease menu seed is missing %q", required)
		}
	}
}
