// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：nursing_management.go
// 功能说明：定义护理管理相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const (
	NursingManagementModuleCode = "NURSING_MANAGEMENT"

	NursingConditionPermissionModule        = "NURSING_CONDITION_RECORD"
	NursingHandoverPermissionModule         = "NURSING_HANDOVER"
	NursingDrugRegistrationPermissionModule = "NURSING_DRUG_REGISTRATION"
	NursingSheetAssessmentPermissionModule  = "NURSING_SHEET_ASSESSMENT"
	NursingSystemAssessmentPermissionModule = "NURSING_SYSTEM_ASSESSMENT"
	NursingExternalLinkPermissionModule     = "NURSING_EXTERNAL_LINK"
)

const (
	NursingRecordCondition           = "nursing-condition"
	NursingRecordHandover            = "nursing-handover"
	NursingRecordDrugRegistration    = "nursing-drug"
	NursingRecordAdmissionAssessment = "nursing-admission-assessment"
	NursingRecordSystemAssessment    = "nursing-system-assessment"
)

type NursingManagementRecordKind string

const (
	NursingKindCondition           NursingManagementRecordKind = "condition-record"
	NursingKindHandover            NursingManagementRecordKind = "handover-record"
	NursingKindDrugRegistration    NursingManagementRecordKind = "drug-registration"
	NursingKindAdmissionAssessment NursingManagementRecordKind = "admission-assessment"
	NursingKindSystemAssessment    NursingManagementRecordKind = "system-assessment"
)

type NursingManagementQuery struct {
	EmgSeq      int64
	TempNo      string
	StartTime   string
	EndTime     string
	PatientName string
	DrugName    string
	PageNum     int
	PageSize    int
}

type NursingManagementPage struct {
	Rows     []map[string]any `json:"rows"`
	Total    int              `json:"total"`
	PageNum  int              `json:"pageNum"`
	PageSize int              `json:"pageSize"`
}

type NursingManagementRecordInput struct {
	EmgSeq      int64          `json:"emgSeq"`
	PatientID   int64          `json:"patientId"`
	VstCad      string         `json:"vstCad"`
	PatientName string         `json:"patientName"`
	BusinessNo  string         `json:"businessNo"`
	OccurredAt  string         `json:"occurredAt"`
	Version     int64          `json:"version"`
	Fields      map[string]any `json:"fields"`
}

// NursingAdmissionAssessmentInput 保留入院评估创建入参名称，字段与通用护理记录写入一致。
type NursingAdmissionAssessmentInput = NursingManagementRecordInput

type NursingManagementAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

type NursingExternalDependency struct {
	ProjectID  int64  `json:"projectId"`
	ModuleCode string `json:"moduleCode"`
	Dependency string `json:"dependency"`
	Status     string `json:"status"`
	ErrorCode  string `json:"errorCode"`
	Message    string `json:"message"`
}

// NursingExternalUnavailable 执行护理外部系统不可用状态，并保持调用方约定的输入、输出和错误边界。
func NursingExternalUnavailable(projectID int64) NursingExternalDependency {
	return NursingExternalDependency{
		ProjectID:  projectID,
		ModuleCode: NursingExternalLinkPermissionModule,
		Dependency: "legacy-nursing-platform",
		Status:     "UNAVAILABLE",
		ErrorCode:  "EXTERNAL_DEPENDENCY_UNAVAILABLE",
		Message:    "旧版第三方护理单未提供可验证的服务地址和鉴权契约",
	}
}
