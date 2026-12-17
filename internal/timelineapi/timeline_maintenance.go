// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：timeline_maintenance.go
// 功能说明：负责时间轴维护相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package timelineapi

import (
	"crypto/rand"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/timelinestore"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

var (
	timelineCodePattern  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
	timelineKeyPattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
	timelineColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	timelineCodeFallback atomic.Uint64
)

// registerTimelineMaintenanceRoutes 注册时间轴维护相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerTimelineMaintenanceRoutes(project chi.Router) {
	// GET /timeline-maintenance/definitions：查询时间轴定义。
	project.Get("/timeline-maintenance/definitions", s.apiProjectTimelineDefinitions)
	// POST /timeline-maintenance/definitions：创建或提交时间轴定义。
	project.Post("/timeline-maintenance/definitions", s.apiProjectTimelineDefinitions)
	// GET /timeline-maintenance/definitions/{timelineId}：查询时间轴定义。
	project.Get("/timeline-maintenance/definitions/{timelineId}", s.apiProjectTimelineDefinition)
	// PUT /timeline-maintenance/definitions/{timelineId}：完整更新时间轴定义。
	project.Put("/timeline-maintenance/definitions/{timelineId}", s.apiProjectTimelineDefinition)
	// DELETE /timeline-maintenance/definitions/{timelineId}：删除时间轴定义。
	project.Delete("/timeline-maintenance/definitions/{timelineId}", s.apiProjectTimelineDefinition)
	// GET /timeline-maintenance/components/{timelineCode}：发布时间轴。
	project.Get("/timeline-maintenance/components/{timelineCode}", s.apiProjectPublishedTimeline)
}

// apiProjectTimelineDefinitions 处理时间轴定义接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectTimelineDefinitions(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.timelineMaintenanceRequest(w, r, authz.PermQuery)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		query, err := parseTimelineDefinitionQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		rows, err := s.store.ListTimelineDefinitions(r.Context(), projectID, query)
		if err != nil {
			s.writeTimelineMaintenanceError(w, err, "查询时间轴失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{
			"code": 200, "message": "success", "data": map[string]any{
				"rows": rows, "total": len(rows),
				"permissions": timelinePermissions(user, projectID),
			},
		})
	case http.MethodPost:
		if !s.requireTimelineMaintenancePermission(w, user, projectID, authz.PermCreate) {
			return
		}
		var input model.TimelineDefinitionInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "时间轴请求体必须是合法 JSON")
			return
		}
		// 时间轴编码属于服务端稳定标识。即使旧客户端仍提交 timelineCode，
		// 创建时也始终覆盖，避免用户输入成为业务组件的长期引用。
		input.Code = newTimelineCode()
		if err := normalizeTimelineDefinitionInput(&input, false, 0); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		created, err := s.store.CreateTimelineDefinitionAudited(r.Context(), projectID, user, input,
			timelineAuditEvent(r, "create", "新增时间轴 "+input.Code))
		if err != nil {
			s.writeTimelineMaintenanceError(w, err, "新增时间轴失败")
			return
		}
		w.Header().Set("ETag", timelineDefinitionETag(created))
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	default:
		w.Header().Set("Allow", "GET, POST")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
	}
}

