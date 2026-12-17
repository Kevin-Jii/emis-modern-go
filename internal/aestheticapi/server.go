// Package aestheticapi exposes the independent aesthetic service over HTTP.
package aestheticapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/model"
)

const maxRequestBytes = 1 << 20

type Server struct {
	service  *aesthetic.Service
	verifier identity.Verifier
}

type responseEnvelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details"`
}

type transitionInput struct {
	Status  string `json:"status"`
	Outcome string `json:"outcome,omitempty"`
}

func New(service *aesthetic.Service, verifier identity.Verifier) http.Handler {
	return NewWithRuntime(service, verifier, RuntimeOptions{})
}

// NewWithRuntime configures operational dependencies used by readiness,
// request logging, and service metrics.
func NewWithRuntime(service *aesthetic.Service, verifier identity.Verifier, options RuntimeOptions) http.Handler {
	if service == nil {
		service = aesthetic.NewService()
	}
	server := &Server{service: service, verifier: verifier}
	runtime := newHTTPRuntime(options)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /readyz", runtime.ready)
	mux.HandleFunc("GET /metrics", runtime.serveMetrics)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/bootstrap", server.bootstrap)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/dashboard", server.dashboard)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/reports/summary", server.reportSummary)
	for _, resource := range []string{"customers", "catalog", "packages", "customer-packages", "resources", "work-schedules", "appointments", "consultations", "treatment-plans", "orders", "payments", "treatments", "consent-templates", "consents", "followups", "imports", "organizations", "stores", "platform-store-mappings", "departments", "employees", "customer-ownerships", "customer-service-relations", "customer-service-assignments", "visit-receptions", "shift-definitions", "employee-schedules", "department-schedules", "daily-close-reopen-requests"} {
		mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/"+resource, server.list(resource))
	}
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/stores", server.createOrganizationResource("stores"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/stores/{storeId}", server.updateOrganizationResource("stores", "storeId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/platform-store-mappings", server.createOrganizationResource("platform-store-mappings"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/platform-store-mappings/{mappingId}", server.updateOrganizationResource("platform-store-mappings", "mappingId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/customer-ownerships", server.createOrganizationResource("customer-ownerships"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/customer-ownerships/{ownershipId}", server.updateOrganizationResource("customer-ownerships", "ownershipId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/customer-service-relations", server.createOrganizationResource("customer-service-relations"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/customer-service-relations/{serviceRelationId}", server.updateOrganizationResource("customer-service-relations", "serviceRelationId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/visit-receptions", server.createOrganizationResource("visit-receptions"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/visit-receptions/{receptionId}", server.updateOrganizationResource("visit-receptions", "receptionId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/shift-definitions", server.createOrganizationResource("shift-definitions"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/shift-definitions/{shiftDefinitionId}", server.updateOrganizationResource("shift-definitions", "shiftDefinitionId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/employee-schedules", server.createOrganizationResource("employee-schedules"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/employee-schedules/{employeeScheduleId}", server.updateOrganizationResource("employee-schedules", "employeeScheduleId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/organizations", server.createOrganizationResource("organizations"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/organizations/{organizationId}", server.updateOrganizationResource("organizations", "organizationId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/departments", server.createOrganizationResource("departments"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/departments/{departmentId}", server.updateOrganizationResource("departments", "departmentId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/employees", server.createOrganizationResource("employees"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/employees/{employeeId}", server.updateOrganizationResource("employees", "employeeId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/customer-service-assignments", server.createOrganizationResource("customer-service-assignments"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/customer-service-assignments/{assignmentId}", server.updateOrganizationResource("customer-service-assignments", "assignmentId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/department-schedules", server.createOrganizationResource("department-schedules"))
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/department-schedules/{departmentScheduleId}", server.updateOrganizationResource("department-schedules", "departmentScheduleId"))
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/customer-ownerships/transfers", server.transferCustomerOwnership)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/customer-service-assignments/transfers", server.transferCustomerServiceAssignments)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/customers", server.createCustomer)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/customers/{customerId}", server.getCustomer)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/customers/{customerId}/timeline", server.customerTimeline)
	mux.HandleFunc("PUT /api/v1/projects/{projectId}/aesthetic/customers/{customerId}", server.updateCustomer)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/catalog/items", server.createCatalogItem)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/packages", server.createPackage)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/resources", server.createResource)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/work-schedules", server.createWorkSchedule)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/appointments", server.createAppointment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/appointments/{appointmentId}/transitions", server.transitionAppointment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/consultations", server.createConsultation)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/consultations/{consultationId}/transitions", server.transitionConsultation)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/treatment-plans", server.createTreatmentPlan)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/treatment-plans/{treatmentPlanId}/transitions", server.transitionTreatmentPlan)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/orders", server.createOrder)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/orders/{orderId}/transitions", server.transitionOrder)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/orders/{orderId}/payments/offline", server.confirmOfflinePayment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/payments/{paymentId}/refunds", server.refundPayment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/treatments", server.createTreatment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/treatments/{treatmentId}/signatures", server.signTreatment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/treatments/{treatmentId}/corrections", server.correctTreatment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/treatments/{treatmentId}/attachments", server.attachTreatment)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/consent-templates", server.createConsentTemplate)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/consents/signatures", server.signConsent)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/followups", server.createFollowUp)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/followups/{followUpId}/transitions", server.transitionFollowUp)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/daily-closes", server.closeDay)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/daily-closes/{businessDate}", server.getDailyClose)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/daily-closes/{dailyClosureId}/reopen-requests", server.requestDailyCloseReopen)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/daily-closes/reopen-requests/{reopenRequestId}/approve", server.approveDailyCloseReopen)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/imports/preview", server.previewImport)
	mux.HandleFunc("POST /api/v1/projects/{projectId}/aesthetic/imports/{importJobId}/commit", server.commitImport)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/imports/{importJobId}/errors", server.listImportErrors)
	return runtime.wrap(httpresponse.Middleware(mux))
}

