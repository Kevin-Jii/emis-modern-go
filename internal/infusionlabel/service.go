// Package infusionlabel（输液标签）提供标签查询、排序、预览、打印和外部系统协同能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package infusionlabel

import (
	"context"
	"encoding/base64"
	"errors"
	"sort"
	"strings"
	"time"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

const maxPrintLabels = 100

// Service 定义服务使用的数据结构。
type Service struct {
	repository Repository
	his        integration.HISClient
	printer    integration.PrintService
	policy     ExternalPolicy
	now        func() time.Time
}

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository, his integration.HISClient, printer integration.PrintService, policy ExternalPolicy) *Service {
	if policy.HISTimeout <= 0 {
		policy.HISTimeout = 5 * time.Second
	}
	if policy.PrintTimeout <= 0 {
		policy.PrintTimeout = 10 * time.Second
	}
	if policy.RetryDelay <= 0 {
		policy.RetryDelay = 100 * time.Millisecond
	}
	return &Service{repository: repository, his: his, printer: printer, policy: policy, now: time.Now}
}

// List 校验查询并记录尝试审计，调用 HIS 获取输液标签后按用户数据范围过滤并记录结果审计。
func (s *Service) List(ctx context.Context, projectID int64, user model.User, query Query, event AuditEvent) (Page, error) {
	if s == nil || s.his == nil || s.repository == nil || projectID <= 0 || !normalizeQuery(&query) {
		return Page{}, ErrInvalidQuery
	}
	if err := s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "ATTEMPTED", "operation": "LIST", "pageNumber": query.PageNumber, "pageSize": query.PageSize,
	}); err != nil {
		return Page{}, ErrAuditUnavailable
	}

	externalQuery := integration.InfusionLabelQuery{
		ProjectID: projectID, EncounterSequence: query.EncounterSequence,
		ExecutionDate: query.ExecutionDate, PrintStatus: query.PrintStatus,
		PageNumber: query.PageNumber, PageSize: query.PageSize, Scope: infusionDataScope(user, projectID),
	}
	externalPage, err := s.listFromHIS(ctx, externalQuery)
	if err != nil {
		s.recordFailure(ctx, user, event, "HIS", "ListInfusionLabels")
		return Page{}, err
	}
	page, err := mapAuthorizedPage(projectID, user, query, externalPage)
	if err != nil {
		s.recordFailure(ctx, user, event, "HIS", "ListInfusionLabels")
		return Page{}, err
	}
	_ = s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "SUCCEEDED", "operation": "LIST", "rowCount": len(page.Rows),
	})
	return page, nil
}

// UpdateSort 更新排序，并保持调用方约定的输入、输出和错误边界。
func (s *Service) UpdateSort(ctx context.Context, projectID int64, prescriptionNumber string, user model.User, input SortInput, event AuditEvent) error {
	prescriptionNumber = strings.TrimSpace(prescriptionNumber)
	if s == nil || s.his == nil || s.repository == nil || projectID <= 0 || prescriptionNumber == "" || len(prescriptionNumber) > 120 || input.SortOrder < 0 {
		return ErrInvalidSort
	}
	if _, err := s.authorizedLabels(ctx, projectID, user, []string{prescriptionNumber}); err != nil {
		return err
	}
	if err := s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "ATTEMPTED", "operation": "UPDATE_SORT", "labelCount": 1, "sortOrder": input.SortOrder,
	}); err != nil {
		return ErrAuditUnavailable
	}

	callCtx, cancel := context.WithTimeout(ctx, s.policy.HISTimeout)
	err := s.his.UpdateInfusionLabelSort(callCtx, integration.InfusionLabelSortRequest{
		ProjectID: projectID, PrescriptionNumber: prescriptionNumber, SortOrder: input.SortOrder,
		OperatorUserID: user.ID, OperatorEmployeeNo: user.EmployeeNo,
	})
	cancel()
	if err != nil {
		s.recordFailure(ctx, user, event, "HIS", "UpdateInfusionLabelSort")
		return normalizeExternalError("HIS", "UpdateInfusionLabelSort", callCtx, err)
	}
	_ = s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "SUCCEEDED", "operation": "UPDATE_SORT", "labelCount": 1, "sortOrder": input.SortOrder,
	})
	return nil
}

