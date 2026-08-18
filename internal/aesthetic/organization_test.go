package aesthetic

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCustomerServiceRelationKeepsOwnershipAndServiceStoresSeparate(t *testing.T) {
	input := CustomerServiceRelationInput{
		CustomerID:          10,
		CustomerOwnershipID: 20,
		OwnershipStoreID:    30,
		ServiceStoreID:      40,
		BusinessType:        "VISIT",
		ServedAt:            time.Now(),
	}
	if err := ValidateCustomerServiceRelation(input); err != nil {
		t.Fatalf("valid cross-store service relation rejected: %v", err)
	}

	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	if !strings.Contains(text, `"ownershipStoreId":30`) || !strings.Contains(text, `"serviceStoreId":40`) {
		t.Fatalf("store responsibilities are not explicit in JSON: %s", text)
	}
}

func TestCustomerServiceRelationRequiresCompleteOwnershipReference(t *testing.T) {
	now := time.Now()
	for _, input := range []CustomerServiceRelationInput{
		{CustomerID: 1, CustomerOwnershipID: 2, ServiceStoreID: 4, BusinessType: "VISIT", ServedAt: now},
		{CustomerID: 1, OwnershipStoreID: 3, ServiceStoreID: 4, BusinessType: "VISIT", ServedAt: now},
	} {
		if err := ValidateCustomerServiceRelation(input); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected incomplete ownership reference to fail, got %v", err)
		}
	}
}

func TestValidateAestheticStoreAndPlatformMapping(t *testing.T) {
	valid := AestheticStoreInput{OrganizationID: 1, StoreName: "Shanghai Clinic"}
	if err := ValidateAestheticStore(valid); err != nil {
		t.Fatalf("valid store rejected: %v", err)
	}
	valid.StoreName = ""
	if err := ValidateAestheticStore(valid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected missing store name to fail, got %v", err)
	}
	mapping := PlatformStoreMappingInput{AestheticStoreID: 1, PlatformStoreID: 501, PlatformOrgID: 601}
	if err := ValidatePlatformStoreMapping(mapping); err != nil {
		t.Fatalf("valid platform mapping rejected: %v", err)
	}
	mapping.PlatformStoreID = 0
	if err := ValidatePlatformStoreMapping(mapping); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected missing platform store ID to fail, got %v", err)
	}
}

func TestAestheticStoreJSONKeepsPlatformMappingAndTimezoneSeparate(t *testing.T) {
	encoded, err := json.Marshal(AestheticStore{
		ID: 1, ProjectID: 12, StoreCode: "MS-001122334455", StoreName: "Shanghai Clinic",
		ExternalStoreID: 501, ExternalOrgID: 601, ExternalDepartmentID: 701, Timezone: "Asia/Shanghai",
		Status: StoreStatusActive, Version: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, forbidden := range []string{"externalStoreId", "externalOrgId", "externalDepartmentId", "timezone"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("store response leaked %s: %s", forbidden, text)
		}
	}
	if !strings.Contains(text, `"storeCode":"MS-001122334455"`) {
		t.Fatalf("generated store code missing from response: %s", text)
	}
}

func TestValidateShiftDefinitionOvernightSemantics(t *testing.T) {
	day := ShiftDefinitionInput{AestheticStoreID: 1, ShiftCode: "DAY", ShiftName: "Day", StartTime: "09:00", EndTime: "18:00"}
	if err := ValidateShiftDefinition(day); err != nil {
		t.Fatalf("valid day shift rejected: %v", err)
	}

	night := ShiftDefinitionInput{AestheticStoreID: 1, ShiftCode: "NIGHT", ShiftName: "Night", StartTime: "22:00", EndTime: "06:00", SpansNextDay: true}
	if err := ValidateShiftDefinition(night); err != nil {
		t.Fatalf("valid overnight shift rejected: %v", err)
	}

	night.SpansNextDay = false
	if err := ValidateShiftDefinition(night); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected undeclared overnight shift to fail, got %v", err)
	}
}

func TestValidateEmployeeScheduleAndResourceAssociation(t *testing.T) {
	start := time.Date(2026, 8, 16, 9, 0, 0, 0, time.Local)
	input := EmployeeScheduleInput{
		AestheticStoreID:       1,
		ShiftDefinitionID:      2,
		ExternalEmployeeUserID: 3,
		ScheduleDate:           "2026-08-16",
		ScheduledStart:         start,
		ScheduledEnd:           start.Add(8 * time.Hour),
	}
	if err := ValidateEmployeeSchedule(input); err != nil {
		t.Fatalf("valid employee schedule rejected: %v", err)
	}
	if err := ValidateResourceScheduleAssociation(ResourceScheduleAssociation{ShiftDefinitionID: 2}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected unscoped resource association to fail, got %v", err)
	}
	if err := ValidateResourceScheduleAssociation(ResourceScheduleAssociation{AestheticStoreID: 1, ShiftDefinitionID: 2, EmployeeScheduleID: 3}); err != nil {
		t.Fatalf("valid resource association rejected: %v", err)
	}
}

func TestVisitReceptionStatusRequiresCompletionEvidenceAndValidTransition(t *testing.T) {
	arrivedAt := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	input := VisitReceptionInput{
		ReceptionNo: "R-1", CustomerID: 1, CustomerServiceRelationID: 2,
		ServiceStoreID: 3, ExternalReceptionistUserID: 4, ArrivedAt: arrivedAt,
		Status: ReceptionStatusCompleted,
	}
	if err := ValidateVisitReception(input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("completed reception without time error=%v", err)
	}
	completedAt := arrivedAt.Add(time.Hour)
	input.CompletedAt = &completedAt
	if err := ValidateVisitReception(input); err != nil {
		t.Fatalf("valid completed reception rejected: %v", err)
	}
	if err := ValidateVisitReceptionTransition(ReceptionStatusWaiting, ReceptionStatusCompleted); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("WAITING -> COMPLETED error=%v", err)
	}
	if err := ValidateVisitReceptionTransition(ReceptionStatusInService, ReceptionStatusCompleted); err != nil {
		t.Fatalf("IN_SERVICE -> COMPLETED rejected: %v", err)
	}
}

func TestOrganizationStatusesAreBounded(t *testing.T) {
	store := AestheticStoreInput{StoreCode: "S", StoreName: "Store", ExternalStoreID: 1, Status: "DELETED"}
	if err := ValidateAestheticStore(store); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid store status error=%v", err)
	}
	start := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	ownership := CustomerOwnershipInput{CustomerID: 1, AestheticStoreID: 2, OwnershipType: "PRIMARY", EffectiveAt: start, Status: OwnershipStatusEnded}
	if err := ValidateCustomerOwnership(ownership); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ended ownership without end time error=%v", err)
	}
	schedule := EmployeeScheduleInput{AestheticStoreID: 1, ShiftDefinitionID: 2, ExternalEmployeeUserID: 3, ScheduleDate: "2026-08-16", ScheduledStart: start, ScheduledEnd: start.Add(time.Hour), Status: "ABSENT"}
	if err := ValidateEmployeeSchedule(schedule); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid employee schedule status error=%v", err)
	}
}