func (s *Server) list(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := s.requestPrincipal(w, r)
		if !ok || !s.repositoryAvailable(w) {
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		customerID, _ := strconv.ParseInt(r.URL.Query().Get("customerId"), 10, 64)
		storeID, _ := strconv.ParseInt(r.URL.Query().Get("aestheticStoreId"), 10, 64)
		departmentID, _ := strconv.ParseInt(r.URL.Query().Get("aestheticDepartmentId"), 10, 64)
		employeeID, _ := strconv.ParseInt(r.URL.Query().Get("aestheticEmployeeId"), 10, 64)
		organizationID, _ := strconv.ParseInt(r.URL.Query().Get("organizationId"), 10, 64)
		var storeScope *aesthetic.StoreAccessScope
		if organizationScopedResource(resource) {
			scope, allowed := s.storeAccessScope(w, r.Context(), principal)
			if !allowed {
				return
			}
			if !scope.Unrestricted() {
				storeScope = &scope
			}
		}
		value, err := s.service.ListOrganization(r.Context(), principal.projectID, resource, aesthetic.PageQuery{
			Page: page, PageSize: pageSize, Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"),
			Source: r.URL.Query().Get("source"), StartDate: r.URL.Query().Get("startDate"), EndDate: r.URL.Query().Get("endDate"), CustomerID: customerID,
			AestheticStoreID: storeID, AestheticDepartmentID: departmentID, AestheticEmployeeID: employeeID, OrganizationID: organizationID, StoreScope: storeScope,
		})
		value.Permissions = permissionsForModule(principal.user, principal.projectID, moduleForResource(resource), false)
		s.writeResult(w, http.StatusOK, value, 0, err)
	}
}

