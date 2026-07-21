package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

var ErrEmergencyTimestampContract = errors.New("emergency patient timestamp contract is invalid")

const emergencyPatientHourExpression = "CAST(SUBSTRING(emg_dat, 12, 2) AS UNSIGNED)"

// EmergencyFourHourVisits returns six fixed four-hour buckets. Zero-count
// buckets represent the verified absence of matching rows, not sample data.
func (s *Store) EmergencyFourHourVisits(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error) {
	where, args, err := emergencyPatientRange(user, projectID, start, end)
	if err != nil {
		return nil, err
	}
	if err := s.requireEmergencyPatientTimes(ctx, where, args); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `SELECT FLOOR(`+emergencyPatientHourExpression+` / 4) AS hour_bucket, COUNT(*)
FROM patients WHERE `+where+` GROUP BY hour_bucket ORDER BY hour_bucket`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[int]int64, 6)
	for rows.Next() {
		var bucket int
		var count int64
		if err := rows.Scan(&bucket, &count); err != nil {
			return nil, err
		}
		if bucket < 0 || bucket > 5 {
			return nil, ErrEmergencyTimestampContract
		}
		counts[bucket] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	result := make([]model.EmergencyChartRow, 0, 6)
	for bucket := 0; bucket < 6; bucket++ {
		from, to := bucket*4, (bucket+1)*4
		result = append(result, model.EmergencyChartRow{
			Name:  fmt.Sprintf("%02d-%02d", from, to),
			Code:  fmt.Sprintf("%d", bucket),
			Count: counts[bucket],
		})
	}
	return result, nil
}

// EmergencyHourlyVisits returns all 24 hours so chart axes remain stable when
// the database has no visits in an hour.
func (s *Store) EmergencyHourlyVisits(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error) {
	where, args, err := emergencyPatientRange(user, projectID, start, end)
	if err != nil {
		return nil, err
	}
	if err := s.requireEmergencyPatientTimes(ctx, where, args); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `SELECT `+emergencyPatientHourExpression+` AS visit_hour, COUNT(*)
FROM patients WHERE `+where+` GROUP BY visit_hour ORDER BY visit_hour`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[int]int64, 24)
	for rows.Next() {
		var hour int
		var count int64
		if err := rows.Scan(&hour, &count); err != nil {
			return nil, err
		}
		if hour < 0 || hour > 23 {
			return nil, ErrEmergencyTimestampContract
		}
		counts[hour] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	result := make([]model.EmergencyChartRow, 0, 24)
	for hour := 0; hour < 24; hour++ {
		code := fmt.Sprintf("%02d", hour)
		result = append(result, model.EmergencyChartRow{Name: code + "点", Code: code, Count: counts[hour]})
	}
	return result, nil
}

// EmergencyDailyVisits groups real patient encounters by the date prefix in
// emg_dat, whose existing patient contract is YYYY-MM-DD[ HH:mm:ss].
func (s *Store) EmergencyDailyVisits(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error) {
	where, args, err := emergencyPatientRange(user, projectID, start, end)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT LEFT(emg_dat, 10) AS visit_date, COUNT(*)
FROM patients WHERE `+where+` GROUP BY visit_date ORDER BY visit_date`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]model.EmergencyChartRow, 0)
	for rows.Next() {
		var date string
		var count int64
		if err := rows.Scan(&date, &count); err != nil {
			return nil, err
		}
		result = append(result, model.EmergencyChartRow{Name: date, Code: date, Count: count})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// EmergencyTriageLevels groups the classification fields stored on patient
// encounters. Blank classifications stay visible as an explicit untriaged
// category so the aggregation does not silently discard real rows.
func (s *Store) EmergencyTriageLevels(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error) {
	where, args, err := emergencyPatientRange(user, projectID, start, end)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT TRIM(classification), TRIM(classification_name), COUNT(*)
FROM patients WHERE `+where+`
GROUP BY TRIM(classification), TRIM(classification_name)
ORDER BY CASE TRIM(classification)
  WHEN '1' THEN 1 WHEN '2' THEN 2 WHEN '3' THEN 3
  WHEN '4' THEN 4 WHEN '4A' THEN 4 WHEN '4a' THEN 4
  WHEN '4B' THEN 5 WHEN '4b' THEN 5 ELSE 99 END,
  TRIM(classification), TRIM(classification_name)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]model.EmergencyChartRow, 0)
	for rows.Next() {
		var code, name string
		var count int64
		if err := rows.Scan(&code, &name, &count); err != nil {
			return nil, err
		}
		if name == "" {
			name = code
		}
		if name == "" {
			name = "未分级"
		}
		result = append(result, model.EmergencyChartRow{Name: name, Code: code, Count: count})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func emergencyPatientRange(user model.User, projectID int64, start, end time.Time) (string, []any, error) {
	if projectID <= 0 {
		return "", nil, fmt.Errorf("project is required")
	}
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return "", nil, fmt.Errorf("valid emergency statistics range is required")
	}
	where := []string{"project_id = ?", "emg_dat >= ?", "emg_dat < ?"}
	args := []any{projectID, start.Format("2006-01-02"), end.Format("2006-01-02")}
	if scope, scopeArgs := patientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	return strings.Join(where, " AND "), args, nil
}

func (s *Store) requireEmergencyPatientTimes(ctx context.Context, where string, args []any) error {
	var invalid int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM patients WHERE `+where+`
AND (CHAR_LENGTH(emg_dat) < 13
  OR SUBSTRING(emg_dat, 12, 2) NOT REGEXP '^[0-9]{2}$'
  OR `+emergencyPatientHourExpression+` > 23)`, args...).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid > 0 {
		return ErrEmergencyTimestampContract
	}
	return nil
}
