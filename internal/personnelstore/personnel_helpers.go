package personnelstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// getPersonnelStaff 读取人员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelStaff(ctx context.Context, projectID, staffID int64, user model.User) (model.PersonnelStaff, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+personnelStaffSelect+`
		FROM personnel_staff_profiles p
		WHERE p.staff_id=? AND p.project_id=? AND p.status='ACTIVE'`, staffID, projectID)
	value, err := scanPersonnelStaff(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelStaff{}, ErrNotFound
	}
	if err != nil {
		return model.PersonnelStaff{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentIDScope, value.OwnerUserID) {
		return model.PersonnelStaff{}, ErrAccessDenied
	}
	return value, nil
}

// getPersonnelShift 读取人员班次，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelShift(ctx context.Context, projectID, shiftID int64) (model.PersonnelShift, error) {
	value, err := scanPersonnelShift(s.db.QueryRowContext(ctx, "SELECT "+personnelShiftSelect+" FROM personnel_shifts s WHERE s.shift_id=? AND s.project_id=? AND s.status='ACTIVE'", shiftID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelShift{}, ErrNotFound
	}
	return value, err
}

// getPersonnelHandover 读取人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelHandover(ctx context.Context, projectID, handoverID int64, user model.User) (model.PersonnelHandover, error) {
	value, err := scanPersonnelHandover(s.db.QueryRowContext(ctx, `SELECT `+personnelHandoverSelect+`
		FROM personnel_handovers h
		WHERE h.handover_id=? AND h.project_id=? AND h.status='ACTIVE'`, handoverID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelHandover{}, ErrNotFound
	}
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentID, value.OwnerUserID) {
		return model.PersonnelHandover{}, ErrAccessDenied
	}
	return value, nil
}

// getPersonnelHandoverAllowSuccessor 读取人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelHandoverAllowSuccessor(ctx context.Context, projectID, handoverID int64, user model.User) (model.PersonnelHandover, error) {
	value, err := scanPersonnelHandover(s.db.QueryRowContext(ctx, `SELECT `+personnelHandoverSelect+`
		FROM personnel_handovers h
		WHERE h.handover_id=? AND h.project_id=? AND h.status='ACTIVE'`, handoverID, projectID))
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentID, value.OwnerUserID) && !personnelStringContains(value.SuccessorEmployeeNos, user.EmployeeNo) {
		return model.PersonnelHandover{}, ErrAccessDenied
	}
	return value, nil
}

// getPersonnelMorningMeeting 读取人员早会，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelMorningMeeting(ctx context.Context, projectID, meetingID int64, user model.User) (model.PersonnelMorningMeeting, error) {
	value, err := scanPersonnelMorningMeeting(s.db.QueryRowContext(ctx, "SELECT "+personnelMorningMeetingSelect+" FROM personnel_morning_meetings m WHERE m.meeting_id=? AND m.project_id=? AND m.status='ACTIVE'", meetingID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelMorningMeeting{}, ErrNotFound
	}
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentID, value.OwnerUserID) {
		return model.PersonnelMorningMeeting{}, ErrAccessDenied
	}
	return value, nil
}

// scanPersonnelStaff 扫描并转换人员，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelStaff(scanner personnelScanner) (model.PersonnelStaff, error) {
	var value model.PersonnelStaff
	var roles string
	if err := scanner.Scan(&value.StaffID, &value.ProjectID, &value.UserID, &value.EmpID, &value.EmpName,
		&value.Sex, &value.Phone, &value.DepartmentID, &value.Department, &roles, &value.Position,
		&value.IdentityNo, &value.Hierarchy, &value.Education, &value.EmploymentDate, &value.EmergencyDate,
		&value.WorkHistory, &value.SortNumber, &value.DepartmentIDScope, &value.OwnerUserID, &value.Version,
		&value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.PersonnelStaff{}, err
	}
	value.RoleKeys = splitPersonnelCSV(roles)
	return value, nil
}

// scanPersonnelShift 扫描并转换人员班次，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelShift(scanner personnelScanner) (model.PersonnelShift, error) {
	var value model.PersonnelShift
	var bold int
	if err := scanner.Scan(&value.BanciID, &value.ProjectID, &value.BanciName, &value.StartTime,
		&value.EndTime, &value.Foreground, &value.Background, &value.FontSize, &bold, &value.UseFlag,
		&value.SortNumber, &value.Version, &value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.PersonnelShift{}, err
	}
	value.Bold = bold != 0
	value.TimeRange = value.StartTime + "-" + value.EndTime
	value.Duration = personnelShiftDuration(value.StartTime, value.EndTime)
	return value, nil
}

// scanPersonnelHandover 扫描并转换人员交接班，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelHandover(scanner personnelScanner) (model.PersonnelHandover, error) {
	var value model.PersonnelHandover
	var kind, outgoing, outgoingNames, successors, successorNames string
	var shiftID sql.NullInt64
	var details []byte
	if err := scanner.Scan(&value.JJID, &value.ProjectID, &kind, &shiftID, &outgoing, &outgoingNames,
		&successors, &successorNames, &value.Summary, &value.Announcements, &details, &value.AffirmedAt,
		&value.CreateID, &value.CreateName, &value.DepartmentID, &value.OwnerUserID, &value.Version,
		&value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.PersonnelHandover{}, err
	}
	if shiftID.Valid {
		value.ShiftID = &shiftID.Int64
	}
	if err := json.Unmarshal(details, &value.Details); err != nil {
		return model.PersonnelHandover{}, err
	}
	value.JobFlag = 1
	if kind == model.PersonnelHandoverKindDoctor {
		value.JobFlag = 0
	}
	value.OutgoingEmployeeNos, value.OutgoingNames = splitPersonnelCSV(outgoing), splitPersonnelCSV(outgoingNames)
	value.SuccessorEmployeeNos, value.SuccessorNames = splitPersonnelCSV(successors), splitPersonnelCSV(successorNames)
	value.JiaoID, value.JiaoName = outgoing, outgoingNames
	value.JbrID, value.JbrName = successors, successorNames
	value.PatientCount = len(value.Details)
	return value, nil
}

// scanPersonnelMorningMeeting 扫描并转换人员早会，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelMorningMeeting(scanner personnelScanner) (model.PersonnelMorningMeeting, error) {
	var value model.PersonnelMorningMeeting
	err := scanner.Scan(&value.ID, &value.ProjectID, &value.MeetingDate, &value.SourceReference,
		&value.EmergencySequence, &value.VisitCard, &value.BedNumber, &value.BedPlace, &value.PatientName,
		&value.PatientSex, &value.PatientAge, &value.AdmissionTime, &value.RescueTime, &value.Diagnosis,
		&value.ChiefComplaint, &value.SpecialItems, &value.ConditionChange, &value.EmergencyMeasures,
		&value.NursingContent, &value.DepartmentID, &value.OwnerUserID, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	return value, err
}

// personnelProjectUser 执行人员用户，并保持调用方约定的输入、输出和错误边界。
func personnelProjectUser(ctx context.Context, executor sqlExecutor, projectID int64, employeeNo string) (int64, int64, error) {
	row := executor.QueryRowContext(ctx, `SELECT user_id, department_id
		FROM personnel_staff_profiles
		WHERE project_id=? AND employee_no=? AND status='ACTIVE'
		ORDER BY staff_id LIMIT 1`, projectID, employeeNo)
	var userID, departmentID int64
	if err := row.Scan(&userID, &departmentID); errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrPersonnelInvalid
	} else if err != nil {
		return 0, 0, err
	}
	return userID, departmentID, nil
}

// resolvePersonnelReferences 解析人员引用数据，并保持调用方约定的输入、输出和错误边界。
func resolvePersonnelReferences(ctx context.Context, executor sqlExecutor, projectID int64, user model.User, employeeNumbers []string) ([]string, []string, error) {
	employeeNumbers = uniquePersonnelStrings(employeeNumbers)
	names := make([]string, 0, len(employeeNumbers))
	for _, employeeNo := range employeeNumbers {
		userID, departmentID, err := personnelProjectUser(ctx, executor, projectID, employeeNo)
		if err != nil {
			return nil, nil, err
		}
		if !authz.CanAccessRow(user, projectID, departmentID, userID) {
			return nil, nil, ErrAccessDenied
		}
		var name string
		err = executor.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(display_name, ''), employee_no)
			FROM personnel_staff_profiles WHERE project_id=? AND user_id=? AND status='ACTIVE'
			ORDER BY staff_id LIMIT 1`, projectID, userID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) || strings.TrimSpace(name) == "" {
			name = employeeNo
			err = nil
		}
		if err != nil {
			return nil, nil, err
		}
		names = append(names, name)
	}
	return employeeNumbers, names, nil
}