// apiProjectTimelineDefinition 处理时间轴定义接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectTimelineDefinition(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.timelineMaintenanceRequest(w, r, authz.PermQuery)
	if !ok {
		return
	}
	timelineID, err := strconv.ParseInt(chi.URLParam(r, "timelineId"), 10, 64)
	if err != nil || timelineID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "时间轴 ID 无效")
		return
	}
	switch r.Method {
	case http.MethodGet:
		definition, err := s.store.TimelineDefinition(r.Context(), projectID, timelineID)
		if err != nil {
			s.writeTimelineMaintenanceError(w, err, "查询时间轴失败")
			return
		}
		w.Header().Set("ETag", timelineDefinitionETag(definition))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": definition})
	case http.MethodPut:
		if !s.requireTimelineMaintenancePermission(w, user, projectID, authz.PermUpdate) {
			return
		}
		var input model.TimelineDefinitionInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "时间轴请求体必须是合法 JSON")
			return
		}
		if err := normalizeTimelineDefinitionInput(&input, true, timelineID); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.store.UpdateTimelineDefinitionAudited(r.Context(), projectID, timelineID, user, input,
			timelineAuditEvent(r, "update", fmt.Sprintf("更新时间轴 %d", timelineID)))
		if err != nil {
			s.writeTimelineMaintenanceError(w, err, "更新时间轴失败")
			return
		}
		w.Header().Set("ETag", timelineDefinitionETag(updated))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case http.MethodDelete:
		if !s.requireTimelineMaintenancePermission(w, user, projectID, authz.PermDelete) {
			return
		}
		version, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("version")), 10, 64)
		if err != nil || version <= 0 {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除时间轴必须携带有效 version")
			return
		}
		if err := s.store.DeleteTimelineDefinitionAudited(r.Context(), projectID, timelineID, version, user,
			timelineAuditEvent(r, "delete", fmt.Sprintf("删除时间轴 %d", timelineID))); err != nil {
			s.writeTimelineMaintenanceError(w, err, "删除时间轴失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
	}
}

// apiProjectPublishedTimeline 处理时间轴接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPublishedTimeline(w http.ResponseWriter, r *http.Request) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !authz.HasAnyBusinessPermission(user, projectID, authz.PermQuery) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有当前项目的时间轴查看权限")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "timelineCode")))
	if !timelineCodePattern.MatchString(code) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "时间轴编码格式无效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "时间轴维护数据存储不可用")
		return
	}
	definition, err := s.store.PublishedTimelineDefinition(r.Context(), projectID, code)
	if err != nil {
		s.writeTimelineMaintenanceError(w, err, "查询已发布时间轴失败")
		return
	}
	etag := timelineDefinitionETag(definition)
	if strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=60")
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": definition})
}

// timelineMaintenanceRequest 执行时间轴维护请求，并保持调用方约定的输入、输出和错误边界。
func (s *Server) timelineMaintenanceRequest(
	w http.ResponseWriter,
	r *http.Request,
	requiredBit uint64,
) (int64, model.User, bool) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !s.requireTimelineMaintenancePermission(w, user, projectID, requiredBit) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "时间轴维护数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireTimelineMaintenancePermission 校验并取得时间轴维护权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireTimelineMaintenancePermission(
	w http.ResponseWriter,
	user model.User,
	projectID int64,
	requiredBit uint64,
) bool {
	if authz.HasBusinessPermission(user, projectID, model.TimelineMaintenanceModule, requiredBit) {
		return true
	}
	permission := authz.BusinessCode(projectID, model.TimelineMaintenanceModule, authz.PermissionMaskCode(requiredBit))
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有时间轴维护权限", "errorCode": "PERMISSION_DENIED",
		"projectId": projectID, "permission": permission,
	})
	return false
}

// timelinePermissions 执行时间轴权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func timelinePermissions(user model.User, projectID int64) map[string]bool {
	return map[string]bool{
		"query":  authz.HasBusinessPermission(user, projectID, model.TimelineMaintenanceModule, authz.PermQuery),
		"create": authz.HasBusinessPermission(user, projectID, model.TimelineMaintenanceModule, authz.PermCreate),
		"update": authz.HasBusinessPermission(user, projectID, model.TimelineMaintenanceModule, authz.PermUpdate),
		"delete": authz.HasBusinessPermission(user, projectID, model.TimelineMaintenanceModule, authz.PermDelete),
	}
}

