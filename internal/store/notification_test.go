package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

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
	if model.ValidNotificationCategory("OTHER") || model.ValidNotificationSeverity("URGENT") {
		t.Fatal("unknown notification values must be rejected")
	}
}
