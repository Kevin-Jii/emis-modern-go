// Package infusionlabel（输液标签）定义标签查询、排序、打印和审计使用的领域契约。
//
// 文件名称：model.go
// 功能说明：实现业务模块相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package infusionlabel

import (
	"context"
	"errors"
	"time"

	"emis-unified-go/internal/model"
)

const (
	// ModuleCode 定义模块编码使用的固定值或共享状态。
	ModuleCode = "NURSE_INFUSION_LABEL"
	// PrintTemplateCode 定义打印模板编码使用的固定值或共享状态。
	PrintTemplateCode = "EMIS_INFUSION_LABEL"
	// PrintStatusUnprinted 定义打印状态使用的固定值或共享状态。
	PrintStatusUnprinted = "UNPRINTED"
	// PrintStatusPrinted 定义打印状态使用的固定值或共享状态。
	PrintStatusPrinted = "PRINTED"
	// PrintModePreview 定义打印使用的固定值或共享状态。
	PrintModePreview = "PREVIEW"
	// PrintModePrint 定义打印打印使用的固定值或共享状态。
	PrintModePrint = "PRINT"
)

var (
	// ErrInvalidQuery 定义相关查询使用的固定值或共享状态。
	ErrInvalidQuery = errors.New("输液贴查询条件无效")
	// ErrInvalidSort 定义相关排序使用的固定值或共享状态。
	ErrInvalidSort = errors.New("输液贴排序参数无效")
	// ErrInvalidPrint 定义相关打印使用的固定值或共享状态。
	ErrInvalidPrint = errors.New("输液贴打印参数无效")
	// ErrDataScopeDenied 定义相关数据数据范围使用的固定值或共享状态。
	ErrDataScopeDenied = errors.New("输液贴不在当前数据权限范围内")
	// ErrAuditUnavailable 定义相关审计不可用状态使用的固定值或共享状态。
	ErrAuditUnavailable = errors.New("输液贴审计存储不可用")
)

// Medication 定义药品使用的数据结构。
type Medication struct {
	AdministrationRoute string `json:"administrationRoute"`
	OrderName           string `json:"orderName"`
	Dosage              string `json:"dosage"`
	Warning             bool   `json:"warning"`
}

// Label 定义标签使用的数据结构。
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

// Query 定义查询使用的数据结构。
type Query struct {
	EncounterSequence int64
	ExecutionDate     string
	PrintStatus       string
	PageNumber        int
	PageSize          int
}

// Page 定义页面使用的数据结构。
type Page struct {
	Rows       []Label `json:"rows"`
	Total      int     `json:"total"`
	PageNumber int     `json:"pageNum"`
	PageSize   int     `json:"pageSize"`
}

// SortInput 定义排序输入使用的数据结构。
type SortInput struct {
	SortOrder int `json:"sortOrder"`
}

// PrintInput 定义打印输入使用的数据结构。
type PrintInput struct {
	PrescriptionNumbers []string `json:"prescriptionNumbers"`
	Mode                string   `json:"mode"`
}

// PrintResult 定义打印使用的数据结构。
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

// AuditEvent 定义审计事件使用的数据结构。
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository 定义相关使用的接口契约。
type Repository interface {
	RecordInfusionLabelAudit(context.Context, model.User, AuditEvent, map[string]any) error
}

// ExternalPolicy 定义外部系统使用的数据结构。
type ExternalPolicy struct {
	HISTimeout    time.Duration
	PrintTimeout  time.Duration
	HISMaxRetries int
	RetryDelay    time.Duration
}
