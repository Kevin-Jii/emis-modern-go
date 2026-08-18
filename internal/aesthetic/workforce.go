package aesthetic

import (
	"context"
	"strings"
	"time"
)

const (
	OrganizationTypeGroup        = "GROUP"
	OrganizationTypeBrand        = "BRAND"
	OrganizationTypeHeadquarters = "HEADQUARTERS"

	EmployeeStatusActive   = "ACTIVE"
	EmployeeStatusInactive = "INACTIVE"
	EmployeeStatusLeft     = "LEFT"

	AssignmentStatusActive = "ACTIVE"
	AssignmentStatusEnded  = "ENDED"

	DepartmentScheduleStatusScheduled = "SCHEDULED"
	DepartmentScheduleStatusCancelled = "CANCELLED"
)

type Organization struct {
	ID                   int64     `json:"organizationId"`
	ProjectID            int64     `json:"projectId"`
	ParentOrganizationID int64     `json:"parentOrganizationId,omitempty"`
	OrganizationCode     string    `json:"organizationCode"`
	OrganizationName     string    `json:"organizationName"`
	OrganizationType     string    `json:"organizationType"`
	Status               string    `json:"status"`
	Version              int64     `json:"version"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type OrganizationInput struct {
	ParentOrganizationID int64  `json:"parentOrganizationId"`
	OrganizationName     string `json:"organizationName"`
	OrganizationType     string `json:"organizationType"`
	Status               string `json:"status"`
}

type AestheticDepartment struct {
	ID                   int64     `json:"aestheticDepartmentId"`
	ProjectID            int64     `json:"projectId"`
	OrganizationID       int64     `json:"organizationId"`
	AestheticStoreID     int64     `json:"aestheticStoreId"`
	ParentDepartmentID   int64     `json:"parentDepartmentId,omitempty"`
	DepartmentCode       string    `json:"departmentCode"`
	DepartmentName       string    `json:"departmentName"`
	DepartmentType       string    `json:"departmentType"`
	PlatformDepartmentID int64     `json:"platformDepartmentId,omitempty"`
	Status               string    `json:"status"`
	Version              int64     `json:"version"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type AestheticDepartmentInput struct {
	OrganizationID       int64  `json:"organizationId"`
	AestheticStoreID     int64  `json:"aestheticStoreId"`
	ParentDepartmentID   int64  `json:"parentDepartmentId"`
	DepartmentName       string `json:"departmentName"`
	DepartmentType       string `json:"departmentType"`
	PlatformDepartmentID int64  `json:"platformDepartmentId"`
	Status               string `json:"status"`
}

type AestheticEmployee struct {
	ID                    int64     `json:"aestheticEmployeeId"`
	ProjectID             int64     `json:"projectId"`
	OrganizationID        int64     `json:"organizationId"`
	AestheticStoreID      int64     `json:"aestheticStoreId"`
	AestheticDepartmentID int64     `json:"aestheticDepartmentId"`
	PlatformUserID        int64     `json:"platformUserId"`
	EmployeeNo            string    `json:"employeeNo"`
	EmployeeName          string    `json:"employeeName"`
	PositionType          string    `json:"positionType"`
	Status                string    `json:"status"`
	Version               int64     `json:"version"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type AestheticEmployeeInput struct {
	OrganizationID        int64  `json:"organizationId"`
	AestheticStoreID      int64  `json:"aestheticStoreId"`
	AestheticDepartmentID int64  `json:"aestheticDepartmentId"`
	PlatformUserID        int64  `json:"platformUserId"`
	EmployeeName          string `json:"employeeName"`
	PositionType          string `json:"positionType"`
	Status                string `json:"status"`
}

type CustomerServiceAssignment struct {
	ID                  int64      `json:"customerServiceAssignmentId"`
	ProjectID           int64      `json:"projectId"`
	CustomerID          int64      `json:"customerId"`
	CustomerOwnershipID int64      `json:"customerOwnershipId"`
	OwnershipStoreID    int64      `json:"ownershipStoreId"`
	AestheticEmployeeID int64      `json:"aestheticEmployeeId"`
	ServiceRole         string     `json:"serviceRole"`
	IsPrimary           bool       `json:"isPrimary"`
	EffectiveAt         time.Time  `json:"effectiveAt"`
	EffectiveUntil      *time.Time `json:"effectiveUntil,omitempty"`
	Status              string     `json:"status"`
	Version             int64      `json:"version"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

type CustomerServiceAssignmentInput struct {
	CustomerID          int64      `json:"customerId"`
	CustomerOwnershipID int64      `json:"customerOwnershipId"`
	OwnershipStoreID    int64      `json:"ownershipStoreId"`
	AestheticEmployeeID int64      `json:"aestheticEmployeeId"`
	ServiceRole         string     `json:"serviceRole"`
	IsPrimary           bool       `json:"isPrimary"`
	EffectiveAt         time.Time  `json:"effectiveAt"`
	EffectiveUntil      *time.Time `json:"effectiveUntil"`
	Status              string     `json:"status"`
}

type CustomerServiceAssignmentTransferInput struct {
	FromEmployeeID   int64     `json:"fromEmployeeId"`
	ToEmployeeID     int64     `json:"toEmployeeId"`
	OwnershipStoreID int64     `json:"ownershipStoreId"`
	EffectiveAt      time.Time `json:"effectiveAt"`
	Reason           string    `json:"reason"`
}

type CustomerServiceAssignmentTransfer struct {
	TransferBatchID  int64     `json:"transferBatchId"`
	ProjectID        int64     `json:"projectId"`
	FromEmployeeID   int64     `json:"fromEmployeeId"`
	ToEmployeeID     int64     `json:"toEmployeeId"`
	OwnershipStoreID int64     `json:"ownershipStoreId"`
	EffectiveAt      time.Time `json:"effectiveAt"`
	Reason           string    `json:"reason"`
	TransferredCount int       `json:"transferredCount"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	IdempotentReplay bool      `json:"idempotentReplay,omitempty"`
}

type DepartmentSchedule struct {
	ID                    int64     `json:"departmentScheduleId"`
	ProjectID             int64     `json:"projectId"`
	AestheticStoreID      int64     `json:"aestheticStoreId"`
	AestheticDepartmentID int64     `json:"aestheticDepartmentId"`
	ShiftDefinitionID     int64     `json:"shiftDefinitionId"`
	ScheduleDate          string    `json:"scheduleDate"`
	RequiredStaffCount    int       `json:"requiredStaffCount"`
	Notes                 string    `json:"notes,omitempty"`
	Status                string    `json:"status"`
	Version               int64     `json:"version"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type DepartmentScheduleInput struct {
	AestheticStoreID      int64  `json:"aestheticStoreId"`
	AestheticDepartmentID int64  `json:"aestheticDepartmentId"`
	ShiftDefinitionID     int64  `json:"shiftDefinitionId"`
	ScheduleDate          string `json:"scheduleDate"`
	RequiredStaffCount    int    `json:"requiredStaffCount"`
	Notes                 string `json:"notes"`
	Status                string `json:"status"`
}

// StoreAccessScope is computed from platform data-scope grants and local
// platform-ID mappings. Nil StoreIDs means all stores; an empty non-nil slice
// means no store access.
type StoreAccessScope struct {
	StoreIDs []int64
}

func (s StoreAccessScope) Unrestricted() bool { return s.StoreIDs == nil }

func (s StoreAccessScope) Allows(storeID int64) bool {
	if storeID <= 0 {
		return false
	}
	if s.Unrestricted() {
		return true
	}
	for _, allowed := range s.StoreIDs {
		if allowed == storeID {
			return true
		}
	}
	return false
}

type StoreScopeLookup struct {
	PlatformUserID        int64
	PlatformDepartmentIDs []int64
	IncludeSelf           bool
}

// StoreScopeResolver maps platform identity grants onto local aesthetic stores.
// It is deliberately separate from Repository so API test doubles and other
// bounded-context repositories are not forced to implement identity mapping.
type StoreScopeResolver interface {
	ResolveStoreAccessScope(context.Context, int64, StoreScopeLookup) (StoreAccessScope, error)
}

type CustomerOwnershipStoreResolver interface {
	ResolveCustomerOwnershipStore(context.Context, int64, int64) (int64, error)
}

type AppointmentStoreResolver interface {
	ResolveAppointmentStore(context.Context, int64, int64) (int64, error)
}

func ValidateOrganization(input OrganizationInput) error {
	if input.ParentOrganizationID < 0 || strings.TrimSpace(input.OrganizationName) == "" || !oneOf(input.OrganizationType, OrganizationTypeGroup, OrganizationTypeBrand, OrganizationTypeHeadquarters) || !validOptionalStatus(input.Status, StoreStatusActive, StoreStatusInactive) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateAestheticDepartment(input AestheticDepartmentInput) error {
	if input.OrganizationID <= 0 || input.AestheticStoreID <= 0 || input.ParentDepartmentID < 0 || strings.TrimSpace(input.DepartmentName) == "" || input.PlatformDepartmentID < 0 || !oneOf(input.DepartmentType, "CUSTOMER_SERVICE", "CONSULTATION", "MEDICAL", "NURSING", "OPERATIONS", "OTHER") || !validOptionalStatus(input.Status, StoreStatusActive, StoreStatusInactive) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateAestheticEmployee(input AestheticEmployeeInput) error {
	if input.OrganizationID <= 0 || input.AestheticStoreID <= 0 || input.AestheticDepartmentID <= 0 || input.PlatformUserID <= 0 || strings.TrimSpace(input.EmployeeName) == "" || !oneOf(input.PositionType, "STEWARD", "CONSULTANT", "DOCTOR", "NURSE", "THERAPIST", "ASSISTANT", "MANAGER", "OPERATIONS") || !validOptionalStatus(input.Status, EmployeeStatusActive, EmployeeStatusInactive, EmployeeStatusLeft) {
		return ErrInvalidInput
	}
	return nil
}

func ValidateCustomerServiceAssignment(input CustomerServiceAssignmentInput) error {
	if input.CustomerID <= 0 || input.CustomerOwnershipID <= 0 || input.OwnershipStoreID <= 0 || input.AestheticEmployeeID <= 0 || !oneOf(input.ServiceRole, "STEWARD", "CONSULTANT", "DOCTOR", "NURSE", "THERAPIST") || input.EffectiveAt.IsZero() || !validOptionalStatus(input.Status, AssignmentStatusActive, AssignmentStatusEnded) {
		return ErrInvalidInput
	}
	if input.EffectiveUntil != nil && !input.EffectiveUntil.After(input.EffectiveAt) {
		return ErrInvalidInput
	}
	if strings.EqualFold(input.Status, AssignmentStatusEnded) && input.EffectiveUntil == nil {
		return ErrInvalidInput
	}
	return nil
}

func ValidateCustomerServiceAssignmentTransfer(input CustomerServiceAssignmentTransferInput) error {
	if input.FromEmployeeID <= 0 || input.ToEmployeeID <= 0 || input.FromEmployeeID == input.ToEmployeeID || input.OwnershipStoreID <= 0 || input.EffectiveAt.IsZero() || strings.TrimSpace(input.Reason) == "" || len(strings.TrimSpace(input.Reason)) > 500 {
		return ErrInvalidInput
	}
	return nil
}

func ValidateDepartmentSchedule(input DepartmentScheduleInput) error {
	if input.AestheticStoreID <= 0 || input.AestheticDepartmentID <= 0 || input.ShiftDefinitionID <= 0 || input.RequiredStaffCount <= 0 || !validOptionalStatus(input.Status, DepartmentScheduleStatusScheduled, DepartmentScheduleStatusCancelled) {
		return ErrInvalidInput
	}
	if _, err := time.Parse(time.DateOnly, input.ScheduleDate); err != nil {
		return ErrInvalidInput
	}
	return nil
}

func oneOf(value string, allowed ...string) bool {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return false
	}
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
