package aestheticstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func (s *Store) applyImportRows(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID int64, importType string, rows []importValidatedRow, now time.Time) error {
	switch importType {
	case "CUSTOMERS":
		return s.applyCustomerImports(ctx, tx, actor, rows, now)
	case "CATALOG":
		return s.applyCatalogImports(ctx, tx, actor, rows, now)
	case "PACKAGES":
		return s.applyPackageImports(ctx, tx, actor, rows, now)
	case "CUSTOMER_PACKAGES", "ENTITLEMENTS":
		return s.applyEntitlementImports(ctx, tx, actor, importID, rows, now)
	case "OPENING_BALANCES":
		return s.applyOpeningBalanceImports(ctx, tx, actor, importID, rows, now)
	case "APPOINTMENTS":
		return s.applyAppointmentImports(ctx, tx, actor, rows, now)
	case "ORDERS":
		return s.applyOrderImports(ctx, tx, actor, importID, rows, now)
	case "PAYMENTS":
		return s.applyPaymentImports(ctx, tx, actor, importID, rows, now)
	case "REFUNDS":
		return s.applyRefundImports(ctx, tx, actor, importID, rows, now)
	case "TREATMENTS":
		return s.applyTreatmentImports(ctx, tx, actor, rows, now)
	case "FOLLOWUPS":
		return s.applyFollowUpImports(ctx, tx, actor, rows, now)
	default:
		return aesthetic.ErrInvalidInput
	}
}

