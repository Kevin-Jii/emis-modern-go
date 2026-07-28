package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/model"
)

var ErrTimelineCodeExists = errors.New("timeline code already exists")

const timelineDefinitionColumns = `timeline_id, project_id, timeline_code, timeline_name,
	description, status, definition_json, version, created_by, updated_by,
	DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')`

type timelineDocument struct {
	Stages []model.TimelineStage `json:"stages"`
}

func (s *Store) ListTimelineDefinitions(
	ctx context.Context,
	projectID int64,
	query model.TimelineDefinitionQuery,
) ([]model.TimelineDefinitionSummary, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("timeline database is unavailable")
	}
	where := []string{"project_id=?"}
	args := []any{projectID}
	if query.Status != "" {
		where = append(where, "status=?")
		args = append(args, query.Status)
	}
	if query.Keyword != "" {
		where = append(where, "(timeline_code LIKE ? OR timeline_name LIKE ? OR description LIKE ?)")
		keyword := "%" + query.Keyword + "%"
		args = append(args, keyword, keyword, keyword)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+timelineDefinitionColumns+`
		FROM timeline_definitions WHERE `+strings.Join(where, " AND ")+`
		ORDER BY update_time DESC, timeline_id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	summaries := make([]model.TimelineDefinitionSummary, 0)
	for rows.Next() {
		definition, scanErr := scanTimelineDefinition(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		nodeCount := 0
		for _, stage := range definition.Stages {
			nodeCount += len(stage.Nodes)
		}
		summaries = append(summaries, model.TimelineDefinitionSummary{
			ID: definition.ID, ProjectID: definition.ProjectID, Code: definition.Code,
			Name: definition.Name, Description: definition.Description, Status: definition.Status,
			StageCount: len(definition.Stages), NodeCount: nodeCount, Version: definition.Version,
			UpdatedBy: definition.UpdatedBy, UpdatedAt: definition.UpdatedAt,
		})
	}
	return summaries, rows.Err()
}

func (s *Store) TimelineDefinition(ctx context.Context, projectID, timelineID int64) (model.TimelineDefinition, error) {
	if s == nil || s.db == nil {
		return model.TimelineDefinition{}, errors.New("timeline database is unavailable")
	}
	definition, err := scanTimelineDefinition(s.db.QueryRowContext(ctx, `SELECT `+timelineDefinitionColumns+`
		FROM timeline_definitions WHERE project_id=? AND timeline_id=?`, projectID, timelineID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.TimelineDefinition{}, ErrNotFound
	}
	return definition, err
}

func (s *Store) PublishedTimelineDefinition(ctx context.Context, projectID int64, code string) (model.TimelineDefinition, error) {
	if s == nil || s.db == nil {
		return model.TimelineDefinition{}, errors.New("timeline database is unavailable")
	}
	definition, err := scanTimelineDefinition(s.db.QueryRowContext(ctx, `SELECT `+timelineDefinitionColumns+`
		FROM timeline_definitions WHERE project_id=? AND timeline_code=? AND status='PUBLISHED'`, projectID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return model.TimelineDefinition{}, ErrNotFound
	}
	return definition, err
}

func (s *Store) CreateTimelineDefinitionAudited(
	ctx context.Context,
	projectID int64,
	user model.User,
	input model.TimelineDefinitionInput,
	event model.TimelineAuditEvent,
) (model.TimelineDefinition, error) {
	if s == nil || s.db == nil {
		return model.TimelineDefinition{}, errors.New("timeline database is unavailable")
	}
	document, err := json.Marshal(timelineDocument{Stages: input.Stages})
	if err != nil {
		return model.TimelineDefinition{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.TimelineDefinition{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO timeline_definitions(
		project_id, timeline_code, timeline_name, description, status, definition_json,
		version, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`, projectID, input.Code, input.Name,
		input.Description, input.Status, document, user.ID, user.ID)
	if err != nil {
		return model.TimelineDefinition{}, timelineMutationError(err)
	}
	timelineID, err := result.LastInsertId()
	if err != nil {
		return model.TimelineDefinition{}, err
	}
	if err := writeTimelineAudit(ctx, tx, user, event, map[string]any{
		"projectId": projectID, "timelineId": timelineID, "timelineCode": input.Code,
		"status": input.Status, "version": int64(1),
	}); err != nil {
		return model.TimelineDefinition{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.TimelineDefinition{}, err
	}
	return s.TimelineDefinition(ctx, projectID, timelineID)
}

