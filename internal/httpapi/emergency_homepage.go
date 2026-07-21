package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

const emergencyHomepagePermissionModule = model.EmergencyHomepageModule

// registerEmergencyHomepageRoutes is intentionally called by the shared
// router owner. Keeping registration here lets parallel module migrations
// compile without editing router.go.
func (s *Server) registerEmergencyHomepageRoutes(project chi.Router) {
	project.Get("/frist/hui-zong-data", s.apiProjectEmergencySummary)
	project.Get("/frist/current-day-jzk-hz-jz-tj", s.apiProjectEmergencyFourHourVisits)
	project.Get("/frist/zjyyfzfjtj", s.apiProjectEmergencyMonthlyTriageLevels)
	project.Get("/frist/jrfzfjtj", s.apiProjectEmergencyTodayTriageLevels)
	project.Get("/frist/current-month-jz-qs-tj", s.apiProjectEmergencyMonthlyVisits)
	project.Get("/frist/current-day24-hours-jz-qs-tj", s.apiProjectEmergencyHourlyVisits)
	project.Get("/frist/today-gh-and-liu-guan", s.apiProjectEmergencyTodayOperations)
}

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

func (s *Server) apiProjectEmergencyFourHourVisits(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 1, s.store.EmergencyFourHourVisits)
}

func (s *Server) apiProjectEmergencyMonthlyTriageLevels(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 31, s.store.EmergencyTriageLevels)
}

func (s *Server) apiProjectEmergencyTodayTriageLevels(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 1, s.store.EmergencyTriageLevels)
}

func (s *Server) apiProjectEmergencyMonthlyVisits(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 31, s.store.EmergencyDailyVisits)
}

func (s *Server) apiProjectEmergencyHourlyVisits(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyRangedStatistic(w, r, 1, s.store.EmergencyHourlyVisits)
}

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

func (s *Server) handleEmergencyRangedStatistic(w http.ResponseWriter, r *http.Request, maxDays int, statistic emergencyRangedStatistic) {
	projectID, user, ok := s.emergencyHomepageRequestContext(w, r)
	if !ok {
		return
	}
	start, end, err := emergencyDateRange(r, maxDays)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	rows, err := statistic(r.Context(), projectID, user, start, end)
	if errors.Is(err, store.ErrEmergencyTimestampContract) {
		s.writeAPIError(w, http.StatusFailedDependency, "SOURCE_DATA_CONTRACT_INVALID", "患者就诊时间不符合 YYYY-MM-DD HH:mm[:ss] 契约，无法生成小时统计")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询急诊首页统计失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
}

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
	if !userCanAccessProject(user, projectID) || !authz.HasBusinessPermission(user, projectID, emergencyHomepagePermissionModule, authz.PermQuery) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有急诊首页查询权限", "errorCode": "PERMISSION_DENIED",
			"projectId":  projectID,
			"permission": authz.BusinessCode(projectID, emergencyHomepagePermissionModule, authz.PermissionMaskCode(authz.PermQuery)),
		})
		return 0, model.User{}, false
	}
	return projectID, user, true
}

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

func (s *Server) writeEmergencyStatisticUnavailable(w http.ResponseWriter, dependency model.EmergencyStatisticUnavailable) {
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   "现有数据库缺少该统计所需的可验证业务口径",
		"errorCode": "STATISTIC_CONTRACT_UNAVAILABLE",
		"data":      dependency,
	})
}
