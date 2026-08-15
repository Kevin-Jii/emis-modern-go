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
)

type organizationRouteRepository struct {
	aesthetic.Repository
	created  []string
	updated  []string
	timeline aesthetic.CustomerTimeline
}

func (r *organizationRouteRepository) CreateAestheticStore(_ context.Context, actor aesthetic.Actor, _ aesthetic.AestheticStoreInput) (aesthetic.AestheticStore, error) {
	r.created = append(r.created, "stores")
	return aesthetic.AestheticStore{ID: 1, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateCustomerOwnership(_ context.Context, actor aesthetic.Actor, _ aesthetic.CustomerOwnershipInput) (aesthetic.CustomerOwnership, error) {
	r.created = append(r.created, "customer-ownerships")
	return aesthetic.CustomerOwnership{ID: 2, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateCustomerServiceRelation(_ context.Context, actor aesthetic.Actor, _ aesthetic.CustomerServiceRelationInput) (aesthetic.CustomerServiceRelation, error) {
	r.created = append(r.created, "customer-service-relations")
	return aesthetic.CustomerServiceRelation{ID: 3, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateVisitReception(_ context.Context, actor aesthetic.Actor, _ aesthetic.VisitReceptionInput) (aesthetic.VisitReception, error) {
	r.created = append(r.created, "visit-receptions")
	return aesthetic.VisitReception{ID: 4, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateShiftDefinition(_ context.Context, actor aesthetic.Actor, _ aesthetic.ShiftDefinitionInput) (aesthetic.ShiftDefinition, error) {
	r.created = append(r.created, "shift-definitions")
	return aesthetic.ShiftDefinition{ID: 5, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) CreateEmployeeSchedule(_ context.Context, actor aesthetic.Actor, _ aesthetic.EmployeeScheduleInput) (aesthetic.EmployeeSchedule, error) {
	r.created = append(r.created, "employee-schedules")
	return aesthetic.EmployeeSchedule{ID: 6, ProjectID: actor.ProjectID, Version: 1}, nil
}
func (r *organizationRouteRepository) UpdateAestheticStore(_ context.Context, actor aesthetic.Actor, id, version int64, _ aesthetic.AestheticStoreInput) (aesthetic.AestheticStore, error) {
	r.updated = append(r.updated, "stores")
	return aesthetic.AestheticStore{ID: id, ProjectID: actor.ProjectID, Version: version + 1}, nil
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
		{"stores", `{"storeCode":"SH-1","storeName":"Clinic","externalStoreId":1}`},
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
	body := `{"storeCode":"SH-1","storeName":"Clinic","externalStoreId":1}`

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
		{"customer-service-relations/9", `{"customerId":1,"serviceStoreId":2,"businessType":"VISIT","servedAt":"2026-08-16T01:00:00Z"}`},
		{"visit-receptions/9", `{"receptionNo":"R-1","customerId":1,"customerServiceRelationId":2,"serviceStoreId":3,"externalReceptionistUserId":4,"arrivedAt":"2026-08-16T01:00:00Z"}`},
		{"shift-definitions/9", `{"aestheticStoreId":1,"shiftCode":"DAY","shiftName":"Day","startTime":"09:00","endTime":"18:00"}`},
		{"employee-schedules/9", `{"aestheticStoreId":1,"shiftDefinitionId":2,"externalEmployeeUserId":3,"scheduleDate":"2026-08-16","scheduledStart":"2026-08-16T01:00:00Z","scheduledEnd":"2026-08-16T09:00:00Z"}`},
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
