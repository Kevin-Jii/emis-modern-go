package nursingapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/documentapi"
	"emis-unified-go/internal/documentstore"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nursingstore"
)

// 护理文书统一打印：入院评估/病情记录/交接单/系统评估共用文书平台
// 管线（模板 -> 文档 -> 渲染任务 -> PDF），不再走浏览器弹窗手写 CSS。
// 授权口径：按对应护理模块的查询权限（与列表一致），不额外要求文书
// 中心权限；任务状态/文件下载同样走护理权限且只放行护理模板的任务。

func (s *Server) registerNursingPrintRoutes(project chi.Router) {
	project.Post("/nursing-management/print", s.apiProjectNursingPrint)
	project.Get("/nursing-management/print/jobs/{jobId}", s.apiProjectNursingPrintJob)
	project.Get("/nursing-management/print/jobs/{jobId}/file", s.apiProjectNursingPrintJobFile)
}

func (s *Server) apiProjectNursingPrint(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	var input model.NursingPrintRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	spec, ok := model.NursingPrintSpecByKind(strings.TrimSpace(input.Kind))
	if !ok {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR",
			"kind 必须是 assessment、condition、handover 或 system-assessment")
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, spec.ModuleCode, authz.PermQuery) {
		return
	}
	if input.RecordID < 0 || input.EmgSeq < 0 || (input.RecordID == 0 && input.EmgSeq == 0) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "recordId 与 emgSeq 至少提供一个正整数")
		return
	}
	if spec.Kind != model.NursingPrintKindAssessment && input.RecordID == 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "该文书必须提供 recordId（仅入院评估可用 emgSeq 取最新一条）")
		return
	}
	if s.store == nil || s.printStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理打印数据存储不可用")
		return
	}

	record, err := s.store.GetNursingManagementRecordForPrint(r.Context(), projectID, user, spec.RecordKind, input.RecordID, input.EmgSeq)
	if errors.Is(err, nursingstore.ErrNursingManagementRecordNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护理记录不存在或不在当前数据权限范围内")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询待打印护理记录失败")
		return
	}

	patientName := nursingPrintPatientName(record)
	visitCard := nursingPrintVisitCard(record)
	assessorName := nursingPrintAssessorName(spec, record.Fields)
	signatureImage := nursingPrintSignatureImage(record.Fields)
	if missing := nursingPrintMissingData(record, patientName, visitCard); len(missing) > 0 {
		s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": http.StatusUnprocessableEntity, "errorCode": "PRINT_DATA_INCOMPLETE",
			"message": "护理记录缺少打印必需数据，已阻止打印空白文书：" + strings.Join(missing, "、"),
			"data":    map[string]any{"kind": spec.Kind, "recordId": record.RecordID, "missing": missing},
		})
		return
	}

	builtin := nursingPrintBuiltinTemplate(spec)
	template, seeded, err := s.printStore.EnsureDocumentTemplate(r.Context(), projectID, builtin)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "准备护理文书模板失败")
		return
	}
	if !template.Enabled || strings.EqualFold(template.Status, "ARCHIVED") {
		s.writeAPIError(w, http.StatusConflict, "TEMPLATE_DISABLED",
			"护理文书模板 "+template.Code+" 已停用或归档，请在文书中心启用后重试")
		return
	}
	templateSource := "user"
	if seeded || (template.BodyHTML == builtin.BodyHTML &&
		template.HeaderHTML == builtin.HeaderHTML && template.FooterHTML == builtin.FooterHTML) {
		templateSource = "builtin"
	}

	content, missingFields := composeNursingPrintContent(spec, template, record, patientName, visitCard, assessorName, signatureImage)
	if len(missingFields) > 0 {
		s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": http.StatusUnprocessableEntity, "errorCode": "PRINT_DATA_INCOMPLETE",
			"message": "护理记录缺少模板引用字段，已阻止打印空白文书：" + strings.Join(missingFields, "、"),
			"data":    map[string]any{"kind": spec.Kind, "recordId": record.RecordID, "missingFields": missingFields},
		})
		return
	}

	documentInput := model.DocumentInput{
		TemplateID: template.ID, TemplateVersion: template.Version,
		Title: spec.Title + "-" + patientName, PatientID: record.PatientID,
		PatientName: patientName, VisitNo: visitCard,
		ContentHTML: content, Status: "FINAL",
	}
	document, err := s.printStore.CreateDocument(r.Context(), projectID, user.ID, user.RealName, documentInput)
	if errors.Is(err, documentstore.ErrInvalidDocumentCenter) && documentInput.PatientID > 0 {
		// 旧护理记录的 patient_id 可能不在 patients 表中；打印快照不因
		// 患者主索引缺失而失败，降级为不挂 patientId（姓名/卡号已落文档）。
		documentInput.PatientID = 0
		document, err = s.printStore.CreateDocument(r.Context(), projectID, user.ID, user.RealName, documentInput)
	}
	if err != nil {
		var fieldValuesErr *documentstore.ErrDocumentFieldValuesInvalid
		if errors.As(err, &fieldValuesErr) {
			s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": http.StatusUnprocessableEntity, "errorCode": "PRINT_DATA_INCOMPLETE",
				"message": "护理文书模板必填字段未满足，已阻止打印：" + fieldValuesErr.Error(),
				"data":    map[string]any{"kind": spec.Kind, "recordId": record.RecordID, "missing": fieldValuesErr.Missing, "invalid": fieldValuesErr.Invalid},
			})
			return
		}
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "生成护理文书失败")
		return
	}

	renderTemplate := template
	if strings.TrimSpace(renderTemplate.HeaderHTML) == "" {
		renderTemplate.HeaderHTML = nursingPrintDefaultHeaderHTML()
	}
	if strings.TrimSpace(renderTemplate.FooterHTML) == "" {
		renderTemplate.FooterHTML = nursingPrintDefaultFooterHTML()
	}
	job, failure, err := documentapi.ExecuteRenderJob(r.Context(), s.printStore, s.adapters, projectID, document, renderTemplate, user, map[string]string{
		"date":       record.OccurredAt,
		"doctorName": assessorName,
	})
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "护理文书 PDF 渲染任务执行失败")
		return
	}
	result := model.NursingPrintResult{
		Kind: spec.Kind, RecordID: record.RecordID, EmgSeq: record.EmgSeq,
		Title: document.Title, TemplateID: template.ID, TemplateCode: template.Code,
		TemplateSource: templateSource, DocumentID: document.ID, JobID: job.ID,
		Status: job.Status, SignaturePresent: signatureImage != "", AssessorName: assessorName,
		PollURL:   fmt.Sprintf("/api/v1/projects/%d/nursing-management/print/jobs/%d", projectID, job.ID),
		FileURL:   fmt.Sprintf("/api/v1/projects/%d/nursing-management/print/jobs/%d/file", projectID, job.ID),
		RenderJob: job,
	}
	if failure != nil {
		s.writeJSON(w, failure.HTTPStatus, map[string]any{
			"code": failure.HTTPStatus, "message": failure.Message, "msg": failure.Message,
			"errorCode": failure.ErrorCode, "data": result,
		})
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": result})
}

