package aestheticstore

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func TestAestheticListDefinitionsExposeWorkflowFacts(t *testing.T) {
	tests := map[string][]string{
		"appointments": {
			"'appointmentId'", "'customerId'", "'consultantUserId'", "'departmentId'", "'scheduledStart'", "'scheduledEnd'",
		},
		"treatment-plans": {
			"'consultationId'", "'appointmentId'", "'items'", "'treatmentPlanItemId'",
			"'catalogItemId'", "'packageId'", "'description'", "'quantity'", "'unitPrice'",
		},
		"orders": {
			"'treatmentPlanId'", "'items'", "'orderItemId'", "'treatmentPlanItemId'",
			"'catalogItemId'", "'packageId'", "'description'", "'quantity'", "'unitPrice'", "'fulfilledQuantity'",
		},
		"payments": {
			"'refunded'", "FROM refunds", "r.status='CONFIRMED'", "'referenceNo'", "'confirmedAt'",
		},
		"treatments": {
			"'orderId'", "'orderItemId'", "'treatmentPlanItemId'", "'appointmentId'", "'catalogItemId'",
			"'procedureName'", "'performedBy'", "'performedAt'", "'treatmentEndedAt'", "'treatmentSite'",
			"'clinicalNotes'", "'signedAt'", "'status'", "'version'",
		},
	}

	for resource, required := range tests {
		definition := listDefinitions[resource]
		for _, fragment := range required {
			if !strings.Contains(definition.jsonObject, fragment) {
				t.Errorf("%s list projection is missing %q", resource, fragment)
			}
		}
	}
}

func TestCreateConsultationPlanRequiresConsultationAndAppointment(t *testing.T) {
	base := aesthetic.ConsultationPlanInput{
		ConsultationID: 1,
		AppointmentID:  2,
		CustomerID:     3,
		PlanNo:         "PLAN-001",
		Title:          "Plan",
		Items: []aesthetic.PlanItemInput{{
			CatalogItemID: 4,
			Quantity:      1,
			UnitPrice:     "100.00",
		}},
	}
	actor := aesthetic.Actor{ProjectID: 5, UserID: 6}
	store := New(nil)

	tests := []struct {
		name   string
		mutate func(*aesthetic.ConsultationPlanInput)
	}{
		{name: "missing consultation", mutate: func(input *aesthetic.ConsultationPlanInput) { input.ConsultationID = 0 }},
		{name: "missing appointment", mutate: func(input *aesthetic.ConsultationPlanInput) { input.AppointmentID = 0 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := base
			test.mutate(&input)
			if _, err := store.CreateConsultationPlan(context.Background(), actor, input); !errors.Is(err, aesthetic.ErrInvalidInput) {
				t.Fatalf("error = %v, want %v", err, aesthetic.ErrInvalidInput)
			}
		})
	}
}

func TestCreateTreatmentPersistsAndReturnsProcedureFacts(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{
		appointmentAt:  start,
		planStatus:     "APPROVED",
		orderStatus:    "PAID",
		orderPaid:      "100.00",
		staffScheduled: true,
	}
	store, db := treatmentTestStore(t, script)
	defer db.Close()
	input := validTreatmentInput(start)
	input.TreatmentSite = "left cheek"

	value, err := store.CreateTreatment(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, input)
	if err != nil {
		t.Fatalf("CreateTreatment error: %v", err)
	}
	if value.ProcedureName != input.ProcedureName || value.TreatmentSite != input.TreatmentSite || value.TreatmentEndedAt == nil || !value.TreatmentEndedAt.Equal(*input.TreatmentEndedAt) {
		t.Fatalf("procedure facts were not preserved: %+v", value)
	}

	insertIndex := -1
	for index, statement := range script.executions {
		if strings.Contains(statement, "INSERT INTO treatment_records") {
			insertIndex = index
			if !strings.Contains(statement, "procedure_name") {
				t.Fatalf("treatment INSERT does not persist procedure_name: %s", statement)
			}
			break
		}
	}
	if insertIndex < 0 {
		t.Fatal("treatment INSERT was not executed")
	}
	args := script.executionArgs[insertIndex]
	if len(args) <= 7 || args[7].Value != input.ProcedureName {
		t.Fatalf("procedure_name argument = %#v, want %q", args, input.ProcedureName)
	}
}

func TestCreateTreatmentRequiresProcedureNameBeforeStartingTransaction(t *testing.T) {
	input := validTreatmentInput(time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC))
	input.ProcedureName = "  "
	_, err := New(nil).CreateTreatment(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, input)
	if !errors.Is(err, aesthetic.ErrInvalidInput) {
		t.Fatalf("error = %v, want %v", err, aesthetic.ErrInvalidInput)
	}
}
