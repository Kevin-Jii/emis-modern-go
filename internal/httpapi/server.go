// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：server.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/frontend"
	"emis-unified-go/internal/applicationapi"
	"emis-unified-go/internal/applicationstore"
	"emis-unified-go/internal/basedataapi"
	"emis-unified-go/internal/basedatastore"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/coordinationapi"
	"emis-unified-go/internal/coordinationstore"
	"emis-unified-go/internal/dictionary"
	"emis-unified-go/internal/documentapi"
	"emis-unified-go/internal/documentstore"
	"emis-unified-go/internal/equipment"
	"emis-unified-go/internal/equipmentapi"
	"emis-unified-go/internal/equipmentstore"
	"emis-unified-go/internal/firstaid"
	"emis-unified-go/internal/firstaidapi"
	"emis-unified-go/internal/firstaidstore"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/formsapi"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/notificationapi"
	"emis-unified-go/internal/notificationstore"
	"emis-unified-go/internal/nurseworkstation"
	"emis-unified-go/internal/nursingapi"
	"emis-unified-go/internal/nursingstore"
	"emis-unified-go/internal/patientapi"
	"emis-unified-go/internal/patientstore"
	"emis-unified-go/internal/personnelapi"
	"emis-unified-go/internal/personnelstore"
	"emis-unified-go/internal/platformauth"
	"emis-unified-go/internal/platformfiles"
	"emis-unified-go/internal/qualityapi"
	"emis-unified-go/internal/qualitystore"
	"emis-unified-go/internal/registration"
	"emis-unified-go/internal/registrationapi"
	"emis-unified-go/internal/registrationstore"
	"emis-unified-go/internal/roomapi"
	"emis-unified-go/internal/roomstore"
	"emis-unified-go/internal/store"
	"emis-unified-go/internal/thirdpartyapi"
	"emis-unified-go/internal/timelineapi"
	"emis-unified-go/internal/timelinestore"
	"emis-unified-go/internal/triage"
	"emis-unified-go/internal/triageapi"
	"emis-unified-go/internal/triagestore"
	"emis-unified-go/internal/userdirectory"
	"emis-unified-go/internal/workstationapi"
	"emis-unified-go/internal/workstationstore"
	"net/http"
	"strings"
	"time"

	"github.com/swaggest/swgui/v5emb"
	"go.uber.org/zap"
)

type Server struct {
	config                     config.Config
	store                      *store.Store
	knowledgeDictionaryAPI     knowledgeDictionaryStore
	knowledgeBaseManagementAPI knowledgeBaseManagementStore
	logger                     *zap.Logger
	swagger                    http.Handler
	adapters                   integration.Adapters
	dictionaryService          *dictionary.Service
	userDirectoryService       *userdirectory.Service
	registrationAPI            *registrationapi.Server
	patientAPI                 *patientapi.Server
	patientStore               patientapi.Store
	workstationAPI             *workstationapi.Server
	triageAPI                  *triageapi.Server
	coordinationAPI            *coordinationapi.Server
	equipmentAPI               *equipmentapi.Server
	firstAidAPI                *firstaidapi.Server
	formsAPI                   *formsapi.Server
	documentAPI                *documentapi.Server
	personnelAPI               *personnelapi.Server
	nursingAPI                 *nursingapi.Server
	roomAPI                    *roomapi.Server
	timelineAPI                *timelineapi.Server
	qualityAPI                 *qualityapi.Server
	thirdPartyAPI              *thirdpartyapi.Server
	baseDataAPI                *basedataapi.Server
	platformFileService        *platformfiles.Service
	notificationAPI            *notificationapi.Server
	applicationAPI             *applicationapi.Server
	tokenManager               *platformauth.Manager
	identityVerifier           identity.Verifier
	profile                    Profile
}

// now 定义相关使用的固定值或共享状态。
var now = time.Now

// New 使用默认禁用外部适配器和无输出日志器创建 HTTP 服务，适合未显式注入集成能力的调用方。
func New(cfg config.Config, dataStore *store.Store) http.Handler {
	return NewWithAdapters(cfg, dataStore, integration.NewDisabledAdapters())
}