func (s *Server) createOrganizationResource(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := s.requestPrincipal(w, r)
		if !ok || !s.repositoryAvailable(w) {
			return
		}
		actor := principal.actor
		switch resource {
		case "organizations":
			if !s.authorizeOrganizationWrite(w, r.Context(), principal) {
				return
			}
			var input aesthetic.OrganizationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			value, err := s.service.CreateOrganization(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "stores":
			var input aesthetic.AestheticStoreInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeOrganizationWrite(w, r.Context(), principal) {
				return
			}
			value, err := s.service.CreateAestheticStore(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "platform-store-mappings":
			var input aesthetic.PlatformStoreMappingInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreatePlatformStoreMapping(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "customer-ownerships":
			var input aesthetic.CustomerOwnershipInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateCustomerOwnership(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "customer-service-relations":
			var input aesthetic.CustomerServiceRelationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.CreateCustomerServiceRelation(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "visit-receptions":
			var input aesthetic.VisitReceptionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID) {
				return
			}
			value, err := s.service.CreateVisitReception(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "shift-definitions":
			var input aesthetic.ShiftDefinitionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateShiftDefinition(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "employee-schedules":
			var input aesthetic.EmployeeScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateEmployeeSchedule(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "departments":
			var input aesthetic.AestheticDepartmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateAestheticDepartment(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "employees":
			var input aesthetic.AestheticEmployeeInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateAestheticEmployee(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "customer-service-assignments":
			var input aesthetic.CustomerServiceAssignmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.CreateCustomerServiceAssignment(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "department-schedules":
			var input aesthetic.DepartmentScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateDepartmentSchedule(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		default:
			writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "资源不存在")
		}
	}
}

func (s *Server) updateOrganizationResource(resource, idKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := s.requestPrincipal(w, r)
		if !ok || !s.repositoryAvailable(w) {
			return
		}
		actor := principal.actor
		id, ok := pathID(w, r, idKey)
		if !ok {
			return
		}
		version, ok := ifMatch(w, r)
		if !ok {
			return
		}
		switch resource {
		case "organizations":
			if !s.authorizeOrganizationWrite(w, r.Context(), principal) {
				return
			}
			var input aesthetic.OrganizationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			value, err := s.service.UpdateOrganization(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "stores":
			if !s.authorizeStoreWrite(w, r.Context(), principal, id) {
				return
			}
			var input aesthetic.AestheticStoreInput
			if !decodeRequest(w, r, &input) {
				return
			}
			value, err := s.service.UpdateAestheticStore(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "platform-store-mappings":
			var input aesthetic.PlatformStoreMappingInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdatePlatformStoreMapping(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "customer-ownerships":
			var input aesthetic.CustomerOwnershipInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateCustomerOwnership(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "customer-service-relations":
			var input aesthetic.CustomerServiceRelationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.UpdateCustomerServiceRelation(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "visit-receptions":
			var input aesthetic.VisitReceptionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID) {
				return
			}
			value, err := s.service.UpdateVisitReception(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "shift-definitions":
			var input aesthetic.ShiftDefinitionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateShiftDefinition(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "employee-schedules":
			var input aesthetic.EmployeeScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateEmployeeSchedule(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "departments":
			var input aesthetic.AestheticDepartmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateAestheticDepartment(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "employees":
			var input aesthetic.AestheticEmployeeInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateAestheticEmployee(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "customer-service-assignments":
			var input aesthetic.CustomerServiceAssignmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.UpdateCustomerServiceAssignment(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "department-schedules":
			var input aesthetic.DepartmentScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateDepartmentSchedule(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		default:
			writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "资源不存在")
		}
	}
}

func (s *Server) transferCustomerOwnership(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.CustomerOwnershipTransferInput
	if !decodeRequest(w, r, &input) {
		return
	}
	resolver, ok := s.service.Repository().(aesthetic.CustomerOwnershipStoreResolver)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "SCOPE_RESOLVER_UNAVAILABLE", "客户归属范围服务暂时不可用")
		return
	}
	sourceStoreID, err := resolver.ResolveCustomerOwnershipStore(r.Context(), principal.projectID, input.CurrentOwnershipID)
	if err != nil {
		s.handleError(w, err)
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, sourceStoreID, input.DestinationStoreID) {
		return
	}
	value, err := s.service.TransferCustomerOwnership(r.Context(), principal.actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Current.Version, err)
}

func (s *Server) transferCustomerServiceAssignments(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var input aesthetic.CustomerServiceAssignmentTransferInput
	if !decodeRequest(w, r, &input) {
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, input.OwnershipStoreID) {
		return
	}
	value, err := s.service.TransferCustomerServiceAssignments(r.Context(), principal.actor, key, input)
	status := http.StatusCreated
	if value.IdempotentReplay {
		status = http.StatusOK
	}
	s.writeResult(w, status, value, value.Version, err)
}

func organizationScopedResource(resource string) bool {
	switch resource {
	case "customers", "organizations", "stores", "platform-store-mappings", "departments", "employees", "customer-ownerships", "customer-service-relations", "customer-service-assignments", "visit-receptions", "shift-definitions", "employee-schedules", "department-schedules", "resources", "work-schedules", "appointments":
		return true
	default:
		return false
	}
}

func (s *Server) storeAccessScope(w http.ResponseWriter, ctx context.Context, principal requestPrincipal) (aesthetic.StoreAccessScope, bool) {
	if principal.user.ProjectAdmins[0] || principal.user.ProjectAdmins[principal.projectID] {
		return aesthetic.StoreAccessScope{}, true
	}
	// Older platform tokens did not carry data-scope claims. Preserve their
	// existing project-level behavior; once the claim map is present, even an
	// empty project grant is intentionally deny-by-default.
	if principal.user.ProjectDataScopes == nil {
		return aesthetic.StoreAccessScope{}, true
	}
	lookup := aesthetic.StoreScopeLookup{PlatformUserID: principal.user.ID}
	for _, grant := range principal.user.ProjectDataScopes[principal.projectID] {
		switch strings.ToUpper(strings.TrimSpace(grant.Scope)) {
		case "ALL":
			return aesthetic.StoreAccessScope{}, true
		case "SELF":
			lookup.IncludeSelf = true
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			lookup.PlatformDepartmentIDs = append(lookup.PlatformDepartmentIDs, grant.DepartmentIDs...)
			if len(grant.DepartmentIDs) == 0 && principal.user.DeptID > 0 {
				lookup.PlatformDepartmentIDs = append(lookup.PlatformDepartmentIDs, principal.user.DeptID)
			}
		}
	}
	resolver, ok := s.service.Repository().(aesthetic.StoreScopeResolver)
	if !ok {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "无法解析当前用户的门店数据范围")
		return aesthetic.StoreAccessScope{}, false
	}
	scope, err := resolver.ResolveStoreAccessScope(ctx, principal.projectID, lookup)
	if err != nil {
		s.handleError(w, err)
		return aesthetic.StoreAccessScope{}, false
	}
	return scope, true
}

func (s *Server) authorizeOrganizationWrite(w http.ResponseWriter, ctx context.Context, principal requestPrincipal) bool {
	scope, ok := s.storeAccessScope(w, ctx, principal)
	if !ok {
		return false
	}
	if !scope.Unrestricted() {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前数据范围不能维护机构或新增门店")
		return false
	}
	return true
}

func (s *Server) authorizeStoreWrite(w http.ResponseWriter, ctx context.Context, principal requestPrincipal, storeIDs ...int64) bool {
	scope, ok := s.storeAccessScope(w, ctx, principal)
	if !ok {
		return false
	}
	for _, storeID := range storeIDs {
		if storeID > 0 && !scope.Allows(storeID) {
			writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "目标门店不在当前数据权限范围内")
			return false
		}
	}
	return true
}

func (s *Server) authorizeAppointmentWrite(w http.ResponseWriter, ctx context.Context, principal requestPrincipal, appointmentID int64) bool {
	scope, ok := s.storeAccessScope(w, ctx, principal)
	if !ok {
		return false
	}
	if scope.Unrestricted() {
		return true
	}
	resolver, ok := s.service.Repository().(aesthetic.AppointmentStoreResolver)
	if !ok {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "无法解析预约所属门店")
		return false
	}
	storeID, err := resolver.ResolveAppointmentStore(ctx, principal.projectID, appointmentID)
	if err != nil {
		s.handleError(w, err)
		return false
	}
	if !scope.Allows(storeID) {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "预约不在当前门店数据权限范围内")
		return false
	}
	return true
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	value, err := s.service.Repository().Dashboard(r.Context(), principal.projectID)
	if err == nil {
		value["permissions"] = permissionsForModule(principal.user, principal.projectID, "AESTHETIC_REPORT", true)
	}
	s.writeResult(w, http.StatusOK, value, 0, err)
}

func (s *Server) reportSummary(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	value, err := s.service.Repository().ReportSummary(r.Context(), principal.projectID, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	value.Permissions = permissionsForModule(principal.user, principal.projectID, "AESTHETIC_REPORT", true)
	s.writeResult(w, http.StatusOK, value, 0, err)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, responseEnvelope{Data: map[string]string{"status": "ok", "service": "aesthetic"}})
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	projectID, _, _, ok := s.requestActor(w, r)
	if !ok {
		return
	}
	result, err := s.service.Bootstrap(r.Context(), projectID)
	if err != nil {
		s.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, responseEnvelope{Data: result})
}

func (s *Server) createCustomer(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.CustomerInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateCustomer(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) getCustomer(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "customerId")
	if !ok {
		return
	}
	value, err := s.service.Repository().GetCustomer(r.Context(), actor, id)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) customerTimeline(w http.ResponseWriter, r *http.Request) {
	projectID, _, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "customerId")
	if !ok {
		return
	}
	value, err := s.service.CustomerTimeline(r.Context(), projectID, id)
	s.writeResult(w, http.StatusOK, value, 0, err)
}

func (s *Server) updateCustomer(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "customerId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.CustomerInput
	if !decodeRequest(w, r, &input) {
		return
	}
	input.Version = version
	value, err := s.service.Repository().UpdateCustomer(r.Context(), actor, id, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) createCatalogItem(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.CatalogItemInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateCatalogItem(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) createPackage(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.PackageInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreatePackage(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) createResource(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.ResourceInput
	if !decodeRequest(w, r, &input) {
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
		return
	}
	value, err := s.service.Repository().CreateResource(r.Context(), principal.actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) createWorkSchedule(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.WorkScheduleInput
	if !decodeRequest(w, r, &input) {
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
		return
	}
	value, err := s.service.Repository().CreateWorkSchedule(r.Context(), principal.actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) createAppointment(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.AppointmentInput
	if !decodeRequest(w, r, &input) {
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID) {
		return
	}
	value, err := s.service.Repository().CreateAppointment(r.Context(), principal.actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) transitionAppointment(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "appointmentId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input transitionInput
	if !decodeRequest(w, r, &input) {
		return
	}
	if !s.authorizeAppointmentWrite(w, r.Context(), principal, id) {
		return
	}
	value, err := s.service.Repository().TransitionAppointment(r.Context(), principal.actor, id, version, input.Status)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) createConsultation(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.ConsultationInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateConsultation(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) transitionConsultation(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "consultationId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input transitionInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().TransitionConsultation(r.Context(), actor, id, version, input.Status)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) createTreatmentPlan(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.ConsultationPlanInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateConsultationPlan(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) transitionTreatmentPlan(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "treatmentPlanId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input transitionInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().TransitionConsultationPlan(r.Context(), actor, id, version, input.Status)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.OrderInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateOrder(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) transitionOrder(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "orderId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input transitionInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().TransitionOrder(r.Context(), actor, id, version, input.Status)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) confirmOfflinePayment(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "orderId")
	if !ok {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var input aesthetic.OfflinePaymentInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().ConfirmOfflinePayment(r.Context(), actor, id, key, input)
	status := http.StatusCreated
	if value.IdempotentReplay {
		status = http.StatusOK
	}
	s.writeResult(w, status, value, value.Version, err)
}

func (s *Server) refundPayment(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "paymentId")
	if !ok {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var input aesthetic.RefundInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().RefundPayment(r.Context(), actor, id, key, input)
	status := http.StatusCreated
	if value.IdempotentReplay {
		status = http.StatusOK
	}
	s.writeResult(w, status, value, value.Version, err)
}

func (s *Server) createTreatment(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.TreatmentInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateTreatment(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) signTreatment(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "treatmentId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.SignatureEvidence
	if !decodeRequest(w, r, &input) {
		return
	}
	input.SignerUserID = actor.UserID
	if strings.TrimSpace(input.SignerName) == "" {
		input.SignerName = actor.Name
	}
	if input.SignedAt.IsZero() {
		input.SignedAt = time.Now().UTC()
	}
	input.IPAddress = clientIP(r)
	input.UserAgent = r.UserAgent()
	value, err := s.service.Repository().SignTreatment(r.Context(), actor, id, version, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) correctTreatment(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "treatmentId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.TreatmentCorrectionInput
	if !decodeRequest(w, r, &input) {
		return
	}
	input.Version = version
	value, err := s.service.Repository().CorrectTreatment(r.Context(), actor, id, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) attachTreatment(w http.ResponseWriter, r *http.Request) {
	_, actor, token, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "treatmentId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.TreatmentAttachmentInput
	if !decodeRequest(w, r, &input) {
		return
	}
	input.Version = version
	ctx := aesthetic.WithAccessToken(r.Context(), token)
	value, err := s.service.AttachTreatmentFile(ctx, actor, id, input)
	s.writeResult(w, http.StatusCreated, value, value.TreatmentVersion, err)
}

func (s *Server) createConsentTemplate(w http.ResponseWriter, r *http.Request) {
	_, actor, token, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.ConsentTemplateInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.CreateConsentTemplate(aesthetic.WithAccessToken(r.Context(), token), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) signConsent(w http.ResponseWriter, r *http.Request) {
	_, actor, token, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.ConsentSignatureInput
	if !decodeRequest(w, r, &input) {
		return
	}
	input.TemplateVersion = version
	input.Evidence.SignerUserID = actor.UserID
	if strings.TrimSpace(input.Evidence.SignerName) == "" {
		input.Evidence.SignerName = actor.Name
	}
	if input.Evidence.SignedAt.IsZero() {
		input.Evidence.SignedAt = time.Now().UTC()
	}
	input.Evidence.IPAddress = clientIP(r)
	input.Evidence.UserAgent = r.UserAgent()
	value, err := s.service.SignConsent(aesthetic.WithAccessToken(r.Context(), token), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) createFollowUp(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.FollowUpInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateFollowUp(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) transitionFollowUp(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "followUpId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input transitionInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().TransitionFollowUp(r.Context(), actor, id, version, input.Status, input.Outcome)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) closeDay(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.DailyCloseInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CloseDay(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) getDailyClose(w http.ResponseWriter, r *http.Request) {
	projectID, _, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	value, err := s.service.Repository().GetDailyClose(r.Context(), projectID, r.PathValue("businessDate"))
	if errors.Is(err, aesthetic.ErrNotFound) && r.URL.Query().Get("allowMissing") == "true" {
		writeJSON(w, http.StatusOK, responseEnvelope{Data: nil})
		return
	}
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) requestDailyCloseReopen(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "dailyClosureId")
	if !ok {
		return
	}
	var input aesthetic.DailyCloseReopenInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().RequestDailyCloseReopen(r.Context(), actor, id, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) approveDailyCloseReopen(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "reopenRequestId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.DailyCloseReopenApprovalInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().ApproveDailyCloseReopen(r.Context(), actor, id, version, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	_, actor, token, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.ImportJobInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.PreviewImport(aesthetic.WithAccessToken(r.Context(), token), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) commitImport(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "importJobId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	value, err := s.service.Repository().CommitImport(r.Context(), actor, id, version, key)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) listImportErrors(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "importJobId")
	if !ok {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	query := aesthetic.PageQuery{Page: page, PageSize: pageSize}
	if !strings.EqualFold(r.URL.Query().Get("format"), "csv") {
		value, err := s.service.Repository().ListImportErrors(r.Context(), principal.projectID, id, query)
		value.Permissions = permissionsForModule(principal.user, principal.projectID, "AESTHETIC_IMPORT", false)
		s.writeResult(w, http.StatusOK, value, 0, err)
		return
	}
	s.writeImportErrorsCSV(w, r, principal.projectID, id)
}

func (s *Server) writeImportErrorsCSV(w http.ResponseWriter, r *http.Request, projectID, importID int64) {
	const pageSize = 1000
	all := make([]map[string]any, 0)
	for page := 1; ; page++ {
		value, err := s.service.Repository().ListImportErrors(r.Context(), projectID, importID, aesthetic.PageQuery{Page: page, PageSize: pageSize})
		if err != nil {
			s.handleError(w, err)
			return
		}
		all = append(all, value.Items...)
		if int64(len(all)) >= value.Total || len(value.Items) == 0 {
			break
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="aesthetic-import-errors-`+strconv.FormatInt(importID, 10)+`.csv"`)
	w.WriteHeader(http.StatusOK)
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"rowNumber", "errorCode", "errorMessage", "data"})
	for _, item := range all {
		data, _ := json.Marshal(item["data"])
		_ = writer.Write([]string{formatCSVValue(item["rowNumber"]), formatCSVValue(item["errorCode"]), formatCSVValue(item["errorMessage"]), string(data)})
	}
	writer.Flush()
}

func formatCSVValue(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(toJSONScalar(value)), "\x00", ""))
}

func toJSONScalar(value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return string(payload)
}

func (s *Server) createImport(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var input aesthetic.ImportJobInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateImportJob(r.Context(), actor, key, input)
	status := http.StatusCreated
	if value.IdempotentReplay {
		status = http.StatusOK
	}
	s.writeResult(w, status, value, value.Version, err)
}

func (s *Server) transitionImport(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "importId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.ImportProgressInput
	if !decodeRequest(w, r, &input) {
		return
	}
	input.Version = version
	value, err := s.service.Repository().UpdateImportJob(r.Context(), actor, id, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

type requestPrincipal struct {
	projectID int64
	actor     aesthetic.Actor
	token     string
	user      model.User
}

func (s *Server) requestPrincipal(w http.ResponseWriter, r *http.Request) (requestPrincipal, bool) {
	projectID, err := identity.ProjectID(r.PathValue("projectId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", "项目标识无效")
		return requestPrincipal{}, false
	}
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "需要有效的 Bearer 访问令牌")
		return requestPrincipal{}, false
	}
	if s.verifier == nil {
		writeError(w, http.StatusServiceUnavailable, "IDENTITY_SERVICE_UNAVAILABLE", "身份认证服务暂时不可用")
		return requestPrincipal{}, false
	}
	principal, err := s.verifier.Verify(r.Context(), token)
	user := model.UserFromPrincipal(principal)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "访问令牌无效或已失效")
		return requestPrincipal{}, false
	}
	if !identity.HasProjectAccess(principal, projectID) {
		writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "无权访问该项目")
		return requestPrincipal{}, false
	}
	if module, permission := routePermission(r); module != "" && !authz.HasBusinessPermission(user, projectID, module, permission) {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有执行该操作的业务权限")
		return requestPrincipal{}, false
	}
	return requestPrincipal{
		projectID: projectID,
		actor:     aesthetic.Actor{ProjectID: projectID, UserID: user.ID, Name: user.RealName},
		token:     token,
		user:      user,
	}, true
}

func (s *Server) requestActor(w http.ResponseWriter, r *http.Request) (int64, aesthetic.Actor, string, bool) {
	principal, ok := s.requestPrincipal(w, r)
	return principal.projectID, principal.actor, principal.token, ok
}

func routePermission(r *http.Request) (string, uint64) {
	path := r.URL.Path
	module := ""
	switch {
	case strings.Contains(path, "/orders/") && strings.HasSuffix(path, "/payments/offline"):
		module = "AESTHETIC_CASHIER"
	case strings.Contains(path, "/consent-templates"):
		module = "AESTHETIC_TREATMENT"
	case strings.Contains(path, "/organizations") || strings.Contains(path, "/stores") || strings.Contains(path, "/platform-store-mappings") || strings.Contains(path, "/departments") || strings.Contains(path, "/employees") || strings.Contains(path, "/customer-ownerships") || strings.Contains(path, "/customer-service-relations") || strings.Contains(path, "/customer-service-assignments"):
		module = "AESTHETIC_CUSTOMER"
	case strings.Contains(path, "/visit-receptions") || strings.Contains(path, "/shift-definitions") || strings.Contains(path, "/employee-schedules") || strings.Contains(path, "/department-schedules"):
		module = "AESTHETIC_APPOINTMENT"
	case strings.Contains(path, "/customers"):
		module = "AESTHETIC_CUSTOMER"
	case strings.Contains(path, "/catalog") || strings.Contains(path, "/packages") || strings.Contains(path, "/customer-packages") || strings.Contains(path, "/resources"):
		module = "AESTHETIC_CATALOG"
	case strings.Contains(path, "/work-schedules") || strings.Contains(path, "/appointments"):
		module = "AESTHETIC_APPOINTMENT"
	case strings.Contains(path, "/consultations") || strings.Contains(path, "/treatment-plans"):
		module = "AESTHETIC_CONSULTATION"
	case strings.Contains(path, "/orders"):
		module = "AESTHETIC_ORDER"
	case strings.Contains(path, "/payments") || strings.Contains(path, "/refunds") || strings.Contains(path, "/daily-closes") || strings.Contains(path, "/daily-close-reopen-requests"):
		module = "AESTHETIC_CASHIER"
	case strings.Contains(path, "/dashboard") || strings.Contains(path, "/reports"):
		module = "AESTHETIC_REPORT"
	case strings.Contains(path, "/treatments") || strings.Contains(path, "/consents"):
		module = "AESTHETIC_TREATMENT"
	case strings.Contains(path, "/followups"):
		module = "AESTHETIC_FOLLOWUP"
	case strings.Contains(path, "/imports"):
		module = "AESTHETIC_IMPORT"
	}
	if module == "" {
		return "", 0
	}
	if r.Method == http.MethodGet {
		return module, authz.PermQuery
	}
	if strings.Contains(path, "/treatment-plans/") && strings.HasSuffix(path, "/transitions") {
		return module, authz.PermApprove
	}
	if strings.Contains(path, "/imports") {
		if strings.HasSuffix(path, "/commit") {
			return module, authz.PermApprove
		}
		return module, authz.PermImport
	}
	if strings.Contains(path, "/daily-closes") {
		return module, authz.PermApprove
	}
	if strings.Contains(path, "/refunds") || strings.Contains(path, "/corrections") {
		return module, authz.PermApprove
	}
	if strings.HasSuffix(path, "/transitions") || strings.Contains(path, "/signatures") || strings.Contains(path, "/corrections") || strings.Contains(path, "/attachments") {
		return module, authz.PermUpdate
	}
	if r.Method == http.MethodDelete {
		return module, authz.PermDelete
	}
	if r.Method == http.MethodPut || r.Method == http.MethodPatch {
		return module, authz.PermUpdate
	}
	return module, authz.PermCreate
}

func moduleForResource(resource string) string {
	switch resource {
	case "customers", "organizations", "stores", "platform-store-mappings", "departments", "employees", "customer-ownerships", "customer-service-relations", "customer-service-assignments":
		return "AESTHETIC_CUSTOMER"
	case "catalog", "packages", "customer-packages", "resources":
		return "AESTHETIC_CATALOG"
	case "work-schedules", "appointments", "visit-receptions", "shift-definitions", "employee-schedules", "department-schedules":
		return "AESTHETIC_APPOINTMENT"
	case "consultations", "treatment-plans":
		return "AESTHETIC_CONSULTATION"
	case "orders":
		return "AESTHETIC_ORDER"
	case "payments", "daily-close-reopen-requests":
		return "AESTHETIC_CASHIER"
	case "treatments", "consent-templates", "consents":
		return "AESTHETIC_TREATMENT"
	case "followups":
		return "AESTHETIC_FOLLOWUP"
	case "imports":
		return "AESTHETIC_IMPORT"
	default:
		return ""
	}
}

func permissionsForModule(user model.User, projectID int64, module string, readExportOnly bool) aesthetic.Permissions {
	permissions := aesthetic.Permissions{
		Query:  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		Export: authz.HasBusinessPermission(user, projectID, module, authz.PermExport),
	}
	if readExportOnly {
		return permissions
	}
	permissions.Create = authz.HasBusinessPermission(user, projectID, module, authz.PermCreate)
	permissions.Update = authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate)
	permissions.Delete = authz.HasBusinessPermission(user, projectID, module, authz.PermDelete)
	permissions.Import = authz.HasBusinessPermission(user, projectID, module, authz.PermImport)
	permissions.Approve = authz.HasBusinessPermission(user, projectID, module, authz.PermApprove)
	return permissions
}

func (s *Server) repositoryAvailable(w http.ResponseWriter) bool {
	if s.service == nil || s.service.Repository() == nil {
		writeError(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "医美数据库暂时不可用")
		return false
	}
	return true
}

func (s *Server) writeResult(w http.ResponseWriter, status int, value any, version int64, err error) {
	if err != nil {
		s.handleError(w, err)
		return
	}
	if version > 0 {
		w.Header().Set("ETag", `"`+strconv.FormatInt(version, 10)+`"`)
	}
	writeJSON(w, status, responseEnvelope{Data: value})
}

func (s *Server) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, aesthetic.ErrInvalidInput), errors.Is(err, aesthetic.ErrSignatureEvidence), errors.Is(err, aesthetic.ErrFileEvidence), errors.Is(err, aesthetic.ErrInvalidProject):
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求参数无效")
	case errors.Is(err, aesthetic.ErrNotFound):
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "记录不存在")
	case errors.Is(err, aesthetic.ErrVersionConflict):
		writeError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他请求更新")
	case errors.Is(err, aesthetic.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "INVALID_TRANSITION", "当前状态不允许该操作")
	case errors.Is(err, aesthetic.ErrAppointmentConflict):
		writeError(w, http.StatusConflict, "APPOINTMENT_CONFLICT", "资源时段已被占用")
	case errors.Is(err, aesthetic.ErrIdempotencyConflict):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "幂等键已用于其他请求")
	case errors.Is(err, aesthetic.ErrRefundExceedsPayment):
		writeError(w, http.StatusConflict, "REFUND_EXCEEDS_PAYMENT", "退款金额超过可退余额")
	case errors.Is(err, aesthetic.ErrDailyCloseLocked):
		writeError(w, http.StatusConflict, "DAILY_CLOSE_LOCKED", "该业务日期已日结锁定")
	case errors.Is(err, aesthetic.ErrConflict):
		writeError(w, http.StatusConflict, "RESOURCE_CONFLICT", "记录冲突")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
	}
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求体无效")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "资源标识无效")
		return 0, false
	}
	return id, true
}

func ifMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r.Header.Get("If-Match")), "W/"))
	value = strings.Trim(value, `"`)
	version, err := strconv.ParseInt(value, 10, 64)
	if err != nil || version <= 0 {
		writeError(w, http.StatusPreconditionRequired, "VERSION_REQUIRED", "写操作必须提供有效的 If-Match 版本")
		return 0, false
	}
	return version, true
}

func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if err := aesthetic.RequireIdempotencyKey(key); err != nil {
		writeError(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "必须提供有效的 Idempotency-Key")
		return "", false
	}
	return key, true
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); forwarded != "" {
		return forwarded
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: apiError{Code: code, Message: message, Details: map[string]any{}}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
