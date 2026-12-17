// Package aestheticapi exposes the independent aesthetic service over HTTP.
package aestheticapi

import (
	"net/http"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/identity"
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
