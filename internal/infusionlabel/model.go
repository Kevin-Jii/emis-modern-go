// Package infusionlabel implements the project-scoped infusion-label workflow.
// Clinical label rows remain owned by HIS; this package validates filters,
// authorization scope, sorting, printing, and audit effects without fabricating
// medical data when an external adapter is unavailable.
package infusionlabel

import (
	"context"
	"errors"
	"time"

	"emis-unified-go/internal/model"
)

const (
	// ModuleCode is the project permission module protecting infusion labels.
	ModuleCode = "NURSE_INFUSION_LABEL"
	// PrintTemplateCode is the deployment-level PrintService template identifier.
	PrintTemplateCode = "EMIS_INFUSION_LABEL"
	// PrintStatusUnprinted filters labels that have not been printed.
	PrintStatusUnprinted = "UNPRINTED"
	// PrintStatusPrinted filters labels already submitted to printing.
	PrintStatusPrinted = "PRINTED"
	// PrintModePreview renders a PDF without changing the HIS print state.
	PrintModePreview = "PREVIEW"
	// PrintModePrint submits a printer job and then marks the labels in HIS.
	PrintModePrint = "PRINT"
)

var (
	// ErrInvalidQuery indicates invalid patient, date, status, or pagination filters.
	ErrInvalidQuery = errors.New("输液贴查询条件无效")
	// ErrInvalidSort indicates an invalid prescription number or target order.
	ErrInvalidSort = errors.New("输液贴排序参数无效")
	// ErrInvalidPrint indicates an empty, duplicate-only, or oversized print request.
	ErrInvalidPrint = errors.New("输液贴打印参数无效")
	// ErrDataScopeDenied hides whether an out-of-scope prescription exists.
	ErrDataScopeDenied = errors.New("输液贴不在当前数据权限范围内")
	// ErrAuditUnavailable prevents external mutations when their attempt cannot be audited.
	ErrAuditUnavailable = errors.New("输液贴审计存储不可用")
)

// Medication is one medication line displayed on an infusion label.
type Medication struct {
	AdministrationRoute string `json:"administrationRoute"`
	OrderName           string `json:"orderName"`
	Dosage              string `json:"dosage"`
	Warning             bool   `json:"warning"`
}

// Label is one prescription group returned by HIS. DepartmentID and OwnerUserID
// are retained only for server-side row authorization and are not exposed or printed.
type Label struct {
	PrescriptionNumber  string       `json:"prescriptionNumber"`
	SortOrder           int          `json:"sortOrder"`
	EncounterSequence   int64        `json:"encounterSequence"`
	DepartmentName      string       `json:"departmentName"`
	PrintHour           string       `json:"printHour"`
	PrintDate           string       `json:"printDate"`
	PatientName         string       `json:"patientName"`
	PatientID           string       `json:"patientId"`
	MedicalRecordNumber string       `json:"medicalRecordNumber"`
	OutpatientNumber    string       `json:"outpatientNumber"`
	BedNumber           string       `json:"bedNumber"`
	AgeValue            string       `json:"ageValue"`
	AgeUnit             string       `json:"ageUnit"`
	BirthDate           string       `json:"birthDate"`
	AdministrationRoute string       `json:"administrationRoute"`
	InfusionDrops       string       `json:"infusionDrops"`
	StartedAt           string       `json:"startedAt"`
	PrintedAt           string       `json:"printedAt"`
	PrintStatus         string       `json:"printStatus"`
	Medications         []Medication `json:"medications"`
	DepartmentID        int64        `json:"-"`
	OwnerUserID         int64        `json:"-"`
}

// Query defines the supported infusion-label filters and standard page window.
type Query struct {
	EncounterSequence int64
	ExecutionDate     string
	PrintStatus       string
	PageNumber        int
	PageSize          int
}

// Page is the row-scoped infusion-label list response.
type Page struct {
	Rows       []Label `json:"rows"`
	Total      int     `json:"total"`
	PageNumber int     `json:"pageNum"`
	PageSize   int     `json:"pageSize"`
}

// SortInput moves one prescription group to a target sort position.
type SortInput struct {
	SortOrder int `json:"sortOrder"`
}

// PrintInput requests a preview or printer job for selected prescription groups.
type PrintInput struct {
	PrescriptionNumbers []string `json:"prescriptionNumbers"`
	Mode                string   `json:"mode"`
}

// PrintResult returns either preview content or the accepted printer job.
// PreviewContent is base64-encoded and is omitted for physical printing.
type PrintResult struct {
	Mode           string `json:"mode"`
	TemplateCode   string `json:"templateCode"`
	LabelCount     int    `json:"labelCount"`
	JobID          string `json:"jobId,omitempty"`
	Status         string `json:"status"`
	ContentType    string `json:"contentType,omitempty"`
	FileName       string `json:"fileName,omitempty"`
	PreviewContent string `json:"previewContent,omitempty"`
}

// AuditEvent contains immutable HTTP context stored with external operations.
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository persists audit events for external infusion-label operations.
// Metadata must contain only operation status, counts, and non-clinical flags.
type Repository interface {
	RecordInfusionLabelAudit(context.Context, model.User, AuditEvent, map[string]any) error
}

// ExternalPolicy controls HIS read retries and HIS/PrintService deadlines.
// Only ListInfusionLabels reads use HISMaxRetries; all mutations run once.
type ExternalPolicy struct {
	HISTimeout    time.Duration
	PrintTimeout  time.Duration
	HISMaxRetries int
	RetryDelay    time.Duration
}
