package store

import "context"

// ensureMassCasualtyEventProjectIndex repairs databases created from the
// earlier event migration, where the composite parent key was omitted. A
// fresh database receives the same key from 009_mass_casualty_events.sql.
func (s *Store) ensureMassCasualtyEventProjectIndex(ctx context.Context) error {
	var tableCount int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema=DATABASE() AND table_name='mass_casualty_events'`).Scan(&tableCount); err != nil {
		return err
	}
	if tableCount == 0 {
		return nil
	}

	var indexCount int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.statistics
		WHERE table_schema=DATABASE()
		  AND table_name='mass_casualty_events'
		  AND index_name='uk_mass_casualty_event_project'`).Scan(&indexCount); err != nil {
		return err
	}
	if indexCount > 0 {
		return nil
	}

	_, err := s.db.ExecContext(ctx, `
		ALTER TABLE mass_casualty_events
		ADD UNIQUE KEY uk_mass_casualty_event_project (event_id, project_id)`)
	return err
}
