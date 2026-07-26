package httpapi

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

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

type notificationBroker struct {
	mu          sync.Mutex
	subscribers map[int64]map[chan struct{}]struct{}
}

func newNotificationBroker() *notificationBroker {
	return &notificationBroker{subscribers: make(map[int64]map[chan struct{}]struct{})}
}

func (b *notificationBroker) subscribe(userID int64) (<-chan struct{}, func()) {
	updates := make(chan struct{}, 1)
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

func (b *notificationBroker) publish(userID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for updates := range b.subscribers[userID] {
		select {
		case updates <- struct{}{}:
		default:
		}
	}
}

func (s *Server) apiNotifications(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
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

func (s *Server) apiNotificationRead(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "notificationId"), 10, 64)
	if err != nil || id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "通知 ID 无效")
		return
	}
	if err := s.store.MarkNotificationRead(r.Context(), user.ID, id); errors.Is(err, store.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "通知不存在")
		return
	} else if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "更新通知状态失败")
		return
	}
	s.notificationBroker.publish(user.ID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

func (s *Server) apiNotificationsReadAll(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	affected, err := s.store.MarkAllNotificationsRead(r.Context(), user.ID)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "更新通知状态失败")
		return
	}
	s.notificationBroker.publish(user.ID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{"affected": affected}})
}

func (s *Server) apiNotificationStream(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "UNAUTHORIZED", "登录已失效")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeAPIError(w, http.StatusInternalServerError, "STREAM_UNAVAILABLE", "当前服务不支持消息推送")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprint(w, "retry: 5000\n\n")
	flusher.Flush()

	updates, unsubscribe := s.notificationBroker.subscribe(user.ID)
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

func (s *Server) createUserNotification(ctx context.Context, input model.NotificationCreateInput) (model.Notification, error) {
	value, err := s.store.CreateNotification(ctx, input)
	if err == nil {
		s.notificationBroker.publish(input.RecipientUserID)
	}
	return value, err
}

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
