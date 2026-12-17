package aestheticstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (s *Store) applyTreatmentImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		customerID, err := lookupCustomerID(ctx, tx, actor.ProjectID, importString(row.data, "customer_no"))
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		catalogID, err := lookupCatalogID(ctx, tx, actor.ProjectID, importString(row.data, "item_code"))
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		var appointmentID any
		if no := importString(row.data, "appointment_no"); no != "" {
			var id int64
			if err := tx.QueryRowContext(ctx, `SELECT appointment_id FROM appointments WHERE project_id=? AND appointment_no=? AND customer_id=? FOR UPDATE`, actor.ProjectID, no, customerID).Scan(&id); err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			appointmentID = id
		}
		var orderItemID any
		if no := importString(row.data, "order_no"); no != "" {
			var id int64
			if err := tx.QueryRowContext(ctx, `
				SELECT oi.order_item_id FROM orders o JOIN order_items oi ON oi.project_id=o.project_id AND oi.order_id=o.order_id
				WHERE o.project_id=? AND o.order_no=? AND o.customer_id=? AND oi.item_type='SERVICE' AND oi.item_code=?
				ORDER BY oi.order_item_id LIMIT 1 FOR UPDATE`, actor.ProjectID, no, customerID, importString(row.data, "item_code")).Scan(&id); err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			orderItemID = id
		}
		started, _ := parseImportTimeValue(row.data, "started_at", false)
		ended := importTimeOrNil(row.data, "ended_at")
		var parameters any
		if raw := importString(row.data, "parameters_json"); raw != "" {
			parameters = json.RawMessage(raw)
		}
		practitionerID, _ := importPositiveInt64(row.data, "practitioner_employee_no")
		result, err := tx.ExecContext(ctx, `
			INSERT INTO treatment_records(project_id,record_no,customer_id,appointment_id,order_item_id,treatment_plan_item_id,catalog_item_id,practitioner_user_id,assistant_user_ids_json,treatment_started_at,treatment_ended_at,treatment_site,parameters_json,procedure_notes,outcome_notes,status,signed_at,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,NULL,?,?,NULL,?,?,?,?,?,?,'DRAFT',NULL,1,?,?,?,?)`, actor.ProjectID, importString(row.data, "record_no"), customerID,
			appointmentID, orderItemID, catalogID, practitionerID, started.UTC(), ended, importString(row.data, "treatment_site"), parameters,
			importString(row.data, "procedure_notes"), importString(row.data, "outcome_notes"), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
		id, _ := result.LastInsertId()
		if err := s.writeChange(ctx, tx, actor, "treatment", id, "imported", nil, map[string]any{"treatmentRecordId": id, "recordNo": importString(row.data, "record_no"), "status": "DRAFT"}); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) applyFollowUpImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		customerID, err := lookupCustomerID(ctx, tx, actor.ProjectID, importString(row.data, "customer_no"))
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		var treatmentID any
		if no := importString(row.data, "treatment_record_no"); no != "" {
			var id int64
			if err := tx.QueryRowContext(ctx, `SELECT treatment_record_id FROM treatment_records WHERE project_id=? AND record_no=? AND customer_id=? FOR UPDATE`, actor.ProjectID, no, customerID).Scan(&id); err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			treatmentID = id
		}
		due, _ := parseImportTimeValue(row.data, "due_at", false)
		completed := importTimeOrNil(row.data, "completed_at")
		assigneeID, _ := importPositiveInt64(row.data, "assignee_employee_no")
		result, err := tx.ExecContext(ctx, `
			INSERT INTO follow_ups(project_id,follow_up_no,customer_id,treatment_record_id,follow_up_type,channel,due_at,assignee_user_id,status,outcome,notes,completed_at,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, importString(row.data, "follow_up_no"), customerID, treatmentID,
			importString(row.data, "follow_up_type"), importString(row.data, "channel"), due.UTC(), assigneeID, importString(row.data, "status"),
			importString(row.data, "outcome"), importString(row.data, "notes"), completed, actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
		id, _ := result.LastInsertId()
		if err := s.writeChange(ctx, tx, actor, "follow_up", id, "imported", nil, map[string]any{"followUpId": id, "followUpNo": importString(row.data, "follow_up_no"), "status": importString(row.data, "status")}); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

// importCodeLookup 登记按编码查 ID 的表与列（仅内部常量，禁止外部输入拼 SQL）。
type importCodeLookup struct{ idColumn, table, codeColumn string }

var importCodeLookups = map[string]importCodeLookup{
	"catalog": {"catalog_item_id", "catalog_items", "item_code"},
	"package": {"package_id", "packages", "package_code"},
}

func lookupImportCodeID(ctx context.Context, queryer rowQueryer, kind string, projectID int64, code string) (int64, error) {
	spec := importCodeLookups[kind]
	var id int64
	query := "SELECT " + spec.idColumn + " FROM " + spec.table + " WHERE project_id=? AND " + spec.codeColumn + "=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1"
	err := queryer.QueryRowContext(ctx, query, projectID, code).Scan(&id)
	return id, err
}

func lookupCatalogID(ctx context.Context, queryer rowQueryer, projectID int64, code string) (int64, error) {
	return lookupImportCodeID(ctx, queryer, "catalog", projectID, code)
}

func lookupPackageID(ctx context.Context, queryer rowQueryer, projectID int64, code string) (int64, error) {
	return lookupImportCodeID(ctx, queryer, "package", projectID, code)
}

func groupImportRows(rows []importValidatedRow, field string) map[string][]importValidatedRow {
	result := make(map[string][]importValidatedRow)
	for _, row := range rows {
		key := importString(row.data, field)
		result[key] = append(result[key], row)
	}
	return result
}

func sortedImportGroupKeys(groups map[string][]importValidatedRow) []string {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func importTagsJSON(data map[string]any) (any, error) {
	value, exists := importValue(data, "tags")
	if !exists || value == nil || importText(value) == "" {
		return nil, nil
	}
	var tags []string
	switch typed := value.(type) {
	case string:
		for _, item := range strings.Split(typed, ",") {
			if item = strings.TrimSpace(item); item != "" {
				tags = append(tags, item)
			}
		}
	case []string:
		tags = append(tags, typed...)
	case []any:
		for _, item := range typed {
			if text := importText(item); text != "" {
				tags = append(tags, text)
			}
		}
	default:
		return nil, aesthetic.ErrInvalidInput
	}
	return json.Marshal(tags)
}

func importDateOrNil(data map[string]any, key string) any {
	value, ok := parseImportTimeValue(data, key, true)
	if !ok {
		return nil
	}
	return value.Format(time.DateOnly)
}

func importTimeOrNil(data map[string]any, key string) any {
	value, ok := parseImportTimeValue(data, key, false)
	if !ok {
		return nil
	}
	return value.UTC()
}

func importSourceNumber(prefix, batch, row string) string {
	digest := sha256.Sum256([]byte(batch + "\x00" + row))
	return prefix + "-" + hex.EncodeToString(digest[:])[:32]
}

func importFinanceIdempotency(importID int64, operation, transaction string) string {
	return fmt.Sprintf("import:%d:%s:%s", importID, operation, transaction)
}

func importBusinessDate(value time.Time) string {
	location, err := time.LoadLocation(importTimezone)
	if err != nil {
		return value.UTC().Format(time.DateOnly)
	}
	return value.In(location).Format(time.DateOnly)
}

func importedOrderStatus(total, paid, refunded int64) string {
	if paid > 0 && refunded == paid {
		return "REFUNDED"
	}
	if paid == total && total > 0 {
		return "PAID"
	}
	if paid > 0 {
		return "PARTIALLY_PAID"
	}
	return "CONFIRMED"
}

func lockImportResourceSchedule(ctx context.Context, tx *sql.Tx, projectID, storeID, resourceID int64, start, end time.Time) error {
	location, err := time.LoadLocation(importTimezone)
	if err != nil {
		return err
	}
	localStart, localEnd := start.In(location), end.In(location)
	if localStart.Format(time.DateOnly) != localEnd.Format(time.DateOnly) {
		return aesthetic.ErrAppointmentConflict
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		SELECT work_schedule_id FROM resource_work_schedules
		WHERE project_id=? AND aesthetic_store_id=? AND resource_id=? AND schedule_date=? AND status='AVAILABLE'
		  AND start_time<=? AND end_time>=?
		ORDER BY start_time LIMIT 1 FOR UPDATE`, projectID, storeID, resourceID, localStart.Format(time.DateOnly), localStart.Format(time.TimeOnly), localEnd.Format(time.TimeOnly)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrAppointmentConflict
	}
	return err
}

func normalizeDBMoney(value string) string {
	value = strings.TrimSpace(value)
	if strings.Contains(value, ".") {
		parts := strings.SplitN(value, ".", 2)
		return parts[0] + "." + (parts[1] + "00")[:2]
	}
	return value + ".00"
}

func normalizeImportWriteError(err error) error {
	if isDuplicate(err) {
		return aesthetic.ErrConflict
	}
	return err
}

func normalizeImportReferenceError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrConflict
	}
	return err
}

func importApplyError(rowNumber int64, err error) error {
	return fmt.Errorf("import row %d: %w", rowNumber, err)
}
