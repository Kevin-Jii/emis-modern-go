package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestConsultationRegistrationWhereCombinesProjectEmployeeAndPatientScope(t *testing.T) {
	user := model.User{ID: 7, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}}},
	}}
	where, args := consultationRegistrationWhere(12, user, "N001")
	joined := strings.Join(where, " AND ")
	for _, required := range []string{
		"cr.project_id=?", "cr.status='ACTIVE'", "cr.consultant_employee_no=?",
		"owner_user_id = ?", "department_id IN (?,?)",
	} {
		if !strings.Contains(joined, required) {
			t.Fatalf("missing scoped clause %q in %s", required, joined)
		}
	}
	if len(args) != 5 || args[0] != int64(12) || args[1] != "N001" || args[2] != int64(7) {
		t.Fatalf("unexpected scoped arguments: %#v", args)
	}
}

func TestConsultationRegistrationMigrationDefinesRealPatientBackedQueue(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "048_consultation_registration.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS consultation_registrations",
		"FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq)",
		"consultant_employee_no", "sign_state", "source_system", "version BIGINT NOT NULL DEFAULT 1",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
	if strings.Contains(text, "INSERT INTO consultation_registrations") {
		t.Fatal("consultation migration must not seed fabricated clinical rows")
	}
	source, err := os.ReadFile("consultation_registration.go")
	if err != nil {
		t.Fatal(err)
	}
	implementation := string(source)
	for _, required := range []string{"BeginTx", "FOR UPDATE", "version=version+1", "writeConsultationRegistrationAudit(ctx, tx", "tx.Commit"} {
		if !strings.Contains(implementation, required) {
			t.Fatalf("sign implementation is missing transactional invariant %q", required)
		}
	}
}

func TestConsultationRegistrationMigrationSeedsPermissionBoundary(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "020_seed_consultation_registration_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{"consultationReg", "NOT_MENU_CONSULTATION_REG", "not-menu-consultation-reg/index.vue", "2001705"} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
}
