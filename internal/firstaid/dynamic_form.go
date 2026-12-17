// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：first_aid.go
// 功能说明：定义院前急救相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package firstaid

// Deprecated: 动态表单已平台化（internal/forms，独立库 emis_forms）。
// 本文件类型保留至数据迁移完成以便回滚，勿新增引用。

import "encoding/json"

const (
	FirstAidApplicationModule = "FIRST_AID_APP"
	DynamicFormDesignModule   = "DYNAMIC_FORM_DESIGNER"
	DynamicFormRecordModule   = "DYNAMIC_FORM_RECORD"
)

type FirstAidDynamicFormDocument struct {
	ID             string          `json:"id"`
	ProjectID      int64           `json:"projectId"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Status         string          `json:"status"`
	Definition     json.RawMessage `json:"definition"`
	StorageVersion int64           `json:"storageVersion"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

type FirstAidDynamicFormRecord struct {
	ID          int64           `json:"recordId"`
	ProjectID   int64           `json:"projectId"`
	FormID      string          `json:"formId"`
	FormCode    string          `json:"formCode"`
	SubjectType string          `json:"subjectType"`
	SubjectID   string          `json:"subjectId"`
	Values      json.RawMessage `json:"values"`
	Status      string          `json:"status"`
	Version     int64           `json:"version"`
	CreatedBy   int64           `json:"createdBy"`
	UpdatedBy   int64           `json:"updatedBy"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

type FirstAidDynamicFormRecordQuery struct {
	FormCode    string
	SubjectType string
	SubjectID   string
	PageNum     int
	PageSize    int
}