// personnelShiftExists 判断人员班次，并保持调用方约定的输入、输出和错误边界。
func personnelShiftExists(ctx context.Context, executor sqlExecutor, projectID, shiftID int64) (int64, error) {
	var value int64
	if err := executor.QueryRowContext(ctx, `SELECT shift_id FROM personnel_shifts
		WHERE shift_id=? AND project_id=? AND status='ACTIVE'`, shiftID, projectID).Scan(&value); errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPersonnelInvalid
	} else if err != nil {
		return 0, err
	}
	return value, nil
}

// writePersonnelAudit 写入人员审计，并保持调用方约定的输入、输出和错误边界。
func writePersonnelAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.PersonnelAuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return nil
	}
	detail := map[string]any{"message": event.Detail}
	for key, value := range metadata {
		detail[key] = value
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, encoded)
	return err
}

// normalizePersonnelPage 归一化人员页面，并保持调用方约定的输入、输出和错误边界。
func normalizePersonnelPage(pageNum, pageSize *int) {
	if *pageNum <= 0 {
		*pageNum = 1
	}
	if *pageSize <= 0 {
		*pageSize = 20
	}
}

// personnelNullableString 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelNullableString(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

// uniquePersonnelStrings 执行人员，并保持调用方约定的输入、输出和错误边界。
func uniquePersonnelStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value], result = true, append(result, value)
		}
	}
	return result
}

