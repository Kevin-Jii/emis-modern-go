package aesthetic

import (
	"errors"
	"testing"
	"time"
)

func TestWorkforceContractsValidateBoundedOrganizationAndEmployeeValues(t *testing.T) {
	if err := ValidateOrganization(OrganizationInput{OrganizationName: "Brand", OrganizationType: "BRAND"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOrganization(OrganizationInput{ParentOrganizationID: -1, OrganizationName: "Brand", OrganizationType: "BRAND"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("parent error=%v", err)
	}
	employee := AestheticEmployeeInput{OrganizationID: 1, AestheticStoreID: 2, AestheticDepartmentID: 3, PlatformUserID: 4, EmployeeName: "王芳", PositionType: "STEWARD"}
	if err := ValidateAestheticEmployee(employee); err != nil {
		t.Fatal(err)
	}
	employee.PositionType = "BUTLER"
	if err := ValidateAestheticEmployee(employee); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("position error=%v", err)
	}
}

func TestExclusiveStewardAndDepartmentScheduleInputsCarryDurableLocalIDs(t *testing.T) {
	now := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	assignment := CustomerServiceAssignmentInput{CustomerID: 1, CustomerOwnershipID: 2, OwnershipStoreID: 3, AestheticEmployeeID: 4, ServiceRole: "STEWARD", IsPrimary: true, EffectiveAt: now}
	if err := ValidateCustomerServiceAssignment(assignment); err != nil {
		t.Fatal(err)
	}
	schedule := DepartmentScheduleInput{AestheticStoreID: 3, AestheticDepartmentID: 5, ShiftDefinitionID: 6, ScheduleDate: "2026-08-16", RequiredStaffCount: 2}
	if err := ValidateDepartmentSchedule(schedule); err != nil {
		t.Fatal(err)
	}
	schedule.RequiredStaffCount = 0
	if err := ValidateDepartmentSchedule(schedule); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("staff count error=%v", err)
	}
}

func TestStoreAccessScopeDistinguishesAllFromNoStores(t *testing.T) {
	if !(StoreAccessScope{}).Allows(9) {
		t.Fatal("nil scope must mean all stores")
	}
	if (StoreAccessScope{StoreIDs: []int64{}}).Allows(9) {
		t.Fatal("empty resolved scope must deny all stores")
	}
	if !(StoreAccessScope{StoreIDs: []int64{7, 9}}).Allows(9) {
		t.Fatal("resolved store missing")
	}
}

func TestVisitReceptionCanRequestAtomicServiceRelationCreation(t *testing.T) {
	input := VisitReceptionInput{ReceptionNo: "R-1", CustomerID: 1, CustomerOwnershipID: 2, OwnershipStoreID: 3, ServiceStoreID: 4, ExternalReceptionistUserID: 5, ArrivedAt: time.Now()}
	if err := ValidateVisitReception(input); err != nil {
		t.Fatal(err)
	}
	input.OwnershipStoreID = 0
	if err := ValidateVisitReception(input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("incomplete ownership snapshot error=%v", err)
	}
}

func TestStewardTransferRequiresDifferentEmployeesAndReason(t *testing.T) {
	input := CustomerServiceAssignmentTransferInput{FromEmployeeID: 1, ToEmployeeID: 2, OwnershipStoreID: 3, EffectiveAt: time.Now(), Reason: "离职交接"}
	if err := ValidateCustomerServiceAssignmentTransfer(input); err != nil {
		t.Fatal(err)
	}
	input.ToEmployeeID = 1
	if err := ValidateCustomerServiceAssignmentTransfer(input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("same employee error=%v", err)
	}
}
