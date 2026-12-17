// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：patients_test.go
// 功能说明：验证患者的业务行为、异常边界和兼容约束。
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

// TestPatientWhereFiltersSecondTriageWithinProjectScope 验证患者筛选条件筛选分诊数据范围的预期行为、异常边界和回归约束。
func TestPatientWhereFiltersSecondTriageWithinProjectScope(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args := storehelper.PatientWhere(user, 12, model.PatientListQuery{TwiceTriage: "1"})
	clause := strings.Join(where, " AND ")
	if !strings.Contains(clause, "project_id = ?") || !strings.Contains(clause, "twice_triage = '1'") {
		t.Fatalf("second-triage filter lost project isolation: %s", clause)
	}
	if len(args) != 1 || args[0] != int64(12) {
		t.Fatalf("unexpected patient query arguments: %#v", args)
	}
}

// TestPatientWhereFiltersGreenChannelWithinProjectScope 验证患者筛选条件筛选绿色通道数据范围的预期行为、异常边界和回归约束。
func TestPatientWhereFiltersGreenChannelWithinProjectScope(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args := storehelper.PatientWhere(user, 12, model.PatientListQuery{GrnChl: "1"})
	clause := strings.Join(where, " AND ")
	if !strings.Contains(clause, "project_id = ?") || !strings.Contains(clause, "grn_chl = ?") {
		t.Fatalf("green-channel filter lost project isolation: %s", clause)
	}
	if len(args) != 2 || args[0] != int64(12) || args[1] != "1" {
		t.Fatalf("unexpected green-channel query arguments: %#v", args)
	}
}

// TestPatientSecondTriageMigrationAddsScopedIndex 验证患者分诊数据库迁移的预期行为、异常边界和回归约束。
func TestPatientSecondTriageMigrationAddsScopedIndex(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "006_patient_twice_triage.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "ADD COLUMN twice_triage") || !strings.Contains(string(content), "(project_id, twice_triage, emg_dat)") {
		t.Fatal("second-triage migration must add the field and project-scoped index")
	}
}

// TestPreTriagePatientMenuSeedUsesPatientModule 验证预检分诊患者菜单患者模块的预期行为、异常边界和回归约束。
func TestPreTriagePatientMenuSeedUsesPatientModule(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "015_seed_pretriage_patient_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'pre-triage/patients'",
		"'PATIENT'",
		"':PATIENT:0000'",
		"menu-pre-examination-triage/pre-triage-patient/patient-list/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("pre-triage patient menu seed is missing %q", required)
		}
	}
}

// TestGreenWayMenuSeedUsesPatientModule 验证绿色通道菜单患者模块的预期行为、异常边界和回归约束。
func TestGreenWayMenuSeedUsesPatientModule(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "016_seed_greenway_patient_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'pre-triage/greenway'",
		"'PATIENT'",
		"':PATIENT:0000'",
		"menu-room-preTriage/preTriage-greenWay/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("green-way menu seed is missing %q", required)
		}
	}
}

// TestTriageReminderMenuSeedUsesReminderModule 验证分诊提醒菜单提醒模块的预期行为、异常边界和回归约束。
func TestTriageReminderMenuSeedUsesReminderModule(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "017_seed_triage_reminder_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'pre-triage/reminder'",
		"'PRE_TRIAGE_REMINDER'",
		"':PRE_TRIAGE_REMINDER:0000'",
		"menu-pre-examination-triage/pre-triage-reminder/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("triage reminder menu seed is missing %q", required)
		}
	}
}
