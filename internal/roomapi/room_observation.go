// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：room_observation.go
// 功能说明：负责抢救留观相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package roomapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/roomstore"
)

// registerRoomObservationRoutes 注册抢救留观相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerRoomObservationRoutes(project chi.Router) {
	// GET /room-observation/patients：查询抢救留观患者。
	project.Get("/room-observation/patients", s.apiProjectRoomObservationPatients)
	// GET /room-observation/beds：查询抢救留观床位。
	project.Get("/room-observation/beds", s.apiProjectRoomObservationBeds)
	// POST /room-observation/beds：创建抢救留观床位。
	project.Post("/room-observation/beds", s.apiProjectRoomObservationBedCreate)
	// PUT /room-observation/beds/{bedId}：更新抢救留观床位。
	project.Put("/room-observation/beds/{bedId}", s.apiProjectRoomObservationBedUpdate)
	// DELETE /room-observation/beds/{bedId}：删除抢救留观床位。
	project.Delete("/room-observation/beds/{bedId}", s.apiProjectRoomObservationBedDelete)
	// GET /room-observation/waiting-patients：查询抢救留观患者。
	project.Get("/room-observation/waiting-patients", s.apiProjectRoomObservationWaitingPatients)
	// PUT /room-observation/beds/{bedId}/assignment：完整更新抢救留观患者。
	project.Put("/room-observation/beds/{bedId}/assignment", s.apiProjectRoomObservationMovePatient)
	// DELETE /room-observation/beds/{bedId}/assignment：删除抢救留观床位。
	project.Delete("/room-observation/beds/{bedId}/assignment", s.apiProjectRoomObservationClearBed)
}

// apiProjectRoomObservationBedCreate 处理抢救留观床位接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationBedCreate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermCreate)
	if !ok {
		return
	}
	var input model.RoomObservationBedInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input.Normalize()
	if err := model.ValidateRoomObservationBedInput(input, false); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", roomObservationValidationMessage(err))
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	bed, err := s.store.CreateRoomObservationBedAudited(r.Context(), projectID, user, input,
		roomObservationAuditEvent(r, "create_bed", fmt.Sprintf("新增留观床位 %s", input.BedNum)))
	if err != nil {
		s.writeRoomObservationError(w, err, "新增留观床位失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": bed})
}

// apiProjectRoomObservationBedUpdate 处理抢救留观床位接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationBedUpdate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	bedID, ok := roomObservationBedID(w, r, s)
	if !ok {
		return
	}
	var input model.RoomObservationBedInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input.Normalize()
	if err := model.ValidateRoomObservationBedInput(input, true); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", roomObservationValidationMessage(err))
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	bed, err := s.store.UpdateRoomObservationBedAudited(r.Context(), projectID, bedID, user, input,
		roomObservationAuditEvent(r, "update_bed", fmt.Sprintf("更新留观床位 %d", bedID)))
	if err != nil {
		s.writeRoomObservationError(w, err, "更新留观床位失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": bed})
}

// apiProjectRoomObservationBedDelete 处理抢救留观床位接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationBedDelete(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermDelete)
	if !ok {
		return
	}
	bedID, ok := roomObservationBedID(w, r, s)
	if !ok {
		return
	}
	version, err := requiredVersion(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除床位必须携带有效 version")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	if err := s.store.DeleteRoomObservationBedAudited(r.Context(), projectID, bedID, version, user,
		roomObservationAuditEvent(r, "delete_bed", fmt.Sprintf("删除留观床位 %d", bedID))); err != nil {
		s.writeRoomObservationError(w, err, "删除留观床位失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiProjectRoomObservationPatients 处理抢救留观患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationPatients(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	query, err := parseRoomObservationPatientQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if s.patientStore == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	page, err := s.patientStore.ListPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writeRoomObservationError(w, err, "查询留观患者失败")
		return
	}
	s.writeJSON(w, http.StatusOK, patientListResponse(page))
}

// apiProjectRoomObservationBeds 处理抢救留观床位接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationBeds(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	inBed, err := parseRoomObservationInBed(r.URL.Query().Get("inBed"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	beds, err := s.store.ListRoomObservationBeds(r.Context(), projectID, user, model.RoomObservationBedListQuery{InBed: inBed})
	if err != nil {
		s.writeRoomObservationError(w, err, "查询留观床位失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": beds, "total": len(beds),
	})
}

