package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
	registrationapp "emis-unified-go/internal/registration"
)

type failingAuditExecutor struct {
	called bool
}

func (e *failingAuditExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	e.called = true
	return nil, errors.New("audit insert failed")
}

func (*failingAuditExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestRegistrationScopeUsesProjectDataBoundary(t *testing.T) {
	user := model.User{
		ID: 9,
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			12: {
				{Scope: "SELF"},
				{Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}},
			},
		},
	}
	clause, args := registrationScope(user, 12, "r")
	if clause != "(r.owner_user_id=? OR r.department_id IN (?,?))" {
		t.Fatalf("unexpected scope clause: %s", clause)
	}
	if !reflect.DeepEqual(args, []any{int64(9), int64(20), int64(21)}) {
		t.Fatalf("unexpected scope args: %#v", args)
	}

	denied, deniedArgs := registrationScope(user, 99, "r")
	if denied != "1=0" || len(deniedArgs) != 0 {
		t.Fatalf("missing project scope must deny all rows: %s %#v", denied, deniedArgs)
	}
}

func TestRegistrationMenuSeedKeepsParentAndChildModuleBoundaries(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "003_seed_registration_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	statements := strings.Split(string(content), ";")
	if len(statements) < 4 {
		t.Fatalf("registration menu seed is incomplete")
	}
	if strings.Contains(statements[0], "item.module_code") || !strings.Contains(statements[0], "'FORM_REGISTRATION'") {
		t.Fatal("parent registration directory must use the fixed FORM_REGISTRATION module")
	}
	var childSeed string
	for _, statement := range statements {
		if strings.Contains(statement, "JOIN (") && strings.Contains(statement, "item.module_code") {
			childSeed = statement
			break
		}
	}
	if childSeed == "" {
		t.Fatal("child registration menu seed was not found")
	}
	for _, moduleCode := range []string{"DOG_VACCINATION", "DOG_INJURY", "GENERAL_REGISTRATION", "FEVER_REGISTRATION", "INFECTIOUS_REGISTRATION"} {
		if !strings.Contains(childSeed, moduleCode) {
			t.Fatalf("child registration seed is missing module %s", moduleCode)
		}
	}
	if !strings.Contains(childSeed, "item.module_code") {
		t.Fatal("child registration menus must use their independent module code")
	}
}

func TestRegistrationVersionMigrationAndQueriesUseOptimisticConcurrency(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "005_registration_versions.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"registration_records", "dog_vaccinations", "epidemiology_surveys"} {
		if !strings.Contains(string(content), "ALTER TABLE "+table) {
			t.Fatalf("version migration is missing table %s", table)
		}
	}
	if !strings.Contains(registrationBaseSelect, "r.version") || !strings.Contains(dogVaccinationSelect, "v.version") {
		t.Fatal("registration select contracts must return optimistic-lock versions")
	}
}

func TestRegistrationCodeListsRoundTrip(t *testing.T) {
	values := []string{"1", " 2 ", "", "3"}
	if joined := joinCodes(values); joined != "1,2,3" {
		t.Fatalf("unexpected joined values: %q", joined)
	}
	if split := splitCodes("1, 2,,3"); !reflect.DeepEqual(split, []string{"1", "2", "3"}) {
		t.Fatalf("unexpected split values: %#v", split)
	}
}

func TestRegistrationAuditFailureIsReturnedToTransactionCaller(t *testing.T) {
	executor := &failingAuditExecutor{}
	err := writeRegistrationAudit(context.Background(), executor, model.User{ID: 7, Username: "nurse"}, registrationapp.AuditEvent{
		Module: "GENERAL_REGISTRATION", Action: "create", Method: "POST", Path: "/api/v1/projects/12/registrations/general-patients",
	})
	if err == nil || !executor.called {
		t.Fatalf("audit failure must abort the surrounding transaction: called=%v err=%v", executor.called, err)
	}
	executor.called = false
	if err := writeRegistrationAudit(context.Background(), executor, model.User{}, registrationapp.AuditEvent{}); err != nil || executor.called {
		t.Fatalf("empty compatibility event should not write an incomplete audit row: called=%v err=%v", executor.called, err)
	}
}
