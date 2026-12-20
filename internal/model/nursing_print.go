package model

// 护理文书统一打印（POST /nursing-management/print）契约。
//
// kind 取值与文书模板 code 约定：打印时按 code 在当前项目内查找文书
// 模板，用户自建/改过的同 code 模板优先；不存在时按内置默认模板种子
// 落库（PUBLISHED）后使用。模板正文可使用占位符：
//   - {{nursing.fieldsTable}}   记录字段表（服务端生成）
//   - {{nursing.field.<key>}} / {{nursing.<key>}}  记录 fields 中的单个字段
//   - {{nursing.patientName}} / {{nursing.visitCard}} / {{nursing.occurredAt}}
//   - {{nursing.assessorName}}  评估人/记录人姓名（无数据留空，不造假）
//   - {{nursing.signature}}     签名图（fields.signatureImage 的 data URI；
//     无签名图留空，不造假）
//   - {{document.content}}      等同 fieldsTable
//
// 页眉/页脚沿用文书模板 headerHtml/footerHtml，支持渲染器既有 token
// （{{patient.name}}、{{patient.visitNo}}、{{document.title}}、
// {{hospital.name}}、{{page.number}}、{{page.count}} 等）；模板未配置
// 页眉/页脚时服务端补内置页眉（患者姓名/卡号/文书名）与带页码页脚。
const (
	NursingPrintKindAssessment       = "assessment"
	NursingPrintKindCondition        = "condition"
	NursingPrintKindHandover         = "handover"
	NursingPrintKindSystemAssessment = "system-assessment"

	NursingPrintTemplateCodeAssessment       = "NURSING_ADMISSION_ASSESSMENT"
	NursingPrintTemplateCodeCondition        = "NURSING_CONDITION_RECORD"
	NursingPrintTemplateCodeHandover         = "NURSING_HANDOVER"
	NursingPrintTemplateCodeSystemAssessment = "NURSING_SYSTEM_ASSESSMENT"
)

// NursingPrintSpec 描述一种可打印护理文书与记录类型、权限模块、
// 模板 code 的对应关系，是打印入口的单一事实源。
type NursingPrintSpec struct {
	Kind         string
	RecordKind   NursingManagementRecordKind
	ModuleCode   string
	TemplateCode string
	Title        string
}

// NursingPrintSpecs 返回全部可打印护理文书规格（顺序稳定）。
func NursingPrintSpecs() []NursingPrintSpec {
	return []NursingPrintSpec{
		{
			Kind: NursingPrintKindAssessment, RecordKind: NursingKindAdmissionAssessment,
			ModuleCode:   NursingSheetAssessmentPermissionModule,
			TemplateCode: NursingPrintTemplateCodeAssessment, Title: "入院护理评估单",
		},
		{
			Kind: NursingPrintKindCondition, RecordKind: NursingKindCondition,
			ModuleCode:   NursingConditionPermissionModule,
			TemplateCode: NursingPrintTemplateCodeCondition, Title: "护理病情记录单",
		},
		{
			Kind: NursingPrintKindHandover, RecordKind: NursingKindHandover,
			ModuleCode:   NursingHandoverPermissionModule,
			TemplateCode: NursingPrintTemplateCodeHandover, Title: "护理交接单",
		},
		{
			Kind: NursingPrintKindSystemAssessment, RecordKind: NursingKindSystemAssessment,
			ModuleCode:   NursingSystemAssessmentPermissionModule,
			TemplateCode: NursingPrintTemplateCodeSystemAssessment, Title: "护理系统评估单",
		},
	}
}

// NursingPrintSpecByKind 按打印 kind 查找规格；admission-assessment
// 为 assessment 的别名，与记录类型命名保持一致。
func NursingPrintSpecByKind(kind string) (NursingPrintSpec, bool) {
	if kind == "admission-assessment" {
		kind = NursingPrintKindAssessment
	}
	for _, spec := range NursingPrintSpecs() {
		if spec.Kind == kind {
			return spec, true
		}
	}
	return NursingPrintSpec{}, false
}

// NursingPrintSpecByTemplateCode 按文书模板 code 反查规格，供打印
// 任务状态/文件下载按文书类型校验护理权限。
func NursingPrintSpecByTemplateCode(code string) (NursingPrintSpec, bool) {
	for _, spec := range NursingPrintSpecs() {
		if spec.TemplateCode == code {
			return spec, true
		}
	}
	return NursingPrintSpec{}, false
}

// NursingPrintRequest 是统一打印入口请求体。recordId 为护理记录标识
// （兼容旧主键别名，见 nursingstore 的 ID 谓词）；assessment 可只给
// emgSeq 取该就诊最新一条入院评估。两者都给时必须指向同一记录。
type NursingPrintRequest struct {
	Kind     string `json:"kind"`
	RecordID int64  `json:"recordId"`
	EmgSeq   int64  `json:"emgSeq"`
}

// NursingPrintResult 是统一打印入口响应 data。渲染同步执行：成功时
// status=COMPLETED，前端可直接用 fileUrl 取 PDF；渲染失败时 HTTP
// 状态与 errorCode 沿用文书中心渲染口径，data 仍带 documentId/jobId。
type NursingPrintResult struct {
	Kind             string    `json:"kind"`
	RecordID         int64     `json:"recordId"`
	EmgSeq           int64     `json:"emgSeq"`
	Title            string    `json:"title"`
	TemplateID       int64     `json:"templateId"`
	TemplateCode     string    `json:"templateCode"`
	TemplateSource   string    `json:"templateSource"` // builtin | user
	DocumentID       int64     `json:"documentId"`
	JobID            int64     `json:"jobId"`
	Status           string    `json:"status"`
	SignaturePresent bool      `json:"signaturePresent"`
	AssessorName     string    `json:"assessorName,omitempty"`
	PollURL          string    `json:"pollUrl"`
	FileURL          string    `json:"fileUrl"`
	RenderJob        RenderJob `json:"renderJob"`
}

// NursingPrintRecord 是打印取数用的结构化护理记录：列字段与 fields
// 分开，避免靠响应 map 的别名猜患者姓名/卡号。
type NursingPrintRecord struct {
	RecordID     int64
	ProjectID    int64
	RecordType   string
	EmgSeq       int64
	PatientID    int64
	VisitCard    string
	PatientName  string
	BusinessNo   string
	OccurredAt   string
	State        string
	Fields       map[string]any
	DepartmentID int64
	OwnerUserID  int64
	Version      int64
}
