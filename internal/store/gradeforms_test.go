package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestGradeformsMigrationPersistsRealProjectPatientRecords(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "041_gradeforms.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS gradeform_records",
		"FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq)",
		"version BIGINT NOT NULL DEFAULT 1",
		"fields JSON NOT NULL",
		"form_type IN ('braden', 'rating', 'sys-assess')",
		"CONCAT(pm.project_id, ':GRADEFORMS:0000')",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("gradeforms migration is missing %q", required)
		}
	}
}

func TestGradeformsApplicationMigrationSeedsApplicationAndMenus(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "054_gradeforms_application.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'gradeforms'", "'评分评估'", "ON DUPLICATE KEY UPDATE",
		"'gradeforms-rating'", "'gradeforms-braden'", "'gradeforms-sys-assess'",
		"'分级评估'", "'Braden评分'", "'系统评估'", "'GRADEFORMS'",
		"conflicting.application_id<>application.application_id",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("gradeforms application migration is missing %q", required)
		}
	}
}

func TestGradeformWhereCombinesProjectPatientTypeAndDataScope(t *testing.T) {
	user := model.User{ID: 7, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}}},
	}}
	where, args := gradeformWhere(12, user, model.GradeformQuery{FormType: model.GradeformBraden, EmgSeq: 44})
	joined := strings.Join(where, " AND ")
	for _, required := range []string{"g.project_id=?", "g.form_type=?", "g.status='ACTIVE'", "g.owner_user_id=?", "g.department_id IN (?,?)", "g.emg_seq=?"} {
		if !strings.Contains(joined, required) {
			t.Fatalf("missing scoped clause %q in %s", required, joined)
		}
	}
	if len(args) != 6 || args[0] != int64(12) || args[1] != model.GradeformBraden || args[5] != int64(44) {
		t.Fatalf("unexpected gradeform scope arguments: %#v", args)
	}
}

func TestGradeformWhereSeparatesSysAssessKindsAndKeepsHistoricalDailyRecords(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args := gradeformWhere(12, user, model.GradeformQuery{
		FormType: model.GradeformSysAssess, AssessmentKind: "nrs", EmgSeq: 44,
	})
	joined := strings.Join(where, " AND ")
	if !strings.Contains(joined, "JSON_UNQUOTE(JSON_EXTRACT(g.fields, '$.assessmentKind'))=?") || args[len(args)-1] != "nrs" {
		t.Fatalf("specific system assessment kind was not isolated: where=%s args=%#v", joined, args)
	}

	where, args = gradeformWhere(12, user, model.GradeformQuery{FormType: model.GradeformSysAssess, EmgSeq: 44})
	joined = strings.Join(where, " AND ")
	if !strings.Contains(joined, "JSON_EXTRACT(g.fields, '$.assessmentKind') IS NULL") || args[len(args)-1] != "daily-system-assessment" {
		t.Fatalf("default system assessment list must contain only historical/new daily records: where=%s args=%#v", joined, args)
	}
}

type gradeformAuditFailingExecutor struct{ called bool }

func (executor *gradeformAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	executor.called = true
	return nil, errors.New("audit insert failed")
}

