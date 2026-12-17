// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：timeline_maintenance_test.go
// 功能说明：验证时间轴维护的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package timelinestore

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestTimelineMaintenanceMigrationDefinesStorageAndMenu 验证时间轴维护数据库迁移菜单的预期行为、异常边界和回归约束。
func TestTimelineMaintenanceMigrationDefinesStorageAndMenu(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "078_timeline_maintenance.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS timeline_definitions",
		"definition_json JSON NOT NULL",
		"version BIGINT NOT NULL",
		"TIMELINE_MAINTENANCE",
		"timeline-maintenance",
		"/system/timelines",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
	if strings.Contains(text, "INSERT INTO timeline_definitions") {
		t.Fatal("migration must not seed a clinical timeline that an administrator has not reviewed")
	}
}

// TestTimelineDemoTemplateMigrationSeedsDraftOnly 验证演示模板可预览但不会未经审核直接发布。
func TestTimelineDemoTemplateMigrationSeedsDraftOnly(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "087_timeline_demo_template.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{
		"INSERT INTO timeline_definitions",
		"TL_DEMO_",
		"严重创伤救治演示时间轴",
		"'DRAFT'",
		"node_abcde",
		"node_sbar",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("timeline demo migration is missing %q", required)
		}
	}
	if strings.Contains(text, "'PUBLISHED'") {
		t.Fatal("timeline demo template must remain a draft until an administrator publishes it")
	}
}

type timelineAuditFailingExecutor struct{}

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (timelineAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("audit unavailable")
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (timelineAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return &sql.Row{}
}

// TestTimelineMaintenanceAuditFailureIsReturned 验证时间轴维护审计的预期行为、异常边界和回归约束。
func TestTimelineMaintenanceAuditFailureIsReturned(t *testing.T) {
	err := writeTimelineAudit(context.Background(), timelineAuditFailingExecutor{},
		model.User{ID: 7, Username: "operator"}, model.TimelineAuditEvent{
			Module: model.TimelineMaintenanceModule, Action: "update", Detail: "更新时间轴",
		}, map[string]any{"timelineId": int64(8)})
	if err == nil || !strings.Contains(err.Error(), "audit unavailable") {
		t.Fatalf("audit failure must abort the transaction caller: %v", err)
	}
}
