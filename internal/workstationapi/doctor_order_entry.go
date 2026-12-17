// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：doctor_order_entry.go
// 功能说明：负责医生医嘱录入相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationapi

import (
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/dictionary"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const doctorOrderOptionTypeCodes = "JLDW,YFXTXH,YIZHU_GYFS,YIZHU_LYPC,YIZHU_PL,YIZHU_YSZT_COD"

var errDoctorOrderInput = errors.New("doctor order input is invalid")
var errDoctorDiagnosisRequired = errors.New("patient diagnosis is required")

// apiProjectDoctorOrderEntryPatient 处理医生医嘱录入患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorOrderEntryPatient(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.doctorOrderEntryContext(w, r)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "患者数据存储不可用")
		return
	}
	emgSeq, err := doctorOrderEmgSeq(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是正整数")
		return
	}
	patient, err := s.patientStore.GetPatientByEmgSeq(r.Context(), projectID, emgSeq, user)
	if err != nil {
		if errors.Is(err, domainerr.ErrNotFound) {
			s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "患者不存在或不在当前数据权限范围内")
			return
		}
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询医嘱开设患者失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": patient})
}

// apiProjectDoctorOrderEntryOptions 处理医生医嘱录入选项接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorOrderEntryOptions(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.doctorOrderEntryContext(w, r)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "医嘱开设数据存储不可用")
		return
	}
	dictionaries, err := s.dictionaryService.List(r.Context(), projectID, doctorOrderOptionTypeCodes)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询医嘱选项失败")
		return
	}
	systems, err := s.store.ListDoctorMedicationSystems(r.Context(), projectID)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询药房系统失败")
		return
	}
	data := doctorOrderEntryOptions(dictionaries, systems)
	data.PhysicianInstructions = doctorOrderDictionaryOptions(dictionaries.ItemsByType["YIZHU_YSZT_COD"])
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
	_ = user
}

// apiProjectDoctorOrderEntryItems 处理医生医嘱录入接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorOrderEntryItems(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.doctorOrderEntryContext(w, r)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "医嘱项目数据存储不可用")
		return
	}
	pageNum, pageSize, err := apihelper.PageQueryCapped(r, 20)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageNum 或 pageSize 无效")
		return
	}
	kind := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("kind")))
	if !doctorOrderKindAllowed(kind) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kind 仅支持 MEDICATION、SERVICE 或 TEXT")
		return
	}
	page, err := s.store.ListDoctorOrderCatalogItems(r.Context(), projectID, model.DoctorOrderCatalogQuery{
		Kind: kind, Condition: r.URL.Query().Get("condition"), SystemCode: r.URL.Query().Get("systemCode"),
		PageNum: pageNum, PageSize: pageSize,
	})
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询医嘱项目失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiProjectDoctorParentOrders 处理医生医嘱接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorParentOrders(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.doctorOrderEntryContext(w, r)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "父医嘱数据存储不可用")
		return
	}
	emgSeq, err := doctorOrderEmgSeq(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是正整数")
		return
	}
	if _, err := s.patientStore.GetPatientByEmgSeq(r.Context(), projectID, emgSeq, user); err != nil {
		s.writeDoctorOrderPreparationError(w, err)
		return
	}
	rows, err := s.store.ListDoctorParentOrders(r.Context(), projectID, emgSeq, user, r.URL.Query().Get("condition"))
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询父医嘱失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success",
		"data": map[string]any{"rows": rows, "total": len(rows)},
	})
}

// doctorOrderEntryContext 执行医生医嘱录入上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorOrderEntryContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, user, ok := s.doctorRequestContext(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	module, ok := s.requireDoctorModulePermission(w, r, user, projectID, model.NurseResourceOrders, authz.PermQuery)
	if !ok {
		return 0, model.User{}, false
	}
	if !doctorOrderEntryModuleAllowed(module) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "医嘱开设仅允许 DOCTOR_ORDER 模块访问")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// doctorOrderEntryModuleAllowed 执行医生医嘱录入模块，并保持调用方约定的输入、输出和错误边界。