func (*gradeformAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestGradeformAuditFailureIsReturnedToTransactionCaller(t *testing.T) {
	executor := &gradeformAuditFailingExecutor{}
	err := writeGradeformAudit(context.Background(), executor, model.User{ID: 8, Username: "operator"}, model.GradeformAuditEvent{
		Module: model.GradeformsPermissionModule, Action: "create", Method: "POST", Path: "/gradeforms/braden",
	}, 12, model.GradeformBraden, 2, 44, 1)
	if !executor.called || err == nil {
		t.Fatalf("audit failure must abort the business transaction: called=%v err=%v", executor.called, err)
	}
}

type gradeformAuditCaptureExecutor struct{ arguments []any }

func (executor *gradeformAuditCaptureExecutor) ExecContext(_ context.Context, _ string, arguments ...any) (sql.Result, error) {
	executor.arguments = append([]any(nil), arguments...)
	return gradeformResultStub(1), nil
}

func (*gradeformAuditCaptureExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestGradeformAuditIncludesProjectPatientRecordAndVersion(t *testing.T) {
	executor := &gradeformAuditCaptureExecutor{}
	err := writeGradeformAudit(context.Background(), executor, model.User{ID: 8, Username: "operator"}, model.GradeformAuditEvent{
		Module: model.GradeformsPermissionModule, Action: "update", Method: "PUT", Path: "/gradeforms/sys-assess/2",
	}, 12, model.GradeformSysAssess, 2, 44, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(executor.arguments) != 8 {
		t.Fatalf("unexpected audit arguments: %#v", executor.arguments)
	}
	detailBytes, ok := executor.arguments[7].([]byte)
	if !ok {
		t.Fatalf("audit detail should be JSON bytes: %#v", executor.arguments[7])
	}
	var detail map[string]any
	if err := json.Unmarshal(detailBytes, &detail); err != nil {
		t.Fatal(err)
	}
	if detail["projectId"] != float64(12) || detail["emgSeq"] != float64(44) ||
		detail["recordId"] != float64(2) || detail["version"] != float64(3) {
		t.Fatalf("audit detail is missing gradeform isolation context: %#v", detail)
	}
}

type gradeformScannerStub struct {
	fields []byte
}

func (stub gradeformScannerStub) Scan(destinations ...any) error {
	*destinations[0].(*int64) = 7
	*destinations[1].(*int64) = 12
	*destinations[2].(*string) = model.GradeformSysAssess
	*destinations[3].(*int64) = 44
	*destinations[4].(*[]byte) = stub.fields
	*destinations[5].(*int64) = 20
	*destinations[6].(*int64) = 8
	*destinations[7].(*int64) = 3
	*destinations[8].(*string) = "2026-07-21 10:00:00"
	*destinations[9].(*string) = "2026-07-21 10:01:00"
	return nil
}

func TestScanGradeformPreservesJSONNumbersAndStructuredFields(t *testing.T) {
	record, err := scanGradeform(gradeformScannerStub{fields: []byte(`{
		"crtDat":"2026-07-21 10:00:00",
		"externalSequence":9007199254740993,
		"sections":{"Braden":{"score":12},"measures":["A","B"]}
	}`)})
	if err != nil {
		t.Fatal(err)
	}
	sequence, ok := record.Fields["externalSequence"].(json.Number)
	if !ok || sequence.String() != "9007199254740993" {
		t.Fatalf("large JSON number lost precision: %#v", record.Fields["externalSequence"])
	}
	sections, ok := record.Fields["sections"].(map[string]any)
	if !ok || sections["Braden"] == nil {
		t.Fatalf("structured assessment fields were not preserved: %#v", record.Fields)
	}
}

type gradeformResultStub int64

func (result gradeformResultStub) LastInsertId() (int64, error) { return 0, nil }
func (result gradeformResultStub) RowsAffected() (int64, error) { return int64(result), nil }

func TestRequireGradeformRowsAffectedEnforcesOptimisticLock(t *testing.T) {
	if !errors.Is(requireGradeformRowsAffected(gradeformResultStub(0)), ErrConflict) {
		t.Fatal("zero changed rows must be reported as an optimistic-lock conflict")
	}
	if err := requireGradeformRowsAffected(gradeformResultStub(1)); err != nil {
		t.Fatalf("one changed row should pass: %v", err)
	}
}

func TestGradeformAssessmentKindCannotMoveBetweenIndependentLists(t *testing.T) {
	if !gradeformAssessmentKindChanged(model.GradeformSysAssess,
		map[string]any{"assessmentKind": "nrs"}, map[string]any{"assessmentKind": "adl"}) {
		t.Fatal("an independent assessment must not move to another kind during update")
	}
	if !gradeformAssessmentKindChanged(model.GradeformSysAssess,
		map[string]any{"assessmentKind": "nrs"}, map[string]any{}) {
		t.Fatal("an independent assessment discriminator must not be removed during update")
	}
	if gradeformAssessmentKindChanged(model.GradeformSysAssess,
		map[string]any{}, map[string]any{"assessmentKind": "daily-system-assessment"}) {
		t.Fatal("historical daily records should allow canonical discriminator backfill")
	}
	if gradeformAssessmentKindChanged(model.GradeformSysAssess,
		map[string]any{}, map[string]any{}) {
		t.Fatal("historical daily records must remain updateable without a discriminator")
	}
}
