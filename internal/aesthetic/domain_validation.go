package aesthetic

import (
	"fmt"
	"strconv"
	"strings"
)

func ValidateAppointment(input AppointmentInput) error {
	if input.CustomerID <= 0 || input.ServiceStoreID <= 0 || strings.TrimSpace(input.AppointmentNo) == "" || !input.ScheduledEnd.After(input.ScheduledStart) || len(input.ResourceIDs) == 0 {
		return ErrInvalidInput
	}
	switch strings.ToUpper(strings.TrimSpace(input.AppointmentType)) {
	case "CONSULTATION", "REVIEW", "TREATMENT":
	default:
		return ErrInvalidInput
	}
	seen := make(map[int64]bool, len(input.ResourceIDs))
	for _, id := range input.ResourceIDs {
		if id <= 0 || seen[id] {
			return ErrInvalidInput
		}
		seen[id] = true
	}
	return nil
}

func ValidateSignatureEvidence(evidence SignatureEvidence) error {
	if evidence.SignerUserID <= 0 || strings.TrimSpace(evidence.SignerName) == "" || strings.TrimSpace(evidence.SignerRole) == "" || strings.TrimSpace(evidence.Method) == "" || evidence.SignedAt.IsZero() || !isSHA256(evidence.SignatureDigest) || !isSHA256(evidence.SignedContentHash) || strings.TrimSpace(evidence.IPAddress) == "" || strings.TrimSpace(evidence.UserAgent) == "" {
		return ErrSignatureEvidence
	}
	return nil
}

func ValidateTreatmentExecution(actor Actor, input TreatmentInput, facts TreatmentExecutionContext) error {
	if actor.ProjectID <= 0 || actor.UserID <= 0 || input.CustomerID <= 0 || input.OrderID <= 0 || input.OrderItemID <= 0 || input.TreatmentPlanItemID <= 0 || input.AppointmentID <= 0 || input.CatalogItemID <= 0 || input.PerformedBy != actor.UserID {
		return ErrInvalidInput
	}
	if strings.ToUpper(strings.TrimSpace(facts.PlanStatus)) != "APPROVED" {
		return ErrInvalidTransition
	}
	orderTotal, err := ParseMoney(facts.OrderTotal)
	if err != nil {
		return ErrInvalidInput
	}
	orderPaid, err := ParseMoney(facts.OrderPaid)
	if err != nil {
		return ErrInvalidInput
	}
	orderStatus := strings.ToUpper(strings.TrimSpace(facts.OrderStatus))
	if orderPaid < orderTotal || (orderStatus != "PAID" && !(orderTotal == 0 && orderStatus == "CONFIRMED")) {
		return ErrInvalidTransition
	}
	quantity, err := ParseMoney(facts.OrderItemQuantity)
	if err != nil {
		return ErrInvalidInput
	}
	fulfilled, err := ParseMoney(facts.OrderItemFulfilled)
	if err != nil || quantity-fulfilled < 100 {
		return ErrInvalidTransition
	}
	if strings.ToUpper(strings.TrimSpace(facts.AppointmentStatus)) != "IN_SERVICE" || facts.AppointmentStart.IsZero() || !facts.AppointmentEnd.After(facts.AppointmentStart) {
		return ErrInvalidTransition
	}
	started := input.PerformedAt.UTC()
	if started.Before(facts.AppointmentStart.UTC()) || !started.Before(facts.AppointmentEnd.UTC()) {
		return ErrInvalidInput
	}
	if input.TreatmentEndedAt != nil {
		ended := input.TreatmentEndedAt.UTC()
		if ended.Before(started) || ended.After(facts.AppointmentEnd.UTC()) {
			return ErrInvalidInput
		}
	}
	if facts.PractitionerResourceID <= 0 || facts.PractitionerUserID != input.PerformedBy || facts.EmployeeScheduleID <= 0 {
		return ErrInvalidInput
	}
	return nil
}

func ValidateRefund(confirmed, refunded, requested Money) error {
	confirmedMinor, err := ParseMoney(confirmed)
	if err != nil {
		return ErrInvalidInput
	}
	refundedMinor, err := ParseMoney(refunded)
	if err != nil {
		return ErrInvalidInput
	}
	requestedMinor, err := ParseMoney(requested)
	if err != nil || requestedMinor <= 0 {
		return ErrInvalidInput
	}
	if requestedMinor > confirmedMinor-refundedMinor {
		return ErrRefundExceedsPayment
	}
	return nil
}

func ParseMoney(value Money) (int64, error) {
	text := string(value)
	if len(text) < 4 || len(text) > 19 || text[0] == '-' {
		return 0, ErrInvalidInput
	}
	parts := strings.Split(text, ".")
	if len(parts) != 2 || len(parts[0]) == 0 || len(parts[0]) > 16 || len(parts[1]) != 2 {
		return 0, ErrInvalidInput
	}
	for _, part := range parts {
		for _, char := range part {
			if char < '0' || char > '9' {
				return 0, ErrInvalidInput
			}
		}
	}
	major, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || major > (mathMaxMoneyMinor-99)/100 {
		return 0, ErrInvalidInput
	}
	minor, _ := strconv.ParseInt(parts[1], 10, 64)
	return major*100 + minor, nil
}

const mathMaxMoneyMinor int64 = 999999999999999999

func FormatMoney(minor int64) Money {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return Money(fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100))
}

func ValidateDailyCloseMutable(status string) error {
	if strings.EqualFold(status, "LOCKED") {
		return ErrDailyCloseLocked
	}
	return nil
}

var transitions = map[string]map[string]map[string]bool{
	"appointment": {
		"REQUESTED":  {"CONFIRMED": true},
		"CONFIRMED":  {"ARRIVED": true},
		"ARRIVED":    {"IN_SERVICE": true},
		"IN_SERVICE": {"COMPLETED": true},
	},
	"plan": {
		"DRAFT":    {"PROPOSED": true, "CANCELLED": true},
		"PROPOSED": {"ACCEPTED": true, "REJECTED": true, "CANCELLED": true},
		"ACCEPTED": {"APPROVED": true, "CANCELLED": true},
	},
	"consultation": {
		"DRAFT": {"COMPLETED": true},
	},
	"order": {
		"DRAFT":          {"CONFIRMED": true, "CANCELLED": true},
		"CONFIRMED":      {"PARTIALLY_PAID": true, "PAID": true, "CANCELLED": true},
		"PARTIALLY_PAID": {"PAID": true},
		"PAID":           {"REFUNDED": true},
	},
	"treatment": {
		"DRAFT":  {"SIGNED": true},
		"SIGNED": {"AMENDED": true},
	},
	"follow_up": {
		"PENDING": {"COMPLETED": true, "CANCELLED": true},
	},
	"import": {
		"PENDING":    {"PROCESSING": true, "FAILED": true},
		"PROCESSING": {"COMPLETED": true, "FAILED": true},
	},
}

func isSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}

func ValidateTransition(kind, current, next string) error {
	kind = strings.ToLower(strings.TrimSpace(kind))
	current = strings.ToUpper(strings.TrimSpace(current))
	next = strings.ToUpper(strings.TrimSpace(next))
	if current == "" || next == "" || !transitions[kind][current][next] {
		return fmt.Errorf("%w: %s %s -> %s", ErrInvalidTransition, kind, current, next)
	}
	return nil
}

func RequireIdempotencyKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 128 {
		return ErrInvalidInput
	}
	return nil
}
