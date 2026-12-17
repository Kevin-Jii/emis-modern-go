// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：doctor_workstation_test.go
// 功能说明：验证医生工作站的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDoctorWorkstationMigrationSharesOrdersAndSeedsThreePermissions 验证医生工作站数据库迁移医嘱权限的预期行为、异常边界和回归约束。
func TestDoctorWorkstationMigrationSharesOrdersAndSeedsThreePermissions(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "026_doctor_workstation_resources.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"nurse_workstation_records", "STOPPED", "DOCTOR_ORDER",
		"DOCTOR_ORDER_REVOCATION", "DOCTOR_FEE_CANCELLATION",
		"doctor/orders", "doctor/order-revocations", "doctor/fee-cancellations",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("doctor workstation migration is missing %q", required)
		}
	}
}

// TestDoctorOrderEntryMigrationDefinesCatalogOptionsAndHiddenRoute 验证医生医嘱录入数据库迁移选项路由的预期行为、异常边界和回归约束。
func TestDoctorOrderEntryMigrationDefinesCatalogOptionsAndHiddenRoute(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "070_doctor_order_entry.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"doctor_order_catalog_items", "system_code", "conversion_ratio", "default_route_code", "default_frequency_code",
		"'YIZHU_GYFS'", "'YIZHU_PL'", "'YIZHU_LYPC'", "'JLDW'",
		"'doctor-order-entry'", "'/doctor/order-entry'", "'DOCTOR_ORDER'",
		"navigation_visible=0", "patient_context_required=1",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("doctor order-entry migration is missing %q", required)
		}
	}
}

// TestDoctorOrderEntryMigrationExtendsMedicationManagementSchema 验证医生医嘱录入数据库迁移药品管理数据库结构的预期行为、异常边界和回归约束。
func TestDoctorOrderEntryMigrationExtendsMedicationManagementSchema(t *testing.T) {
	medicationSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "069_medication_management.sql"))
	if err != nil {
		t.Fatal(err)
	}
	orderEntrySQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "070_doctor_order_entry.sql"))
	if err != nil {
		t.Fatal(err)
	}
	base := string(medicationSQL)
	extension := string(orderEntrySQL)
	for _, existingColumn := range []string{"dosage_form", "unit", "category", "status"} {
		if !strings.Contains(base, existingColumn) {
			t.Fatalf("medication migration is missing expected base column %q", existingColumn)
		}
		if strings.Contains(extension, "ADD COLUMN "+existingColumn+" ") {
			t.Fatalf("order-entry migration must reuse medication column %q instead of adding it again", existingColumn)
		}
	}
	for _, addedColumn := range []string{"system_code", "dose_unit", "package_unit", "conversion_ratio", "default_dosage"} {
		if !strings.Contains(extension, "ADD COLUMN "+addedColumn+" ") {
			t.Fatalf("order-entry migration is missing medication extension column %q", addedColumn)
		}
	}
}