// apiProjectRoomObservationWaitingPatients 处理抢救留观患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationWaitingPatients(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	query, err := parseRoomObservationPatientQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if query.CstDspCod != "" && query.CstDspCod != "6" && query.CstDspCod != "11" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "待分配患者类型仅支持 6 或 11")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	page, err := s.store.ListRoomObservationWaitingPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writeRoomObservationError(w, err, "查询待分配患者失败")
		return
	}
	s.writeJSON(w, http.StatusOK, patientListResponse(page))
}

// apiProjectRoomObservationMovePatient 处理抢救留观患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationMovePatient(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	newBedID, ok := roomObservationBedID(w, r, s)
	if !ok {
		return
	}
	var input model.RoomObservationMoveInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if input.NewBedID != 0 && input.NewBedID != newBedID {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "newBedId 必须与路径床位 ID 一致")
		return
	}
	input.NewBedID = newBedID
	if err := model.ValidateRoomObservationMove(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", roomObservationValidationMessage(err))
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	result, err := s.store.MoveRoomObservationPatient(r.Context(), projectID, user, input,
		roomObservationAuditEvent(r, "move", fmt.Sprintf("调配患者 %d 的留观床位", input.EmgSeq)))
	if err != nil {
		s.writeRoomObservationError(w, err, "调配留观床位失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": result})
}

// apiProjectRoomObservationClearBed 处理抢救留观床位接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRoomObservationClearBed(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.roomObservationRequestContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	bedID, ok := roomObservationBedID(w, r, s)
	if !ok {
		return
	}
	var input model.RoomObservationClearInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if input.BedID != 0 && input.BedID != bedID {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "bedId 必须与路径床位 ID 一致")
		return
	}
	input.BedID = bedID
	if err := model.ValidateRoomObservationClear(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", roomObservationValidationMessage(err))
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "抢救留观数据存储不可用")
		return
	}
	result, err := s.store.ClearRoomObservationBed(r.Context(), projectID, user, input,
		roomObservationAuditEvent(r, "clear", fmt.Sprintf("清空患者 %d 的留观床位", input.EmgSeq)))
	if err != nil {
		s.writeRoomObservationError(w, err, "清空留观床位失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": result})
}

// roomObservationRequestContext 执行抢救留观请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) roomObservationRequestContext(w http.ResponseWriter, r *http.Request, roomPermission uint64) (int64, model.User, bool) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !s.requireRoomObservationPermissions(w, user, projectID, roomPermission) {
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireRoomObservationPermissions 校验并取得抢救留观权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireRoomObservationPermissions(w http.ResponseWriter, user model.User, projectID int64, roomPermission uint64) bool {
	if !authz.HasBusinessPermission(user, projectID, model.RoomObservationPermissionModule, roomPermission) {
		permission := authz.BusinessCode(projectID, model.RoomObservationPermissionModule, authz.PermissionMaskCode(roomPermission))
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该项目留观病区操作权限", "msg": "没有该项目留观病区操作权限",
			"errorCode": "PERMISSION_DENIED", "projectId": projectID, "permission": permission,
		})
		return false
	}
	if !authz.HasBusinessPermission(user, projectID, patientModuleCode, authz.PermQuery) {
		permission := authz.BusinessCode(projectID, patientModuleCode, authz.PermissionMaskCode(authz.PermQuery))
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该项目患者数据查询权限", "msg": "没有该项目患者数据查询权限",
			"errorCode": "PATIENT_PERMISSION_DENIED", "projectId": projectID, "permission": permission,
		})
		return false
	}
	return true
}

// parseRoomObservationPatientQuery 解析抢救留观患者查询，并保持调用方约定的输入、输出和错误边界。
func parseRoomObservationPatientQuery(r *http.Request) (model.PatientListQuery, error) {
	values := r.URL.Query()
	query := patientQueryFromValues(values)
	pageNum, err := positiveRoomObservationPageValue(firstValue(values, "pageNum", "page", "pageNo"), 1, 0)
	if err != nil {
		return model.PatientListQuery{}, fmt.Errorf("pageNum %w", err)
	}
	pageSize, err := positiveRoomObservationPageValue(firstValue(values, "pageSize", "limit"), 20, 100)
	if err != nil {
		return model.PatientListQuery{}, fmt.Errorf("pageSize %w", err)
	}
	query.PageNum = pageNum
	query.PageSize = pageSize

	var start, end time.Time
	if query.StartTime != "" {
		start, err = time.Parse("2006-01-02", query.StartTime)
		if err != nil {
			return model.PatientListQuery{}, errors.New("startTime 必须使用 YYYY-MM-DD 格式")
		}
	}
	if query.EndTime != "" {
		end, err = time.Parse("2006-01-02", query.EndTime)
		if err != nil {
			return model.PatientListQuery{}, errors.New("endTime 必须使用 YYYY-MM-DD 格式")
		}
	}
	if !start.IsZero() && !end.IsZero() {
		if end.Before(start) {
			return model.PatientListQuery{}, errors.New("endTime 不能早于 startTime")
		}
		if end.Sub(start) > 366*24*time.Hour {
			return model.PatientListQuery{}, errors.New("单次患者查询最多支持 367 天")
		}
	}
	return query, nil
}