func (s *Store) applyCustomerImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		birthDate := importDateOrNil(row.data, "birth_date")
		tags, err := importTagsJSON(row.data)
		if err != nil {
			return importApplyError(row.number, err)
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO customers(
				project_id,customer_no,mpi_patient_id,identity_number,full_name,preferred_name,mobile,wechat_id,
				gender,birth_date,source,membership_level,allergy_notes,risk_notes,tags_json,status,version,
				created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`,
			actor.ProjectID, importString(row.data, "customer_no"), nullableImportString(importString(row.data, "mpi_patient_id")),
			importString(row.data, "identity_number"), importString(row.data, "full_name"), importString(row.data, "preferred_name"),
			importString(row.data, "mobile"), importString(row.data, "wechat_id"), defaultImportString(row.data, "gender", "UNKNOWN"),
			birthDate, importString(row.data, "source"), importString(row.data, "membership_level"), importString(row.data, "allergy_notes"),
			importString(row.data, "risk_notes"), tags, defaultImportString(row.data, "status", "ACTIVE"),
			actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
		id, _ := result.LastInsertId()
		if err := s.writeChange(ctx, tx, actor, "customer", id, "imported", nil, map[string]any{"customerId": id, "customerNo": importString(row.data, "customer_no")}); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) applyCatalogImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		duration, _ := importInt64(row.data, "duration_minutes")
		result, err := tx.ExecContext(ctx, `
			INSERT INTO catalog_items(project_id,item_code,item_name,category_code,description,price,duration_minutes,tax_category_code,status,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, importString(row.data, "item_code"), importString(row.data, "item_name"),
			importString(row.data, "category_code"), importString(row.data, "description"), fixed2Text(row.data, "price_cny"), duration,
			importString(row.data, "tax_category_code"), defaultImportString(row.data, "status", "ACTIVE"), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
		id, _ := result.LastInsertId()
		if err := s.writeChange(ctx, tx, actor, "catalog_item", id, "imported", nil, map[string]any{"catalogItemId": id, "itemCode": importString(row.data, "item_code")}); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) applyPackageImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, rows []importValidatedRow, now time.Time) error {
	groups := groupImportRows(rows, "package_code")
	keys := sortedImportGroupKeys(groups)
	for _, packageCode := range keys {
		items := groups[packageCode]
		header := items[0]
		validDays, _ := importInt64(header.data, "valid_days")
		result, err := tx.ExecContext(ctx, `
			INSERT INTO packages(project_id,package_code,package_name,description,price,valid_days,status,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, packageCode, importString(header.data, "package_name"), importString(header.data, "description"),
			fixed2Text(header.data, "package_price_cny"), validDays, defaultImportString(header.data, "status", "ACTIVE"), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(header.number, normalizeImportWriteError(err))
		}
		packageID, _ := result.LastInsertId()
		for _, row := range items {
			catalogID, err := lookupCatalogID(ctx, tx, actor.ProjectID, importString(row.data, "item_code"))
			if err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			sortOrder, _ := importInt64(row.data, "sort_order")
			_, err = tx.ExecContext(ctx, `
				INSERT INTO package_items(project_id,package_id,catalog_item_id,quantity,unit_price,sort_order,version,created_by,updated_by,created_at,updated_at)
				VALUES(?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, packageID, catalogID, fixed2Text(row.data, "quantity"), fixed2Text(row.data, "item_unit_price_cny"), sortOrder, actor.UserID, actor.UserID, now, now)
			if err != nil {
				return importApplyError(row.number, normalizeImportWriteError(err))
			}
		}
		if err := s.writeChange(ctx, tx, actor, "package", packageID, "imported", nil, map[string]any{"packageId": packageID, "packageCode": packageCode, "itemCount": len(items)}); err != nil {
			return importApplyError(header.number, err)
		}
	}
	return nil
}

func (s *Store) applyEntitlementImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID int64, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		customerID, err := lookupCustomerID(ctx, tx, actor.ProjectID, importString(row.data, "customer_no"))
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		var packageID, catalogID int64
		err = tx.QueryRowContext(ctx, `
			SELECT p.package_id,ci.catalog_item_id
			FROM packages p
			JOIN package_items pi ON pi.project_id=p.project_id AND pi.package_id=p.package_id
			JOIN catalog_items ci ON ci.project_id=pi.project_id AND ci.catalog_item_id=pi.catalog_item_id
			WHERE p.project_id=? AND p.package_code=? AND ci.item_code=? AND p.status='ACTIVE' AND p.deleted_at IS NULL AND ci.status='ACTIVE' AND ci.deleted_at IS NULL
			LIMIT 1 FOR UPDATE`, actor.ProjectID, importString(row.data, "package_code"), importString(row.data, "item_code")).Scan(&packageID, &catalogID)
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		validFrom, _ := parseImportTimeValue(row.data, "as_of_date", true)
		validUntil := importDateOrNil(row.data, "expires_on")
		quantity := fixed2Text(row.data, "quantity")
		result, err := tx.ExecContext(ctx, `
			INSERT INTO customer_package_entitlements(
				project_id,customer_id,package_id,catalog_item_id,purchased_quantity,remaining_quantity,valid_from,valid_until,
				source_batch_no,source_row_no,source_document_no,notes,status,import_job_id,version,created_by,created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?, 'ACTIVE',?,1,?,?)`, actor.ProjectID, customerID, packageID, catalogID, quantity, quantity,
			validFrom.Format(time.DateOnly), validUntil, importString(row.data, "batch_no"), importString(row.data, "source_row_no"),
			importString(row.data, "source_document_no"), importString(row.data, "notes"), importID, actor.UserID, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
		id, _ := result.LastInsertId()
		if err := s.writeChange(ctx, tx, actor, "customer_package_entitlement", id, "opening_imported", nil, map[string]any{"entitlementId": id, "customerId": customerID, "batchNo": importString(row.data, "batch_no"), "sourceRowNo": importString(row.data, "source_row_no")}); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) applyOpeningBalanceImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID int64, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		customerID, err := lookupCustomerID(ctx, tx, actor.ProjectID, importString(row.data, "customer_no"))
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		asOf, _ := parseImportTimeValue(row.data, "as_of_date", true)
		entryNo := importSourceNumber("OPEN", importString(row.data, "batch_no"), importString(row.data, "source_row_no"))
		result, err := tx.ExecContext(ctx, `
			INSERT INTO account_ledger(
				project_id,entry_no,customer_id,order_id,payment_id,refund_id,import_job_id,entry_type,direction,amount,currency,business_date,
				reference_no,source_batch_no,source_row_no,source_document_no,version,created_by,created_at)
			VALUES(?,?,?,NULL,NULL,NULL,?,'OPENING_BALANCE','CREDIT',?,'CNY',?,?,?,?,?,1,?,?)`,
			actor.ProjectID, entryNo, customerID, importID, fixed2Text(row.data, "amount_cny"), asOf.Format(time.DateOnly),
			importString(row.data, "source_document_no"), importString(row.data, "batch_no"), importString(row.data, "source_row_no"),
			importString(row.data, "source_document_no"), actor.UserID, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
		id, _ := result.LastInsertId()
		if err := s.writeChange(ctx, tx, actor, "account_ledger", id, "opening_balance_imported", nil, map[string]any{"ledgerEntryId": id, "customerId": customerID, "entryNo": entryNo, "batchNo": importString(row.data, "batch_no"), "sourceRowNo": importString(row.data, "source_row_no")}); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) applyAppointmentImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, rows []importValidatedRow, now time.Time) error {
	groups := groupImportRows(rows, "appointment_no")
	for _, appointmentNo := range sortedImportGroupKeys(groups) {
		items := groups[appointmentNo]
		header := items[0]
		customerID, err := lookupCustomerID(ctx, tx, actor.ProjectID, importString(header.data, "customer_no"))
		if err != nil {
			return importApplyError(header.number, normalizeImportReferenceError(err))
		}
		start, _ := parseImportTimeValue(header.data, "start_at", false)
		end, _ := parseImportTimeValue(header.data, "end_at", false)
		consultantID, _ := importPositiveInt64(header.data, "consultant_employee_no")
		departmentID, _ := importPositiveInt64(header.data, "department_code")
		resources := make([]resourceSlotConfig, 0, len(items))
		serviceStoreID := int64(0)
		appointmentType := defaultImportString(header.data, "appointment_type", "CONSULTATION")
		requiredTypes, err := requiredAppointmentResourceTypes(appointmentType)
		if err != nil {
			return importApplyError(header.number, err)
		}
		for _, row := range items {
			var resource resourceSlotConfig
			err := tx.QueryRowContext(ctx, `
				SELECT resource_id,slot_minutes,resource_type,external_user_id,department_id,COALESCE(aesthetic_store_id,0)
				FROM resources WHERE project_id=? AND resource_code=? AND status='ACTIVE' AND deleted_at IS NULL FOR UPDATE`, actor.ProjectID, importString(row.data, "resource_code")).Scan(
				&resource.id, &resource.slotMinutes, &resource.resourceType, &resource.externalUserID, &resource.departmentID, &resource.aestheticStoreID)
			if err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			resource.resourceType = normalizeStatus(resource.resourceType, "")
			if resource.resourceType != importString(row.data, "resource_type") || resource.aestheticStoreID <= 0 || (resource.departmentID != 0 && resource.departmentID != departmentID) {
				return importApplyError(row.number, aesthetic.ErrConflict)
			}
			if serviceStoreID == 0 {
				serviceStoreID = resource.aestheticStoreID
			} else if resource.aestheticStoreID != serviceStoreID {
				return importApplyError(row.number, aesthetic.ErrConflict)
			}
			if _, required := requiredTypes[resource.resourceType]; required {
				requiredTypes[resource.resourceType] = true
			}
			if resource.resourceType == "STAFF" && (resource.externalUserID != consultantID || resource.departmentID != departmentID) {
				return importApplyError(row.number, aesthetic.ErrConflict)
			}
			if err := lockImportResourceSchedule(ctx, tx, actor.ProjectID, serviceStoreID, resource.id, start, end); err != nil {
				return importApplyError(row.number, err)
			}
			resources = append(resources, resource)
		}
		for _, found := range requiredTypes {
			if !found {
				return importApplyError(header.number, aesthetic.ErrInvalidInput)
			}
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO appointments(project_id,customer_id,service_store_id,appointment_no,appointment_type,scheduled_start,scheduled_end,provider_user_id,consultant_user_id,department_id,status,notes,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, customerID, serviceStoreID, appointmentNo, appointmentType,
			start.UTC(), end.UTC(), consultantID, consultantID, departmentID, importString(header.data, "status"), importString(header.data, "notes"), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(header.number, normalizeImportWriteError(err))
		}
		appointmentID, _ := result.LastInsertId()
		for index, resource := range resources {
			binding, err := tx.ExecContext(ctx, `
				INSERT INTO appointment_resources(project_id,appointment_id,service_store_id,resource_id,reservation_status,version,created_by,updated_by,created_at,updated_at)
				VALUES(?,?,?,?,'BOOKED',1,?,?,?,?)`, actor.ProjectID, appointmentID, serviceStoreID, resource.id, actor.UserID, actor.UserID, now, now)
			if err != nil {
				return importApplyError(items[index].number, normalizeImportWriteError(err))
			}
			bindingID, _ := binding.LastInsertId()
			for _, slot := range materializeSlots(start, end, resource.slotMinutes) {
				_, err := tx.ExecContext(ctx, `
					INSERT INTO appointment_resource_slots(project_id,appointment_resource_id,appointment_id,resource_id,slot_start,slot_end,version,created_at,updated_at)
					VALUES(?,?,?,?,?,?,1,?,?)`, actor.ProjectID, bindingID, appointmentID, resource.id, slot.Start, slot.End, now, now)
				if err != nil {
					if isDuplicate(err) {
						err = aesthetic.ErrAppointmentConflict
					}
					return importApplyError(items[index].number, err)
				}
			}
		}
		if err := s.writeChange(ctx, tx, actor, "appointment", appointmentID, "imported", nil, map[string]any{"appointmentId": appointmentID, "appointmentNo": appointmentNo, "resourceCount": len(resources)}); err != nil {
			return importApplyError(header.number, err)
		}
	}
	return nil
}

type importFinanceOrder struct {
	rows     []importValidatedRow
	items    []importValidatedRow
	payments []importValidatedRow
	refunds  []importValidatedRow
	subtotal int64
	discount int64
	total    int64
	paid     int64
	refunded int64
	placedAt time.Time
}

func buildImportFinanceOrders(rows []importValidatedRow) map[string]*importFinanceOrder {
	orders := make(map[string]*importFinanceOrder)
	for _, row := range rows {
		orderNo := importString(row.data, "order_no")
		order := orders[orderNo]
		if order == nil {
			order = &importFinanceOrder{}
			orders[orderNo] = order
		}
		order.rows = append(order.rows, row)
		occurred, _ := parseImportTimeValue(row.data, "occurred_at", false)
		if order.placedAt.IsZero() || occurred.Before(order.placedAt) {
			order.placedAt = occurred
		}
		switch importString(row.data, "event_type") {
		case "ORDER_ITEM":
			order.items = append(order.items, row)
			quantity, _ := importMoneyMinor(row.data, "quantity")
			unit, _ := importMoneyMinor(row.data, "unit_price_cny")
			lineSubtotal, _ := multiplyMoneyByQuantity(unit, quantity)
			discount, _ := importMoneyMinor(row.data, "discount_cny")
			amount, _ := importMoneyMinor(row.data, "amount_cny")
			order.subtotal += lineSubtotal
			order.discount += discount
			order.total += amount
		case "PAYMENT":
			order.payments = append(order.payments, row)
			amount, _ := importMoneyMinor(row.data, "amount_cny")
			order.paid += amount
		case "REFUND":
			order.refunds = append(order.refunds, row)
			amount, _ := importMoneyMinor(row.data, "amount_cny")
			order.refunded += amount
		}
	}
	return orders
}

func (s *Store) applyOrderImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID int64, rows []importValidatedRow, now time.Time) error {
	orders := buildImportFinanceOrders(rows)
	keys := make([]string, 0, len(orders))
	for key := range orders {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, orderNo := range keys {
		order := orders[orderNo]
		header := order.rows[0]
		customerID, err := lookupCustomerID(ctx, tx, actor.ProjectID, importString(header.data, "customer_no"))
		if err != nil {
			return importApplyError(header.number, normalizeImportReferenceError(err))
		}
		var planID any
		if planNo := importString(header.data, "plan_no"); planNo != "" {
			var id int64
			err := tx.QueryRowContext(ctx, `SELECT treatment_plan_id FROM treatment_plans WHERE project_id=? AND plan_no=? AND customer_id=? LIMIT 1 FOR UPDATE`, actor.ProjectID, planNo, customerID).Scan(&id)
			if err != nil {
				return importApplyError(header.number, normalizeImportReferenceError(err))
			}
			planID = id
		}
		status := importedOrderStatus(order.total, order.paid, order.refunded)
		result, err := tx.ExecContext(ctx, `
			INSERT INTO orders(project_id,order_no,customer_id,treatment_plan_id,currency,subtotal,discount,total,paid,refunded,status,placed_at,closed_at,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,'CNY',?,?,?,?,?,?,?,NULL,1,?,?,?,?)`, actor.ProjectID, orderNo, customerID, planID,
			aesthetic.FormatMoney(order.subtotal), aesthetic.FormatMoney(order.discount), aesthetic.FormatMoney(order.total), aesthetic.FormatMoney(order.paid), aesthetic.FormatMoney(order.refunded),
			status, order.placedAt.UTC(), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(header.number, normalizeImportWriteError(err))
		}
		orderID, _ := result.LastInsertId()
		if err := s.insertImportedOrderItems(ctx, tx, actor, orderID, order.items, now); err != nil {
			return err
		}
		payments := make(map[string]int64)
		for _, row := range order.payments {
			paymentID, err := s.insertImportedPayment(ctx, tx, actor, importID, orderID, customerID, row, now)
			if err != nil {
				return err
			}
			payments[importString(row.data, "transaction_no")] = paymentID
		}
		for _, row := range order.refunds {
			paymentID := payments[importString(row.data, "original_transaction_no")]
			if paymentID == 0 {
				var paymentOrderID int64
				err := tx.QueryRowContext(ctx, `SELECT payment_id,order_id FROM payments WHERE project_id=? AND provider_transaction_no=? AND status IN ('CONFIRMED','REFUNDED') LIMIT 1 FOR UPDATE`, actor.ProjectID, importString(row.data, "original_transaction_no")).Scan(&paymentID, &paymentOrderID)
				if err != nil || paymentOrderID != orderID {
					return importApplyError(row.number, aesthetic.ErrConflict)
				}
			}
			if err := s.insertImportedRefund(ctx, tx, actor, importID, orderID, customerID, paymentID, row, now); err != nil {
				return err
			}
		}
		if err := s.writeChange(ctx, tx, actor, "order", orderID, "imported", nil, map[string]any{"orderId": orderID, "orderNo": orderNo, "status": status, "total": aesthetic.FormatMoney(order.total), "paid": aesthetic.FormatMoney(order.paid), "refunded": aesthetic.FormatMoney(order.refunded)}); err != nil {
			return importApplyError(header.number, err)
		}
	}
	return nil
}

func (s *Store) insertImportedOrderItems(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, orderID int64, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		itemType := importString(row.data, "item_type")
		var catalogID, packageID any
		if itemType == "SERVICE" {
			id, err := lookupCatalogID(ctx, tx, actor.ProjectID, importString(row.data, "item_code"))
			if err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			catalogID = id
		} else {
			id, err := lookupPackageID(ctx, tx, actor.ProjectID, importString(row.data, "item_code"))
			if err != nil {
				return importApplyError(row.number, normalizeImportReferenceError(err))
			}
			packageID = id
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO order_items(project_id,order_id,catalog_item_id,package_id,treatment_plan_item_id,item_type,item_code,item_name,quantity,unit_price,discount,total,fulfilled_quantity,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,NULL,?,?,?,?,?,?,?,0.00,1,?,?,?,?)`, actor.ProjectID, orderID, catalogID, packageID, itemType,
			importString(row.data, "item_code"), importString(row.data, "item_name"), fixed2Text(row.data, "quantity"), fixed2Text(row.data, "unit_price_cny"),
			fixed2Text(row.data, "discount_cny"), fixed2Text(row.data, "amount_cny"), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return importApplyError(row.number, normalizeImportWriteError(err))
		}
	}
	return nil
}

func (s *Store) applyPaymentImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID int64, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		var orderID, customerID int64
		var totalText, paidText string
		var status string
		err := tx.QueryRowContext(ctx, `SELECT order_id,customer_id,CAST(total AS CHAR),CAST(paid AS CHAR),status FROM orders WHERE project_id=? AND order_no=? FOR UPDATE`, actor.ProjectID, importString(row.data, "order_no")).Scan(&orderID, &customerID, &totalText, &paidText, &status)
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		if status == "CANCELLED" || status == "REFUNDED" {
			return importApplyError(row.number, aesthetic.ErrInvalidTransition)
		}
		amount, _ := importMoneyMinor(row.data, "amount_cny")
		total, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(totalText)))
		paid, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(paidText)))
		if paid+amount > total {
			return importApplyError(row.number, aesthetic.ErrConflict)
		}
		if _, err := s.insertImportedPayment(ctx, tx, actor, importID, orderID, customerID, row, now); err != nil {
			return err
		}
		next := "PARTIALLY_PAID"
		if paid+amount == total {
			next = "PAID"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE orders SET paid=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND order_id=?`, aesthetic.FormatMoney(paid+amount), next, actor.UserID, now, actor.ProjectID, orderID); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) insertImportedPayment(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID, orderID, customerID int64, row importValidatedRow, now time.Time) (int64, error) {
	occurred, _ := parseImportTimeValue(row.data, "occurred_at", false)
	locked, err := importBusinessDateLocked(ctx, tx, actor.ProjectID, occurred)
	if err != nil {
		return 0, importApplyError(row.number, err)
	}
	if locked {
		return 0, importApplyError(row.number, aesthetic.ErrDailyCloseLocked)
	}
	transaction := importString(row.data, "transaction_no")
	result, err := tx.ExecContext(ctx, `
		INSERT INTO payments(project_id,order_id,payment_no,operation_type,idempotency_key,payment_provider,payment_method,provider_transaction_no,amount,currency,status,paid_at,provider_payload,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,'CAPTURE',?,'LEGACY_IMPORT',?,? ,?,'CNY','CONFIRMED',?,JSON_OBJECT('importJobId',?),1,?,?,?,?)`,
		actor.ProjectID, orderID, transaction, importFinanceIdempotency(importID, "PAY", transaction), importString(row.data, "payment_method"), transaction,
		fixed2Text(row.data, "amount_cny"), occurred.UTC(), importID, actor.UserID, actor.UserID, now, now)
	if err != nil {
		return 0, importApplyError(row.number, normalizeImportWriteError(err))
	}
	paymentID, _ := result.LastInsertId()
	ledgerNo := importSourceNumber("PAY", strconv.FormatInt(importID, 10), transaction)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO account_ledger(project_id,entry_no,customer_id,order_id,payment_id,refund_id,entry_type,direction,amount,currency,business_date,reference_no,version,created_by,created_at)
		VALUES(?,?,?,?,?,NULL,'PAYMENT','CREDIT',?,'CNY',?,?,1,?,?)`, actor.ProjectID, ledgerNo, customerID, orderID, paymentID,
		fixed2Text(row.data, "amount_cny"), importBusinessDate(occurred), transaction, actor.UserID, now)
	if err != nil {
		return 0, importApplyError(row.number, normalizeImportWriteError(err))
	}
	if err := s.writeChange(ctx, tx, actor, "payment", paymentID, "imported", nil, map[string]any{"paymentId": paymentID, "orderId": orderID, "transactionNo": transaction, "amount": fixed2Text(row.data, "amount_cny"), "importJobId": importID}); err != nil {
		return 0, importApplyError(row.number, err)
	}
	return paymentID, nil
}

func (s *Store) applyRefundImports(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID int64, rows []importValidatedRow, now time.Time) error {
	for _, row := range rows {
		var paymentID, orderID, customerID int64
		var paymentText, refundedText string
		err := tx.QueryRowContext(ctx, `
			SELECT p.payment_id,p.order_id,o.customer_id,CAST(p.amount AS CHAR)
			FROM payments p JOIN orders o ON o.project_id=p.project_id AND o.order_id=p.order_id
			WHERE p.project_id=? AND p.provider_transaction_no=? AND p.status IN ('CONFIRMED','REFUNDED')
			FOR UPDATE`, actor.ProjectID, importString(row.data, "original_transaction_no")).Scan(&paymentID, &orderID, &customerID, &paymentText)
		if err != nil {
			return importApplyError(row.number, normalizeImportReferenceError(err))
		}
		if err := tx.QueryRowContext(ctx, `SELECT CAST(COALESCE(SUM(amount),0) AS CHAR) FROM refunds WHERE project_id=? AND payment_id=? AND status='CONFIRMED'`, actor.ProjectID, paymentID).Scan(&refundedText); err != nil {
			return importApplyError(row.number, err)
		}
		payment, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(paymentText)))
		refunded, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(refundedText)))
		amount, _ := importMoneyMinor(row.data, "amount_cny")
		if amount > payment-refunded {
			return importApplyError(row.number, aesthetic.ErrRefundExceedsPayment)
		}
		if err := s.insertImportedRefund(ctx, tx, actor, importID, orderID, customerID, paymentID, row, now); err != nil {
			return err
		}
		var orderPaidText, orderRefundedText string
		if err := tx.QueryRowContext(ctx, `SELECT CAST(paid AS CHAR),CAST(refunded AS CHAR) FROM orders WHERE project_id=? AND order_id=? FOR UPDATE`, actor.ProjectID, orderID).Scan(&orderPaidText, &orderRefundedText); err != nil {
			return importApplyError(row.number, err)
		}
		paid, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(orderPaidText)))
		orderRefunded, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(orderRefundedText)))
		next := "PAID"
		if orderRefunded+amount == paid {
			next = "REFUNDED"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE orders SET refunded=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND order_id=?`, aesthetic.FormatMoney(orderRefunded+amount), next, actor.UserID, now, actor.ProjectID, orderID); err != nil {
			return importApplyError(row.number, err)
		}
	}
	return nil
}