// resolveNursingPrintJob 校验打印任务属于护理模板并按对应护理模块
// 查询权限放行；非护理文书的任务一律 404，不借护理入口越权下载。
func (s *Server) resolveNursingPrintJob(w http.ResponseWriter, r *http.Request) (int64, model.RenderJob, model.NursingPrintSpec, bool) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	jobID, err := strconv.ParseInt(chi.URLParam(r, "jobId"), 10, 64)
	if err != nil || jobID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "渲染任务 ID 无效")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	if s.printStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理打印数据存储不可用")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	job, err := s.printStore.GetRenderJob(r.Context(), projectID, jobID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护理打印任务不存在")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询护理打印任务失败")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	document, err := s.printStore.GetDocument(r.Context(), projectID, job.DocumentID)
	if err != nil {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护理打印任务不存在")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	template, err := s.printStore.GetDocumentTemplate(r.Context(), projectID, document.TemplateID)
	if err != nil {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护理打印任务不存在")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	spec, ok := model.NursingPrintSpecByTemplateCode(template.Code)
	if !ok {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护理打印任务不存在")
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	if !s.requireNursingManagementPermission(w, user, projectID, spec.ModuleCode, authz.PermQuery) {
		return 0, model.RenderJob{}, model.NursingPrintSpec{}, false
	}
	return projectID, job, spec, true
}

func (s *Server) apiProjectNursingPrintJob(w http.ResponseWriter, r *http.Request) {
	projectID, job, spec, ok := s.resolveNursingPrintJob(w, r)
	if !ok {
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"kind": spec.Kind, "documentId": job.DocumentID, "jobId": job.ID, "status": job.Status,
		"fileUrl":   fmt.Sprintf("/api/v1/projects/%d/nursing-management/print/jobs/%d/file", projectID, job.ID),
		"renderJob": job,
	}})
}

