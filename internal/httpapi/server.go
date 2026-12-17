// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：server.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/swaggest/swgui/v5emb"
	"go.uber.org/zap"

	"emis-unified-go/docs"
	"emis-unified-go/frontend"
	"emis-unified-go/internal/applicationapi"
	"emis-unified-go/internal/applicationstore"
	"emis-unified-go/internal/authz"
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
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/model"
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
	return newHandler(cfg, dataStore, adapters, logger, ProfileUnified, nil)
}

// NewWithProfile creates one independently deployable service surface. A
// business profile normally receives a remote platform identity verifier.
func NewWithProfile(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger, profile Profile, verifier identity.Verifier) http.Handler {
	return newHandler(cfg, dataStore, adapters, logger, profile, verifier)
}

func newHandler(cfg config.Config, dataStore *store.Store, adapters integration.Adapters, logger *zap.Logger, profile Profile, verifier identity.Verifier) http.Handler {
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

// openAPIDocument 打开文档，并保持调用方约定的输入、输出和错误边界。
func (s *Server) openAPIDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet {
		_, _ = w.Write(docs.OpenAPI)
	}
}

// apiLogin 处理登录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiLogin(w http.ResponseWriter, r *http.Request) {
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, 400, "请求参数格式错误")
		return
	}
	user, token, err := s.authenticate(r.Context(), payload)
	if err != nil {
		s.writeMessage(w, 401, "账号、工号或密码错误")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"accessToken": token.Value, "tokenType": "Bearer", "expiresIn": int(time.Until(token.ExpiresAt).Seconds()), "user": publicUser(user),
	}})
}

// apiMe 返回当前登录用户的公开资料、角色、系统权限和项目权限信息。
func (s *Server) apiMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": publicUser(user)})
}

// apiLogout 吊销当前访问令牌并返回统一退出响应。
func (s *Server) apiLogout(w http.ResponseWriter, r *http.Request) {
	if token := bearerToken(r); token != "" {
		_ = s.revokeAccessToken(r.Context(), token)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

// apiProjects 查询当前用户可访问的已绑定项目目录。
func (s *Server) apiProjects(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	if r.Method != http.MethodGet && !s.requirePermission(w, r, user, "projects", actionForMethod(r.Method)) {
		return
	}
	if r.Method == http.MethodPost {
		payload, err := parsePayload(r)
		if err != nil {
			s.writeMessage(w, 400, "请求参数格式错误")
			return
		}
		project, err := s.store.CreateProject(r.Context(), projectFromPayload(payload))
		if err != nil {
			s.writeMessage(w, 500, "创建项目失败")
			return
		}
		s.ensureProjectKnowledgeDictionaries(r.Context(), project.ID)
		s.audit(r, user, "projects", "create", "创建项目")
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": project})
		return
	}
	if r.Method != http.MethodGet {
		s.writeMessage(w, 405, "请求方法不允许")
		return
	}
	projects, err := s.store.ListProjects(r.Context())
	if err != nil {
		s.writeMessage(w, 500, "查询项目失败")
		return
	}
	if !resourcePermissionAllowedForProject(user, "projects", "read", 0) {
		projects = accessibleProjects(user, projects)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": projects})
}

// apiProjectDetail 处理详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDetail(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/projects/"), "/"), "/")
	if len(parts) == 2 && parts[1] == "session" {
		if r.Method != http.MethodGet {
			s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
			return
		}
		projectID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || projectID <= 0 {
			s.writeMessage(w, 400, "项目 ID 无效")
			return
		}
		project, err := s.store.BoundProjectByID(r.Context(), projectID)
		if err != nil {
			s.writeMessage(w, 404, "项目未绑定到启用院区")
			return
		}
		if !userCanAccessProject(user, projectID) {
			s.writeMessage(w, http.StatusForbidden, "没有该项目的访问权限")
			return
		}
		menus, err := s.store.ProjectMenus(r.Context(), projectID)
		if err != nil {
			s.writeMessage(w, 500, "查询项目权限失败")
			return
		}
		menus = authorizedProjectMenus(user, projectID, menus)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"project": project, "user": publicUser(user), "roles": user.ProjectRoles[projectID], "menus": menus,
			"routes": buildRuoYiRoutes(menus), "buttonPermissions": projectPermissionCodes(user, projectID, menus),
			"permissions": user.ProjectPermissions[projectID], "dataScopes": user.ProjectDataScopes[projectID],
		}})
		return
	}
	if len(parts) >= 2 && parts[1] == "menus" {
		projectID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			s.writeMessage(w, 400, "项目 ID 无效")
			return
		}
		if !s.requirePermissionForProject(w, r, user, "menus", actionForMethod(r.Method), projectID) {
			return
		}
		if len(parts) == 3 && parts[2] == "options" && r.Method == http.MethodGet {
			menus, err := s.store.ListProjectMenus(r.Context(), projectID)
			if err != nil {
				s.writeMessage(w, 500, "查询项目菜单管理选项失败")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": projectMenuOptionsContract(user, projectID, menus)})
			return
		}
		if len(parts) == 2 && r.Method == http.MethodGet {
			menus, err := s.store.ProjectMenus(r.Context(), projectID)
			if err != nil {
				s.writeMessage(w, 500, "查询项目菜单失败")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": menus})
			return
		}
		if len(parts) == 2 && r.Method == http.MethodPost {
			payload, parseErr := parsePayload(r)
			if parseErr != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
			menu := menuFromPayload(payload)
			menu.ProjectID = projectID
			created, createErr := s.store.CreateMenu(r.Context(), menu)
			if createErr != nil {
				s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "创建菜单失败", "detail": createErr.Error()})
				return
			}
			s.audit(r, user, "menus", "create", "创建项目菜单")
			s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
			return
		}
		if len(parts) == 3 {
			menuID, parseErr := strconv.ParseInt(parts[2], 10, 64)
			if parseErr != nil || menuID <= 0 {
				s.writeMessage(w, 400, "菜单 ID 无效")
				return
			}
			switch r.Method {
			case http.MethodPut:
				payload, parseErr := parsePayload(r)
				if parseErr != nil {
					s.writeMessage(w, 400, "请求参数格式错误")
					return
				}
				menu := menuFromPayload(payload)
				menu.ID, menu.ProjectID = menuID, projectID
				if err := s.store.UpdateMenu(r.Context(), menu); err != nil {
					s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "更新菜单失败", "detail": err.Error()})
					return
				}
				s.audit(r, user, "menus", "update", fmt.Sprintf("更新项目菜单 %d", menuID))
				s.writeMessage(w, 200, "更新成功")
			case http.MethodDelete:
				if err := s.store.DeleteMenu(r.Context(), projectID, menuID); err != nil {
					s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "删除菜单失败", "detail": err.Error()})
					return
				}
				s.audit(r, user, "menus", "delete", fmt.Sprintf("删除项目菜单 %d", menuID))
				s.writeMessage(w, 200, "删除成功")
			default:
				s.writeMessage(w, 405, "请求方法不允许")
			}
			return
		}
	}
	if len(parts) == 1 {
		if !s.requirePermission(w, r, user, "projects", actionForMethod(r.Method)) {
			return
		}
		projectID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			s.writeMessage(w, 400, "项目 ID 无效")
			return
		}
		switch r.Method {
		case http.MethodPut:
			payload, parseErr := parsePayload(r)
			if parseErr != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
			project := projectFromPayload(payload)
			project.ID = projectID
			if err := s.store.UpdateProject(r.Context(), project); err != nil {
				s.writeMessage(w, 500, "更新项目失败")
				return
			}
			s.audit(r, user, "projects", "update", fmt.Sprintf("更新项目 %d", projectID))
			s.writeMessage(w, 200, "项目更新成功")
			return
		case http.MethodDelete:
			if err := s.store.DeleteProject(r.Context(), projectID); err != nil {
				s.writeMessage(w, 500, "删除项目失败")
				return
			}
			s.audit(r, user, "projects", "delete", fmt.Sprintf("删除项目 %d", projectID))
			s.writeMessage(w, 200, "项目删除成功")
			return
		}
	}
	s.writeMessage(w, 501, "项目维护接口暂不支持该请求")
}

