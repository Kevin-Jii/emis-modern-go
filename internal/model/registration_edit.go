// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：registration_edit.go
// 功能说明：定义登记编辑相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const RegistrationEditPermissionModule = "REGISTRATION_EDIT"

var (
	registrationEditFieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,79}$`)
	registrationEditReserved  = map[string]bool{
		"projectId": true, "patientId": true, "emgSeq": true, "version": true,
		"fields": true, "departmentId": true, "ownerUserId": true,
		"createTime": true, "updateTime": true, "createdAt": true, "updatedAt": true,
	}
)

type RegistrationEditInput struct {
	EmgSeq  int64          `json:"emgSeq"`
	Version int64          `json:"version"`
	Fields  map[string]any `json:"fields"`
}

type RegistrationEditDetail struct {
	PatientID    int64          `json:"patientId"`
	ProjectID    int64          `json:"projectId"`
	EmgSeq       int64          `json:"emgSeq"`
	Fields       map[string]any `json:"fields"`
	DepartmentID int64          `json:"departmentId"`
	OwnerUserID  int64          `json:"ownerUserId"`
	Version      int64          `json:"version"`
	CreatedAt    string         `json:"createTime"`
	UpdatedAt    string         `json:"updateTime"`
}

type RegistrationEditDepartment struct {
	ID       int64  `json:"id"`
	ComNo    string `json:"comno"`
	ComCName string `json:"comcname"`
}

type RegistrationEditDepartmentPage struct {
	Rows     []RegistrationEditDepartment
	Total    int
	PageNum  int
	PageSize int
}

type RegistrationEditDictionaryItem struct {
	ID         int64  `json:"id"`
	TypeCode   string `json:"typecode"`
	InfoCode   string `json:"infocode"`
	Info       string `json:"info"`
	Remark     string `json:"remark"`
	ParentCode string `json:"parentcode"`
	OrderNum   int    `json:"orderNum"`
	Version    int64  `json:"version"`
}

type RegistrationEditBed struct {
	BedID    string `json:"bedid"`
	BedNum   string `json:"bedNum"`
	BedPlace string `json:"bedPlace"`
	Occupied bool   `json:"occupied"`
	Selected bool   `json:"selected"`
}

type RegistrationEditOutcome struct {
	SQLSeq          int64          `json:"sqlSeq"`
	ProjectID       int64          `json:"projectId"`
	EmgSeq          int64          `json:"emgSeq"`
	SQLDat          string         `json:"sqlDat"`
	SQLStaCod       string         `json:"sqlStaCod"`
	SQLDepCod       string         `json:"sqlDepCod"`
	SQLBed          string         `json:"sqlBed"`
	SQLInpatientNum string         `json:"sqlInpatientNum"`
	SQLDes          string         `json:"sqlDes"`
	SQLNurNam       string         `json:"sqlNurNam"`
	SQLRemark       string         `json:"sqlRemark"`
	Remark          string         `json:"remark"`
	Fields          map[string]any `json:"fields"`
	DepartmentID    int64          `json:"departmentId"`
	OwnerUserID     int64          `json:"ownerUserId"`
	Version         int64          `json:"version"`
	CreatedAt       string         `json:"createTime"`
	UpdatedAt       string         `json:"updateTime"`
}

type RegistrationEditOutcomeInput struct {
	SQLSeq  int64  `json:"sqlSeq"`
	EmgSeq  int64  `json:"emgSeq"`
	SQLDat  string `json:"sqlDat"`
	Version int64  `json:"version"`
}

type RegistrationEditPermissionSet struct {
	Query  bool `json:"query"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
}

type RegistrationEditAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// ValidateRegistrationEditInput 校验登记编辑输入，并保持调用方约定的输入、输出和错误边界。
func ValidateRegistrationEditInput(input RegistrationEditInput) error {
	if input.EmgSeq <= 0 {
		return errors.New("emgSeq 必须是有效的患者就诊序号")
	}
	if input.Version <= 0 {
		return errors.New("更新必须携带有效 version")
	}
	if len(input.Fields) == 0 {
		return errors.New("fields 不能为空")
	}
	if len(input.Fields) > 512 {
		return errors.New("fields 字段数量超过限制")
	}
	for key, value := range input.Fields {
		if !registrationEditFieldName.MatchString(key) || registrationEditReserved[key] {
			return fmt.Errorf("fields 包含不允许的字段 %q", key)
		}
		if err := validateRegistrationEditValue(value, 0); err != nil {
			return fmt.Errorf("fields.%s: %w", key, err)
		}
	}
	for _, field := range []string{
		"cstNam", "emgDat", "cstAge", "cmpPsnCod", "arvChlCod",
		"cstDspCod", "emgFkCod", "nrsSco", "chkLvlCod", "emgAreCod",
	} {
		if !registrationEditPresent(input.Fields[field]) {
			return fmt.Errorf("fields.%s 不能为空", field)
		}
	}
	if value, _ := input.Fields["emgDat"].(string); !ValidRegistrationEditTimestamp(value) {
		return errors.New("fields.emgDat 时间格式无效")
	}
	if value, ok := input.Fields["sqlDat"].(string); ok && strings.TrimSpace(value) != "" && !ValidRegistrationEditTimestamp(value) {
		return errors.New("fields.sqlDat 时间格式无效")
	}
	encoded, err := json.Marshal(input.Fields)
	if err != nil {
		return fmt.Errorf("fields 无法编码: %w", err)
	}
	if len(encoded) > 256<<10 {
		return errors.New("fields 内容超过 256 KiB 限制")
	}
	return nil
}

