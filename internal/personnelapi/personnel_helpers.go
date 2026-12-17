package personnelapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/personnelstore"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// personnelRequestContext 执行人员请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) personnelRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "人员维护数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requirePersonnelPermission 校验并取得人员权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePersonnelPermission(w http.ResponseWriter, user model.User, projectID int64, module string, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, module, permission) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区人员维护资源的操作权限")
	return false
}

// personnelRequireMethod 执行人员，并保持调用方约定的输入、输出和错误边界。
func (s *Server) personnelRequireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	personnelMethodNotAllowed(w, s, method)
	return false
}

// writePersonnelPage 写入人员页面，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writePersonnelPage(w http.ResponseWriter, rows any, total, pageNum, pageSize int, user model.User, projectID int64, module string) {
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"rows": rows, "total": total, "pageNum": pageNum, "pageSize": pageSize,
		"permissions": personnelPermissions(user, projectID, module),
	}})
}

// writePersonnelError 写入人员错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writePersonnelError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, personnelstore.ErrPersonnelInvalid):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "人员维护字段或项目人员引用无效")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "人员维护记录不存在")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "记录不在当前角色的数据范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// personnelPageQuery 执行人员页面查询，并保持调用方约定的输入、输出和错误边界。
func personnelPageQuery(r *http.Request) (model.PersonnelPageQuery, error) {
	pageNum, pageSize, err := apihelper.PageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelPageQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	return model.PersonnelPageQuery{Condition: strings.TrimSpace(r.URL.Query().Get("condition")), PageNum: pageNum, PageSize: pageSize}, nil
}

// personnelShiftQuery 执行人员班次查询，并保持调用方约定的输入、输出和错误边界。
func personnelShiftQuery(r *http.Request) (model.PersonnelShiftQuery, error) {
	pageNum, pageSize, err := apihelper.PageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelShiftQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	query := model.PersonnelShiftQuery{Name: strings.TrimSpace(r.URL.Query().Get("banciName")), PageNum: pageNum, PageSize: pageSize}
	if raw := strings.TrimSpace(r.URL.Query().Get("useflag")); raw != "" {
		value, parseErr := strconv.Atoi(raw)
		if parseErr != nil || (value != 0 && value != 1) {
			return model.PersonnelShiftQuery{}, errors.New("useflag 必须是 0 或 1")
		}
		query.UseFlag = &value
	}
	return query, nil
}

// personnelHandoverQuery 执行人员交接班查询，并保持调用方约定的输入、输出和错误边界。
func personnelHandoverQuery(r *http.Request, jobFlag int) (model.PersonnelHandoverQuery, error) {
	pageNum, pageSize, err := apihelper.PageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelHandoverQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	query := model.PersonnelHandoverQuery{JobFlag: jobFlag, StartDate: r.URL.Query().Get("startDate"), EndDate: r.URL.Query().Get("endDate"), PageNum: pageNum, PageSize: pageSize}
	if (query.StartDate == "") != (query.EndDate == "") || (query.StartDate != "" && (!personnelDateValid(query.StartDate) || !personnelDateValid(query.EndDate) || query.StartDate > query.EndDate)) {
		return model.PersonnelHandoverQuery{}, errors.New("startDate 和 endDate 必须是有效日期范围")
	}
	return query, nil
}

// personnelMorningMeetingQuery 执行人员早会查询，并保持调用方约定的输入、输出和错误边界。
func personnelMorningMeetingQuery(r *http.Request) (model.PersonnelMorningMeetingQuery, error) {
	pageNum, pageSize, err := apihelper.PageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelMorningMeetingQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	query := model.PersonnelMorningMeetingQuery{BeginDate: strings.TrimSpace(r.URL.Query().Get("beginDate")), PatientName: strings.TrimSpace(r.URL.Query().Get("cstNam")), BedPlace: strings.TrimSpace(r.URL.Query().Get("bedPlace")), PageNum: pageNum, PageSize: pageSize}
	if query.BeginDate != "" && !personnelDateValid(query.BeginDate) {
		return model.PersonnelMorningMeetingQuery{}, errors.New("beginDate 必须是有效日期")
	}
	return query, nil
}