func (s *Store) insertImportedRefund(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, importID, orderID, customerID, paymentID int64, row importValidatedRow, now time.Time) error {
	occurred, _ := parseImportTimeValue(row.data, "occurred_at", false)
	locked, err := importBusinessDateLocked(ctx, tx, actor.ProjectID, occurred)
	if err != nil {
		return importApplyError(row.number, err)
	}
	if locked {
		return importApplyError(row.number, aesthetic.ErrDailyCloseLocked)
	}
	transaction := importString(row.data, "transaction_no")
	result, err := tx.ExecContext(ctx, `
		INSERT INTO refunds(project_id,order_id,payment_id,refund_no,operation_type,idempotency_key,provider_refund_no,amount,reason,status,requested_at,completed_at,provider_payload,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,'REFUND',?,?,?,?,'CONFIRMED',?,?,JSON_OBJECT('importJobId',?),1,?,?,?,?)`, actor.ProjectID, orderID, paymentID, transaction,
		importFinanceIdempotency(importID, "REF", transaction), transaction, fixed2Text(row.data, "amount_cny"), importString(row.data, "notes"), occurred.UTC(), occurred.UTC(), importID,
		actor.UserID, actor.UserID, now, now)
	if err != nil {
		return importApplyError(row.number, normalizeImportWriteError(err))
	}
	refundID, _ := result.LastInsertId()
	ledgerNo := importSourceNumber("REF", strconv.FormatInt(importID, 10), transaction)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO account_ledger(project_id,entry_no,customer_id,order_id,payment_id,refund_id,entry_type,direction,amount,currency,business_date,reference_no,version,created_by,created_at)
		VALUES(?,?,?,?,?,?,'REFUND','DEBIT',?,'CNY',?,?,1,?,?)`, actor.ProjectID, ledgerNo, customerID, orderID, paymentID, refundID,
		fixed2Text(row.data, "amount_cny"), importBusinessDate(occurred), transaction, actor.UserID, now)
	if err != nil {
		return importApplyError(row.number, normalizeImportWriteError(err))
	}
	var paymentAmountText, refundedAmountText string
	if err := tx.QueryRowContext(ctx, `
		SELECT CAST(p.amount AS CHAR),CAST(COALESCE(SUM(CASE WHEN r.status='CONFIRMED' THEN r.amount ELSE 0 END),0) AS CHAR)
		FROM payments p LEFT JOIN refunds r ON r.project_id=p.project_id AND r.payment_id=p.payment_id
		WHERE p.project_id=? AND p.payment_id=? GROUP BY p.payment_id,p.amount`, actor.ProjectID, paymentID).Scan(&paymentAmountText, &refundedAmountText); err != nil {
		return importApplyError(row.number, err)
	}
	paymentAmount, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(paymentAmountText)))
	refundedAmount, _ := aesthetic.ParseMoney(aesthetic.Money(normalizeDBMoney(refundedAmountText)))
	paymentStatus := "CONFIRMED"
	if refundedAmount == paymentAmount {
		paymentStatus = "REFUNDED"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE payments SET status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND payment_id=?`, paymentStatus, actor.UserID, now, actor.ProjectID, paymentID); err != nil {
		return importApplyError(row.number, err)
	}
	if err := s.writeChange(ctx, tx, actor, "refund", refundID, "imported", nil, map[string]any{"refundId": refundID, "paymentId": paymentID, "orderId": orderID, "transactionNo": transaction, "amount": fixed2Text(row.data, "amount_cny"), "importJobId": importID}); err != nil {
		return importApplyError(row.number, err)
	}
	return nil
}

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

func lookupCatalogID(ctx context.Context, queryer rowQueryer, projectID int64, code string) (int64, error) {
	var id int64
	err := queryer.QueryRowContext(ctx, `SELECT catalog_item_id FROM catalog_items WHERE project_id=? AND item_code=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1`, projectID, code).Scan(&id)
	return id, err
}

func lookupPackageID(ctx context.Context, queryer rowQueryer, projectID int64, code string) (int64, error) {
	var id int64
	err := queryer.QueryRowContext(ctx, `SELECT package_id FROM packages WHERE project_id=? AND package_code=? AND status='ACTIVE' AND deleted_at IS NULL LIMIT 1`, projectID, code).Scan(&id)
	return id, err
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
