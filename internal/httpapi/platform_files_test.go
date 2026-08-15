package httpapi

import (
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestPlatformFilePermissionUsesPurposeAndProjectBoundary(t *testing.T) {
	server := &Server{}
	user := model.User{
		Username:     "clinician",
		ProjectRoles: map[int64][]string{12: {"clinician"}, 13: {"clinician"}},
		ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, "AESTHETIC_TREATMENT", authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate))},
		},
	}
	if !server.platformFilePermissionAllowed(user, 12, "SIGNATURE", authz.PermQuery, "read") {
		t.Fatal("treatment query permission must allow signature download")
	}
	if server.platformFilePermissionAllowed(user, 13, "SIGNATURE", authz.PermQuery, "read") {
		t.Fatal("file permission must not cross project boundaries")
	}
	if server.platformFilePermissionAllowed(user, 12, "IMPORT_SOURCE", authz.PermCreate, "create") {
		t.Fatal("treatment permission must not grant import upload")
	}
	if server.platformFilePermissionAllowed(user, 12, "SIGNATURE", authz.PermDelete, "delete") {
		t.Fatal("missing delete bit must deny quarantine")
	}
}

func TestPlatformFilePermissionModuleMapping(t *testing.T) {
	tests := map[string]string{
		"CUSTOMER_DOCUMENT": "AESTHETIC_CUSTOMER",
		"IMPORT_SOURCE":     "AESTHETIC_IMPORT",
		"CONSENT_DOCUMENT":  "AESTHETIC_TREATMENT",
		"SIGNATURE":         "AESTHETIC_TREATMENT",
		"UNKNOWN":           "",
	}
	for purpose, expected := range tests {
		if actual := platformFilePermissionModule(purpose); actual != expected {
			t.Fatalf("purpose %s mapped to %s, want %s", purpose, actual, expected)
		}
	}
}