func doctorOrderEntryModuleAllowed(module string) bool {
	return module == model.DoctorOrderModule
}

// doctorOrderEmgSeq 执行医生医嘱，并保持调用方约定的输入、输出和错误边界。
func doctorOrderEmgSeq(r *http.Request) (int64, error) {
	emgSeq, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("emgSeq")), 10, 64)
	if err != nil || emgSeq <= 0 {
		return 0, errDoctorOrderInput
	}
	return emgSeq, nil
}

// doctorOrderEntryOptions 构建医生医嘱录入选项，并保持调用方约定的输入、输出和错误边界。
func doctorOrderEntryOptions(result dictionary.Result, medicationSystems []model.DoctorOrderOption) model.DoctorOrderEntryOptions {
	frequencies := doctorOrderDictionaryOptions(result.ItemsByType["YIZHU_PL"])
	pickupFrequencies := doctorOrderDictionaryOptions(result.ItemsByType["YIZHU_LYPC"])
	if len(pickupFrequencies) == 0 {
		pickupFrequencies = append([]model.DoctorOrderOption(nil), frequencies...)
	}
	return model.DoctorOrderEntryOptions{
		OrderTypes: []model.DoctorOrderOption{
			{Code: "TEMPORARY", Name: "临时医嘱", LegacyCode: "2"},
			{Code: "LONG_TERM", Name: "长期医嘱", LegacyCode: "1"},
		},
		MedicationSystems: mergeDoctorOrderOptions(
			doctorOrderDictionaryOptions(result.ItemsByType["YFXTXH"]), medicationSystems,
		),
		DosageUnits:       doctorOrderDictionaryOptions(result.ItemsByType["JLDW"]),
		Routes:            doctorOrderDictionaryOptions(result.ItemsByType["YIZHU_GYFS"]),
		Frequencies:       frequencies,
		PickupFrequencies: pickupFrequencies,
	}
}

// doctorOrderDictionaryOptions 构建医生医嘱字典选项，并保持调用方约定的输入、输出和错误边界。
func doctorOrderDictionaryOptions(items []dictionary.Item) []model.DoctorOrderOption {
	result := make([]model.DoctorOrderOption, 0, len(items))
	for _, item := range items {
		result = append(result, model.DoctorOrderOption{Code: item.InfoCode, Name: item.Info, Remark: item.Remark})
	}
	return result
}

// mergeDoctorOrderOptions 合并医生医嘱选项，并保持调用方约定的输入、输出和错误边界。
func mergeDoctorOrderOptions(groups ...[]model.DoctorOrderOption) []model.DoctorOrderOption {
	seen := make(map[string]bool)
	result := make([]model.DoctorOrderOption, 0)
	for _, group := range groups {
		for _, item := range group {
			key := strings.ToUpper(strings.TrimSpace(item.Code))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			result = append(result, item)
		}
	}
	return result
}

// prepareDoctorOrderCreateInput 准备医生医嘱新增输入，并保持调用方约定的输入、输出和错误边界。
func (s *Server) prepareDoctorOrderCreateInput(ctx context.Context, projectID int64, user model.User, input *model.NurseRecordInput) error {
	if s.store == nil || input == nil || input.EmgSeq <= 0 {
		return fmt.Errorf("%w: emgSeq 不能为空", errDoctorOrderInput)
	}
	patient, err := s.patientStore.GetPatientByEmgSeq(ctx, projectID, input.EmgSeq, user)
	if err != nil {
		return err
	}
	if !doctorPatientHasDiagnosis(patient) {
		return errDoctorDiagnosisRequired
	}
	input.PatientID = patient.PatientID
	input.VstCad = patient.VstCad
	input.PatientName = patient.CstNam
	if err := s.prepareDoctorOrderFields(ctx, projectID, user, 0, patient.EmgSeq, input.Fields); err != nil {
		return err
	}
	if strings.TrimSpace(input.OccurredAt) == "" {
		input.OccurredAt = doctorOrderFieldString(input.Fields, "startTime")
	}
	return nil
}