// CreatePrintJob 创建打印任务，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CreatePrintJob(ctx context.Context, projectID int64, user model.User, input PrintInput, event AuditEvent) (PrintResult, error) {
	if s == nil || s.his == nil || s.printer == nil || s.repository == nil || projectID <= 0 {
		return PrintResult{}, ErrInvalidPrint
	}
	input.Mode = strings.ToUpper(strings.TrimSpace(input.Mode))
	input.PrescriptionNumbers = uniquePrescriptionNumbers(input.PrescriptionNumbers)
	if (input.Mode != PrintModePreview && input.Mode != PrintModePrint) || len(input.PrescriptionNumbers) == 0 || len(input.PrescriptionNumbers) > maxPrintLabels {
		return PrintResult{}, ErrInvalidPrint
	}
	labels, err := s.authorizedLabels(ctx, projectID, user, input.PrescriptionNumbers)
	if err != nil {
		return PrintResult{}, err
	}
	if err := s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "ATTEMPTED", "operation": input.Mode, "labelCount": len(labels), "templateCode": PrintTemplateCode,
	}); err != nil {
		return PrintResult{}, ErrAuditUnavailable
	}

	request := integration.PrintRequest{
		ProjectID: projectID, TemplateCode: PrintTemplateCode, DocumentID: "infusion-label-batch",
		Parameters: map[string]string{"prescriptionNumbers": strings.Join(input.PrescriptionNumbers, ",")},
	}
	if input.Mode == PrintModePreview {
		return s.preview(ctx, user, event, labels, request)
	}
	return s.print(ctx, projectID, user, event, labels, request)
}

// preview 在打印超时范围内渲染预览，拒绝空内容或缺失类型的上游响应，并以 Base64 返回文件同时记录审计结果。
func (s *Service) preview(ctx context.Context, user model.User, event AuditEvent, labels []Label, request integration.PrintRequest) (PrintResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, s.policy.PrintTimeout)
	rendered, err := s.printer.Render(callCtx, request)
	cancel()
	if err != nil {
		s.recordFailure(ctx, user, event, "PRINT", "Render")
		return PrintResult{}, normalizeExternalError("PRINT", "Render", callCtx, err)
	}
	if len(rendered.Content) == 0 || strings.TrimSpace(rendered.ContentType) == "" {
		s.recordFailure(ctx, user, event, "PRINT", "Render")
		return PrintResult{}, &integration.Error{Kind: integration.ErrorUpstream, System: "PRINT", Operation: "Render", Err: errors.New("print adapter returned empty preview content")}
	}
	result := PrintResult{
		Mode: PrintModePreview, TemplateCode: PrintTemplateCode, LabelCount: len(labels), Status: "READY",
		ContentType: rendered.ContentType, FileName: rendered.FileName,
		PreviewContent: base64.StdEncoding.EncodeToString(rendered.Content),
	}
	_ = s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "SUCCEEDED", "operation": PrintModePreview, "labelCount": len(labels), "templateCode": PrintTemplateCode,
	})
	return result, nil
}

// print 执行打印，并保持调用方约定的输入、输出和错误边界。
func (s *Service) print(ctx context.Context, projectID int64, user model.User, event AuditEvent, labels []Label, request integration.PrintRequest) (PrintResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, s.policy.PrintTimeout)
	job, err := s.printer.Submit(callCtx, request)
	cancel()
	if err != nil {
		s.recordFailure(ctx, user, event, "PRINT", "Submit")
		return PrintResult{}, normalizeExternalError("PRINT", "Submit", callCtx, err)
	}
	job.JobID = strings.TrimSpace(job.JobID)
	if job.JobID == "" {
		s.recordFailure(ctx, user, event, "PRINT", "Submit")
		return PrintResult{}, &integration.Error{Kind: integration.ErrorUpstream, System: "PRINT", Operation: "Submit", Err: errors.New("print adapter returned no job ID")}
	}
	prescriptionNumbers := make([]string, 0, len(labels))
	for _, label := range labels {
		prescriptionNumbers = append(prescriptionNumbers, label.PrescriptionNumber)
	}
	hisCtx, cancelHIS := context.WithTimeout(ctx, s.policy.HISTimeout)
	err = s.his.MarkInfusionLabelsPrinted(hisCtx, integration.InfusionLabelsPrintedRequest{
		ProjectID: projectID, PrescriptionNumbers: prescriptionNumbers, PrintJobID: job.JobID,
		PrintedAt: s.now(), OperatorUserID: user.ID, OperatorEmployeeNo: user.EmployeeNo,
	})
	cancelHIS()
	if err != nil {
		s.recordFailure(ctx, user, event, "HIS", "MarkInfusionLabelsPrinted")
		return PrintResult{}, normalizeExternalError("HIS", "MarkInfusionLabelsPrinted", hisCtx, err)
	}
	_ = s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "SUCCEEDED", "operation": PrintModePrint, "labelCount": len(labels), "templateCode": PrintTemplateCode,
	})
	return PrintResult{
		Mode: PrintModePrint, TemplateCode: PrintTemplateCode, LabelCount: len(labels),
		JobID: job.JobID, Status: firstNonEmpty(job.Status, "SUBMITTED"),
	}, nil
}