// ValidateRegistrationEditOutcomeInput 校验登记编辑去向输入，并保持调用方约定的输入、输出和错误边界。
func ValidateRegistrationEditOutcomeInput(input RegistrationEditOutcomeInput) error {
	if input.SQLSeq <= 0 || input.EmgSeq <= 0 || input.Version <= 0 {
		return errors.New("sqlSeq、emgSeq 和 version 必须为正整数")
	}
	if !ValidRegistrationEditTimestamp(input.SQLDat) {
		return errors.New("sqlDat 时间格式无效")
	}
	return nil
}

// ValidRegistrationEditTimestamp 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func ValidRegistrationEditTimestamp(value string) bool {
	_, err := NormalizeRegistrationEditTimestamp(value)
	return err == nil
}

// NormalizeRegistrationEditTimestamp 归一化登记编辑，并保持调用方约定的输入、输出和错误边界。
func NormalizeRegistrationEditTimestamp(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("timestamp is required")
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("timestamp format is invalid")
}

// APIData 处理数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (detail RegistrationEditDetail) APIData() map[string]any {
	fields := cloneRegistrationEditFields(detail.Fields)
	legacyFields := cloneRegistrationEditFields(fields)
	legacyFields["patientId"] = detail.PatientID
	legacyFields["projectId"] = detail.ProjectID
	legacyFields["emgSeq"] = detail.EmgSeq
	legacyFields["version"] = detail.Version

	emg := cloneRegistrationEditFields(legacyFields)
	if remark, ok := legacyFields["emgRemark"]; ok {
		emg["remark"] = remark
	}
	groups := map[string]map[string]any{
		"ABN":        {},
		"CARMS":      registrationEditFieldSubset(legacyFields, "cirLvlCod", "breLvlCod", "bdyLvlCod", "sptLvlCod", "lanLvlCod", "cramsSco"),
		"EmisEmgInf": emg,
		"GCS":        registrationEditFieldSubset(legacyFields, "eyeRctCod", "lanRctCod", "actRctCod", "gcsSco"),
		"MEWS":       registrationEditFieldSubset(legacyFields, "tmpNbr", "hrtRte", "breNbr", "sbpupNbr", "sbpdownNbr", "oxyNbr", "xt", "xtFlag", "mewsSco"),
		"NRS":        registrationEditFieldsWithPrefix(legacyFields, "nrs"),
		"GWDD":       registrationEditFieldsWithPrefix(legacyFields, "zcddexpf"),
		"ZUZHONG":    registrationEditFieldSubset(legacyFields, "mtCod", "szthCod", "wlCod", "czFlag"),
		"SQL":        registrationEditFieldsWithPrefix(legacyFields, "sql"),
		"frbr": registrationEditFieldSubset(legacyFields,
			"deleteFlag", "editDate", "editEmpName", "editEmpid", "fenzhenQx", "fenzhenQxQt",
			"lctzHxdZz", "lctzQsttBz", "lctzQtzzBm", "lctzWcdZz", "lxbxsJqywcgs",
			"lxbxsJqywlsbljcs", "lxbxsQjcs", "lxbxsYwjcglszzbl", "patientAge",
			"patientAgeUnit", "patientBirthday", "patientIdentity", "patientName", "patientPhone",
			"patientSexCod", "patientTemp", "precheckGh", "precheckName", "registerDate",
			"registerId", "remark", "yscrbFlag"),
	}
	result := map[string]any{
		"patientId": detail.PatientID, "projectId": detail.ProjectID, "emgSeq": detail.EmgSeq,
		"version": detail.Version, "fields": fields, "registration": fields,
		"departmentId": detail.DepartmentID, "ownerUserId": detail.OwnerUserID,
		"createTime": detail.CreatedAt, "updateTime": detail.UpdatedAt,
	}
	for key, value := range groups {
		result[key] = value
	}
	return result
}

// validateRegistrationEditValue 校验登记编辑，并保持调用方约定的输入、输出和错误边界。
func validateRegistrationEditValue(value any, depth int) error {
	if depth > 2 {
		return errors.New("嵌套层级超过限制")
	}
	switch typed := value.(type) {
	case nil, bool, json.Number,
		float32, float64,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64:
		return nil
	case string:
		if len(typed) > 16<<10 {
			return errors.New("文本内容超过 16 KiB 限制")
		}
		return nil
	case []any:
		if len(typed) > 256 {
			return errors.New("数组元素数量超过限制")
		}
		for _, item := range typed {
			if err := validateRegistrationEditValue(item, depth+1); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("不支持的值类型 %T", value)
	}
}

// registrationEditPresent 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func registrationEditPresent(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(typed) != ""
	default:
		return true
	}
}

// cloneRegistrationEditFields 构建登记编辑字段，并保持调用方约定的输入、输出和错误边界。
func cloneRegistrationEditFields(fields map[string]any) map[string]any {
	result := make(map[string]any, len(fields))
	for key, value := range fields {
		result[key] = value
	}
	return result
}

// registrationEditFieldSubset 执行登记编辑字段，并保持调用方约定的输入、输出和错误边界。
func registrationEditFieldSubset(fields map[string]any, keys ...string) map[string]any {
	result := make(map[string]any)
	for _, key := range keys {
		if value, ok := fields[key]; ok {
			result[key] = value
		}
	}
	return result
}

// registrationEditFieldsWithPrefix 执行登记编辑字段，并保持调用方约定的输入、输出和错误边界。
func registrationEditFieldsWithPrefix(fields map[string]any, prefix string) map[string]any {
	result := make(map[string]any)
	for key, value := range fields {
		if strings.HasPrefix(strings.ToLower(key), strings.ToLower(prefix)) {
			result[key] = value
		}
	}
	return result
}
