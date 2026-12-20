// Package authz（权限控制）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：authorizer_test.go
// 功能说明：验证权限控制的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package authz

import (
	"testing"

	"emis-unified-go/internal/model"
)

// TestAuthorizeUsesRolePermissions 验证授权角色权限的预期行为、异常边界和回归约束。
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

// TestAuthorizeSupportsWildcardPermission 验证授权权限的预期行为、异常边界和回归约束。
func TestAuthorizeSupportsWildcardPermission(t *testing.T) {
	user := model.User{Username: "admin", Roles: []string{"admin"}, Permissions: []string{"*:*:*"}}
	allowed, err := Authorize(user, "admin:configs", "update")
	if err != nil || !allowed {
		t.Fatalf("expected wildcard permission, allowed=%v err=%v", allowed, err)
	}
}

// TestAuthorizeForProjectDoesNotLeakPermissionsAcrossProjects 验证授权权限项目的预期行为、异常边界和回归约束。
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

// TestAuthorizeForProjectKeepsGlobalPermissions 验证授权权限的预期行为、异常边界和回归约束。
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

// TestProjectAdministratorCannotCrossIntoSystemScope 验证系统数据范围的预期行为、异常边界和回归约束。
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

// TestRowScopeSupportsDepartmentAndSelf 验证数据范围部门的预期行为、异常边界和回归约束。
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

// TestBusinessPermissionCodeUsesCampusModuleAndCRUDMask 验证业务权限编码模块增删改查的预期行为、异常边界和回归约束。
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

// TestCRUDMaskBitAssignments 验证增删改查的预期行为、异常边界和回归约束。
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

// TestExtendedBusinessPermissionBits 验证业务权限的预期行为、异常边界和回归约束。
func TestExtendedBusinessPermissionBits(t *testing.T) {
	mask := PermQuery | PermExport | PermApprove
	if got := PermissionMaskCode(mask); got != "1010001" {
		t.Fatalf("unexpected extended mask: %s", got)
	}
	if StandardPermissionMask != 127 || PermissionMaskCode(StandardPermissionMask) != "1111111" {
		t.Fatalf("unexpected administrator mask: %d / %s", StandardPermissionMask, PermissionMaskCode(StandardPermissionMask))
	}
}

// TestHasBusinessPermissionKeepsProjectBoundary 验证业务权限的预期行为、异常边界和回归约束。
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

// TestHasBusinessPermissionSupportsGlobalAdmin 验证业务权限的预期行为、异常边界和回归约束。
func TestHasBusinessPermissionSupportsGlobalAdmin(t *testing.T) {
	user := model.User{ProjectAdmins: map[int64]bool{0: true}}
	if !HasBusinessPermission(user, 101, "patient", PermQuery) {
		t.Fatal("platform administrator should pass business permission checks")
	}
}

// TestHasAnyBusinessPermissionKeepsProjectBoundary 验证业务权限的预期行为、异常边界和回归约束。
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

// TestCRUDMaskValidation 验证增删改查的预期行为、异常边界和回归约束。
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

// TestCanAccessRowInCampus 验证二期数据范围院区校验：部门院区限定、
// 角色数据范围院区限定、管理员旁路院区限定与无当前院区旧口径兼容。
func TestCanAccessRowInCampus(t *testing.T) {
	user := model.User{
		ID:        9,
		CampusIDs: []int64{1, 2},
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			101: {
				{RoleID: 3, Scope: "DEPARTMENT", DepartmentIDs: []int64{20, 21}, CampusIDs: []int64{1}},
				{RoleID: 4, Scope: "SELF", CampusIDs: []int64{2}},
				{RoleID: 5, Scope: "DEPARTMENT", DepartmentIDs: []int64{30}}, // 通用角色
			},
		},
	}
	// 本院区部门 + 本院区角色生效。
	if !CanAccessRowInCampus(user, 101, 20, 100, 1, []int64{1}) {
		t.Fatal("campus 1 department row should be accessible in campus 1")
	}
	// 部门限定 B 院区，当前 A 院区不可访问（即使数据范围含该部门）。
	if CanAccessRowInCampus(user, 101, 21, 100, 1, []int64{2}) {
		t.Fatal("campus 2 department must not be accessible in campus 1")
	}
	// 角色限定 A 院区，在 B 院区其数据范围不生效。
	if CanAccessRowInCampus(user, 101, 20, 100, 2, []int64{1, 2}) {
		t.Fatal("campus 1 role scope must not apply in campus 2")
	}
	// SELF 角色限定 B 院区：A 不生效、B 生效。
	if CanAccessRowInCampus(user, 101, 99, 9, 1, nil) {
		t.Fatal("campus 2 self scope must not apply in campus 1")
	}
	if !CanAccessRowInCampus(user, 101, 99, 9, 2, nil) {
		t.Fatal("campus 2 self scope should apply in campus 2")
	}
	// 通用角色 + 通用部门两院区都生效。
	if !CanAccessRowInCampus(user, 101, 30, 100, 1, nil) || !CanAccessRowInCampus(user, 101, 30, 100, 2, nil) {
		t.Fatal("generic role/department should apply in every campus")
	}
	// 无当前院区与旧 CanAccessRow 一致（不收窄）。
	if !CanAccessRowInCampus(user, 101, 21, 100, 0, []int64{2}) || !CanAccessRow(user, 101, 21, 100) {
		t.Fatal("no current campus must keep legacy behavior")
	}

	// 管理员角色限定 B 院区：A 院区不旁路，B 院区旁路；部门限定仍优先。
	admin := model.User{
		ID:            1,
		ProjectAdmins: map[int64]bool{101: true},
		ProjectRoleGrants: map[int64][]model.ProjectRoleGrant{
			101: {{RoleID: 1, Key: "admin-b", IsAdmin: true, CampusIDs: []int64{2}}},
		},
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			101: {{Scope: "ALL", CampusIDs: []int64{2}}},
		},
	}
	if CanAccessRowInCampus(admin, 101, 20, 100, 1, nil) {
		t.Fatal("campus 2 admin must not bypass in campus 1")
	}
	if !CanAccessRowInCampus(admin, 101, 20, 100, 2, nil) {
		t.Fatal("campus 2 admin should bypass in campus 2")
	}
	if CanAccessRowInCampus(admin, 101, 20, 100, 2, []int64{1}) {
		t.Fatal("department campus limit must block even admin in other campus context")
	}
	// 无逐角色明细的旧管理员保持旁路兼容。
	legacyAdmin := model.User{ID: 2, ProjectAdmins: map[int64]bool{0: true}}
	if !CanAccessRowInCampus(legacyAdmin, 101, 20, 100, 1, nil) {
		t.Fatal("legacy admin without role grants must keep bypass")
	}
	if !RoleAppliesToCampus(nil, 1) || !RoleAppliesToCampus([]int64{2}, 0) || RoleAppliesToCampus([]int64{2}, 1) {
		t.Fatal("RoleAppliesToCampus mismatch")
	}
}