// apiAdmin 分派旧版管理资源接口，并统一执行资源解析、权限校验和增删改查处理。
func (s *Server) apiAdmin(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	resource := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/"), "/")
	parts := strings.Split(resource, "/")
	resource = parts[0]
	if resource == "resources" && r.Method == http.MethodGet {
		s.apiAdminResources(w, r, user)
		return
	}
	info, exists := store.AdminResource(resource)
	if !exists {
		s.writeMessage(w, 404, "管理资源不存在")
		return
	}
	action := actionForMethod(r.Method)
	if action == "" || (info.ReadOnly && action != "read") {
		return
	}
	var rolePayload url.Values
	if resourceUsesCampusScope(resource) && r.Method != http.MethodGet {
		var err error
		rolePayload, err = parsePayload(r)
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, "请求参数格式错误")
			return
		}
	}
	projectID := int64(0)
	if resourceUsesCampusScope(resource) {
		if rolePayload != nil {
			projectID = int64Value(firstValue(rolePayload, "projectId", "project_id"))
		} else {
			projectID = int64Value(firstValue(r.URL.Query(), "project_id", "projectId"))
		}
		if !s.requirePermissionForProject(w, r, user, info.Permission, action, projectID) {
			return
		}
	} else if !s.requirePermission(w, r, user, info.Permission, action) {
		return
	}
	if resource == "departments" && projectID <= 0 {
		s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
		return
	}
	if resource == "departments" && len(parts) == 2 && parts[1] == "options" && r.Method == http.MethodGet {
		departments, err := s.store.ListDepartments(r.Context(), projectID)
		if err != nil {
			s.writeMessage(w, http.StatusInternalServerError, "部门数据加载失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"departments": departmentsAssignableByUser(user, projectID, departments),
			"permissions": resourcePermissionsForProject(user, "departments", projectID),
		}})
		return
	}
	if resource == "users" && len(parts) == 2 && parts[1] == "options" && r.Method == http.MethodGet {
		if projectID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
			return
		}
		departments, departmentErr := s.store.ListDepartments(r.Context(), projectID)
		roles, roleErr := s.store.AssignableRoles(r.Context(), user, projectID)
		if departmentErr != nil || roleErr != nil {
			s.writeMessage(w, http.StatusInternalServerError, "用户部门或角色数据加载失败")
			return
		}
		departments = departmentsAssignableByUser(user, projectID, departments)
		permissions := resourcePermissionsForProject(user, "users", projectID)
		permissions.Create = permissions.Create && isSuperAdmin(user)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"departments": departments, "roles": roles, "permissions": permissions,
		}})
		return
	}
	if resource == "roles" && len(parts) == 2 && parts[1] == "options" && r.Method == http.MethodGet {
		if projectID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
			return
		}
		data, err := s.loadRoleOptions(r.Context(), user, projectID)
		if err != nil {
			s.writeMessage(w, http.StatusInternalServerError, "角色授权数据加载失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
		return
	}
	if resource == "roles" && len(parts) == 3 && parts[2] == "policy" && r.Method == http.MethodGet {
		if projectID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
			return
		}
		roleID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || roleID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "角色 ID 无效")
			return
		}
		data, err := s.loadNativeRolePolicy(r.Context(), user, projectID, roleID)
		if err != nil {
			s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		var rows []map[string]any
		var err error
		if resourceUsesCampusScope(resource) && projectID > 0 {
			rows, err = s.store.ListTableForProject(r.Context(), resourceTable(resource), projectID)
		} else {
			rows, err = s.store.ListTable(r.Context(), resourceTable(resource))
		}
		if err != nil {
			s.writeMessage(w, 500, "查询管理资源失败")
			return
		}
		if resource == "users" {
			filtered := make([]map[string]any, 0, len(rows))
			for _, row := range rows {
				if authz.CanAccessRow(user, projectID, int64Value(fmt.Sprint(row["dept_id"])), int64Value(fmt.Sprint(row["user_id"]))) {
					filtered = append(filtered, row)
				}
			}
			rows = filtered
		} else if resource == "departments" {
			rows = departmentRowsAccessibleByUser(user, projectID, rows)
		}
		for _, row := range rows {
			delete(row, "password_hash")
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows, "total": len(rows)})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPost {
		var values map[string]string
		if rolePayload != nil {
			values = formValuesFromPayload(rolePayload)
		} else {
			var err error
			values, err = payloadValues(r)
			if err != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
		}
		if resource == "roles" {
			if err := s.prepareRoleMutation(r.Context(), user, projectID, "create", 0, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "departments" {
			if err := s.authorizeDepartmentMutation(r.Context(), user, projectID, "create", 0, int64Value(values["parentId"])); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "users" {
			if !isSuperAdmin(user) {
				s.writeMessage(w, http.StatusForbidden, "只有平台管理员可以创建全局账号")
				return
			}
			if err := validateAdminUserPassword(values["password"], true); err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := s.validateUserMutation(r.Context(), user, projectID, 0, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		id, err := s.store.CreateAdminResource(r.Context(), resource, values)
		if err != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "创建失败", "detail": err.Error()})
			return
		}
		s.audit(r, user, resource, "create", "创建资源")
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": map[string]any{"id": id}})
		return
	}
	if len(parts) != 2 {
		s.writeMessage(w, 404, "资源路径无效")
		return
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		s.writeMessage(w, 400, "资源 ID 无效")
		return
	}
	if r.Method == http.MethodGet {
		var rows []map[string]any
		var listErr error
		if resourceUsesCampusScope(resource) && projectID > 0 {
			rows, listErr = s.store.ListTableForProject(r.Context(), resourceTable(resource), projectID)
		} else {
			rows, listErr = s.store.ListTable(r.Context(), resourceTable(resource))
		}
		if listErr != nil {
			s.writeMessage(w, 500, "查询管理资源失败")
			return
		}
		key := resourceIDField(resource)
		for _, row := range rows {
			if fmt.Sprint(row[key]) == strconv.FormatInt(id, 10) {
				if resource == "users" && !authz.CanAccessRow(user, projectID, int64Value(fmt.Sprint(row["dept_id"])), id) {
					s.writeMessage(w, http.StatusNotFound, "资源不存在")
					return
				}
				if resource == "departments" && !authz.CanAccessRow(user, projectID, id, 0) {
					s.writeMessage(w, http.StatusNotFound, "资源不存在")
					return
				}
				delete(row, "password_hash")
				s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": row})
				return
			}
		}
		s.writeMessage(w, 404, "资源不存在")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var values map[string]string
		if rolePayload != nil {
			values = formValuesFromPayload(rolePayload)
		} else {
			var parseErr error
			values, parseErr = payloadValues(r)
			if parseErr != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
		}
		if resource == "roles" {
			if err := s.prepareRoleMutation(r.Context(), user, projectID, "update", id, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "departments" {
			if err := s.authorizeDepartmentMutation(r.Context(), user, projectID, "update", id, int64Value(values["parentId"])); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "users" {
			if err := validateAdminUserPassword(values["password"], false); err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := s.validateUserMutation(r.Context(), user, projectID, id, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
			if !isSuperAdmin(user) {
				if err := s.store.UpdateUserProjectRoles(r.Context(), id, projectID, adminRoleIDs(values["roleIds"])); err != nil {
					s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "项目角色更新失败", "detail": err.Error()})
					return
				}
				s.audit(r, user, resource, "update", fmt.Sprintf("更新用户 %d 的项目角色", id))
				s.writeMessage(w, http.StatusOK, "项目角色已更新；全局账号资料未修改")
				return
			}
		}
		if err := s.store.UpdateAdminResource(r.Context(), resource, id, values); err != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "更新失败", "detail": err.Error()})
			return
		}
		s.audit(r, user, resource, "update", fmt.Sprintf("更新资源 %d", id))
		s.writeMessage(w, 200, "更新成功")
	case http.MethodDelete:
		var deleteErr error
		if resource == "roles" {
			if err := s.prepareRoleMutation(r.Context(), user, projectID, "delete", id, map[string]string{}); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
			deleteErr = s.store.DeleteRole(r.Context(), projectID, id)
		} else if resource == "departments" {
			if err := s.authorizeDepartmentMutation(r.Context(), user, projectID, "delete", id, 0); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
			deleteErr = s.store.DeleteDepartment(r.Context(), projectID, id)
		} else if resource == "medications" {
			deleteErr = s.store.DeleteMedication(r.Context(), projectID, id)
		} else if resource == "users" {
			if allowed, err := s.userManageableInProject(r.Context(), user, projectID, id); err != nil || !allowed {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "不能移除当前数据范围或项目之外的用户"})
				return
			}
			deleteErr = s.store.RemoveUserFromProject(r.Context(), id, projectID)
		} else {
			deleteErr = s.store.DeleteAdminResource(r.Context(), resource, id)
		}
		if deleteErr != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "删除失败", "detail": deleteErr.Error()})
			return
		}
		s.audit(r, user, resource, "delete", fmt.Sprintf("删除资源 %d", id))
		s.writeMessage(w, 200, "删除成功")
	default:
		s.writeMessage(w, 405, "请求方法不允许")
	}
}

