// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：consultation_registration.go
// 功能说明：负责会诊登记相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrConsultationRegistrationExternalContractUnavailable 定义相关会诊登记外部系统不可用状态使用的固定值或共享状态。
var ErrConsultationRegistrationExternalContractUnavailable = errors.New("consultation registration external contract is unavailable")

const consultationRegistrationSelect = `SELECT
	cr.consultation_sequence,
	p.cst_nam,
	COALESCE(NULLIF(cr.diagnosis, ''), NULLIF(p.his_ys_zd, ''), NULLIF(p.pre_dgn_cod, ''), ''),
	cr.topic,
	cr.consultation_department_name,
	p.vst_cad,
	COALESCE(DATE_FORMAT(cr.notified_at, '%Y-%m-%d %H:%i:%s'), ''),
	cr.version
	FROM consultation_registrations cr
	JOIN patients p ON p.project_id=cr.project_id AND p.emg_seq=cr.emg_seq`

// ListConsultationRegistrations 查询会诊登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListConsultationRegistrations(ctx context.Context, projectID int64, user model.User, query model.ConsultationRegistrationListQuery) ([]model.ConsultationRegistrationRow, error) {
	if projectID <= 0 {
		return nil, fmt.Errorf("%w: 项目 ID 无效", model.ErrConsultationRegistrationValidation)
	}
	employeeNo, err := query.Normalize(user)
	if err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("consultation registration storage is unavailable")
	}

	where, args := consultationRegistrationWhere(projectID, user, employeeNo)
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "p", campusID, narrowing, &where, &args)
	where = append(where, "cr.sign_state='PENDING'")
	rows, err := s.db.QueryContext(ctx, consultationRegistrationSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY cr.notified_at, cr.registration_id", args...)
	if err != nil {
		return nil, fmt.Errorf("list consultation registrations: %w", err)
	}
	defer rows.Close()

	result := make([]model.ConsultationRegistrationRow, 0)
	for rows.Next() {
		var row model.ConsultationRegistrationRow
		if err := rows.Scan(
			&row.ConsultationSequence, &row.PatientName, &row.Diagnosis,
			&row.Topic, &row.DepartmentName, &row.VisitCard,
			&row.NotifiedAt, &row.Version,
		); err != nil {
			return nil, fmt.Errorf("scan consultation registration: %w", err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate consultation registrations: %w", err)
	}
	return result, nil
}

// SignConsultationRegistrations 签署会诊登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SignConsultationRegistrations(ctx context.Context, projectID int64, user model.User, input model.ConsultationRegistrationSignInput, event model.ConsultationRegistrationAuditEvent) error {
	if projectID <= 0 {
		return fmt.Errorf("%w: 项目 ID 无效", model.ErrConsultationRegistrationValidation)
	}
	command, err := input.Normalize(user)
	if err != nil {
		return err
	}
	if s == nil || s.db == nil {
		return errors.New("consultation registration storage is unavailable")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin consultation registration sign: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	candidates, err := lockConsultationRegistrationCandidates(ctx, tx, projectID, user, command)
	if err != nil {
		return err
	}
	if len(candidates) != len(command.ConsultationSequences) {
		return ErrNotFound
	}
	bySequence := make(map[string]consultationRegistrationCandidate, len(candidates))
	for _, candidate := range candidates {
		bySequence[candidate.Sequence] = candidate
	}
	for _, sequence := range command.ConsultationSequences {
		candidate, exists := bySequence[sequence]
		if !exists {
			return ErrNotFound
		}
		if candidate.SignState != "PENDING" {
			return ErrConflict
		}
		if !strings.EqualFold(candidate.SourceSystem, model.ConsultationRegistrationSourceEMIS) {
			return ErrConsultationRegistrationExternalContractUnavailable
		}
		result, updateErr := tx.ExecContext(ctx, `UPDATE consultation_registrations
			SET sign_state='SIGNED', signed_at=?, signed_by_user_id=?,
				signed_employee_no=?, signed_department_code=?, version=version+1
			WHERE registration_id=? AND project_id=? AND status='ACTIVE'
				AND sign_state='PENDING' AND version=?`,
			command.SignTime, user.ID, command.EmployeeNo, command.DepartmentCode,
			candidate.ID, projectID, candidate.Version)
		if updateErr != nil {
			return fmt.Errorf("sign consultation registration %s: %w", sequence, updateErr)
		}
		if err := storehelper.ExpectAffected(result); err != nil {
			return ErrConflict
		}
	}
	if err := writeConsultationRegistrationAudit(ctx, tx, user, event, projectID, command); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit consultation registration sign: %w", err)
	}
	return nil
}

type consultationRegistrationCandidate struct {
	ID           int64
	Sequence     string
	SourceSystem string
	SignState    string
	Version      int64
}

// lockConsultationRegistrationCandidates 锁定会诊登记候选人员，并保持调用方约定的输入、输出和错误边界。
func lockConsultationRegistrationCandidates(ctx context.Context, tx *sql.Tx, projectID int64, user model.User, command model.ConsultationRegistrationSignCommand) ([]consultationRegistrationCandidate, error) {
	where, args := consultationRegistrationWhere(projectID, user, command.EmployeeNo)
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, tx, "patients", "p", campusID, narrowing, &where, &args)
	placeholders := make([]string, len(command.ConsultationSequences))
	for index, sequence := range command.ConsultationSequences {
		placeholders[index] = "?"
		args = append(args, sequence)
	}
	where = append(where, "cr.consultation_sequence IN ("+strings.Join(placeholders, ",")+")")
	rows, err := tx.QueryContext(ctx, `SELECT cr.registration_id, cr.consultation_sequence,
		cr.source_system, cr.sign_state, cr.version
		FROM consultation_registrations cr
		JOIN patients p ON p.project_id=cr.project_id AND p.emg_seq=cr.emg_seq
		WHERE `+strings.Join(where, " AND ")+` FOR UPDATE`, args...)
	if err != nil {
		return nil, fmt.Errorf("lock consultation registrations: %w", err)
	}
	defer rows.Close()
	candidates := make([]consultationRegistrationCandidate, 0, len(command.ConsultationSequences))
	for rows.Next() {
		var candidate consultationRegistrationCandidate
		if err := rows.Scan(&candidate.ID, &candidate.Sequence, &candidate.SourceSystem, &candidate.SignState, &candidate.Version); err != nil {
			return nil, fmt.Errorf("scan consultation registration lock: %w", err)
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate consultation registration locks: %w", err)
	}
	return candidates, nil
}

// consultationRegistrationWhere 执行会诊登记筛选条件，并保持调用方约定的输入、输出和错误边界。
func consultationRegistrationWhere(projectID int64, user model.User, employeeNo string) ([]string, []any) {
	where := []string{"cr.project_id=?", "cr.status='ACTIVE'", "cr.consultant_employee_no=?"}
	args := []any{projectID, employeeNo}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	return where, args
}

// writeConsultationRegistrationAudit 写入会诊登记审计，并保持调用方约定的输入、输出和错误边界。
func writeConsultationRegistrationAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.ConsultationRegistrationAuditEvent, projectID int64, command model.ConsultationRegistrationSignCommand) error {
	if strings.TrimSpace(event.Module) == "" {
		event.Module = model.ConsultationRegistrationModule
	}
	if strings.TrimSpace(event.Action) == "" {
		event.Action = "approve"
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "projectId": projectID,
		"consultationSequences": command.ConsultationSequences,
		"signTime":              command.SignTime.Format("2006-01-02 15:04:05"),
		"departmentCode":        command.DepartmentCode,
	})
	if err != nil {
		return fmt.Errorf("encode consultation registration audit: %w", err)
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	if err != nil {
		return fmt.Errorf("write consultation registration audit: %w", err)
	}
	return nil
}
