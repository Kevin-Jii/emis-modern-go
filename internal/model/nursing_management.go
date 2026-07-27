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

type NursingAdmissionAssessmentInput struct {
	EmgSeq      int64          `json:"emgSeq"`
	PatientID   int64          `json:"patientId"`
	VstCad      string         `json:"vstCad"`
	PatientName string         `json:"patientName"`
	BusinessNo  string         `json:"businessNo"`
	OccurredAt  string         `json:"occurredAt"`
	Fields      map[string]any `json:"fields"`
}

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
