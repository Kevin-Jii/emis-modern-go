// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：patient_operations_test.go
// 功能说明：验证患者操作的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientstore

import (
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPatientWhereAppliesSoftDeleteAnd72HourRetention 验证患者筛选条件的预期行为、异常边界和回归约束。
func TestPatientWhereAppliesSoftDeleteAnd72HourRetention(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args := storehelper.PatientWhere(user, 12, model.PatientListQuery{Max24HzlFlag: "2"})
	clause := strings.Join(where, " AND ")
	for _, required := range []string{"deleted_at IS NULL", "cst_dsp_cod IN ('6','11')", "INTERVAL 72 HOUR", "sql_dat = ''"} {
		if !strings.Contains(clause, required) {
			t.Fatalf("72-hour patient filter is missing %q: %s", required, clause)
		}
	}
	if len(args) != 1 || args[0] != int64(12) {
		t.Fatalf("unexpected patient filter arguments: %#v", args)
	}
}

// TestGreenChannelProfileRequiresPersistedLegacyIdentityFields 验证绿色通道个人资料旧版兼容字段的预期行为、异常边界和回归约束。
func TestGreenChannelProfileRequiresPersistedLegacyIdentityFields(t *testing.T) {
	complete := patientOperationRecord{
		BingrenID: "MPI-1", VisitCard: "V-1", PatientName: "张三", IdentityNumber: "3301",
		Phone: "13800000000", BirthDate: "1990-01-01", SexCode: "0",
	}
	if err := validatePatientGreenChannelProfile(complete, true); err != nil {
		t.Fatalf("complete green-channel profile was rejected: %v", err)
	}
	complete.Phone = ""
	if err := validatePatientGreenChannelProfile(complete, true); err == nil || !strings.Contains(err.Error(), "电话号码") {
		t.Fatalf("missing phone must be reported, got %v", err)
	}
	if err := validatePatientGreenChannelProfile(patientOperationRecord{}, false); err == nil || !strings.Contains(err.Error(), "病人主索引") {
		t.Fatalf("closing green channel must still require patient identity, got %v", err)
	}
}

// TestOutcomeHelpersKeepLegacyNursingAndDisposalSemantics 验证去向旧版兼容护理的预期行为、异常边界和回归约束。
func TestOutcomeHelpersKeepLegacyNursingAndDisposalSemantics(t *testing.T) {
	input := model.PatientOutcomeCreateInput{EscortNurse: " 护士甲 ", DisposalFlag: 1, DisposalDetails: " 吸氧,监护 "}
	if got := patientOutcomeNurseName(input, model.User{RealName: "当前用户"}); got != "护士甲" {
		t.Fatalf("escort nurse was not kept: %q", got)
	}
	if got := normalizedDisposalDetails(input); got != "吸氧,监护" {
		t.Fatalf("disposal details were not normalized: %q", got)
	}
	input.DisposalFlag = 0
	if got := normalizedDisposalDetails(input); got != "" {
		t.Fatalf("unchecked disposal details must be cleared: %q", got)
	}
}

// TestPatientOutcomeBedAssignmentKeepsCurrentBedUntilExplicitClear 验证患者去向床位当前床位的预期行为、异常边界和回归约束。
func TestPatientOutcomeBedAssignmentKeepsCurrentBedUntilExplicitClear(t *testing.T) {
	content, err := os.ReadFile("patient_helpers.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	start := strings.Index(source, "func applyPatientOutcomeBed")
	end := strings.Index(source[start:], "\nfunc verifyPatientOutcomeBedAssignment")
	if start < 0 || end < 0 {
		t.Fatal("patient outcome bed assignment helpers are missing")
	}
	body := source[start : start+end]
	noBedStart := strings.Index(body, "if input.BedID == 0 {")
	assignmentStart := strings.Index(body, "ids := []int64{input.BedID}")
	if noBedStart < 0 || assignmentStart < 0 || assignmentStart <= noBedStart {
		t.Fatal("patient outcome bed branches are incomplete")
	}
	noBedBranch := body[noBedStart:assignmentStart]
	for _, destructiveCall := range []string{"updateRoomObservationBedAssignment", "clearRoomObservationPatientBed"} {
		if strings.Contains(noBedBranch, destructiveCall) {
			t.Fatalf("outcome without a selected bed must not implicitly clear the current bed: %s", destructiveCall)
		}
	}
	if !strings.Contains(body, "verifyPatientOutcomeBedAssignment(ctx, tx") {
		t.Fatal("patient outcome must verify the target bed assignment before commit")
	}
}

// TestWorkstationPatientOperationMigrationOwnsOnlyMissingResources 验证工作站患者操作数据库迁移资源的预期行为、异常边界和回归约束。
func TestWorkstationPatientOperationMigrationOwnsOnlyMissingResources(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "057_workstation_patient_operations.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"ADD COLUMN version", "ADD COLUMN deleted_at", "patient_health_education_records",
		"patient_print_jobs", "FOREIGN KEY (project_id, emg_seq)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("patient operation migration is missing %q", required)
		}
	}
	for _, duplicated := range []string{"CREATE TABLE IF NOT EXISTS nurse_workstation_records", "CREATE TABLE IF NOT EXISTS registration_outcomes", "CREATE TABLE IF NOT EXISTS room_observation_beds"} {
		if strings.Contains(sqlText, duplicated) {
			t.Fatalf("patient operation migration must reuse existing resource: %s", duplicated)
		}
	}
}

// TestHealthEducationCatalogMigrationKeepsLegacyItemHierarchy 验证健康宣教数据库迁移旧版兼容的预期行为、异常边界和回归约束。
func TestHealthEducationCatalogMigrationKeepsLegacyItemHierarchy(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "059_patient_health_education_catalog.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{"patient_health_education_items", "item_no", "parent_no", "item_name", "spell_code", "enable_state", "show_order", "content"} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("health-education catalog migration is missing %q", required)
		}
	}
}

// TestWorkstationPatientDirectoryMigrationRegistersMenusAndCopiesRoleGrants 验证工作站患者数据库迁移菜单角色的预期行为、异常边界和回归约束。
func TestWorkstationPatientDirectoryMigrationRegistersMenusAndCopiesRoleGrants(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "060_workstation_patient_directory_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'doctor-patient-directory'", "'/doctor/patients'",
		"'nurse-patient-directory'", "'/nurse/patients'",
		"'PATIENT'", "role_menu_permissions", "source_grant.permission_mask",
		"source_menu.path = 'doctor/orders'", "source_menu.path = 'nurse/order-execution'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("patient directory menu migration is missing %q", required)
		}
	}
}
