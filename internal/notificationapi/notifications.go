// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：notifications.go
// 功能说明：负责通知相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package notificationapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/notificationstore"
)

type notificationMaintenanceRequest struct {
	RecipientUserID int64  `json:"recipientUserId"`
	Category        string `json:"category"`
	Severity        string `json:"severity"`
	Title           string `json:"title"`
	Content         string `json:"content"`
	TargetURL       string `json:"targetUrl"`
	SourceType      string `json:"sourceType"`
	SourceID        string `json:"sourceId"`
	OccurredAt      string `json:"occurredAt"`
	Version         int64  `json:"version,omitempty"`
}

type notificationBroker struct {
	mu          sync.Mutex
	subscribers map[int64]map[chan struct{}]struct{}
}

// newNotificationBroker 创建通知，并保持调用方约定的输入、输出和错误边界。
func newNotificationBroker() *notificationBroker {
	return &notificationBroker{subscribers: make(map[int64]map[chan struct{}]struct{})}
}

// registerNotificationMaintenanceRoutes 注册通知维护相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerNotificationMaintenanceRoutes(project chi.Router) {
	// GET /notifications：查询通知。
	project.Get("/notifications", s.apiProjectNotifications)
	// POST /notifications：创建或提交通知。
	project.Post("/notifications", s.apiProjectNotifications)
	// GET /notifications/{notificationId}：查询通知。
	project.Get("/notifications/{notificationId}", s.apiProjectNotification)
	// PUT /notifications/{notificationId}：完整更新通知。
	project.Put("/notifications/{notificationId}", s.apiProjectNotification)
	// DELETE /notifications/{notificationId}：删除通知。
	project.Delete("/notifications/{notificationId}", s.apiProjectNotification)
}

// apiProjectNotifications 处理通知接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNotifications(w http.ResponseWriter, r *http.Request) {
	required := authz.PermQuery
	if r.Method == http.MethodPost {
		required = authz.PermCreate
	}
	projectID, user, ok := s.notificationMaintenanceContext(w, r, required)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		query, err := notificationMaintenanceQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.store.ListProjectNotifications(r.Context(), projectID, query)
		if err != nil {
			s.writeNotificationMaintenanceError(w, err, "查询消息通知失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
			"permissions": notificationMaintenancePermissions(user, projectID),
		}})
		return
	}
	var request notificationMaintenanceRequest
	if err := decodeStrictJSON(r, &request); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input, err := request.notificationInput(projectID)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CreateNotificationAudited(r.Context(), projectID, user, input,
		notificationMaintenanceAuditEvent(r, "create", "创建消息通知"))
	if err != nil {
		s.writeNotificationMaintenanceError(w, err, "创建消息通知失败")
		return
	}
	s.broker.publish(created.RecipientUserID)
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
}

// apiProjectNotification 处理通知接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNotification(w http.ResponseWriter, r *http.Request) {
	required := notificationMaintenanceMethodPermission(r.Method)
	if required == 0 {
		w.Header().Set("Allow", "GET, PUT, DELETE")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	projectID, user, ok := s.notificationMaintenanceContext(w, r, required)
	if !ok {
		return
	}
	notificationID, err := strconv.ParseInt(chi.URLParam(r, "notificationId"), 10, 64)
	if err != nil || notificationID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "通知 ID 无效")
		return
	}
	if r.Method == http.MethodGet {
		value, err := s.store.GetProjectNotification(r.Context(), projectID, notificationID)
		if err != nil {
			s.writeNotificationMaintenanceError(w, err, "查询消息通知失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
		return
	}
	if r.Method == http.MethodDelete {
		version, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("version")), 10, 64)
		if err != nil || version <= 0 {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		recipientUserID, err := s.store.DeleteNotificationAudited(r.Context(), projectID, notificationID, version, user,
			notificationMaintenanceAuditEvent(r, "delete", "删除消息通知"))
		if err != nil {
			s.writeNotificationMaintenanceError(w, err, "删除消息通知失败")
			return
		}
		s.broker.publish(recipientUserID)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "删除成功", "data": map[string]any{"notificationId": notificationID}})
		return
	}
	var request notificationMaintenanceRequest
	if err := decodeStrictJSON(r, &request); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if request.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "修改必须携带有效 version")
		return
	}
	input, err := request.notificationInput(projectID)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	updated, oldRecipientID, err := s.store.UpdateNotificationAudited(r.Context(), projectID, notificationID, request.Version, user, input,
		notificationMaintenanceAuditEvent(r, "update", "修改消息通知"))
	if err != nil {
		s.writeNotificationMaintenanceError(w, err, "修改消息通知失败")
		return
	}
	s.broker.publish(oldRecipientID)
	if updated.RecipientUserID != oldRecipientID {
		s.broker.publish(updated.RecipientUserID)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": updated})
}

