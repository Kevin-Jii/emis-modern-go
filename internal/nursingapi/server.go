package nursingapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/documentapi"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的护理管理域持久化面，由 nursingstore 实现。
type Store interface {
	GetNursingAdmissionAssessment(ctx context.Context, projectID int64, user model.User, emgSeq int64) (map[string]any, error)
	CreateNursingAdmissionAssessment(ctx context.Context, projectID int64, user model.User, input model.NursingAdmissionAssessmentInput, event model.NursingManagementAuditEvent) (map[string]any, error)
	CreateNursingManagementRecord(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, input model.NursingManagementRecordInput, event model.NursingManagementAuditEvent) (map[string]any, error)
	UpdateNursingManagementRecord(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, recordID int64, input model.NursingManagementRecordInput, event model.NursingManagementAuditEvent) (map[string]any, error)
	ListNursingManagementRecords(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, query model.NursingManagementQuery) (model.NursingManagementPage, error)
	DeleteNursingManagementRecord(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, recordID int64, event model.NursingManagementAuditEvent) error
	GetNursingManagementRecordForPrint(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, recordID, emgSeq int64) (model.NursingPrintRecord, error)
}

// PrintStore 是护理文书统一打印依赖的文书平台持久化面，由
// documentstore 实现（与文书中心同一实例、同一套模板/文档/渲染任务）。
type PrintStore interface {
	documentapi.RenderStore
	EnsureDocumentTemplate(ctx context.Context, projectID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, bool, error)
	CreateDocument(ctx context.Context, projectID, userID int64, userName string, input model.DocumentInput) (model.Document, error)
	GetDocument(ctx context.Context, projectID, documentID int64) (model.Document, error)
	GetDocumentTemplate(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error)
	ReadRenderJobOutput(ctx context.Context, projectID, jobID int64) (model.RenderJob, []byte, error)
}

// Server 是护理管理域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、审计在 store 事务内落库、无旧版兼容入口，
// handler 直连 store；currentUser 由装配方注入，签名与原 httpapi.Server
// 方法一致。护理打印走文书平台管线（printStore + adapters.Print）。
type Server struct {
	store       Store
	printStore  PrintStore
	adapters    integration.Adapters
	currentUser func(*http.Request) (model.User, bool)
}

// New 构造护理管理 API 服务；currentUser 为 nil 时使用安全默认。
// store/printStore 为 nil 时对应 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, printStore PrintStore, adapters integration.Adapters, currentUser func(*http.Request) (model.User, bool)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, printStore: printStore, adapters: adapters, currentUser: currentUser}
}

// RegisterProjectRoutes 注册项目级护理管理路由（原
// registerNursingManagementRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerNursingManagementRoutes(project)
	s.registerNursingPrintRoutes(project)
}
