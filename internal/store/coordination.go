package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

var _ triage.CoordinationRepository = (*Store)(nil)

const coordinationSelect = `c.coordination_id, c.project_id, c.event_id,
	c.participant_type_codes, COALESCE(c.participant_names, ''),
	COALESCE(c.existing_issues, ''), COALESCE(c.improvement_suggestions, ''),
	c.department_id, c.owner_user_id, c.status, c.version,
	DATE_FORMAT(c.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(c.update_time, '%Y-%m-%d %H:%i:%s')`

// ListMassCasualtyCoordinations verifies parent-event row access and returns
// active nested records. It is read-only and has no audit side effect.
func (s *Store) ListMassCasualtyCoordinations(ctx context.Context, projectID, eventID int64, user model.User) ([]triage.MassCasualtyCoordination, error) {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+coordinationSelect+" FROM mass_casualty_coordinations c WHERE c.project_id=? AND c.event_id=? AND c.status='ACTIVE' ORDER BY c.create_time DESC, c.coordination_id DESC", projectID, eventID)
	if err != nil {
		return nil, fmt.Errorf("list mass casualty coordinations: %w", err)
	}
	defer rows.Close()
	values := make([]triage.MassCasualtyCoordination, 0)
	for rows.Next() {
		value, scanErr := scanCoordination(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mass casualty coordinations: %w", err)
	}
	return values, nil
}

// CreateMassCasualtyCoordinationAudited inserts one nested record and audit atomically.
func (s *Store) CreateMassCasualtyCoordinationAudited(ctx context.Context, projectID, eventID int64, user model.User, input triage.MassCasualtyCoordinationInput, event triage.AuditEvent) (triage.MassCasualtyCoordination, error) {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO mass_casualty_coordinations(
		project_id, event_id, participant_type_codes, participant_names,
		existing_issues, improvement_suggestions, department_id, owner_user_id,
		status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID, eventID,
		joinCodes(input.ParticipantTypeCodes), input.ParticipantNames, input.ExistingIssues,
		input.ImprovementSuggestions, user.DeptID, user.ID)
	if err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	coordinationID, err := result.LastInsertId()
	if err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID, "coordinationId": coordinationID}); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	if err := tx.Commit(); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	return s.getMassCasualtyCoordination(ctx, projectID, eventID, coordinationID)
}

// UpdateMassCasualtyCoordinationAudited applies a versioned nested update and audit atomically.
func (s *Store) UpdateMassCasualtyCoordinationAudited(ctx context.Context, projectID, eventID, coordinationID int64, user model.User, input triage.MassCasualtyCoordinationInput, event triage.AuditEvent) (triage.MassCasualtyCoordination, error) {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	if _, err := s.getMassCasualtyCoordination(ctx, projectID, eventID, coordinationID); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_coordinations
		SET participant_type_codes=?, participant_names=?, existing_issues=?,
			improvement_suggestions=?, version=version+1
		WHERE coordination_id=? AND project_id=? AND event_id=? AND status='ACTIVE' AND version=?`,
		joinCodes(input.ParticipantTypeCodes), input.ParticipantNames, input.ExistingIssues,
		input.ImprovementSuggestions, coordinationID, projectID, eventID, input.Version)
	if err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	if err := expectAffected(result); err != nil {
		return triage.MassCasualtyCoordination{}, ErrConflict
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID, "coordinationId": coordinationID}); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	if err := tx.Commit(); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	return s.getMassCasualtyCoordination(ctx, projectID, eventID, coordinationID)
}

// DeleteMassCasualtyCoordinationAudited soft-deletes one versioned nested row and audit atomically.
func (s *Store) DeleteMassCasualtyCoordinationAudited(ctx context.Context, projectID, eventID, coordinationID, version int64, user model.User, event triage.AuditEvent) error {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return err
	}
	if _, err := s.getMassCasualtyCoordination(ctx, projectID, eventID, coordinationID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_coordinations SET status='DELETED', version=version+1
		WHERE coordination_id=? AND project_id=? AND event_id=? AND status='ACTIVE' AND version=?`, coordinationID, projectID, eventID, version)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrConflict
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID, "coordinationId": coordinationID}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) getMassCasualtyCoordination(ctx context.Context, projectID, eventID, coordinationID int64) (triage.MassCasualtyCoordination, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+coordinationSelect+" FROM mass_casualty_coordinations c WHERE c.project_id=? AND c.event_id=? AND c.coordination_id=? AND c.status='ACTIVE'", projectID, eventID, coordinationID)
	value, err := scanCoordination(row)
	if errors.Is(err, sql.ErrNoRows) {
		return triage.MassCasualtyCoordination{}, ErrNotFound
	}
	return value, err
}

type coordinationScanner interface {
	Scan(...any) error
}

func scanCoordination(scanner coordinationScanner) (triage.MassCasualtyCoordination, error) {
	var value triage.MassCasualtyCoordination
	var participantCodes string
	if err := scanner.Scan(
		&value.ID, &value.ProjectID, &value.EventID, &participantCodes,
		&value.ParticipantNames, &value.ExistingIssues, &value.ImprovementSuggestions,
		&value.DepartmentID, &value.OwnerUserID, &value.Status, &value.Version,
		&value.CreatedAt, &value.UpdatedAt,
	); err != nil {
		return triage.MassCasualtyCoordination{}, err
	}
	value.ParticipantTypeCodes = splitCodes(participantCodes)
	return value, nil
}