// apiAdminResources 处理资源接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiAdminResources(w http.ResponseWriter, r *http.Request, user model.User) {
	resources := make([]map[string]any, 0)
	projectPermissions := map[string]bool{}
	for _, action := range []string{"read", "create", "update", "delete"} {
		projectPermissions[action] = resourcePermissionAllowedForProject(user, "projects", action, 0)
	}
	resources = append(resources, map[string]any{"key": "projects", "label": "项目管理", "readOnly": false, "permissions": projectPermissions})
	for _, key := range []string{"campuses", "users", "roles", "departments", "dictionaries", "dictionary-items", "medications", "files", "configs", "logs"} {
		info, _ := store.AdminResource(key)
		read, create, update, remove := false, false, false, false
		if key == "campuses" {
			read = isSuperAdmin(user)
			create, update, remove = read, read, read
		} else if resourceUsesCampusScope(key) {
			object := authorizationObject(key, 1)
			read, _ = authz.AuthorizeInAnyProject(user, object, "read")
			create, _ = authz.AuthorizeInAnyProject(user, object, "create")
			update, _ = authz.AuthorizeInAnyProject(user, object, "update")
			remove, _ = authz.AuthorizeInAnyProject(user, object, "delete")
			if key == "users" {
				create = create && isSuperAdmin(user)
			}
		} else {
			object := authorizationObject(key, 0)
			read, _ = authz.Authorize(user, object, "read")
			create, _ = authz.Authorize(user, object, "create")
			update, _ = authz.Authorize(user, object, "update")
			remove, _ = authz.Authorize(user, object, "delete")
		}
		resources = append(resources, map[string]any{"key": info.Key, "label": info.Label, "readOnly": info.ReadOnly, "permissions": map[string]bool{"read": read, "create": create, "update": update, "delete": remove}})
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": resources})
}

