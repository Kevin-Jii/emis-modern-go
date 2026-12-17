package aestheticapi

import (
	"emis-unified-go/internal/aesthetic"
	"net/http"
	"strings"
	"time"
)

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
