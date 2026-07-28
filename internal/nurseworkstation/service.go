// Package nurseworkstation（护士工作站）提供护理记录查询、校验、变更和状态流转编排能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package nurseworkstation

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

var (
	ErrInvalid    = errors.New("invalid nurse workstation input")
	ErrNotFound   = errors.New("nurse workstation record not found")
	ErrConflict   = errors.New("nurse workstation record version conflict")
	ErrTransition = errors.New("invalid nurse workstation state transition")
)

type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

type Repository interface {
	ListNurseRecords(context.Context, int64, model.User, model.NurseRecordQuery) (model.NurseRecordPage, error)
	GetNurseRecord(context.Context, int64, string, int64, model.User) (model.NurseRecord, error)
	CreateNurseRecordAudited(context.Context, int64, string, model.User, model.NurseRecordInput, string, AuditEvent) (model.NurseRecord, error)
	UpdateNurseRecordAudited(context.Context, int64, string, int64, model.User, model.NurseRecordInput, AuditEvent) (model.NurseRecord, error)
	DeleteNurseRecordAudited(context.Context, int64, string, int64, int64, model.User, AuditEvent) error
	TransitionNurseRecordAudited(context.Context, int64, string, int64, int64, model.User, string, []string, map[string]any, AuditEvent) (model.NurseRecord, error)
	ListNurseDepartmentStatistics(context.Context, int64, model.User, string, string) ([]model.NurseDepartmentStatistic, error)
}

type Service struct{ repository Repository }

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository) *Service { return &Service{repository: repository} }

// List 校验护理资源和查询条件，限制分页范围并规范日期区间后查询记录。
func (s *Service) List(ctx context.Context, projectID int64, user model.User, query model.NurseRecordQuery) (model.NurseRecordPage, error) {
	if s == nil || s.repository == nil || projectID <= 0 || !ValidResource(query.Resource) {
		return model.NurseRecordPage{}, ErrInvalid
	}
	query.Condition = strings.TrimSpace(query.Condition)
	query.VstCad = strings.TrimSpace(query.VstCad)
	query.PatientName = strings.TrimSpace(query.PatientName)
	query.BusinessNo = strings.TrimSpace(query.BusinessNo)
	query.State = strings.ToUpper(strings.TrimSpace(query.State))
	query.OrderType = strings.TrimSpace(query.OrderType)
	if query.OrderType != "" && query.OrderType != "1" && query.OrderType != "2" {
		return model.NurseRecordPage{}, fmt.Errorf("%w: orderType 仅支持 1 或 2", ErrInvalid)
	}
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
	if err := validateDateRange(query.StartDate, query.EndDate); err != nil {
		return model.NurseRecordPage{}, err
	}
	return s.repository.ListNurseRecords(ctx, projectID, user, query)
}

// Get 校验项目、资源和记录标识后读取用户可访问的护理记录。
func (s *Service) Get(ctx context.Context, projectID int64, resource string, recordID int64, user model.User) (model.NurseRecord, error) {
	if s == nil || s.repository == nil || projectID <= 0 || recordID <= 0 || !ValidResource(resource) {
		return model.NurseRecord{}, ErrInvalid
	}
	return s.repository.GetNurseRecord(ctx, projectID, resource, recordID, user)
}

// Create 按护理资源校验并整理输入，以该资源的初始状态创建记录和审计日志。
func (s *Service) Create(ctx context.Context, projectID int64, resource string, user model.User, input model.NurseRecordInput, event AuditEvent) (model.NurseRecord, error) {
	if s == nil || s.repository == nil || projectID <= 0 || !ValidResource(resource) {
		return model.NurseRecord{}, ErrInvalid
	}
	if err := prepareInput(resource, &input, true); err != nil {
		return model.NurseRecord{}, err
	}
	return s.repository.CreateNurseRecordAudited(ctx, projectID, resource, user, input, initialState(resource), event)
}

// Update 校验记录版本和资源字段后更新护理记录，使用乐观锁防止覆盖并发修改。
func (s *Service) Update(ctx context.Context, projectID int64, resource string, recordID int64, user model.User, input model.NurseRecordInput, event AuditEvent) (model.NurseRecord, error) {
	if s == nil || s.repository == nil || projectID <= 0 || recordID <= 0 || input.Version <= 0 || !ValidResource(resource) {
		return model.NurseRecord{}, ErrInvalid
	}
	if err := prepareInput(resource, &input, false); err != nil {
		return model.NurseRecord{}, err
	}
	return s.repository.UpdateNurseRecordAudited(ctx, projectID, resource, recordID, user, input, event)
}