// prepareDoctorOrderFields 准备医生医嘱字段，并保持调用方约定的输入、输出和错误边界。
func (s *Server) prepareDoctorOrderFields(ctx context.Context, projectID int64, user model.User, recordID, emgSeq int64, fields map[string]any) error {
	if fields == nil {
		return fmt.Errorf("%w: fields 不能为空", errDoctorOrderInput)
	}
	if err := normalizeDoctorOrderFields(fields); err != nil {
		return err
	}
	kind := doctorOrderFieldString(fields, "orderKind")
	itemCode := doctorOrderFieldString(fields, "itemCode")
	if kind == model.DoctorOrderKindMedication || kind == model.DoctorOrderKindService {
		item, err := s.store.GetDoctorOrderCatalogItem(ctx, projectID, kind, itemCode)
		if err != nil {
			return err
		}
		applyDoctorOrderCatalogItem(fields, item)
	}
	parentID := doctorOrderInt64(fields["parentOrderId"])
	if parentID > 0 {
		if parentID == recordID {
			return fmt.Errorf("%w: 医嘱不能选择自身作为父医嘱", errDoctorOrderInput)
		}
		parent, err := s.service.Get(ctx, projectID, model.NurseResourceOrders, parentID, user)
		if err != nil {
			return err
		}
		if parent.EmgSeq != emgSeq || (parent.State != "PENDING" && parent.State != "ACTIVE" && parent.State != "SPLIT") {
			return fmt.Errorf("%w: 父医嘱不属于当前患者或状态不可用", errDoctorOrderInput)
		}
		fields["parentOrderId"] = float64(parent.RecordID)
		fields["parentOrderNo"] = parent.BusinessNo
		fields["parentOrderName"] = doctorOrderFieldString(parent.Fields, "orderName")
		fields["parentNo"] = parent.BusinessNo
		fields["fuyzxh"] = parent.BusinessNo
		fields["fuyzmc"] = fields["parentOrderName"]
	} else if doctorOrderFieldString(fields, "parentOrderNo") != "" || doctorOrderFieldString(fields, "parentOrderName") != "" {
		return fmt.Errorf("%w: 选择父医嘱时必须提交 parentOrderId", errDoctorOrderInput)
	}
	return validateDoctorOrderFields(fields)
}

// normalizeDoctorOrderFields 归一化医生医嘱字段，并保持调用方约定的输入、输出和错误边界。
func normalizeDoctorOrderFields(fields map[string]any) error {
	kind := strings.ToUpper(doctorOrderFirstString(fields, "orderKind", "kind"))
	if kind == "" {
		kind = model.DoctorOrderKindText
	}
	if !doctorOrderKindAllowed(kind) {
		return fmt.Errorf("%w: orderKind 仅支持 MEDICATION、SERVICE 或 TEXT", errDoctorOrderInput)
	}
	fields["orderKind"] = kind
	copyDoctorOrderAlias(fields, "orderName", "mc")
	copyDoctorOrderAlias(fields, "spec", "ypgg")
	copyDoctorOrderAlias(fields, "dosage", "drugQuan")
	copyDoctorOrderAlias(fields, "dosageUnit", "zxdw")
	copyDoctorOrderAlias(fields, "quantity", "bigSl")
	copyDoctorOrderAlias(fields, "quantityUnit", "bigDw")
	copyDoctorOrderAlias(fields, "routeCode", "supplyCode", "gyfs")
	copyDoctorOrderAlias(fields, "routeName", "supplyName", "gyfsmc")
	copyDoctorOrderAlias(fields, "frequencyCode", "frequCode")
	copyDoctorOrderAlias(fields, "frequencyName", "frequName")
	copyDoctorOrderAlias(fields, "pickupFrequencyCode", "lypcCode")
	copyDoctorOrderAlias(fields, "pickupFrequencyName", "lypcName")
	copyDoctorOrderAlias(fields, "days", "tianshu")
	copyDoctorOrderAlias(fields, "description", "yizhums")
	copyDoctorOrderAlias(fields, "skinTest", "psbz")
	copyDoctorOrderAlias(fields, "infusionFee", "syzlFlag")
	copyDoctorOrderAlias(fields, "forceSelfPay", "sfkz")
	if doctorOrderFieldString(fields, "startTime") == "" {
		fields["startTime"] = doctorOrderFieldString(fields, "orderTime")
	}
	orderType, yzlx := normalizedDoctorOrderType(doctorOrderFirstString(fields, "orderType", "yzlx"))
	if orderType == "" {
		return fmt.Errorf("%w: orderType 仅支持 TEMPORARY 或 LONG_TERM", errDoctorOrderInput)
	}
	fields["orderType"] = orderType
	fields["yzlx"] = yzlx
	return nil
}

