package aestheticapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/model"
)

type organizationRouteRepository struct {
	aesthetic.Repository
	created       []string
	updated       []string
	timeline      aesthetic.CustomerTimeline
	lastReception aesthetic.VisitReceptionInput
}

type scopedOrganizationRepository struct {
	*organizationRouteRepository
	scope         aesthetic.StoreAccessScope
	lookup        aesthetic.StoreScopeLookup
	listed        aesthetic.PageQuery
	transferCalls int
}

func (r *scopedOrganizationRepository) ResolveStoreAccessScope(_ context.Context, _ int64, lookup aesthetic.StoreScopeLookup) (aesthetic.StoreAccessScope, error) {
	r.lookup = lookup
	return r.scope, nil
}
func (r *scopedOrganizationRepository) List(_ context.Context, _ int64, _ string, query aesthetic.PageQuery) (aesthetic.Page, error) {
	r.listed = query
	return aesthetic.Page{Items: []map[string]any{}, Page: 1, PageSize: 20}, nil
}
func (r *scopedOrganizationRepository) TransferCustomerServiceAssignments(_ context.Context, actor aesthetic.Actor, _ string, input aesthetic.CustomerServiceAssignmentTransferInput) (aesthetic.CustomerServiceAssignmentTransfer, error) {
	r.transferCalls++
	return aesthetic.CustomerServiceAssignmentTransfer{TransferBatchID: 1, ProjectID: actor.ProjectID, OwnershipStoreID: input.OwnershipStoreID, Status: "COMPLETED", Version: 1}, nil
}