// subscribe 为指定用户注册带单元素缓冲的更新通道，并返回幂等清理所需的注销函数。
func (b *notificationBroker) subscribe(userID int64) (<-chan struct{}, func()) {
	updates := make(chan struct{}, 1)
	if b == nil {
		return updates, func() {}
	}
	b.mu.Lock()
	if b.subscribers[userID] == nil {
		b.subscribers[userID] = make(map[chan struct{}]struct{})
	}
	b.subscribers[userID][updates] = struct{}{}
	b.mu.Unlock()
	return updates, func() {
		b.mu.Lock()
		delete(b.subscribers[userID], updates)
		if len(b.subscribers[userID]) == 0 {
			delete(b.subscribers, userID)
		}
		b.mu.Unlock()
		close(updates)
	}
}

// publish 在互斥保护下向用户的所有订阅者非阻塞通知；缓冲区已有信号时合并重复更新，避免写操作被慢客户端拖住。
func (b *notificationBroker) publish(userID int64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for updates := range b.subscribers[userID] {
		select {
		case updates <- struct{}{}:
		default:
		}
	}
}

// apiNotifications 处理通知接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiNotifications(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "消息通知数据存储不可用")
		return
	}
	query, err := notificationQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListNotifications(r.Context(), user.ID, query)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询通知失败")
		return
	}
	summary, err := s.store.NotificationSummary(r.Context(), user.ID)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询未读通知失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
		"unreadTotal": summary.UnreadTotal, "criticalUnread": summary.CriticalUnread, "categoryCounts": summary.CategoryCounts,
	}})
}

// apiNotificationRead 处理通知接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiNotificationRead(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "消息通知数据存储不可用")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "notificationId"), 10, 64)
	if err != nil || id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "通知 ID 无效")
		return
	}
	if err := s.store.MarkNotificationRead(r.Context(), user.ID, id); errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "通知不存在")
		return
	} else if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "更新通知状态失败")
		return
	}
	s.broker.publish(user.ID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

// apiNotificationsReadAll 处理通知接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiNotificationsReadAll(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "消息通知数据存储不可用")
		return
	}
	affected, err := s.store.MarkAllNotificationsRead(r.Context(), user.ID)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "更新通知状态失败")
		return
	}
	s.broker.publish(user.ID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{"affected": affected}})
}

// apiNotificationStream 处理通知事件流接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiNotificationStream(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "消息通知数据存储不可用")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeAPIError(w, http.StatusInternalServerError, "STREAM_UNAVAILABLE", "当前服务不支持消息推送")
		return
	}
	// SSE 长连接清除服务端 WriteTimeout 截止时间。
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprint(w, "retry: 5000\n\n")
	flusher.Flush()

	updates, unsubscribe := s.broker.subscribe(user.ID)
	defer unsubscribe()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	lastPayload := ""
	sendSummary := func(force bool) bool {
		summary, err := s.store.NotificationSummary(r.Context(), user.ID)
		if err != nil {
			return true
		}
		payload, err := json.Marshal(summary)
		if err != nil {
			return true
		}
		if !force && string(payload) == lastPayload {
			_, err = fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
			return err == nil
		}
		lastPayload = string(payload)
		if _, err := fmt.Fprintf(w, "event: notification-summary\ndata: %s\n\n", payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !sendSummary(true) {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case _, open := <-updates:
			if !open || !sendSummary(true) {
				return
			}
		case <-ticker.C:
			if !sendSummary(false) {
				return
			}
		}
	}
}

// createUserNotification 创建用户通知，并保持调用方约定的输入、输出和错误边界。
func (s *Server) createUserNotification(ctx context.Context, input model.NotificationCreateInput) (model.Notification, error) {
	if s.store == nil {
		return model.Notification{}, errors.New("notification store is unavailable")
	}
	value, err := s.store.CreateNotification(ctx, input)
	if err == nil {
		s.broker.publish(input.RecipientUserID)
	}
	return value, err
}

// notificationQuery 执行通知查询，并保持调用方约定的输入、输出和错误边界。
func notificationQuery(r *http.Request) (model.NotificationQuery, error) {
	pageNum, pageSize := 1, 30
	var err error
	if raw := strings.TrimSpace(r.URL.Query().Get("pageNum")); raw != "" {
		pageNum, err = strconv.Atoi(raw)
		if err != nil || pageNum <= 0 {
			return model.NotificationQuery{}, errors.New("pageNum 无效")
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("pageSize")); raw != "" {
		pageSize, err = strconv.Atoi(raw)
		if err != nil || pageSize <= 0 || pageSize > 100 {
			return model.NotificationQuery{}, errors.New("pageSize 无效")
		}
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status == "" {
		status = "unread"
	}
	if status != "unread" && status != "all" {
		return model.NotificationQuery{}, errors.New("status 必须是 unread 或 all")
	}
	category := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("category")))
	if category != "" && !model.ValidNotificationCategory(category) {
		return model.NotificationQuery{}, errors.New("通知分类无效")
	}
	return model.NotificationQuery{UnreadOnly: status == "unread", Category: category, PageNum: pageNum, PageSize: pageSize}, nil
}

