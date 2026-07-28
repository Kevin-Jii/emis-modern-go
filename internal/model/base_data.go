// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：base_data.go
// 功能说明：定义基础数据相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

// BaseDataField 定义基础数据字段使用的数据结构。
type BaseDataField struct {
	Code               string `json:"attributeField"`
	Name               string `json:"attributeName"`
	DataType           string `json:"dataType"`
	Required           bool   `json:"required"`
	Writable           bool   `json:"writable"`
	ListVisible        bool   `json:"listVisible"`
	ListConditionType  string `json:"listConditionType,omitempty"`
	ListDictionaryCode string `json:"listDictionaryCode,omitempty"`
	DisplayOrder       int    `json:"displayOrder"`
}

type BaseDataModel struct {
	ID                 int64           `json:"id"`
	ProjectID          int64           `json:"projectId"`
	Code               string          `json:"modelCode"`
	Name               string          `json:"modelName"`
	ApprovalMode       string          `json:"approvalMode"`
	ApprovalDependency string          `json:"approvalDependency,omitempty"`
	Fields             []BaseDataField `json:"fields,omitempty"`
}

type BaseDataListCondition struct {
	AttributeField     string `json:"attributeField"`
	AttributeName      string `json:"attributeName"`
	ListConditionType  string `json:"listConditionType"`
	ListDictionaryCode string `json:"listDictionaryCode,omitempty"`
}

type BaseDataRecord struct {
	ID            int64
	ProjectID     int64
	ModelID       int64
	DepartmentID  int64
	OwnerUserID   int64
	Values        map[string]any
	ApprovalState *string
	Version       int64
	CreatedAt     string
	UpdatedAt     string
}

type BaseDataListQuery struct {
	Conditions map[string]string
	IsNeedPage bool
	PageNum    int
	PageSize   int
}

type BaseDataPage struct {
	Rows  []map[string]any
	Total int64
}

type BaseDataAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}
