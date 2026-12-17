// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：emergency_homepage.go
// 功能说明：负责急诊首页相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationapi

import (
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/coordinationstore"
	"emis-unified-go/internal/model"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const emergencyHomepagePermissionModule = model.EmergencyHomepageModule

// registerEmergencyHomepageRoutes 注册急诊首页相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerEmergencyHomepageRoutes(project chi.Router) {
	// GET /frist/hui-zong-data：查询急诊汇总。
	project.Get("/frist/hui-zong-data", s.apiProjectEmergencySummary)
	// GET /frist/current-day-jzk-hz-jz-tj：查询急诊就诊。
	project.Get("/frist/current-day-jzk-hz-jz-tj", s.apiProjectEmergencyFourHourVisits)
	// GET /frist/zjyyfzfjtj：查询急诊分诊。
	project.Get("/frist/zjyyfzfjtj", s.apiProjectEmergencyMonthlyTriageLevels)
	// GET /frist/jrfzfjtj：查询急诊分诊。
	project.Get("/frist/jrfzfjtj", s.apiProjectEmergencyTodayTriageLevels)
	// GET /frist/current-month-jz-qs-tj：查询急诊就诊。
	project.Get("/frist/current-month-jz-qs-tj", s.apiProjectEmergencyMonthlyVisits)
	// GET /frist/current-day24-hours-jz-qs-tj：查询急诊每小时就诊。
	project.Get("/frist/current-day24-hours-jz-qs-tj", s.apiProjectEmergencyHourlyVisits)
	// GET /frist/today-gh-and-liu-guan：查询急诊操作。
	project.Get("/frist/today-gh-and-liu-guan", s.apiProjectEmergencyTodayOperations)
}

// apiProjectEmergencySummary 处理急诊汇总接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencySummary(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.emergencyHomepageRequestContext(w, r); !ok {
		return
	}
	s.writeEmergencyStatisticUnavailable(w, model.EmergencyStatisticUnavailable{
		Statistic: "hui-zong-data",
		RequiredContracts: []string{
			"留观/留抢入区时间与区域类型",
		},
		AvailableSources: []string{"patients.emg_dat", "patients 留观/留抢床位与滞留时长展示字段"},
	})
}

// apiProjectEmergencyFourHourVisits 处理急诊就诊接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencyFourHourVisits(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 1, func(store Store) emergencyRangedStatistic { return store.EmergencyFourHourVisits })
}

// apiProjectEmergencyMonthlyTriageLevels 处理急诊分诊接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencyMonthlyTriageLevels(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 31, func(store Store) emergencyRangedStatistic { return store.EmergencyTriageLevels })
}

// apiProjectEmergencyTodayTriageLevels 处理急诊分诊接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencyTodayTriageLevels(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 1, func(store Store) emergencyRangedStatistic { return store.EmergencyTriageLevels })
}

// apiProjectEmergencyMonthlyVisits 处理急诊就诊接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencyMonthlyVisits(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 31, func(store Store) emergencyRangedStatistic { return store.EmergencyDailyVisits })
}

// apiProjectEmergencyHourlyVisits 处理急诊每小时就诊接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencyHourlyVisits(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 1, func(store Store) emergencyRangedStatistic { return store.EmergencyHourlyVisits })
}

// apiProjectEmergencyTodayOperations 处理急诊操作接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEmergencyTodayOperations(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.emergencyHomepageRequestContext(w, r); !ok {
		return
	}
	s.writeEmergencyStatisticUnavailable(w, model.EmergencyStatisticUnavailable{
		Statistic: "today-gh-and-liu-guan",
		RequiredContracts: []string{
			"全院挂号与急诊分诊的可验证关联",
			"留观/留抢入区和出区时间",
			"滞留时长起止时间与统计单位",
		},
		AvailableSources: []string{"registration_records", "patients", "equipment_devices", "equipment_loans"},
	})
}

type emergencyRangedStatistic func(context.Context, int64, model.User, time.Time, time.Time) ([]model.EmergencyChartRow, error)

// handleEmergencyRangedStatistic 处理急诊，并保持调用方约定的输入、输出和错误边界。
func (s *Server) handleEmergencyRangedStatistic(w http.ResponseWriter, r *http.Request, maxDays int, statistic func(Store) emergencyRangedStatistic) {
	projectID, user, ok := s.emergencyHomepageRequestContext(w, r)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "急诊首页数据存储不可用")
		return
	}
	start, end, err := emergencyDateRange(r, maxDays)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	rows, err := statistic(s.store)(r.Context(), projectID, user, start, end)
	if errors.Is(err, coordinationstore.ErrEmergencyTimestampContract) {
		s.writeAPIError(w, http.StatusFailedDependency, "SOURCE_DATA_CONTRACT_INVALID", "患者就诊时间不符合 YYYY-MM-DD HH:mm[:ss] 契约，无法生成小时统计")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询急诊首页统计失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
}

// emergencyHomepageRequestContext 执行急诊首页请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) emergencyHomepageRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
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
	if !apihelper.UserCanAccessProject(user, projectID) || !authz.HasBusinessPermission(user, projectID, emergencyHomepagePermissionModule, authz.PermQuery) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有急诊首页查询权限", "errorCode": "PERMISSION_DENIED",
			"projectId":  projectID,
			"permission": authz.BusinessCode(projectID, emergencyHomepagePermissionModule, authz.PermissionMaskCode(authz.PermQuery)),
		})
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// emergencyDateRange 执行急诊日期，并保持调用方约定的输入、输出和错误边界。
func emergencyDateRange(r *http.Request, maxDays int) (time.Time, time.Time, error) {
	startRaw := strings.TrimSpace(r.URL.Query().Get("starttime"))
	endRaw := strings.TrimSpace(r.URL.Query().Get("endtime"))
	if startRaw == "" || endRaw == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("starttime 和 endtime 为必填日期")
	}
	start, err := time.ParseInLocation("2006-01-02", startRaw, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("starttime 必须为 YYYY-MM-DD")
	}
	end, err := time.ParseInLocation("2006-01-02", endRaw, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("endtime 必须为 YYYY-MM-DD")
	}
	if !end.After(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("endtime 必须晚于 starttime")
	}
	if maxDays <= 0 || end.After(start.AddDate(0, 0, maxDays)) {
		return time.Time{}, time.Time{}, fmt.Errorf("查询日期范围不能超过 %d 天", maxDays)
	}
	return start, end, nil
}

// writeEmergencyStatisticUnavailable 写入急诊不可用状态，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeEmergencyStatisticUnavailable(w http.ResponseWriter, dependency model.EmergencyStatisticUnavailable) {
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   "现有数据库缺少该统计所需的可验证业务口径",
		"errorCode": "STATISTIC_CONTRACT_UNAVAILABLE",
		"data":      dependency,
	})
}
