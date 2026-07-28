package store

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

type timelineAuditFailingExecutor struct{}

func (timelineAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("audit unavailable")
}

func (timelineAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return &sql.Row{}
}

func TestTimelineMaintenanceAuditFailureIsReturned(t *testing.T) {
	err := writeTimelineAudit(context.Background(), timelineAuditFailingExecutor{},
		model.User{ID: 7, Username: "operator"}, model.TimelineAuditEvent{
			Module: model.TimelineMaintenanceModule, Action: "update", Detail: "更新时间轴",
		}, map[string]any{"timelineId": int64(8)})
	if err == nil || !strings.Contains(err.Error(), "audit unavailable") {
		t.Fatalf("audit failure must abort the transaction caller: %v", err)
	}
}
