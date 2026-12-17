package aesthetic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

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
