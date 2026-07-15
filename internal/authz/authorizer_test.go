package authz

import (
	"testing"

	"emis-unified-go/internal/model"
)

func TestAuthorizeUsesRolePermissions(t *testing.T) {
	user := model.User{Username: "operator", Roles: []string{"operator"}, Permissions: []string{"admin:users:read"}}
	allowed, err := Authorize(user, "admin:users", "read")
	if err != nil || !allowed {
		t.Fatalf("expected read permission, allowed=%v err=%v", allowed, err)
	}
	allowed, err = Authorize(user, "admin:users", "delete")
	if err != nil || allowed {
		t.Fatalf("expected delete to be denied, allowed=%v err=%v", allowed, err)
	}
}

func TestAuthorizeSupportsWildcardPermission(t *testing.T) {
	user := model.User{Username: "admin", Roles: []string{"admin"}, Permissions: []string{"*:*:*"}}
	allowed, err := Authorize(user, "admin:configs", "update")
	if err != nil || !allowed {
		t.Fatalf("expected wildcard permission, allowed=%v err=%v", allowed, err)
	}
}

func TestAuthorizeForProjectDoesNotLeakPermissionsAcrossProjects(t *testing.T) {
	user := model.User{
		Username: "operator",
		ProjectRoles: map[int64][]string{
			101: {"campus-a"},
			202: {"campus-b"},
		},
		ProjectPermissions: map[int64][]string{
			101: {"admin:projects:read"},
			202: {"admin:projects:delete"},
		},
	}

	allowed, err := AuthorizeForProject(user, 101, "admin:projects", "read")
	if err != nil || !allowed {
		t.Fatalf("expected project 101 read permission, allowed=%v err=%v", allowed, err)
	}
	allowed, err = AuthorizeForProject(user, 101, "admin:projects", "delete")
	if err != nil || allowed {
		t.Fatalf("expected project 101 delete permission to be denied, allowed=%v err=%v", allowed, err)
	}
	allowed, err = AuthorizeForProject(user, 202, "admin:projects", "read")
	if err != nil || allowed {
		t.Fatalf("expected project 202 read permission to be denied, allowed=%v err=%v", allowed, err)
	}
	allowed, err = AuthorizeForProject(user, 202, "admin:projects", "delete")
	if err != nil || !allowed {
		t.Fatalf("expected project 202 delete permission, allowed=%v err=%v", allowed, err)
	}
}

func TestAuthorizeForProjectKeepsGlobalPermissions(t *testing.T) {
	user := model.User{
		Username:           "admin",
		ProjectRoles:       map[int64][]string{0: {"admin"}},
		ProjectPermissions: map[int64][]string{0: {"*:*:*"}},
	}
	allowed, err := AuthorizeForProject(user, 202, "admin:roles", "update")
	if err != nil || !allowed {
		t.Fatalf("expected global permission to apply to project 202, allowed=%v err=%v", allowed, err)
	}
}

func TestProjectAdministratorCannotCrossIntoSystemScope(t *testing.T) {
	user := model.User{
		Username:           "project-admin",
		ProjectPermissions: map[int64][]string{101: {"project:*:*"}},
		ProjectRoles:       map[int64][]string{101: {"project-admin"}},
	}
	allowed, err := AuthorizeForProject(user, 101, "project:roles", "update")
	if err != nil || !allowed {
		t.Fatalf("expected project role management permission, allowed=%v err=%v", allowed, err)
	}
	allowed, err = AuthorizeForProject(user, 101, "system:projects", "update")
	if err != nil || allowed {
		t.Fatalf("project permission must not grant system access, allowed=%v err=%v", allowed, err)
	}
}