// authorizedLabels 执行标签，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Service) authorizedLabels(ctx context.Context, projectID int64, user model.User, prescriptionNumbers []string) ([]Label, error) {
	query := integration.InfusionLabelQuery{
		ProjectID: projectID, PrescriptionNumbers: prescriptionNumbers,
		PageNumber: 1, PageSize: len(prescriptionNumbers), Scope: infusionDataScope(user, projectID),
	}
	page, err := s.listFromHIS(ctx, query)
	if err != nil {
		return nil, err
	}
	byNumber := make(map[string]Label, len(page.Rows))
	for _, externalLabel := range page.Rows {
		label, mapErr := mapLabel(externalLabel)
		if mapErr != nil {
			return nil, mapErr
		}
		if authz.CanAccessRow(user, projectID, label.DepartmentID, label.OwnerUserID) {
			byNumber[label.PrescriptionNumber] = label
		}
	}
	labels := make([]Label, 0, len(prescriptionNumbers))
	for _, prescriptionNumber := range prescriptionNumbers {
		label, ok := byNumber[prescriptionNumber]
		if !ok {
			return nil, ErrDataScopeDenied
		}
		labels = append(labels, label)
	}
	return labels, nil
}

// listFromHIS 查询院内系统，并保持调用方约定的输入、输出和错误边界。
func (s *Service) listFromHIS(ctx context.Context, query integration.InfusionLabelQuery) (integration.InfusionLabelPage, error) {
	callCtx, cancel := context.WithTimeout(ctx, s.policy.HISTimeout)
	var page integration.InfusionLabelPage
	err := integration.Do(callCtx, integration.RetryPolicy{
		MaxRetries: s.policy.HISMaxRetries, Delay: s.policy.RetryDelay,
	}, true, func(operationCtx context.Context) error {
		var listErr error
		page, listErr = s.his.ListInfusionLabels(operationCtx, query)
		return listErr
	})
	cancel()
	if err != nil {
		return integration.InfusionLabelPage{}, normalizeExternalError("HIS", "ListInfusionLabels", callCtx, err)
	}
	return page, nil
}

// recordAudit 记录审计，并保持调用方约定的输入、输出和错误边界。
func (s *Service) recordAudit(ctx context.Context, user model.User, event AuditEvent, metadata map[string]any) error {
	if s.repository == nil {
		return ErrAuditUnavailable
	}
	return s.repository.RecordInfusionLabelAudit(ctx, user, event, metadata)
}

// recordFailure 以失败结果记录外部系统和操作名称；审计失败不覆盖原始业务错误。
func (s *Service) recordFailure(ctx context.Context, user model.User, event AuditEvent, system, operation string) {
	_ = s.recordAudit(ctx, user, event, map[string]any{
		"outcome": "FAILED", "externalSystem": system, "externalOperation": operation,
	})
}

// mapAuthorizedPage 执行页面，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func mapAuthorizedPage(projectID int64, user model.User, query Query, page integration.InfusionLabelPage) (Page, error) {
	rows := make([]Label, 0, len(page.Rows))
	for _, externalLabel := range page.Rows {
		label, err := mapLabel(externalLabel)
		if err != nil {
			return Page{}, err
		}
		if authz.CanAccessRow(user, projectID, label.DepartmentID, label.OwnerUserID) {
			rows = append(rows, label)
		}
	}
	total := page.Total
	if len(rows) != len(page.Rows) {
		// 关键逻辑：严格维持项目隔离和用户数据权限。
		total = len(rows)
	}
	if total < len(rows) {
		total = len(rows)
	}
	return Page{Rows: rows, Total: total, PageNumber: query.PageNumber, PageSize: query.PageSize}, nil
}

