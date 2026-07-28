// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：nurse_workstation.go
// 功能说明：定义护士工作站相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const (
	NurseWorkstationModuleCode = "menu_workstation_nurse"
	NurseWorkstationTitle      = "护士工作站"
	NurseWorkstationSource     = "menu-workstation-nurse"
	NurseWorkstationTable      = "nurse_workstation_records"
)

const (
	NurseResourceOrders         = "orders"
	NurseResourceExecutions     = "executions"
	NurseResourceCharges        = "charges"
	NurseResourceShifts         = "shifts"
	NurseResourceShiftTemplates = "shift-templates"
	NurseResourceInspections    = "inspections"
	NurseResourceConsultations  = "consultations"
	NurseResourceHandovers      = "handovers"
	NurseResourceDocuments      = "documents"
	NurseResourceAdviceGroups   = "advice-groups"
)

var NurseWorkstationPermissionModules = []string{
	"NURSE_FEE_CANCELLATION", "NURSE_ORDER_RECORD", "NURSE_ORDER_EXECUTION",
	"NURSE_ORDER_SPLIT", "NURSE_BILLING_CHECK", "NURSE_DEPARTMENT_STATISTICS",
	"NURSE_SHIFT_CHANGE", "NURSE_COST_ENTRY", "NURSE_DOCUMENT_PRINT",
	"NURSE_EXPENSE_INQUIRY", "NURSE_DRUG_HANDOVER", "NURSE_HANDOVER_STATISTICS",
	"NURSE_INFUSION_LABEL", "NURSE_INFUSION_FORMULA", "NURSE_INSPECTION_INQUIRY",
	"NURSE_LONG_TERM_ORDER", "NURSE_STATISTICS", "NURSE_CONSULTATION",
}

var NurseWorkstationResources = []string{
	NurseResourceOrders, NurseResourceExecutions, NurseResourceCharges,
	NurseResourceShifts, NurseResourceShiftTemplates, NurseResourceInspections,
	NurseResourceConsultations, NurseResourceHandovers, NurseResourceDocuments,
	NurseResourceAdviceGroups,
}

// NurseWorkstationAvailability 定义护士工作站使用的数据结构。
type NurseWorkstationAvailability struct {
	ProjectID              int64    `json:"projectId"`
	ModuleCode             string   `json:"moduleCode"`
	Title                  string   `json:"title"`
	SourcePrefix           string   `json:"sourcePrefix"`
	TableName              string   `json:"tableName"`
	Availability           string   `json:"availability"`
	LegacyPageCount        int      `json:"legacyPageCount"`
	DirectAPIContractCount int      `json:"directApiContractCount"`
	SupportedResources     []string `json:"supportedResources"`
}

type NurseRecord struct {
	RecordID     int64          `json:"recordId"`
	ProjectID    int64          `json:"projectId"`
	Resource     string         `json:"resource"`
	EmgSeq       int64          `json:"emgSeq"`
	PatientID    int64          `json:"patientId"`
	VstCad       string         `json:"vstCad"`
	PatientName  string         `json:"patientName"`
	BusinessNo   string         `json:"businessNo"`
	OccurredAt   string         `json:"occurredAt"`
	State        string         `json:"state"`
	Fields       map[string]any `json:"fields"`
	DepartmentID int64          `json:"departmentId"`
	OwnerUserID  int64          `json:"ownerUserId"`
	Version      int64          `json:"version"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
}

type NurseRecordInput struct {
	EmgSeq      int64          `json:"emgSeq"`
	PatientID   int64          `json:"patientId"`
	VstCad      string         `json:"vstCad"`
	PatientName string         `json:"patientName"`
	BusinessNo  string         `json:"businessNo"`
	OccurredAt  string         `json:"occurredAt"`
	Fields      map[string]any `json:"fields"`
	Version     int64          `json:"version"`
}

type NurseTransitionInput struct {
	Version int64          `json:"version"`
	Fields  map[string]any `json:"fields"`
}

type NurseRecordQuery struct {
	Resource    string
	Condition   string
	EmgSeq      int64
	VstCad      string
	PatientName string
	BusinessNo  string
	StartDate   string
	EndDate     string
	State       string
	OrderType   string
	PageNum     int
	PageSize    int
}

type NurseRecordPage struct {
	Rows     []NurseRecord `json:"rows"`
	Total    int           `json:"total"`
	PageNum  int           `json:"pageNum"`
	PageSize int           `json:"pageSize"`
}

type NursePermissionSet struct {
	Query  bool `json:"query"`
	Create bool `json:"create"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
	Export bool `json:"export"`
}

type NurseDepartmentStatistic struct {
	FkCode    string `json:"fkcode"`
	FkName    string `json:"fkName"`
	OneJNum   int    `json:"oneJnum"`
	TwoJNum   int    `json:"twoJnum"`
	ThreeJNum int    `json:"threeJnum"`
	FourJNum  int    `json:"fourJnum"`
	FiveJNum  int    `json:"fiveJnum"`
	SumNum    int    `json:"sumNum"`
}

// NurseWorkstationReady 判断护士工作站，并保持调用方约定的输入、输出和错误边界。
func NurseWorkstationReady(projectID int64) NurseWorkstationAvailability {
	resources := append([]string(nil), NurseWorkstationResources...)
	return NurseWorkstationAvailability{
		ProjectID: projectID, ModuleCode: NurseWorkstationModuleCode, Title: NurseWorkstationTitle,
		SourcePrefix: NurseWorkstationSource, TableName: NurseWorkstationTable, Availability: "READY",
		LegacyPageCount: 18, DirectAPIContractCount: 10, SupportedResources: resources,
	}
}
