package aestheticstore

import (
	"context"
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func TestUpdateAestheticStoreUsesProjectAndVersionOptimisticLock(t *testing.T) {
	start := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.UpdateAestheticStore(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, 9, 3, aesthetic.AestheticStoreInput{
		StoreCode: "NEW", StoreName: "New", ExternalStoreID: 101, ExternalOrgID: 201,
		ExternalDepartmentID: 301, Timezone: "Asia/Shanghai", Status: "ACTIVE",
	})
	if err != nil {
		t.Fatal(err)
	}
	if value.Version != 4 || !script.committed {
		t.Fatalf("value=%+v committed=%t", value, script.committed)
	}
	if len(script.executionArgs) < 1 || !strings.Contains(script.executions[0], "WHERE project_id=? AND aesthetic_store_id=? AND version=?") {
		t.Fatalf("update SQL=%q", script.executions)
	}
	args := script.executionArgs[0]
	if len(args) < 3 || args[len(args)-3].Value != int64(12) || args[len(args)-2].Value != int64(9) || args[len(args)-1].Value != int64(3) {
		t.Fatalf("optimistic-lock args=%#v", args)
	}
	joined := strings.Join(script.executions, "\n")
	if !strings.Contains(joined, "INSERT INTO audit_logs") || !strings.Contains(joined, "INSERT INTO outbox_events") {
		t.Fatalf("audit/outbox missing: %s", joined)
	}
}
