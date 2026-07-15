package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestPatientWhereFiltersSecondTriageWithinProjectScope(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args := patientWhere(user, 12, model.PatientListQuery{TwiceTriage: "1"})
	clause := strings.Join(where, " AND ")
	if !strings.Contains(clause, "project_id = ?") || !strings.Contains(clause, "twice_triage = '1'") {
		t.Fatalf("second-triage filter lost project isolation: %s", clause)
	}
	if len(args) != 1 || args[0] != int64(12) {
		t.Fatalf("unexpected patient query arguments: %#v", args)
	}
}

func TestPatientWhereFiltersGreenChannelWithinProjectScope(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args := patientWhere(user, 12, model.PatientListQuery{GrnChl: "1"})
	clause := strings.Join(where, " AND ")
	if !strings.Contains(clause, "project_id = ?") || !strings.Contains(clause, "grn_chl = ?") {
		t.Fatalf("green-channel filter lost project isolation: %s", clause)
	}
	if len(args) != 2 || args[0] != int64(12) || args[1] != "1" {
		t.Fatalf("unexpected green-channel query arguments: %#v", args)
	}
}

func TestPatientSecondTriageMigrationAddsScopedIndex(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "006_patient_twice_triage.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "ADD COLUMN twice_triage") || !strings.Contains(string(content), "(project_id, twice_triage, emg_dat)") {
		t.Fatal("second-triage migration must add the field and project-scoped index")
	}
}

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
