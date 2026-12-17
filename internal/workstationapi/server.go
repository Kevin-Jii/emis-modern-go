package workstationapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/dictionary"
	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
)

// Store 是 handler 直接调用的工作站域持久化面，由 workstationstore 实现。
type Store interface {
	ListDoctorMedicationSystems(ctx context.Context, projectID int64) ([]model.DoctorOrderOption, error)
	ListDoctorOrderCatalogItems(ctx context.Context, projectID int64, query model.DoctorOrderCatalogQuery) (model.DoctorOrderCatalogPage, error)
	GetDoctorOrderCatalogItem(ctx context.Context, projectID int64, kind, itemCode string) (model.DoctorOrderCatalogItem, error)
	ListDoctorParentOrders(ctx context.Context, projectID, emgSeq int64, user model.User, condition string) ([]model.DoctorParentOrder, error)
}

// PatientStore 是患者列表/详情查询面，由 patientstore 实现
// （患者域搬迁后自 legacy 接口收窄）。
type PatientStore interface {
	ListPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error)
	GetPatientByEmgSeq(ctx context.Context, projectID, emgSeq int64, user model.User) (model.Patient, error)
}

// DictionaryService 是医嘱录入选项依赖的字典查询面。
type DictionaryService interface {
	List(ctx context.Context, projectID int64, rawTypeCodes string) (dictionary.Result, error)
}

// Server 是护士/医生工作站域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// currentUser/audit 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	service              *nurseworkstation.Service
	infusionLabelService *infusionlabel.Service
	dictionaryService    DictionaryService
	store                Store
	patientStore         PatientStore
	currentUser          func(*http.Request) (model.User, bool)
	audit                func(*http.Request, model.User, string, string, string)
}

// New 构造工作站 API 服务；currentUser/audit 为 nil 时使用安全默认。
func New(service *nurseworkstation.Service, infusionLabelService *infusionlabel.Service, dictionaryService DictionaryService, store Store, patientStore PatientStore, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{
		service: service, infusionLabelService: infusionLabelService,
		dictionaryService: dictionaryService, store: store, patientStore: patientStore,
		currentUser: currentUser, audit: audit,
	}
}

// RegisterProjectRoutes 注册项目级工作站路由（原 router.go 内联
// nurse-workstation 9 条 + doctor-workstation 9 条，挂在
// /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	project.Get("/nurse-workstation/status", http.HandlerFunc(s.apiProjectNurseWorkstationStatus))
	project.Get("/nurse-workstation/patients", s.apiProjectNurseWorkstationPatients)
	project.Get("/nurse-workstation/statistics/departments", s.apiProjectNurseWorkstationDepartmentStatistics)
	project.Get("/nurse-workstation/infusion-labels", s.apiProjectInfusionLabels)
	project.Patch("/nurse-workstation/infusion-labels/{prescriptionNo}/sort", s.apiProjectInfusionLabelSort)
	project.Post("/nurse-workstation/infusion-labels/print-jobs", s.apiProjectInfusionLabelPrintJobs)
	project.Handle("/nurse-workstation/records/{resource}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
	project.Handle("/nurse-workstation/records/{resource}/{recordId}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
	project.Handle("/nurse-workstation/records/{resource}/{recordId}/{action}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
	project.Get("/doctor-workstation/status", http.HandlerFunc(s.apiProjectDoctorWorkstationStatus))
	project.Get("/doctor-workstation/patients", s.apiProjectDoctorWorkstationPatients)
	project.Get("/doctor-workstation/order-entry/patient", s.apiProjectDoctorOrderEntryPatient)
	project.Get("/doctor-workstation/order-entry/options", s.apiProjectDoctorOrderEntryOptions)
	project.Get("/doctor-workstation/order-entry/items", s.apiProjectDoctorOrderEntryItems)
	project.Get("/doctor-workstation/order-entry/parent-orders", s.apiProjectDoctorParentOrders)
	project.Handle("/doctor-workstation/{resource}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
	project.Handle("/doctor-workstation/{resource}/{recordId}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
	project.Handle("/doctor-workstation/{resource}/{recordId}/{action}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
}
