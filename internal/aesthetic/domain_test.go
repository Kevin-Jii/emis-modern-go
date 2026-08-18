package aesthetic

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestFixedStateMachines(t *testing.T) {
	tests := []struct {
		kind    string
		current string
		next    string
		valid   bool
	}{
		{"appointment", "REQUESTED", "CONFIRMED", true},
		{"appointment", "CONFIRMED", "COMPLETED", false},
		{"order", "DRAFT", "CONFIRMED", true},
		{"order", "CONFIRMED", "PARTIALLY_PAID", true},
		{"order", "PARTIALLY_PAID", "PAID", true},
		{"order", "PAID", "REFUNDED", true},
		{"order", "DRAFT", "PAID", false},
		{"treatment", "DRAFT", "SIGNED", true},
		{"treatment", "SIGNED", "AMENDED", true},
		{"treatment", "DRAFT", "AMENDED", false},
	}
	for _, test := range tests {
		err := ValidateTransition(test.kind, test.current, test.next)
		if test.valid && err != nil {
			t.Errorf("%s %s -> %s rejected: %v", test.kind, test.current, test.next, err)
		}
		if !test.valid && !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s %s -> %s should fail, got %v", test.kind, test.current, test.next, err)
		}
	}
}

func TestValidateAppointmentRequiresServiceStoreAndKnownType(t *testing.T) {
	start := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	valid := AppointmentInput{
		CustomerID: 1, ServiceStoreID: 2, AppointmentNo: "APP-001", AppointmentType: "CONSULTATION",
		ScheduledStart: start, ScheduledEnd: start.Add(time.Hour), ResourceIDs: []int64{3, 4},
	}
	if err := ValidateAppointment(valid); err != nil {
		t.Fatalf("valid appointment rejected: %v", err)
	}
	missingStore := valid
	missingStore.ServiceStoreID = 0
	if err := ValidateAppointment(missingStore); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing service store error = %v", err)
	}
	unknownType := valid
	unknownType.AppointmentType = "OTHER"
	if err := ValidateAppointment(unknownType); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown appointment type error = %v", err)
	}
}

func TestMoneyUsesExactTwoDecimalJSONString(t *testing.T) {
	value := struct {
		Amount Money `json:"amount"`
	}{Amount: Money("100.00")}
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"amount":"100.00"}` {
		t.Fatalf("money JSON = %s", payload)
	}
	if _, err := ParseMoney("100.0"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("one-decimal money accepted: %v", err)
	}
	if minor, err := ParseMoney("100.01"); err != nil || minor != 10001 {
		t.Fatalf("ParseMoney = %d, %v", minor, err)
	}
}

func TestRefundCannotExceedRemainingConfirmedPayment(t *testing.T) {
	if err := ValidateRefund("100.00", "20.00", "80.00"); err != nil {
		t.Fatalf("remaining balance rejected: %v", err)
	}
	if err := ValidateRefund("100.00", "20.00", "80.01"); !errors.Is(err, ErrRefundExceedsPayment) {
		t.Fatalf("over-refund error = %v", err)
	}
}

func TestSignatureEvidenceRequiresImmutableProofFields(t *testing.T) {
	digest := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	evidence := SignatureEvidence{
		SignerUserID:      7,
		SignerName:        "Doctor",
		SignerRole:        "PRACTITIONER",
		Method:            "PASSWORD",
		SignedAt:          time.Now().UTC(),
		SignatureDigest:   digest,
		SignedContentHash: digest,
		IPAddress:         "192.0.2.1",
		UserAgent:         "test-client",
	}
	if err := ValidateSignatureEvidence(evidence); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	evidence.SignedContentHash = ""
	if err := ValidateSignatureEvidence(evidence); !errors.Is(err, ErrSignatureEvidence) {
		t.Fatalf("incomplete signature error = %v", err)
	}
}

func TestDailyCloseLockAndReopenMutability(t *testing.T) {
	if err := ValidateDailyCloseMutable("LOCKED"); !errors.Is(err, ErrDailyCloseLocked) {
		t.Fatalf("locked close error = %v", err)
	}
	if err := ValidateDailyCloseMutable("REOPENED"); err != nil {
		t.Fatalf("reopened close should allow posting: %v", err)
	}
}

func TestTreatmentExecutionRequiresApprovedPaidScheduledPractitioner(t *testing.T) {
	appointmentStart := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	actor := Actor{ProjectID: 12, UserID: 77}
	input := TreatmentInput{
		CustomerID: 10, OrderID: 20, OrderItemID: 21, TreatmentPlanItemID: 30,
		CatalogItemID: 40, AppointmentID: 50, PerformedBy: 77,
		PerformedAt: appointmentStart.Add(15 * time.Minute),
	}
	facts := TreatmentExecutionContext{
		PlanStatus: "APPROVED", OrderStatus: "PAID", OrderTotal: "100.00", OrderPaid: "100.00",
		OrderItemQuantity: "2.00", OrderItemFulfilled: "1.00",
		AppointmentStatus: "IN_SERVICE", AppointmentStart: appointmentStart, AppointmentEnd: appointmentStart.Add(time.Hour),
		PractitionerResourceID: 60, PractitionerUserID: 77, EmployeeScheduleID: 70,
	}
	if err := ValidateTreatmentExecution(actor, input, facts); err != nil {
		t.Fatalf("valid execution rejected: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*TreatmentInput, *TreatmentExecutionContext)
		want   error
	}{
		{"plan not approved", func(_ *TreatmentInput, f *TreatmentExecutionContext) { f.PlanStatus = "ACCEPTED" }, ErrInvalidTransition},
		{"order not fully paid", func(_ *TreatmentInput, f *TreatmentExecutionContext) { f.OrderPaid = "99.99" }, ErrInvalidTransition},
		{"appointment not in service", func(_ *TreatmentInput, f *TreatmentExecutionContext) { f.AppointmentStatus = "ARRIVED" }, ErrInvalidTransition},
		{"no remaining quantity", func(_ *TreatmentInput, f *TreatmentExecutionContext) { f.OrderItemFulfilled = "2.00" }, ErrInvalidTransition},
		{"outside appointment time", func(i *TreatmentInput, _ *TreatmentExecutionContext) {
			i.PerformedAt = appointmentStart.Add(-time.Second)
		}, ErrInvalidInput},
		{"actor is not performer", func(i *TreatmentInput, _ *TreatmentExecutionContext) { i.PerformedBy = 88 }, ErrInvalidInput},
		{"practitioner does not match", func(_ *TreatmentInput, f *TreatmentExecutionContext) { f.PractitionerUserID = 88 }, ErrInvalidInput},
		{"staff has no employee schedule", func(_ *TreatmentInput, f *TreatmentExecutionContext) { f.EmployeeScheduleID = 0 }, ErrInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidateInput := input
			candidateFacts := facts
			test.mutate(&candidateInput, &candidateFacts)
			if err := ValidateTreatmentExecution(actor, candidateInput, candidateFacts); !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
		})
	}
}
