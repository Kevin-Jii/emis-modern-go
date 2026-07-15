package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/equipment"
	"emis-unified-go/internal/model"
)

var _ equipment.Repository = (*Store)(nil)

const equipmentDeviceSelect = `d.device_id, d.project_id, d.device_type_code,
	COALESCE(di.info, d.device_type_code), d.device_no, d.order_num, d.device_state,
	COALESCE(NULLIF(creator.real_name, ''), NULLIF(creator.nick_name, ''), creator.user_name, ''),
	l.loan_id, l.borrower_name, l.borrower_phone,
	DATE_FORMAT(l.lent_at, '%Y-%m-%d %H:%i:%s'), l.lender_name, l.version,
	r.repair_id, DATE_FORMAT(r.sent_at, '%Y-%m-%d %H:%i:%s'), r.sender_name, r.version,
	d.department_id, d.owner_user_id, d.status, d.version,
	DATE_FORMAT(d.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(d.update_time, '%Y-%m-%d %H:%i:%s')`

const equipmentDeviceJoins = `
	LEFT JOIN project_dictionary_items di ON di.project_id=d.project_id
		AND di.type_code='LEASE_DEVICE_TYPE' AND di.info_code=d.device_type_code AND di.status='0'
	LEFT JOIN users creator ON creator.user_id=d.owner_user_id
	LEFT JOIN equipment_loans l ON l.project_id=d.project_id AND l.device_id=d.device_id
		AND l.status='ACTIVE' AND l.loan_state='BORROWED'
	LEFT JOIN equipment_repairs r ON r.project_id=d.project_id AND r.device_id=d.device_id
		AND r.status='ACTIVE' AND r.repair_state='IN_PROGRESS'`

const equipmentLoanSelect = `l.loan_id, l.project_id, l.device_id, d.device_type_code,
	COALESCE(di.info, d.device_type_code), d.device_no, l.borrower_name, l.borrower_phone,
	DATE_FORMAT(l.lent_at, '%Y-%m-%d %H:%i:%s'), l.lender_name,
	COALESCE(DATE_FORMAT(l.returned_at, '%Y-%m-%d %H:%i:%s'), ''), COALESCE(l.receiver_name, ''),
	l.loan_state, l.department_id, l.owner_user_id, l.status, l.version,
	DATE_FORMAT(l.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(l.update_time, '%Y-%m-%d %H:%i:%s')`

const equipmentLoanJoins = `
	JOIN equipment_devices d ON d.device_id=l.device_id AND d.project_id=l.project_id
	LEFT JOIN project_dictionary_items di ON di.project_id=d.project_id
		AND di.type_code='LEASE_DEVICE_TYPE' AND di.info_code=d.device_type_code AND di.status='0'`

const equipmentRepairSelect = `r.repair_id, r.project_id, r.device_id, d.device_type_code,
	COALESCE(di.info, d.device_type_code), d.device_no,
	DATE_FORMAT(r.sent_at, '%Y-%m-%d %H:%i:%s'), r.sender_name,
	COALESCE(DATE_FORMAT(r.completed_at, '%Y-%m-%d %H:%i:%s'), ''), COALESCE(r.confirmer_name, ''),
	r.repair_state, r.department_id, r.owner_user_id, r.status, r.version,
	DATE_FORMAT(r.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(r.update_time, '%Y-%m-%d %H:%i:%s')`

const equipmentRepairJoins = `
	JOIN equipment_devices d ON d.device_id=r.device_id AND d.project_id=r.project_id
	LEFT JOIN project_dictionary_items di ON di.project_id=d.project_id
		AND di.type_code='LEASE_DEVICE_TYPE' AND di.info_code=d.device_type_code AND di.status='0'`