// personnelStaffUpdateInvalid 执行人员更新，并保持调用方约定的输入、输出和错误边界。
func personnelStaffUpdateInvalid(input model.PersonnelStaffUpdateInput) bool {
	return input.StaffID <= 0 || input.Version <= 0 || len(strings.TrimSpace(input.DisplayName)) > 100 ||
		len(input.Sex) > 16 || len(input.Phone) > 32 || len(input.Position) > 100 || len(input.IdentityNo) > 100 ||
		len(input.Hierarchy) > 100 || len(input.Education) > 100 || len(input.WorkHistory) > 10000 ||
		(input.EmploymentDate != "" && !personnelDateValid(input.EmploymentDate)) ||
		(input.EmergencyDate != "" && !personnelDateValid(input.EmergencyDate))
}

// personnelStaffOrderInvalid 执行人员医嘱，并保持调用方约定的输入、输出和错误边界。
func personnelStaffOrderInvalid(input model.PersonnelStaffOrderBatchInput) bool {
	if len(input.Rows) == 0 || len(input.Rows) > 500 {
		return true
	}
	seen := make(map[int64]bool, len(input.Rows))
	for _, row := range input.Rows {
		if row.StaffID <= 0 || row.SortNumber <= 0 || row.Version <= 0 || seen[row.StaffID] {
			return true
		}
		seen[row.StaffID] = true
	}
	return false
}

// personnelShiftInputInvalid 执行人员班次输入，并保持调用方约定的输入、输出和错误边界。
func personnelShiftInputInvalid(input *model.PersonnelShiftInput, updating bool) bool {
	input.BanciName = strings.TrimSpace(input.BanciName)
	input.Foreground = strings.ToUpper(strings.TrimSpace(input.Foreground))
	input.Background = strings.ToUpper(strings.TrimSpace(input.Background))
	if input.Foreground == "" {
		input.Foreground = "#000000"
	}
	if input.Background == "" {
		input.Background = "#FFFFFF"
	}
	if input.FontSize == 0 {
		input.FontSize = 14
	}
	_, startErr := time.Parse("15:04", input.StartTime)
	_, endErr := time.Parse("15:04", input.EndTime)
	return input.BanciName == "" || len(input.BanciName) > 100 || startErr != nil || endErr != nil ||
		input.StartTime == input.EndTime || !personnelColorPattern.MatchString(input.Foreground) ||
		!personnelColorPattern.MatchString(input.Background) || input.FontSize < 8 || input.FontSize > 72 ||
		(input.UseFlag != 0 && input.UseFlag != 1) || (updating && (input.BanciID <= 0 || input.Version <= 0))
}

// personnelScheduleInputInvalid 执行人员输入，并保持调用方约定的输入、输出和错误边界。
func personnelScheduleInputInvalid(input model.PersonnelWeeklyScheduleInput, dates []string) bool {
	if len(input.Rows) == 0 || len(input.Rows) > 1000 {
		return true
	}
	seen := make(map[int64]bool, len(input.Rows))
	for _, row := range input.Rows {
		if row.StaffID <= 0 || seen[row.StaffID] || len(row.Paiban) != len(dates) || len(row.Versions) != len(dates) {
			return true
		}
		seen[row.StaffID] = true
		for _, date := range dates {
			shiftID, shiftExists := row.Paiban[date]
			version, versionExists := row.Versions[date]
			if !shiftExists || !versionExists || version < 0 || (shiftID != nil && *shiftID <= 0) {
				return true
			}
		}
	}
	return false
}