func (s *Store) UpdateTimelineDefinitionAudited(
	ctx context.Context,
	projectID, timelineID int64,
	user model.User,
	input model.TimelineDefinitionInput,
	event model.TimelineAuditEvent,
) (model.TimelineDefinition, error) {
	if s == nil || s.db == nil {
		return model.TimelineDefinition{}, errors.New("timeline database is unavailable")
	}
	document, err := json.Marshal(timelineDocument{Stages: input.Stages})
	if err != nil {
		return model.TimelineDefinition{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.TimelineDefinition{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE timeline_definitions SET
		timeline_code=?, timeline_name=?, description=?, status=?, definition_json=?,
		version=version+1, updated_by=?
		WHERE project_id=? AND timeline_id=? AND version=?`, input.Code, input.Name,
		input.Description, input.Status, document, user.ID, projectID, timelineID, input.Version)
	if err != nil {
		return model.TimelineDefinition{}, timelineMutationError(err)
	}
	if err := ensureTimelineMutationAffected(ctx, tx, result, projectID, timelineID); err != nil {
		return model.TimelineDefinition{}, err
	}
	if err := writeTimelineAudit(ctx, tx, user, event, map[string]any{
		"projectId": projectID, "timelineId": timelineID, "timelineCode": input.Code,
		"status": input.Status, "version": input.Version + 1,
	}); err != nil {
		return model.TimelineDefinition{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.TimelineDefinition{}, err
	}
	return s.TimelineDefinition(ctx, projectID, timelineID)
}

func (s *Store) DeleteTimelineDefinitionAudited(
	ctx context.Context,
	projectID, timelineID, version int64,
	user model.User,
	event model.TimelineAuditEvent,
) error {
	if s == nil || s.db == nil {
		return errors.New("timeline database is unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM timeline_definitions
		WHERE project_id=? AND timeline_id=? AND version=?`, projectID, timelineID, version)
	if err != nil {
		return err
	}
	if err := ensureTimelineMutationAffected(ctx, tx, result, projectID, timelineID); err != nil {
		return err
	}
	if err := writeTimelineAudit(ctx, tx, user, event, map[string]any{
		"projectId": projectID, "timelineId": timelineID, "version": version,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func scanTimelineDefinition(row interface{ Scan(...any) error }) (model.TimelineDefinition, error) {
	var definition model.TimelineDefinition
	var encoded []byte
	if err := row.Scan(
		&definition.ID, &definition.ProjectID, &definition.Code, &definition.Name,
		&definition.Description, &definition.Status, &encoded, &definition.Version,
		&definition.CreatedBy, &definition.UpdatedBy, &definition.CreatedAt, &definition.UpdatedAt,
	); err != nil {
		return model.TimelineDefinition{}, err
	}
	var document timelineDocument
	if err := json.Unmarshal(encoded, &document); err != nil {
		return model.TimelineDefinition{}, fmt.Errorf("decode timeline %d: %w", definition.ID, err)
	}
	definition.Stages = document.Stages
	if definition.Stages == nil {
		definition.Stages = make([]model.TimelineStage, 0)
	}
	return definition, nil
}

func ensureTimelineMutationAffected(
	ctx context.Context,
	tx *sql.Tx,
	result sql.Result,
	projectID, timelineID int64,
) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM timeline_definitions
		WHERE project_id=? AND timeline_id=?`, projectID, timelineID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return ErrConflict
}

func timelineMutationError(err error) error {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return ErrTimelineCodeExists
	}
	return err
}

func writeTimelineAudit(
	ctx context.Context,
	executor sqlExecutor,
	user model.User,
	event model.TimelineAuditEvent,
	metadata map[string]any,
) error {
	if event.Module != model.TimelineMaintenanceModule || strings.TrimSpace(event.Action) == "" {
		return errors.New("timeline audit metadata is invalid")
	}
	detail := make(map[string]any, len(metadata)+1)
	for key, value := range metadata {
		detail[key] = value
	}
	detail["message"] = event.Detail
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module,
		event.Action, event.Method, event.Path, event.IP, encoded)
	return err
}
