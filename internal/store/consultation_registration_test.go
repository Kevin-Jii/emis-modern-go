package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestConsultationRegistrationStoreDoesNotFabricateRowsOrWrites(t *testing.T) {
	var store Store
	rows, err := store.ListConsultationRegistrations(context.Background(), 12, model.User{}, model.ConsultationRegistrationListQuery{EmployeeNo: "N001"})
	if !errors.Is(err, ErrConsultationRegistrationUnavailable) || rows != nil {
		t.Fatalf("expected unavailable list boundary, rows=%v err=%v", rows, err)
	}
	if err := store.SignConsultationRegistrations(context.Background(), 12, model.User{}, model.ConsultationRegistrationSignInput{}); !errors.Is(err, ErrConsultationRegistrationUnavailable) {
		t.Fatalf("expected unavailable write boundary, err=%v", err)
	}
}

func TestConsultationRegistrationMigrationSeedsPermissionBoundary(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "020_seed_consultation_registration_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{"consultationReg", "NOT_MENU_CONSULTATION_REG", "not-menu-consultation-reg/index.vue", "2001705"} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
}