// Delete 按项目、资源、记录和版本删除护理记录，并同步写入审计日志。
func (s *Service) Delete(ctx context.Context, projectID int64, resource string, recordID, version int64, user model.User, event AuditEvent) error {
	if s == nil || s.repository == nil || projectID <= 0 || recordID <= 0 || version <= 0 || !ValidResource(resource) {
		return ErrInvalid
	}
	return s.repository.DeleteNurseRecordAudited(ctx, projectID, resource, recordID, version, user, event)
}

// Transition 根据资源和动作查找允许的状态迁移，校验附加字段后以乐观锁完成流转。
func (s *Service) Transition(ctx context.Context, projectID int64, resource string, recordID int64, action string, user model.User, input model.NurseTransitionInput, event AuditEvent) (model.NurseRecord, error) {
	if s == nil || s.repository == nil || projectID <= 0 || recordID <= 0 || input.Version <= 0 || !ValidResource(resource) {
		return model.NurseRecord{}, ErrInvalid
	}
	action = strings.ToLower(strings.TrimSpace(action))
	transition, ok := transitions[resource][action]
	if !ok {
		return model.NurseRecord{}, ErrTransition
	}
	if err := validateFields(resource, input.Fields); err != nil {
		return model.NurseRecord{}, err
	}
	return s.repository.TransitionNurseRecordAudited(ctx, projectID, resource, recordID, input.Version, user, transition.state, transition.from, input.Fields, event)
}

// DepartmentStatistics 执行部门统计，并保持调用方约定的输入、输出和错误边界。
func (s *Service) DepartmentStatistics(ctx context.Context, projectID int64, user model.User, startDate, endDate string) ([]model.NurseDepartmentStatistic, error) {
	if s == nil || s.repository == nil || projectID <= 0 {
		return nil, ErrInvalid
	}
	if err := validateDateRange(startDate, endDate); err != nil {
		return nil, err
	}
	return s.repository.ListNurseDepartmentStatistics(ctx, projectID, user, startDate, endDate)
}

type transitionSpec struct {
	state string
	from  []string
}

var transitions = map[string]map[string]transitionSpec{
	model.NurseResourceOrders: {
		"execute": {state: "EXECUTED", from: []string{"PENDING", "ACTIVE", "SPLIT"}},
		"split":   {state: "SPLIT", from: []string{"PENDING", "ACTIVE"}},
		"confirm": {state: "ACTIVE", from: []string{"PENDING"}},
		"stop":    {state: "STOPPED", from: []string{"PENDING", "ACTIVE", "SPLIT"}},
		"cancel":  {state: "CANCELLED", from: []string{"PENDING", "ACTIVE", "SPLIT"}},
	},
	model.NurseResourceExecutions: {
		"complete": {state: "COMPLETED", from: []string{"PENDING", "ACTIVE"}},
		"cancel":   {state: "CANCELLED", from: []string{"PENDING", "ACTIVE"}},
	},
	model.NurseResourceCharges: {
		"verify": {state: "VERIFIED", from: []string{"PENDING", "ACTIVE", "CHARGED"}},
		"cancel": {state: "CANCELLED", from: []string{"PENDING", "ACTIVE", "CHARGED"}},
	},
	model.NurseResourceShifts: {
		"complete": {state: "COMPLETED", from: []string{"ACTIVE", "PENDING"}},
	},
	model.NurseResourceConsultations: {
		"complete": {state: "COMPLETED", from: []string{"ACTIVE", "PENDING"}},
		"cancel":   {state: "CANCELLED", from: []string{"ACTIVE", "PENDING"}},
	},
}