// NewWithAdapters 创建适配器，并保持调用方约定的输入、输出和错误边界。
func NewWithAdapters(cfg config.Config, dataStore *store.Store, adapters integration.Adapters) http.Handler {
	return NewWithAdaptersAndLogger(cfg, dataStore, adapters, zap.NewNop())
}

// NewWithAdaptersAndLogger 创建适配器，并保持调用方约定的输入、输出和错误边界。
func NewWithAdaptersAndLogger(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger) http.Handler {
	return newHandler(cfg, dataStore, adapters, logger, ProfileUnified, nil, nil)
}

// NewWithAdaptersAndLoggerAndForms 同 NewWithAdaptersAndLogger，另注入
// 平台动态表单服务（独立库 emis_forms，formsService 为 nil 时动态
// 表单接口返回 500，平台其余功能不受影响）。
func NewWithAdaptersAndLoggerAndForms(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger, formsService *forms.Service) http.Handler {
	return newHandler(cfg, dataStore, adapters, logger, ProfileUnified, nil, formsService)
}

// NewWithProfile creates one independently deployable service surface. A
// business profile normally receives a remote platform identity verifier.
func NewWithProfile(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger, profile Profile, verifier identity.Verifier) http.Handler {
	return newHandler(cfg, dataStore, adapters, logger, profile, verifier, nil)
}

// NewWithProfileAndForms 同 NewWithProfile，另注入平台动态表单服务
// （platform profile 直服动态表单路由，见 formsapi）。
func NewWithProfileAndForms(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger, profile Profile, verifier identity.Verifier, formsService *forms.Service) http.Handler {
	return newHandler(cfg, dataStore, adapters, logger, profile, verifier, formsService)
}