// notificationMaintenanceQuery 执行通知维护查询，并保持调用方约定的输入、输出和错误边界。
func notificationMaintenanceQuery(r *http.Request) (model.NotificationMaintenanceQuery, error) {
	query := model.NotificationMaintenanceQuery{PageNum: 1, PageSize: 20, Status: model.NotificationStatusActive}
	var err error
	if raw := strings.TrimSpace(r.URL.Query().Get("pageNum")); raw != "" {
		query.PageNum, err = strconv.Atoi(raw)
		if err != nil || query.PageNum <= 0 {
			return model.NotificationMaintenanceQuery{}, errors.New("pageNum 无效")
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("pageSize")); raw != "" {
		query.PageSize, err = strconv.Atoi(raw)
		if err != nil || query.PageSize <= 0 || query.PageSize > 100 {
			return model.NotificationMaintenanceQuery{}, errors.New("pageSize 必须在 1 至 100 之间")
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("recipientUserId")); raw != "" {
		query.RecipientUserID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || query.RecipientUserID <= 0 {
			return model.NotificationMaintenanceQuery{}, errors.New("recipientUserId 无效")
		}
	}
	query.Category = strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("category")))
	if query.Category != "" && !model.ValidNotificationCategory(query.Category) {
		return model.NotificationMaintenanceQuery{}, errors.New("通知分类无效")
	}
	query.Severity = strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("severity")))
	if query.Severity != "" && !model.ValidNotificationSeverity(query.Severity) {
		return model.NotificationMaintenanceQuery{}, errors.New("通知级别无效")
	}
	query.Status = strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
	if query.Status == "" {
		query.Status = model.NotificationStatusActive
	}
	if query.Status != "ALL" && !model.ValidNotificationStatus(query.Status) {
		return model.NotificationMaintenanceQuery{}, errors.New("status 必须是 ACTIVE、DELETED 或 ALL")
	}
	query.Keyword = strings.TrimSpace(r.URL.Query().Get("keyword"))
	if len(query.Keyword) > 100 {
		return model.NotificationMaintenanceQuery{}, errors.New("keyword 长度不能超过 100")
	}
	return query, nil
}

// notificationInput 执行通知输入，并保持调用方约定的输入、输出和错误边界。
func (request notificationMaintenanceRequest) notificationInput(projectID int64) (model.NotificationCreateInput, error) {
	occurredAt, err := notificationOccurredAt(request.OccurredAt)
	if err != nil {
		return model.NotificationCreateInput{}, err
	}
	return model.NotificationCreateInput{
		ProjectID: projectID, RecipientUserID: request.RecipientUserID,
		Category: request.Category, Severity: request.Severity, Title: request.Title, Content: request.Content,
		TargetURL: request.TargetURL, SourceType: request.SourceType, SourceID: request.SourceID, OccurredAt: occurredAt,
	}, nil
}

// notificationOccurredAt 执行通知，并保持调用方约定的输入、输出和错误边界。
func notificationOccurredAt(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("occurredAt 必须使用 YYYY-MM-DD HH:mm:ss 或 RFC3339")
}

// notificationMaintenanceContext 执行通知维护上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) notificationMaintenanceContext(w http.ResponseWriter, r *http.Request, required uint64) (int64, model.User, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !s.requireNotificationMaintenancePermission(w, user, projectID, required) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "消息通知数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireNotificationMaintenancePermission 校验并取得通知维护权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireNotificationMaintenancePermission(w http.ResponseWriter, user model.User, projectID int64, required uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.NotificationManagementModule, required) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有该项目的消息通知维护权限", "msg": "没有该项目的消息通知维护权限",
		"errorCode": "PERMISSION_DENIED", "projectId": projectID,
		"permission": authz.BusinessCode(projectID, model.NotificationManagementModule, authz.PermissionMaskCode(required)),
	})
	return false
}

// notificationMaintenanceMethodPermission 执行通知维护权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func notificationMaintenanceMethodPermission(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPut:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

// notificationMaintenancePermissions 执行通知维护权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func notificationMaintenancePermissions(user model.User, projectID int64) map[string]bool {
	return map[string]bool{
		"query":  authz.HasBusinessPermission(user, projectID, model.NotificationManagementModule, authz.PermQuery),
		"create": authz.HasBusinessPermission(user, projectID, model.NotificationManagementModule, authz.PermCreate),
		"update": authz.HasBusinessPermission(user, projectID, model.NotificationManagementModule, authz.PermUpdate),
		"delete": authz.HasBusinessPermission(user, projectID, model.NotificationManagementModule, authz.PermDelete),
	}
}

// notificationMaintenanceAuditEvent 执行通知维护审计事件，并保持调用方约定的输入、输出和错误边界。
func notificationMaintenanceAuditEvent(r *http.Request, action, detail string) model.NotificationAuditEvent {
	return model.NotificationAuditEvent{
		Module: model.NotificationManagementModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

// writeNotificationMaintenanceError 写入通知维护错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeNotificationMaintenanceError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, notificationstore.ErrNotificationInvalidInput):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "消息通知字段无效")
	case errors.Is(err, notificationstore.ErrNotificationRecipientUnavailable):
		s.writeAPIError(w, http.StatusBadRequest, "RECIPIENT_UNAVAILABLE", "接收人不是当前项目的有效用户")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "消息已存在或已被其他用户修改，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "消息通知不存在")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
