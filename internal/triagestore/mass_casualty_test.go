// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：mass_casualty_test.go
// 功能说明：验证群伤的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triagestore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMassCasualtyMigrationDefinesProjectRowsAndConcurrency 验证群伤数据库迁移的预期行为、异常边界和回归约束。
func TestMassCasualtyMigrationDefinesProjectRowsAndConcurrency(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "009_mass_casualty_events.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS mass_casualty_events",
		"project_id BIGINT NOT NULL",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'",
		"version BIGINT NOT NULL DEFAULT 1",
		"UNIQUE KEY uk_mass_casualty_event_project (event_id, project_id)",
		"KEY idx_mass_casualty_project_time (project_id, occurred_at, event_id)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("mass casualty migration is missing %q", required)
		}
	}
	if !strings.Contains(massCasualtyEventSelect, "e.department_id") || !strings.Contains(massCasualtyEventSelect, "e.version") {
		t.Fatal("event queries must return row-scope ownership and version fields")
	}
}

// TestMassCasualtyMenuSeedMapsRouteAndPermissionModule 验证群伤菜单路由权限模块的预期行为、异常边界和回归约束。
func TestMassCasualtyMenuSeedMapsRouteAndPermissionModule(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "012_seed_mass_casualty_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'pre-triage/injury'",
		"'PRE_TRIAGE_INJURY'",
		"':PRE_TRIAGE_INJURY:0000'",
		"menu-pre-examination-triage/pre-triage-injury/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("mass casualty menu seed is missing %q", required)
		}
	}
}

// TestMassCasualtyMemberMigrationDefinesScopedVersionedRows 验证群伤成员数据库迁移的预期行为、异常边界和回归约束。
func TestMassCasualtyMemberMigrationDefinesScopedVersionedRows(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "013_mass_casualty_members.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS mass_casualty_members",
		"project_id BIGINT NOT NULL",
		"event_id BIGINT NOT NULL",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
		"UNIQUE KEY uk_mass_member_encounter (project_id, external_encounter_id, active_member)",
		"FOREIGN KEY (event_id, project_id) REFERENCES mass_casualty_events(event_id, project_id)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("mass casualty member migration is missing %q", required)
		}
	}
	if !strings.Contains(massCasualtyMemberSelect, "m.version") || !strings.Contains(massCasualtyMemberSelect, "m.department_id") {
		t.Fatal("member queries must include row ownership and optimistic version")
	}
}

// TestMassCasualtyMemberMutationsKeepAuditInsideTransaction 验证群伤成员变更审计事务的预期行为、异常边界和回归约束。
func TestMassCasualtyMemberMutationsKeepAuditInsideTransaction(t *testing.T) {
	source, err := os.ReadFile("mass_casualty_members.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, method := range []string{
		"CreateMassCasualtyMemberAudited",
		"UpdateMassCasualtyMemberPrincipalAudited",
		"DeleteMassCasualtyMemberAudited",
	} {
		start := strings.Index(text, "func (s *Store) "+method)
		if start < 0 {
			t.Fatalf("missing method %s", method)
		}
		section := text[start:]
		if next := strings.Index(section[len("func "):], "\nfunc "); next >= 0 {
			section = section[:len("func ")+next]
		}
		if !strings.Contains(section, "BeginTx") || !strings.Contains(section, "writeTriageAudit(ctx, tx") || !strings.Contains(section, "tx.Commit") {
			t.Fatalf("%s must mutate and audit in one transaction", method)
		}
	}
}
