// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：router.go
// 功能说明：负责统一注册 HTTP 中间件、公共接口、项目级接口及旧版兼容回退入口。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"emis-unified-go/internal/logging"
)

const requestIDHeader = "X-Request-ID"

var fallbackRequestID atomic.Uint64

// routes 创建 Chi 路由器，统一挂载日志、跨域、异常恢复中间件以及项目级接口，并把未迁移路径回退到旧版入口。
func (s *Server) routes() http.Handler {
	router := chi.NewRouter()
	router.Use(s.accessLogMiddleware)
	router.Use(s.corsMiddleware)
	router.Use(s.recoveryMiddleware)
	router.Use(s.serviceBoundaryMiddleware)
	router.Get("/healthz", s.apiServiceHealth)
	router.Handle("/.well-known/jwks.json", http.HandlerFunc(s.apiJWKS))
	router.Post("/oauth2/introspect", s.apiTokenIntrospection)
	// 路由 /api/v1/modules/not-menu-permission：由非菜单权限处理，并按请求方法分派查询或变更操作。
	router.Handle("/api/v1/modules/not-menu-permission", http.HandlerFunc(s.apiNotMenuPermission))
	// GET /api/v1/notifications：查询通知。
	router.Get("/api/v1/notifications", s.apiNotifications)
	// GET /api/v1/notifications/stream：查询通知事件流。
	router.Get("/api/v1/notifications/stream", s.apiNotificationStream)
	// PUT /api/v1/notifications/read-all：全部标记已读通知。
	router.Put("/api/v1/notifications/read-all", s.apiNotificationsReadAll)
	// PUT /api/v1/notifications/{notificationId}/read：完整更新通知。
	router.Put("/api/v1/notifications/{notificationId}/read", s.apiNotificationRead)
	// GET /api/v1/dynamic-forms：查询平台级动态表单定义。
	router.Get("/api/v1/dynamic-forms", s.firstAidAPI.ApiGlobalDynamicForms)
	// PUT /api/v1/dynamic-forms/{formId}：创建或更新平台级动态表单定义。
	router.Put("/api/v1/dynamic-forms/{formId}", s.firstAidAPI.ApiGlobalDynamicForm)
	// DELETE /api/v1/dynamic-forms/{formId}：删除平台级动态表单定义。
	router.Delete("/api/v1/dynamic-forms/{formId}", s.firstAidAPI.ApiGlobalDynamicForm)
	// GET /knowledge-base：查询知识库。
	router.Get("/knowledge-base", s.pageKnowledgeBase)
	// POST /knowledge-base/libraries/create：创建知识库目录。
	router.Post("/knowledge-base/libraries/create", s.pageKnowledgeBaseLibraryCreate)
	// POST /knowledge-base/libraries/{knowledgeBaseId}/update：更新知识库目录。
	router.Post("/knowledge-base/libraries/{knowledgeBaseId}/update", s.pageKnowledgeBaseLibraryUpdate)
	// POST /knowledge-base/libraries/{knowledgeBaseId}/delete：删除知识库目录。
	router.Post("/knowledge-base/libraries/{knowledgeBaseId}/delete", s.pageKnowledgeBaseLibraryDelete)
	// POST /knowledge-base/nodes/create：创建知识库节点。
	router.Post("/knowledge-base/nodes/create", s.pageKnowledgeBaseNodeCreate)
	// POST /knowledge-base/nodes/{nodeId}/update：更新知识库节点。
	router.Post("/knowledge-base/nodes/{nodeId}/update", s.pageKnowledgeBaseNodeUpdate)
	// POST /knowledge-base/nodes/{nodeId}/delete：删除知识库节点。
	router.Post("/knowledge-base/nodes/{nodeId}/delete", s.pageKnowledgeBaseNodeDelete)
	// POST /knowledge-base/departments/{departmentId}/permissions：创建或提交知识库部门权限。
	router.Post("/knowledge-base/departments/{departmentId}/permissions", s.pageKnowledgeBaseDepartmentPermissions)
	// POST /knowledge-base/import：导入知识库表格。
	router.Post("/knowledge-base/import", s.pageKnowledgeBaseExcelImport)
	// GET /knowledge-base/libraries/{knowledgeBaseId}/export：导出知识库目录。
	router.Get("/knowledge-base/libraries/{knowledgeBaseId}/export", s.pageKnowledgeBaseLibraryExport)
	// GET /knowledge-base/nodes/{nodeId}/options/export：导出知识库节点选项。
	router.Get("/knowledge-base/nodes/{nodeId}/options/export", s.pageKnowledgeBaseNodeOptionsExport)
	// GET /surgery-dictionary：查询手术字典。
	router.Get("/surgery-dictionary", s.pageSurgeryDictionary)
	// POST /surgery-dictionary/create：创建手术字典。
	router.Post("/surgery-dictionary/create", s.pageSurgeryDictionaryCreate)
	// POST /surgery-dictionary/{entryId}/update：更新手术字典。
	router.Post("/surgery-dictionary/{entryId}/update", s.pageSurgeryDictionaryUpdate)
	// POST /surgery-dictionary/{entryId}/delete：删除手术字典。
	router.Post("/surgery-dictionary/{entryId}/delete", s.pageSurgeryDictionaryDelete)
	// POST /surgery-dictionary/import：导入手术字典。
	router.Post("/surgery-dictionary/import", s.pageSurgeryDictionaryImport)
	// GET /surgery-dictionary/export：导出手术字典。
	router.Get("/surgery-dictionary/export", s.pageSurgeryDictionaryExport)
	// GET /disease-dictionary：查询疾病字典。
	router.Get("/disease-dictionary", s.pageDiseaseDictionary)
	// POST /disease-dictionary/create：创建疾病字典。
	router.Post("/disease-dictionary/create", s.pageDiseaseDictionaryCreate)
	// POST /disease-dictionary/{entryId}/update：更新疾病字典。
	router.Post("/disease-dictionary/{entryId}/update", s.pageDiseaseDictionaryUpdate)
	// POST /disease-dictionary/{entryId}/delete：删除疾病字典。
	router.Post("/disease-dictionary/{entryId}/delete", s.pageDiseaseDictionaryDelete)
	// POST /disease-dictionary/import：导入疾病字典。
	router.Post("/disease-dictionary/import", s.pageDiseaseDictionaryImport)
	// GET /disease-dictionary/export：导出疾病字典。
	router.Get("/disease-dictionary/export", s.pageDiseaseDictionaryExport)
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", func(project chi.Router) {
		s.registerPlatformFileRoutes(project)
		// GET /knowledge-base/libraries：查询知识库目录。
		project.Get("/knowledge-base/libraries", s.apiProjectKnowledgeBaseLibraries)
		// GET /knowledge-base/libraries/{knowledgeBaseId}/nodes：查询知识库节点。
		project.Get("/knowledge-base/libraries/{knowledgeBaseId}/nodes", s.apiProjectKnowledgeBaseNodes)
		s.registerKnowledgeDictionaryRoutes(project)
		s.registerKnowledgeBaseManagementRoutes(project)
		s.registerApplicationCenterRoutes(project)
		s.registerEmergencyHomepageRoutes(project)
		s.registerEmergencyCoordinationRoutes(project)
		s.firstAidAPI.RegisterProjectRoutes(project)
		s.registerTimelineMaintenanceRoutes(project)
		s.registerGradeformsRoutes(project)
		s.registerBaseDataRoutes(project)
		s.registerNursingManagementRoutes(project)
		s.registerPersonnelMaintenanceRoutes(project)
		s.registerNotificationMaintenanceRoutes(project)
		s.registerQualityIndicatorRoutes(project)
		s.registerRegistrationEditRoutes(project)
		s.registerPreTriageRoutes(project)
		s.registerRoomObservationRoutes(project)
		s.registerPatientOperationRoutes(project)
		s.registerThirdPartyExchangeRoutes(project)
		// 路由 /document-center/templates：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/templates", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/templates/{templateId}：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/templates/{templateId}", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/templates/{templateId}/publish：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/templates/{templateId}/publish", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/templates/{templateId}/permissions：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/templates/{templateId}/permissions", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/documents：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/documents", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/documents/{documentId}/render：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/documents/{documentId}/render", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/documents/{documentId}：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/documents/{documentId}", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/render-jobs：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/render-jobs", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/render-jobs/{jobId}：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/render-jobs/{jobId}", http.HandlerFunc(s.apiProjectDocumentCenter))
		// 路由 /document-center/render-jobs/{jobId}/file：由文档中心处理，并按请求方法分派查询或变更操作。
		project.Handle("/document-center/render-jobs/{jobId}/file", http.HandlerFunc(s.apiProjectDocumentCenter))
		// GET /dictionaries/items：查询字典。
		project.Get("/dictionaries/items", s.apiProjectDictionaryItems)
		// GET /users：查询用户。
		project.Get("/users", s.apiProjectUserDirectory)
		// GET /users/roles：查询用户角色。
		project.Get("/users/roles", s.apiProjectUserRoles)
		// 路由 /not-menu-imitate-login/entry：由模拟登录处理，并按请求方法分派查询或变更操作。
		project.Handle("/not-menu-imitate-login/entry", http.HandlerFunc(s.apiProjectImitateLogin))
		// 路由 /not-third-login/entry：由第三方登录处理，并按请求方法分派查询或变更操作。
		project.Handle("/not-third-login/entry", http.HandlerFunc(s.apiProjectNotThirdLogin))
		// 路由 /third-login-for-szyyy/entry：由第三方登录处理，并按请求方法分派查询或变更操作。
		project.Handle("/third-login-for-szyyy/entry", http.HandlerFunc(s.apiProjectThirdLoginForSzyyy))
		// GET /not-menu-iframe：查询非菜单内嵌页面。
		project.Get("/not-menu-iframe", s.apiProjectNotMenuIframe)
		// 路由 /not-menu-iframe-print/capability：由内嵌页面打印能力状态处理，并按请求方法分派查询或变更操作。
		project.Handle("/not-menu-iframe-print/capability", http.HandlerFunc(s.apiProjectIframePrintCapability))
		// GET /patients：查询患者。
		project.Get("/patients", s.apiProjectPatients)
		// GET /patients/fields：查询患者。
		project.Get("/patients/fields", s.apiProjectPatients)
		// GET /triage-room/emg-inf-list-by-grn-chl：查询绿色通道患者。
		project.Get("/triage-room/emg-inf-list-by-grn-chl", s.apiProjectGreenWayPatients)
		// GET /pre-triage/outtimelist：查询分诊超时提醒。
		project.Get("/pre-triage/outtimelist", s.apiProjectTriageTimeoutReminders)
		// GET /triage-room/outtimelist：查询分诊超时提醒。
		project.Get("/triage-room/outtimelist", s.apiProjectTriageTimeoutReminders)
		// 路由 /triage/timeout-rules：由分诊超时规则处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/timeout-rules", http.HandlerFunc(s.apiProjectTriageTimeoutRules))
		// 路由 /triage/mass-casualty-events：由群伤事件处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events", http.HandlerFunc(s.apiProjectMassCasualtyEvents))
		// 路由 /triage/mass-casualty-events/{eventId}：由群伤事件处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events/{eventId}", http.HandlerFunc(s.apiProjectMassCasualtyEvents))
		// 路由 /triage/mass-casualty-events/{eventId}/coordinations：由群伤协同处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events/{eventId}/coordinations", http.HandlerFunc(s.apiProjectMassCasualtyCoordinations))
		// 路由 /triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}：由群伤协同处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}", http.HandlerFunc(s.apiProjectMassCasualtyCoordinations))
		// 路由 /triage/mass-casualty-events/{eventId}/members：由群伤成员处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events/{eventId}/members", http.HandlerFunc(s.apiProjectMassCasualtyMembers))
		// 路由 /triage/mass-casualty-events/{eventId}/members/emergency-registration：由群伤急诊登记处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events/{eventId}/members/emergency-registration", http.HandlerFunc(s.apiProjectMassCasualtyEmergencyRegistration))
		// 路由 /triage/mass-casualty-events/{eventId}/members/{memberId}：由群伤成员处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-events/{eventId}/members/{memberId}", http.HandlerFunc(s.apiProjectMassCasualtyMembers))
		// 路由 /triage/mass-casualty-statistics：由群伤统计处理，并按请求方法分派查询或变更操作。
		project.Handle("/triage/mass-casualty-statistics", http.HandlerFunc(s.apiProjectMassCasualtyStatistics))
		// 路由 /equipment/devices：由设备处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/devices", http.HandlerFunc(s.apiProjectEquipmentDevices))
		// 路由 /equipment/devices/{deviceId}：由设备处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/devices/{deviceId}", http.HandlerFunc(s.apiProjectEquipmentDevices))
		// 路由 /equipment/devices/{deviceId}/loans：由设备借用处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/devices/{deviceId}/loans", http.HandlerFunc(s.apiProjectEquipmentDeviceLoans))
		// 路由 /equipment/devices/{deviceId}/loans/{loanId}/return：由设备借用处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/devices/{deviceId}/loans/{loanId}/return", http.HandlerFunc(s.apiProjectEquipmentLoanReturn))
		// 路由 /equipment/loans：由设备借用处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/loans", http.HandlerFunc(s.apiProjectEquipmentLoans))
		// 路由 /equipment/devices/{deviceId}/repairs：由设备维修处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/devices/{deviceId}/repairs", http.HandlerFunc(s.apiProjectEquipmentDeviceRepairs))
		// 路由 /equipment/devices/{deviceId}/repairs/{repairId}/complete：由设备维修处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/devices/{deviceId}/repairs/{repairId}/complete", http.HandlerFunc(s.apiProjectEquipmentRepairComplete))
		// 路由 /equipment/repairs：由设备维修处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/repairs", http.HandlerFunc(s.apiProjectEquipmentRepairs))
		// 路由 /equipment/borrower-lookup：由设备借用人处理，并按请求方法分派查询或变更操作。
		project.Handle("/equipment/borrower-lookup", http.HandlerFunc(s.apiProjectEquipmentBorrowerLookup))
		// GET /nurse-workstation/status：查询护士工作站状态。
		project.Get("/nurse-workstation/status", http.HandlerFunc(s.apiProjectNurseWorkstationStatus))
		// GET /nurse-workstation/patients：查询护士工作站患者。
		project.Get("/nurse-workstation/patients", s.apiProjectNurseWorkstationPatients)
		// GET /nurse-workstation/statistics/departments：查询护士工作站部门统计。
		project.Get("/nurse-workstation/statistics/departments", s.apiProjectNurseWorkstationDepartmentStatistics)
		// GET /nurse-workstation/infusion-labels：查询输液标签。
		project.Get("/nurse-workstation/infusion-labels", s.apiProjectInfusionLabels)
		// PATCH /nurse-workstation/infusion-labels/{prescriptionNo}/sort：局部更新输液标签。
		project.Patch("/nurse-workstation/infusion-labels/{prescriptionNo}/sort", s.apiProjectInfusionLabelSort)
		// POST /nurse-workstation/infusion-labels/print-jobs：创建或提交输液标签打印任务。
		project.Post("/nurse-workstation/infusion-labels/print-jobs", s.apiProjectInfusionLabelPrintJobs)
		// 路由 /nurse-workstation/records/{resource}：由护士工作站记录处理，并按请求方法分派查询或变更操作。
		project.Handle("/nurse-workstation/records/{resource}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
		// 路由 /nurse-workstation/records/{resource}/{recordId}：由护士工作站记录处理，并按请求方法分派查询或变更操作。
		project.Handle("/nurse-workstation/records/{resource}/{recordId}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
		// 路由 /nurse-workstation/records/{resource}/{recordId}/{action}：由护士工作站记录处理，并按请求方法分派查询或变更操作。
		project.Handle("/nurse-workstation/records/{resource}/{recordId}/{action}", http.HandlerFunc(s.apiProjectNurseWorkstationRecords))
		// GET /doctor-workstation/status：查询医生工作站状态。
		project.Get("/doctor-workstation/status", http.HandlerFunc(s.apiProjectDoctorWorkstationStatus))
		// GET /doctor-workstation/patients：查询医生工作站患者。
		project.Get("/doctor-workstation/patients", s.apiProjectDoctorWorkstationPatients)
		// GET /doctor-workstation/order-entry/patient：查询医生医嘱录入患者。
		project.Get("/doctor-workstation/order-entry/patient", s.apiProjectDoctorOrderEntryPatient)
		// GET /doctor-workstation/order-entry/options：查询医生医嘱录入选项。
		project.Get("/doctor-workstation/order-entry/options", s.apiProjectDoctorOrderEntryOptions)
		// GET /doctor-workstation/order-entry/items：查询医生医嘱录入。
		project.Get("/doctor-workstation/order-entry/items", s.apiProjectDoctorOrderEntryItems)
		// GET /doctor-workstation/order-entry/parent-orders：查询医生医嘱。
		project.Get("/doctor-workstation/order-entry/parent-orders", s.apiProjectDoctorParentOrders)
		// 路由 /doctor-workstation/{resource}：由医生工作站记录处理，并按请求方法分派查询或变更操作。
		project.Handle("/doctor-workstation/{resource}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
		// 路由 /doctor-workstation/{resource}/{recordId}：由医生工作站记录处理，并按请求方法分派查询或变更操作。
		project.Handle("/doctor-workstation/{resource}/{recordId}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
		// 路由 /doctor-workstation/{resource}/{recordId}/{action}：由医生工作站记录处理，并按请求方法分派查询或变更操作。
		project.Handle("/doctor-workstation/{resource}/{recordId}/{action}", http.HandlerFunc(s.apiProjectDoctorWorkstationRecords))
		// 路由 /registrations/{resource}：由登记处理，并按请求方法分派查询或变更操作。
		project.Handle("/registrations/{resource}", http.HandlerFunc(s.apiProjectRegistrations))
		// 路由 /registrations/{resource}/{resourceId}：由登记处理，并按请求方法分派查询或变更操作。
		project.Handle("/registrations/{resource}/{resourceId}", http.HandlerFunc(s.apiProjectRegistrations))
		// 路由 /registrations/{resource}/{resourceId}/{subresource}：由登记处理，并按请求方法分派查询或变更操作。
		project.Handle("/registrations/{resource}/{resourceId}/{subresource}", http.HandlerFunc(s.apiProjectRegistrations))
		// 路由 /consultation-registration/consultants：由会诊登记处理，并按请求方法分派查询或变更操作。
		project.Handle("/consultation-registration/consultants", http.HandlerFunc(s.apiProjectConsultationRegistration))
		// 路由 /consultation-registration/sign：由会诊登记处理，并按请求方法分派查询或变更操作。
		project.Handle("/consultation-registration/sign", http.HandlerFunc(s.apiProjectConsultationRegistration))
	})
	router.NotFound(s.ServeHTTP)
	router.MethodNotAllowed(s.ServeHTTP)
	return router
}

// corsMiddleware 执行跨域访问，并保持调用方约定的输入、输出和错误边界。
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.writeCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recoveryMiddleware 捕获路由处理中的异常，记录包含调用栈的结构化日志，并返回统一的服务端错误响应。
func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.requestLogger(r).Error("panic handling HTTP request",
					zap.Any("panic", recovered),
					zap.String("method", r.Method),
					zap.String("path", r.URL.Path),
					zap.Stack("stack"),
				)
				s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// accessLogMiddleware 为请求生成或校验请求标识，记录状态码、耗时、响应字节数和客户端信息，并按响应级别输出结构化日志。
func (s *Server) accessLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := now()
		requestID := incomingRequestID(r.Header.Get(requestIDHeader))
		requestLogger := s.zapLogger().With(zap.String("request_id", requestID))
		ctx := logging.WithRequestID(r.Context(), requestID)
		ctx = logging.WithLogger(ctx, requestLogger)
		r = r.WithContext(ctx)
		w.Header().Set(requestIDHeader, requestID)

		response := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(response, r)

		status := response.Status()
		if status == 0 {
			status = http.StatusOK
		}
		fields := []zap.Field{
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.Int("status", status),
			zap.Duration("duration", now().Sub(startedAt)),
			zap.Int("response_bytes", response.BytesWritten()),
			zap.String("client_ip", remoteIP(r.RemoteAddr)),
			zap.String("user_agent", r.UserAgent()),
		}
		switch {
		case status >= http.StatusInternalServerError:
			requestLogger.Error("HTTP request completed", fields...)
		case status >= http.StatusBadRequest:
			requestLogger.Warn("HTTP request completed", fields...)
		default:
			requestLogger.Info("HTTP request completed", fields...)
		}
	})
}

// incomingRequestID 校验客户端请求标识仅包含允许字符且长度受限；无效时生成新的服务端请求标识。
func incomingRequestID(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && len(value) <= 128 {
		valid := true
		for _, char := range value {
			if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune("-_.:", char) {
				continue
			}
			valid = false
			break
		}
		if valid {
			return value
		}
	}
	return newRequestID()
}

// newRequestID 优先使用安全随机数生成请求标识，随机源不可用时使用时间与原子序号保证进程内不重复。
func newRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err == nil {
		return hex.EncodeToString(value[:])
	}
	return strconv.FormatInt(time.Now().UTC().UnixNano(), 36) + "-" + strconv.FormatUint(fallbackRequestID.Add(1), 36)
}

// remoteIP 从远端地址中安全提取客户端主机地址，无法拆分端口时保留原始值。
func remoteIP(remoteAddress string) string {
	remoteAddress = strings.TrimSpace(remoteAddress)
	if host, _, err := net.SplitHostPort(remoteAddress); err == nil {
		return host
	}
	return remoteAddress
}
