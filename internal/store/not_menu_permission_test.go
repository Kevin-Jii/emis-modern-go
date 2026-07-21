package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNotMenuPermissionModuleAvailabilityDoesNotClaimProjectAuthorization(t *testing.T) {
	availability := NotMenuPermissionModuleAvailability()
	if availability.ProjectID != 0 || availability.CapabilityScope != "module" || availability.ProjectAccessRequired {
		t.Fatalf("global capability made a project claim: %+v", availability)
	}
	if availability.BusinessAuthorizationEstablished || availability.RedirectSupported || availability.LegacyQueryContextTrusted {
		t.Fatalf("unsafe legacy behavior was advertised: %+v", availability)
	}
	if availability.Status != "unavailable" || availability.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("unavailable boundary is not explicit: %+v", availability)
	}
}

func TestNotMenuPermissionProjectAvailabilityIsCapabilityOnly(t *testing.T) {
	availability := NotMenuPermissionProjectAvailability(101)
	if availability.ProjectID != 101 || availability.CapabilityScope != "project" || !availability.ProjectAccessRequired {
		t.Fatalf("unexpected project capability boundary: %+v", availability)
	}
	if availability.BusinessAuthorizationEstablished || availability.RedirectSupported {
		t.Fatalf("project inspection must not imply a business action or redirect: %+v", availability)
	}
	if len(availability.LegacyClientBehavior) != 5 || len(availability.MissingContracts) != 4 {
		t.Fatalf("legacy evidence is incomplete: %+v", availability)
	}

	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"redirectUrl", "targetUrl", "menuDTO", "buttonList", "accessToken"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("capability payload exposed forbidden field %q: %s", forbidden, encoded)
		}
	}
}

func TestNotMenuPermissionAvailabilityReturnsIndependentEvidence(t *testing.T) {
	first := NotMenuPermissionProjectAvailability(101)
	first.LegacyClientBehavior[0] = "mutated"
	first.MissingContracts[0] = "mutated"

	second := NotMenuPermissionProjectAvailability(202)
	if second.ProjectID != 202 || second.LegacyClientBehavior[0] != "copy_query_values_to_client_state" || second.MissingContracts[0] != "trusted_legacy_identity_handoff" {
		t.Fatalf("capability evidence leaked across projects or callers: %+v", second)
	}
}
