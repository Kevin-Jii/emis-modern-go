package aestheticstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func validateImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, importType string, rows []importValidatedRow) error {
	switch importType {
	case "CUSTOMERS":
		return validateCustomerImportReferences(ctx, tx, projectID, rows)
	case "CATALOG":
		return validateUniqueCodeReferences(ctx, tx, projectID, rows, "catalog_items", "item_code", "item_code", "CATALOG_EXISTS")
	case "PACKAGES":
		return validatePackageImportReferences(ctx, tx, projectID, rows)
	case "CUSTOMER_PACKAGES", "ENTITLEMENTS":
		return validateEntitlementImportReferences(ctx, tx, projectID, rows)
	case "OPENING_BALANCES":
		return validateOpeningBalanceImportReferences(ctx, tx, projectID, rows)
	case "APPOINTMENTS":
		return validateAppointmentImportReferences(ctx, tx, projectID, rows)
	case "ORDERS", "PAYMENTS", "REFUNDS":
		return validateFinanceImportReferences(ctx, tx, projectID, importType, rows)
	case "TREATMENTS":
		return validateTreatmentImportReferences(ctx, tx, projectID, rows)
	case "FOLLOWUPS":
		return validateFollowUpImportReferences(ctx, tx, projectID, rows)
	default:
		return nil
	}
}

func validateCustomerImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		var found int
		err := tx.QueryRowContext(ctx, `
			SELECT 1 FROM customers
			WHERE project_id=? AND deleted_at IS NULL AND (
				customer_no=?
				OR (?<>'' AND mobile_dedupe=TRIM(?))
				OR (?<>'' AND identity_number=?)
				OR (?<>'' AND mpi_patient_id=?)
			) LIMIT 1`, projectID,
			importString(rows[index].data, "customer_no"),
			importString(rows[index].data, "mobile"), importString(rows[index].data, "mobile"),
			importString(rows[index].data, "identity_number"), importString(rows[index].data, "identity_number"),
			importString(rows[index].data, "mpi_patient_id"), importString(rows[index].data, "mpi_patient_id")).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", "CUSTOMER_CONFLICT", "customer_no, mobile, identity_number or mpi_patient_id already exists in this project")
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func validateUniqueCodeReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow, table, column, field, code string) error {
	query := fmt.Sprintf("SELECT 1 FROM %s WHERE project_id=? AND %s=? AND deleted_at IS NULL LIMIT 1", table, column)
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		var found int
		err := tx.QueryRowContext(ctx, query, projectID, importString(rows[index].data, field)).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", code, field+" already exists in this project")
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func validatePackageImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	checkedPackages := make(map[string]bool)
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		packageCode := importString(rows[index].data, "package_code")
		if !checkedPackages[packageCode] {
			checkedPackages[packageCode] = true
			var found int
			err := tx.QueryRowContext(ctx, `SELECT 1 FROM packages WHERE project_id=? AND package_code=? AND deleted_at IS NULL LIMIT 1`, projectID, packageCode).Scan(&found)
			if err == nil {
				markImportRows(rows, "package_code", packageCode, "INVALID", "PACKAGE_EXISTS", "package_code already exists in this project")
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		if rows[index].issue != nil {
			continue
		}
		var found int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM catalog_items WHERE project_id=? AND item_code=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1`, projectID, importString(rows[index].data, "item_code")).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CATALOG_NOT_FOUND", "item_code does not reference an active catalog item in this project")
		} else if err != nil {
			return err
		}
	}
	return nil
}

func validateEntitlementImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		if _, err := lookupCustomerID(ctx, tx, projectID, importString(rows[index].data, "customer_no")); errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CUSTOMER_NOT_FOUND", "customer_no does not exist in this project")
		} else if err != nil {
			return err
		}
		var packageID, catalogID int64
		err := tx.QueryRowContext(ctx, `
			SELECT p.package_id,ci.catalog_item_id
			FROM packages p
			JOIN package_items pi ON pi.project_id=p.project_id AND pi.package_id=p.package_id
			JOIN catalog_items ci ON ci.project_id=pi.project_id AND ci.catalog_item_id=pi.catalog_item_id
			WHERE p.project_id=? AND p.package_code=? AND ci.item_code=?
			  AND p.status='ACTIVE' AND p.deleted_at IS NULL AND ci.status='ACTIVE' AND ci.deleted_at IS NULL
			LIMIT 1`, projectID, importString(rows[index].data, "package_code"), importString(rows[index].data, "item_code")).Scan(&packageID, &catalogID)
		if errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "PACKAGE_ITEM_NOT_FOUND", "package_code and item_code do not reference an active package item")
		} else if err != nil {
			return err
		}
		var found int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM customer_package_entitlements WHERE project_id=? AND source_batch_no=? AND source_row_no=? LIMIT 1`, projectID, importString(rows[index].data, "batch_no"), importString(rows[index].data, "source_row_no")).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", "IMPORT_SOURCE_EXISTS", "batch_no and source_row_no were already imported")
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func validateOpeningBalanceImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		if _, err := lookupCustomerID(ctx, tx, projectID, importString(rows[index].data, "customer_no")); errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CUSTOMER_NOT_FOUND", "customer_no does not exist in this project")
		} else if err != nil {
			return err
		}
		var found int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM account_ledger WHERE project_id=? AND source_batch_no=? AND source_row_no=? LIMIT 1`, projectID, importString(rows[index].data, "batch_no"), importString(rows[index].data, "source_row_no")).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", "IMPORT_SOURCE_EXISTS", "batch_no and source_row_no were already imported")
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func validateAppointmentImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	checkedAppointments := make(map[string]bool)
	appointmentStores := make(map[string]int64)
	appointmentTypes := make(map[string]string)
	appointmentResourceTypes := make(map[string]map[string]bool)
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		appointmentNo := importString(rows[index].data, "appointment_no")
		if !checkedAppointments[appointmentNo] {
			checkedAppointments[appointmentNo] = true
			appointmentTypes[appointmentNo] = defaultImportString(rows[index].data, "appointment_type", "CONSULTATION")
			appointmentResourceTypes[appointmentNo] = make(map[string]bool)
			var found int
			err := tx.QueryRowContext(ctx, `SELECT 1 FROM appointments WHERE project_id=? AND appointment_no=? LIMIT 1`, projectID, appointmentNo).Scan(&found)
			if err == nil {
				markImportRows(rows, "appointment_no", appointmentNo, "INVALID", "APPOINTMENT_EXISTS", "appointment_no already exists in this project")
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if _, err := lookupCustomerID(ctx, tx, projectID, importString(rows[index].data, "customer_no")); errors.Is(err, sql.ErrNoRows) {
				markImportRows(rows, "appointment_no", appointmentNo, "INVALID", "CUSTOMER_NOT_FOUND", "customer_no does not exist in this project")
			} else if err != nil {
				return err
			}
		}
		if rows[index].issue != nil {
			continue
		}
		start, _ := parseImportTimeValue(rows[index].data, "start_at", false)
		end, _ := parseImportTimeValue(rows[index].data, "end_at", false)
		var resourceID, externalUserID, departmentID, storeID int64
		var resourceType string
		err := tx.QueryRowContext(ctx, `SELECT resource_id,resource_type,external_user_id,department_id,COALESCE(aesthetic_store_id,0) FROM resources WHERE project_id=? AND resource_code=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1`, projectID, importString(rows[index].data, "resource_code")).Scan(&resourceID, &resourceType, &externalUserID, &departmentID, &storeID)
		if errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "RESOURCE_NOT_FOUND", "resource_code does not reference an active resource in this project")
			continue
		}
		if err != nil {
			return err
		}
		resourceType = normalizeStatus(resourceType, "")
		if resourceType != importString(rows[index].data, "resource_type") {
			setImportIssue(&rows[index], "INVALID", "RESOURCE_TYPE_MISMATCH", "resource_type does not match the referenced resource")
			continue
		}
		if storeID <= 0 {
			markImportRows(rows, "appointment_no", appointmentNo, "INVALID", "RESOURCE_STORE_REQUIRED", "every appointment resource must belong to a store")
			continue
		}
		if expectedStoreID := appointmentStores[appointmentNo]; expectedStoreID == 0 {
			appointmentStores[appointmentNo] = storeID
		} else if expectedStoreID != storeID {
			markImportRows(rows, "appointment_no", appointmentNo, "INVALID", "APPOINTMENT_STORE_MISMATCH", "all resources for an appointment must belong to the same service store")
			continue
		}
		appointmentResourceTypes[appointmentNo][resourceType] = true
		requestedDepartmentID, _ := importPositiveInt64(rows[index].data, "department_code")
		requestedConsultantID, _ := importPositiveInt64(rows[index].data, "consultant_employee_no")
		if departmentID != 0 && departmentID != requestedDepartmentID {
			setImportIssue(&rows[index], "INVALID", "RESOURCE_DEPARTMENT_MISMATCH", "resource department does not match department_code")
			continue
		}
		if resourceType == "STAFF" && (externalUserID != requestedConsultantID || departmentID != requestedDepartmentID) {
			setImportIssue(&rows[index], "INVALID", "STAFF_RESOURCE_MISMATCH", "STAFF resource must belong to the consultant and department")
			continue
		}
		available, err := importResourceAvailable(ctx, tx, projectID, storeID, resourceID, start, end)
		if err != nil {
			return err
		}
		if !available {
			setImportIssue(&rows[index], "INVALID", "RESOURCE_SCHEDULE_UNAVAILABLE", "resource has no work schedule covering the appointment")
		}
	}
	for appointmentNo := range checkedAppointments {
		hasIssue := false
		for index := range rows {
			if importString(rows[index].data, "appointment_no") == appointmentNo && rows[index].issue != nil {
				hasIssue = true
				break
			}
		}
		if hasIssue {
			continue
		}
		required, err := requiredAppointmentResourceTypes(appointmentTypes[appointmentNo])
		if err != nil {
			markImportRows(rows, "appointment_no", appointmentNo, "INVALID", "APPOINTMENT_TYPE_INVALID", "appointment_type must be CONSULTATION, REVIEW or TREATMENT")
			continue
		}
		for resourceType := range required {
			if !appointmentResourceTypes[appointmentNo][resourceType] {
				markImportRows(rows, "appointment_no", appointmentNo, "INVALID", "APPOINTMENT_RESOURCE_REQUIRED", "appointment does not include every resource type required for its appointment_type")
				break
			}
		}
	}
	return nil
}

func validateFinanceImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, importType string, rows []importValidatedRow) error {
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		orderNo := importString(rows[index].data, "order_no")
		customerID, customerErr := lookupCustomerID(ctx, tx, projectID, importString(rows[index].data, "customer_no"))
		if errors.Is(customerErr, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CUSTOMER_NOT_FOUND", "customer_no does not exist in this project")
			continue
		}
		if customerErr != nil {
			return customerErr
		}
		var existingOrderID, existingCustomerID int64
		orderErr := tx.QueryRowContext(ctx, `SELECT order_id,customer_id FROM orders WHERE project_id=? AND order_no=? LIMIT 1`, projectID, orderNo).Scan(&existingOrderID, &existingCustomerID)
		if importType == "ORDERS" && orderErr == nil {
			setImportIssue(&rows[index], "INVALID", "ORDER_EXISTS", "order_no already exists in this project")
			continue
		}
		if importType != "ORDERS" && errors.Is(orderErr, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "ORDER_NOT_FOUND", "order_no does not exist in this project")
			continue
		}
		if orderErr != nil && !errors.Is(orderErr, sql.ErrNoRows) {
			return orderErr
		}
		if orderErr == nil && existingCustomerID != customerID {
			setImportIssue(&rows[index], "INVALID", "ORDER_CUSTOMER_MISMATCH", "order_no belongs to a different customer")
			continue
		}
		event := importString(rows[index].data, "event_type")
		transaction := importString(rows[index].data, "transaction_no")
		var found int
		err := tx.QueryRowContext(ctx, `
			SELECT 1 FROM (
			  SELECT provider_transaction_no AS transaction_no FROM payments WHERE project_id=?
			  UNION ALL
			  SELECT provider_refund_no AS transaction_no FROM refunds WHERE project_id=?
			) imported_transactions WHERE transaction_no=? LIMIT 1`, projectID, projectID, transaction).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", "TRANSACTION_EXISTS", "transaction_no was already imported")
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if event == "ORDER_ITEM" {
			table, codeColumn := "catalog_items", "item_code"
			if importString(rows[index].data, "item_type") == "PACKAGE" {
				table, codeColumn = "packages", "package_code"
			}
			query := fmt.Sprintf("SELECT 1 FROM %s WHERE project_id=? AND %s=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1", table, codeColumn)
			err = tx.QueryRowContext(ctx, query, projectID, importString(rows[index].data, "item_code")).Scan(&found)
			if errors.Is(err, sql.ErrNoRows) {
				setImportIssue(&rows[index], "INVALID", "ORDER_ITEM_SOURCE_NOT_FOUND", "item_code does not reference an active item in this project")
			} else if err != nil {
				return err
			}
		}
		if event == "REFUND" && !financePaymentInRows(rows, importString(rows[index].data, "original_transaction_no")) {
			var paymentAmount, refundedAmount int64
			err = tx.QueryRowContext(ctx, `
				SELECT CAST(p.amount*100 AS SIGNED),CAST(COALESCE(SUM(CASE WHEN r.status='CONFIRMED' THEN r.amount ELSE 0 END),0)*100 AS SIGNED)
				FROM payments p LEFT JOIN refunds r ON r.project_id=p.project_id AND r.payment_id=p.payment_id
				WHERE p.project_id=? AND p.provider_transaction_no=? AND p.status IN ('CONFIRMED','REFUNDED')
				GROUP BY p.payment_id,p.amount`, projectID, importString(rows[index].data, "original_transaction_no")).Scan(&paymentAmount, &refundedAmount)
			amount, _ := importMoneyMinor(rows[index].data, "amount_cny")
			if errors.Is(err, sql.ErrNoRows) {
				setImportIssue(&rows[index], "INVALID", "ORIGINAL_PAYMENT_NOT_FOUND", "original_transaction_no does not reference a confirmed payment")
			} else if err != nil {
				return err
			} else if amount > paymentAmount-refundedAmount {
				setImportIssue(&rows[index], "INVALID", "REFUND_EXCEEDS_PAYMENT", "refund exceeds the remaining refundable payment amount")
			}
		}
		occurred, _ := parseImportTimeValue(rows[index].data, "occurred_at", false)
		locked, err := importBusinessDateLocked(ctx, tx, projectID, occurred)
		if err != nil {
			return err
		}
		if locked {
			setImportIssue(&rows[index], "INVALID", "DAILY_CLOSE_LOCKED", "the transaction business date is locked")
		}
	}
	return nil
}

func validateTreatmentImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		customerID, err := lookupCustomerID(ctx, tx, projectID, importString(rows[index].data, "customer_no"))
		if errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CUSTOMER_NOT_FOUND", "customer_no does not exist in this project")
			continue
		}
		if err != nil {
			return err
		}
		var found int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM treatment_records WHERE project_id=? AND record_no=? LIMIT 1`, projectID, importString(rows[index].data, "record_no")).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", "TREATMENT_EXISTS", "record_no already exists in this project")
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var catalogID int64
		err = tx.QueryRowContext(ctx, `SELECT catalog_item_id FROM catalog_items WHERE project_id=? AND item_code=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1`, projectID, importString(rows[index].data, "item_code")).Scan(&catalogID)
		if errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CATALOG_NOT_FOUND", "item_code does not reference an active catalog item")
			continue
		}
		if err != nil {
			return err
		}
		if appointmentNo := importString(rows[index].data, "appointment_no"); appointmentNo != "" {
			err = tx.QueryRowContext(ctx, `SELECT 1 FROM appointments WHERE project_id=? AND appointment_no=? AND customer_id=? LIMIT 1`, projectID, appointmentNo, customerID).Scan(&found)
			if errors.Is(err, sql.ErrNoRows) {
				setImportIssue(&rows[index], "INVALID", "APPOINTMENT_CUSTOMER_MISMATCH", "appointment_no does not exist or belongs to another customer")
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}

func validateFollowUpImportReferences(ctx context.Context, tx *sql.Tx, projectID int64, rows []importValidatedRow) error {
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		customerID, err := lookupCustomerID(ctx, tx, projectID, importString(rows[index].data, "customer_no"))
		if errors.Is(err, sql.ErrNoRows) {
			setImportIssue(&rows[index], "INVALID", "CUSTOMER_NOT_FOUND", "customer_no does not exist in this project")
			continue
		}
		if err != nil {
			return err
		}
		var found int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM follow_ups WHERE project_id=? AND follow_up_no=? LIMIT 1`, projectID, importString(rows[index].data, "follow_up_no")).Scan(&found)
		if err == nil {
			setImportIssue(&rows[index], "INVALID", "FOLLOWUP_EXISTS", "follow_up_no already exists in this project")
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if recordNo := importString(rows[index].data, "treatment_record_no"); recordNo != "" {
			err = tx.QueryRowContext(ctx, `SELECT 1 FROM treatment_records WHERE project_id=? AND record_no=? AND customer_id=? LIMIT 1`, projectID, recordNo, customerID).Scan(&found)
			if errors.Is(err, sql.ErrNoRows) {
				setImportIssue(&rows[index], "INVALID", "TREATMENT_CUSTOMER_MISMATCH", "treatment_record_no does not exist or belongs to another customer")
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}

func lookupCustomerID(ctx context.Context, queryer rowQueryer, projectID int64, customerNo string) (int64, error) {
	var id int64
	err := queryer.QueryRowContext(ctx, `SELECT customer_id FROM customers WHERE project_id=? AND customer_no=? AND deleted_at IS NULL LIMIT 1`, projectID, customerNo).Scan(&id)
	return id, err
}

func markImportRows(rows []importValidatedRow, field, value, status, code, message string) {
	for index := range rows {
		if importString(rows[index].data, field) == value {
			setImportIssue(&rows[index], status, code, message)
		}
	}
}

func parseImportTimeValue(data map[string]any, key string, dateOnly bool) (time.Time, bool) {
	value, exists := importValue(data, key)
	if !exists {
		return time.Time{}, false
	}
	return parseImportTime(value, dateOnly)
}

func importResourceAvailable(ctx context.Context, queryer rowQueryer, projectID, storeID, resourceID int64, start, end time.Time) (bool, error) {
	location, err := time.LoadLocation(importTimezone)
	if err != nil {
		return false, err
	}
	localStart, localEnd := start.In(location), end.In(location)
	if localStart.Format(time.DateOnly) != localEnd.Format(time.DateOnly) {
		return false, nil
	}
	var found int
	err = queryer.QueryRowContext(ctx, `
		SELECT 1 FROM resource_work_schedules
		WHERE project_id=? AND aesthetic_store_id=? AND resource_id=? AND schedule_date=? AND status='AVAILABLE'
		  AND start_time<=? AND end_time>=? LIMIT 1`, projectID, storeID, resourceID, localStart.Format(time.DateOnly), localStart.Format(time.TimeOnly), localEnd.Format(time.TimeOnly)).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func importBusinessDateLocked(ctx context.Context, queryer rowQueryer, projectID int64, occurred time.Time) (bool, error) {
	location, err := time.LoadLocation(importTimezone)
	if err != nil {
		return false, err
	}
	var found int
	err = queryer.QueryRowContext(ctx, `SELECT 1 FROM daily_closures WHERE project_id=? AND business_date=? AND status='LOCKED' LIMIT 1`, projectID, occurred.In(location).Format(time.DateOnly)).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func financePaymentInRows(rows []importValidatedRow, transactionNo string) bool {
	for index := range rows {
		if importString(rows[index].data, "event_type") == "PAYMENT" && importString(rows[index].data, "transaction_no") == transactionNo {
			return true
		}
	}
	return false
}

func nullableImportString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
