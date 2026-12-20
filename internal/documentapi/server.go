package documentapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的文档中心/评分表域持久化面，由 documentstore 实现。
type Store interface {
	ListDocumentTemplates(ctx context.Context, projectID int64) ([]model.DocumentTemplate, error)
	ListDocumentTemplatesPage(ctx context.Context, projectID int64, query model.DocumentTemplateQuery) (model.DocumentTemplatePage, error)
	GetDocumentTemplate(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error)
	CreateDocumentTemplate(ctx context.Context, projectID, userID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, error)
	UpdateDocumentTemplate(ctx context.Context, projectID, userID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, error)
	PublishDocumentTemplate(ctx context.Context, projectID, templateID, userID int64) (model.DocumentTemplate, error)
	ReplaceDocumentTemplatePermissions(ctx context.Context, projectID, templateID int64, permissions []model.DocumentTemplatePermission) ([]model.DocumentTemplatePermission, error)
	ListDocuments(ctx context.Context, projectID int64, query model.DocumentQuery) (model.DocumentPage, error)
	GetDocument(ctx context.Context, projectID, documentID int64) (model.Document, error)
	CreateDocument(ctx context.Context, projectID, userID int64, userName string, input model.DocumentInput) (model.Document, error)
	UpdateDocument(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentInput) (model.Document, error)
	GetDocumentTemplateForRender(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error)
	GetDocumentTemplateByCode(ctx context.Context, projectID int64, code string) (model.DocumentTemplate, error)
	SaveDocumentDraft(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentDraftInput) (model.Document, error)
	ReviseDocument(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentReviseInput) (model.Document, error)
	SignDocument(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentSignInput) (model.Document, error)
	ListDocumentVersions(ctx context.Context, projectID, documentID int64) ([]model.DocumentVersionSnapshot, error)
	GetDocumentVersion(ctx context.Context, projectID, documentID, version int64) (model.DocumentVersionSnapshot, error)
	CreateRenderJob(ctx context.Context, projectID int64, document model.Document, userID int64, input model.DocumentRenderInput, contentHash string) (model.RenderJob, error)
	CompleteRenderJob(ctx context.Context, projectID, jobID int64, rendered integration.RenderedDocument) error
	FailRenderJob(ctx context.Context, projectID, jobID int64, errorCode, message string) error
	ListRenderJobs(ctx context.Context, projectID int64, query model.RenderJobQuery) (model.RenderJobPage, error)
	GetRenderJob(ctx context.Context, projectID, jobID int64) (model.RenderJob, error)
	ReadRenderJobOutput(ctx context.Context, projectID, jobID int64) (model.RenderJob, []byte, error)
	ListGradeforms(ctx context.Context, projectID int64, user model.User, query model.GradeformQuery) (model.GradeformPage, error)
	GetGradeform(ctx context.Context, projectID int64, formType string, recordID int64, user model.User) (model.GradeformRecord, error)
	CreateGradeformAudited(ctx context.Context, projectID int64, formType string, user model.User, input model.GradeformInput, event model.GradeformAuditEvent) (model.GradeformRecord, error)
	UpdateGradeformAudited(ctx context.Context, projectID int64, formType string, recordID int64, user model.User, input model.GradeformInput, event model.GradeformAuditEvent) (model.GradeformRecord, error)
	DeleteGradeformAudited(ctx context.Context, projectID int64, formType string, recordID, version int64, user model.User, event model.GradeformAuditEvent) error
}

// Server 是文档中心/评分表域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层，handler 直连 store 与打印适配器；
// currentUser/audit 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	store       Store
	adapters    integration.Adapters
	currentUser func(*http.Request) (model.User, bool)
	audit       func(*http.Request, model.User, string, string, string)
}

// New 构造文档 API 服务；currentUser/audit 为 nil 时使用安全默认。
// store 为 nil 时 handler 按原语义返回 STORAGE_UNAVAILABLE。
func New(store Store, adapters integration.Adapters, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{store: store, adapters: adapters, currentUser: currentUser, audit: audit}
}

// RegisterProjectRoutes 注册项目级文档中心/评分表路由（原
// registerGradeformsRoutes 2 条 + router.go 内联 document-center 10 条，
// 挂在 /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerGradeformsRoutes(project)
	project.Handle("/document-center/templates", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/templates/{templateId}", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/templates/{templateId}/publish", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/templates/{templateId}/permissions", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}/render", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/render-jobs", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/render-jobs/{jobId}", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/render-jobs/{jobId}/file", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/editor/bootstrap", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}/draft", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}/sign", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}/revise", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}/versions", http.HandlerFunc(s.apiProjectDocumentCenter))
	project.Handle("/document-center/documents/{documentId}/versions/{version}", http.HandlerFunc(s.apiProjectDocumentCenter))
}
