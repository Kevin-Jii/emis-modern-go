package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotMenuIframeMigrationKeepsMetadataAndDoesNotInventTargetColumns(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "019_not_menu_iframe_contract.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{"emis_module", "not_menu_iframe", "not-menu-iframe", "emis_not_menu_iframe", "emis_route"} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("iframe migration is missing %q", required)
		}
	}
	if strings.Contains(strings.ToLower(sqlText), "target_url") || strings.Contains(strings.ToLower(sqlText), "iframe_url") {
		t.Fatal("iframe migration must not invent a target URL column")
	}
}

func TestNotMenuIframeAvailabilityIsExplicitlyUnavailable(t *testing.T) {
	availability, err := (&Store{}).NotMenuIframeAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.ModuleCode != NotMenuIframeModuleCode || availability.Status != "UNAVAILABLE" {
		t.Fatalf("unexpected iframe availability: %+v", availability)
	}
	if availability.Reason == "" {
		t.Fatal("unavailable boundary must explain the blocking contract")
	}
	if availability.TargetConfigured || len(availability.MissingContracts) != 4 {
		t.Fatalf("unavailable boundary must list every blocking contract: %+v", availability)
	}
	wanted := map[string]bool{
		"project_scoped_persisted_target": false,
		"verified_project_menu_ownership": false,
		"allowed_url_schemes":             false,
		"allowed_target_hosts":            false,
	}
	for _, contract := range availability.MissingContracts {
		if _, exists := wanted[contract]; exists {
			wanted[contract] = true
		}
	}
	for contract, found := range wanted {
		if !found {
			t.Fatalf("unavailable boundary did not identify %q", contract)
		}
	}
	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "targetUrl") {
		t.Fatalf("unavailable payload must not expose an iframe target: %s", encoded)
	}
}

func TestUnavailableNotMenuIframeContractReturnsIndependentEvidence(t *testing.T) {
	first := UnavailableNotMenuIframeContract(101)
	first.MissingContracts[0] = "mutated"
	second := UnavailableNotMenuIframeContract(202)
	if second.ProjectID != 202 || second.MissingContracts[0] != "project_scoped_persisted_target" {
		t.Fatalf("contract evidence leaked across projects or callers: %+v", second)
	}
}
