// Package integration（集成）提供的能力包括：外部临床系统契约、容错边界与适配能力。
//
// 文件名称：contracts.go
// 功能说明：实现契约相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"context"
	"encoding/json"
	"time"
)

// Adapters 定义相关使用的数据结构。
type Adapters struct {
	MPI        MPIClient
	HIS        HISClient
	LIS        LISClient
	PACS       PACSClient
	CA         CASigner
	Print      PrintService
	ThirdParty ThirdPartyExchangeClient
}

// ThirdPartySubject identifies the resource covered by a third-party grant.
type ThirdPartySubject struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// ThirdPartyGrant describes the least-privilege authorization requested from a partner.
type ThirdPartyGrant struct {
	Scopes           []string `json:"scopes"`
	Purpose          string   `json:"purpose"`
	ExpiresInSeconds int      `json:"expiresInSeconds"`
}

// ThirdPartyExchangeRequest is the server-to-server command passed to a partner adapter.
// Implementations obtain and retain partner credentials internally; credentials must never
// be placed in Payload or returned in ThirdPartyExchangeResult.
type ThirdPartyExchangeRequest struct {
	ProjectID      int64             `json:"projectId"`
	PartnerCode    string            `json:"partnerCode"`
	Subject        ThirdPartySubject `json:"subject"`
	Grant          ThirdPartyGrant   `json:"grant"`
	Operation      string            `json:"operation"`
	Payload        json.RawMessage   `json:"payload"`
	IdempotencyKey string            `json:"idempotencyKey"`
	RequestID      string            `json:"requestId"`
	ActorUserID    int64             `json:"actorUserId"`
	ActorUsername  string            `json:"actorUsername"`
	ActorEmployee  string            `json:"actorEmployeeNo"`
}

// ThirdPartyExchangeResult contains only business-safe references and exchanged data.
// Partner access and refresh tokens are deliberately absent from this type.
type ThirdPartyExchangeResult struct {
	ExchangeID             string          `json:"exchangeId"`
	AuthorizationID        string          `json:"authorizationId"`
	PartnerCode            string          `json:"partnerCode"`
	Operation              string          `json:"operation"`
	Status                 string          `json:"status"`
	AuthorizedScopes       []string        `json:"authorizedScopes"`
	AuthorizationExpiresAt *time.Time      `json:"authorizationExpiresAt,omitempty"`
	CompletedAt            *time.Time      `json:"completedAt,omitempty"`
	Data                   json.RawMessage `json:"data"`
}

// ThirdPartyExchangeClient performs token acquisition, partner authorization and data
// exchange as one server-side operation. Implementations must honor IdempotencyKey.
type ThirdPartyExchangeClient interface {
	AuthorizeAndExchange(context.Context, ThirdPartyExchangeRequest) (ThirdPartyExchangeResult, error)
}

// PatientSearchQuery 定义患者检索查询使用的数据结构。
type PatientSearchQuery struct {
	Name           string
	IdentityNumber string
	PhoneNumber    string
	VisitCard      string
}

// PatientSummary 定义患者汇总使用的数据结构。
type PatientSummary struct {
	PatientID   string `json:"patientId"`
	Name        string `json:"name"`
	SexCode     string `json:"sexCode"`
	BirthDate   string `json:"birthDate"`
	VisitCard   string `json:"visitCard"`
	PhoneNumber string `json:"phoneNumber"`
}

// Encounter 定义相关使用的数据结构。
type Encounter struct {
	EncounterID string    `json:"encounterId"`
	PatientID   string    `json:"patientId"`
	Department  string    `json:"department"`
	Status      string    `json:"status"`
	AdmittedAt  time.Time `json:"admittedAt"`
}

// EmergencyVitalSigns 定义急诊使用的数据结构。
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

// EmergencyRegistrationRequest 定义急诊登记请求使用的数据结构。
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

// ClinicalOrder 定义临床医嘱使用的数据结构。
type ClinicalOrder struct {
	OrderID     string `json:"orderId"`
	EncounterID string `json:"encounterId"`
	Name        string `json:"name"`
	Status      string `json:"status"`
}

