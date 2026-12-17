// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：registrations_test.go
// 功能说明：验证登记的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	registrationapp "emis-unified-go/internal/registration"
	"emis-unified-go/internal/storehelper"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type failingAuditExecutor struct {
	called bool
}

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (e *failingAuditExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	e.called = true
	return nil, errors.New("audit insert failed")
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (*failingAuditExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

// TestRegistrationScopeUsesProjectDataBoundary 验证登记数据范围数据的预期行为、异常边界和回归约束。
func TestRegistrationScopeUsesProjectDataBoundary(t *testing.T) {
	user := model.User{
		ID: 9,
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			12: {
				{Scope: "SELF"},
				{Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}},
			},
		},
	}
	clause, args := storehelper.RegistrationScope(user, 12, "r")
	if clause != "(r.owner_user_id=? OR r.department_id IN (?,?))" {
		t.Fatalf("unexpected scope clause: %s", clause)
	}
	if !reflect.DeepEqual(args, []any{int64(9), int64(20), int64(21)}) {
		t.Fatalf("unexpected scope args: %#v", args)
	}

	denied, deniedArgs := storehelper.RegistrationScope(user, 99, "r")
	if denied != "1=0" || len(deniedArgs) != 0 {
		t.Fatalf("missing project scope must deny all rows: %s %#v", denied, deniedArgs)
	}
}

// TestRegistrationMenuSeedKeepsParentAndChildModuleBoundaries 验证登记菜单模块的预期行为、异常边界和回归约束。
func TestRegistrationMenuSeedKeepsParentAndChildModuleBoundaries(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "003_seed_registration_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	statements := strings.Split(string(content), ";")
	if len(statements) < 4 {
		t.Fatalf("registration menu seed is incomplete")
	}
	if strings.Contains(statements[0], "item.module_code") || !strings.Contains(statements[0], "'FORM_REGISTRATION'") {
		t.Fatal("parent registration directory must use the fixed FORM_REGISTRATION module")
	}
	var childSeed string
	for _, statement := range statements {
		if strings.Contains(statement, "JOIN (") && strings.Contains(statement, "item.module_code") {
			childSeed = statement
			break
		}
	}
	if childSeed == "" {
		t.Fatal("child registration menu seed was not found")
	}
	for _, moduleCode := range []string{"DOG_VACCINATION", "DOG_INJURY", "GENERAL_REGISTRATION", "FEVER_REGISTRATION", "INFECTIOUS_REGISTRATION"} {
		if !strings.Contains(childSeed, moduleCode) {
			t.Fatalf("child registration seed is missing module %s", moduleCode)
		}
	}
	if !strings.Contains(childSeed, "item.module_code") {
		t.Fatal("child registration menus must use their independent module code")
	}
}

// TestRegistrationVersionMigrationAndQueriesUseOptimisticConcurrency 验证登记版本数据库迁移查询的预期行为、异常边界和回归约束。
func TestRegistrationVersionMigrationAndQueriesUseOptimisticConcurrency(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "005_registration_versions.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"registration_records", "dog_vaccinations", "epidemiology_surveys"} {
		if !strings.Contains(string(content), "ALTER TABLE "+table) {
			t.Fatalf("version migration is missing table %s", table)
		}
	}
	if !strings.Contains(registrationBaseSelect, "r.version") || !strings.Contains(dogVaccinationSelect, "v.version") {
		t.Fatal("registration select contracts must return optimistic-lock versions")
	}
}

// TestRegistrationCodeListsRoundTrip 验证登记编码列表的预期行为、异常边界和回归约束。
func TestRegistrationCodeListsRoundTrip(t *testing.T) {
	values := []string{"1", " 2 ", "", "3"}
	if joined := storehelper.JoinCodes(values); joined != "1,2,3" {
		t.Fatalf("unexpected joined values: %q", joined)
	}
	if split := storehelper.SplitCodes("1, 2,,3"); !reflect.DeepEqual(split, []string{"1", "2", "3"}) {
		t.Fatalf("unexpected split values: %#v", split)
	}
}

// TestRegistrationAuditFailureIsReturnedToTransactionCaller 验证登记审计事务的预期行为、异常边界和回归约束。
func TestRegistrationAuditFailureIsReturnedToTransactionCaller(t *testing.T) {
	executor := &failingAuditExecutor{}
	err := writeRegistrationAudit(context.Background(), executor, model.User{ID: 7, Username: "nurse"}, registrationapp.AuditEvent{
		Module: "GENERAL_REGISTRATION", Action: "create", Method: "POST", Path: "/api/v1/projects/12/registrations/general-patients",
	})
	if err == nil || !executor.called {
		t.Fatalf("audit failure must abort the surrounding transaction: called=%v err=%v", executor.called, err)
	}
	executor.called = false
	if err := writeRegistrationAudit(context.Background(), executor, model.User{}, registrationapp.AuditEvent{}); err != nil || executor.called {
		t.Fatalf("empty compatibility event should not write an incomplete audit row: called=%v err=%v", executor.called, err)
	}
}
