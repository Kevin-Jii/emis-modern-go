// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：coordination_test.go
// 功能说明：验证协同的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCoordinationMigrationDefinesNestedProjectBoundary 验证协同数据库迁移的预期行为、异常边界和回归约束。
func TestCoordinationMigrationDefinesNestedProjectBoundary(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "010_mass_casualty_coordinations.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS mass_casualty_coordinations",
		"project_id BIGINT NOT NULL",
		"event_id BIGINT NOT NULL",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
		"CONSTRAINT fk_mass_coordination_event FOREIGN KEY (event_id, project_id)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("coordination migration is missing %q", required)
		}
	}
}