func (r *organizationRouteRepository) CreateAestheticStore(_ context.Context, actor aesthetic.Actor, _ aesthetic.AestheticStoreInput) (aesthetic.AestheticStore, error) {
	r.created = append(r.created, "stores")
	return aesthetic.AestheticStore{ID: 1, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreatePlatformStoreMapping(_ context.Context, actor aesthetic.Actor, _ aesthetic.PlatformStoreMappingInput) (aesthetic.PlatformStoreMapping, error) {
	r.created = append(r.created, "platform-store-mappings")
	return aesthetic.PlatformStoreMapping{ID: 7, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateCustomerOwnership(_ context.Context, actor aesthetic.Actor, _ aesthetic.CustomerOwnershipInput) (aesthetic.CustomerOwnership, error) {
	r.created = append(r.created, "customer-ownerships")
	return aesthetic.CustomerOwnership{ID: 2, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateCustomerServiceRelation(_ context.Context, actor aesthetic.Actor, _ aesthetic.CustomerServiceRelationInput) (aesthetic.CustomerServiceRelation, error) {
	r.created = append(r.created, "customer-service-relations")
	return aesthetic.CustomerServiceRelation{ID: 3, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateVisitReception(_ context.Context, actor aesthetic.Actor, input aesthetic.VisitReceptionInput) (aesthetic.VisitReception, error) {
	r.created = append(r.created, "visit-receptions")
	r.lastReception = input
	return aesthetic.VisitReception{ID: 4, ProjectID: actor.ProjectID, CustomerServiceRelationID: 44, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateShiftDefinition(_ context.Context, actor aesthetic.Actor, _ aesthetic.ShiftDefinitionInput) (aesthetic.ShiftDefinition, error) {
	r.created = append(r.created, "shift-definitions")
	return aesthetic.ShiftDefinition{ID: 5, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateEmployeeSchedule(_ context.Context, actor aesthetic.Actor, _ aesthetic.EmployeeScheduleInput) (aesthetic.EmployeeSchedule, error) {
	r.created = append(r.created, "employee-schedules")
	return aesthetic.EmployeeSchedule{ID: 6, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateOrganization(_ context.Context, actor aesthetic.Actor, _ aesthetic.OrganizationInput) (aesthetic.Organization, error) {
	r.created = append(r.created, "organizations")
	return aesthetic.Organization{ID: 10, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateAestheticDepartment(_ context.Context, actor aesthetic.Actor, _ aesthetic.AestheticDepartmentInput) (aesthetic.AestheticDepartment, error) {
	r.created = append(r.created, "departments")
	return aesthetic.AestheticDepartment{ID: 11, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateAestheticEmployee(_ context.Context, actor aesthetic.Actor, _ aesthetic.AestheticEmployeeInput) (aesthetic.AestheticEmployee, error) {
	r.created = append(r.created, "employees")
	return aesthetic.AestheticEmployee{ID: 12, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateCustomerServiceAssignment(_ context.Context, actor aesthetic.Actor, _ aesthetic.CustomerServiceAssignmentInput) (aesthetic.CustomerServiceAssignment, error) {
	r.created = append(r.created, "customer-service-assignments")
	return aesthetic.CustomerServiceAssignment{ID: 13, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateDepartmentSchedule(_ context.Context, actor aesthetic.Actor, _ aesthetic.DepartmentScheduleInput) (aesthetic.DepartmentSchedule, error) {
	r.created = append(r.created, "department-schedules")
	return aesthetic.DepartmentSchedule{ID: 14, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) UpdateAestheticStore(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.AestheticStoreInput) (aesthetic.AestheticStore, error) {
	r.updated = append(r.updated, "stores")
	return aesthetic.AestheticStore{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdatePlatformStoreMapping(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.PlatformStoreMappingInput) (aesthetic.PlatformStoreMapping, error) {
	r.updated = append(r.updated, "platform-store-mappings")
	return aesthetic.PlatformStoreMapping{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateCustomerOwnership(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.CustomerOwnershipInput) (aesthetic.CustomerOwnership, error) {
	r.updated = append(r.updated, "customer-ownerships")
	return aesthetic.CustomerOwnership{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateCustomerServiceRelation(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.CustomerServiceRelationInput) (aesthetic.CustomerServiceRelation, error) {
	r.updated = append(r.updated, "customer-service-relations")
	return aesthetic.CustomerServiceRelation{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateVisitReception(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.VisitReceptionInput) (aesthetic.VisitReception, error) {
	r.updated = append(r.updated, "visit-receptions")
	return aesthetic.VisitReception{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateShiftDefinition(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.ShiftDefinitionInput) (aesthetic.ShiftDefinition, error) {
	r.updated = append(r.updated, "shift-definitions")
	return aesthetic.ShiftDefinition{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateEmployeeSchedule(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.EmployeeScheduleInput) (aesthetic.EmployeeSchedule, error) {
	r.updated = append(r.updated, "employee-schedules")
	return aesthetic.EmployeeSchedule{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateOrganization(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.OrganizationInput) (aesthetic.Organization, error) {
	r.updated = append(r.updated, "organizations")
	return aesthetic.Organization{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateAestheticDepartment(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.AestheticDepartmentInput) (aesthetic.AestheticDepartment, error) {
	r.updated = append(r.updated, "departments")
	return aesthetic.AestheticDepartment{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateAestheticEmployee(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.AestheticEmployeeInput) (aesthetic.AestheticEmployee, error) {
	r.updated = append(r.updated, "employees")
	return aesthetic.AestheticEmployee{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateCustomerServiceAssignment(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.CustomerServiceAssignmentInput) (aesthetic.CustomerServiceAssignment, error) {
	r.updated = append(r.updated, "customer-service-assignments")
	return aesthetic.CustomerServiceAssignment{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) UpdateDepartmentSchedule(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.DepartmentScheduleInput) (aesthetic.DepartmentSchedule, error) {
	r.updated = append(r.updated, "department-schedules")
	return aesthetic.DepartmentSchedule{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
}
func (r *organizationRouteRepository) CustomerTimeline(_ context.Context, projectID, customerID int64) (aesthetic.CustomerTimeline, error) {
	value := r.timeline
	value.ProjectID = projectID
	value.CustomerID = customerID
	return value, nil
}

func TestOrganizationCreateRoutesDispatchToRepository(t *testing.T) {
	repository := &organizationRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	tests := []struct {
		resource string
		body     string
	}{
		{"stores", `{"storeName":"Clinic"}`},
		{"organizations", `{"organizationName":"Group","organizationType":"GROUP"}`},
		{"departments", `{"organizationId":1,"aestheticStoreId":1,"departmentName":"Care","departmentType":"CUSTOMER_SERVICE"}`},
		{"employees", `{"organizationId":1,"aestheticStoreId":1,"aestheticDepartmentId":1,"platformUserId":7,"employeeName":"Wang","positionType":"STEWARD"}`},
		{"customer-service-assignments", `{"customerId":1,"customerOwnershipId":1,"ownershipStoreId":1,"aestheticEmployeeId":1,"serviceRole":"STEWARD","isPrimary":true,"effectiveAt":"2026-08-16T01:00:00Z"}`},
		{"department-schedules", `{"aestheticStoreId":1,"aestheticDepartmentId":1,"shiftDefinitionId":1,"scheduleDate":"2026-08-16","requiredStaffCount":2}`},
		{"platform-store-mappings", `{"aestheticStoreId":1,"platformStoreId":501,"platformOrgId":601,"platformDepartmentId":701}`},
		{"customer-ownerships", `{"customerId":1,"aestheticStoreId":2,"ownershipType":"PRIMARY","effectiveAt":"2026-08-16T01:00:00Z"}`},
		{"customer-service-relations", `{"customerId":1,"serviceStoreId":2,"businessType":"VISIT","servedAt":"2026-08-16T01:00:00Z"}`},
		{"visit-receptions", `{"receptionNo":"R-1","customerId":1,"customerServiceRelationId":2,"serviceStoreId":3,"externalReceptionistUserId":4,"arrivedAt":"2026-08-16T01:00:00Z"}`},
		{"shift-definitions", `{"aestheticStoreId":1,"shiftCode":"DAY","shiftName":"Day","startTime":"09:00","endTime":"18:00"}`},
		{"employee-schedules", `{"aestheticStoreId":1,"shiftDefinitionId":2,"externalEmployeeUserId":3,"scheduleDate":"2026-08-16","scheduledStart":"2026-08-16T01:00:00Z","scheduledEnd":"2026-08-16T09:00:00Z"}`},
	}
	for _, test := range tests {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/"+test.resource, strings.NewReader(test.body))
		request.Header.Set("Authorization", "Bearer valid")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusCreated || response.Header().Get("ETag") != `"1"` {
			t.Fatalf("%s status=%d etag=%q body=%s", test.resource, response.Code, response.Header().Get("ETag"), response.Body.String())
		}
	}
	if len(repository.created) != len(tests) {
		t.Fatalf("created=%v", repository.created)
	}
}

func TestOrganizationUpdateRequiresIfMatchAndReturnsNewETag(t *testing.T) {
	repository := &organizationRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	body := `{"storeName":"Clinic"}`

	request := httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/aesthetic/stores/9", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusPreconditionRequired || len(repository.updated) != 0 {
		t.Fatalf("missing If-Match status=%d updates=%v", response.Code, repository.updated)
	}

	request = httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/aesthetic/stores/9", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer valid")
	request.Header.Set("If-Match", `"3"`)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("ETag") != `"4"` || len(repository.updated) != 1 {
		t.Fatalf("status=%d etag=%q updates=%v body=%s", response.Code, response.Header().Get("ETag"), repository.updated, response.Body.String())
	}
}

func TestAllOrganizationUpdateRoutesDispatchWithVersion(t *testing.T) {
	repository := &organizationRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	tests := []struct {
		path string
		body string
	}{
		{"customer-ownerships/9", `{"customerId":1,"aestheticStoreId":2,"ownershipType":"PRIMARY","effectiveAt":"2026-08-16T01:00:00Z"}`},
		{"platform-store-mappings/9", `{"aestheticStoreId":1,"platformStoreId":501,"platformOrgId":601,"platformDepartmentId":701}`},
		{"customer-service-relations/9", `{"customerId":1,"serviceStoreId":2,"businessType":"VISIT","servedAt":"2026-08-16T01:00:00Z"}`},
		{"visit-receptions/9", `{"receptionNo":"R-1","customerId":1,"customerServiceRelationId":2,"serviceStoreId":3,"externalReceptionistUserId":4,"arrivedAt":"2026-08-16T01:00:00Z"}`},
		{"shift-definitions/9", `{"aestheticStoreId":1,"shiftCode":"DAY","shiftName":"Day","startTime":"09:00","endTime":"18:00"}`},
		{"employee-schedules/9", `{"aestheticStoreId":1,"shiftDefinitionId":2,"externalEmployeeUserId":3,"scheduleDate":"2026-08-16","scheduledStart":"2026-08-16T01:00:00Z","scheduledEnd":"2026-08-16T09:00:00Z"}`},
		{"organizations/9", `{"organizationName":"Group","organizationType":"GROUP"}`},
		{"departments/9", `{"organizationId":1,"aestheticStoreId":1,"departmentName":"Care","departmentType":"CUSTOMER_SERVICE"}`},
		{"employees/9", `{"organizationId":1,"aestheticStoreId":1,"aestheticDepartmentId":1,"platformUserId":7,"employeeName":"Wang","positionType":"STEWARD"}`},
		{"customer-service-assignments/9", `{"customerId":1,"customerOwnershipId":1,"ownershipStoreId":1,"aestheticEmployeeId":1,"serviceRole":"STEWARD","isPrimary":true,"effectiveAt":"2026-08-16T01:00:00Z"}`},
		{"department-schedules/9", `{"aestheticStoreId":1,"aestheticDepartmentId":1,"shiftDefinitionId":1,"scheduleDate":"2026-08-16","requiredStaffCount":2}`},
	}
	for _, test := range tests {
		request := httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/aesthetic/"+test.path, strings.NewReader(test.body))
		request.Header.Set("Authorization", "Bearer valid")
		request.Header.Set("If-Match", `"3"`)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Header().Get("ETag") != `"4"` {
			t.Fatalf("%s status=%d etag=%q body=%s", test.path, response.Code, response.Header().Get("ETag"), response.Body.String())
		}
	}
	if len(repository.updated) != len(tests) {
		t.Fatalf("updated=%v", repository.updated)
	}
}

func TestCustomerTimelineReturnsTypedRealEvents(t *testing.T) {
	occurredAt := time.Date(2026, 8, 16, 1, 0, 0, 0, time.UTC)
	repository := &organizationRouteRepository{timeline: aesthetic.CustomerTimeline{Items: []aesthetic.CustomerTimelineItem{{EventType: "ORDER", EventID: 7, OccurredAt: occurredAt, Title: "Order O-1", Status: "PAID"}}}}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/customers/99/timeline", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Data aesthetic.CustomerTimeline `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.ProjectID != 12 || payload.Data.CustomerID != 99 || len(payload.Data.Items) != 1 || payload.Data.Items[0].EventType != "ORDER" {
		t.Fatalf("timeline=%+v", payload.Data)
	}
}

func TestDepartmentScopeFiltersListsAndDeniesOutOfScopeWrites(t *testing.T) {
	repository := &scopedOrganizationRepository{organizationRouteRepository: &organizationRouteRepository{}, scope: aesthetic.StoreAccessScope{StoreIDs: []int64{2}}}
	verifier := &fakeVerifier{user: model.User{ID: 7, DeptID: 21, ProjectRoles: map[int64][]string{12: {"staff"}}, ProjectPermissions: map[int64][]string{12: {"12:AESTHETIC_CUSTOMER:*"}}, ProjectDataScopes: map[int64][]model.DataScopeGrant{12: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{21}}}}}}
	handler := New(aesthetic.NewService(repository), verifier)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/departments", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.listed.StoreScope == nil || !repository.listed.StoreScope.Allows(2) || len(repository.lookup.PlatformDepartmentIDs) != 1 || repository.lookup.PlatformDepartmentIDs[0] != 21 {
		t.Fatalf("status=%d scope=%+v lookup=%+v body=%s", response.Code, repository.listed.StoreScope, repository.lookup, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/departments", strings.NewReader(`{"organizationId":1,"aestheticStoreId":3,"departmentName":"Care","departmentType":"CUSTOMER_SERVICE"}`))
	request.Header.Set("Authorization", "Bearer valid")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "DATA_SCOPE_DENIED") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSelfScopeUsesPlatformUserAndAllowsOwnStoreTransfer(t *testing.T) {
	repository := &scopedOrganizationRepository{organizationRouteRepository: &organizationRouteRepository{}, scope: aesthetic.StoreAccessScope{StoreIDs: []int64{2}}}
	verifier := &fakeVerifier{user: model.User{ID: 7, ProjectRoles: map[int64][]string{12: {"steward"}}, ProjectPermissions: map[int64][]string{12: {"12:AESTHETIC_CUSTOMER:*"}}, ProjectDataScopes: map[int64][]model.DataScopeGrant{12: {{Scope: "SELF"}}}}}
	handler := New(aesthetic.NewService(repository), verifier)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/customer-service-assignments/transfers", strings.NewReader(`{"fromEmployeeId":1,"toEmployeeId":2,"ownershipStoreId":2,"effectiveAt":"2026-08-16T01:00:00Z","reason":"leave"}`))
	request.Header.Set("Authorization", "Bearer valid")
	request.Header.Set("Idempotency-Key", "transfer-1")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.transferCalls != 1 || !repository.lookup.IncludeSelf || repository.lookup.PlatformUserID != 7 {
		t.Fatalf("status=%d calls=%d lookup=%+v body=%s", response.Code, repository.transferCalls, repository.lookup, response.Body.String())
	}
}

func TestAllScopeDoesNotApplyStoreFilter(t *testing.T) {
	repository := &scopedOrganizationRepository{organizationRouteRepository: &organizationRouteRepository{}, scope: aesthetic.StoreAccessScope{StoreIDs: []int64{}}}
	verifier := &fakeVerifier{user: model.User{ID: 7, ProjectRoles: map[int64][]string{12: {"manager"}}, ProjectPermissions: map[int64][]string{12: {"12:AESTHETIC_CUSTOMER:*"}}, ProjectDataScopes: map[int64][]model.DataScopeGrant{12: {{Scope: "ALL"}}}}}
	handler := New(aesthetic.NewService(repository), verifier)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/departments", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.listed.StoreScope != nil || repository.lookup.PlatformUserID != 0 {
		t.Fatalf("status=%d query=%+v lookup=%+v", response.Code, repository.listed, repository.lookup)
	}
}

func TestVisitReceptionRouteAllowsAtomicRelationCreationInput(t *testing.T) {
	repository := &organizationRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/visit-receptions", strings.NewReader(`{"receptionNo":"R-2","customerId":1,"customerOwnershipId":2,"ownershipStoreId":3,"serviceStoreId":4,"externalReceptionistUserId":7,"arrivedAt":"2026-08-16T01:00:00Z"}`))
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.lastReception.CustomerServiceRelationID != 0 || repository.lastReception.CustomerOwnershipID != 2 || repository.lastReception.OwnershipStoreID != 3 {
		t.Fatalf("status=%d input=%+v body=%s", response.Code, repository.lastReception, response.Body.String())
	}
}