// ListEquipmentDevices returns one project and row-scope filtered inventory page.
// It is read-only and does not write audit records or call external systems.
func (s *Store) ListEquipmentDevices(ctx context.Context, projectID int64, user model.User, query equipment.DeviceQuery) (equipment.DevicePage, error) {
	where := []string{"d.project_id=?", "d.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := registrationScope(user, projectID, "d"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.DeviceTypeCode != "" {
		where = append(where, "d.device_type_code=?")
		args = append(args, query.DeviceTypeCode)
	}
	if query.DeviceState != "" {
		where = append(where, "d.device_state=?")
		args = append(args, query.DeviceState)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM equipment_devices d WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return equipment.DevicePage{}, fmt.Errorf("count equipment devices: %w", err)
	}
	page := equipment.DevicePage{Rows: []equipment.Device{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+equipmentDeviceSelect+" FROM equipment_devices d "+equipmentDeviceJoins+" WHERE "+whereSQL+" ORDER BY d.order_num, d.device_id LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return equipment.DevicePage{}, fmt.Errorf("list equipment devices: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		device, scanErr := scanEquipmentDevice(rows)
		if scanErr != nil {
			return equipment.DevicePage{}, scanErr
		}
		page.Rows = append(page.Rows, device)
	}
	if err := rows.Err(); err != nil {
		return equipment.DevicePage{}, fmt.Errorf("iterate equipment devices: %w", err)
	}
	return page, nil
}

// CreateEquipmentDeviceAudited inserts one inventory row and its audit event
// in the same transaction. The device type must exist in the project dictionary.
func (s *Store) CreateEquipmentDeviceAudited(ctx context.Context, projectID int64, user model.User, input equipment.DeviceInput, event equipment.AuditEvent) (equipment.Device, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Device{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := requireEquipmentType(ctx, tx, projectID, input.DeviceTypeCode); err != nil {
		return equipment.Device{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO equipment_devices(
		project_id, device_type_code, device_no, order_num, device_state,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, 'AVAILABLE', ?, ?, 'ACTIVE', 1)`,
		projectID, input.DeviceTypeCode, input.DeviceNumber, input.OrderNumber, user.DeptID, user.ID)
	if isDuplicateKey(err) {
		return equipment.Device{}, ErrConflict
	}
	if err != nil {
		return equipment.Device{}, err
	}
	deviceID, err := result.LastInsertId()
	if err != nil {
		return equipment.Device{}, err
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID}); err != nil {
		return equipment.Device{}, err
	}
	if err := tx.Commit(); err != nil {
		return equipment.Device{}, err
	}
	return s.getEquipmentDevice(ctx, projectID, deviceID, user)
}

// UpdateEquipmentDeviceAudited applies a scoped optimistic inventory update
// and audit event atomically without changing operational device state.
func (s *Store) UpdateEquipmentDeviceAudited(ctx context.Context, projectID, deviceID int64, user model.User, input equipment.DeviceInput, event equipment.AuditEvent) (equipment.Device, error) {
	if _, err := s.getEquipmentDevice(ctx, projectID, deviceID, user); err != nil {
		return equipment.Device{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Device{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := requireEquipmentType(ctx, tx, projectID, input.DeviceTypeCode); err != nil {
		return equipment.Device{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE equipment_devices
		SET device_type_code=?, device_no=?, order_num=?, version=version+1
		WHERE device_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
		input.DeviceTypeCode, input.DeviceNumber, input.OrderNumber, deviceID, projectID, input.Version)
	if isDuplicateKey(err) {
		return equipment.Device{}, ErrConflict
	}
	if err != nil {
		return equipment.Device{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Device{}, ErrConflict
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID}); err != nil {
		return equipment.Device{}, err
	}
	if err := tx.Commit(); err != nil {
		return equipment.Device{}, err
	}
	return s.getEquipmentDevice(ctx, projectID, deviceID, user)
}

// DeleteEquipmentDeviceAudited soft-deletes one available device using its
// current version and commits the audit row in the same transaction.
func (s *Store) DeleteEquipmentDeviceAudited(ctx context.Context, projectID, deviceID, version int64, user model.User, event equipment.AuditEvent) error {
	device, err := s.getEquipmentDevice(ctx, projectID, deviceID, user)
	if err != nil {
		return err
	}
	if device.DeviceState != equipment.DeviceStateAvailable {
		return equipment.ErrDeviceUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE equipment_devices
		SET status='DELETED', version=version+1
		WHERE device_id=? AND project_id=? AND status='ACTIVE' AND device_state='AVAILABLE' AND version=?`, deviceID, projectID, version)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrConflict
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID}); err != nil {
		return err
	}
	return tx.Commit()
}

// ListEquipmentLoans returns project and row-scope filtered loan history.
func (s *Store) ListEquipmentLoans(ctx context.Context, projectID int64, user model.User, query equipment.LoanQuery) (equipment.LoanPage, error) {
	where := []string{"l.project_id=?", "l.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := registrationScope(user, projectID, "l"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.StartDate != "" {
		where = append(where, "l.lent_at>=?", "l.lent_at<=?")
		args = append(args, query.StartDate+" 00:00:00", query.EndDate+" 23:59:59")
	}
	if query.LoanState != "" {
		where = append(where, "l.loan_state=?")
		args = append(args, query.LoanState)
	}
	if query.DeviceTypeCode != "" {
		where = append(where, "d.device_type_code=?")
		args = append(args, query.DeviceTypeCode)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM equipment_loans l "+equipmentLoanJoins+" WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return equipment.LoanPage{}, fmt.Errorf("count equipment loans: %w", err)
	}
	page := equipment.LoanPage{Rows: []equipment.Loan{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+equipmentLoanSelect+" FROM equipment_loans l "+equipmentLoanJoins+" WHERE "+whereSQL+" ORDER BY l.lent_at DESC, l.loan_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return equipment.LoanPage{}, fmt.Errorf("list equipment loans: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		loan, scanErr := scanEquipmentLoan(rows)
		if scanErr != nil {
			return equipment.LoanPage{}, scanErr
		}
		page.Rows = append(page.Rows, loan)
	}
	if err := rows.Err(); err != nil {
		return equipment.LoanPage{}, fmt.Errorf("iterate equipment loans: %w", err)
	}
	return page, nil
}

// CreateEquipmentLoanAudited changes an available device to LOANED, inserts
// its loan row, and writes audit in one transaction.
func (s *Store) CreateEquipmentLoanAudited(ctx context.Context, projectID, deviceID int64, user model.User, input equipment.LoanInput, event equipment.AuditEvent) (equipment.Loan, error) {
	device, err := s.getEquipmentDevice(ctx, projectID, deviceID, user)
	if err != nil {
		return equipment.Loan{}, err
	}
	if device.DeviceState != equipment.DeviceStateAvailable {
		return equipment.Loan{}, equipment.ErrDeviceUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Loan{}, err
	}
	defer func() { _ = tx.Rollback() }()
	lenderID, lenderName, err := resolveProjectEmployee(ctx, tx, projectID, input.LenderEmployeeNo, user)
	if err != nil {
		return equipment.Loan{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE equipment_devices SET device_state='LOANED', version=version+1
		WHERE device_id=? AND project_id=? AND status='ACTIVE' AND device_state='AVAILABLE' AND version=?`, deviceID, projectID, input.DeviceVersion)
	if err != nil {
		return equipment.Loan{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Loan{}, ErrConflict
	}
	result, err = tx.ExecContext(ctx, `INSERT INTO equipment_loans(
		project_id, device_id, borrower_name, borrower_phone, lent_at,
		lender_user_id, lender_name, loan_state, department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, 'BORROWED', ?, ?, 'ACTIVE', 1)`, projectID, deviceID,
		input.BorrowerName, input.BorrowerPhone, input.LentAt, lenderID, lenderName, user.DeptID, user.ID)
	if isDuplicateKey(err) {
		return equipment.Loan{}, ErrConflict
	}
	if err != nil {
		return equipment.Loan{}, err
	}
	loanID, err := result.LastInsertId()
	if err != nil {
		return equipment.Loan{}, err
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID, "loanId": loanID}); err != nil {
		return equipment.Loan{}, err
	}
	if err := tx.Commit(); err != nil {
		return equipment.Loan{}, err
	}
	return s.getEquipmentLoan(ctx, projectID, deviceID, loanID, user)
}

// ReturnEquipmentLoanAudited completes one visible loan and releases its device
// with independent optimistic versions in one transaction.
func (s *Store) ReturnEquipmentLoanAudited(ctx context.Context, projectID, deviceID, loanID int64, user model.User, input equipment.LoanReturnInput, event equipment.AuditEvent) (equipment.Loan, error) {
	device, err := s.getEquipmentDevice(ctx, projectID, deviceID, user)
	if err != nil {
		return equipment.Loan{}, err
	}
	loan, err := s.getEquipmentLoan(ctx, projectID, deviceID, loanID, user)
	if err != nil {
		return equipment.Loan{}, err
	}
	if device.DeviceState != equipment.DeviceStateLoaned || loan.LoanState != equipment.LoanStateBorrowed {
		return equipment.Loan{}, equipment.ErrDeviceUnavailable
	}
	if before(input.ReturnedAt, loan.LentAt) {
		return equipment.Loan{}, equipment.ErrInvalidLoan
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Loan{}, err
	}
	defer func() { _ = tx.Rollback() }()
	receiverID, receiverName, err := resolveProjectEmployee(ctx, tx, projectID, input.ReceiverEmployeeNo, user)
	if err != nil {
		return equipment.Loan{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE equipment_loans
		SET returned_at=?, receiver_user_id=?, receiver_name=?, loan_state='RETURNED', version=version+1
		WHERE loan_id=? AND project_id=? AND device_id=? AND status='ACTIVE' AND loan_state='BORROWED' AND version=?`,
		input.ReturnedAt, receiverID, receiverName, loanID, projectID, deviceID, input.Version)
	if err != nil {
		return equipment.Loan{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Loan{}, ErrConflict
	}
	result, err = tx.ExecContext(ctx, `UPDATE equipment_devices SET device_state='AVAILABLE', version=version+1
		WHERE device_id=? AND project_id=? AND status='ACTIVE' AND device_state='LOANED' AND version=?`, deviceID, projectID, input.DeviceVersion)
	if err != nil {
		return equipment.Loan{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Loan{}, ErrConflict
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID, "loanId": loanID}); err != nil {
		return equipment.Loan{}, err
	}
	if err := tx.Commit(); err != nil {
		return equipment.Loan{}, err
	}
	return s.getEquipmentLoan(ctx, projectID, deviceID, loanID, user)
}

// ListEquipmentRepairs returns project and row-scope filtered repair history.
func (s *Store) ListEquipmentRepairs(ctx context.Context, projectID int64, user model.User, query equipment.RepairQuery) (equipment.RepairPage, error) {
	where := []string{"r.project_id=?", "r.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := registrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.DeviceTypeCode != "" {
		where = append(where, "d.device_type_code=?")
		args = append(args, query.DeviceTypeCode)
	}
	if query.RepairState != "" {
		where = append(where, "r.repair_state=?")
		args = append(args, query.RepairState)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM equipment_repairs r "+equipmentRepairJoins+" WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return equipment.RepairPage{}, fmt.Errorf("count equipment repairs: %w", err)
	}
	page := equipment.RepairPage{Rows: []equipment.Repair{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+equipmentRepairSelect+" FROM equipment_repairs r "+equipmentRepairJoins+" WHERE "+whereSQL+" ORDER BY r.sent_at DESC, r.repair_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return equipment.RepairPage{}, fmt.Errorf("list equipment repairs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		repair, scanErr := scanEquipmentRepair(rows)
		if scanErr != nil {
			return equipment.RepairPage{}, scanErr
		}
		page.Rows = append(page.Rows, repair)
	}
	if err := rows.Err(); err != nil {
		return equipment.RepairPage{}, fmt.Errorf("iterate equipment repairs: %w", err)
	}
	return page, nil
}

// CreateEquipmentRepairAudited changes an available device to REPAIRING,
// inserts its repair row, and writes audit in one transaction.
func (s *Store) CreateEquipmentRepairAudited(ctx context.Context, projectID, deviceID int64, user model.User, input equipment.RepairInput, event equipment.AuditEvent) (equipment.Repair, error) {
	device, err := s.getEquipmentDevice(ctx, projectID, deviceID, user)
	if err != nil {
		return equipment.Repair{}, err
	}
	if device.DeviceState != equipment.DeviceStateAvailable {
		return equipment.Repair{}, equipment.ErrDeviceUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Repair{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE equipment_devices SET device_state='REPAIRING', version=version+1
		WHERE device_id=? AND project_id=? AND status='ACTIVE' AND device_state='AVAILABLE' AND version=?`, deviceID, projectID, input.DeviceVersion)
	if err != nil {
		return equipment.Repair{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Repair{}, ErrConflict
	}
	senderName := displayUserName(user)
	result, err = tx.ExecContext(ctx, `INSERT INTO equipment_repairs(
		project_id, device_id, sent_at, sender_user_id, sender_name, repair_state,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, 'IN_PROGRESS', ?, ?, 'ACTIVE', 1)`,
		projectID, deviceID, input.SentAt, user.ID, senderName, user.DeptID, user.ID)
	if isDuplicateKey(err) {
		return equipment.Repair{}, ErrConflict
	}
	if err != nil {
		return equipment.Repair{}, err
	}
	repairID, err := result.LastInsertId()
	if err != nil {
		return equipment.Repair{}, err
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID, "repairId": repairID}); err != nil {
		return equipment.Repair{}, err
	}
	if err := tx.Commit(); err != nil {
		return equipment.Repair{}, err
	}
	return s.getEquipmentRepair(ctx, projectID, deviceID, repairID, user)
}

// CompleteEquipmentRepairAudited completes one visible repair and releases its
// device with independent optimistic versions in one transaction.
func (s *Store) CompleteEquipmentRepairAudited(ctx context.Context, projectID, deviceID, repairID int64, user model.User, input equipment.RepairCompleteInput, event equipment.AuditEvent) (equipment.Repair, error) {
	device, err := s.getEquipmentDevice(ctx, projectID, deviceID, user)
	if err != nil {
		return equipment.Repair{}, err
	}
	repair, err := s.getEquipmentRepair(ctx, projectID, deviceID, repairID, user)
	if err != nil {
		return equipment.Repair{}, err
	}
	if device.DeviceState != equipment.DeviceStateRepairing || repair.RepairState != equipment.RepairStateInProgress {
		return equipment.Repair{}, equipment.ErrDeviceUnavailable
	}
	if before(input.CompletedAt, repair.SentAt) {
		return equipment.Repair{}, equipment.ErrInvalidRepair
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Repair{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE equipment_repairs
		SET completed_at=?, confirmer_user_id=?, confirmer_name=?, repair_state='COMPLETED', version=version+1
		WHERE repair_id=? AND project_id=? AND device_id=? AND status='ACTIVE' AND repair_state='IN_PROGRESS' AND version=?`,
		input.CompletedAt, user.ID, displayUserName(user), repairID, projectID, deviceID, input.Version)
	if err != nil {
		return equipment.Repair{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Repair{}, ErrConflict
	}
	result, err = tx.ExecContext(ctx, `UPDATE equipment_devices SET device_state='AVAILABLE', version=version+1
		WHERE device_id=? AND project_id=? AND status='ACTIVE' AND device_state='REPAIRING' AND version=?`, deviceID, projectID, input.DeviceVersion)
	if err != nil {
		return equipment.Repair{}, err
	}
	if err := expectAffected(result); err != nil {
		return equipment.Repair{}, ErrConflict
	}
	if err := writeEquipmentAudit(ctx, tx, user, event, map[string]any{"deviceId": deviceID, "repairId": repairID}); err != nil {
		return equipment.Repair{}, err
	}
	if err := tx.Commit(); err != nil {
		return equipment.Repair{}, err
	}
	return s.getEquipmentRepair(ctx, projectID, deviceID, repairID, user)
}

// RecordEquipmentAudit writes one non-transactional audit row for an external
// read after that call has completed. Metadata must not contain visit-card values.
func (s *Store) RecordEquipmentAudit(ctx context.Context, user model.User, event equipment.AuditEvent, metadata map[string]any) error {
	return writeEquipmentAudit(ctx, s.db, user, event, metadata)
}

func (s *Store) getEquipmentDevice(ctx context.Context, projectID, deviceID int64, user model.User) (equipment.Device, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+equipmentDeviceSelect+" FROM equipment_devices d "+equipmentDeviceJoins+" WHERE d.project_id=? AND d.device_id=? AND d.status='ACTIVE'", projectID, deviceID)
	device, err := scanEquipmentDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return equipment.Device{}, ErrNotFound
	}
	if err != nil {
		return equipment.Device{}, err
	}
	if !authz.CanAccessRow(user, projectID, device.DepartmentID, device.OwnerUserID) {
		return equipment.Device{}, ErrAccessDenied
	}
	return device, nil
}

func (s *Store) getEquipmentLoan(ctx context.Context, projectID, deviceID, loanID int64, user model.User) (equipment.Loan, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+equipmentLoanSelect+" FROM equipment_loans l "+equipmentLoanJoins+" WHERE l.project_id=? AND l.device_id=? AND l.loan_id=? AND l.status='ACTIVE'", projectID, deviceID, loanID)
	loan, err := scanEquipmentLoan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return equipment.Loan{}, ErrNotFound
	}
	if err != nil {
		return equipment.Loan{}, err
	}
	if !authz.CanAccessRow(user, projectID, loan.DepartmentID, loan.OwnerUserID) {
		return equipment.Loan{}, ErrAccessDenied
	}
	return loan, nil
}

func (s *Store) getEquipmentRepair(ctx context.Context, projectID, deviceID, repairID int64, user model.User) (equipment.Repair, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+equipmentRepairSelect+" FROM equipment_repairs r "+equipmentRepairJoins+" WHERE r.project_id=? AND r.device_id=? AND r.repair_id=? AND r.status='ACTIVE'", projectID, deviceID, repairID)
	repair, err := scanEquipmentRepair(row)
	if errors.Is(err, sql.ErrNoRows) {
		return equipment.Repair{}, ErrNotFound
	}
	if err != nil {
		return equipment.Repair{}, err
	}
	if !authz.CanAccessRow(user, projectID, repair.DepartmentID, repair.OwnerUserID) {
		return equipment.Repair{}, ErrAccessDenied
	}
	return repair, nil
}

type equipmentScanner interface {
	Scan(...any) error
}

func scanEquipmentDevice(scanner equipmentScanner) (equipment.Device, error) {
	var value equipment.Device
	var loanID, loanVersion, repairID, repairVersion sql.NullInt64
	var borrowerName, borrowerPhone, lentAt, lenderName sql.NullString
	var sentAt, senderName sql.NullString
	if err := scanner.Scan(
		&value.ID, &value.ProjectID, &value.DeviceTypeCode, &value.DeviceTypeName,
		&value.DeviceNumber, &value.OrderNumber, &value.DeviceState, &value.CreatorName,
		&loanID, &borrowerName, &borrowerPhone, &lentAt, &lenderName, &loanVersion,
		&repairID, &sentAt, &senderName, &repairVersion,
		&value.DepartmentID, &value.OwnerUserID, &value.Status, &value.Version,
		&value.CreatedAt, &value.UpdatedAt,
	); err != nil {
		return equipment.Device{}, err
	}
	if loanID.Valid {
		value.ActiveLoan = &equipment.ActiveLoan{ID: loanID.Int64, BorrowerName: borrowerName.String, BorrowerPhone: borrowerPhone.String, LentAt: lentAt.String, LenderName: lenderName.String, Version: loanVersion.Int64}
	}
	if repairID.Valid {
		value.ActiveRepair = &equipment.ActiveRepair{ID: repairID.Int64, SentAt: sentAt.String, SenderName: senderName.String, Version: repairVersion.Int64}
	}
	return value, nil
}

func scanEquipmentLoan(scanner equipmentScanner) (equipment.Loan, error) {
	var value equipment.Loan
	if err := scanner.Scan(
		&value.ID, &value.ProjectID, &value.DeviceID, &value.DeviceTypeCode,
		&value.DeviceTypeName, &value.DeviceNumber, &value.BorrowerName, &value.BorrowerPhone,
		&value.LentAt, &value.LenderName, &value.ReturnedAt, &value.ReceiverName,
		&value.LoanState, &value.DepartmentID, &value.OwnerUserID, &value.Status,
		&value.Version, &value.CreatedAt, &value.UpdatedAt,
	); err != nil {
		return equipment.Loan{}, err
	}
	return value, nil
}

func scanEquipmentRepair(scanner equipmentScanner) (equipment.Repair, error) {
	var value equipment.Repair
	if err := scanner.Scan(
		&value.ID, &value.ProjectID, &value.DeviceID, &value.DeviceTypeCode,
		&value.DeviceTypeName, &value.DeviceNumber, &value.SentAt, &value.SenderName,
		&value.CompletedAt, &value.ConfirmerName, &value.RepairState,
		&value.DepartmentID, &value.OwnerUserID, &value.Status, &value.Version,
		&value.CreatedAt, &value.UpdatedAt,
	); err != nil {
		return equipment.Repair{}, err
	}
	return value, nil
}

func requireEquipmentType(ctx context.Context, executor sqlExecutor, projectID int64, code string) error {
	var exists int
	if err := executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_dictionary_items
		WHERE project_id=? AND type_code='LEASE_DEVICE_TYPE' AND info_code=? AND status='0'`, projectID, code).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return equipment.ErrInvalidDevice
	}
	return nil
}

func resolveProjectEmployee(ctx context.Context, executor sqlExecutor, projectID int64, employeeNo string, current model.User) (int64, string, error) {
	if (employeeNo == current.EmployeeNo || employeeNo == current.Username) && current.ID > 0 {
		return current.ID, displayUserName(current), nil
	}
	var userID int64
	var name string
	err := executor.QueryRowContext(ctx, `SELECT u.user_id,
		COALESCE(NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name)
		FROM users u
		JOIN user_roles ur ON ur.user_id=u.user_id
		JOIN roles r ON r.role_id=ur.role_id AND r.project_id=?
		WHERE `+activeProjectUserWhere+` AND (u.employee_no=? OR u.user_name=?)
		LIMIT 1`, projectID, employeeNo, employeeNo).Scan(&userID, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", equipment.ErrInvalidLoan
	}
	return userID, name, err
}

func displayUserName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

func writeEquipmentAudit(ctx context.Context, executor sqlExecutor, user model.User, event equipment.AuditEvent, metadata map[string]any) error {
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
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

func before(left, right string) bool {
	leftTime, leftErr := time.ParseInLocation("2006-01-02 15:04:05", left, time.Local)
	rightTime, rightErr := time.ParseInLocation("2006-01-02 15:04:05", right, time.Local)
	return leftErr == nil && rightErr == nil && leftTime.Before(rightTime)
}