func (s *Server) apiProjectNursingPrintJobFile(w http.ResponseWriter, r *http.Request) {
	projectID, job, _, ok := s.resolveNursingPrintJob(w, r)
	if !ok {
		return
	}
	_, content, err := s.printStore.ReadRenderJobOutput(r.Context(), projectID, job.ID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护理打印任务不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "读取 PDF 产物失败")
		return
	}
	if job.Status != "COMPLETED" || len(content) == 0 {
		s.writeAPIError(w, http.StatusConflict, "OUTPUT_NOT_READY", "PDF 产物尚未生成")
		return
	}
	contentType := job.ContentType
	if contentType == "" {
		contentType = "application/pdf"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", job.FileName))
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// --- 数据提取：列字段优先，fields 只认下列明确键，不做模糊别名猜测 ---

func nursingPrintFieldString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key]; ok {
			if text := strings.TrimSpace(nursingPrintValueText(value)); text != "" {
				return text
			}
		}
	}
	return ""
}

func nursingPrintPatientName(record model.NursingPrintRecord) string {
	if name := strings.TrimSpace(record.PatientName); name != "" {
		return name
	}
	return nursingPrintFieldString(record.Fields, "patientName", "cstNam", "name")
}

func nursingPrintVisitCard(record model.NursingPrintRecord) string {
	if card := strings.TrimSpace(record.VisitCard); card != "" {
		return card
	}
	if card := strings.TrimSpace(record.BusinessNo); card != "" {
		return card
	}
	return nursingPrintFieldString(record.Fields, "vstCad", "visitCard", "jzkh", "mzh")
}

// 评估人/记录人姓名的明确键（按优先级）：规范键 assessorName 在前，
// 其余为既有记录里出现过的明确字段名；交接单另认 handoverPerson。
func nursingPrintAssessorName(spec model.NursingPrintSpec, fields map[string]any) string {
	keys := []string{"assessorName", "assessor", "nurseName", "evaluatorName", "recorderName", "creatorName"}
	if spec.Kind == model.NursingPrintKindHandover {
		keys = append([]string{"assessorName", "handoverPerson"}, keys[1:]...)
	}
	return nursingPrintFieldString(fields, keys...)
}

var nursingSignatureKeys = []string{"signatureImage", "signature", "signImage", "nurseSignature", "assessorSignature"}

var nursingSignatureDataURI = regexp.MustCompile(`(?i)^data:image/(png|jpeg|jpg|gif|svg\+xml);base64,[A-Za-z0-9+/=\s]+$`)

// nursingPrintSignatureImage 只接受记录中真实的签名图 data URI；
// 非图片值（如把签名存成姓名文本）不冒充签名图，返回空表示留空。
func nursingPrintSignatureImage(fields map[string]any) string {
	for _, key := range nursingSignatureKeys {
		if value, ok := fields[key].(string); ok {
			if trimmed := strings.TrimSpace(value); nursingSignatureDataURI.MatchString(trimmed) {
				return trimmed
			}
		}
	}
	return ""
}

func nursingPrintMissingData(record model.NursingPrintRecord, patientName, visitCard string) []string {
	missing := make([]string, 0, 4)
	if patientName == "" {
		missing = append(missing, "患者姓名")
	}
	if visitCard == "" {
		missing = append(missing, "就诊卡号")
	}
	if strings.TrimSpace(record.OccurredAt) == "" {
		missing = append(missing, "记录时间")
	}
	if len(nursingPrintFieldRows(record.Fields)) == 0 {
		missing = append(missing, "护理记录字段")
	}
	return missing
}

// --- 模板与正文组合 ---

func nursingPrintDefaultHeaderHTML() string {
	return `<div class="nursing-print-header"><div class="nursing-print-hospital">{{hospital.name}}</div>` +
		`<div class="nursing-print-title">{{document.title}}</div>` +
		`<div class="nursing-print-meta">姓名：{{patient.name}}　卡号：{{patient.visitNo}}　日期：{{document.date}}</div></div>`
}

func nursingPrintDefaultFooterHTML() string {
	return `<div class="nursing-print-footer">第 {{page.number}} / {{page.count}} 页</div>`
}