// validateDoctorOrderFields 校验医生医嘱字段，并保持调用方约定的输入、输出和错误边界。
func validateDoctorOrderFields(fields map[string]any) error {
	kind := doctorOrderFieldString(fields, "orderKind")
	name := doctorOrderFieldString(fields, "orderName")
	if name == "" || len([]rune(name)) > 200 {
		return fmt.Errorf("%w: orderName 不能为空且不能超过 200 个字符", errDoctorOrderInput)
	}
	if doctorOrderFieldString(fields, "startTime") == "" {
		return fmt.Errorf("%w: startTime 不能为空", errDoctorOrderInput)
	}
	if kind == model.DoctorOrderKindMedication || kind == model.DoctorOrderKindService {
		if doctorOrderFieldString(fields, "itemCode") == "" {
			return fmt.Errorf("%w: 药品或服务医嘱必须选择有效 itemCode", errDoctorOrderInput)
		}
	}
	if kind == model.DoctorOrderKindMedication {
		if doctorNumber(fields["dosage"]) <= 0 {
			return fmt.Errorf("%w: 药品单次剂量必须大于 0", errDoctorOrderInput)
		}
		for _, pair := range []struct{ code, name, label string }{
			{"dosageUnit", "dosageUnit", "剂量单位"},
			{"routeCode", "routeName", "给药方式"},
			{"frequencyCode", "frequencyName", "执行频次"},
		} {
			if doctorOrderFieldString(fields, pair.code) == "" || doctorOrderFieldString(fields, pair.name) == "" {
				return fmt.Errorf("%w: %s编码和名称必须同时填写", errDoctorOrderInput, pair.label)
			}
		}
		days := doctorNumber(fields["days"])
		if days < 1 || days > 999 {
			return fmt.Errorf("%w: days 必须在 1 到 999 之间", errDoctorOrderInput)
		}
	}
	return nil
}

// applyDoctorOrderCatalogItem 应用医生医嘱，并保持调用方约定的输入、输出和错误边界。
func applyDoctorOrderCatalogItem(fields map[string]any, item model.DoctorOrderCatalogItem) {
	fields["orderKind"] = item.Kind
	fields["itemCode"] = item.ItemCode
	fields["orderName"] = item.ItemName
	fields["mc"] = item.ItemName
	fields["systemCode"] = item.SystemCode
	fields["systemName"] = item.SystemName
	fields["spec"] = item.Specification
	fields["ypgg"] = item.Specification
	fields["dosageForm"] = item.DosageForm
	fields["zjlxmc"] = item.DosageForm
	fields["conversionRatio"] = item.ConversionRatio
	fields["ypbzl"] = item.ConversionRatio
	if doctorNumber(fields["dosage"]) <= 0 && item.DefaultDosage > 0 {
		fields["dosage"] = item.DefaultDosage
		fields["drugQuan"] = item.DefaultDosage
	}
	if doctorOrderFieldString(fields, "dosageUnit") == "" && item.DosageUnit != "" {
		fields["dosageUnit"], fields["zxdw"] = item.DosageUnit, item.DosageUnit
	}
	if doctorOrderFieldString(fields, "quantityUnit") == "" && item.QuantityUnit != "" {
		fields["quantityUnit"], fields["bigDw"] = item.QuantityUnit, item.QuantityUnit
	}
	if doctorOrderFieldString(fields, "routeCode") == "" && item.DefaultRouteCode != "" {
		fields["routeCode"], fields["supplyCode"], fields["gyfs"] = item.DefaultRouteCode, item.DefaultRouteCode, item.DefaultRouteCode
		fields["routeName"], fields["supplyName"], fields["gyfsmc"] = item.DefaultRouteName, item.DefaultRouteName, item.DefaultRouteName
	}
	if doctorOrderFieldString(fields, "frequencyCode") == "" && item.DefaultFrequencyCode != "" {
		fields["frequencyCode"], fields["frequCode"] = item.DefaultFrequencyCode, item.DefaultFrequencyCode
		fields["frequencyName"], fields["frequName"] = item.DefaultFrequencyName, item.DefaultFrequencyName
	}
	if item.SkinTestRequired {
		fields["skinTest"], fields["psbz"] = true, float64(1)
	}
	fields["warnFlag"] = float64(item.WarningFlag)
}

