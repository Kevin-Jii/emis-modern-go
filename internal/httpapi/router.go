package httpapi

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// routes registers project-scoped REST resources with Chi and delegates all
// existing authentication, Templ, management, and compatibility paths to the
// established monolith handler.
func (s *Server) routes() http.Handler {
	router := chi.NewRouter()
	router.Use(s.corsMiddleware)
	router.Use(s.recoveryMiddleware)
	router.Handle("/api/v1/modules/not-menu-permission", http.HandlerFunc(s.apiNotMenuPermission))
	router.Get("/api/v1/notifications", s.apiNotifications)
	router.Get("/api/v1/notifications/stream", s.apiNotificationStream)
	router.Put("/api/v1/notifications/read-all", s.apiNotificationsReadAll)
	router.Put("/api/v1/notifications/{notificationId}/read", s.apiNotificationRead)
	router.Get("/knowledge-base", s.pageKnowledgeBase)
	router.Post("/knowledge-base/libraries/create", s.pageKnowledgeBaseLibraryCreate)
	router.Post("/knowledge-base/libraries/{knowledgeBaseId}/update", s.pageKnowledgeBaseLibraryUpdate)
	router.Post("/knowledge-base/libraries/{knowledgeBaseId}/delete", s.pageKnowledgeBaseLibraryDelete)
	router.Post("/knowledge-base/nodes/create", s.pageKnowledgeBaseNodeCreate)
	router.Post("/knowledge-base/nodes/{nodeId}/update", s.pageKnowledgeBaseNodeUpdate)
	router.Post("/knowledge-base/nodes/{nodeId}/delete", s.pageKnowledgeBaseNodeDelete)
	router.Post("/knowledge-base/departments/{departmentId}/permissions", s.pageKnowledgeBaseDepartmentPermissions)
	router.Post("/knowledge-base/import", s.pageKnowledgeBaseExcelImport)
	router.Get("/knowledge-base/libraries/{knowledgeBaseId}/export", s.pageKnowledgeBaseLibraryExport)
	router.Get("/knowledge-base/nodes/{nodeId}/options/export", s.pageKnowledgeBaseNodeOptionsExport)
	router.Get("/surgery-dictionary", s.pageSurgeryDictionary)
	router.Post("/surgery-dictionary/create", s.pageSurgeryDictionaryCreate)
	router.Post("/surgery-dictionary/{entryId}/update", s.pageSurgeryDictionaryUpdate)
	router.Post("/surgery-dictionary/{entryId}/delete", s.pageSurgeryDictionaryDelete)
	router.Post("/surgery-dictionary/import", s.pageSurgeryDictionaryImport)
	router.Get("/surgery-dictionary/export", s.pageSurgeryDictionaryExport)
	router.Get("/disease-dictionary", s.pageDiseaseDictionary)
	router.Post("/disease-dictionary/create", s.pageDiseaseDictionaryCreate)
	router.Post("/disease-dictionary/{entryId}/update", s.pageDiseaseDictionaryUpdate)
	router.Post("/disease-dictionary/{entryId}/delete", s.pageDiseaseDictionaryDelete)
	router.Post("/disease-dictionary/import", s.pageDiseaseDictionaryImport)
	router.Get("/disease-dictionary/export", s.pageDiseaseDictionaryExport)
	router.Route("/api/v1/projects/{projectId}", func(project chi.Router) {
		project.Get("/knowledge-base/libraries", s.apiProjectKnowledgeBaseLibraries)
		project.Get("/knowledge-base/libraries/{knowledgeBaseId}/nodes", s.apiProjectKnowledgeBaseNodes)
		s.registerApplicationCenterRoutes(project)
		s.registerEmergencyHomepageRoutes(project)
		s.registerEmergencyCoordinationRoutes(project)
		s.registerFirstAidRoutes(project)
		s.registerTimelineMaintenanceRoutes(project)
		s.registerGradeformsRoutes(project)
		s.registerBaseDataRoutes(project)
		s.registerNursingManagementRoutes(project)
		s.registerPersonnelMaintenanceRoutes(project)
		s.registerNotificationMaintenanceRoutes(project)
		s.registerQualityIndicatorRoutes(project)
		s.registerRegistrationEditRoutes(project)
		s.registerPreTriageRoutes(project)
		s.registerRoomObservationRoutes(project)
		s.registerPatientOperationRoutes(project)
		project.Handle("/document-center/templates", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/templates/{templateId}", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/templates/{templateId}/publish", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/templates/{templateId}/permissions", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/documents", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/documents/{documentId}/render", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/documents/{documentId}", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/render-jobs", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/render-jobs/{jobId}", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Handle("/document-center/render-jobs/{jobId}/file", http.HandlerFunc(s.apiProjectDocumentCenter))
		project.Get("/dictionaries/items", s.apiProjectDictionaryItems)
		project.Get("/users", s.apiProjectUserDirectory)
		project.Get("/users/roles", s.apiProjectUserRoles)
		project.Handle("/not-menu-imitate-login/entry", http.HandlerFunc(s.apiProjectImitateLogin))
		project.Handle("/not-third-login/entry", http.HandlerFunc(s.apiProjectNotThirdLogin))
		project.Handle("/third-login-for-szyyy/entry", http.HandlerFunc(s.apiProjectThirdLoginForSzyyy))
		project.Get("/not-menu-iframe", s.apiProjectNotMenuIframe)
		project.Handle("/not-menu-iframe-print/capability", http.HandlerFunc(s.apiProjectIframePrintCapability))
		project.Get("/patients", s.apiProjectPatients)
		project.Get("/patients/fields", s.apiProjectPatients)
		project.Get("/triage-room/emg-inf-list-by-grn-chl", s.apiProjectGreenWayPatients)
		project.Get("/pre-triage/outtimelist", s.apiProjectTriageTimeoutReminders)
		project.Get("/triage-room/outtimelist", s.apiProjectTriageTimeoutReminders)
		project.Handle("/triage/timeout-rules", http.HandlerFunc(s.apiProjectTriageTimeoutRules))
		project.Handle("/triage/mass-casualty-events", http.HandlerFunc(s.apiProjectMassCasualtyEvents))
		project.Handle("/triage/mass-casualty-events/{eventId}", http.HandlerFunc(s.apiProjectMassCasualtyEvents))
		project.Handle("/triage/mass-casualty-events/{eventId}/coordinations", http.HandlerFunc(s.apiProjectMassCasualtyCoordinations))
		project.Handle("/triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}", http.HandlerFunc(s.apiProjectMassCasualtyCoordinations))
		project.Handle("/triage/mass-casualty-events/{eventId}/members", http.HandlerFunc(s.apiProjectMassCasualtyMembers))
		project.Handle("/triage/mass-casualty-events/{eventId}/members/emergency-registration", http.HandlerFunc(s.apiProjectMassCasualtyEmergencyRegistration))
		project.Handle("/triage/mass-casualty-events/{eventId}/members/{memberId}", http.HandlerFunc(s.apiProjectMassCasualtyMembers))
		project.Handle("/triage/mass-casualty-statistics", http.HandlerFunc(s.apiProjectMassCasualtyStatistics))
		project.Handle("/equipment/devices", http.HandlerFunc(s.apiProjectEquipmentDevices))
		project.Handle("/equipment/devices/{deviceId}", http.HandlerFunc(s.apiProjectEquipmentDevices))
		project.Handle("/equipment/devices/{deviceId}/loans", http.HandlerFunc(s.apiProjectEquipmentDeviceLoans))
		project.Handle("/equipment/devices/{deviceId}/loans/{loanId}/return", http.HandlerFunc(s.apiProjectEquipmentLoanReturn))
		project.Handle("/equipment/loans", http.HandlerFunc(s.apiProjectEquipmentLoans))
		project.Handle("/equipment/devices/{deviceId}/repairs", http.HandlerFunc(s.apiProjectEquipmentDeviceRepairs))
		project.Handle("/equipment/devices/{deviceId}/repairs/{repairId}/complete", http.HandlerFunc(s.apiProjectEquipmentRepairComplete))
		project.Handle("/equipment/repairs", http.HandlerFunc(s.apiProjectEquipmentRepairs))
		project.Handle("/equipment/borrower-lookup", http.HandlerFunc(s.apiProjectEquipmentBorrowerLookup))
		project.Get("/nurse-workstation/status", http.HandlerFunc(s.apiProjectNurseWorkstationStatus))
		project.Get("/nurse-workstation/patients", s.apiProjectNurseWorkstationPatients)
		project.Get("/nurse-workstation/statistics/departments", s.apiProjectNurseWorkstationDepartmentStatistics)
		project.Get("/nurse-workstation/infusion-labels", s.apiProjectInfusionLabels)
		project.Patch("/nurse-workstation/infusion-labels/{prescriptionNo}/sort", s.apiProjectInfusionLabelSort)
		project.Post("/nurse-workstation/infusion-labels/print-jobs", s.apiProjectInfusionLabelPrintJobs)
		project.Handle("/nurse-workstation/records/{resource}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
		project.Handle("/nurse-workstation/records/{resource}/{recordId}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
		project.Handle("/nurse-workstation/records/{resource}/{recordId}/{action}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
		project.Get("/doctor-workstation/status", http.HandlerFunc(s.apiProjectDoctorWorkstationStatus))
		project.Get("/doctor-workstation/patients", s.apiProjectDoctorWorkstationPatients)
		project.Get("/doctor-workstation/order-entry/patient", s.apiProjectDoctorOrderEntryPatient)
		project.Get("/doctor-workstation/order-entry/options", s.apiProjectDoctorOrderEntryOptions)
		project.Get("/doctor-workstation/order-entry/items", s.apiProjectDoctorOrderEntryItems)
		project.Get("/doctor-workstation/order-entry/parent-orders", s.apiProjectDoctorParentOrders)
		project.Handle("/doctor-workstation/{resource}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
		project.Handle("/doctor-workstation/{resource}/{recordId}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
		project.Handle("/doctor-workstation/{resource}/{recordId}/{action}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
		project.Handle("/registrations/{resource}", http.HandlerFunc(s.apiProjectRegistrations))
		project.Handle("/registrations/{resource}/{resourceId}", http.HandlerFunc(s.apiProjectRegistrations))
		project.Handle("/registrations/{resource}/{resourceId}/{subresource}", http.HandlerFunc(s.apiProjectRegistrations))
		project.Handle("/consultation-registration/consultants", http.HandlerFunc(s.apiProjectConsultationRegistration))
		project.Handle("/consultation-registration/sign", http.HandlerFunc(s.apiProjectConsultationRegistration))
	})
	router.NotFound(s.ServeHTTP)
	router.MethodNotAllowed(s.ServeHTTP)
	return router
}

// corsMiddleware applies the configured browser policy to both Chi and legacy
// routes and terminates preflight requests before authentication or storage.
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.writeCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recoveryMiddleware prevents a project handler panic from terminating the
// process. It returns the same structured error contract as other REST errors.
func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic handling %s %s: %v", r.Method, r.URL.Path, recovered)
				s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
