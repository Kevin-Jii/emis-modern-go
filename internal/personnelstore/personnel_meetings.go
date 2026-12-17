package personnelstore

import (
	"context"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"strings"
)

func (s *Store) ListPersonnelMorningMeetings(ctx context.Context, projectID int64, user model.User, query model.PersonnelMorningMeetingQuery) (model.PersonnelMorningMeetingPage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	where := []string{"m.project_id=?", "m.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "m"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	if query.BeginDate != "" {
		where, args = append(where, "m.meeting_date=?"), append(args, query.BeginDate)
	}
	if query.PatientName != "" {
		where, args = append(where, "m.patient_name LIKE ?"), append(args, "%"+strings.TrimSpace(query.PatientName)+"%")
	}
	if query.BedPlace != "" {
		where, args = append(where, "m.bed_place=?"), append(args, query.BedPlace)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM personnel_morning_meetings m WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.PersonnelMorningMeetingPage{}, err
	}
	page := model.PersonnelMorningMeetingPage{Rows: []model.PersonnelMorningMeeting{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+personnelMorningMeetingSelect+" FROM personnel_morning_meetings m WHERE "+whereSQL+" ORDER BY m.meeting_date DESC, m.meeting_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.PersonnelMorningMeetingPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		value, err := scanPersonnelMorningMeeting(rows)
		if err != nil {
			return model.PersonnelMorningMeetingPage{}, err
		}
		page.Rows = append(page.Rows, value)
	}
	return page, rows.Err()
}

// SavePersonnelMorningMeetingAudited 保存人员早会；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) SavePersonnelMorningMeetingAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelMorningMeetingInput, event model.PersonnelAuditEvent) (model.PersonnelMorningMeeting, error) {
	if input.ID > 0 {
		return s.updatePersonnelMorningMeeting(ctx, projectID, user, input, event)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO personnel_morning_meetings(
		project_id, meeting_date, source_reference, emg_seq, visit_card, bed_number, bed_place,
		patient_name, patient_sex, patient_age, admission_time, rescue_time, diagnosis, chief_complaint,
		special_items, condition_change, emergency_measures, nursing_content,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID,
		input.MeetingDate, input.SourceReference, input.EmergencySequence, input.VisitCard, input.BedNumber,
		input.BedPlace, input.PatientName, input.PatientSex, input.PatientAge, input.AdmissionTime, input.RescueTime,
		input.Diagnosis, input.ChiefComplaint, input.SpecialItems, input.ConditionChange, input.EmergencyMeasures,
		input.NursingContent, user.DeptID, user.ID)
	if storehelper.IsDuplicateKey(err) {
		return model.PersonnelMorningMeeting{}, ErrConflict
	}
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	meetingID, err := result.LastInsertId()
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"meetingId": meetingID}); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	return s.getPersonnelMorningMeeting(ctx, projectID, meetingID, user)
}

// DeletePersonnelMorningMeetingAudited 删除人员早会；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePersonnelMorningMeetingAudited(ctx context.Context, projectID, meetingID, version int64, user model.User, event model.PersonnelAuditEvent) error {
	if _, err := s.getPersonnelMorningMeeting(ctx, projectID, meetingID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_morning_meetings SET status='DELETED', version=version+1
		WHERE meeting_id=? AND project_id=? AND status='ACTIVE' AND version=?`, meetingID, projectID, version)
	if err != nil {
		return err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"meetingId": meetingID}); err != nil {
		return err
	}
	return tx.Commit()
}

// updatePersonnelMorningMeeting 更新人员早会，并保持调用方约定的输入、输出和错误边界。
func (s *Store) updatePersonnelMorningMeeting(ctx context.Context, projectID int64, user model.User, input model.PersonnelMorningMeetingInput, event model.PersonnelAuditEvent) (model.PersonnelMorningMeeting, error) {
	if _, err := s.getPersonnelMorningMeeting(ctx, projectID, input.ID, user); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_morning_meetings SET special_items=?,
		condition_change=?, emergency_measures=?, nursing_content=?, version=version+1
		WHERE meeting_id=? AND project_id=? AND status='ACTIVE' AND version=?`, input.SpecialItems,
		input.ConditionChange, input.EmergencyMeasures, input.NursingContent, input.ID, projectID, input.Version)
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return model.PersonnelMorningMeeting{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"meetingId": input.ID}); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	return s.getPersonnelMorningMeeting(ctx, projectID, input.ID, user)
}