// copyDoctorOrderAlias 复制医生医嘱，并保持调用方约定的输入、输出和错误边界。
func copyDoctorOrderAlias(fields map[string]any, keys ...string) {
	var value any
	for _, key := range keys {
		if current, exists := fields[key]; exists && current != nil && strings.TrimSpace(fmt.Sprint(current)) != "" {
			value = current
			break
		}
	}
	if value == nil {
		return
	}
	for _, key := range keys {
		fields[key] = value
	}
}

// normalizedDoctorOrderType 执行医生医嘱，并保持调用方约定的输入、输出和错误边界。
func normalizedDoctorOrderType(value string) (string, string) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "", "0", "2", "TEMP", "TEMPORARY":
		return "TEMPORARY", "2"
	case "1", "LONG", "LONG_TERM", "LONG-TERM":
		return "LONG_TERM", "1"
	default:
		return "", ""
	}
}

// doctorOrderKindAllowed 执行医生医嘱，并保持调用方约定的输入、输出和错误边界。
func doctorOrderKindAllowed(kind string) bool {
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case model.DoctorOrderKindMedication, model.DoctorOrderKindService, model.DoctorOrderKindText:
		return true
	default:
		return false
	}
}

// doctorPatientHasDiagnosis 执行医生患者，并保持调用方约定的输入、输出和错误边界。
func doctorPatientHasDiagnosis(patient model.Patient) bool {
	return strings.TrimSpace(patient.HisYsZd) != "" || strings.TrimSpace(patient.PreDgnCod) != ""
}

// doctorOrderFirstString 执行医生医嘱院前急救，并保持调用方约定的输入、输出和错误边界。
func doctorOrderFirstString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := doctorOrderFieldString(fields, key); value != "" {
			return value
		}
	}
	return ""
}

// doctorOrderFieldString 执行医生医嘱字段，并保持调用方约定的输入、输出和错误边界。
func doctorOrderFieldString(fields map[string]any, key string) string {
	if fields == nil {
		return ""
	}
	value, exists := fields[key]
	if !exists || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// doctorOrderInt64 执行医生医嘱，并保持调用方约定的输入、输出和错误边界。
func doctorOrderInt64(value any) int64 {
	switch typed := value.(type) {
	case float64:
		return int64(typed)
	case string:
		parsed, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return parsed
	case int64:
		return typed
	case int:
		return int64(typed)
	default:
		return 0
	}
}

// writeDoctorOrderPreparationError 写入医生医嘱错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeDoctorOrderPreparationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errDoctorDiagnosisRequired):
		s.writeAPIError(w, http.StatusBadRequest, "PATIENT_DIAGNOSIS_REQUIRED", "患者尚未录入诊断，不能开设医嘱")
	case errors.Is(err, errDoctorOrderInput):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", strings.TrimPrefix(err.Error(), errDoctorOrderInput.Error()+": "))
	case errors.Is(err, domainerr.ErrNotFound), errors.Is(err, nurseworkstation.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "患者、医嘱项目或父医嘱不存在，或不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "校验医嘱开设数据失败")
	}
}
