package aestheticstore

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func TestCreateAestheticStoreGeneratesIdentityAndIgnoresLegacyProjectionFields(t *testing.T) {
	script := &treatmentDBScript{appointmentAt: time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.CreateAestheticStore(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, aesthetic.AestheticStoreInput{
		OrganizationID: 1, StoreName: "杭州旗舰店", Status: "ACTIVE",
		StoreCode: "CLIENT-CODE", ExternalStoreID: 999, Timezone: "America/New_York",
	})
	if err != nil {
		t.Fatal(err)
	}
	if value.ID != 905 || !strings.HasPrefix(value.StoreCode, "MS-") || value.StoreCode == "CLIENT-CODE" || value.Timezone != "Asia/Shanghai" || value.ExternalStoreID != 0 {
		t.Fatalf("generated store=%+v", value)
	}
	if len(script.executions) == 0 || !strings.Contains(script.executions[0], "VALUES(?,?,?,?,NULL,0,0,'Asia/Shanghai'") || !script.committed {
		t.Fatalf("store create SQL=%q committed=%t", script.executions, script.committed)
	}
}

func TestCreateVisitReceptionAtomicallyCreatesMissingVisitRelation(t *testing.T) {
	script := &treatmentDBScript{appointmentAt: time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)}
	store, db := treatmentTestStore(t, script)
	defer db.Close()
	value, err := store.CreateVisitReception(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, aesthetic.VisitReceptionInput{ReceptionNo: "R-1", CustomerID: 99, ServiceStoreID: 40, ExternalReceptionistUserID: 77, ArrivedAt: script.appointmentAt})
	if err != nil {
		t.Fatal(err)
	}
	if value.CustomerServiceRelationID != 906 || !script.committed {
		t.Fatalf("reception=%+v committed=%t", value, script.committed)
	}
	joined := strings.Join(script.executions, "\n")
	if !strings.Contains(joined, "INSERT INTO customer_service_relations") || !strings.Contains(joined, "INSERT INTO visit_receptions") || !strings.Contains(joined, "INSERT INTO audit_logs") {
		t.Fatalf("atomic visit SQL=%s", joined)
	}
}

func TestWorkforceTransactionsContainRequiredConcurrencyLocks(t *testing.T) {
	var sourceBuilder strings.Builder
	for _, name := range []string{"organization_operations.go", "organization_relations.go", "organization_schedules.go"} {
		part, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sourceBuilder.Write(part)
	}
	content := []byte(sourceBuilder.String())
	text := string(content)
	for _, fragment := range []string{"sql.LevelSerializable", "scheduled_start<? AND scheduled_end>?", "FOR UPDATE", "createVisitServiceRelation"} {
		if !strings.Contains(text, fragment) {
			t.Errorf("organization operations missing %q", fragment)
		}
	}
	sourceBuilder.Reset()
	for _, name := range []string{"workforce_operations.go", "workforce_assignments.go", "workforce_transfers.go"} {
		part, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sourceBuilder.Write(part)
	}
	text = sourceBuilder.String()
	for _, fragment := range []string{"ensureSinglePrimaryAssignment", "status='ACTIVE'", "customer_service_assignment_transfer_batches", "idempotency_key", "FOR UPDATE", "lockActiveCustomerOwnerships"} {
		if !strings.Contains(text, fragment) {
			t.Errorf("workforce operations missing %q", fragment)
		}
	}
}

func TestUpdateAestheticStoreUsesProjectAndVersionOptimisticLock(t *testing.T) {
	start := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.UpdateAestheticStore(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, 9, 3, aesthetic.AestheticStoreInput{
		OrganizationID: 1, StoreCode: "NEW", StoreName: "New", ExternalStoreID: 101, ExternalOrgID: 201,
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

func TestUpdatePlatformStoreMappingUsesProjectAndVersionOptimisticLock(t *testing.T) {
	script := &treatmentDBScript{appointmentAt: time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.UpdatePlatformStoreMapping(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, 7, 3, aesthetic.PlatformStoreMappingInput{
		AestheticStoreID: 1, PlatformStoreID: 102, PlatformOrgID: 202, PlatformDepartmentID: 302, Status: "ACTIVE",
	})
	if err != nil {
		t.Fatal(err)
	}
	if value.Version != 4 || value.PlatformStoreID != 102 || !script.committed {
		t.Fatalf("mapping=%+v committed=%t", value, script.committed)
	}
	joined := strings.Join(script.executions, "\n")
	if !strings.Contains(joined, "WHERE project_id=? AND platform_store_mapping_id=? AND version=?") || !strings.Contains(joined, "INSERT INTO audit_logs") || !strings.Contains(joined, "INSERT INTO outbox_events") {
		t.Fatalf("mapping update SQL=%s", joined)
	}
}
