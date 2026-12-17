package aesthetic

import (
	"context"
	"time"
)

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
