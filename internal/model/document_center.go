package model

const DocumentCenterModuleCode = "DOCUMENT_CENTER"

type DocumentTemplate struct {
	ID          int64                        `json:"id"`
	ProjectID   int64                        `json:"projectId"`
	Code        string                       `json:"code"`
	Name        string                       `json:"name"`
	Description string                       `json:"description"`
	Version     int64                        `json:"version"`
	Status      string                       `json:"status"`
	PaperSize   string                       `json:"paperSize"`
	Orientation string                       `json:"orientation"`
	Margins     map[string]any               `json:"margins"`
	HeaderHTML  string                       `json:"headerHtml"`
	FooterHTML  string                       `json:"footerHtml"`
	BodyHTML    string                       `json:"bodyHtml"`
	PrintCSS    string                       `json:"printCss"`
	Permissions []DocumentTemplatePermission `json:"permissions,omitempty"`
	CreatedAt   string                       `json:"createdAt"`
	UpdatedAt   string                       `json:"updatedAt"`
}

type DocumentTemplateInput struct {
	ID          int64          `json:"id"`
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	PaperSize   string         `json:"paperSize"`
	Orientation string         `json:"orientation"`
	Margins     map[string]any `json:"margins"`
	HeaderHTML  string         `json:"headerHtml"`
	FooterHTML  string         `json:"footerHtml"`
	BodyHTML    string         `json:"bodyHtml"`
	PrintCSS    string         `json:"printCss"`
	Version     int64          `json:"version"`
}

type DocumentTemplatePermission struct {
	RoleID         int64  `json:"roleId"`
	PermissionMask string `json:"permissionMask"`
}

type DocumentTemplatePermissionInput struct {
	Permissions []DocumentTemplatePermission `json:"permissions"`
}

type Document struct {
	ID              int64  `json:"id"`
	ProjectID       int64  `json:"projectId"`
	TemplateID      int64  `json:"templateId"`
	TemplateVersion int64  `json:"templateVersion"`
	Title           string `json:"title"`
	PatientID       int64  `json:"patientId"`
	PatientName     string `json:"patientName"`
	VisitNo         string `json:"visitNo"`
	ContentHTML     string `json:"contentHtml"`
	Status          string `json:"status"`
	Version         int64  `json:"version"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

type DocumentInput struct {
	TemplateID      int64  `json:"templateId"`
	TemplateVersion int64  `json:"templateVersion"`
	Title           string `json:"title"`
	PatientID       int64  `json:"patientId"`
	PatientName     string `json:"patientName"`
	VisitNo         string `json:"visitNo"`
	ContentHTML     string `json:"contentHtml"`
	Status          string `json:"status"`
	Version         int64  `json:"version"`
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