// parseTimelineDefinitionQuery 解析时间轴定义查询，并保持调用方约定的输入、输出和错误边界。
func parseTimelineDefinitionQuery(r *http.Request) (model.TimelineDefinitionQuery, error) {
	query := model.TimelineDefinitionQuery{
		Keyword: strings.TrimSpace(r.URL.Query().Get("keyword")),
		Status:  strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status"))),
	}
	if utf8.RuneCountInString(query.Keyword) > 100 {
		return model.TimelineDefinitionQuery{}, errors.New("keyword 不能超过 100 个字符")
	}
	if query.Status != "" && !validTimelineStatus(query.Status) {
		return model.TimelineDefinitionQuery{}, errors.New("status 必须为 DRAFT、PUBLISHED 或 DISABLED")
	}
	return query, nil
}

// normalizeTimelineDefinitionInput 归一化时间轴定义输入，并保持调用方约定的输入、输出和错误边界。
func normalizeTimelineDefinitionInput(input *model.TimelineDefinitionInput, updating bool, timelineID int64) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Status = strings.ToUpper(strings.TrimSpace(input.Status))
	if updating {
		if input.ID != 0 && input.ID != timelineID {
			return errors.New("URL 与请求体中的时间轴 ID 不一致")
		}
		input.ID = timelineID
		// 编码创建后不可修改；存储层同样不会更新 timeline_code。
		input.Code = ""
		if input.Version <= 0 {
			return errors.New("更新时间轴必须携带有效 version")
		}
	} else {
		input.ID = 0
		input.Version = 0
		input.Code = strings.ToUpper(strings.TrimSpace(input.Code))
	}
	if !updating && !timelineCodePattern.MatchString(input.Code) {
		return errors.New("timelineCode 必须以字母开头，仅包含大写字母、数字和下划线")
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 120 {
		return errors.New("timelineName 不能为空且不能超过 120 个字符")
	}
	if utf8.RuneCountInString(input.Description) > 500 {
		return errors.New("description 不能超过 500 个字符")
	}
	if !validTimelineStatus(input.Status) {
		return errors.New("status 必须为 DRAFT、PUBLISHED 或 DISABLED")
	}
	if len(input.Stages) == 0 || len(input.Stages) > 12 {
		return errors.New("时间轴必须包含 1 至 12 个阶段")
	}
	stageKeys := make(map[string]bool, len(input.Stages))
	nodeKeys := make(map[string]bool)
	totalNodes := 0
	for stageIndex := range input.Stages {
		stage := &input.Stages[stageIndex]
		stage.ID = strings.TrimSpace(stage.ID)
		stage.Name = strings.TrimSpace(stage.Name)
		stage.Color = strings.ToUpper(strings.TrimSpace(stage.Color))
		stage.DurationLabel = strings.TrimSpace(stage.DurationLabel)
		stage.SortOrder = stageIndex + 1
		if !timelineKeyPattern.MatchString(stage.ID) || stageKeys[stage.ID] {
			return fmt.Errorf("第 %d 个阶段的 stageId 无效或重复", stageIndex+1)
		}
		stageKeys[stage.ID] = true
		if stage.Name == "" || utf8.RuneCountInString(stage.Name) > 80 {
			return fmt.Errorf("第 %d 个阶段名称不能为空且不能超过 80 个字符", stageIndex+1)
		}
		if !timelineColorPattern.MatchString(stage.Color) {
			return fmt.Errorf("第 %d 个阶段颜色必须使用 #RRGGBB 格式", stageIndex+1)
		}
		if utf8.RuneCountInString(stage.DurationLabel) > 40 {
			return fmt.Errorf("第 %d 个阶段的时限说明不能超过 40 个字符", stageIndex+1)
		}
		if err := validateTimelineStageMinutes(*stage); err != nil {
			return fmt.Errorf("第 %d 个阶段：%w", stageIndex+1, err)
		}
		if len(stage.Nodes) == 0 || len(stage.Nodes) > 40 {
			return fmt.Errorf("第 %d 个阶段必须包含 1 至 40 个节点", stageIndex+1)
		}
		totalNodes += len(stage.Nodes)
		for nodeIndex := range stage.Nodes {
			node := &stage.Nodes[nodeIndex]
			node.ID = strings.TrimSpace(node.ID)
			node.Code = strings.ToUpper(strings.TrimSpace(node.Code))
			node.Name = strings.TrimSpace(node.Name)
			node.Description = strings.TrimSpace(node.Description)
			node.SortOrder = nodeIndex + 1
			if !timelineKeyPattern.MatchString(node.ID) || nodeKeys[node.ID] {
				return fmt.Errorf("第 %d 个阶段第 %d 个节点的 nodeId 无效或重复", stageIndex+1, nodeIndex+1)
			}
			nodeKeys[node.ID] = true
			if utf8.RuneCountInString(node.Code) > 32 {
				return fmt.Errorf("节点 %s 的 nodeCode 不能超过 32 个字符", node.ID)
			}
			if node.Name == "" || utf8.RuneCountInString(node.Name) > 120 {
				return fmt.Errorf("节点 %s 名称不能为空且不能超过 120 个字符", node.ID)
			}
			if utf8.RuneCountInString(node.Description) > 300 {
				return fmt.Errorf("节点 %s 的说明不能超过 300 个字符", node.ID)
			}
		}
	}
	if totalNodes > 120 {
		return errors.New("单个时间轴最多包含 120 个节点")
	}
	return nil
}