func newHandler(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger, profile Profile, verifier identity.Verifier, formsService *forms.Service) http.Handler {
	adapters = normalizedAdapters(adapters)
	if logger == nil {
		logger = zap.NewNop()
	}
	tokenManager, tokenManagerErr := platformauth.NewManager(platformauth.Options{
		Issuer: cfg.Auth.Issuer, Audience: cfg.Auth.Audience, KeyID: cfg.Auth.SigningKeyID,
		PrivateKeyMaterial: cfg.Auth.SigningPrivateKey,
	})
	if tokenManagerErr != nil {
		logger.Error("load configured auth signing key", zap.Error(tokenManagerErr))
		tokenManager, _ = platformauth.NewManager(platformauth.Options{
			Issuer: cfg.Auth.Issuer, Audience: cfg.Auth.Audience, KeyID: cfg.Auth.SigningKeyID,
		})
	}
	profile = normalizeProfile(profile)
	if tokenManager.Ephemeral() && (profile == ProfileUnified || profile == ProfilePlatform) {
		logger.Warn("using ephemeral auth signing key; configure EMIS_AUTH_SIGNING_PRIVATE_KEY before production")
	}
	if verifier == nil {
		verifier = identity.NewLocalVerifier(tokenManager, dataStore)
	}
	var platformFileService *platformfiles.Service
	if dataStore != nil && (profile == ProfileUnified || profile == ProfilePlatform) {
		objects, objectErr := platformfiles.NewLocalObjectStore(cfg.Files.StorageDir)
		if objectErr != nil {
			logger.Error("initialize platform file storage", zap.Error(objectErr))
		} else {
			platformFileService = platformfiles.NewService(
				dataStore, objects, cfg.Files.MaxUploadBytes,
				time.Duration(cfg.Files.UploadTTLMinutes)*time.Minute,
			)
		}
	}
	server := &Server{
		config:               cfg,
		store:                dataStore,
		logger:               logger,
		swagger:              v5emb.New("EMIS Unified Identity Platform API", "/docs/openapi.yaml", "/swagger/"),
		adapters:             adapters,
		dictionaryService:    dictionary.NewService(dataStore),
		userDirectoryService: userdirectory.NewService(dataStore),
		platformFileService:  platformFileService,
		tokenManager:         tokenManager,
		identityVerifier:     verifier,
		profile:              profile,
	}
	server.equipmentAPI = equipmentapi.New(
		equipment.NewService(equipmentstore.New(dataStore.DB()), adapters.MPI, equipment.ExternalPolicy{
			Timeout:    time.Duration(cfg.Integrations.MPI.TimeoutSeconds) * time.Second,
			MaxRetries: cfg.Integrations.MPI.RetryMax,
		}),
		server.currentUser, server.audit,
	)
	triageStore := triagestore.New(dataStore.DB())
	var coordinationStore coordinationapi.Store
	var coordinationRepository triage.CoordinationRepository
	if dataStore != nil {
		concreteCoordinationStore := coordinationstore.New(dataStore.DB(), triageStore)
		coordinationStore = concreteCoordinationStore
		coordinationRepository = concreteCoordinationStore
	}
	server.coordinationAPI = coordinationapi.New(
		coordinationStore,
		triage.NewCoordinationService(coordinationRepository),
		server.currentUser,
	)
	registrationStore := registrationstore.New(dataStore.DB())
	workstationStore := workstationstore.New(dataStore.DB())
	patientStore := patientstore.New(dataStore.DB(), registrationStore, workstationStore)
	if dataStore != nil {
		server.patientStore = patientStore
	}
	server.triageAPI = triageapi.New(
		triage.NewService(triageStore),
		triage.NewMassCasualtyService(triageStore),
		triage.NewMassCasualtyMemberService(triageStore, adapters.MPI, adapters.HIS, triage.MassCasualtyExternalPolicy{
			MPITimeout:    time.Duration(cfg.Integrations.MPI.TimeoutSeconds) * time.Second,
			HISTimeout:    time.Duration(cfg.Integrations.HIS.TimeoutSeconds) * time.Second,
			MPIMaxRetries: cfg.Integrations.MPI.RetryMax,
		}),
		triageStore, patientStore, registrationStore,
		server.currentUser, server.audit,
	)
	server.registrationAPI = registrationapi.New(
		registration.NewService(registrationStore),
		registrationStore,
		server.currentUser, server.audit,
	)
	nurseWorkstationService := nurseworkstation.NewService(workstationStore)
	server.workstationAPI = workstationapi.New(
		nurseWorkstationService,
		infusionlabel.NewService(workstationStore, adapters.HIS, adapters.Print, infusionlabel.ExternalPolicy{
			HISTimeout:    time.Duration(cfg.Integrations.HIS.TimeoutSeconds) * time.Second,
			PrintTimeout:  time.Duration(cfg.Integrations.Print.TimeoutSeconds) * time.Second,
			HISMaxRetries: cfg.Integrations.HIS.RetryMax,
		}),
		server.dictionaryService, workstationStore, patientStore,
		server.currentUser, server.audit,
	)
	server.patientAPI = patientapi.New(
		server.patientStore, registrationStore, nurseWorkstationService, dataStore,
		server.currentUser, server.currentUserFromToken, server.audit,
	)
	server.firstAidAPI = firstaidapi.New(
		firstaid.NewService(firstaidstore.New(dataStore.DB())),
		server.currentUser, server.audit,
	)
	server.formsAPI = formsapi.New(formsService, server.currentUser, server.audit)
	var documentStore documentapi.Store
	if dataStore != nil {
		documentStore = documentstore.New(dataStore.DB())
	}
	server.documentAPI = documentapi.New(
		documentStore, adapters,
		server.currentUser, server.audit,
	)
	var personnelStore personnelapi.Store
	if dataStore != nil {
		personnelStore = personnelstore.New(dataStore.DB())
	}
	server.personnelAPI = personnelapi.New(
		personnelStore,
		server.currentUser,
	)
	var nursingStore nursingapi.Store
	if dataStore != nil {
		nursingStore = nursingstore.New(dataStore.DB(), workstationStore)
	}
	server.nursingAPI = nursingapi.New(
		nursingStore,
		server.currentUser,
	)
	var roomStore roomapi.Store
	if dataStore != nil {
		roomStore = roomstore.New(dataStore.DB())
	}
	server.roomAPI = roomapi.New(
		roomStore, server.patientStore,
		server.currentUser, logger,
	)
	var timelineStore timelineapi.Store
	if dataStore != nil {
		timelineStore = timelinestore.New(dataStore.DB())
	}
	server.timelineAPI = timelineapi.New(
		timelineStore,
		server.currentUser, logger,
	)
	var qualityStore qualityapi.Store
	if dataStore != nil {
		qualityStore = qualitystore.New(dataStore.DB())
	}
	server.qualityAPI = qualityapi.New(
		qualityStore,
		server.currentUser, logger,
	)
	server.thirdPartyAPI = thirdpartyapi.New(
		adapters.ThirdParty,
		server.currentUserFromToken, logger,
	)
	var baseDataStore basedataapi.Store
	if dataStore != nil {
		baseDataStore = basedatastore.New(dataStore.DB())
	}
	server.baseDataAPI = basedataapi.New(
		baseDataStore,
		server.currentUser,
	)
	var notificationStore notificationapi.Store
	if dataStore != nil {
		notificationStore = notificationstore.New(dataStore.DB())
	}
	server.notificationAPI = notificationapi.New(
		notificationStore,
		server.currentUser,
	)
	var applicationStore applicationapi.Store
	if dataStore != nil {
		applicationStore = applicationstore.New(dataStore.DB())
	}
	server.applicationAPI = applicationapi.New(
		applicationStore,
		server.currentUser, server.audit, logger,
	)
	return server.routes()
}

