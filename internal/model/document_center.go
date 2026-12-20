// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：document_center.go
// 功能说明：定义文档中心相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const DocumentCenterModuleCode = "DOCUMENT_CENTER"

type DocumentTemplate struct {
	ID              int64                            `json:"id"`
	ProjectID       int64                            `json:"projectId"`
	Code            string                           `json:"code"`
	Name            string                           `json:"name"`
	Description     string                           `json:"description"`
	TemplateType    string                           `json:"templateType"`
	DepartmentID    int64                            `json:"departmentId"`
	DepartmentName  string                           `json:"departmentName"`
	SortOrder       int                              `json:"sortOrder"`
	Enabled         bool                             `json:"enabled"`
	ProtectedFields []DocumentTemplateProtectedField `json:"protectedFields"`
	Version         int64                            `json:"version"`
	Status          string                           `json:"status"`
	PaperSize       string                           `json:"paperSize"`
	Orientation     string                           `json:"orientation"`
	Margins         map[string]any                   `json:"margins"`
	HeaderHTML      string                           `json:"headerHtml"`
	FooterHTML      string                           `json:"footerHtml"`
	BodyHTML        string                           `json:"bodyHtml"`
	PrintCSS        string                           `json:"printCss"`
	Permissions     []DocumentTemplatePermission     `json:"permissions,omitempty"`
	CreatedAt       string                           `json:"createdAt"`
	UpdatedAt       string                           `json:"updatedAt"`
}

type DocumentTemplateInput struct {
	ID              int64                             `json:"id"`
	Code            string                            `json:"code"`
	Name            string                            `json:"name"`
	Description     string                            `json:"description"`
	TemplateType    *string                           `json:"templateType"`
	DepartmentID    *int64                            `json:"departmentId"`
	DepartmentName  *string                           `json:"departmentName"`
	SortOrder       *int                              `json:"sortOrder"`
	Enabled         *bool                             `json:"enabled"`
	ProtectedFields *[]DocumentTemplateProtectedField `json:"protectedFields"`
	PaperSize       string                            `json:"paperSize"`
	Orientation     string                            `json:"orientation"`
	Margins         map[string]any                    `json:"margins"`
	HeaderHTML      string                            `json:"headerHtml"`
	FooterHTML      string                            `json:"footerHtml"`
	BodyHTML        string                            `json:"bodyHtml"`
	PrintCSS        string                            `json:"printCss"`
	Version         int64                             `json:"version"`
}

// DocumentTemplateProtectedField 定义文档模板字段使用的类型约束。
type DocumentTemplateProtectedField map[string]any

type DocumentTemplateQuery struct {
	Keyword      string
	TemplateType string
	DepartmentID int64
	Status       string
	Enabled      *bool
	PageNum      int
	PageSize     int
}

type DocumentTemplatePage struct {
	Rows     []DocumentTemplate `json:"rows"`
	Total    int                `json:"total"`
	PageNum  int                `json:"pageNum"`
	PageSize int                `json:"pageSize"`
}

type DocumentTemplatePermission struct {
	RoleID         int64  `json:"roleId"`
	PermissionMask string `json:"permissionMask"`
}

type DocumentTemplatePermissionInput struct {
	Permissions []DocumentTemplatePermission `json:"permissions"`
}

type Document struct {
	ID                    int64          `json:"id"`
	ProjectID             int64          `json:"projectId"`
	TemplateID            int64          `json:"templateId"`
	TemplateVersion       int64          `json:"templateVersion"`
	Title                 string         `json:"title"`
	PatientID             int64          `json:"patientId"`
	PatientName           string         `json:"patientName"`
	VisitNo               string         `json:"visitNo"`
	ContentHTML           string         `json:"contentHtml"`
	FieldValues           map[string]any `json:"fieldValues,omitempty"`
	Status                string         `json:"status"`
	SignatureStatus       string         `json:"signatureStatus"`
	SignedBy              int64          `json:"signedBy,omitempty"`
	SignedByName          string         `json:"signedByName,omitempty"`
	SignedAt              string         `json:"signedAt,omitempty"`
	SignatureImage        string         `json:"signatureImage,omitempty"`
	SignatureImagePresent bool           `json:"signatureImagePresent"`
	Version               int64          `json:"version"`
	CreatedBy             int64          `json:"createdBy"`
	UpdatedBy             int64          `json:"updatedBy"`
	CreatedAt             string         `json:"createdAt"`
	UpdatedAt             string         `json:"updatedAt"`
}

type DocumentInput struct {
	TemplateID      int64          `json:"templateId"`
	TemplateVersion int64          `json:"templateVersion"`
	Title           string         `json:"title"`
	PatientID       int64          `json:"patientId"`
	PatientName     string         `json:"patientName"`
	VisitNo         string         `json:"visitNo"`
	ContentHTML     string         `json:"contentHtml"`
	FieldValues     map[string]any `json:"fieldValues"`
	Status          string         `json:"status"`
	Version         int64          `json:"version"`
}

type DocumentQuery struct {
	TemplateID int64
	PatientID  int64
	VisitNo    string
	Status     string
	PageNum    int
	PageSize   int
}

type DocumentPage struct {
	Rows     []Document `json:"rows"`
	Total    int        `json:"total"`
	PageNum  int        `json:"pageNum"`
	PageSize int        `json:"pageSize"`
}

type RenderJob struct {
	ID           int64  `json:"id"`
	ProjectID    int64  `json:"projectId"`
	DocumentID   int64  `json:"documentId"`
	Status       string `json:"status"`
	ErrorCode    string `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	ContentType  string `json:"contentType,omitempty"`
	FileName     string `json:"fileName,omitempty"`
	OutputSize   int64  `json:"outputSize"`
	HasOutput    bool   `json:"hasOutput"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
	CompletedAt  string `json:"completedAt,omitempty"`
}

type RenderJobQuery struct {
	PageNum  int
	PageSize int
}

type RenderJobPage struct {
	Rows     []RenderJob `json:"rows"`
	Total    int         `json:"total"`
	PageNum  int         `json:"pageNum"`
	PageSize int         `json:"pageSize"`
}