// positiveRoomObservationPageValue 执行抢救留观页面，并保持调用方约定的输入、输出和错误边界。
func positiveRoomObservationPageValue(value string, fallback, maximum int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 || (maximum > 0 && parsed > maximum) {
		if maximum > 0 {
			return 0, fmt.Errorf("必须是 1-%d 的整数", maximum)
		}
		return 0, errors.New("必须是正整数")
	}
	return parsed, nil
}

// parseRoomObservationInBed 解析抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func parseRoomObservationInBed(value string) (bool, error) {
	switch strings.TrimSpace(value) {
	case "", "2":
		return false, nil
	case "1":
		return true, nil
	default:
		return false, errors.New("inBed 仅支持 1（仅在床）或 2（全部）")
	}
}

// roomObservationBedID 执行抢救留观床位标识，并保持调用方约定的输入、输出和错误边界。
func roomObservationBedID(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	bedID, err := strconv.ParseInt(chi.URLParam(r, "bedId"), 10, 64)
	if err != nil || bedID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "床位 ID 无效")
		return 0, false
	}
	return bedID, true
}

// roomObservationAuditEvent 执行抢救留观审计事件，并保持调用方约定的输入、输出和错误边界。
func roomObservationAuditEvent(r *http.Request, action, detail string) model.RoomObservationAuditEvent {
	return model.RoomObservationAuditEvent{
		Module: model.RoomObservationPermissionModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

// roomObservationValidationMessage 执行抢救留观消息，并保持调用方约定的输入、输出和错误边界。
func roomObservationValidationMessage(err error) string {
	message := err.Error()
	replacements := map[string]string{
		"bedNum is required":                               "床位号不能为空",
		"bedNum must not exceed 64 characters":             "床位号不能超过 64 个字符",
		"bedPlace must not exceed 150 characters":          "床位位置不能超过 150 个字符",
		"orderNum must not be negative":                    "床位顺序号不能小于 0",
		"version must be positive":                         "更新床位必须携带有效 version",
		"oldBedId, newBedId and emgSeq must be positive":   "oldBedId、newBedId 和 emgSeq 必须是正整数",
		"oldBedId and newBedId must be different":          "原床位和目标床位不能相同",
		"oldBedVersion and newBedVersion must be positive": "换床必须携带两个床位的有效 version",
		"bedId, emgSeq and version must be positive":       "清床必须携带有效 bedId、emgSeq 和 version",
	}
	if translated := replacements[message]; translated != "" {
		return translated
	}
	if strings.HasPrefix(message, "unsupported bed type") {
		return "床位类型仅支持 290（留观）、291（抢救）、292（复苏）或 293（发热留观）"
	}
	return message
}

// writeRoomObservationError 写入抢救留观错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeRoomObservationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, roomstore.ErrRoomObservationBedExists):
		s.writeAPIError(w, http.StatusConflict, "BED_ALREADY_EXISTS", "当前病区已存在相同床位号")
	case errors.Is(err, roomstore.ErrRoomObservationBedOccupied):
		s.writeAPIError(w, http.StatusConflict, "BED_OCCUPIED", "床位正在使用，不能修改床号、病区或删除床位")
	case errors.Is(err, roomstore.ErrRoomObservationBedTypeMismatch):
		s.writeAPIError(w, http.StatusBadRequest, "BED_TYPE_MISMATCH", "仅允许在同一病区床型内调配床位")
	case errors.Is(err, roomstore.ErrRoomObservationPatientMismatch):
		s.writeAPIError(w, http.StatusConflict, "BED_ASSIGNMENT_CHANGED", "床位患者已变化，请刷新后重试")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "床位已被其他用户修改，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "床位或患者不存在，或不在当前数据权限范围内")
	default:
		s.zapLogger().Error("room observation database operation", zap.Error(err))
		s.writeAPIError(w, http.StatusInternalServerError, "ROOM_OBSERVATION_DATA_SOURCE_ERROR", fallback)
	}
}
