// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：gradeforms.go
// 功能说明：定义评分表相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	GradeformBraden    = "braden"
	GradeformRating    = "rating"
	GradeformSysAssess = "sys-assess"

	GradeformsPermissionModule = "GRADEFORMS"
)

var (
	gradeformFieldName      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,79}$`)
	gradeformReservedFields = map[string]bool{
		"recordId": true, "id": true, "projectId": true, "formType": true,
		"emgSeq": true, "emgSeqStr": true, "version": true, "fields": true,
		"departmentId": true, "ownerUserId": true, "status": true,
		"createTime": true, "updateTime": true, "xtpgSeq": true, "pgId": true,
		"gcsSeq": true,
	}
	gradeformClinicalTimeFields = map[string][]string{
		GradeformBraden:    {"hlDate"},
		GradeformRating:    {"hlDate"},
		GradeformSysAssess: {"crtDat", "hlDate", "pgDate", "morsePfsj"},
	}
	gradeformAssessmentLegacyKeys = map[string]string{
		"daily-system-assessment": "editForm",
		"adl":                     "ADL",
		"analgesia":               "Analgesia",
		"braden":                  "Braden",
		"braden-qs":               "BradenQS",
		"braden-qs-copy":          "BradenQS-copy",
		"braden-qs-yw":            "BradenQS-yw",
		"caprini":                 "Caprini",
		"fall-bed-xh":             "FallBed-Xh",
		"fall-bed-yh":             "FallBed-Yh",
		"fall-bed-yw":             "FallBed-Yw",
		"fall-bed-zcdd":           "FallBed-Zcdd",
		"fall-bed-children-jy":    "FallBed-children-jy",
		"gcs":                     "GCS",
		"gcs-yw":                  "GCS-YW",
		"nrs":                     "NRS",
		"nsars":                   "NSARS",
		"padua":                   "Padua",
		"incontinence-dermatitis": "incontinenceDermatitis",
		"nutrition":               "nutrition",
		"ts":                      "ts",
	}
)

type GradeformInput struct {
	EmgSeq  int64          `json:"emgSeq"`
	Version int64          `json:"version,omitempty"`
	Fields  map[string]any `json:"fields"`
}

type GradeformRecord struct {
	RecordID     int64          `json:"recordId"`
	ProjectID    int64          `json:"projectId"`
	FormType     string         `json:"formType"`
	EmgSeq       int64          `json:"emgSeq"`
	Fields       map[string]any `json:"fields"`
	DepartmentID int64          `json:"departmentId"`
	OwnerUserID  int64          `json:"ownerUserId"`
	Version      int64          `json:"version"`
	CreatedAt    string         `json:"createTime"`
	UpdatedAt    string         `json:"updateTime"`
}

type GradeformQuery struct {
	FormType       string
	AssessmentKind string
	EmgSeq         int64
	PageNum        int
	PageSize       int
}

type GradeformPage struct {
	Rows     []GradeformRecord
	Total    int
	PageNum  int
	PageSize int
}

type GradeformPermissionSet struct {
	Query  bool `json:"query"`
	Create bool `json:"create"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
}

type GradeformAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// ValidGradeformType 执行评分表，并保持调用方约定的输入、输出和错误边界。
func ValidGradeformType(value string) bool {
	switch strings.TrimSpace(value) {
	case GradeformBraden, GradeformRating, GradeformSysAssess:
		return true
	default:
		return false
	}
}

