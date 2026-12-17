// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：store_test.go
// 功能说明：验证存储的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"os"
	"strings"
	"testing"
	"time"
)

// TestGenerateProjectIdentifiers 验证项目编码与系统标识格式、长度和随机唯一性。
func TestGenerateProjectIdentifiers(t *testing.T) {
	code, systemID, err := generateProjectIdentifiers()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(code, "PRJ-") || len(code) != 20 {
		t.Fatalf("unexpected project code: %q", code)
	}
	if !strings.HasPrefix(systemID, "SYS-") || len(systemID) != 36 {
		t.Fatalf("unexpected system ID: %q", systemID)
	}
	if strings.TrimPrefix(systemID, "SYS-")[:16] != strings.TrimPrefix(code, "PRJ-") {
		t.Fatalf("identifiers should share the same generated source: %q / %q", code, systemID)
	}
}

// TestGenerateCampusCodeIsEightDigits 验证编码的预期行为、异常边界和回归约束。
func TestGenerateCampusCodeIsEightDigits(t *testing.T) {
	code, err := generateCampusCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 8 {
		t.Fatalf("campus code should contain eight digits: %q", code)
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			t.Fatalf("campus code must be numeric: %q", code)
		}
	}
}

// TestPatientWhereAppliesProjectAndDelegatedScope 验证患者筛选条件数据范围的预期行为、异常边界和回归约束。
func TestValidateAdminPassword(t *testing.T) {
	if err := validateAdminPassword("", true); err == nil {
		t.Fatal("创建必须要求密码")
	}
	if err := validateAdminPassword("short", false); err == nil {
		t.Fatal("密码至少需要8个字符")
	}
	if err := validateAdminPassword(strings.Repeat("密", 25), false); err == nil {
		t.Fatal("密码不得超过72字节")
	}
	if err := validateAdminPassword("secure-密码", false); err != nil {
		t.Fatalf("合法密码被拒绝: %v", err)
	}
}

func TestFilterProjectRoleIDsKeepsOnlyCurrentProject(t *testing.T) {
	got := filterProjectRoleIDs("9, 10,21", map[string]bool{"9": true, "21": true})
	if got != "9,21" {
		t.Fatalf("当前项目角色过滤错误: %q", got)
	}
	if got := filterProjectRoleIDs("10", map[string]bool{"9": true}); got != "" {
		t.Fatalf("不得保留其他项目角色: %q", got)
	}
}

func TestProjectAdministratorCannotManageAdministratorRoles(t *testing.T) {
	roles := []model.Role{{ID: 1, Name: "项目管理员", IsAdmin: true}, {ID: 2, Name: "普通角色"}}
	filtered := rolesManageableByProjectAdministrator(roles)
	if len(filtered) != 1 || filtered[0].ID != 2 {
		t.Fatalf("项目管理员不得维护管理员角色: %#v", filtered)
	}
}

func TestPrepareMenuPermissionValidatesTreeInput(t *testing.T) {
	base := model.Menu{ProjectID: 7, Name: "患者", ModuleCode: "patient", MenuType: "c", Visible: "0", Status: "1"}
	if err := prepareMenuPermission(&base); err != nil {
		t.Fatalf("合法菜单不应被拒绝: %v", err)
	}
	if base.Permission == "" || base.CustomAction != "" || base.Visible != "0" || base.Status != "1" {
		t.Fatalf("菜单标准化结果错误: %#v", base)
	}
	for name, mutate := range map[string]func(*model.Menu){
		"type":          func(m *model.Menu) { m.MenuType = "X" },
		"name":          func(m *model.Menu) { m.Name = " " },
		"module":        func(m *model.Menu) { m.ModuleCode = "" },
		"visible":       func(m *model.Menu) { m.Visible = "2" },
		"status":        func(m *model.Menu) { m.Status = "2" },
		"order":         func(m *model.Menu) { m.OrderNum = -1 },
		"button action": func(m *model.Menu) { m.MenuType, m.CustomAction = "F", "" },
	} {
		menu := base
		mutate(&menu)
		if err := prepareMenuPermission(&menu); err == nil {
			t.Errorf("%s 输入应被拒绝", name)
		}
	}
	menu := base
	menu.MenuType, menu.CustomAction = "F", "export"
	if err := prepareMenuPermission(&menu); err != nil {
		t.Fatalf("合法按钮菜单不应被拒绝: %v", err)
	}
	menu.MenuType = "M"
	if err := prepareMenuPermission(&menu); err != nil || menu.CustomAction != "" {
		t.Fatalf("非按钮菜单必须清空 custom action: err=%v menu=%#v", err, menu)
	}
}