// code 生成编码，并保持调用方约定的输入、输出和错误边界。
func (s *Server) code(w http.ResponseWriter) {
	captcha := s.config.Auth.DevCaptcha
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><rect width="120" height="40" fill="#eef3f8"/><text x="60" y="27" text-anchor="middle" font-size="20" fill="#34495e">%s</text></svg>`, captcha)
	img := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "img": img, "uuid": "dev-code", "captchaEnabled": true})
}

// ruoyiLogin 执行登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) ruoyiLogin(w http.ResponseWriter, r *http.Request) {
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, 400, "请求参数格式错误")
		return
	}
	_, token, err := s.authenticate(r.Context(), payload)
	if err != nil {
		s.writeMessage(w, 500, "账号、工号或密码错误")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": map[string]any{"access_token": token.Value, "expires_in": int(time.Until(token.ExpiresAt).Seconds())}})
}

// refresh 校验当前令牌仍有效，并按兼容接口契约返回配置的令牌有效期秒数。
func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": int((time.Duration(s.config.Auth.TokenTTLHours) * time.Hour).Seconds())})
}

// logout 吊销请求携带的访问令牌；即使令牌缺失也返回兼容客户端期望的成功响应。
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token := bearerToken(r); token != "" {
		_ = s.revokeAccessToken(r.Context(), token)
	}
	s.writeMessage(w, 200, "退出成功")
}

// ruoyiUserInfo 执行用户，并保持调用方约定的输入、输出和错误边界。
func (s *Server) ruoyiUserInfo(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "user": publicUser(user), "roles": user.Roles, "permissions": user.Permissions, "posts": []string{}})
}

// ruoyiRouters 执行路由，并保持调用方约定的输入、输出和错误边界。
func (s *Server) ruoyiRouters(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	project, err := s.store.ProjectBySystemID(r.Context(), "manager")
	if err != nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": []any{}})
		return
	}
	if !userCanAccessProject(user, project.ID) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "msg": "没有该项目菜单权限", "data": []any{}})
		return
	}
	menus, err := s.store.ProjectMenus(r.Context(), project.ID)
	if err != nil {
		s.writeMessage(w, 500, "查询菜单失败")
		return
	}
	menus = authorizedProjectMenus(user, project.ID, menus)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": buildRuoYiRoutes(menus), "userId": user.ID})
}

// legacyEMIS 执行旧版兼容急诊系统，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyEMIS(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/cdr")
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, ".json")
	path = strings.TrimPrefix(path, "emis/")
	path = strings.TrimPrefix(path, "firstaid/")
	path = strings.TrimPrefix(path, "auth/")
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, 400, "请求参数格式错误")
		return
	}
	switch path {
	case "sso/getToken", "sso/freeLogin", "emrbase/freeLogin", "auth2/login", "oauth/token":
		s.legacyLogin(r.Context(), w, payload, path)
	case "sso/check":
		_, ok := s.currentUserFromToken(r.Context(), payload.Get("access_token"))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "flag": ok})
	case "sso/exit":
		if token := firstValue(payload, "access_token", "token"); token != "" {
			_ = s.revokeAccessToken(r.Context(), token)
		}
		s.writeMessage(w, 200, "退出成功")
	case "sso/getSystemPermission", "sso/getSsoSystemByEmpidAndSystemidDtoWbXt":
		s.legacyMenus(r.Context(), w, payload)
	case "nrsconsent/getEmpType":
		s.legacyProjectUserRoles(w, r, payload)
	case "ca/sign/createAuth":
		authorization, adapterErr := s.adapters.CA.CreateAuthorization(r.Context(), integration.SignAuthorizationRequest{
			ProjectID:  int64Value(firstValue(payload, "projectId", "project_id")),
			UserID:     int64Value(firstValue(payload, "userId", "user_id")),
			EmployeeNo: firstValue(payload, "empid", "employeeNo"),
			Purpose:    firstValue(payload, "purpose", "businessType"),
		})
		if adapterErr != nil {
			s.writeExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": authorization})
	case "ca/sign/authVerify":
		authorization, adapterErr := s.adapters.CA.VerifyAuthorization(r.Context(), firstValue(payload, "authorizationId", "authCode"))
		if adapterErr != nil {
			s.writeExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": authorization})
	case "ca/sign/saveAuthResult":
		signature, adapterErr := s.adapters.CA.Sign(r.Context(), integration.SignRequest{
			AuthorizationID: firstValue(payload, "authorizationId", "authCode"),
			Digest:          firstValue(payload, "digest", "dataHash"),
			Algorithm:       firstValue(payload, "algorithm", "signAlgorithm"),
		})
		if adapterErr != nil {
			s.writeExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": signature})
	case "emg/getemplistbypage", "emg/getemplistbypageEmgDatAsc", "emg/getLqEmgListByPageAndConditons", "emg/pageLgLqPatient":
		s.patientAPI.LegacyPatientList(w, r, payload, path)
	case "emrbase/getHzxxByVstCad":
		patient, adapterErr := s.adapters.MPI.GetPatientByCard(r.Context(), firstValue(payload, "vstCad", "visitCard"))
		if adapterErr != nil {
			s.writeExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": patient})
	default:
		s.writeMessage(w, 501, "该业务接口属于急诊子平台，尚未接入身份认证平台")
	}
}

// legacyLogin 执行旧版兼容登录，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyLogin(ctx context.Context, w http.ResponseWriter, payload url.Values, path string) {
	if strings.HasSuffix(path, "freeLogin") || path == "auth2/login" {
		s.writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "免密登录未接入正式身份提供方")
		return
	}
	user, token, err := s.authenticate(ctx, payload)
	if err != nil {
		s.writeMessage(w, 401, "账号、工号或密码错误")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "access_token": token.Value, "userName": user.Username, "empname": user.RealName, "deptid": user.DeptID, "deptName": user.DeptName, "hosrdn": user.HospitalRDN, "hospitalName": user.HospitalName, "hospitalCode": user.HospitalCode, "expires_in": int(time.Until(token.ExpiresAt).Seconds())})
}

// legacyMenus 执行旧版兼容菜单，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyMenus(ctx context.Context, w http.ResponseWriter, payload url.Values) {
	token := firstValue(payload, "access_token", "token")
	user, ok := s.currentUserFromToken(ctx, token)
	if !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	systemID := firstValue(payload, "systemid", "systemId")
	project, err := s.store.ProjectBySystemID(ctx, systemID)
	if err != nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{"menuDTO": map[string]any{"buttonList": []string{}, "menuList": []any{}}}})
		return
	}
	if !userCanAccessProject(user, project.ID) {
		s.writeMessage(w, http.StatusForbidden, "没有该项目菜单权限")
		return
	}
	menus, err := s.store.ProjectMenus(ctx, project.ID)
	if err != nil {
		s.writeMessage(w, 500, "查询项目菜单失败")
		return
	}
	menus = authorizedProjectMenus(user, project.ID, menus)
	buttons := projectPermissionCodes(user, project.ID, menus)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"projectId": project.ID,
		"menuDTO":   map[string]any{"buttonList": buttons, "menuList": buildLegacyMenus(menus)},
	}})
}

// authenticate 兼容多种用户名字段，校验凭据后创建按配置时长过期的访问令牌，并同时返回用户信息。
func (s *Server) authenticate(ctx context.Context, payload url.Values) (model.User, model.Token, error) {
	username := firstValue(payload, "username", "userName", "empid", "ygid")
	password := firstValue(payload, "password")
	if strings.TrimSpace(username) == "" || password == "" {
		return model.User{}, model.Token{}, errors.New("username and password are required")
	}
	user, err := s.store.Authenticate(ctx, username, password)
	if err != nil {
		return model.User{}, model.Token{}, err
	}
	ttl := time.Duration(s.config.Auth.TokenTTLHours) * time.Hour
	issued, err := s.tokenManager.Issue(user.ID, ttl)
	if err != nil {
		return model.User{}, model.Token{}, err
	}
	if err := s.store.CreateTokenSession(ctx, user.ID, issued.SessionID, issued.ExpiresAt); err != nil {
		return model.User{}, model.Token{}, err
	}
	return user, model.Token{Value: issued.Value, UserID: user.ID, ExpiresAt: issued.ExpiresAt}, nil
}

// currentUser 执行当前用户，并保持调用方约定的输入、输出和错误边界。
func (s *Server) currentUser(r *http.Request) (model.User, bool) {
	return s.currentUserFromToken(r.Context(), bearerToken(r))
}

// currentUserFromToken 执行当前用户令牌，并保持调用方约定的输入、输出和错误边界。
func (s *Server) currentUserFromToken(ctx context.Context, token string) (model.User, bool) {
	if token == "" {
		return model.User{}, false
	}
	if s.identityVerifier == nil {
		return model.User{}, false
	}
	principal, err := s.identityVerifier.Verify(ctx, token)
	if err != nil {
		return model.User{}, false
	}
	return model.UserFromPrincipal(principal), true
}

func (s *Server) revokeAccessToken(ctx context.Context, token string) error {
	if s.store == nil {
		return nil
	}
	return s.store.RevokeToken(ctx, s.tokenSessionID(token))
}

func (s *Server) tokenSessionID(token string) string {
	if s.tokenManager != nil {
		if claims, err := s.tokenManager.Parse(token); err == nil {
			return claims.ID
		}
	}
	return token
}

func (s *Server) apiJWKS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	s.writeJSON(w, http.StatusOK, s.tokenManager.JWKS())
}

func (s *Server) apiTokenIntrospection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	if !s.introspectionCallerAllowed(r) {
		s.writeAPIError(w, http.StatusUnauthorized, "INVALID_SERVICE_CREDENTIALS", "服务认证失败")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	value := strings.TrimSpace(r.Form.Get("token"))
	user, active := s.currentUserFromToken(r.Context(), value)
	if !active {
		s.writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	response := map[string]any{
		"active": true, "token_type": "Bearer", "sub": strconv.FormatInt(user.ID, 10),
		"identity": introspectionIdentity(user),
	}
	if claims, err := s.tokenManager.Parse(value); err == nil {
		response["iss"] = claims.Issuer
		response["aud"] = claims.Audience
		response["jti"] = claims.ID
		if claims.ExpiresAt != nil {
			response["exp"] = claims.ExpiresAt.Unix()
		}
	}
	s.writeJSON(w, http.StatusOK, response)
}

func (s *Server) introspectionCallerAllowed(r *http.Request) bool {
	// mTLS 客户端证书身份（SAN emis-<service>.internal）直接放行，
	// 过渡期与 service token 并行，任一通过即可。
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		for _, name := range r.TLS.PeerCertificates[0].DNSNames {
			if strings.HasPrefix(name, "emis-") && strings.HasSuffix(name, ".internal") {
				return true
			}
		}
	}
	expected := strings.TrimSpace(s.config.Auth.IntrospectionServiceToken)
	if expected == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		return err == nil && net.ParseIP(host).IsLoopback()
	}
	provided := strings.TrimSpace(r.Header.Get("X-EMIS-Service-Token"))
	return len(provided) == len(expected) && subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func introspectionIdentity(user model.User) map[string]any {
	return map[string]any{
		"userId": user.ID, "userName": user.Username, "employeeNo": user.EmployeeNo,
		"empName": user.RealName, "deptId": user.DeptID, "deptName": user.DeptName,
		"roles": user.Roles, "permissions": user.Permissions,
		"projectRoles": user.ProjectRoles, "projectPermissions": user.ProjectPermissions,
		"projectAdmins": user.ProjectAdmins, "projectMenuGrants": user.ProjectMenuGrants,
		"projectRoleIds": user.ProjectRoleIDs, "projectDataScopes": user.ProjectDataScopes,
	}
}

// publicUser 执行用户，并保持调用方约定的输入、输出和错误边界。
func publicUser(user model.User) map[string]any {
	return map[string]any{"userId": user.ID, "userName": user.Username, "employeeNo": user.EmployeeNo, "empName": user.RealName, "nickName": user.NickName, "deptId": user.DeptID, "deptName": user.DeptName, "phonenumber": user.Phone, "email": user.Email, "avatar": user.Avatar, "sex": user.Sex, "status": user.Status, "hospitalCode": user.HospitalCode, "hospitalRdn": user.HospitalRDN, "hospitalName": user.HospitalName, "projectRoles": user.ProjectRoles, "projectDataScopes": user.ProjectDataScopes}
}

// buildLegacyMenus 构建旧版兼容菜单，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func buildLegacyMenus(menus []model.Menu) []map[string]any {
	byParent := make(map[int64][]model.Menu)
	for _, menu := range menus {
		byParent[menu.ParentID] = append(byParent[menu.ParentID], menu)
	}
	var build func(int64) []map[string]any
	build = func(parent int64) []map[string]any {
		result := make([]map[string]any, 0)
		for _, menu := range byParent[parent] {
			if strings.EqualFold(menu.MenuType, "F") {
				continue
			}
			item := map[string]any{"path": menu.Path, "name": menu.Name, "hidden": false, "alwaysShow": menu.MenuType == "M", "componentType": "Layout", "componentPath": menu.Component, "meta": map[string]any{"title": menu.Name, "icon": menu.Icon, "role": menu.Permission, "affix": "0", "keepAlive": "0"}}
			if menu.Component != "Layout" {
				item["componentType"] = "Import"
			}
			if children := build(menu.ID); len(children) > 0 {
				item["children"] = children
			}
			result = append(result, item)
		}
		return result
	}
	return build(0)
}

// buildRuoYiRoutes 构建路由，并保持调用方约定的输入、输出和错误边界。
func buildRuoYiRoutes(menus []model.Menu) []map[string]any {
	legacy := buildLegacyMenus(menus)
	return legacy
}

// userCanAccessProject 执行用户，并保持调用方约定的输入、输出和错误边界。
func userCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

// authorizedProjectMenus 执行菜单，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func authorizedProjectMenus(user model.User, projectID int64, menus []model.Menu) []model.Menu {
	return menusAssignableByUser(user, projectID, menus)
}

// projectPermissionCodes 执行权限编码，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func projectPermissionCodes(user model.User, projectID int64, menus []model.Menu) []string {
	administrator := user.ProjectAdmins[0] || user.ProjectAdmins[projectID]
	grants := user.ProjectMenuGrants[projectID]
	codes := make([]string, 0)
	for _, menu := range menus {
		if strings.EqualFold(menu.MenuType, "M") || strings.TrimSpace(menu.ModuleCode) == "" {
			continue
		}
		mask, selected := grants[menu.ID]
		if administrator {
			selected = true
			mask = authz.StandardPermissionMask
		}
		if !selected {
			continue
		}
		if strings.EqualFold(menu.MenuType, "F") {
			codes = append(codes, authz.BusinessCode(projectID, menu.ModuleCode, menu.CustomAction))
			continue
		}
		codes = append(codes, authz.BusinessCode(projectID, menu.ModuleCode, authz.PermissionMaskCode(mask)))
	}
	return codes
}

// parsePayload 合并 URL 查询参数与最多 4 MiB 的 JSON 或表单请求体，并把数组值保留为多值参数。
func parsePayload(r *http.Request) (url.Values, error) {
	values := r.URL.Query()
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return values, nil
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		for key, value := range payload {
			if items, ok := value.([]any); ok {
				values.Del(key)
				for _, item := range items {
					values.Add(key, fmt.Sprint(item))
				}
				continue
			}
			values.Set(key, fmt.Sprint(value))
		}
		return values, nil
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, err
	}
	for key, value := range form {
		values[key] = value
	}
	return values, nil
}

// firstValue 按候选键顺序返回首个去除空白后仍非空的参数值。
func firstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

// projectFromPayload 从兼容字段名构建项目输入，并忽略应由服务端生成的项目编码和系统标识。
func projectFromPayload(payload url.Values) model.Project {
	enabled, err := strconv.ParseBool(firstValue(payload, "enabled"))
	if err != nil {
		enabled = true
	}
	payload.Del("code")
	payload.Del("systemId")
	payload.Del("system_id")
	return model.Project{Code: firstValue(payload, "code"), Name: firstValue(payload, "name"), Description: firstValue(payload, "description"), BaseURL: firstValue(payload, "baseUrl", "base_url"), SystemID: firstValue(payload, "systemId", "system_id"), Enabled: enabled}
}

// menuFromPayload 构建菜单，并保持调用方约定的输入、输出和错误边界。
func menuFromPayload(payload url.Values) model.Menu {
	return model.Menu{
		ParentID:     int64Value(firstValue(payload, "parentId", "parent_id")),
		Name:         firstValue(payload, "menuName", "menu_name"),
		Path:         firstValue(payload, "path"),
		Component:    firstValue(payload, "component"),
		MenuType:     defaultString(firstValue(payload, "menuType", "menu_type"), "C"),
		ModuleCode:   firstValue(payload, "moduleCode", "module_code"),
		CustomAction: firstValue(payload, "customAction", "custom_action"),
		Icon:         firstValue(payload, "icon"),
		OrderNum:     int(int64Value(firstValue(payload, "orderNum", "order_num"))),
		Visible:      defaultString(firstValue(payload, "visible"), "0"),
		Status:       defaultString(firstValue(payload, "status"), "0"),
	}
}

// int64Value 把去除空白后的十进制文本转换为 int64，格式无效时按零值处理。
func int64Value(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// defaultString 在输入为空白时返回默认值，否则保留原始输入。
func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// payloadValues 解析查询串、表单或 JSON 请求体，并把同名多值以逗号连接为存储层使用的单值映射。
func payloadValues(r *http.Request) (map[string]string, error) {
	payload, err := parsePayload(r)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(payload))
	for key, items := range payload {
		values[key] = strings.Join(items, ",")
	}
	return values, nil
}

// resourceTable 执行资源表格，并保持调用方约定的输入、输出和错误边界。
func resourceTable(resource string) string {
	return map[string]string{
		"campuses": "campuses", "projects": "projects", "users": "users", "roles": "roles", "departments": "departments", "dictionaries": "dict_types",
		"dictionary-items": "dict_data", "medications": "medications", "files": "files", "configs": "configs", "logs": "audit_logs",
	}[resource]
}

// resourceIDField 执行资源标识字段，并保持调用方约定的输入、输出和错误边界。
func resourceIDField(resource string) string {
	return map[string]string{
		"campuses": "campus_id", "projects": "project_id", "users": "user_id", "roles": "role_id", "departments": "dept_id", "dictionaries": "dict_id",
		"dictionary-items": "dict_code", "medications": "medication_id", "files": "file_id", "configs": "config_id", "logs": "log_id",
	}[resource]
}

// actionForMethod 执行操作，并保持调用方约定的输入、输出和错误边界。
func actionForMethod(method string) string {
	switch method {
	case http.MethodGet:
		return "read"
	case http.MethodPost:
		return "create"
	case http.MethodPut:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return ""
	}
}

// requirePermission 校验并取得权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePermission(w http.ResponseWriter, r *http.Request, user model.User, resource, action string) bool {
	if action == "" {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return false
	}
	object := authorizationObject(resource, 0)
	if resource == "campuses" {
		if isSuperAdmin(user) {
			return true
		}
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "院区配置仅限超级管理员操作", "permission": authz.ScopedPermission("system", resource, action)})
		return false
	}
	allowed, err := authz.Authorize(user, object, action)
	if err != nil {
		s.requestLogger(r).Error("authorize request",
			zap.Error(err),
			zap.String("resource", resource),
			zap.String("action", action),
		)
		s.writeMessage(w, http.StatusInternalServerError, "权限检查失败")
		return false
	}
	if !allowed {
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "没有执行该操作的权限", "permission": authz.ScopedPermission(strings.SplitN(object, ":", 2)[0], resource, action)})
		return false
	}
	return true
}

// requirePermissionForProject 校验并取得权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePermissionForProject(w http.ResponseWriter, r *http.Request, user model.User, resource, action string, projectID int64) bool {
	if action == "" {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return false
	}
	object := authorizationObject(resource, projectID)
	allowed, err := authz.AuthorizeForProject(user, projectID, object, action)
	if err != nil {
		s.requestLogger(r).Error("authorize project request",
			zap.Error(err),
			zap.Int64("project_id", projectID),
			zap.String("resource", resource),
			zap.String("action", action),
		)
		s.writeMessage(w, http.StatusInternalServerError, "权限检查失败")
		return false
	}
	if !allowed {
		parts := strings.SplitN(object, ":", 2)
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "没有执行该项目操作的权限", "projectId": projectID, "permission": authz.ScopedPermission(parts[0], parts[1], action)})
		return false
	}
	return true
}

// audit 执行审计，并保持调用方约定的输入、输出和错误边界。
func (s *Server) audit(r *http.Request, user model.User, module, action, detail string) {
	if s == nil || s.store == nil {
		return
	}
	if err := s.store.WriteAuditLog(r.Context(), user, module, action, r.Method, r.URL.Path, detail, r.RemoteAddr); err != nil {
		s.requestLogger(r).Error("write audit log",
			zap.Error(err),
			zap.String("module", module),
			zap.String("action", action),
		)
	}
}

// bearerToken 执行令牌，并保持调用方约定的输入、输出和错误边界。
func bearerToken(r *http.Request) string {
	if token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); token != "" {
		return token
	}
	if token := strings.TrimSpace(r.URL.Query().Get("access_token")); token != "" {
		return token
	}
	if cookie, err := r.Cookie("emis_access_token"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

// writeCORS 写入跨域访问，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeCORS(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	for _, allowed := range s.config.CORS.AllowedOrigins {
		if allowed == origin && origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			break
		}
	}
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, If-Match, X-Upload-Token, X-Request-ID")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
}

// writeMessage 写入消息，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeMessage(w http.ResponseWriter, code int, message string) {
	status := http.StatusOK
	payload := map[string]any{"code": code, "message": message, "msg": message}
	if code >= http.StatusBadRequest && code <= 599 {
		status = code
		payload["errorCode"] = defaultErrorCode(code)
	}
	s.writeJSON(w, status, payload)
}

// writeAPIError 写入错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
}

// writeExternalError 写入外部系统错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeExternalError(w http.ResponseWriter, err error) {
	status := integration.HTTPStatus(err)
	s.writeAPIError(w, status, integration.PublicErrorCode(err), "外部系统暂时不可用")
}

// normalizedAdapters 执行适配器，并保持调用方约定的输入、输出和错误边界。
func normalizedAdapters(adapters integration.Adapters) integration.Adapters {
	disabled := integration.NewDisabledAdapters()
	if adapters.MPI == nil {
		adapters.MPI = disabled.MPI
	}
	if adapters.HIS == nil {
		adapters.HIS = disabled.HIS
	}
	if adapters.LIS == nil {
		adapters.LIS = disabled.LIS
	}
	if adapters.PACS == nil {
		adapters.PACS = disabled.PACS
	}
	if adapters.CA == nil {
		adapters.CA = disabled.CA
	}
	if adapters.Print == nil {
		adapters.Print = disabled.Print
	}
	if adapters.ThirdParty == nil {
		adapters.ThirdParty = disabled.ThirdParty
	}
	return adapters
}

// defaultErrorCode 生成错误编码，并保持调用方约定的输入、输出和错误边界。
func defaultErrorCode(status int) string {
	return map[int]string{
		http.StatusBadRequest:          "VALIDATION_ERROR",
		http.StatusUnauthorized:        "AUTHENTICATION_REQUIRED",
		http.StatusForbidden:           "PERMISSION_DENIED",
		http.StatusNotFound:            "RESOURCE_NOT_FOUND",
		http.StatusMethodNotAllowed:    "METHOD_NOT_ALLOWED",
		http.StatusConflict:            "CONCURRENT_MODIFICATION",
		http.StatusServiceUnavailable:  "EXTERNAL_SYSTEM_UNAVAILABLE",
		http.StatusInternalServerError: "INTERNAL_ERROR",
		http.StatusNotImplemented:      "NOT_IMPLEMENTED",
	}[status]
}

// writeJSON 写入JSON，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.zapLogger().Error("write HTTP response", zap.Error(err), zap.Int("status", status))
	}
}
