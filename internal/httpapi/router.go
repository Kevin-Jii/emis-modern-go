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
	router.Route("/api/v1/projects/{projectId}", func(project chi.Router) {
		project.Get("/dictionaries/items", s.apiProjectDictionaryItems)
		project.Get("/users", s.apiProjectUserDirectory)
		project.Get("/users/roles", s.apiProjectUserRoles)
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
		project.Handle("/registrations/{resource}", http.HandlerFunc(s.apiProjectRegistrations))
		project.Handle("/registrations/{resource}/{resourceId}", http.HandlerFunc(s.apiProjectRegistrations))
		project.Handle("/registrations/{resource}/{resourceId}/{subresource}", http.HandlerFunc(s.apiProjectRegistrations))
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