func TestMenuMutationsEnforceTransactionalTreeGuards(t *testing.T) {
	source, err := os.ReadFile("menus.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, method := range []string{"CreateMenu", "UpdateMenu", "DeleteMenu"} {
		start := strings.Index(text, "func (s *Store) "+method)
		if start < 0 {
			t.Fatalf("missing %s", method)
		}
		end := strings.Index(text[start:], "\n}\n")
		if end < 0 {
			t.Fatalf("cannot isolate %s", method)
		}
		section := text[start : start+end]
		if !strings.Contains(section, "BeginTx") || !strings.Contains(section, "tx.Commit") {
			t.Errorf("%s must be transactional", method)
		}
	}
	for _, required := range []string{"validateMenuParentTx", "menuParentContainsTx", "children > 0", "menu.MenuType == \"F\"", "if seen[current] {", "ErrConflict"} {
		if !strings.Contains(text, required) {
			t.Errorf("menu invariant implementation missing %q", required)
		}
	}
}

func TestFilterAssignableRolesEnforcesDelegationAndValidity(t *testing.T) {
	roles := []model.Role{
		{ID: 1, Name: "本人角色", Status: "0"},
		{ID: 2, Name: "可委托角色", Status: "0"},
		{ID: 3, Name: "委托链外角色", Status: "0"},
		{ID: 4, Name: "停用角色", Status: "1"},
		{ID: 5, Name: "已失效角色", Status: "0", ValidUntil: time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05")},
	}
	filtered := filterAssignableRoles(roles, false, map[int64]bool{1: true, 2: true, 4: true, 5: true}, map[int64]bool{1: true})
	if len(filtered) != 1 || filtered[0].ID != 2 {
		t.Fatalf("委托用户只能分配链内有效且非自身角色: %#v", filtered)
	}

	filtered = filterAssignableRoles(roles, true, nil, nil)
	if len(filtered) != 3 || filtered[0].ID != 1 || filtered[1].ID != 2 || filtered[2].ID != 3 {
		t.Fatalf("管理员应看到全部有效角色: %#v", filtered)
	}
}

func TestCanDelegateDepartmentTreeRequiresTreeCapability(t *testing.T) {
	const projectID int64 = 101
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{projectID: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{11}}}}}
	if canDelegateDepartmentTree(user, projectID) {
		t.Fatal("仅拥有固定部门的操作者不得授予会自动包含未来下级的部门树范围")
	}
	user.ProjectDataScopes[projectID] = []model.DataScopeGrant{{Scope: "DEPARTMENT_TREE", DepartmentIDs: []int64{11}}}
	if !canDelegateDepartmentTree(user, projectID) {
		t.Fatal("拥有部门树范围的操作者应可在自身范围内继续委托部门树")
	}
}

func TestValidateDelegatedDepartmentTreeIDsRejectsMixedFixedDepartment(t *testing.T) {
	const projectID int64 = 101
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{projectID: {
		{Scope: "DEPARTMENT_TREE", DepartmentIDs: []int64{11, 12}},
		{Scope: "DEPARTMENT", DepartmentIDs: []int64{20}},
	}}}
	if err := validateDelegatedDepartmentTreeIDs(user, projectID, []int64{11, 12}); err != nil {
		t.Fatalf("操作者拥有的部门树被拒绝: %v", err)
	}
	if err := validateDelegatedDepartmentTreeIDs(user, projectID, []int64{20}); err == nil {
		t.Fatal("不得将混合 scope 中的固定部门升级为部门树")
	}
}