// splitPersonnelCSV 执行人员表格文件，并保持调用方约定的输入、输出和错误边界。
func splitPersonnelCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	return uniquePersonnelStrings(strings.Split(value, ","))
}

// personnelStringContains 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelStringContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// personnelHandoverKind 执行人员交接班，并保持调用方约定的输入、输出和错误边界。
func personnelHandoverKind(jobFlag int) string {
	if jobFlag == 0 {
		return model.PersonnelHandoverKindDoctor
	}
	return model.PersonnelHandoverKindNurse
}

// personnelShiftDuration 计算人员班次，并保持调用方约定的输入、输出和错误边界。
func personnelShiftDuration(start, end string) string {
	startTime, startErr := time.Parse("15:04", start)
	endTime, endErr := time.Parse("15:04", end)
	if startErr != nil || endErr != nil {
		return ""
	}
	duration := endTime.Sub(startTime)
	if duration <= 0 {
		duration += 24 * time.Hour
	}
	hours := duration.Hours()
	return strconv.FormatFloat(hours, 'f', -1, 64) + "小时"
}

// personnelSeniority 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelSeniority(employmentDate string) string {
	start, err := time.Parse("2006-01-02", employmentDate)
	if err != nil {
		return ""
	}
	now := time.Now()
	years := now.Year() - start.Year()
	if now.YearDay() < start.YearDay() {
		years--
	}
	if years < 0 {
		return ""
	}
	return strconv.Itoa(years) + "年"
}

// nextPersonnelDate 执行人员日期，并保持调用方约定的输入、输出和错误边界。
func nextPersonnelDate(value string) string {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}
	return parsed.AddDate(0, 0, 1).Format("2006-01-02")
}