// personnelHandoverInputInvalid 执行人员交接班输入，并保持调用方约定的输入、输出和错误边界。
func personnelHandoverInputInvalid(input model.PersonnelHandoverInput, updating bool) bool {
	if updating && (input.JJID <= 0 || input.Version <= 0) {
		return true
	}
	if input.ShiftID != nil && *input.ShiftID <= 0 || len(input.OutgoingEmployeeNos) > 50 || len(input.SuccessorEmployeeNos) > 50 || len(input.Details) > 500 || len(input.Summary) > 20000 || len(input.Announcements) > 20000 {
		return true
	}
	for _, item := range input.Details {
		if len(item.PatientName) > 150 || len(item.Diagnosis) > 20000 || len(item.BriefHistory) > 20000 || len(item.Recommendation) > 20000 {
			return true
		}
	}
	return false
}

// personnelMorningMeetingInputInvalid 执行人员早会输入，并保持调用方约定的输入、输出和错误边界。
func personnelMorningMeetingInputInvalid(input model.PersonnelMorningMeetingInput) bool {
	if input.ID > 0 {
		return input.Version <= 0 || len(input.SpecialItems) > 20000 || len(input.ConditionChange) > 20000 || len(input.EmergencyMeasures) > 20000 || len(input.NursingContent) > 20000
	}
	return !personnelDateValid(input.MeetingDate) || strings.TrimSpace(input.SourceReference) == "" ||
		len(input.SourceReference) > 128 || strings.TrimSpace(input.PatientName) == "" || len(input.PatientName) > 150 ||
		len(input.VisitCard) > 100 || len(input.BedNumber) > 64 || len(input.BedPlace) > 64
}

// personnelWeekDates 执行人员日期，并保持调用方约定的输入、输出和错误边界。
func personnelWeekDates(values []string) ([]string, error) {
	if len(values) != 7 && len(values) != 14 && (len(values) < 28 || len(values) > 31) {
		return nil, errors.New("weekDate 必须包含连续一周、两周或完整自然月")
	}
	result := make([]string, len(values))
	var previous time.Time
	var first time.Time
	for index, value := range values {
		value = strings.TrimSpace(value)
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil || index > 0 && !parsed.Equal(previous.AddDate(0, 0, 1)) {
			return nil, errors.New("weekDate 必须包含连续一周、两周或完整自然月")
		}
		if index == 0 {
			first = parsed
		}
		result[index], previous = value, parsed
	}
	if len(values) >= 28 && (first.Day() != 1 || !previous.AddDate(0, 0, 1).Equal(time.Date(first.Year(), first.Month()+1, 1, 0, 0, 0, 0, time.UTC))) {
		return nil, errors.New("月排班必须覆盖完整自然月")
	}
	return result, nil
}

// personnelDateValid 执行人员日期，并保持调用方约定的输入、输出和错误边界。
func personnelDateValid(value string) bool {
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

// personnelDeleteIdentity 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelDeleteIdentity(r *http.Request, key string) (int64, int64, error) {
	id, err := apihelper.PositivePathID(r.URL.Query().Get(key))
	if err != nil {
		return 0, 0, err
	}
	version, err := apihelper.RequiredVersion(r)
	return id, version, err
}

// personnelAuditEvent 执行人员审计事件，并保持调用方约定的输入、输出和错误边界。
func personnelAuditEvent(r *http.Request, module, action, detail string) model.PersonnelAuditEvent {
	return model.PersonnelAuditEvent{Module: module, Action: action, Method: r.Method, Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail}
}

// personnelPermissions 执行人员权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func personnelPermissions(user model.User, projectID int64, module string) map[string]bool {
	return map[string]bool{
		"query":  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		"create": authz.HasBusinessPermission(user, projectID, module, authz.PermCreate),
		"update": authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate),
		"delete": authz.HasBusinessPermission(user, projectID, module, authz.PermDelete),
	}
}

// personnelMethodPermission 执行人员权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func personnelMethodPermission(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

// personnelUniqueStrings 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelUniqueStrings(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && len(value) <= 64 && !seen[value] {
			seen[value], result = true, append(result, value)
		}
	}
	return result
}

// personnelMethodNotAllowed 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelMethodNotAllowed(w http.ResponseWriter, s *Server, allow string) {
	w.Header().Set("Allow", allow)
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}
