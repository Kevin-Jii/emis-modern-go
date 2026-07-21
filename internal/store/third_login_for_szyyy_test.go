package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

type thirdLoginForSzyyyAuditExecutor struct {
	query string
	args  []any
	err   error
}

func (executor *thirdLoginForSzyyyAuditExecutor) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	executor.query = query
	executor.args = args
	return thirdLoginForSzyyyAuditResult(1), executor.err
}

func (*thirdLoginForSzyyyAuditExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

type thirdLoginForSzyyyAuditResult int64

func (result thirdLoginForSzyyyAuditResult) LastInsertId() (int64, error) { return int64(result), nil }
func (result thirdLoginForSzyyyAuditResult) RowsAffected() (int64, error) { return int64(result), nil }

func TestThirdLoginForSzyyyAvailabilityFailsClosed(t *testing.T) {
	availability, err := (&Store{}).ThirdLoginForSzyyyAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.Status != "unavailable" || availability.ErrorCode != "NOT_IMPLEMENTED" {
		t.Fatalf("missing unavailable boundary: %+v", availability)
	}
	if availability.IdentitySource != "authenticated_session" || availability.ClientIdentityAccepted || availability.ExternalIdentityAdapterConfigured {
		t.Fatalf("unsafe identity capability advertised: %+v", availability)
	}
	if len(availability.AllowedHospitalCodes) != 0 || len(availability.AllowedTargets) != 0 || len(availability.MissingContracts) != 4 {
		t.Fatalf("hospital or target boundary was widened: %+v", availability)
	}
	if !strings.Contains(availability.Reason, "上虞中医院") || !strings.Contains(availability.Reason, "宿州市立医院") {
		t.Fatalf("legacy hospital mismatch is not explicit: %s", availability.Reason)
	}

	availability.MissingContracts[0] = "mutated"
	second, err := (&Store{}).ThirdLoginForSzyyyAvailability(context.Background(), 202)
	if err != nil {
		t.Fatal(err)
	}
	if second.ProjectID != 202 || second.MissingContracts[0] != "verified_external_identity_adapter" {
		t.Fatalf("availability state leaked between projects: %+v", second)
	}
}

func TestThirdLoginForSzyyyAvailabilityRejectsInvalidProject(t *testing.T) {
	if _, err := (&Store{}).ThirdLoginForSzyyyAvailability(context.Background(), 0); err == nil {
		t.Fatal("invalid project ID should be rejected")
	}
}

func TestThirdLoginForSzyyyAuditContainsOnlyServerOwnedOutcome(t *testing.T) {
	executor := &thirdLoginForSzyyyAuditExecutor{}
	err := writeThirdLoginForSzyyyAudit(context.Background(), executor, model.User{ID: 8, Username: "operator"}, ThirdLoginForSzyyyAuditEvent{
		ProjectID: 101,
		Outcome:   ThirdLoginForSzyyyAuditContractUnavailable,
		Method:    http.MethodPost,
		Path:      "/api/v1/projects/101/third-login-for-szyyy/entry",
		IP:        "127.0.0.1:1234",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(executor.query, "INSERT INTO audit_logs") || len(executor.args) != 8 {
		t.Fatalf("unexpected audit write: query=%q args=%#v", executor.query, executor.args)
	}
	if executor.args[2] != ThirdLoginForSzyyyModuleCode || executor.args[3] != ThirdLoginForSzyyyAuditContractUnavailable {
		t.Fatalf("unexpected audit classification: %#v", executor.args)
	}
	var detail map[string]any
	if err := json.Unmarshal(executor.args[7].([]byte), &detail); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"clientIdentityAccepted", "hospitalAllowlistMatched", "targetAllowlistMatched", "credentialProduced", "patientDataReturned", "entryReturned"} {
		if value, ok := detail[key]; !ok || value != false {
			t.Fatalf("audit safety flag %q is not false: %#v", key, detail)
		}
	}
	encoded := string(executor.args[7].([]byte))
	for _, forbidden := range []string{"employeeNo", "hospitalCode", "systemId", "password", "patientId", "redirectUrl", "targetUrl"} {
		if strings.Contains(encoded, forbidden) {
			t.Fatalf("audit detail contains forbidden field %q: %s", forbidden, encoded)
		}
	}
}

func TestThirdLoginForSzyyyAuditRejectsInvalidMetadataAndFailures(t *testing.T) {
	valid := ThirdLoginForSzyyyAuditEvent{ProjectID: 101, Outcome: ThirdLoginForSzyyyAuditPayloadRejected, Method: http.MethodPost}
	for name, event := range map[string]ThirdLoginForSzyyyAuditEvent{
		"project": {ProjectID: 0, Outcome: valid.Outcome, Method: valid.Method},
		"outcome": {ProjectID: valid.ProjectID, Outcome: "entry_issued", Method: valid.Method},
		"method":  {ProjectID: valid.ProjectID, Outcome: valid.Outcome, Method: http.MethodGet},
	} {
		t.Run(name, func(t *testing.T) {
			if err := writeThirdLoginForSzyyyAudit(context.Background(), &thirdLoginForSzyyyAuditExecutor{}, model.User{}, event); err == nil {
				t.Fatal("invalid audit metadata should fail")
			}
		})
	}

	want := errors.New("audit unavailable")
	executor := &thirdLoginForSzyyyAuditExecutor{err: want}
	if err := writeThirdLoginForSzyyyAudit(context.Background(), executor, model.User{}, valid); !errors.Is(err, want) {
		t.Fatalf("audit storage failure not propagated: %v", err)
	}
	if err := (*Store)(nil).WriteThirdLoginForSzyyyAudit(context.Background(), model.User{}, valid); err == nil {
		t.Fatal("nil audit store should fail closed")
	}
}

func TestThirdLoginForSzyyyMigrationSeedsEntryPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "022_seed_third_login_for_szyyy.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"THIRD_LOGIN_FOR_SZYYY", "ENTRY", "menu_type = 'F'", "thirdLoginForSzyyy", "third-login-for-szyyy"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
