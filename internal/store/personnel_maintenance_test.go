package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestPersonnelMaintenanceMutationsAuditInsideTransactions(t *testing.T) {
	content, err := os.ReadFile("personnel_maintenance.go")
	if err != nil {
		t.Fatal(err)
	}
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
	memberSQL := personnelProjectMemberSQL("u")
	if !strings.Contains(memberSQL, "member_department.project_id=?") || !strings.Contains(memberSQL, "member_role.project_id=?") {
		t.Fatal("local users must be resolved through a project department or active project role")
	}
}

func TestPersonnelShiftDurationSupportsOvernightShifts(t *testing.T) {
	if got := personnelShiftDuration("08:00", "16:30"); got != "8.5小时" {
		t.Fatalf("unexpected day shift duration: %q", got)
	}
	if got := personnelShiftDuration("20:00", "08:00"); got != "12小时" {
		t.Fatalf("unexpected overnight shift duration: %q", got)
	}
}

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
