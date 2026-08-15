package aesthetic

import (
	"context"
	"errors"
	"testing"
)

func TestBootstrapReturnsImplementedCapabilityStatus(t *testing.T) {
	result, err := NewService().Bootstrap(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProjectID != 42 || result.Service != "aesthetic" {
		t.Fatalf("unexpected bootstrap identity: %+v", result)
	}
	wantKeys := []string{"customers", "catalog", "appointments", "consultations", "orders", "treatments", "follow-ups", "daily-closes", "imports"}
	if len(result.Modules) != len(wantKeys) {
		t.Fatalf("unexpected modules: %+v", result.Modules)
	}
	for index, key := range wantKeys {
		if result.Modules[index].Key != key || result.Modules[index].Status != "ready" {
			t.Fatalf("unexpected module at %d: %+v", index, result.Modules[index])
		}
	}
}

func TestBootstrapRejectsInvalidProject(t *testing.T) {
	_, err := NewService().Bootstrap(context.Background(), 0)
	if !errors.Is(err, ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
}
