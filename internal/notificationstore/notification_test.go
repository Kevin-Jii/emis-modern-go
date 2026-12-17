// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：notification_test.go
// 功能说明：验证通知的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package notificationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestNotificationCenterMigrationDefinesInboxAndReadState 验证通知中心数据库迁移状态的预期行为、异常边界和回归约束。
func TestNotificationCenterMigrationDefinesInboxAndReadState(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "071_notification_center.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS user_notifications",
		"recipient_user_id", "read_at", "occurred_at", "target_url",
		"CRITICAL_VALUE", "CONSULTATION", "BED", "EXAM_COMPLETED", "PENDING_REVIEW",
		"uk_user_notification_source", "idx_user_notification_inbox",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("notification migration is missing %q", required)
		}
	}
}

// TestNotificationMaintenanceMigrationAddsOptimisticVersion 验证通知维护数据库迁移版本的预期行为、异常边界和回归约束。
func TestNotificationMaintenanceMigrationAddsOptimisticVersion(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "072_notification_maintenance.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "version BIGINT NOT NULL DEFAULT 1") {
		t.Fatal("notification maintenance migration must add a version column")
	}
}

// TestNotificationCategoriesAndSeveritiesAreClosedSets 验证通知分类的预期行为、异常边界和回归约束。
func TestNotificationCategoriesAndSeveritiesAreClosedSets(t *testing.T) {
	for _, category := range []string{
		model.NotificationCriticalValue,
		model.NotificationConsultation,
		model.NotificationBed,
		model.NotificationExamCompleted,
		model.NotificationPendingReview,
	} {
		if !model.ValidNotificationCategory(category) {
			t.Fatalf("valid notification category rejected: %s", category)
		}
	}
	if model.ValidNotificationCategory("OTHER") || model.ValidNotificationSeverity("URGENT") || model.ValidNotificationStatus("ARCHIVED") {
		t.Fatal("unknown notification values must be rejected")
	}
}

// TestNotificationMaintenanceMutationsAuditInsideTransactions 验证通知维护变更审计事务的预期行为、异常边界和回归约束。
func TestNotificationMaintenanceMutationsAuditInsideTransactions(t *testing.T) {
	content, err := os.ReadFile("notification.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	for _, method := range []string{"CreateNotificationAudited", "UpdateNotificationAudited", "DeleteNotificationAudited"} {
		section := notificationStoreMethodSource(t, source, method)
		for _, required := range []string{"BeginTx", "writeNotificationAudit(ctx, tx", "tx.Commit"} {
			if !strings.Contains(section, required) {
				t.Fatalf("%s must contain %q", method, required)
			}
		}
	}
}

// TestNotificationMaintenanceSelectIncludesRecipientStatusAndVersion 验证通知维护状态版本的预期行为、异常边界和回归约束。
func TestNotificationMaintenanceSelectIncludesRecipientStatusAndVersion(t *testing.T) {
	for _, required := range []string{"n.recipient_user_id", "u.employee_no", "n.status", "n.version"} {
		if !strings.Contains(notificationSelect, required) {
			t.Fatalf("notification select is missing %q", required)
		}
	}
	input := model.NotificationCreateInput{
		ProjectID: 12, RecipientUserID: 8, Category: model.NotificationBed, Title: "床位提醒",
		TargetURL: "javascript:alert(1)", SourceType: "BED", SourceID: "BED:1",
	}
	if err := normalizeNotificationInput(&input); err == nil {
		t.Fatal("notification target URL must be an internal absolute path")
	}
}

// notificationStoreMethodSource 执行通知存储，并保持调用方约定的输入、输出和错误边界。
func notificationStoreMethodSource(t *testing.T, source, method string) string {
	t.Helper()
	start := strings.Index(source, "func (s *Store) "+method)
	if start < 0 {
		t.Fatalf("missing store method %s", method)
	}
	section := source[start:]
	if next := strings.Index(section[len("func "):], "\nfunc "); next >= 0 {
		section = section[:len("func ")+next]
	}
	return section
}