// Charge 定义相关使用的数据结构。
type Charge struct {
	ChargeID   string `json:"chargeId"`
	Name       string `json:"name"`
	AmountCent int64  `json:"amountCent"`
	Status     string `json:"status"`
}

// InfusionLabelDataScope 定义输液标签数据数据范围使用的数据结构。
type InfusionLabelDataScope struct {
	All                  bool    `json:"all"`
	OwnerUserID          int64   `json:"ownerUserId,omitempty"`
	AllowedDepartmentIDs []int64 `json:"allowedDepartmentIds,omitempty"`
}

// InfusionLabelQuery 定义输液标签查询使用的数据结构。
type InfusionLabelQuery struct {
	ProjectID           int64                  `json:"projectId"`
	EncounterSequence   int64                  `json:"encounterSequence,omitempty"`
	ExecutionDate       string                 `json:"executionDate,omitempty"`
	PrintStatus         string                 `json:"printStatus,omitempty"`
	PrescriptionNumbers []string               `json:"prescriptionNumbers,omitempty"`
	PageNumber          int                    `json:"pageNumber"`
	PageSize            int                    `json:"pageSize"`
	Scope               InfusionLabelDataScope `json:"scope"`
}

// InfusionMedication 定义输液药品使用的数据结构。
type InfusionMedication struct {
	AdministrationRoute string `json:"administrationRoute"`
	OrderName           string `json:"orderName"`
	Dosage              string `json:"dosage"`
	Warning             bool   `json:"warning"`
}

// InfusionLabel 定义输液标签使用的数据结构。
type InfusionLabel struct {
	PrescriptionNumber  string               `json:"prescriptionNumber"`
	SortOrder           int                  `json:"sortOrder"`
	EncounterSequence   int64                `json:"encounterSequence"`
	DepartmentName      string               `json:"departmentName"`
	PrintHour           string               `json:"printHour"`
	PrintDate           string               `json:"printDate"`
	PatientName         string               `json:"patientName"`
	PatientID           string               `json:"patientId"`
	MedicalRecordNumber string               `json:"medicalRecordNumber"`
	OutpatientNumber    string               `json:"outpatientNumber"`
	BedNumber           string               `json:"bedNumber"`
	AgeValue            string               `json:"ageValue"`
	AgeUnit             string               `json:"ageUnit"`
	BirthDate           string               `json:"birthDate"`
	AdministrationRoute string               `json:"administrationRoute"`
	InfusionDrops       string               `json:"infusionDrops"`
	StartedAt           string               `json:"startedAt"`
	PrintedAt           string               `json:"printedAt"`
	PrintStatus         string               `json:"printStatus"`
	Medications         []InfusionMedication `json:"medications"`
	DepartmentID        int64                `json:"departmentId"`
	OwnerUserID         int64                `json:"ownerUserId"`
}

// InfusionLabelPage 定义输液标签页面使用的数据结构。
type InfusionLabelPage struct {
	Rows       []InfusionLabel `json:"rows"`
	Total      int             `json:"total"`
	PageNumber int             `json:"pageNumber"`
	PageSize   int             `json:"pageSize"`
}

// InfusionLabelSortRequest 定义输液标签排序请求使用的数据结构。
type InfusionLabelSortRequest struct {
	ProjectID          int64  `json:"projectId"`
	PrescriptionNumber string `json:"prescriptionNumber"`
	SortOrder          int    `json:"sortOrder"`
	OperatorUserID     int64  `json:"operatorUserId"`
	OperatorEmployeeNo string `json:"operatorEmployeeNo"`
}

// InfusionLabelsPrintedRequest 定义输液请求使用的数据结构。
type InfusionLabelsPrintedRequest struct {
	ProjectID           int64     `json:"projectId"`
	PrescriptionNumbers []string  `json:"prescriptionNumbers"`
	PrintJobID          string    `json:"printJobId"`
	PrintedAt           time.Time `json:"printedAt"`
	OperatorUserID      int64     `json:"operatorUserId"`
	OperatorEmployeeNo  string    `json:"operatorEmployeeNo"`
}

