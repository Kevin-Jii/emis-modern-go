// Package integration defines typed boundaries for external clinical systems.
// Production code must return explicit errors when an adapter is unavailable;
// it must never fabricate patient, order, signature, or print data.
package integration

import (
	"context"
	"time"
)

// Adapters contains every external capability consumed by EMIS services.
type Adapters struct {
	MPI   MPIClient
	HIS   HISClient
	LIS   LISClient
	PACS  PACSClient
	CA    CASigner
	Print PrintService
}

// PatientSearchQuery contains the supported MPI patient matching criteria.
type PatientSearchQuery struct {
	Name           string
	IdentityNumber string
	PhoneNumber    string
	VisitCard      string
}

// PatientSummary is the minimum MPI identity returned by patient searches.
type PatientSummary struct {
	PatientID   string `json:"patientId"`
	Name        string `json:"name"`
	SexCode     string `json:"sexCode"`
	BirthDate   string `json:"birthDate"`
	VisitCard   string `json:"visitCard"`
	PhoneNumber string `json:"phoneNumber"`
}

// Encounter identifies one HIS visit without exposing implementation-specific payloads.
type Encounter struct {
	EncounterID string    `json:"encounterId"`
	PatientID   string    `json:"patientId"`
	Department  string    `json:"department"`
	Status      string    `json:"status"`
	AdmittedAt  time.Time `json:"admittedAt"`
}

// EmergencyVitalSigns contains the measurements submitted with one emergency
// registration. Values remain strings because upstream HIS installations use
// different decimal precision and explicit unmeasurable flags.
type EmergencyVitalSigns struct {
	Temperature          string `json:"temperature"`
	HeartRate            string `json:"heartRate"`
	RespiratoryRate      string `json:"respiratoryRate"`
	OxygenUnmeasurable   bool   `json:"oxygenUnmeasurable"`
	OxygenSaturation     string `json:"oxygenSaturation"`
	PressureUnmeasurable bool   `json:"pressureUnmeasurable"`
	SystolicPressure     string `json:"systolicPressure"`
	DiastolicPressure    string `json:"diastolicPressure"`
	BloodGlucose         string `json:"bloodGlucose"`
}

// EmergencyRegistrationRequest is the typed HIS command used when a patient
// is added to a mass-casualty event. Project and operator values are supplied
// by the authenticated server context, never accepted from browser fields.
type EmergencyRegistrationRequest struct {
	ProjectID          int64               `json:"projectId"`
	EventID            int64               `json:"eventId"`
	PatientID          string              `json:"patientId"`
	VisitCard          string              `json:"visitCard"`
	PatientName        string              `json:"patientName"`
	SexCode            string              `json:"sexCode"`
	AgeValue           string              `json:"ageValue"`
	AgeUnitCode        string              `json:"ageUnitCode"`
	DepartmentCode     string              `json:"departmentCode"`
	OperatorEmployeeNo string              `json:"operatorEmployeeNo"`
	VitalSigns         EmergencyVitalSigns `json:"vitalSigns"`
}

// ClinicalOrder represents an order returned by HIS.
type ClinicalOrder struct {
	OrderID     string `json:"orderId"`
	EncounterID string `json:"encounterId"`
	Name        string `json:"name"`
	Status      string `json:"status"`
}

// Charge represents an HIS fee item associated with an encounter.
type Charge struct {
	ChargeID   string `json:"chargeId"`
	Name       string `json:"name"`
	AmountCent int64  `json:"amountCent"`
	Status     string `json:"status"`
}

// LabResult contains a typed LIS result summary.
type LabResult struct {
	ReportID   string    `json:"reportId"`
	ItemCode   string    `json:"itemCode"`
	ItemName   string    `json:"itemName"`
	Result     string    `json:"result"`
	Unit       string    `json:"unit"`
	ReportedAt time.Time `json:"reportedAt"`
}

// ImagingExamination contains a PACS examination summary and viewer URL.
type ImagingExamination struct {
	ExaminationID string    `json:"examinationId"`
	Modality      string    `json:"modality"`
	Description   string    `json:"description"`
	Status        string    `json:"status"`
	ViewerURL     string    `json:"viewerUrl"`
	ExaminedAt    time.Time `json:"examinedAt"`
}

// SignAuthorizationRequest starts a CA identity authorization operation.
type SignAuthorizationRequest struct {
	ProjectID  int64  `json:"projectId"`
	UserID     int64  `json:"userId"`
	EmployeeNo string `json:"employeeNo"`
	Purpose    string `json:"purpose"`
}

// SignAuthorization is the CA authorization state returned to the caller.
type SignAuthorization struct {
	AuthorizationID string `json:"authorizationId"`
	Status          string `json:"status"`
}

// SignRequest contains the digest and authorization required for a CA signature.
type SignRequest struct {
	AuthorizationID string `json:"authorizationId"`
	Digest          string `json:"digest"`
	Algorithm       string `json:"algorithm"`
}

// SignatureResult contains a CA signature without storing the source document.
type SignatureResult struct {
	SignatureID string    `json:"signatureId"`
	Signature   string    `json:"signature"`
	SignedAt    time.Time `json:"signedAt"`
}

// PrintRequest describes a document render or print submission.
type PrintRequest struct {
	ProjectID    int64             `json:"projectId"`
	TemplateCode string            `json:"templateCode"`
	DocumentID   string            `json:"documentId"`
	Parameters   map[string]string `json:"parameters"`
}

// RenderedDocument contains generated document bytes and their content type.
type RenderedDocument struct {
	ContentType string `json:"contentType"`
	FileName    string `json:"fileName"`
	Content     []byte `json:"-"`
}

// PrintJob identifies a submitted printer job.
type PrintJob struct {
	JobID  string `json:"jobId"`
	Status string `json:"status"`
}

// MPIClient provides patient identity matching and lookup.
type MPIClient interface {
	SearchPatients(context.Context, PatientSearchQuery) ([]PatientSummary, error)
	GetPatientByCard(context.Context, string) (PatientSummary, error)
}

// HISClient provides encounter, order, charge, and emergency registration
// operations used by EMIS. CreateEmergencyRegistration is mutating and callers
// must not retry it unless a future adapter supplies an idempotency contract.
type HISClient interface {
	GetEncounter(context.Context, string) (Encounter, error)
	ListOrders(context.Context, string) ([]ClinicalOrder, error)
	ListCharges(context.Context, string) ([]Charge, error)
	CreateEmergencyRegistration(context.Context, EmergencyRegistrationRequest) (Encounter, error)
}

// LISClient provides laboratory result queries for one encounter.
type LISClient interface {
	ListLabResults(context.Context, string) ([]LabResult, error)
}

// PACSClient provides imaging examination queries for one encounter.
type PACSClient interface {
	ListExaminations(context.Context, string) ([]ImagingExamination, error)
}

// CASigner provides authorization verification and document signing.
type CASigner interface {
	CreateAuthorization(context.Context, SignAuthorizationRequest) (SignAuthorization, error)
	VerifyAuthorization(context.Context, string) (SignAuthorization, error)
	Sign(context.Context, SignRequest) (SignatureResult, error)
}

// PrintService renders documents and submits them to configured printers.
type PrintService interface {
	Render(context.Context, PrintRequest) (RenderedDocument, error)
	Submit(context.Context, PrintRequest) (PrintJob, error)
}