var allowedFields = map[string]map[string]bool{
	model.NurseResourceOrders: fieldSet(
		"orderNo", "parentNo", "groupNo", "orderName", "xtxh", "mc", "ypgg", "zjlx",
		"smallSl", "smallDw", "bigSl", "bigDw", "frequCode", "frequName", "tianshu",
		"lypcCode", "supplyCode", "supplyName", "fuyzxh", "fuyzmc", "startTime",
		"orderTime", "yizhums", "psbz", "psjg", "physicianInstruction", "physicianCode",
		"physicianName", "stopTime", "stopReason", "revokeReason", "revokedAt", "revokedBy",
		"sfkz", "orderFlag", "statusFlag", "drugQuan", "zxdw", "dj", "yzlx", "typeRoot",
		"parentNo", "groupNo", "drcs", "fybz", "warnFlag", "splitStatus", "bzxx", "bedName",
		"bedNumber", "onceReceive", "sortNum", "orderKind", "itemCode", "systemCode", "systemName",
		"orderType", "spec", "dosageForm", "dosage", "dosageUnit", "quantity", "quantityUnit", "conversionRatio", "routeCode",
		"routeName", "frequencyCode", "frequencyName", "pickupFrequencyCode", "pickupFrequencyName",
		"days", "description", "skinTest", "infusionFee", "forceSelfPay", "parentOrderId",
		"parentOrderNo", "parentOrderName", "confirmedAt", "confirmedBy", "xh", "bmxh", "zjlxmc",
		"gyfs", "gyfsmc", "gyfslb", "fybm", "fymc", "drbjcs", "yrcs", "zl", "zldw", "tj",
		"tjdw", "ypbzdw", "ypbzl", "ypzxdw", "ypcddm", "fzfl", "flxh", "yporxm", "yplx",
		"ypsppb", "bzbm", "actualkc", "ksdm", "ksmc", "cdjgxh", "lypcName", "syzlFlag",
		"pishilx", "gzpsbz", "wbyzbz", "zxdwSl", "syzlcs",
	),
	model.NurseResourceExecutions:     fieldSet("orderNo", "orderName", "drugQuan", "zxdw", "frequName", "supplyName", "startTime", "performanceTime", "performanceOperCode", "performanceOperName", "sjyl", "operation", "bzxx", "typeRoot", "yzlx"),
	model.NurseResourceCharges:        fieldSet("cfdh", "jzxh", "yzh", "lth", "fymc", "xmmc", "chargeName", "type", "yjlx", "fybz", "dw", "sl", "dj", "jine", "money", "kzys", "yzsj", "sfsj", "sj", "sfsb", "sfbz", "fypb", "orderFlag", "statusFlag", "ypgg", "zxksdm", "zxksmc", "qzzfbz", "hisHdbz", "hisJsBz", "creatorName", "shijianId", "cancelReason", "cancelledAt", "cancelledBy"),
	model.NurseResourceShifts:         fieldSet("handoverPerson", "handOverTime", "receiver", "liablePerson", "name", "observationItem", "analysis", "examine", "treatmentMeasures", "nursingAdvice", "nursingEvaluation", "nursingProblems", "jzkh", "cstNam", "sexNam", "age", "bedNum", "emgDepCodName", "jbzdDes", "hisYsZd", "emgDat", "emgFkCodName"),
	model.NurseResourceShiftTemplates: fieldSet("name", "observationItem", "analysis", "examine", "treatmentMeasures", "nursingAdvice", "nursingEvaluation", "nursingProblems"),
	model.NurseResourceInspections:    fieldSet("binganhao", "cstNam", "sexName", "xmmc", "laborder", "qsDate", "sjDate", "sjrName", "cxDate", "cxrName"),
	model.NurseResourceConsultations:  fieldSet("vstCad", "cstNam", "hzDate", "hzmd", "hzyj", "sqDate", "sqrName", "cstSeq", "CSTDAT", "CSTDEPCOD", "CSTDEPNAME", "CSTNAM", "CSTTZDAT", "HZFS", "JBZD_DES", "AVGTIME"),
	model.NurseResourceHandovers:      fieldSet("patientName", "fzdj", "yqynHzly", "yqynZsdw", "yqynYs", "yqynYongYang", "yqynYongYao", "yaynDaoGuan", "tw", "mb", "hx", "xy", "xybhd", "xt", "nrsSco", "yqynBz"),
	model.NurseResourceDocuments:      fieldSet("name", "sex", "age", "bedNum", "emgDate", "typeName", "docDate", "doctorName", "modelName", "modelId", "docId"),
	model.NurseResourceAdviceGroups:   fieldSet("groupName", "orderName", "supplyName", "frequName", "drugQuan", "zxdw", "sl"),
}

// fieldSet 执行字段，并保持调用方约定的输入、输出和错误边界。
func fieldSet(fields ...string) map[string]bool {
	result := make(map[string]bool, len(fields))
	for _, field := range fields {
		result[field] = true
	}
	return result
}

// ValidResource 执行资源，并保持调用方约定的输入、输出和错误边界。
func ValidResource(resource string) bool {
	_, ok := allowedFields[strings.TrimSpace(resource)]
	return ok
}