func TestRowScopeSupportsDepartmentAndSelf(t *testing.T) {
	user := model.User{
		ID: 9,
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			101: {
				{RoleID: 3, Scope: "DEPARTMENT_TREE", DepartmentIDs: []int64{20, 21}},
				{RoleID: 4, Scope: "SELF"},
			},
		},
	}
	if !CanAccessRow(user, 101, 21, 100) {
		t.Fatal("expected descendant department row access")
	}
	if !CanAccessRow(user, 101, 99, 9) {
		t.Fatal("expected self-owned row access")
	}
	if CanAccessRow(user, 101, 99, 10) {
		t.Fatal("unexpected row access outside delegated scope")
	}
}

func TestBusinessPermissionCodeUsesCampusModuleAndCRUDMask(t *testing.T) {
	mask := CRUDMask(true, true, true, false)
	if mask != "0111" {
		t.Fatalf("unexpected CRUD mask: %s", mask)
	}
	code := BusinessCode(101, " patient-order ", mask)
	if code != "101:PATIENT_ORDER:0111" {
		t.Fatalf("unexpected business permission code: %s", code)
	}
}

func TestCRUDMaskBitAssignments(t *testing.T) {
	cases := []struct {
		name string
		mask string
	}{
		{name: "read", mask: CRUDMask(true, false, false, false)},
		{name: "create", mask: CRUDMask(false, true, false, false)},
		{name: "update", mask: CRUDMask(false, false, true, false)},
		{name: "delete", mask: CRUDMask(false, false, false, true)},
	}
	want := []string{"0001", "0010", "0100", "1000"}
	for index, item := range cases {
		if item.mask != want[index] {
			t.Fatalf("%s mask: got %s want %s", item.name, item.mask, want[index])
		}
	}
}

func TestExtendedBusinessPermissionBits(t *testing.T) {
	mask := PermQuery | PermExport | PermApprove
	if got := PermissionMaskCode(mask); got != "1010001" {
		t.Fatalf("unexpected extended mask: %s", got)
	}
	if StandardPermissionMask != 127 || PermissionMaskCode(StandardPermissionMask) != "1111111" {
		t.Fatalf("unexpected administrator mask: %d / %s", StandardPermissionMask, PermissionMaskCode(StandardPermissionMask))
	}
}

func TestHasBusinessPermissionKeepsProjectBoundary(t *testing.T) {
	user := model.User{
		ProjectPermissions: map[int64][]string{
			101: {BusinessCode(101, "patient", PermissionMaskCode(PermQuery|PermExport))},
		},
	}
	if !HasBusinessPermission(user, 101, "patient", PermQuery) {
		t.Fatal("expected patient query permission in the granted project")
	}
	if HasBusinessPermission(user, 202, "patient", PermQuery) {
		t.Fatal("patient permission must not leak to another project")
	}
	if HasBusinessPermission(user, 101, "patient", PermDelete) {
		t.Fatal("export/query grant must not imply delete")
	}
}

func TestHasBusinessPermissionSupportsGlobalAdmin(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{0: true}}
	if !HasBusinessPermission(user, 101, "patient", PermQuery) {
		t.Fatal("platform administrator should pass business permission checks")
	}
}

func TestHasAnyBusinessPermissionKeepsProjectBoundary(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {BusinessCode(101, "TRIAGE", PermissionMaskCode(PermQuery|PermUpdate))},
	}}
	if !HasAnyBusinessPermission(user, 101, PermQuery) {
		t.Fatal("a project query grant must allow shared project reference data")
	}
	if HasAnyBusinessPermission(user, 202, PermQuery) {
		t.Fatal("a grant from another project must not allow reference data")
	}
	if HasAnyBusinessPermission(user, 101, PermDelete) {
		t.Fatal("operation bits must not be widened")
	}
}

func TestCRUDMaskValidation(t *testing.T) {
	for _, value := range []string{"0000", "1111", "0101"} {
		if !IsCRUDMask(value) {
			t.Fatalf("expected %s to be a valid CRUD mask", value)
		}
	}
	for _, value := range []string{"", "000", "00000", "0120"} {
		if IsCRUDMask(value) {
			t.Fatalf("expected %s to be rejected", value)
		}
	}
}