func nursingPrintBuiltinTemplate(spec model.NursingPrintSpec) model.DocumentTemplateInput {
	templateType := "NURSING"
	enabled := true
	body := `<h1 class="nursing-print-heading">` + html.EscapeString(spec.Title) + `</h1>` +
		`<p class="nursing-print-meta">姓名：{{nursing.patientName}}　卡号：{{nursing.visitCard}}　记录时间：{{nursing.occurredAt}}</p>` +
		`{{nursing.fieldsTable}}` +
		`<div class="nursing-print-signature"><span>评估人/护士：{{nursing.assessorName}}</span>` +
		`<span>签名：{{nursing.signature}}</span><span>时间：{{nursing.occurredAt}}</span></div>`
	return model.DocumentTemplateInput{
		Code: spec.TemplateCode, Name: spec.Title,
		Description: "护理文书统一打印内置默认模板。占位符：{{nursing.fieldsTable}} 字段表、" +
			"{{nursing.field.<字段名>}} 单个字段、{{nursing.assessorName}} 评估人、" +
			"{{nursing.signature}} 签名图（无签名留空）。改版式直接编辑本模板即可，打印优先使用改后的模板。",
		TemplateType: &templateType, Enabled: &enabled,
		PaperSize: "A4", Orientation: "PORTRAIT",
		Margins:    map[string]any{"top": 12, "right": 12, "bottom": 12, "left": 12},
		HeaderHTML: nursingPrintDefaultHeaderHTML(),
		FooterHTML: nursingPrintDefaultFooterHTML(),
		BodyHTML:   body,
		PrintCSS: `.nursing-print{font-size:12pt;line-height:1.5}` +
			`.nursing-print-heading{text-align:center;font-size:18pt;margin:0 0 4mm}` +
			`.nursing-print-header{text-align:center;border-bottom:1px solid #333;padding-bottom:1mm}` +
			`.nursing-print-hospital{font-size:11pt}.nursing-print-title{font-size:14pt;font-weight:700}` +
			`.nursing-print-meta{font-size:10.5pt;margin:2mm 0}` +
			`.nursing-print-footer{text-align:center;font-size:10pt}` +
			`.nursing-fields{width:100%;border-collapse:collapse}` +
			`.nursing-fields th{width:32mm;text-align:left;background:#f3f6f8}` +
			`.nursing-print-signature{display:flex;gap:10mm;margin-top:8mm;align-items:flex-end}` +
			`.nursing-signature-image{height:12mm;vertical-align:middle}` +
			`.nursing-signature-blank{display:inline-block;min-width:30mm;border-bottom:1px solid #333}`,
	}
}

var (
	nursingPrintTokenPattern    = regexp.MustCompile(`\{\{\s*nursing\.([A-Za-z0-9_.\-]+)\s*\}\}`)
	nursingDocumentContentToken = regexp.MustCompile(`(?i)\{\{\s*document\.content\s*\}\}`)
)

// composeNursingPrintContent 把护理记录数据绑定进模板正文，生成文书
// 快照。模板引用的字段在记录中缺失/为空时收集 missingFields，由
// 调用方明确报错，不印空白。签名/评估人除外：无数据留空不造假。
// 模板未引用任何数据占位符时自动追加字段表，未引用签名/评估人时
// 自动追加签名行，保证打印内容完整。
func composeNursingPrintContent(
	spec model.NursingPrintSpec,
	template model.DocumentTemplate,
	record model.NursingPrintRecord,
	patientName, visitCard, assessorName, signatureImage string,
) (string, []string) {
	fieldsTable := nursingPrintFieldsTableHTML(record.Fields)
	signatureHTML := `<span class="nursing-signature-blank"></span>`
	if signatureImage != "" {
		signatureHTML = `<img class="nursing-signature-image" alt="护士签名" src="` + signatureImage + `">`
	}
	missing := make([]string, 0)
	usedData, usedSignature, usedAssessor := false, false, false
	body := nursingPrintTokenPattern.ReplaceAllStringFunc(template.BodyHTML, func(match string) string {
		key := nursingPrintTokenPattern.FindStringSubmatch(match)[1]
		switch key {
		case "fieldsTable":
			usedData = true
			return fieldsTable
		case "signature":
			usedSignature = true
			return signatureHTML
		case "assessorName":
			usedAssessor = true
			return html.EscapeString(assessorName)
		case "patientName":
			return html.EscapeString(patientName)
		case "visitCard":
			return html.EscapeString(visitCard)
		case "occurredAt":
			return html.EscapeString(record.OccurredAt)
		case "recordId":
			return strconv.FormatInt(record.RecordID, 10)
		case "emgSeq":
			return strconv.FormatInt(record.EmgSeq, 10)
		case "kind":
			return html.EscapeString(spec.Kind)
		case "title":
			return html.EscapeString(spec.Title)
		}
		fieldKey := strings.TrimPrefix(key, "field.")
		usedData = true
		value, exists := record.Fields[fieldKey]
		text := ""
		if exists {
			text = strings.TrimSpace(nursingPrintValueText(value))
		}
		if text == "" {
			missing = append(missing, fieldKey)
			return ""
		}
		return html.EscapeString(text)
	})
	if nursingDocumentContentToken.MatchString(body) {
		usedData = true
		body = nursingDocumentContentToken.ReplaceAllStringFunc(body, func(string) string { return fieldsTable })
	}
	if !usedData {
		body += fieldsTable
	}
	if !usedSignature && !usedAssessor {
		body += `<div class="nursing-print-signature"><span>评估人/护士：` + html.EscapeString(assessorName) +
			`</span><span>签名：` + signatureHTML + `</span><span>时间：` + html.EscapeString(record.OccurredAt) + `</span></div>`
	}
	if strings.Contains(body, "data-document-composed-template") {
		return body, missing
	}
	return `<article data-document-composed-template="true" class="nursing-print nursing-print-` + spec.Kind + `">` + body + `</article>`, missing
}

