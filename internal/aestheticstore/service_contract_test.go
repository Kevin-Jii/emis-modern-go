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
			"'appointmentId'", "'customerId'", "'serviceStoreId'", "'appointmentType'", "'consultantUserId'", "'departmentId'", "'scheduledStart'", "'scheduledEnd'",
		},
		"packages": {
			"'items'", "FROM package_items", "'catalogItemId'", "'quantity'", "'unitPrice'",
		},
		"customer-packages": {
			"'customerId'", "'packageId'", "'packageCode'", "'packageName'", "'sourceOrderId'", "'validFrom'", "'validUntil'",
		},
		"consultations": {
			"'appointmentId'", "'customerId'", "'consultantUserId'", "'needsSummary'", "'contraindications'", "'recommendation'",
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
		"consents": {
			"'signerUserId'", "'signerName'", "'signerRole'", "'signatureMethod'",
			"'signatureDigest'", "'signedContentHash'", "'signedAt'",
		},
		"followups": {
			"'treatmentRecordId'", "'assigneeUserId'", "'outcome'",
		},
		"imports": {
			"'createdBy'", "'createdAt'",
		},
		"daily-close-reopen-requests": {
			"'reopenRequestId'", "'dailyClosureId'", "'businessDate'", "'reason'", "'status'",
			"'requestedBy'", "'requestedAt'", "'approvedBy'", "'approvedAt'", "'approvalReason'", "'version'",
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

func TestAestheticListDateTimesAreSerializedAsUTC(t *testing.T) {
	for resource, definition := range listDefinitions {
		if !strings.Contains(definition.jsonObject, "T%H:%i:%sZ") {
			continue
		}
		for _, fragment := range strings.Split(definition.jsonObject, "DATE_FORMAT(")[1:] {
			if strings.Contains(fragment, "T%H:%i:%sZ") && !strings.HasPrefix(fragment, "CONVERT_TZ(") {
				t.Errorf("%s appends Z without converting the Asia/Shanghai DATETIME to UTC: %s", resource, fragment)
			}
		}
	}
}

func TestCustomerIDListFilterWhitelist(t *testing.T) {
	for _, resource := range []string{"customer-packages", "customer-ownerships", "customer-service-relations", "visit-receptions"} {
		if !supportsCustomerIDFilter(resource) {
			t.Errorf("%s should support customerId filtering", resource)
		}
	}
	for _, resource := range []string{"packages", "appointments", "orders", "imports"} {
		if supportsCustomerIDFilter(resource) {
			t.Errorf("%s must not accept customerId filtering", resource)
		}
	}
}

func TestListCustomerPackagesAppliesCustomerIDFilter(t *testing.T) {
	script := &treatmentDBScript{appointmentAt: time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	page, err := store.List(context.Background(), 12, "customer-packages", aesthetic.PageQuery{CustomerID: 10})
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if len(script.queries) != 2 {
		t.Fatalf("queries = %#v", script.queries)
	}
	for _, query := range script.queries {
		if !strings.Contains(query, "customer_id=?") {
			t.Errorf("customer package query is not customer-scoped: %s", query)
		}
	}
	if got := script.queryArgs[0]; len(got) != 2 || got[0].Value != int64(12) || got[1].Value != int64(10) {
		t.Fatalf("count query args = %#v", got)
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

func TestCreateCustomerSQLMatchesColumnsAndArguments(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.CreateCustomer(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 6}, aesthetic.CustomerInput{
		CustomerNo: "CUSTOMER-001",
		FullName:   "Customer",
		Status:     "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateCustomer error: %v", err)
	}
	if value.ID != 902 || !script.committed {
		t.Fatalf("unexpected customer/transaction: value=%+v committed=%t", value, script.committed)
	}
	if len(script.executions) == 0 || !strings.Contains(script.executions[0], "INSERT INTO customers") {
		t.Fatalf("customer insert was not executed: %#v", script.executions)
	}
}

func TestTreatmentPlanSQLUsesMigratedTimestampColumnsAndMatchingArguments(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start, consultationExists: true}
	store, db := treatmentTestStore(t, script)
	defer db.Close()
	actor := aesthetic.Actor{ProjectID: 12, UserID: 6}

	value, err := store.CreateConsultationPlan(context.Background(), actor, aesthetic.ConsultationPlanInput{
		ConsultationID: 1,
		AppointmentID:  2,
		CustomerID:     3,
		PlanNo:         "PLAN-001",
		Title:          "Plan",
		Summary:        "Summary",
		Items: []aesthetic.PlanItemInput{{
			CatalogItemID: 4,
			Quantity:      1,
			UnitPrice:     "100.00",
		}},
	})
	if err != nil {
		t.Fatalf("CreateConsultationPlan error: %v", err)
	}
	if value.ID != 903 || len(value.Items) != 1 || value.Items[0].TreatmentPlanItemID != 904 {
		t.Fatalf("unexpected plan: %+v", value)
	}
	if _, err := store.TransitionConsultationPlan(context.Background(), actor, value.ID, 1, "PROPOSED"); err != nil {
		t.Fatalf("TransitionConsultationPlan error: %v", err)
	}

	statements := strings.Join(append(append([]string(nil), script.queries...), script.executions...), "\n")
	if strings.Contains(statements, "create_time") || strings.Contains(statements, "update_time") {
		t.Fatalf("treatment plan SQL still uses non-migrated timestamp columns: %s", statements)
	}
	if strings.Contains(statements, "deleted_at") {
		t.Fatalf("treatment plan SQL uses a deleted_at column that is absent from its migration: %s", statements)
	}
	for _, column := range []string{"created_at", "updated_at"} {
		if !strings.Contains(statements, column) {
			t.Fatalf("treatment plan SQL does not use %s: %s", column, statements)
		}
	}
}

func TestCreateConsultationLocksAndValidatesAppointment(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	input := aesthetic.ConsultationInput{
		ConsultationNo:   "CON-001",
		CustomerID:       10,
		AppointmentID:    50,
		ConsultantUserID: 77,
		NeedsSummary:     "skin consultation",
	}
	actor := aesthetic.Actor{ProjectID: 12, UserID: 77}

	t.Run("valid appointment", func(t *testing.T) {
		script := &treatmentDBScript{
			appointmentAt:                       start,
			consultationAppointmentCustomerID:   input.CustomerID,
			consultationAppointmentConsultantID: input.ConsultantUserID,
			consultationAppointmentStatus:       "ARRIVED",
		}
		store, db := treatmentTestStore(t, script)
		defer db.Close()
		value, err := store.CreateConsultation(context.Background(), actor, input)
		if err != nil {
			t.Fatalf("CreateConsultation error: %v", err)
		}
		if value.ID != 901 || value.AppointmentID != input.AppointmentID || !script.committed {
			t.Fatalf("unexpected consultation/transaction: value=%+v committed=%t", value, script.committed)
		}
		if len(script.queries) != 2 || !strings.Contains(script.queries[0], "FROM appointments") || !strings.Contains(script.queries[0], "FOR UPDATE") || !strings.Contains(script.queries[1], "FROM consultations") {
			t.Fatalf("appointment lock/duplicate check missing: %#v", script.queries)
		}
	})

	tests := []struct {
		name         string
		customerID   int64
		consultantID int64
		status       string
		existing     bool
		want         error
	}{
		{name: "customer mismatch", customerID: 11, consultantID: 77, status: "ARRIVED", want: aesthetic.ErrInvalidInput},
		{name: "consultant mismatch", customerID: 10, consultantID: 78, status: "ARRIVED", want: aesthetic.ErrInvalidInput},
		{name: "status not ready", customerID: 10, consultantID: 77, status: "CONFIRMED", want: aesthetic.ErrInvalidInput},
		{name: "appointment already linked", customerID: 10, consultantID: 77, status: "IN_SERVICE", existing: true, want: aesthetic.ErrConflict},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			script := &treatmentDBScript{
				appointmentAt:                       start,
				consultationAppointmentCustomerID:   test.customerID,
				consultationAppointmentConsultantID: test.consultantID,
				consultationAppointmentStatus:       test.status,
				consultationExists:                  test.existing,
			}
			store, db := treatmentTestStore(t, script)
			defer db.Close()
			if _, err := store.CreateConsultation(context.Background(), actor, input); !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if len(script.executions) != 0 || script.committed {
				t.Fatalf("invalid appointment caused writes: executions=%d committed=%t", len(script.executions), script.committed)
			}
		})
	}
}

func TestCreateConsultationRequiresAppointmentBeforeStartingTransaction(t *testing.T) {
	_, err := New(nil).CreateConsultation(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, aesthetic.ConsultationInput{
		ConsultationNo:   "CON-001",
		CustomerID:       10,
		ConsultantUserID: 77,
		NeedsSummary:     "skin consultation",
	})
	if !errors.Is(err, aesthetic.ErrInvalidInput) {
		t.Fatalf("error = %v, want %v", err, aesthetic.ErrInvalidInput)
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
