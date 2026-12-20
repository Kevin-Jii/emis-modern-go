package aestheticstore

import (
	"context"
	"database/sql"
	"errors"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
)

func (s *Store) CustomerTimeline(ctx context.Context, projectID, customerID int64) (aesthetic.CustomerTimeline, error) {
	if projectID <= 0 || customerID <= 0 {
		return aesthetic.CustomerTimeline{}, aesthetic.ErrInvalidInput
	}
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, s.db, aesthetic.ErrNotFound, "customers", campusID, narrowing,
		"project_id=? AND customer_id=?", projectID, customerID); err != nil {
		return aesthetic.CustomerTimeline{}, err
	}
	var found int64
	if err := s.db.QueryRowContext(ctx, `SELECT customer_id FROM customers WHERE project_id=? AND customer_id=? AND deleted_at IS NULL`, projectID, customerID).Scan(&found); errors.Is(err, sql.ErrNoRows) {
		return aesthetic.CustomerTimeline{}, aesthetic.ErrNotFound
	} else if err != nil {
		return aesthetic.CustomerTimeline{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT event_type,event_id,occurred_at,title,status
		FROM (
			SELECT 'APPOINTMENT' event_type,appointment_id event_id,scheduled_start occurred_at,CONCAT('Appointment ',appointment_no) title,status
			FROM appointments WHERE project_id=? AND customer_id=?
			UNION ALL
			SELECT 'CONSULTATION',consultation_id,created_at,CONCAT('Consultation ',consultation_no),status
			FROM consultations WHERE project_id=? AND customer_id=?
			UNION ALL
			SELECT 'TREATMENT_PLAN',treatment_plan_id,created_at,CONCAT('Treatment plan ',plan_no,' - ',title),status
			FROM treatment_plans WHERE project_id=? AND customer_id=?
			UNION ALL
			SELECT 'ORDER',order_id,created_at,CONCAT('Order ',order_no),status
			FROM orders WHERE project_id=? AND customer_id=?
			UNION ALL
			SELECT 'TREATMENT',treatment_record_id,treatment_started_at,CONCAT('Treatment ',record_no),status
			FROM treatment_records WHERE project_id=? AND customer_id=?
			UNION ALL
			SELECT 'CONSENT',consent_signature_id,signed_at,CONCAT('Consent signed by ',signer_name),status
			FROM consent_signatures WHERE project_id=? AND customer_id=?
			UNION ALL
			SELECT 'FOLLOW_UP',follow_up_id,due_at,CONCAT('Follow-up ',channel),status
			FROM follow_ups WHERE project_id=? AND customer_id=?
		) timeline
		ORDER BY occurred_at DESC,event_id DESC
		LIMIT 200`, projectID, customerID, projectID, customerID, projectID, customerID, projectID, customerID, projectID, customerID, projectID, customerID, projectID, customerID)
	if err != nil {
		return aesthetic.CustomerTimeline{}, err
	}
	defer rows.Close()
	items := make([]aesthetic.CustomerTimelineItem, 0)
	for rows.Next() {
		var item aesthetic.CustomerTimelineItem
		if err := rows.Scan(&item.EventType, &item.EventID, &item.OccurredAt, &item.Title, &item.Status); err != nil {
			return aesthetic.CustomerTimeline{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return aesthetic.CustomerTimeline{}, err
	}
	return aesthetic.CustomerTimeline{ProjectID: projectID, CustomerID: customerID, Items: items}, nil
}