// ValidateGradeformInput 校验评分表输入，并保持调用方约定的输入、输出和错误边界。
func ValidateGradeformInput(formType string, input GradeformInput, creating bool) error {
	if !ValidGradeformType(formType) {
		return errors.New("评分表类型无效")
	}
	if input.EmgSeq <= 0 {
		return errors.New("emgSeq 必须是有效的患者就诊序号")
	}
	if creating && input.Version != 0 {
		return errors.New("新增记录不能指定 version")
	}
	if !creating && input.Version <= 0 {
		return errors.New("更新必须携带有效 version")
	}
	if len(input.Fields) == 0 {
		return errors.New("fields 不能为空")
	}
	if len(input.Fields) > 512 {
		return errors.New("fields 字段数量超过限制")
	}
	for key, value := range input.Fields {
		if !gradeformFieldName.MatchString(key) || gradeformReservedFields[key] {
			return fmt.Errorf("fields 包含不允许的字段 %q", key)
		}
		if err := validateGradeformValue(value, 0); err != nil {
			return fmt.Errorf("fields.%s: %w", key, err)
		}
	}
	if err := validateGradeformClinicalTime(formType, input.Fields); err != nil {
		return err
	}
	if err := validateGradeformAssessmentDiscriminator(formType, input.Fields); err != nil {
		return err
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

// ValidGradeformAssessmentKind 执行评分表评估，并保持调用方约定的输入、输出和错误边界。
func ValidGradeformAssessmentKind(value string) bool {
	_, ok := gradeformAssessmentLegacyKeys[strings.TrimSpace(value)]
	return ok
}

// GradeformLegacyFormKey 生成评分表旧版兼容表单，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func GradeformLegacyFormKey(assessmentKind string) (string, bool) {
	value, ok := gradeformAssessmentLegacyKeys[strings.TrimSpace(assessmentKind)]
	return value, ok
}

// validateGradeformValue 校验评分表，并保持调用方约定的输入、输出和错误边界。
func validateGradeformValue(value any, depth int) error {
	if depth > 6 {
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
		if strings.IndexByte(typed, 0) >= 0 {
			return errors.New("文本内容不能包含空字符")
		}
		return nil
	case []any:
		if len(typed) > 256 {
			return errors.New("数组元素数量超过限制")
		}
		for _, item := range typed {
			if err := validateGradeformValue(item, depth+1); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		if len(typed) > 256 {
			return errors.New("对象字段数量超过限制")
		}
		for key, item := range typed {
			if !gradeformFieldName.MatchString(key) {
				return fmt.Errorf("对象包含不允许的字段 %q", key)
			}
			if err := validateGradeformValue(item, depth+1); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
		return nil
	default:
		return fmt.Errorf("不支持的值类型 %T", value)
	}
}

// validateGradeformClinicalTime 校验评分表临床，并保持调用方约定的输入、输出和错误边界。
func validateGradeformClinicalTime(formType string, fields map[string]any) error {
	candidates := gradeformClinicalTimeFields[formType]
	for _, field := range candidates {
		value, exists := fields[field]
		if !exists {
			continue
		}
		timestamp, ok := value.(string)
		if !ok || strings.TrimSpace(timestamp) == "" {
			return fmt.Errorf("fields.%s 必须是非空字符串", field)
		}
		return nil
	}
	paths := make([]string, len(candidates))
	for index, field := range candidates {
		paths[index] = "fields." + field
	}
	return fmt.Errorf("%s 至少填写一项", strings.Join(paths, "、"))
}

// validateGradeformAssessmentDiscriminator 校验评分表评估，并保持调用方约定的输入、输出和错误边界。
func validateGradeformAssessmentDiscriminator(formType string, fields map[string]any) error {
	assessmentKindValue, hasAssessmentKind := fields["assessmentKind"]
	legacyFormKeyValue, hasLegacyFormKey := fields["legacyFormKey"]
	if !hasAssessmentKind && !hasLegacyFormKey {
		return nil
	}
	if formType != GradeformSysAssess {
		return errors.New("assessmentKind 和 legacyFormKey 仅适用于 sys-assess")
	}
	if !hasAssessmentKind || !hasLegacyFormKey {
		return errors.New("fields.assessmentKind 和 fields.legacyFormKey 必须同时填写")
	}
	assessmentKind, kindOK := assessmentKindValue.(string)
	legacyFormKey, keyOK := legacyFormKeyValue.(string)
	if !kindOK || !keyOK || assessmentKind != strings.TrimSpace(assessmentKind) || legacyFormKey != strings.TrimSpace(legacyFormKey) {
		return errors.New("fields.assessmentKind 与 fields.legacyFormKey 不在允许的量表契约内")
	}
	expectedLegacyFormKey, known := GradeformLegacyFormKey(assessmentKind)
	if !known || legacyFormKey != expectedLegacyFormKey {
		return errors.New("fields.assessmentKind 与 fields.legacyFormKey 不在允许的量表契约内")
	}
	return nil
}

// APIRecord 处理记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (record GradeformRecord) APIRecord() map[string]any {
	result := make(map[string]any, len(record.Fields)+12)
	fields := make(map[string]any, len(record.Fields))
	for key, value := range record.Fields {
		result[key] = value
		fields[key] = value
	}
	result["recordId"] = record.RecordID
	result["id"] = record.RecordID
	result["projectId"] = record.ProjectID
	result["formType"] = record.FormType
	result["emgSeq"] = record.EmgSeq
	result["fields"] = fields
	result["departmentId"] = record.DepartmentID
	result["ownerUserId"] = record.OwnerUserID
	result["version"] = record.Version
	result["createTime"] = record.CreatedAt
	result["updateTime"] = record.UpdatedAt
	if record.FormType == GradeformRating {
		result["pgId"] = record.RecordID
	} else {
		result["xtpgSeq"] = record.RecordID
	}
	switch record.Fields["legacyFormKey"] {
	case "Analgesia":
		result["ztId"] = record.RecordID
	case "GCS", "GCS-YW":
		result["gcsSeq"] = record.RecordID
	case "BradenQS", "BradenQS-copy", "BradenQS-yw", "FallBed-children-jy", "NSARS":
		result["seqno"] = record.RecordID
	case "FallBed-Xh":
		result["pgSeq"] = record.RecordID
	}
	return result
}
