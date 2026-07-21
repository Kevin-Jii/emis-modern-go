package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestNotThirdLoginMigrationRegistersProtectedCustomPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "022_seed_not_third_login.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"NOT_THIRD_LOGIN", "ENTRY", "menu_type = 'F'", "not-third-login"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}

func TestNotThirdLoginAvailabilityNamesBothBlockingContracts(t *testing.T) {
	availability, err := (&Store{}).NotThirdLoginAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.ModuleCode != NotThirdLoginModuleCode || availability.Status != "UNAVAILABLE" {
		t.Fatalf("unexpected unavailable contract: %+v", availability)
	}
	if availability.ExternalIdentityAdapterConfigured || availability.TargetAllowlistConfigured || availability.EntryReturned {
		t.Fatalf("unverified dependencies must never report a usable entry: %+v", availability)
	}
	wanted := map[string]bool{
		"verified_external_identity_adapter": false,
		"project_scoped_target_allowlist":    false,
	}
	for _, missing := range availability.MissingContracts {
		if _, ok := wanted[missing]; ok {
			wanted[missing] = true
		}
	}
	for contract, found := range wanted {
		if !found {
			t.Fatalf("missing contract evidence %q", contract)
		}
	}
	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"redirectUrl", "token", "password", "patient"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("unavailable payload exposed forbidden field %q: %s", forbidden, encoded)
		}
	}
}

func TestUnavailableNotThirdLoginContractDoesNotShareMutableEvidence(t *testing.T) {
	first := UnavailableNotThirdLoginContract(101)
	first.MissingContracts[0] = "mutated"
	second := UnavailableNotThirdLoginContract(202)
	if second.ProjectID != 202 || second.MissingContracts[0] != "verified_external_identity_adapter" {
		t.Fatalf("contract evidence leaked between projects: %+v", second)
	}
}

func TestNotThirdLoginAuditRequiresRealStorageAndSafeEvent(t *testing.T) {
	event := model.NotThirdLoginAuditEvent{
		ProjectID:      101,
		Outcome:        model.NotThirdLoginOutcomeContractUnavailable,
		IdentitySource: "authenticated_session",
	}
	err := (&Store{}).WriteNotThirdLoginAudit(context.Background(), model.User{ID: 1, Username: "operator"}, event, "POST", "/entry", "127.0.0.1")
	if !errors.Is(err, ErrNotThirdLoginAuditUnavailable) {
		t.Fatalf("missing audit database must fail explicitly: %v", err)
	}
	event.TargetReturned = true
	if err := (&Store{}).WriteNotThirdLoginAudit(context.Background(), model.User{}, event, "POST", "/entry", ""); err == nil || errors.Is(err, ErrNotThirdLoginAuditUnavailable) {
		t.Fatalf("unsafe event must fail validation before storage: %v", err)
	}
}
