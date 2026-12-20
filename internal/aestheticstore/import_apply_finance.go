package aestheticstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
	"sort"
	"strconv"
	"time"
)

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
		if err := campusctx.Stamp(ctx, tx, "orders",
			"order_id=? AND project_id=?", orderID, actor.ProjectID); err != nil {
			return importApplyError(header.number, err)
		}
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
