package aesthetic

import (
	"strings"
	"time"
)

const (
	StoreStatusActive   = "ACTIVE"
	StoreStatusInactive = "INACTIVE"

	OwnershipStatusActive = "ACTIVE"
	OwnershipStatusEnded  = "ENDED"
	ServiceStatusActive   = "ACTIVE"
	ServiceStatusEnded    = "ENDED"

	ReceptionStatusWaiting   = "WAITING"
	ReceptionStatusInService = "IN_SERVICE"
	ReceptionStatusCompleted = "COMPLETED"
	ReceptionStatusCancelled = "CANCELLED"

	EmployeeScheduleStatusScheduled = "SCHEDULED"
	EmployeeScheduleStatusCancelled = "CANCELLED"
)

// AestheticStore is the medical-aesthetic service's local projection of a
// platform store. External identifiers deliberately have no cross-service FK.
type AestheticStore struct {
	ID                   int64     `json:"aestheticStoreId"`
	ProjectID            int64     `json:"projectId"`
	StoreCode            string    `json:"storeCode"`
	StoreName            string    `json:"storeName"`
	ExternalStoreID      int64     `json:"externalStoreId"`
	ExternalOrgID        int64     `json:"externalOrgId,omitempty"`
	ExternalDepartmentID int64     `json:"externalDepartmentId,omitempty"`
	Timezone             string    `json:"timezone"`
	Status               string    `json:"status"`
	Version              int64     `json:"version"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type AestheticStoreInput struct {
	StoreCode            string `json:"storeCode"`
	StoreName            string `json:"storeName"`
	ExternalStoreID      int64  `json:"externalStoreId"`
	ExternalOrgID        int64  `json:"externalOrgId"`
	ExternalDepartmentID int64  `json:"externalDepartmentId"`
	Timezone             string `json:"timezone"`
	Status               string `json:"status"`
}

// CustomerOwnership describes the store that owns the durable customer
// relationship. It must not be inferred from a visit's serving store.
type CustomerOwnership struct {
	ID               int64      `json:"customerOwnershipId"`
	ProjectID        int64      `json:"projectId"`
	CustomerID       int64      `json:"customerId"`
	AestheticStoreID int64      `json:"aestheticStoreId"`
	OwnershipType    string     `json:"ownershipType"`
	EffectiveAt      time.Time  `json:"effectiveAt"`
	EffectiveUntil   *time.Time `json:"effectiveUntil,omitempty"`
	Status           string     `json:"status"`
	Version          int64      `json:"version"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type CustomerOwnershipInput struct {
	CustomerID       int64      `json:"customerId"`
	AestheticStoreID int64      `json:"aestheticStoreId"`
	OwnershipType    string     `json:"ownershipType"`
	EffectiveAt      time.Time  `json:"effectiveAt"`
	EffectiveUntil   *time.Time `json:"effectiveUntil"`
	Status           string     `json:"status"`
}

// CustomerServiceRelation preserves both the ownership-store snapshot and
// the store serving a specific interaction. The two IDs may be equal, but
// they remain separate facts.
type CustomerServiceRelation struct {
	ID                     int64      `json:"customerServiceRelationId"`
	ProjectID              int64      `json:"projectId"`
	CustomerID             int64      `json:"customerId"`
	CustomerOwnershipID    int64      `json:"customerOwnershipId,omitempty"`
	OwnershipStoreID       int64      `json:"ownershipStoreId,omitempty"`
	ServiceStoreID         int64      `json:"serviceStoreId"`
	BusinessType           string     `json:"businessType"`
	BusinessID             string     `json:"businessId,omitempty"`
	ExternalServedByUserID int64      `json:"externalServedByUserId,omitempty"`
	ServedAt               time.Time  `json:"servedAt"`
	EndedAt                *time.Time `json:"endedAt,omitempty"`
	Status                 string     `json:"status"`
	Version                int64      `json:"version"`
	CreatedAt              time.Time  `json:"createdAt"`
	UpdatedAt              time.Time  `json:"updatedAt"`
}

type CustomerServiceRelationInput struct {
	CustomerID             int64      `json:"customerId"`
	CustomerOwnershipID    int64      `json:"customerOwnershipId"`
	OwnershipStoreID       int64      `json:"ownershipStoreId"`
	ServiceStoreID         int64      `json:"serviceStoreId"`
	BusinessType           string     `json:"businessType"`
	BusinessID             string     `json:"businessId"`
	ExternalServedByUserID int64      `json:"externalServedByUserId"`
	ServedAt               time.Time  `json:"servedAt"`
	EndedAt                *time.Time `json:"endedAt"`
	Status                 string     `json:"status"`
}

type VisitReception struct {
	ID                         int64      `json:"visitReceptionId"`
	ProjectID                  int64      `json:"projectId"`
	ReceptionNo                string     `json:"receptionNo"`
	CustomerID                 int64      `json:"customerId"`
	CustomerServiceRelationID  int64      `json:"customerServiceRelationId"`
	ServiceStoreID             int64      `json:"serviceStoreId"`
	AppointmentID              int64      `json:"appointmentId,omitempty"`
	ExternalReceptionistUserID int64      `json:"externalReceptionistUserId"`
	ExternalDepartmentID       int64      `json:"externalDepartmentId,omitempty"`
	ArrivedAt                  time.Time  `json:"arrivedAt"`
	CompletedAt                *time.Time `json:"completedAt,omitempty"`
	Status                     string     `json:"status"`
	Notes                      string     `json:"notes,omitempty"`
	Version                    int64      `json:"version"`
	CreatedAt                  time.Time  `json:"createdAt"`
	UpdatedAt                  time.Time  `json:"updatedAt"`
}

type VisitReceptionInput struct {
	ReceptionNo                string     `json:"receptionNo"`
	CustomerID                 int64      `json:"customerId"`
	CustomerServiceRelationID  int64      `json:"customerServiceRelationId"`
	ServiceStoreID             int64      `json:"serviceStoreId"`
	AppointmentID              int64      `json:"appointmentId"`
	ExternalReceptionistUserID int64      `json:"externalReceptionistUserId"`
	ExternalDepartmentID       int64      `json:"externalDepartmentId"`
	ArrivedAt                  time.Time  `json:"arrivedAt"`
	CompletedAt                *time.Time `json:"completedAt"`
	Status                     string     `json:"status"`
	Notes                      string     `json:"notes"`
}

type ShiftDefinition struct {
	ID               int64     `json:"shiftDefinitionId"`
	ProjectID        int64     `json:"projectId"`
	AestheticStoreID int64     `json:"aestheticStoreId"`
	ShiftCode        string    `json:"shiftCode"`
	ShiftName        string    `json:"shiftName"`
	StartTime        string    `json:"startTime"`
	EndTime          string    `json:"endTime"`
	SpansNextDay     bool      `json:"spansNextDay"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type ShiftDefinitionInput struct {
	AestheticStoreID int64  `json:"aestheticStoreId"`
	ShiftCode        string `json:"shiftCode"`
	ShiftName        string `json:"shiftName"`
	StartTime        string `json:"startTime"`
	EndTime          string `json:"endTime"`
	SpansNextDay     bool   `json:"spansNextDay"`
	Status           string `json:"status"`
}

type EmployeeSchedule struct {
	ID                     int64     `json:"employeeScheduleId"`
	ProjectID              int64     `json:"projectId"`
	AestheticStoreID       int64     `json:"aestheticStoreId"`
	ShiftDefinitionID      int64     `json:"shiftDefinitionId"`
	ExternalEmployeeUserID int64     `json:"externalEmployeeUserId"`
	ExternalDepartmentID   int64     `json:"externalDepartmentId,omitempty"`
	ScheduleDate           string    `json:"scheduleDate"`
	ScheduledStart         time.Time `json:"scheduledStart"`
	ScheduledEnd           time.Time `json:"scheduledEnd"`
	Status                 string    `json:"status"`
	Version                int64     `json:"version"`
	CreatedAt              time.Time `json:"createdAt"`
	UpdatedAt              time.Time `json:"updatedAt"`
}

type EmployeeScheduleInput struct {
	AestheticStoreID       int64     `json:"aestheticStoreId"`
	ShiftDefinitionID      int64     `json:"shiftDefinitionId"`
	ExternalEmployeeUserID int64     `json:"externalEmployeeUserId"`
	ExternalDepartmentID   int64     `json:"externalDepartmentId"`
	ScheduleDate           string    `json:"scheduleDate"`
	ScheduledStart         time.Time `json:"scheduledStart"`
	ScheduledEnd           time.Time `json:"scheduledEnd"`
	Status                 string    `json:"status"`
}

type ResourceScheduleAssociation struct {
	AestheticStoreID   int64 `json:"aestheticStoreId,omitempty"`
	ShiftDefinitionID  int64 `json:"shiftDefinitionId,omitempty"`
	EmployeeScheduleID int64 `json:"employeeScheduleId,omitempty"`
}

func ValidateAestheticStore(input AestheticStoreInput) error {
	if strings.TrimSpace(input.StoreCode) == "" || strings.TrimSpace(input.StoreName) == "" || input.ExternalStoreID <= 0 || input.ExternalOrgID < 0 || input.ExternalDepartmentID < 0 {
		return ErrInvalidInput
	}
	if input.Timezone != "" {
		if _, err := time.LoadLocation(input.Timezone); err != nil {
			return ErrInvalidInput
		}
	}
	if !validOptionalStatus(input.Status, StoreStatusActive, StoreStatusInactive) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateCustomerOwnership(input CustomerOwnershipInput) error {
	if input.CustomerID <= 0 || input.AestheticStoreID <= 0 || strings.TrimSpace(input.OwnershipType) == "" || input.EffectiveAt.IsZero() {
		return ErrInvalidInput
	}
	if input.EffectiveUntil != nil && !input.EffectiveUntil.After(input.EffectiveAt) {
		return ErrInvalidInput
	}
	if !validOptionalStatus(input.Status, OwnershipStatusActive, OwnershipStatusEnded) || (strings.EqualFold(input.Status, OwnershipStatusEnded) && input.EffectiveUntil == nil) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateCustomerServiceRelation(input CustomerServiceRelationInput) error {
	if input.CustomerID <= 0 || input.ServiceStoreID <= 0 || strings.TrimSpace(input.BusinessType) == "" || input.ServedAt.IsZero() {
		return ErrInvalidInput
	}
	hasOwnershipID := input.CustomerOwnershipID > 0
	hasOwnershipStore := input.OwnershipStoreID > 0
	if hasOwnershipID != hasOwnershipStore {
		return ErrInvalidInput
	}
	if input.CustomerOwnershipID < 0 || input.OwnershipStoreID < 0 || input.ExternalServedByUserID < 0 {
		return ErrInvalidInput
	}
	if input.EndedAt != nil && !input.EndedAt.After(input.ServedAt) {
		return ErrInvalidInput
	}
	if !validOptionalStatus(input.Status, ServiceStatusActive, ServiceStatusEnded) || (strings.EqualFold(input.Status, ServiceStatusEnded) && input.EndedAt == nil) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateVisitReception(input VisitReceptionInput) error {
	if strings.TrimSpace(input.ReceptionNo) == "" || input.CustomerID <= 0 || input.CustomerServiceRelationID <= 0 || input.ServiceStoreID <= 0 || input.AppointmentID < 0 || input.ExternalReceptionistUserID <= 0 || input.ExternalDepartmentID < 0 || input.ArrivedAt.IsZero() {
		return ErrInvalidInput
	}
	if !validOptionalStatus(input.Status, ReceptionStatusWaiting, ReceptionStatusInService, ReceptionStatusCompleted, ReceptionStatusCancelled) {
		return ErrInvalidInput
	}
	status := strings.ToUpper(strings.TrimSpace(input.Status))
	if input.CompletedAt != nil && input.CompletedAt.Before(input.ArrivedAt) {
		return ErrInvalidInput
	}
	if status == ReceptionStatusCompleted && input.CompletedAt == nil {
		return ErrInvalidInput
	}
	if status != "" && status != ReceptionStatusCompleted && input.CompletedAt != nil {
		return ErrInvalidInput
	}
	return nil
}

func ValidateShiftDefinition(input ShiftDefinitionInput) error {
	if input.AestheticStoreID <= 0 || strings.TrimSpace(input.ShiftCode) == "" || strings.TrimSpace(input.ShiftName) == "" {
		return ErrInvalidInput
	}
	start, err := parseClock(input.StartTime)
	if err != nil {
		return ErrInvalidInput
	}
	end, err := parseClock(input.EndTime)
	if err != nil {
		return ErrInvalidInput
	}
	if (!input.SpansNextDay && !end.After(start)) || (input.SpansNextDay && end.After(start)) {
		return ErrInvalidInput
	}
	if !validOptionalStatus(input.Status, StoreStatusActive, StoreStatusInactive) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateEmployeeSchedule(input EmployeeScheduleInput) error {
	if input.AestheticStoreID <= 0 || input.ShiftDefinitionID <= 0 || input.ExternalEmployeeUserID <= 0 || input.ExternalDepartmentID < 0 || input.ScheduledStart.IsZero() || !input.ScheduledEnd.After(input.ScheduledStart) {
		return ErrInvalidInput
	}
	if _, err := time.Parse("2006-01-02", input.ScheduleDate); err != nil {
		return ErrInvalidInput
	}
	if !validOptionalStatus(input.Status, EmployeeScheduleStatusScheduled, EmployeeScheduleStatusCancelled) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateVisitReceptionTransition(current, next string) error {
	current = strings.ToUpper(strings.TrimSpace(current))
	next = strings.ToUpper(strings.TrimSpace(next))
	if current == next {
		return nil
	}
	allowed := map[string]map[string]bool{
		ReceptionStatusWaiting:   {ReceptionStatusInService: true, ReceptionStatusCancelled: true},
		ReceptionStatusInService: {ReceptionStatusCompleted: true, ReceptionStatusCancelled: true},
	}
	if !allowed[current][next] {
		return ErrInvalidTransition
	}
	return nil
}

func validOptionalStatus(value string, allowed ...string) bool {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return true
	}
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func ValidateResourceScheduleAssociation(input ResourceScheduleAssociation) error {
	if input.AestheticStoreID < 0 || input.ShiftDefinitionID < 0 || input.EmployeeScheduleID < 0 {
		return ErrInvalidInput
	}
	if input.AestheticStoreID == 0 && (input.ShiftDefinitionID != 0 || input.EmployeeScheduleID != 0) {
		return ErrInvalidInput
	}
	return nil
}

func parseClock(value string) (time.Time, error) {
	for _, layout := range []string{"15:04", "15:04:05"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, ErrInvalidInput
}
