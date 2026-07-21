package model

// BaseDataField is one metadata-approved field in a dynamic data model.
// Field codes are data keys only; they are never used as SQL identifiers.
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
