package integration

import "context"

type disabledAdapters struct{}

// NewDisabledAdapters returns production-safe placeholders for every external
// capability. Each operation fails explicitly instead of returning fake data.
func NewDisabledAdapters() Adapters {
	disabled := disabledAdapters{}
	return Adapters{MPI: disabled, HIS: disabled, LIS: disabled, PACS: disabled, CA: disabled, Print: disabled}
}

func (disabledAdapters) SearchPatients(context.Context, PatientSearchQuery) ([]PatientSummary, error) {
	return nil, unavailable("MPI", "SearchPatients")
}

func (disabledAdapters) GetPatientByCard(context.Context, string) (PatientSummary, error) {
	return PatientSummary{}, unavailable("MPI", "GetPatientByCard")
}

func (disabledAdapters) GetEncounter(context.Context, string) (Encounter, error) {
	return Encounter{}, unavailable("HIS", "GetEncounter")
}

func (disabledAdapters) ListOrders(context.Context, string) ([]ClinicalOrder, error) {
	return nil, unavailable("HIS", "ListOrders")
}

func (disabledAdapters) ListCharges(context.Context, string) ([]Charge, error) {
	return nil, unavailable("HIS", "ListCharges")
}

func (disabledAdapters) CreateEmergencyRegistration(context.Context, EmergencyRegistrationRequest) (Encounter, error) {
	return Encounter{}, unavailable("HIS", "CreateEmergencyRegistration")
}

func (disabledAdapters) ListInfusionLabels(context.Context, InfusionLabelQuery) (InfusionLabelPage, error) {
	return InfusionLabelPage{}, unavailable("HIS", "ListInfusionLabels")
}

func (disabledAdapters) UpdateInfusionLabelSort(context.Context, InfusionLabelSortRequest) error {
	return unavailable("HIS", "UpdateInfusionLabelSort")
}

func (disabledAdapters) MarkInfusionLabelsPrinted(context.Context, InfusionLabelsPrintedRequest) error {
	return unavailable("HIS", "MarkInfusionLabelsPrinted")
}

func (disabledAdapters) ListLabResults(context.Context, string) ([]LabResult, error) {
	return nil, unavailable("LIS", "ListLabResults")
}

func (disabledAdapters) ListExaminations(context.Context, string) ([]ImagingExamination, error) {
	return nil, unavailable("PACS", "ListExaminations")
}

func (disabledAdapters) CreateAuthorization(context.Context, SignAuthorizationRequest) (SignAuthorization, error) {
	return SignAuthorization{}, unavailable("CA", "CreateAuthorization")
}

func (disabledAdapters) VerifyAuthorization(context.Context, string) (SignAuthorization, error) {
	return SignAuthorization{}, unavailable("CA", "VerifyAuthorization")
}

func (disabledAdapters) Sign(context.Context, SignRequest) (SignatureResult, error) {
	return SignatureResult{}, unavailable("CA", "Sign")
}

func (disabledAdapters) Render(context.Context, PrintRequest) (RenderedDocument, error) {
	return RenderedDocument{}, unavailable("PRINT", "Render")
}

func (disabledAdapters) Submit(context.Context, PrintRequest) (PrintJob, error) {
	return PrintJob{}, unavailable("PRINT", "Submit")
}

func unavailable(system, operation string) error {
	return &Error{Kind: ErrorUnavailable, System: system, Operation: operation}
}