// zapLogger 返回服务级日志器；服务或日志器为空时返回无输出实现，避免错误路径再次触发空指针。
func (s *Server) zapLogger() *zap.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return zap.NewNop()
}

// requestLogger 优先使用请求上下文中的派生日志器，其次附加请求标识，最后回退到服务级日志器。
func (s *Server) requestLogger(r *http.Request) *zap.Logger {
	if r != nil {
		if logger, ok := logging.FromContext(r.Context()); ok {
			return logger
		}
		if requestID := logging.RequestID(r.Context()); requestID != "" {
			return s.zapLogger().With(zap.String("request_id", requestID))
		}
	}
	return s.zapLogger()
}

// ServeHTTP 作为旧版兼容请求入口，先处理跨域与异常恢复，再按方法和路径分派页面、静态资源及遗留接口。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.writeCORS(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			s.requestLogger(r).Error("panic handling HTTP request",
				zap.Any("panic", recovered),
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Stack("stack"),
			)
			s.writeMessage(w, 500, "服务器内部错误")
		}
	}()
	if r.Method == http.MethodPost {
		if projectID, menuID, action, ok := uiProjectMenuActionPath(r.URL.Path); ok {
			s.pageProjectMenuAction(w, r, projectID, menuID, action)
			return
		}
		if resource, action, id, ok := uiResourceActionPath(r.URL.Path); ok {
			s.pageResourceAction(w, r, resource, action, id)
			return
		}
	}

	switch {
	// 兼容路由分支：匹配 r.URL.Path == "/swagger" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/swagger":
		http.Redirect(w, r, "/swagger/", http.StatusTemporaryRedirect)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/swagger/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/swagger/"):
		s.swagger.ServeHTTP(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/docs/openapi.yaml" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/docs/openapi.yaml":
		s.openAPIDocument(w, r)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/static/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/static/"):
		http.FileServer(http.FS(frontend.Assets)).ServeHTTP(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/" || r.URL.Path == "/dashboard" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/" || r.URL.Path == "/dashboard":
		s.pageDashboard(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/dashboard/menus" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/dashboard/menus":
		s.pagePortalMenus(w, r)
	// 兼容路由分支：匹配 r.Method == http.MethodGet && isRegistrationPagePath(r.URL.Path) 后交由对应处理函数，未命中时继续检查后续分支。
	case r.Method == http.MethodGet && isRegistrationPagePath(r.URL.Path):
		s.pageRegistration(w, r, registrationPageResource(r.URL.Path))
	// 兼容路由分支：匹配 r.URL.Path == "/project-menus" && r.Method == http.MethodGet 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/project-menus" && r.Method == http.MethodGet:
		s.pageProjectMenus(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/portal/menus" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/portal/menus":
		s.apiPortalMenus(w, r)
	// 兼容路由分支：匹配 r.Method == http.MethodGet && uiResourcePath(r.URL.Path) != "" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.Method == http.MethodGet && uiResourcePath(r.URL.Path) != "":
		s.pageResource(w, r, uiResourcePath(r.URL.Path))
	// 兼容路由分支：匹配 r.URL.Path == "/login" && r.Method == http.MethodGet 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/login" && r.Method == http.MethodGet:
		s.pageLogin(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/login" && r.Method == http.MethodPost 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/login" && r.Method == http.MethodPost:
		s.pageLoginPost(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/logout" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/logout":
		s.pageLogout(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/healthz" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/healthz":
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "status": "ok", "service": "emis-auth-platform"})
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/auth/login" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/auth/login":
		s.apiLogin(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/auth/me" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/auth/me":
		s.apiMe(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/auth/profile" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/auth/profile":
		s.apiAccountProfile(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/auth/password" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/auth/password":
		s.apiAccountPassword(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/auth/logout" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/auth/logout":
		s.apiLogout(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/api/v1/projects" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/api/v1/projects":
		s.apiProjects(w, r)
	// 兼容路由分支：匹配 isProjectPatientPath(r.URL.Path) 后交由对应处理函数，未命中时继续检查后续分支。
	case patientapi.IsProjectPatientPath(r.URL.Path):
		s.patientAPI.ApiProjectPatients(w, r)
	// 兼容路由分支：匹配 isProjectRegistrationPath(r.URL.Path) 后交由对应处理函数，未命中时继续检查后续分支。
	case registrationapi.IsProjectRegistrationPath(r.URL.Path):
		s.registrationAPI.ApiProjectRegistrations(w, r)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/api/v1/projects/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/api/v1/projects/"):
		s.apiProjectDetail(w, r)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/api/v1/admin/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/api/v1/admin/"):
		s.apiAdmin(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/code" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/code":
		s.code(w)
	// 兼容路由分支：匹配 r.URL.Path == "/auth/login" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/auth/login":
		s.ruoyiLogin(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/auth/refresh" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/auth/refresh":
		s.refresh(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/auth/logout" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/auth/logout":
		s.logout(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/system/user/getInfo" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/system/user/getInfo":
		s.ruoyiUserInfo(w, r)
	// 兼容路由分支：匹配 r.URL.Path == "/system/menu/getRouters" 后交由对应处理函数，未命中时继续检查后续分支。
	case r.URL.Path == "/system/menu/getRouters":
		s.ruoyiRouters(w, r)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/cdr/emis/") || strings.HasPrefix(r.URL.Path, "/cdr/firstaid/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/cdr/emis/") || strings.HasPrefix(r.URL.Path, "/cdr/firstaid/"):
		s.legacyEMIS(w, r)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/emis/") || strings.HasPrefix(r.URL.Path, "/firstaid/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/emis/") || strings.HasPrefix(r.URL.Path, "/firstaid/"):
		s.legacyEMIS(w, r)
	// 兼容路由分支：匹配 strings.HasPrefix(r.URL.Path, "/auth/auth2/") || strings.HasPrefix(r.URL.Path, "/auth/oauth/") 后交由对应处理函数，未命中时继续检查后续分支。
	case strings.HasPrefix(r.URL.Path, "/auth/auth2/") || strings.HasPrefix(r.URL.Path, "/auth/oauth/"):
		s.legacyEMIS(w, r)
	// 兼容路由分支：匹配 其他条件 后交由对应处理函数，未命中时继续检查后续分支。
	default:
		s.writeMessage(w, 404, "接口不存在")
	}
}