func TestValidateDelegatedDepartmentIDsRejectsExpandedTreeOutsideActorScope(t *testing.T) {
	const projectID int64 = 101
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{projectID: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{11}}}}}
	if err := validateDelegatedDepartmentIDs(user, projectID, []int64{11}); err != nil {
		t.Fatalf("操作者拥有的部门被拒绝: %v", err)
	}
	if err := validateDelegatedDepartmentIDs(user, projectID, []int64{11, 12}); err == nil {
		t.Fatal("部门树展开到操作者范围外时必须拒绝委托")
	}
	user.ProjectDataScopes[projectID] = []model.DataScopeGrant{{Scope: "DEPARTMENT_TREE", DepartmentIDs: []int64{11, 12}}}
	if err := validateDelegatedDepartmentIDs(user, projectID, []int64{11, 12}); err != nil {
		t.Fatalf("完整拥有的部门树被错误拒绝: %v", err)
	}
}

func TestRoleDescendantValidityRejectsNarrowedParent(t *testing.T) {
	roles := []roleValidityNode{
		{id: 2, parentID: 1, validFrom: "2026-02-01T00:00", validUntil: "2026-11-01T00:00"},
		{id: 3, parentID: 2, validFrom: "2026-03-01T00:00", validUntil: "2026-10-01T00:00"},
	}
	if err := roleDescendantValidityError(1, "2026-01-01T00:00", "2026-12-01T00:00", roles); err != nil {
		t.Fatalf("覆盖全部后代的父角色有效期被拒绝: %v", err)
	}
	if err := roleDescendantValidityError(1, "2026-02-15T00:00", "2026-12-01T00:00", roles); err == nil {
		t.Fatal("父角色生效时间不得晚于现有子角色")
	}
	if err := roleDescendantValidityError(1, "2026-01-01T00:00", "2026-09-01T00:00", roles); err == nil {
		t.Fatal("父角色失效时间不得早于现有后代角色")
	}
}

func TestRoleValidityContainsRejectsUnboundedChild(t *testing.T) {
	if err := roleValidityContains("2026-01-01T00:00", "", "", ""); err == nil {
		t.Fatal("有生效下界的父角色不得包含无下界子角色")
	}
	if err := roleValidityContains("", "2026-12-01T00:00", "2026-02-01T00:00", ""); err == nil {
		t.Fatal("有失效上界的父角色不得包含无上界子角色")
	}
}

func TestPatientWhereAppliesProjectAndDelegatedScope(t *testing.T) {
	user := model.User{
		ID: 9,
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			101: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{20, 21}}, {Scope: "SELF"}},
		},
	}
	where, args := storehelper.PatientWhere(user, 101, model.PatientListQuery{CstNam: "李"})
	joined := strings.Join(where, " ")
	if !strings.Contains(joined, "project_id = ?") || !strings.Contains(joined, "department_id IN (?,?)") || !strings.Contains(joined, "owner_user_id = ?") {
		t.Fatalf("patient query omitted scope predicates: %s", joined)
	}
	if len(args) != 5 {
		t.Fatalf("unexpected patient query args: %#v", args)
	}
}

// TestPatientWhereDeniesUnscopedUser 验证患者筛选条件用户的预期行为、异常边界和回归约束。
func TestPatientWhereDeniesUnscopedUser(t *testing.T) {
	where, args := storehelper.PatientWhere(model.User{}, 101, model.PatientListQuery{})
	if strings.Join(where, " AND ") != "project_id = ? AND 1 = 0" || len(args) != 1 || args[0] != int64(101) {
		t.Fatalf("unscoped patient query must be empty: %s %#v", strings.Join(where, " AND "), args)
	}
}