// mapLabel 生成标签，并保持调用方约定的输入、输出和错误边界。
func mapLabel(source integration.InfusionLabel) (Label, error) {
	prescriptionNumber := strings.TrimSpace(source.PrescriptionNumber)
	if prescriptionNumber == "" || len(prescriptionNumber) > 120 || source.DepartmentID < 0 || source.OwnerUserID < 0 {
		return Label{}, &integration.Error{Kind: integration.ErrorUpstream, System: "HIS", Operation: "ListInfusionLabels", Err: errors.New("HIS returned incomplete infusion-label authorization metadata")}
	}
	medications := make([]Medication, 0, len(source.Medications))
	for _, medication := range source.Medications {
		medications = append(medications, Medication{
			AdministrationRoute: strings.TrimSpace(medication.AdministrationRoute),
			OrderName:           strings.TrimSpace(medication.OrderName), Dosage: strings.TrimSpace(medication.Dosage), Warning: medication.Warning,
		})
	}
	return Label{
		PrescriptionNumber: prescriptionNumber, SortOrder: source.SortOrder, EncounterSequence: source.EncounterSequence,
		DepartmentName: strings.TrimSpace(source.DepartmentName), PrintHour: strings.TrimSpace(source.PrintHour),
		PrintDate: strings.TrimSpace(source.PrintDate), PatientName: strings.TrimSpace(source.PatientName),
		PatientID: strings.TrimSpace(source.PatientID), MedicalRecordNumber: strings.TrimSpace(source.MedicalRecordNumber),
		OutpatientNumber: strings.TrimSpace(source.OutpatientNumber), BedNumber: strings.TrimSpace(source.BedNumber),
		AgeValue: strings.TrimSpace(source.AgeValue), AgeUnit: strings.TrimSpace(source.AgeUnit), BirthDate: strings.TrimSpace(source.BirthDate),
		AdministrationRoute: strings.TrimSpace(source.AdministrationRoute), InfusionDrops: strings.TrimSpace(source.InfusionDrops),
		StartedAt: strings.TrimSpace(source.StartedAt), PrintedAt: strings.TrimSpace(source.PrintedAt),
		PrintStatus: normalizePrintStatus(source.PrintStatus), Medications: medications,
		DepartmentID: source.DepartmentID, OwnerUserID: source.OwnerUserID,
	}, nil
}

// normalizeQuery 归一化查询，并保持调用方约定的输入、输出和错误边界。
func normalizeQuery(query *Query) bool {
	query.ExecutionDate = strings.TrimSpace(query.ExecutionDate)
	query.PrintStatus = normalizePrintStatus(query.PrintStatus)
	if query.PageNumber <= 0 {
		query.PageNumber = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 15
	}
	if query.EncounterSequence < 0 || query.PageSize > 100 || !validDate(query.ExecutionDate) {
		return false
	}
	return query.PrintStatus == "" || query.PrintStatus == PrintStatusUnprinted || query.PrintStatus == PrintStatusPrinted
}

// normalizePrintStatus 归一化打印状态，并保持调用方约定的输入、输出和错误边界。
func normalizePrintStatus(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "", "ALL":
		return ""
	case "0", PrintStatusUnprinted:
		return PrintStatusUnprinted
	case "1", PrintStatusPrinted:
		return PrintStatusPrinted
	default:
		return strings.ToUpper(strings.TrimSpace(value))
	}
}

// validDate 执行日期，并保持调用方约定的输入、输出和错误边界。
func validDate(value string) bool {
	if value == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

// uniquePrescriptionNumbers 执行处方，并保持调用方约定的输入、输出和错误边界。
func uniquePrescriptionNumbers(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 120 {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// infusionDataScope 执行输液数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func infusionDataScope(user model.User, projectID int64) integration.InfusionLabelDataScope {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return integration.InfusionLabelDataScope{All: true}
	}
	departments := make(map[int64]struct{})
	scope := integration.InfusionLabelDataScope{}
	for _, grant := range user.ProjectDataScopes[projectID] {
		switch grant.Scope {
		case "ALL":
			return integration.InfusionLabelDataScope{All: true}
		case "SELF":
			scope.OwnerUserID = user.ID
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			for _, departmentID := range grant.DepartmentIDs {
				if departmentID > 0 {
					departments[departmentID] = struct{}{}
				}
			}
		}
	}
	for departmentID := range departments {
		scope.AllowedDepartmentIDs = append(scope.AllowedDepartmentIDs, departmentID)
	}
	sort.Slice(scope.AllowedDepartmentIDs, func(left, right int) bool {
		return scope.AllowedDepartmentIDs[left] < scope.AllowedDepartmentIDs[right]
	})
	return scope
}

// normalizeExternalError 归一化外部系统错误，并保持调用方约定的输入、输出和错误边界。
func normalizeExternalError(system, operation string, callCtx context.Context, err error) error {
	var externalErr *integration.Error
	if errors.As(err, &externalErr) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
		return &integration.Error{Kind: integration.ErrorTimeout, System: system, Operation: operation, Err: err}
	}
	return &integration.Error{Kind: integration.ErrorUpstream, System: system, Operation: operation, Err: err}
}

// firstNonEmpty 按参数顺序返回首个去除空白后仍非空的字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