// 字段中文标签：只收录后端既有记录/字段集里出现过的明确键名，未收录
// 的字段原样显示键名，不猜含义。
var nursingPrintFieldLabels = map[string]string{
	"patientName": "患者姓名", "cstNam": "患者姓名", "name": "姓名",
	"vstCad": "就诊卡号", "visitCard": "就诊卡号", "jzkh": "就诊卡号", "mzh": "门诊号",
	"sex": "性别", "sexNam": "性别", "sexName": "性别", "age": "年龄",
	"bedNum": "床号", "bedNumber": "床号", "bedName": "床号",
	"tmpNbr": "体温", "tw": "体温", "hrtRte": "心率", "mb": "脉搏", "hx": "呼吸",
	"sbpUpNbr": "收缩压", "sbpupNbr": "收缩压", "sbpDownNbr": "舒张压", "sbpdownNbr": "舒张压",
	"xy": "血压", "xybhd": "血氧饱和度", "xt": "血糖", "nrsSco": "NRS评分",
	"hlDate": "记录时间", "assessmentTime": "评估时间", "emgDate": "就诊时间", "emgDat": "就诊时间",
	"allergy": "过敏史", "fzdj": "分诊等级", "jbzdDes": "诊断", "hisYsZd": "医生诊断",
	"assessorName": "评估人", "assessor": "评估人", "nurseName": "护士", "evaluatorName": "评估人",
	"recorderName": "记录人", "creatorName": "记录人", "handoverPerson": "交班人",
	"receiver": "接班人", "liablePerson": "责任人", "handOverTime": "交接时间",
	"observationItem": "观察项目", "analysis": "分析", "examine": "检查",
	"treatmentMeasures": "处理措施", "nursingAdvice": "护理建议",
	"nursingEvaluation": "护理评价", "nursingProblems": "护理问题",
	"yqynHzly": "意识", "yqynZsdw": "主诉", "yqynYs": "饮食", "yqynBz": "备注",
	"statusName": "状态",
}

type nursingPrintFieldRow struct {
	Key   string
	Label string
	Value string
}

// nursingPrintFieldRows 返回可打印字段行：排除内部标记与签名图
// （单独渲染），空值不占行，键名排序保证输出稳定。
func nursingPrintFieldRows(fields map[string]any) []nursingPrintFieldRow {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		if key == "nursingManagementType" || key == "legacyContract" {
			continue
		}
		if isNursingSignatureKey(key) {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	rows := make([]nursingPrintFieldRow, 0, len(keys))
	for _, key := range keys {
		value := strings.TrimSpace(nursingPrintValueText(fields[key]))
		if value == "" {
			continue
		}
		label := nursingPrintFieldLabels[key]
		if label == "" {
			label = key
		}
		rows = append(rows, nursingPrintFieldRow{Key: key, Label: label, Value: value})
	}
	return rows
}

func isNursingSignatureKey(key string) bool {
	for _, candidate := range nursingSignatureKeys {
		if key == candidate {
			return true
		}
	}
	return false
}

func nursingPrintFieldsTableHTML(fields map[string]any) string {
	var builder strings.Builder
	builder.WriteString(`<table class="nursing-fields"><tbody>`)
	for _, row := range nursingPrintFieldRows(fields) {
		builder.WriteString(`<tr><th>`)
		builder.WriteString(html.EscapeString(row.Label))
		builder.WriteString(`</th><td>`)
		builder.WriteString(html.EscapeString(row.Value))
		builder.WriteString(`</td></tr>`)
	}
	builder.WriteString(`</tbody></table>`)
	return builder.String()
}

func nursingPrintValueText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "是"
		}
		return "否"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case json.Number:
		return typed.String()
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(encoded)
	}
}
