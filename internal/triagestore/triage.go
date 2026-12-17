// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：triage.go
// 功能说明：负责分诊相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triagestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

var _ triage.Repository = (*Store)(nil)

// ListTriageTimeoutRules 查询分诊超时规则，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListTriageTimeoutRules(ctx context.Context, projectID int64) ([]triage.TimeoutRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rule_id, project_id, triage_level_code, triage_level_name,
		timeout_minutes, department_id, owner_user_id, status, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM triage_timeout_rules
		WHERE project_id=? AND status='0'
		ORDER BY CAST(triage_level_code AS UNSIGNED), rule_id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list triage timeout rules: %w", err)
	}
	defer rows.Close()
	rules := make([]triage.TimeoutRule, 0, 5)
	for rows.Next() {
		var rule triage.TimeoutRule
		var timeout sql.NullInt64
		if err := rows.Scan(
			&rule.ID, &rule.ProjectID, &rule.TriageLevelCode, &rule.TriageLevelName,
			&timeout, &rule.DepartmentID, &rule.OwnerUserID, &rule.Status, &rule.Version,
			&rule.CreatedAt, &rule.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan triage timeout rule: %w", err)
		}
		if timeout.Valid {
			value := int(timeout.Int64)
			rule.TimeoutMinutes = &value
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate triage timeout rules: %w", err)
	}
	return rules, nil
}

// PutTriageTimeoutRulesAudited 保存分诊超时规则；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) PutTriageTimeoutRulesAudited(ctx context.Context, projectID int64, user model.User, inputs []triage.TimeoutRuleInput, event triage.AuditEvent) ([]triage.TimeoutRule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, input := range inputs {
		name, _ := triage.LevelName(input.TriageLevelCode)
		if input.Version == 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO triage_timeout_rules(
				project_id, triage_level_code, triage_level_name, timeout_minutes,
				department_id, owner_user_id, status, version
			) VALUES (?, ?, ?, ?, ?, ?, '0', 1)`,
				projectID, input.TriageLevelCode, name, input.TimeoutMinutes, user.DeptID, user.ID)
			if isDuplicateKey(err) {
				return nil, ErrConflict
			}
			if err != nil {
				return nil, err
			}
			continue
		}
		result, updateErr := tx.ExecContext(ctx, `UPDATE triage_timeout_rules
			SET triage_level_name=?, timeout_minutes=?, version=version+1
			WHERE project_id=? AND triage_level_code=? AND status='0' AND version=?`,
			name, input.TimeoutMinutes, projectID, input.TriageLevelCode, input.Version)
		if updateErr != nil {
			return nil, updateErr
		}
		if err := expectAffected(result); err != nil {
			return nil, ErrConflict
		}
	}
	levels := make([]string, 0, len(inputs))
	for _, input := range inputs {
		levels = append(levels, input.TriageLevelCode)
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"triageLevelCodes": levels}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListTriageTimeoutRules(ctx, projectID)
}

// writeTriageAudit 写入分诊审计，并保持调用方约定的输入、输出和错误边界。
func writeTriageAudit(ctx context.Context, executor sqlExecutor, user model.User, event triage.AuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return nil
	}
	detailFields := map[string]any{"message": event.Detail}
	for key, value := range metadata {
		detailFields[key] = value
	}
	detail, err := json.Marshal(detailFields)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

// isDuplicateKey 判断数据库错误是否为 MySQL 唯一键冲突，用于转换为稳定的业务冲突错误。
func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