// prepareInput 准备输入，并保持调用方约定的输入、输出和错误边界。
func prepareInput(resource string, input *model.NurseRecordInput, create bool) error {
	input.VstCad = limited(input.VstCad, 100)
	input.PatientName = limited(input.PatientName, 150)
	input.BusinessNo = limited(input.BusinessNo, 100)
	if input.OccurredAt == "" {
		input.OccurredAt = time.Now().Format("2006-01-02 15:04:05")
	} else {
		parsed, err := parseDateTime(input.OccurredAt)
		if err != nil {
			return fmt.Errorf("%w: occurredAt 格式无效", ErrInvalid)
		}
		input.OccurredAt = parsed.Format("2006-01-02 15:04:05")
	}
	if err := validateFields(resource, input.Fields); err != nil {
		return err
	}
	if create && resource != model.NurseResourceShiftTemplates && resource != model.NurseResourceAdviceGroups && input.EmgSeq <= 0 && input.PatientID <= 0 && input.VstCad == "" {
		return fmt.Errorf("%w: 患者标识不能为空", ErrInvalid)
	}
	switch resource {
	case model.NurseResourceShifts:
		for _, field := range []string{"handoverPerson", "receiver", "liablePerson", "handOverTime"} {
			if fieldString(input.Fields, field) == "" {
				return fmt.Errorf("%w: %s 不能为空", ErrInvalid, field)
			}
		}
	case model.NurseResourceShiftTemplates:
		if fieldString(input.Fields, "name") == "" {
			return fmt.Errorf("%w: name 不能为空", ErrInvalid)
		}
	case model.NurseResourceCharges:
		if fieldString(input.Fields, "fymc") == "" && fieldString(input.Fields, "xmmc") == "" {
			return fmt.Errorf("%w: 费用名称不能为空", ErrInvalid)
		}
		if quantity, exists := input.Fields["sl"]; exists && number(quantity) <= 0 {
			return fmt.Errorf("%w: sl 必须大于 0", ErrInvalid)
		}
	case model.NurseResourceConsultations:
		if fieldString(input.Fields, "hzmd") == "" {
			return fmt.Errorf("%w: hzmd 不能为空", ErrInvalid)
		}
	case model.NurseResourceOrders:
		if fieldString(input.Fields, "orderName") == "" {
			return fmt.Errorf("%w: orderName 不能为空", ErrInvalid)
		}
	case model.NurseResourceAdviceGroups:
		if fieldString(input.Fields, "groupName") == "" {
			return fmt.Errorf("%w: groupName 不能为空", ErrInvalid)
		}
	}
	return nil
}

// validateFields 校验字段，并保持调用方约定的输入、输出和错误边界。
func validateFields(resource string, fields map[string]any) error {
	if fields == nil {
		return fmt.Errorf("%w: fields 不能为空", ErrInvalid)
	}
	allowed, ok := allowedFields[resource]
	if !ok || len(fields) > len(allowed) {
		return ErrInvalid
	}
	for key, value := range fields {
		if !allowed[key] {
			return fmt.Errorf("%w: 不支持字段 %s", ErrInvalid, key)
		}
		switch typed := value.(type) {
		case nil, bool, float64, string:
			if text, ok := typed.(string); ok && len([]rune(text)) > 8000 {
				return fmt.Errorf("%w: 字段 %s 过长", ErrInvalid, key)
			}
		default:
			return fmt.Errorf("%w: 字段 %s 类型无效", ErrInvalid, key)
		}
	}
	return nil
}

// initialState 执行状态，并保持调用方约定的输入、输出和错误边界。
func initialState(resource string) string {
	switch resource {
	case model.NurseResourceOrders, model.NurseResourceExecutions, model.NurseResourceCharges:
		return "PENDING"
	default:
		return "ACTIVE"
	}
}

// validateDateRange 校验日期，并保持调用方约定的输入、输出和错误边界。
func validateDateRange(startDate, endDate string) error {
	var start, end time.Time
	var err error
	if startDate != "" {
		start, err = time.ParseInLocation("2006-01-02", startDate, time.Local)
		if err != nil {
			return fmt.Errorf("%w: startDate 格式无效", ErrInvalid)
		}
	}
	if endDate != "" {
		end, err = time.ParseInLocation("2006-01-02", endDate, time.Local)
		if err != nil {
			return fmt.Errorf("%w: endDate 格式无效", ErrInvalid)
		}
	}
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return fmt.Errorf("%w: startDate 不能晚于 endDate", ErrInvalid)
	}
	return nil
}

// parseDateTime 解析日期，并保持调用方约定的输入、输出和错误边界。
func parseDateTime(value string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, strings.TrimSpace(value), time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, ErrInvalid
}

// limited 去除文本首尾空白，并按 Unicode 字符数截断到业务字段允许的最大长度。
func limited(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}
	return value
}

// fieldString 执行字段，并保持调用方约定的输入、输出和错误边界。
func fieldString(fields map[string]any, key string) string {
	value, exists := fields[key]
	if !exists || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// number 把浮点数或数字文本转换为有限 float64，非数字、NaN 和无穷值统一按零处理。
func number(value any) float64 {
	switch typed := value.(type) {
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return 0
		}
		return typed
	case string:
		parsed, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed
	default:
		return 0
	}
}
