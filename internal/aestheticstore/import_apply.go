package aestheticstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
	"time"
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
		if err := campusctx.Stamp(ctx, tx, "customers",
			"customer_id=? AND project_id=?", id, actor.ProjectID); err != nil {
			return importApplyError(row.number, err)
		}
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
		if err := campusctx.Stamp(ctx, tx, "appointments",
			"appointment_id=? AND project_id=?", appointmentID, actor.ProjectID); err != nil {
			return importApplyError(header.number, err)
		}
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
