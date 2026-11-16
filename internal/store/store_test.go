// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：store_test.go
// 功能说明：验证存储的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/model"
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

func TestPatientWhereAppliesProjectAndDelegatedScope(t *testing.T) {
	user := model.User{
		ID: 9,
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			101: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{20, 21}}, {Scope: "SELF"}},
		},
	}
	where, args := patientWhere(user, 101, model.PatientListQuery{CstNam: "李"})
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
	where, args := patientWhere(model.User{}, 101, model.PatientListQuery{})
	if strings.Join(where, " AND ") != "project_id = ? AND 1 = 0" || len(args) != 1 || args[0] != int64(101) {
		t.Fatalf("unscoped patient query must be empty: %s %#v", strings.Join(where, " AND "), args)
	}
}
