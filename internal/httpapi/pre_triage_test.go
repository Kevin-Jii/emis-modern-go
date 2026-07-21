package httpapi

import (
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestPreTriagePermissionSeparatesReadAndCreate(t *testing.T) {
	server := &Server{}
	readUser := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.PreTriagePermissionModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requirePreTriagePermission(httptest.NewRecorder(), readUser, 12, authz.PermQuery) {
		t.Fatal("query permission should allow pre-triage reads")
	}
	response := httptest.NewRecorder()
	if server.requirePreTriagePermission(response, readUser, 12, authz.PermCreate) {
		t.Fatal("query-only permission must not allow registration creation")
	}
	if response.Code != 403 {
		t.Fatalf("expected 403 for missing create permission, got %d", response.Code)
	}
}

func TestPreTriagePermissionAllowsProjectAdministrator(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	if !server.requirePreTriagePermission(httptest.NewRecorder(), user, 12, authz.PermCreate) {
		t.Fatal("project administrator should be allowed to create pre-triage registrations")
	}
}

func TestAppendPreTriageReferenceDefaultsPreservesProjectConfiguration(t *testing.T) {
	dictionaries := map[string][]model.RegistrationEditDictionaryItem{
		"brqx": {{TypeCode: "BRQX", InfoCode: "HOSPITAL", Info: "院内自定义去向"}},
	}
	appendPreTriageReferenceDefaults(dictionaries)
	if len(dictionaries["brqx"]) != 1 || dictionaries["brqx"][0].Info != "院内自定义去向" {
		t.Fatalf("project destination configuration was overwritten: %#v", dictionaries["brqx"])
	}
	if len(dictionaries["qxcd"]) != 4 || len(dictionaries["yszt"]) != 4 {
		t.Fatalf("missing fixed clinical fallback values: %#v", dictionaries)
	}
}
