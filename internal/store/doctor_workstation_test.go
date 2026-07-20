package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorWorkstationMigrationSharesOrdersAndSeedsThreePermissions(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "026_doctor_workstation_resources.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"nurse_workstation_records", "STOPPED", "DOCTOR_ORDER",
		"DOCTOR_ORDER_REVOCATION", "DOCTOR_FEE_CANCELLATION",
		"doctor/orders", "doctor/order-revocations", "doctor/fee-cancellations",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("doctor workstation migration is missing %q", required)
		}
	}
}