// LabResult 定义相关使用的数据结构。
type LabResult struct {
	ReportID   string    `json:"reportId"`
	ItemCode   string    `json:"itemCode"`
	ItemName   string    `json:"itemName"`
	Result     string    `json:"result"`
	Unit       string    `json:"unit"`
	ReportedAt time.Time `json:"reportedAt"`
}

// ImagingExamination 定义相关使用的数据结构。
type ImagingExamination struct {
	ExaminationID string    `json:"examinationId"`
	Modality      string    `json:"modality"`
	Description   string    `json:"description"`
	Status        string    `json:"status"`
	ViewerURL     string    `json:"viewerUrl"`
	ExaminedAt    time.Time `json:"examinedAt"`
}

// SignAuthorizationRequest 定义相关授权请求使用的数据结构。
type SignAuthorizationRequest struct {
	ProjectID  int64  `json:"projectId"`
	UserID     int64  `json:"userId"`
	EmployeeNo string `json:"employeeNo"`
	Purpose    string `json:"purpose"`
}

// SignAuthorization 定义相关授权使用的数据结构。
type SignAuthorization struct {
	AuthorizationID string `json:"authorizationId"`
	Status          string `json:"status"`
}

// SignRequest 定义相关请求使用的数据结构。
type SignRequest struct {
	AuthorizationID string `json:"authorizationId"`
	Digest          string `json:"digest"`
	Algorithm       string `json:"algorithm"`
}

// SignatureResult 定义签名使用的数据结构。
type SignatureResult struct {
	SignatureID string    `json:"signatureId"`
	Signature   string    `json:"signature"`
	SignedAt    time.Time `json:"signedAt"`
}

// PrintRequest 定义打印请求使用的数据结构。
type PrintRequest struct {
	ProjectID    int64             `json:"projectId"`
	TemplateCode string            `json:"templateCode"`
	DocumentID   string            `json:"documentId"`
	Parameters   map[string]string `json:"parameters"`
}

// RenderedDocument 定义相关文档使用的数据结构。
type RenderedDocument struct {
	ContentType string `json:"contentType"`
	FileName    string `json:"fileName"`
	Content     []byte `json:"-"`
}

// PrintJob 定义打印任务使用的数据结构。
type PrintJob struct {
	JobID  string `json:"jobId"`
	Status string `json:"status"`
}

// MPIClient 定义患者主索引使用的接口契约。
type MPIClient interface {
	SearchPatients(context.Context, PatientSearchQuery) ([]PatientSummary, error)
	GetPatientByCard(context.Context, string) (PatientSummary, error)
}

// HISClient 定义院内系统使用的接口契约。
type HISClient interface {
	GetEncounter(context.Context, string) (Encounter, error)
	ListOrders(context.Context, string) ([]ClinicalOrder, error)
	ListCharges(context.Context, string) ([]Charge, error)
	CreateEmergencyRegistration(context.Context, EmergencyRegistrationRequest) (Encounter, error)
	ListInfusionLabels(context.Context, InfusionLabelQuery) (InfusionLabelPage, error)
	UpdateInfusionLabelSort(context.Context, InfusionLabelSortRequest) error
	MarkInfusionLabelsPrinted(context.Context, InfusionLabelsPrintedRequest) error
}

// LISClient 定义相关使用的接口契约。
type LISClient interface {
	ListLabResults(context.Context, string) ([]LabResult, error)
}

// PACSClient 定义相关使用的接口契约。
type PACSClient interface {
	ListExaminations(context.Context, string) ([]ImagingExamination, error)
}

// CASigner 定义相关使用的接口契约。
type CASigner interface {
	CreateAuthorization(context.Context, SignAuthorizationRequest) (SignAuthorization, error)
	VerifyAuthorization(context.Context, string) (SignAuthorization, error)
	Sign(context.Context, SignRequest) (SignatureResult, error)
}

// PrintService 定义打印服务使用的接口契约。
type PrintService interface {
	Render(context.Context, PrintRequest) (RenderedDocument, error)
	Submit(context.Context, PrintRequest) (PrintJob, error)
}
