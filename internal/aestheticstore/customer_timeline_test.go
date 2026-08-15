package aestheticstore

import (
	"context"
	"testing"
	"time"
)

func TestCustomerTimelineScopesEverySourceToProjectAndCustomer(t *testing.T) {
	start := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.CustomerTimeline(context.Background(), 12, 99)
	if err != nil {
		t.Fatal(err)
	}
	if value.ProjectID != 12 || value.CustomerID != 99 || len(value.Items) != 1 || value.Items[0].EventType != "ORDER" {
		t.Fatalf("timeline=%+v", value)
	}
	if len(script.queryArgs) != 2 || len(script.queryArgs[1]) != 14 {
		t.Fatalf("timeline source args=%#v", script.queryArgs)
	}
	for index := 0; index < len(script.queryArgs[1]); index += 2 {
		if script.queryArgs[1][index].Value != int64(12) || script.queryArgs[1][index+1].Value != int64(99) {
			t.Fatalf("source %d is not project/customer scoped: %#v", index/2, script.queryArgs[1][index:index+2])
		}
	}
}
