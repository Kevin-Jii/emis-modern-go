// Package integration（集成）提供的能力包括：外部临床系统契约、容错边界与适配能力。
//
// 文件名称：disabled.go
// 功能说明：实现禁用状态相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import "context"

type disabledAdapters struct{}

// NewDisabledAdapters 创建禁用状态适配器，并保持调用方约定的输入、输出和错误边界。
func NewDisabledAdapters() Adapters {
	disabled := disabledAdapters{}
	return Adapters{MPI: disabled, HIS: disabled, LIS: disabled, PACS: disabled, CA: disabled, Print: disabled, ThirdParty: disabled}
}

// AuthorizeAndExchange rejects partner exchange when no verified adapter is configured.
func (disabledAdapters) AuthorizeAndExchange(context.Context, ThirdPartyExchangeRequest) (ThirdPartyExchangeResult, error) {
	return ThirdPartyExchangeResult{}, unavailable("THIRD_PARTY", "AuthorizeAndExchange")
}

// SearchPatients 检索患者，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) SearchPatients(context.Context, PatientSearchQuery) ([]PatientSummary, error) {
	return nil, unavailable("MPI", "SearchPatients")
}

// GetPatientByCard 读取患者就诊卡，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) GetPatientByCard(context.Context, string) (PatientSummary, error) {
	return PatientSummary{}, unavailable("MPI", "GetPatientByCard")
}

// GetEncounter 在 HIS 未启用时返回标准不可用错误，不伪造就诊信息。
func (disabledAdapters) GetEncounter(context.Context, string) (Encounter, error) {
	return Encounter{}, unavailable("HIS", "GetEncounter")
}

// ListOrders 查询医嘱，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) ListOrders(context.Context, string) ([]ClinicalOrder, error) {
	return nil, unavailable("HIS", "ListOrders")
}

// ListCharges 在 HIS 未启用时返回标准不可用错误，不伪造收费明细。
func (disabledAdapters) ListCharges(context.Context, string) ([]Charge, error) {
	return nil, unavailable("HIS", "ListCharges")
}

// CreateEmergencyRegistration 创建急诊登记，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) CreateEmergencyRegistration(context.Context, EmergencyRegistrationRequest) (Encounter, error) {
	return Encounter{}, unavailable("HIS", "CreateEmergencyRegistration")
}

// ListInfusionLabels 查询输液标签，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) ListInfusionLabels(context.Context, InfusionLabelQuery) (InfusionLabelPage, error) {
	return InfusionLabelPage{}, unavailable("HIS", "ListInfusionLabels")
}

// UpdateInfusionLabelSort 更新输液标签排序，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) UpdateInfusionLabelSort(context.Context, InfusionLabelSortRequest) error {
	return unavailable("HIS", "UpdateInfusionLabelSort")
}

// MarkInfusionLabelsPrinted 标记输液标签，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) MarkInfusionLabelsPrinted(context.Context, InfusionLabelsPrintedRequest) error {
	return unavailable("HIS", "MarkInfusionLabelsPrinted")
}

// ListLabResults 在 LIS 未启用时返回标准不可用错误，不伪造检验结果。
func (disabledAdapters) ListLabResults(context.Context, string) ([]LabResult, error) {
	return nil, unavailable("LIS", "ListLabResults")
}

// ListExaminations 在 PACS 未启用时返回标准不可用错误，不伪造检查结果。
func (disabledAdapters) ListExaminations(context.Context, string) ([]ImagingExamination, error) {
	return nil, unavailable("PACS", "ListExaminations")
}

// CreateAuthorization 创建授权，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) CreateAuthorization(context.Context, SignAuthorizationRequest) (SignAuthorization, error) {
	return SignAuthorization{}, unavailable("CA", "CreateAuthorization")
}

// VerifyAuthorization 验证授权，并保持调用方约定的输入、输出和错误边界。
func (disabledAdapters) VerifyAuthorization(context.Context, string) (SignAuthorization, error) {
	return SignAuthorization{}, unavailable("CA", "VerifyAuthorization")
}

// Sign 在电子签名服务未启用时返回标准不可用错误，不生成虚假签名。
func (disabledAdapters) Sign(context.Context, SignRequest) (SignatureResult, error) {
	return SignatureResult{}, unavailable("CA", "Sign")
}

// Render 在打印服务未启用时返回标准不可用错误，不生成空白预览文件。
func (disabledAdapters) Render(context.Context, PrintRequest) (RenderedDocument, error) {
	return RenderedDocument{}, unavailable("PRINT", "Render")
}

// Submit 在打印服务未启用时返回标准不可用错误，不创建虚假打印任务。
func (disabledAdapters) Submit(context.Context, PrintRequest) (PrintJob, error) {
	return PrintJob{}, unavailable("PRINT", "Submit")
}

// unavailable 执行不可用状态，并保持调用方约定的输入、输出和错误边界。
func unavailable(system, operation string) error {
	return &Error{Kind: ErrorUnavailable, System: system, Operation: operation}
}
