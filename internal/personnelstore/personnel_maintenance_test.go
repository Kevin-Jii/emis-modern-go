// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：personnel_maintenance_test.go
// 功能说明：验证人员维护的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package personnelstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPersonnelMaintenanceMigrationDefinesScopedVersionedResources 验证人员维护数据库迁移资源的预期行为、异常边界和回归约束。
func TestPersonnelMaintenanceMigrationDefinesScopedVersionedResources(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "044_personnel_maintenance.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS personnel_staff_profiles",
		"CREATE TABLE IF NOT EXISTS personnel_shifts",
		"CREATE TABLE IF NOT EXISTS personnel_week_schedules",
		"CREATE TABLE IF NOT EXISTS personnel_handovers",
		"CREATE TABLE IF NOT EXISTS personnel_morning_meetings",
		"project_id BIGINT NOT NULL",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
		"UNIQUE KEY uk_personnel_staff_active (project_id, user_id, active_profile)",
		"UNIQUE KEY uk_personnel_shift_name (project_id, shift_name, active_shift)",
		"UNIQUE KEY uk_personnel_schedule_day (project_id, user_id, work_date)",
		"UNIQUE KEY uk_personnel_meeting_source (project_id, meeting_date, source_reference, active_meeting)",
		"details JSON NOT NULL",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("personnel maintenance migration is missing %q", required)
		}
	}
}

// TestPersonnelIncidentAndStandardsHaveNoLocalTables 验证不良事件与人员标准没有可复用的本地业务表。
func TestPersonnelIncidentAndStandardsHaveNoLocalTables(t *testing.T) {
	err := filepath.Walk(filepath.Join("..", "..", "migrations"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".sql") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sqlText := strings.ToLower(string(content))
		for _, blocked := range []string{
			"create table if not exists personnel_incidents",
			"create table if not exists personnel_incident",
			"create table if not exists personnel_standards",
			"create table if not exists personnel_standard",
			"create table if not exists adverse_events",
		} {
			if strings.Contains(sqlText, blocked) {
				t.Fatalf("%s unexpectedly defines %s", path, blocked)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	modelContent, err := os.ReadFile(filepath.Join("..", "model", "personnel_maintenance.go"))
	if err != nil {
		t.Fatal(err)
	}
	modelText := string(modelContent)
	for _, blocked := range []string{"PERSONNEL_INCIDENT", "PERSONNEL_STANDARD", "PersonnelIncident", "PersonnelStandard"} {
		if strings.Contains(modelText, blocked) {
			t.Fatalf("personnel model must not invent blocked contract %s", blocked)
		}
	}
}

// TestPersonnelMaintenanceMutationsAuditInsideTransactions 验证人员维护变更审计事务的预期行为、异常边界和回归约束。
func TestPersonnelMaintenanceMutationsAuditInsideTransactions(t *testing.T) {
	var sourceBuilder strings.Builder
	for _, name := range []string{"personnel_maintenance.go", "personnel_shifts.go", "personnel_handovers.go", "personnel_meetings.go", "personnel_helpers.go"} {
		part, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sourceBuilder.Write(part)
	}
	content := []byte(sourceBuilder.String())
	source := string(content)
	for _, method := range []string{
		"AssignPersonnelStaffAudited",
		"UpdatePersonnelStaffAudited",
		"DeletePersonnelStaffAudited",
		"ReorderPersonnelStaffAudited",
		"CreatePersonnelShiftAudited",
		"UpdatePersonnelShiftAudited",
		"SetPersonnelShiftStateAudited",
		"ReorderPersonnelShiftsAudited",
		"DeletePersonnelShiftAudited",
		"SavePersonnelWeeklyScheduleAudited",
		"CreatePersonnelHandoverAudited",
		"UpdatePersonnelHandoverAudited",
		"DeletePersonnelHandoverAudited",
		"AffirmPersonnelHandoverAudited",
		"SavePersonnelMorningMeetingAudited",
		"DeletePersonnelMorningMeetingAudited",
	} {
		section := personnelStoreMethodSource(t, source, method)
		if !strings.Contains(section, "BeginTx") || !strings.Contains(section, "writePersonnelAudit(ctx, tx") || !strings.Contains(section, "tx.Commit") {
			t.Fatalf("%s must mutate and audit in one transaction", method)
		}
	}
}

// TestPersonnelMaintenanceQueriesKeepProjectAndDataScope 验证人员维护查询数据范围的预期行为、异常边界和回归约束。
func TestPersonnelMaintenanceQueriesKeepProjectAndDataScope(t *testing.T) {
	if !strings.Contains(personnelStaffSelect, "p.project_id") || !strings.Contains(personnelStaffSelect, "p.version") {
		t.Fatal("staff queries must return project and version fields")
	}
	if !strings.Contains(personnelHandoverSelect, "h.project_id") || !strings.Contains(personnelHandoverSelect, "h.department_id") || !strings.Contains(personnelHandoverSelect, "h.version") {
		t.Fatal("handover queries must return project, ownership, and version fields")
	}
	if !strings.Contains(personnelMorningMeetingSelect, "m.project_id") || !strings.Contains(personnelMorningMeetingSelect, "m.owner_user_id") || !strings.Contains(personnelMorningMeetingSelect, "m.version") {
		t.Fatal("morning meeting queries must return project, ownership, and version fields")
	}
	if strings.Contains(personnelStaffSelect, "FROM users") || !strings.Contains(personnelStaffSelect, "p.employee_no") {
		t.Fatal("staff queries must read denormalized profile fields instead of platform users")
	}
}

// TestPersonnelShiftDurationSupportsOvernightShifts 验证人员班次的预期行为、异常边界和回归约束。
func TestPersonnelShiftDurationSupportsOvernightShifts(t *testing.T) {
	if got := personnelShiftDuration("08:00", "16:30"); got != "8.5小时" {
		t.Fatalf("unexpected day shift duration: %q", got)
	}
	if got := personnelShiftDuration("20:00", "08:00"); got != "12小时" {
		t.Fatalf("unexpected overnight shift duration: %q", got)
	}
}

// personnelStoreMethodSource 执行人员存储，并保持调用方约定的输入、输出和错误边界。
func personnelStoreMethodSource(t *testing.T, source, method string) string {
	t.Helper()
	start := strings.Index(source, "func (s *Store) "+method)
	if start < 0 {
		t.Fatalf("missing store method %s", method)
	}
	section := source[start:]
	if next := strings.Index(section[len("func "):], "\nfunc "); next >= 0 {
		section = section[:len("func ")+next]
	}
	return section
}