// newTimelineCode 生成只由后端持有的稳定编码。时间片便于排查，随机后缀避免多实例并发冲突。
func newTimelineCode() string {
	timestamp := now().UTC().Format("20060102T150405")
	var suffix [5]byte
	if _, err := rand.Read(suffix[:]); err == nil {
		return "TL_" + timestamp + "_" + strings.ToUpper(hex.EncodeToString(suffix[:]))
	}
	return fmt.Sprintf("TL_%s_%010X", timestamp, timelineCodeFallback.Add(1))
}

// validateTimelineStageMinutes 校验时间轴，并保持调用方约定的输入、输出和错误边界。
func validateTimelineStageMinutes(stage model.TimelineStage) error {
	if stage.MinMinutes != nil && (*stage.MinMinutes < 0 || *stage.MinMinutes > 1440) {
		return errors.New("minMinutes 必须在 0 到 1440 之间")
	}
	if stage.MaxMinutes != nil && (*stage.MaxMinutes < 0 || *stage.MaxMinutes > 1440) {
		return errors.New("maxMinutes 必须在 0 到 1440 之间")
	}
	if stage.MinMinutes != nil && stage.MaxMinutes != nil && *stage.MaxMinutes < *stage.MinMinutes {
		return errors.New("maxMinutes 不能小于 minMinutes")
	}
	return nil
}

// validTimelineStatus 执行时间轴状态，并保持调用方约定的输入、输出和错误边界。
func validTimelineStatus(status string) bool {
	return status == model.TimelineStatusDraft ||
		status == model.TimelineStatusPublished ||
		status == model.TimelineStatusDisabled
}

// timelineDefinitionETag 执行时间轴定义，并保持调用方约定的输入、输出和错误边界。
func timelineDefinitionETag(definition model.TimelineDefinition) string {
	return fmt.Sprintf(`W/"timeline-%d-v%d"`, definition.ID, definition.Version)
}

// timelineAuditEvent 执行时间轴审计事件，并保持调用方约定的输入、输出和错误边界。
func timelineAuditEvent(r *http.Request, action, detail string) model.TimelineAuditEvent {
	return model.TimelineAuditEvent{
		Module: model.TimelineMaintenanceModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

// writeTimelineMaintenanceError 写入时间轴维护错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeTimelineMaintenanceError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "TIMELINE_NOT_FOUND", "时间轴不存在")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "时间轴已被其他用户更新，请刷新后重试")
	case errors.Is(err, timelinestore.ErrTimelineCodeExists):
		s.writeAPIError(w, http.StatusConflict, "TIMELINE_CODE_EXISTS", "当前项目已存在相同的时间轴编码")
	default:
		s.zapLogger().Error("timeline maintenance store operation", zap.Error(err))
		s.writeAPIError(w, http.StatusInternalServerError, "TIMELINE_DATA_SOURCE_ERROR", fallback)
	}
}
