package aesthetic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotFound             = errors.New("aesthetic record not found")
	ErrConflict             = errors.New("aesthetic record conflict")
	ErrVersionConflict      = errors.New("aesthetic record version conflict")
	ErrInvalidTransition    = errors.New("invalid aesthetic state transition")
	ErrAppointmentConflict  = errors.New("aesthetic appointment conflicts with an existing resource booking")
	ErrIdempotencyConflict  = errors.New("idempotency key was used for a different request")
	ErrRefundExceedsPayment = errors.New("refund exceeds the confirmed payment balance")
	ErrDailyCloseLocked     = errors.New("daily close is locked")
	ErrSignatureEvidence    = errors.New("signature evidence is incomplete")
	ErrFileEvidence         = errors.New("platform file evidence is invalid")
	ErrInvalidInput         = errors.New("invalid aesthetic input")
)

type Actor struct {
	ProjectID int64
	UserID    int64
	Name      string
}

// Money is a CNY decimal string with exactly two fractional digits. JSON uses a
// string so values never pass through binary floating point.
type Money string

type Customer struct {
	ID            int64      `json:"customerId"`
	ProjectID     int64      `json:"projectId"`
	CustomerNo    string     `json:"customerNo"`
	MPIPatientID  string     `json:"mpiPatientId,omitempty"`
	FullName      string     `json:"fullName"`
	PreferredName string     `json:"preferredName,omitempty"`
	Mobile        string     `json:"mobile,omitempty"`
	WechatID      string     `json:"wechatId,omitempty"`
	Gender        string     `json:"gender,omitempty"`
	BirthDate     *time.Time `json:"birthDate,omitempty"`
	Source        string     `json:"source,omitempty"`
	AllergyNotes  string     `json:"allergyNotes,omitempty"`
	Status        string     `json:"status"`
	Version       int64      `json:"version"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type CustomerInput struct {
	CustomerNo    string     `json:"customerNo"`
	MPIPatientID  string     `json:"mpiPatientId"`
	FullName      string     `json:"fullName"`
	PreferredName string     `json:"preferredName"`
	Mobile        string     `json:"mobile"`
	WechatID      string     `json:"wechatId"`
	Gender        string     `json:"gender"`
	BirthDate     *time.Time `json:"birthDate"`
	Source        string     `json:"source"`
	AllergyNotes  string     `json:"allergyNotes"`
	Status        string     `json:"status"`
	Version       int64      `json:"version"`
}

type CatalogItem struct {
	ID              int64     `json:"catalogItemId"`
	ProjectID       int64     `json:"projectId"`
	ItemCode        string    `json:"itemCode"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	Price           Money     `json:"price"`
	DurationMinutes int       `json:"durationMinutes"`
	Status          string    `json:"status"`
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type CatalogItemInput struct {
	ItemCode        string `json:"itemCode"`
	Name            string `json:"name"`
	Category        string `json:"category"`
	Price           Money  `json:"price"`
	DurationMinutes int    `json:"durationMinutes"`
	Status          string `json:"status"`
	Version         int64  `json:"version"`
}

type PackageItemInput struct {
	CatalogItemID int64 `json:"catalogItemId"`
	Quantity      int   `json:"quantity"`
	UnitPrice     Money `json:"unitPrice"`
}

type PackageInput struct {
	PackageCode string             `json:"packageCode"`
	Name        string             `json:"name"`
	Price       Money              `json:"price"`
	Status      string             `json:"status"`
	Items       []PackageItemInput `json:"items"`
}

type Package struct {
	ID          int64              `json:"packageId"`
	ProjectID   int64              `json:"projectId"`
	PackageCode string             `json:"packageCode"`
	Name        string             `json:"name"`
	Price       Money              `json:"price"`
	Status      string             `json:"status"`
	Version     int64              `json:"version"`
	Items       []PackageItemInput `json:"items"`
	CreatedAt   time.Time          `json:"createdAt"`
}

type Resource struct {
	ID               int64     `json:"resourceId"`
	ProjectID        int64     `json:"projectId"`
	ResourceCode     string    `json:"resourceCode"`
	Type             string    `json:"type"`
	Name             string    `json:"name"`
	SlotMinutes      int       `json:"slotMinutes"`
	ExternalUserID   int64     `json:"externalUserId,omitempty"`
	DepartmentID     int64     `json:"departmentId,omitempty"`
	AestheticStoreID int64     `json:"aestheticStoreId,omitempty"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"createdAt"`
}

type ResourceInput struct {
	ResourceCode     string `json:"resourceCode"`
	Type             string `json:"type"`
	Name             string `json:"name"`
	SlotMinutes      int    `json:"slotMinutes"`
	ExternalUserID   int64  `json:"externalUserId"`
	DepartmentID     int64  `json:"departmentId"`
	AestheticStoreID int64  `json:"aestheticStoreId"`
	Status           string `json:"status"`
}

type WorkScheduleInput struct {
	ResourceID         int64  `json:"resourceId"`
	AestheticStoreID   int64  `json:"aestheticStoreId"`
	ShiftDefinitionID  int64  `json:"shiftDefinitionId"`
	EmployeeScheduleID int64  `json:"employeeScheduleId"`
	ScheduleDate       string `json:"scheduleDate"`
	StartTime          string `json:"startTime"`
	EndTime            string `json:"endTime"`
	Capacity           int    `json:"capacity"`
}

type WorkSchedule struct {
	ID                 int64  `json:"workScheduleId"`
	ProjectID          int64  `json:"projectId"`
	ResourceID         int64  `json:"resourceId"`
	AestheticStoreID   int64  `json:"aestheticStoreId,omitempty"`
	ShiftDefinitionID  int64  `json:"shiftDefinitionId,omitempty"`
	EmployeeScheduleID int64  `json:"employeeScheduleId,omitempty"`
	ScheduleDate       string `json:"scheduleDate"`
	StartTime          string `json:"startTime"`
	EndTime            string `json:"endTime"`
	Capacity           int    `json:"capacity"`
	Status             string `json:"status"`
	Version            int64  `json:"version"`
}

type Appointment struct {
	ID               int64     `json:"appointmentId"`
	ProjectID        int64     `json:"projectId"`
	CustomerID       int64     `json:"customerId"`
	ServiceStoreID   int64     `json:"serviceStoreId"`
	AppointmentNo    string    `json:"appointmentNo"`
	AppointmentType  string    `json:"appointmentType"`
	ScheduledStart   time.Time `json:"scheduledStart"`
	ScheduledEnd     time.Time `json:"scheduledEnd"`
	ConsultantUserID int64     `json:"consultantUserId,omitempty"`
	DepartmentID     int64     `json:"departmentId,omitempty"`
	Status           string    `json:"status"`
	Notes            string    `json:"notes,omitempty"`
	ResourceIDs      []int64   `json:"resourceIds"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type AppointmentInput struct {
	CustomerID       int64     `json:"customerId"`
	ServiceStoreID   int64     `json:"serviceStoreId"`
	AppointmentNo    string    `json:"appointmentNo"`
	AppointmentType  string    `json:"appointmentType"`
	ScheduledStart   time.Time `json:"scheduledStart"`
	ScheduledEnd     time.Time `json:"scheduledEnd"`
	ConsultantUserID int64     `json:"consultantUserId"`
	DepartmentID     int64     `json:"departmentId"`
	Notes            string    `json:"notes"`
	ResourceIDs      []int64   `json:"resourceIds"`
}

type PlanItemInput struct {
	TreatmentPlanItemID int64  `json:"treatmentPlanItemId,omitempty"`
	CatalogItemID       int64  `json:"catalogItemId"`
	PackageID           int64  `json:"packageId"`
	Description         string `json:"description"`
	Quantity            int    `json:"quantity"`
	UnitPrice           Money  `json:"unitPrice"`
}

type ConsultationPlanInput struct {
	ConsultationID int64           `json:"consultationId"`
	AppointmentID  int64           `json:"appointmentId"`
	CustomerID     int64           `json:"customerId"`
	PlanNo         string          `json:"planNo"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary"`
	OwnerUserID    int64           `json:"ownerUserId"`
	Items          []PlanItemInput `json:"items"`
}

type ConsultationPlan struct {
	ConsultationID int64           `json:"consultationId,omitempty"`
	AppointmentID  int64           `json:"appointmentId,omitempty"`
	ID             int64           `json:"treatmentPlanId"`
	ProjectID      int64           `json:"projectId"`
	CustomerID     int64           `json:"customerId"`
	PlanNo         string          `json:"planNo"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary"`
	OwnerUserID    int64           `json:"ownerUserId"`
	Status         string          `json:"status"`
	Version        int64           `json:"version"`
	Items          []PlanItemInput `json:"items"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

type ConsultationInput struct {
	ConsultationNo    string `json:"consultationNo"`
	CustomerID        int64  `json:"customerId"`
	AppointmentID     int64  `json:"appointmentId"`
	ConsultantUserID  int64  `json:"consultantUserId"`
	NeedsSummary      string `json:"needsSummary"`
	Contraindications string `json:"contraindications"`
	Recommendation    string `json:"recommendation"`
}

type Consultation struct {
	ID                int64     `json:"consultationId"`
	ProjectID         int64     `json:"projectId"`
	ConsultationNo    string    `json:"consultationNo"`
	CustomerID        int64     `json:"customerId"`
	AppointmentID     int64     `json:"appointmentId,omitempty"`
	ConsultantUserID  int64     `json:"consultantUserId"`
	NeedsSummary      string    `json:"needsSummary"`
	Contraindications string    `json:"contraindications"`
	Recommendation    string    `json:"recommendation"`
	Status            string    `json:"status"`
	Version           int64     `json:"version"`
	CreatedAt         time.Time `json:"createdAt"`
}

type OrderItemInput struct {
	OrderItemID         int64  `json:"orderItemId,omitempty"`
	TreatmentPlanItemID int64  `json:"treatmentPlanItemId,omitempty"`
	CatalogItemID       int64  `json:"catalogItemId"`
	PackageID           int64  `json:"packageId"`
	Description         string `json:"description"`
	Quantity            int    `json:"quantity"`
	UnitPrice           Money  `json:"unitPrice"`
	FulfilledQuantity   Money  `json:"fulfilledQuantity,omitempty"`
}

type OrderInput struct {
	CustomerID      int64            `json:"customerId"`
	TreatmentPlanID int64            `json:"treatmentPlanId"`
	OrderNo         string           `json:"orderNo"`
	Items           []OrderItemInput `json:"items"`
}

type Order struct {
	ID              int64            `json:"orderId"`
	ProjectID       int64            `json:"projectId"`
	CustomerID      int64            `json:"customerId"`
	TreatmentPlanID int64            `json:"treatmentPlanId,omitempty"`
	OrderNo         string           `json:"orderNo"`
	Total           Money            `json:"total"`
	Paid            Money            `json:"paid"`
	Refunded        Money            `json:"refunded"`
	Status          string           `json:"status"`
	Version         int64            `json:"version"`
	Items           []OrderItemInput `json:"items"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

type OfflinePaymentInput struct {
	Amount      Money  `json:"amount"`
	Method      string `json:"method"`
	ReferenceNo string `json:"referenceNo"`
	Note        string `json:"note"`
}

type Payment struct {
	ID               int64     `json:"paymentId"`
	ProjectID        int64     `json:"projectId"`
	OrderID          int64     `json:"orderId"`
	PaymentNo        string    `json:"paymentNo"`
	Amount           Money     `json:"amount"`
	Refunded         Money     `json:"refunded"`
	Method           string    `json:"method"`
	ReferenceNo      string    `json:"referenceNo,omitempty"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	ConfirmedAt      time.Time `json:"confirmedAt"`
	IdempotentReplay bool      `json:"idempotentReplay,omitempty"`
}

type RefundInput struct {
	Amount Money  `json:"amount"`
	Reason string `json:"reason"`
}

type Refund struct {
	ID               int64     `json:"refundId"`
	ProjectID        int64     `json:"projectId"`
	PaymentID        int64     `json:"paymentId"`
	OrderID          int64     `json:"orderId"`
	RefundNo         string    `json:"refundNo"`
	Amount           Money     `json:"amount"`
	Reason           string    `json:"reason"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	ConfirmedAt      time.Time `json:"confirmedAt"`
	IdempotentReplay bool      `json:"idempotentReplay,omitempty"`
}

type TreatmentInput struct {
	CustomerID          int64      `json:"customerId"`
	OrderID             int64      `json:"orderId"`
	OrderItemID         int64      `json:"orderItemId"`
	TreatmentPlanItemID int64      `json:"treatmentPlanItemId"`
	CatalogItemID       int64      `json:"catalogItemId"`
	AppointmentID       int64      `json:"appointmentId"`
	TreatmentNo         string     `json:"treatmentNo"`
	ProcedureName       string     `json:"procedureName"`
	PerformedBy         int64      `json:"performedBy"`
	PerformedAt         time.Time  `json:"performedAt"`
	TreatmentEndedAt    *time.Time `json:"treatmentEndedAt"`
	TreatmentSite       string     `json:"treatmentSite"`
	ClinicalNotes       string     `json:"clinicalNotes"`
}

type TreatmentRecord struct {
	ID                  int64      `json:"treatmentRecordId"`
	ProjectID           int64      `json:"projectId"`
	CustomerID          int64      `json:"customerId"`
	OrderID             int64      `json:"orderId,omitempty"`
	AppointmentID       int64      `json:"appointmentId,omitempty"`
	OrderItemID         int64      `json:"orderItemId,omitempty"`
	TreatmentPlanItemID int64      `json:"treatmentPlanItemId,omitempty"`
	CatalogItemID       int64      `json:"catalogItemId"`
	TreatmentNo         string     `json:"treatmentNo"`
	ProcedureName       string     `json:"procedureName"`
	PerformedBy         int64      `json:"performedBy"`
	PerformedAt         time.Time  `json:"performedAt"`
	TreatmentEndedAt    *time.Time `json:"treatmentEndedAt,omitempty"`
	TreatmentSite       string     `json:"treatmentSite"`
	ClinicalNotes       string     `json:"clinicalNotes"`
	Status              string     `json:"status"`
	Version             int64      `json:"version"`
	SignedAt            *time.Time `json:"signedAt,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
}

type TreatmentExecutionContext struct {
	PlanStatus             string
	OrderStatus            string
	OrderTotal             Money
	OrderPaid              Money
	OrderItemQuantity      Money
	OrderItemFulfilled     Money
	AppointmentStatus      string
	AppointmentStart       time.Time
	AppointmentEnd         time.Time
	PractitionerResourceID int64
	PractitionerUserID     int64
	EmployeeScheduleID     int64
}

type SignatureEvidence struct {
	SignerUserID      int64     `json:"signerUserId"`
	SignerName        string    `json:"signerName"`
	SignerRole        string    `json:"signerRole"`
	Method            string    `json:"method"`
	SignedAt          time.Time `json:"signedAt"`
	SignatureDigest   string    `json:"signatureDigest"`
	SignedContentHash string    `json:"signedContentHash"`
	IPAddress         string    `json:"ipAddress"`
	UserAgent         string    `json:"userAgent"`
}

type TreatmentCorrectionInput struct {
	Reason         string `json:"reason"`
	CorrectedNotes string `json:"correctedNotes"`
	Version        int64  `json:"version"`
}

type PlatformFileMetadata struct {
	FileID       int64
	ProjectID    int64
	SHA256       string
	Purpose      string
	BusinessType string
	BusinessID   string
	Status       string
}

type PlatformFileClient interface {
	GetFileMetadata(context.Context, int64, int64) (PlatformFileMetadata, error)
}

type TreatmentAttachmentInput struct {
	FileID  int64  `json:"fileId"`
	SHA256  string `json:"sha256"`
	Purpose string `json:"purpose"`
	Version int64  `json:"version"`
}

type TreatmentAttachment struct {
	ID                int64     `json:"treatmentAttachmentId"`
	ProjectID         int64     `json:"projectId"`
	TreatmentRecordID int64     `json:"treatmentRecordId"`
	FileID            int64     `json:"fileId"`
	SHA256            string    `json:"sha256"`
	Purpose           string    `json:"purpose"`
	Version           int64     `json:"version"`
	TreatmentVersion  int64     `json:"treatmentVersion"`
	CreatedAt         time.Time `json:"createdAt"`
}

type ConsentTemplateInput struct {
	TemplateCode       string          `json:"templateCode"`
	TemplateName       string          `json:"templateName"`
	TemplateRevision   int             `json:"templateRevision"`
	FileID             int64           `json:"fileId,omitempty"`
	FileSHA256         string          `json:"fileSha256,omitempty"`
	DynamicFormID      string          `json:"dynamicFormId,omitempty"`
	DynamicFormVersion int             `json:"dynamicFormVersion,omitempty"`
	DefinitionSnapshot json.RawMessage `json:"definitionSnapshot,omitempty"`
	DefinitionSHA256   string          `json:"definitionSha256,omitempty"`
}

type ConsentTemplate struct {
	ID                 int64           `json:"consentTemplateId"`
	ProjectID          int64           `json:"projectId"`
	TemplateCode       string          `json:"templateCode"`
	TemplateName       string          `json:"templateName"`
	TemplateRevision   int             `json:"templateRevision"`
	FileID             int64           `json:"fileId"`
	FileSHA256         string          `json:"fileSha256"`
	DynamicFormID      string          `json:"dynamicFormId,omitempty"`
	DynamicFormVersion int             `json:"dynamicFormVersion,omitempty"`
	DefinitionSnapshot json.RawMessage `json:"definitionSnapshot,omitempty"`
	DefinitionSHA256   string          `json:"definitionSha256,omitempty"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
}

type ConsentSignatureInput struct {
	ConsentTemplateID int64             `json:"consentTemplateId"`
	CustomerID        int64             `json:"customerId"`
	TreatmentRecordID int64             `json:"treatmentRecordId"`
	FileID            int64             `json:"fileId"`
	FileSHA256        string            `json:"fileSha256"`
	FormData          json.RawMessage   `json:"formData,omitempty"`
	FormDataSHA256    string            `json:"formDataSha256,omitempty"`
	TemplateVersion   int64             `json:"templateVersion"`
	Evidence          SignatureEvidence `json:"evidence"`
}

type ConsentSignature struct {
	ID                 int64             `json:"consentSignatureId"`
	ProjectID          int64             `json:"projectId"`
	ConsentTemplateID  int64             `json:"consentTemplateId"`
	CustomerID         int64             `json:"customerId"`
	TreatmentRecordID  int64             `json:"treatmentRecordId,omitempty"`
	FileID             int64             `json:"fileId"`
	FileSHA256         string            `json:"fileSha256"`
	DynamicFormID      string            `json:"dynamicFormId,omitempty"`
	DynamicFormVersion int               `json:"dynamicFormVersion,omitempty"`
	DefinitionSnapshot json.RawMessage   `json:"definitionSnapshot,omitempty"`
	DefinitionSHA256   string            `json:"definitionSha256,omitempty"`
	FormData           json.RawMessage   `json:"formData,omitempty"`
	FormDataSHA256     string            `json:"formDataSha256,omitempty"`
	Evidence           SignatureEvidence `json:"evidence"`
	Status             string            `json:"status"`
	Version            int64             `json:"version"`
}

func ConsentContentHash(definitionSHA256, formDataSHA256 string) string {
	digest := sha256.Sum256([]byte(strings.ToLower(definitionSHA256) + ":" + strings.ToLower(formDataSHA256)))
	return hex.EncodeToString(digest[:])
}

type FollowUpInput struct {
	CustomerID        int64     `json:"customerId"`
	TreatmentRecordID int64     `json:"treatmentRecordId"`
	ScheduledAt       time.Time `json:"scheduledAt"`
	Channel           string    `json:"channel"`
	AssigneeUserID    int64     `json:"assigneeUserId"`
	Notes             string    `json:"notes"`
}

type FollowUp struct {
	ID                int64      `json:"followUpId"`
	ProjectID         int64      `json:"projectId"`
	CustomerID        int64      `json:"customerId"`
	TreatmentRecordID int64      `json:"treatmentRecordId,omitempty"`
	ScheduledAt       time.Time  `json:"scheduledAt"`
	Channel           string     `json:"channel"`
	AssigneeUserID    int64      `json:"assigneeUserId"`
	Status            string     `json:"status"`
	Notes             string     `json:"notes"`
	Outcome           string     `json:"outcome,omitempty"`
	CompletedAt       *time.Time `json:"completedAt,omitempty"`
	Version           int64      `json:"version"`
}

type DailyCloseInput struct {
	BusinessDate string `json:"businessDate"`
}

type DailyClose struct {
	ID           int64     `json:"dailyClosureId"`
	ProjectID    int64     `json:"projectId"`
	BusinessDate string    `json:"businessDate"`
	OrderCount   int64     `json:"orderCount"`
	PaymentCount int64     `json:"paymentCount"`
	Gross        Money     `json:"gross"`
	Refund       Money     `json:"refund"`
	Net          Money     `json:"net"`
	Status       string    `json:"status"`
	Version      int64     `json:"version"`
	ClosedBy     int64     `json:"closedBy"`
	ClosedAt     time.Time `json:"closedAt"`
}

type DailyCloseReopenInput struct {
	Reason string `json:"reason"`
}

type DailyCloseReopenApprovalInput struct {
	Reason string `json:"reason"`
}

type DailyCloseReopenRequest struct {
	ID             int64      `json:"reopenRequestId"`
	ProjectID      int64      `json:"projectId"`
	DailyClosureID int64      `json:"dailyClosureId"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"`
	RequestedBy    int64      `json:"requestedBy"`
	RequestedAt    time.Time  `json:"requestedAt"`
	ApprovedBy     int64      `json:"approvedBy,omitempty"`
	ApprovedAt     *time.Time `json:"approvedAt,omitempty"`
	ApprovalReason string     `json:"approvalReason,omitempty"`
	Version        int64      `json:"version"`
}

type ImportJobInput struct {
	ImportType string           `json:"importType"`
	FileID     int64            `json:"fileId"`
	FileName   string           `json:"fileName"`
	ObjectKey  string           `json:"objectKey"`
	Checksum   string           `json:"checksum"`
	SHA256     string           `json:"sha256"`
	Rows       []ImportRowInput `json:"rows,omitempty"`
}

type ImportRowInput struct {
	RowNumber int64          `json:"rowNumber"`
	Data      map[string]any `json:"data"`
}

type ImportJob struct {
	ID               int64      `json:"importJobId"`
	ProjectID        int64      `json:"projectId"`
	ImportType       string     `json:"importType"`
	FileName         string     `json:"fileName"`
	ObjectKey        string     `json:"objectKey"`
	Checksum         string     `json:"checksum"`
	Status           string     `json:"status"`
	TotalRows        int64      `json:"totalRows"`
	SucceededRows    int64      `json:"succeededRows"`
	FailedRows       int64      `json:"failedRows"`
	ErrorSummary     string     `json:"errorSummary,omitempty"`
	Version          int64      `json:"version"`
	CompletedAt      *time.Time `json:"completedAt,omitempty"`
	IdempotentReplay bool       `json:"idempotentReplay,omitempty"`
}

type ImportProgressInput struct {
	Status        string `json:"status"`
	TotalRows     int64  `json:"totalRows"`
	SucceededRows int64  `json:"succeededRows"`
	FailedRows    int64  `json:"failedRows"`
	ErrorSummary  string `json:"errorSummary"`
	Version       int64  `json:"version"`
}

type PageQuery struct {
	Page                  int
	PageSize              int
	Query                 string
	Status                string
	Source                string
	StartDate             string
	EndDate               string
	CustomerID            int64
	AestheticStoreID      int64
	AestheticDepartmentID int64
	AestheticEmployeeID   int64
	OrganizationID        int64
	// StoreScope is an internal row-scope filter. nil means unrestricted; a
	// non-nil scope with no store IDs intentionally matches no rows.
	StoreScope *StoreAccessScope
}

type Permissions struct {
	Query   bool `json:"query"`
	Create  bool `json:"create"`
	Update  bool `json:"update"`
	Delete  bool `json:"delete"`
	Export  bool `json:"export"`
	Import  bool `json:"import"`
	Approve bool `json:"approve"`
}

type Page struct {
	Items       []map[string]any `json:"items"`
	Total       int64            `json:"total"`
	Page        int              `json:"page"`
	PageSize    int              `json:"pageSize"`
	Permissions Permissions      `json:"permissions"`
}

type ReportSummary struct {
	ProjectID        int64       `json:"projectId"`
	From             string      `json:"from"`
	To               string      `json:"to"`
	CustomerCount    int64       `json:"customerCount"`
	AppointmentCount int64       `json:"appointmentCount"`
	OrderCount       int64       `json:"orderCount"`
	Gross            Money       `json:"gross"`
	Refund           Money       `json:"refund"`
	Net              Money       `json:"net"`
	Permissions      Permissions `json:"permissions"`
}

type CustomerTimelineItem struct {
	EventType  string    `json:"eventType"`
	EventID    int64     `json:"eventId"`
	OccurredAt time.Time `json:"occurredAt"`
	Title      string    `json:"title"`
	Status     string    `json:"status"`
}

type CustomerTimeline struct {
	ProjectID  int64                  `json:"projectId"`
	CustomerID int64                  `json:"customerId"`
	Items      []CustomerTimelineItem `json:"items"`
}

type Repository interface {
	List(context.Context, int64, string, PageQuery) (Page, error)
	Dashboard(context.Context, int64) (map[string]any, error)
	ReportSummary(context.Context, int64, string, string) (ReportSummary, error)
	CreateCustomer(context.Context, Actor, CustomerInput) (Customer, error)
	GetCustomer(context.Context, Actor, int64) (Customer, error)
	UpdateCustomer(context.Context, Actor, int64, CustomerInput) (Customer, error)
	CreateCatalogItem(context.Context, Actor, CatalogItemInput) (CatalogItem, error)
	CreatePackage(context.Context, Actor, PackageInput) (Package, error)
	CreateResource(context.Context, Actor, ResourceInput) (Resource, error)
	CreateWorkSchedule(context.Context, Actor, WorkScheduleInput) (WorkSchedule, error)
	CreateAppointment(context.Context, Actor, AppointmentInput) (Appointment, error)
	TransitionAppointment(context.Context, Actor, int64, int64, string) (Appointment, error)
	CreateConsultation(context.Context, Actor, ConsultationInput) (Consultation, error)
	TransitionConsultation(context.Context, Actor, int64, int64, string) (Consultation, error)
	CreateConsultationPlan(context.Context, Actor, ConsultationPlanInput) (ConsultationPlan, error)
	TransitionConsultationPlan(context.Context, Actor, int64, int64, string) (ConsultationPlan, error)
	CreateOrder(context.Context, Actor, OrderInput) (Order, error)
	TransitionOrder(context.Context, Actor, int64, int64, string) (Order, error)
	ConfirmOfflinePayment(context.Context, Actor, int64, string, OfflinePaymentInput) (Payment, error)
	RefundPayment(context.Context, Actor, int64, string, RefundInput) (Refund, error)
	CreateTreatment(context.Context, Actor, TreatmentInput) (TreatmentRecord, error)
	SignTreatment(context.Context, Actor, int64, int64, SignatureEvidence) (TreatmentRecord, error)
	CorrectTreatment(context.Context, Actor, int64, TreatmentCorrectionInput) (TreatmentRecord, error)
	AttachTreatmentFile(context.Context, Actor, int64, TreatmentAttachmentInput) (TreatmentAttachment, error)
	CreateConsentTemplate(context.Context, Actor, ConsentTemplateInput) (ConsentTemplate, error)
	SignConsent(context.Context, Actor, ConsentSignatureInput) (ConsentSignature, error)
	CreateFollowUp(context.Context, Actor, FollowUpInput) (FollowUp, error)
	TransitionFollowUp(context.Context, Actor, int64, int64, string, string) (FollowUp, error)
	CloseDay(context.Context, Actor, DailyCloseInput) (DailyClose, error)
	GetDailyClose(context.Context, int64, string) (DailyClose, error)
	RequestDailyCloseReopen(context.Context, Actor, int64, DailyCloseReopenInput) (DailyCloseReopenRequest, error)
	ApproveDailyCloseReopen(context.Context, Actor, int64, int64, DailyCloseReopenApprovalInput) (DailyCloseReopenRequest, error)
	CreateImportJob(context.Context, Actor, string, ImportJobInput) (ImportJob, error)
	UpdateImportJob(context.Context, Actor, int64, ImportProgressInput) (ImportJob, error)
	PreviewImport(context.Context, Actor, ImportJobInput) (ImportJob, error)
	CommitImport(context.Context, Actor, int64, int64, string) (ImportJob, error)
	ListImportErrors(context.Context, int64, int64, PageQuery) (Page, error)
	CustomerTimeline(context.Context, int64, int64) (CustomerTimeline, error)
	CreateAestheticStore(context.Context, Actor, AestheticStoreInput) (AestheticStore, error)
	UpdateAestheticStore(context.Context, Actor, int64, int64, AestheticStoreInput) (AestheticStore, error)
	CreatePlatformStoreMapping(context.Context, Actor, PlatformStoreMappingInput) (PlatformStoreMapping, error)
	UpdatePlatformStoreMapping(context.Context, Actor, int64, int64, PlatformStoreMappingInput) (PlatformStoreMapping, error)
	CreateCustomerOwnership(context.Context, Actor, CustomerOwnershipInput) (CustomerOwnership, error)
	UpdateCustomerOwnership(context.Context, Actor, int64, int64, CustomerOwnershipInput) (CustomerOwnership, error)
	CreateCustomerServiceRelation(context.Context, Actor, CustomerServiceRelationInput) (CustomerServiceRelation, error)
	UpdateCustomerServiceRelation(context.Context, Actor, int64, int64, CustomerServiceRelationInput) (CustomerServiceRelation, error)
	CreateVisitReception(context.Context, Actor, VisitReceptionInput) (VisitReception, error)
	UpdateVisitReception(context.Context, Actor, int64, int64, VisitReceptionInput) (VisitReception, error)
	CreateShiftDefinition(context.Context, Actor, ShiftDefinitionInput) (ShiftDefinition, error)
	UpdateShiftDefinition(context.Context, Actor, int64, int64, ShiftDefinitionInput) (ShiftDefinition, error)
	CreateEmployeeSchedule(context.Context, Actor, EmployeeScheduleInput) (EmployeeSchedule, error)
	UpdateEmployeeSchedule(context.Context, Actor, int64, int64, EmployeeScheduleInput) (EmployeeSchedule, error)
	CreateOrganization(context.Context, Actor, OrganizationInput) (Organization, error)
	UpdateOrganization(context.Context, Actor, int64, int64, OrganizationInput) (Organization, error)
	CreateAestheticDepartment(context.Context, Actor, AestheticDepartmentInput) (AestheticDepartment, error)
	UpdateAestheticDepartment(context.Context, Actor, int64, int64, AestheticDepartmentInput) (AestheticDepartment, error)
	CreateAestheticEmployee(context.Context, Actor, AestheticEmployeeInput) (AestheticEmployee, error)
	UpdateAestheticEmployee(context.Context, Actor, int64, int64, AestheticEmployeeInput) (AestheticEmployee, error)
	CreateCustomerServiceAssignment(context.Context, Actor, CustomerServiceAssignmentInput) (CustomerServiceAssignment, error)
	UpdateCustomerServiceAssignment(context.Context, Actor, int64, int64, CustomerServiceAssignmentInput) (CustomerServiceAssignment, error)
	CreateDepartmentSchedule(context.Context, Actor, DepartmentScheduleInput) (DepartmentSchedule, error)
	UpdateDepartmentSchedule(context.Context, Actor, int64, int64, DepartmentScheduleInput) (DepartmentSchedule, error)
	TransferCustomerOwnership(context.Context, Actor, CustomerOwnershipTransferInput) (CustomerOwnershipTransfer, error)
	TransferCustomerServiceAssignments(context.Context, Actor, string, CustomerServiceAssignmentTransferInput) (CustomerServiceAssignmentTransfer, error)
}

func ValidateAppointment(input AppointmentInput) error {
	if input.CustomerID <= 0 || input.ServiceStoreID <= 0 || strings.TrimSpace(input.AppointmentNo) == "" || !input.ScheduledEnd.After(input.ScheduledStart) || len(input.ResourceIDs) == 0 {
		return ErrInvalidInput
	}
	switch strings.ToUpper(strings.TrimSpace(input.AppointmentType)) {
	case "CONSULTATION", "REVIEW", "TREATMENT":
	default:
		return ErrInvalidInput
	}
	seen := make(map[int64]bool, len(input.ResourceIDs))
	for _, id := range input.ResourceIDs {
		if id <= 0 || seen[id] {
			return ErrInvalidInput
		}
		seen[id] = true
	}
	return nil
}

func ValidateSignatureEvidence(evidence SignatureEvidence) error {
	if evidence.SignerUserID <= 0 || strings.TrimSpace(evidence.SignerName) == "" || strings.TrimSpace(evidence.SignerRole) == "" || strings.TrimSpace(evidence.Method) == "" || evidence.SignedAt.IsZero() || !isSHA256(evidence.SignatureDigest) || !isSHA256(evidence.SignedContentHash) || strings.TrimSpace(evidence.IPAddress) == "" || strings.TrimSpace(evidence.UserAgent) == "" {
		return ErrSignatureEvidence
	}
	return nil
}

func ValidateTreatmentExecution(actor Actor, input TreatmentInput, facts TreatmentExecutionContext) error {
	if actor.ProjectID <= 0 || actor.UserID <= 0 || input.CustomerID <= 0 || input.OrderID <= 0 || input.OrderItemID <= 0 || input.TreatmentPlanItemID <= 0 || input.AppointmentID <= 0 || input.CatalogItemID <= 0 || input.PerformedBy != actor.UserID {
		return ErrInvalidInput
	}
	if strings.ToUpper(strings.TrimSpace(facts.PlanStatus)) != "APPROVED" {
		return ErrInvalidTransition
	}
	orderTotal, err := ParseMoney(facts.OrderTotal)
	if err != nil {
		return ErrInvalidInput
	}
	orderPaid, err := ParseMoney(facts.OrderPaid)
	if err != nil {
		return ErrInvalidInput
	}
	orderStatus := strings.ToUpper(strings.TrimSpace(facts.OrderStatus))
	if orderPaid < orderTotal || (orderStatus != "PAID" && !(orderTotal == 0 && orderStatus == "CONFIRMED")) {
		return ErrInvalidTransition
	}
	quantity, err := ParseMoney(facts.OrderItemQuantity)
	if err != nil {
		return ErrInvalidInput
	}
	fulfilled, err := ParseMoney(facts.OrderItemFulfilled)
	if err != nil || quantity-fulfilled < 100 {
		return ErrInvalidTransition
	}
	if strings.ToUpper(strings.TrimSpace(facts.AppointmentStatus)) != "IN_SERVICE" || facts.AppointmentStart.IsZero() || !facts.AppointmentEnd.After(facts.AppointmentStart) {
		return ErrInvalidTransition
	}
	started := input.PerformedAt.UTC()
	if started.Before(facts.AppointmentStart.UTC()) || !started.Before(facts.AppointmentEnd.UTC()) {
		return ErrInvalidInput
	}
	if input.TreatmentEndedAt != nil {
		ended := input.TreatmentEndedAt.UTC()
		if ended.Before(started) || ended.After(facts.AppointmentEnd.UTC()) {
			return ErrInvalidInput
		}
	}
	if facts.PractitionerResourceID <= 0 || facts.PractitionerUserID != input.PerformedBy || facts.EmployeeScheduleID <= 0 {
		return ErrInvalidInput
	}
	return nil
}

func ValidateRefund(confirmed, refunded, requested Money) error {
	confirmedMinor, err := ParseMoney(confirmed)
	if err != nil {
		return ErrInvalidInput
	}
	refundedMinor, err := ParseMoney(refunded)
	if err != nil {
		return ErrInvalidInput
	}
	requestedMinor, err := ParseMoney(requested)
	if err != nil || requestedMinor <= 0 {
		return ErrInvalidInput
	}
	if requestedMinor > confirmedMinor-refundedMinor {
		return ErrRefundExceedsPayment
	}
	return nil
}

func ParseMoney(value Money) (int64, error) {
	text := string(value)
	if len(text) < 4 || len(text) > 19 || text[0] == '-' {
		return 0, ErrInvalidInput
	}
	parts := strings.Split(text, ".")
	if len(parts) != 2 || len(parts[0]) == 0 || len(parts[0]) > 16 || len(parts[1]) != 2 {
		return 0, ErrInvalidInput
	}
	for _, part := range parts {
		for _, char := range part {
			if char < '0' || char > '9' {
				return 0, ErrInvalidInput
			}
		}
	}
	major, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || major > (mathMaxMoneyMinor-99)/100 {
		return 0, ErrInvalidInput
	}
	minor, _ := strconv.ParseInt(parts[1], 10, 64)
	return major*100 + minor, nil
}

const mathMaxMoneyMinor int64 = 999999999999999999

func FormatMoney(minor int64) Money {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return Money(fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100))
}

func ValidateDailyCloseMutable(status string) error {
	if strings.EqualFold(status, "LOCKED") {
		return ErrDailyCloseLocked
	}
	return nil
}

var transitions = map[string]map[string]map[string]bool{
	"appointment": {
		"REQUESTED":  {"CONFIRMED": true},
		"CONFIRMED":  {"ARRIVED": true},
		"ARRIVED":    {"IN_SERVICE": true},
		"IN_SERVICE": {"COMPLETED": true},
	},
	"plan": {
		"DRAFT":    {"PROPOSED": true, "CANCELLED": true},
		"PROPOSED": {"ACCEPTED": true, "REJECTED": true, "CANCELLED": true},
		"ACCEPTED": {"APPROVED": true, "CANCELLED": true},
	},
	"consultation": {
		"DRAFT": {"COMPLETED": true},
	},
	"order": {
		"DRAFT":          {"CONFIRMED": true, "CANCELLED": true},
		"CONFIRMED":      {"PARTIALLY_PAID": true, "PAID": true, "CANCELLED": true},
		"PARTIALLY_PAID": {"PAID": true},
		"PAID":           {"REFUNDED": true},
	},
	"treatment": {
		"DRAFT":  {"SIGNED": true},
		"SIGNED": {"AMENDED": true},
	},
	"follow_up": {
		"PENDING": {"COMPLETED": true, "CANCELLED": true},
	},
	"import": {
		"PENDING":    {"PROCESSING": true, "FAILED": true},
		"PROCESSING": {"COMPLETED": true, "FAILED": true},
	},
}

func isSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}

func ValidateTransition(kind, current, next string) error {
	kind = strings.ToLower(strings.TrimSpace(kind))
	current = strings.ToUpper(strings.TrimSpace(current))
	next = strings.ToUpper(strings.TrimSpace(next))
	if current == "" || next == "" || !transitions[kind][current][next] {
		return fmt.Errorf("%w: %s %s -> %s", ErrInvalidTransition, kind, current, next)
	}
	return nil
}

func RequireIdempotencyKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 128 {
		return ErrInvalidInput
	}
	return nil
}
