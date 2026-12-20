package aestheticstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
)

type orderSource struct {
	itemType            string
	code                string
	name                string
	treatmentPlanItemID int64
}

const maxMoneyMinor int64 = 999999999999999999

func (s *Store) CreateOrder(ctx context.Context, actor aesthetic.Actor, input aesthetic.OrderInput) (aesthetic.Order, error) {
	if err := validateActor(actor); err != nil || input.CustomerID <= 0 || strings.TrimSpace(input.OrderNo) == "" || len(input.Items) == 0 {
		return aesthetic.Order{}, aesthetic.ErrInvalidInput
	}
	var total int64
	for _, item := range input.Items {
		unitPrice, parseErr := aesthetic.ParseMoney(item.UnitPrice)
		if parseErr != nil || item.Quantity <= 0 || (item.CatalogItemID <= 0) == (item.PackageID <= 0) || (unitPrice > 0 && int64(item.Quantity) > maxMoneyMinor/unitPrice) {
			return aesthetic.Order{}, aesthetic.ErrInvalidInput
		}
		line := int64(item.Quantity) * unitPrice
		if total > maxMoneyMinor-line {
			return aesthetic.Order{}, aesthetic.ErrInvalidInput
		}
		total += line
	}
	totalMoney := aesthetic.FormatMoney(total)
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Order{}, err
	}
	defer tx.Rollback()
	if input.TreatmentPlanID > 0 {
		var planStatus string
		err := tx.QueryRowContext(ctx, `
			SELECT status
			FROM treatment_plans
			WHERE project_id=? AND treatment_plan_id=? AND customer_id=?
			FOR UPDATE`, actor.ProjectID, input.TreatmentPlanID, input.CustomerID).Scan(&planStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return aesthetic.Order{}, aesthetic.ErrNotFound
		}
		if err != nil {
			return aesthetic.Order{}, err
		}
		if planStatus != "APPROVED" {
			return aesthetic.Order{}, aesthetic.ErrInvalidTransition
		}
	}
	sources := make([]orderSource, len(input.Items))
	for index, item := range input.Items {
		if input.TreatmentPlanID == 0 && item.TreatmentPlanItemID > 0 {
			return aesthetic.Order{}, aesthetic.ErrInvalidInput
		}
		if item.CatalogItemID > 0 {
			sources[index].itemType = "SERVICE"
			err = tx.QueryRowContext(ctx, `SELECT item_code,item_name FROM catalog_items WHERE project_id=? AND catalog_item_id=? AND status='ACTIVE' AND deleted_at IS NULL`, actor.ProjectID, item.CatalogItemID).Scan(&sources[index].code, &sources[index].name)
		} else {
			sources[index].itemType = "PACKAGE"
			err = tx.QueryRowContext(ctx, `SELECT package_code,package_name FROM packages WHERE project_id=? AND package_id=? AND status='ACTIVE' AND deleted_at IS NULL`, actor.ProjectID, item.PackageID).Scan(&sources[index].code, &sources[index].name)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return aesthetic.Order{}, aesthetic.ErrNotFound
		}
		if err != nil {
			return aesthetic.Order{}, err
		}
		if input.TreatmentPlanID > 0 {
			planItemID, err := resolveTreatmentPlanItem(ctx, tx, actor.ProjectID, input.TreatmentPlanID, item)
			if err != nil {
				return aesthetic.Order{}, err
			}
			sources[index].treatmentPlanItemID = planItemID
			input.Items[index].TreatmentPlanItemID = planItemID
		}
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO orders(project_id,order_no,customer_id,treatment_plan_id,currency,subtotal,discount,total,paid,refunded,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,'CNY',?,0.00,?,0.00,0.00,'DRAFT',1,?,?,?,?)`, actor.ProjectID, input.OrderNo, input.CustomerID, nullableID(input.TreatmentPlanID), totalMoney, totalMoney, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Order{}, aesthetic.ErrConflict
		}
		return aesthetic.Order{}, err
	}
	orderID, _ := result.LastInsertId()
	if err := campusctx.Stamp(ctx, tx, "orders",
		"order_id=? AND project_id=?", orderID, actor.ProjectID); err != nil {
		return aesthetic.Order{}, err
	}
	for index, item := range input.Items {
		unitPrice, _ := aesthetic.ParseMoney(item.UnitPrice)
		lineTotal := aesthetic.FormatMoney(int64(item.Quantity) * unitPrice)
		itemResult, err := tx.ExecContext(ctx, `
				INSERT INTO order_items(project_id,order_id,catalog_item_id,package_id,treatment_plan_item_id,item_type,item_code,item_name,quantity,unit_price,discount,total,fulfilled_quantity,version,created_by,updated_by,created_at,updated_at)
				VALUES(?,?,?,?,?,?,?,?,?,?,0.00,?,0,1,?,?,?,?)`, actor.ProjectID, orderID, nullableID(item.CatalogItemID), nullableID(item.PackageID), nullableID(sources[index].treatmentPlanItemID), sources[index].itemType, sources[index].code, sources[index].name, item.Quantity, item.UnitPrice, lineTotal, actor.UserID, actor.UserID, now, now)
		if err != nil {
			return aesthetic.Order{}, err
		}
		input.Items[index].OrderItemID, _ = itemResult.LastInsertId()
		input.Items[index].TreatmentPlanItemID = sources[index].treatmentPlanItemID
		input.Items[index].FulfilledQuantity = "0.00"
	}
	value := aesthetic.Order{ID: orderID, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, TreatmentPlanID: input.TreatmentPlanID, OrderNo: input.OrderNo, Total: totalMoney, Paid: "0.00", Refunded: "0.00", Status: "DRAFT", Version: 1, Items: input.Items, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "order", orderID, "created", nil, value); err != nil {
		return aesthetic.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Order{}, err
	}
	return value, nil
}

func resolveTreatmentPlanItem(ctx context.Context, tx *sql.Tx, projectID, treatmentPlanID int64, input aesthetic.OrderItemInput) (int64, error) {
	where := []string{"project_id=?", "treatment_plan_id=?"}
	args := []any{projectID, treatmentPlanID}
	if input.TreatmentPlanItemID > 0 {
		where = append(where, "treatment_plan_item_id=?")
		args = append(args, input.TreatmentPlanItemID)
	}
	if input.CatalogItemID > 0 {
		where = append(where, "catalog_item_id=?", "package_id IS NULL")
		args = append(args, input.CatalogItemID)
	} else {
		where = append(where, "package_id=?")
		args = append(args, input.PackageID)
	}
	rows, err := tx.QueryContext(ctx, `SELECT treatment_plan_item_id FROM treatment_plan_items WHERE `+strings.Join(where, " AND ")+` ORDER BY treatment_plan_item_id LIMIT 2 FOR UPDATE`, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var matches []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		matches = append(matches, id)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(matches) != 1 {
		return 0, aesthetic.ErrInvalidInput
	}
	return matches[0], nil
}

func (s *Store) TransitionOrder(ctx context.Context, actor aesthetic.Actor, orderID, version int64, next string) (aesthetic.Order, error) {
	if err := validateActor(actor); err != nil || orderID <= 0 || version <= 0 {
		return aesthetic.Order{}, aesthetic.ErrInvalidInput
	}
	next = normalizeStatus(next, "")
	if next != "CONFIRMED" && next != "CANCELLED" {
		return aesthetic.Order{}, aesthetic.ErrInvalidTransition
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Order{}, err
	}
	defer tx.Rollback()
	before, err := lockedOrder(ctx, tx, actor.ProjectID, orderID)
	if err != nil {
		return aesthetic.Order{}, err
	}
	if before.Version != version {
		return aesthetic.Order{}, aesthetic.ErrVersionConflict
	}
	if err := aesthetic.ValidateTransition("order", before.Status, next); err != nil {
		return aesthetic.Order{}, err
	}
	now := s.now()
	var placed, closed any
	if next == "CONFIRMED" {
		placed = now
	}
	if next == "CANCELLED" {
		closed = now
	}
	err = rowsAffectedOne(tx.ExecContext(ctx, `UPDATE orders SET status=?,placed_at=COALESCE(?,placed_at),closed_at=COALESCE(?,closed_at),version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND order_id=? AND version=?`, next, placed, closed, actor.UserID, now, actor.ProjectID, orderID, version))
	if err != nil {
		return aesthetic.Order{}, err
	}
	after := before
	after.Status, after.Version, after.UpdatedAt = next, version+1, now
	if err := s.writeChange(ctx, tx, actor, "order", orderID, "status_changed", before, after); err != nil {
		return aesthetic.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Order{}, err
	}
	return after, nil
}

func lockedOrder(ctx context.Context, tx *sql.Tx, projectID, orderID int64) (aesthetic.Order, error) {
	var value aesthetic.Order
	err := tx.QueryRowContext(ctx, `SELECT order_id,project_id,customer_id,COALESCE(treatment_plan_id,0),order_no,total,paid,refunded,status,version,created_at,updated_at FROM orders WHERE project_id=? AND order_id=? FOR UPDATE`, projectID, orderID).Scan(&value.ID, &value.ProjectID, &value.CustomerID, &value.TreatmentPlanID, &value.OrderNo, &value.Total, &value.Paid, &value.Refunded, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Order{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.Order{}, err
	}
	// 三期防串院区：订单流转/收款/退款统一经此锁定入口。
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, tx, aesthetic.ErrNotFound, "orders", campusID, narrowing,
		"project_id=? AND order_id=?", projectID, orderID); err != nil {
		return aesthetic.Order{}, err
	}
	return value, nil
}

func (s *Store) ConfirmOfflinePayment(ctx context.Context, actor aesthetic.Actor, orderID int64, idempotencyKey string, input aesthetic.OfflinePaymentInput) (aesthetic.Payment, error) {
	if err := validateActor(actor); err != nil || orderID <= 0 || strings.TrimSpace(input.Method) == "" {
		return aesthetic.Payment{}, aesthetic.ErrInvalidInput
	}
	amountMinor, err := aesthetic.ParseMoney(input.Amount)
	if err != nil || amountMinor <= 0 {
		return aesthetic.Payment{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.RequireIdempotencyKey(idempotencyKey); err != nil {
		return aesthetic.Payment{}, err
	}
	hash, err := requestHash(struct {
		OrderID int64
		Input   aesthetic.OfflinePaymentInput
	}{orderID, input})
	if err != nil {
		return aesthetic.Payment{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.Payment{}, err
	}
	defer tx.Rollback()
	if existing, existingHash, found, err := findPayment(ctx, tx, actor.ProjectID, idempotencyKey); err != nil {
		return aesthetic.Payment{}, err
	} else if found {
		if existingHash != hash {
			return aesthetic.Payment{}, aesthetic.ErrIdempotencyConflict
		}
		existing.IdempotentReplay = true
		return existing, nil
	}
	now := s.now()
	businessDate, err := shanghaiDate(now)
	if err != nil {
		return aesthetic.Payment{}, err
	}
	if err := ensureBusinessDateUnlocked(ctx, tx, actor.ProjectID, now); err != nil {
		return aesthetic.Payment{}, err
	}
	order, err := lockedOrder(ctx, tx, actor.ProjectID, orderID)
	if err != nil {
		return aesthetic.Payment{}, err
	}
	if order.Status != "CONFIRMED" && order.Status != "PARTIALLY_PAID" {
		return aesthetic.Payment{}, aesthetic.ErrInvalidTransition
	}
	totalMinor, err := aesthetic.ParseMoney(order.Total)
	if err != nil {
		return aesthetic.Payment{}, err
	}
	paidMinor, err := aesthetic.ParseMoney(order.Paid)
	if err != nil {
		return aesthetic.Payment{}, err
	}
	if amountMinor > totalMinor-paidMinor {
		return aesthetic.Payment{}, aesthetic.ErrConflict
	}
	paymentNo := "PAY-" + newEventID()
	providerPayload, _ := json.Marshal(map[string]any{"requestHash": hash, "note": input.Note})
	result, err := tx.ExecContext(ctx, `
		INSERT INTO payments(project_id,order_id,payment_no,operation_type,idempotency_key,payment_provider,payment_method,provider_transaction_no,amount,currency,status,paid_at,provider_payload,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,'CAPTURE',?,'OFFLINE',?,?,?,'CNY','CONFIRMED',?,?,1,?,?,?,?)`, actor.ProjectID, orderID, paymentNo, idempotencyKey, input.Method, nullString(input.ReferenceNo), input.Amount, now, providerPayload, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			_ = tx.Rollback()
			existing, existingHash, found, loadErr := findPayment(ctx, s.db, actor.ProjectID, idempotencyKey)
			if loadErr != nil || !found {
				return aesthetic.Payment{}, err
			}
			if existingHash != hash {
				return aesthetic.Payment{}, aesthetic.ErrIdempotencyConflict
			}
			existing.IdempotentReplay = true
			return existing, nil
		}
		return aesthetic.Payment{}, err
	}
	paymentID, _ := result.LastInsertId()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO account_ledger(project_id,entry_no,customer_id,order_id,payment_id,entry_type,direction,amount,currency,business_date,reference_no,version,created_by,created_at)
		VALUES(?,?,?,?,?,'PAYMENT','CREDIT',?,'CNY',?,?,1,?,?)`, actor.ProjectID, "LED-"+newEventID(), order.CustomerID, orderID, paymentID, input.Amount, businessDate, input.ReferenceNo, actor.UserID, now); err != nil {
		return aesthetic.Payment{}, err
	}
	newPaidMinor := paidMinor + amountMinor
	newPaid := aesthetic.FormatMoney(newPaidMinor)
	newStatus := "PARTIALLY_PAID"
	if newPaidMinor == totalMinor {
		newStatus = "PAID"
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE orders SET paid=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND order_id=? AND version=?`, newPaid, newStatus, actor.UserID, now, actor.ProjectID, orderID, order.Version)); err != nil {
		return aesthetic.Payment{}, err
	}
	if newStatus == "PAID" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO customer_packages(project_id,customer_id,package_id,source_order_id,purchased_quantity,remaining_quantity,valid_from,valid_until,status,version,created_by,updated_by,created_at,updated_at)
			SELECT ?,?,oi.package_id,oi.order_id,oi.quantity,oi.quantity,?,
			  CASE WHEN p.valid_days=0 THEN NULL ELSE DATE_ADD(?, INTERVAL p.valid_days DAY) END,
			  'ACTIVE',1,?,?,?,?
			FROM order_items oi JOIN packages p ON p.project_id=oi.project_id AND p.package_id=oi.package_id
			WHERE oi.project_id=? AND oi.order_id=? AND oi.item_type='PACKAGE'`, actor.ProjectID, order.CustomerID, businessDate, businessDate, actor.UserID, actor.UserID, now, now, actor.ProjectID, orderID); err != nil {
			return aesthetic.Payment{}, err
		}
	}
	payment := aesthetic.Payment{ID: paymentID, ProjectID: actor.ProjectID, OrderID: orderID, PaymentNo: paymentNo, Amount: input.Amount, Refunded: "0.00", Method: input.Method, ReferenceNo: input.ReferenceNo, Status: "CONFIRMED", Version: 1, ConfirmedAt: now}
	updatedOrder := order
	updatedOrder.Paid, updatedOrder.Status, updatedOrder.Version, updatedOrder.UpdatedAt = newPaid, newStatus, order.Version+1, now
	if err := s.writeChange(ctx, tx, actor, "payment", paymentID, "offline_confirmed", nil, payment); err != nil {
		return aesthetic.Payment{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "order", orderID, "payment_applied", order, updatedOrder); err != nil {
		return aesthetic.Payment{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Payment{}, err
	}
	return payment, nil
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func findPayment(ctx context.Context, queryer rowQueryer, projectID int64, key string) (aesthetic.Payment, string, bool, error) {
	var value aesthetic.Payment
	var payload []byte
	var paidAt sql.NullTime
	err := queryer.QueryRowContext(ctx, `SELECT payment_id,project_id,order_id,payment_no,amount,payment_method,COALESCE(provider_transaction_no,''),status,version,paid_at,COALESCE(provider_payload,JSON_OBJECT()) FROM payments WHERE project_id=? AND operation_type='CAPTURE' AND idempotency_key=?`, projectID, key).Scan(&value.ID, &value.ProjectID, &value.OrderID, &value.PaymentNo, &value.Amount, &value.Method, &value.ReferenceNo, &value.Status, &value.Version, &paidAt, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Payment{}, "", false, nil
	}
	if err != nil {
		return aesthetic.Payment{}, "", false, err
	}
	value.ConfirmedAt = paidAt.Time
	var metadata struct {
		RequestHash string `json:"requestHash"`
	}
	_ = json.Unmarshal(payload, &metadata)
	return value, metadata.RequestHash, true, nil
}

func (s *Store) RefundPayment(ctx context.Context, actor aesthetic.Actor, paymentID int64, idempotencyKey string, input aesthetic.RefundInput) (aesthetic.Refund, error) {
	if err := validateActor(actor); err != nil || paymentID <= 0 || strings.TrimSpace(input.Reason) == "" {
		return aesthetic.Refund{}, aesthetic.ErrInvalidInput
	}
	requestedMinor, err := aesthetic.ParseMoney(input.Amount)
	if err != nil || requestedMinor <= 0 {
		return aesthetic.Refund{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.RequireIdempotencyKey(idempotencyKey); err != nil {
		return aesthetic.Refund{}, err
	}
	hash, err := requestHash(struct {
		PaymentID int64
		Input     aesthetic.RefundInput
	}{paymentID, input})
	if err != nil {
		return aesthetic.Refund{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.Refund{}, err
	}
	defer tx.Rollback()
	if existing, existingHash, found, err := findRefund(ctx, tx, actor.ProjectID, idempotencyKey); err != nil {
		return aesthetic.Refund{}, err
	} else if found {
		if existingHash != hash {
			return aesthetic.Refund{}, aesthetic.ErrIdempotencyConflict
		}
		existing.IdempotentReplay = true
		return existing, nil
	}
	now := s.now()
	businessDate, err := shanghaiDate(now)
	if err != nil {
		return aesthetic.Refund{}, err
	}
	if err := ensureBusinessDateUnlocked(ctx, tx, actor.ProjectID, now); err != nil {
		return aesthetic.Refund{}, err
	}
	var orderID int64
	var confirmed, alreadyRefunded aesthetic.Money
	var paymentStatus string
	err = tx.QueryRowContext(ctx, `SELECT order_id,amount,status FROM payments WHERE project_id=? AND payment_id=? FOR UPDATE`, actor.ProjectID, paymentID).Scan(&orderID, &confirmed, &paymentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Refund{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.Refund{}, err
	}
	if paymentStatus != "CONFIRMED" && paymentStatus != "PARTIALLY_REFUNDED" {
		return aesthetic.Refund{}, aesthetic.ErrInvalidTransition
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0.00) FROM refunds WHERE project_id=? AND payment_id=? AND status='CONFIRMED'`, actor.ProjectID, paymentID).Scan(&alreadyRefunded); err != nil {
		return aesthetic.Refund{}, err
	}
	if err := aesthetic.ValidateRefund(confirmed, alreadyRefunded, input.Amount); err != nil {
		return aesthetic.Refund{}, err
	}
	order, err := lockedOrder(ctx, tx, actor.ProjectID, orderID)
	if err != nil {
		return aesthetic.Refund{}, err
	}
	refundNo := "REF-" + newEventID()
	providerPayload, _ := json.Marshal(map[string]any{"requestHash": hash})
	result, err := tx.ExecContext(ctx, `
		INSERT INTO refunds(project_id,order_id,payment_id,refund_no,operation_type,idempotency_key,amount,reason,status,requested_at,completed_at,provider_payload,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,'REFUND',?,?,?,'CONFIRMED',?,?,?,1,?,?,?,?)`, actor.ProjectID, orderID, paymentID, refundNo, idempotencyKey, input.Amount, input.Reason, now, now, providerPayload, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			_ = tx.Rollback()
			existing, existingHash, found, loadErr := findRefund(ctx, s.db, actor.ProjectID, idempotencyKey)
			if loadErr != nil || !found {
				return aesthetic.Refund{}, err
			}
			if existingHash != hash {
				return aesthetic.Refund{}, aesthetic.ErrIdempotencyConflict
			}
			existing.IdempotentReplay = true
			return existing, nil
		}
		return aesthetic.Refund{}, err
	}
	refundID, _ := result.LastInsertId()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO account_ledger(project_id,entry_no,customer_id,order_id,payment_id,refund_id,entry_type,direction,amount,currency,business_date,reference_no,version,created_by,created_at)
		VALUES(?,?,?,?,?,?,'REFUND','DEBIT',?,'CNY',?, ?,1,?,?)`, actor.ProjectID, "LED-"+newEventID(), order.CustomerID, orderID, paymentID, refundID, input.Amount, businessDate, refundNo, actor.UserID, now); err != nil {
		return aesthetic.Refund{}, err
	}
	confirmedMinor, _ := aesthetic.ParseMoney(confirmed)
	alreadyRefundedMinor, _ := aesthetic.ParseMoney(alreadyRefunded)
	newPaymentRefunded := alreadyRefundedMinor + requestedMinor
	newPaymentStatus := "CONFIRMED"
	if newPaymentRefunded == confirmedMinor {
		newPaymentStatus = "REFUNDED"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE payments SET status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND payment_id=?`, newPaymentStatus, actor.UserID, now, actor.ProjectID, paymentID); err != nil {
		return aesthetic.Refund{}, err
	}
	orderRefundedMinor, err := aesthetic.ParseMoney(order.Refunded)
	if err != nil {
		return aesthetic.Refund{}, err
	}
	orderPaidMinor, err := aesthetic.ParseMoney(order.Paid)
	if err != nil {
		return aesthetic.Refund{}, err
	}
	newOrderRefundedMinor := orderRefundedMinor + requestedMinor
	newOrderRefunded := aesthetic.FormatMoney(newOrderRefundedMinor)
	newOrderStatus := order.Status
	if newOrderRefundedMinor == orderPaidMinor {
		newOrderStatus = "REFUNDED"
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE orders SET refunded=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND order_id=? AND version=?`, newOrderRefunded, newOrderStatus, actor.UserID, now, actor.ProjectID, orderID, order.Version)); err != nil {
		return aesthetic.Refund{}, err
	}
	refund := aesthetic.Refund{ID: refundID, ProjectID: actor.ProjectID, PaymentID: paymentID, OrderID: orderID, RefundNo: refundNo, Amount: input.Amount, Reason: input.Reason, Status: "CONFIRMED", Version: 1, ConfirmedAt: now}
	if err := s.writeChange(ctx, tx, actor, "refund", refundID, "offline_confirmed", nil, refund); err != nil {
		return aesthetic.Refund{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Refund{}, err
	}
	return refund, nil
}

func findRefund(ctx context.Context, queryer rowQueryer, projectID int64, key string) (aesthetic.Refund, string, bool, error) {
	var value aesthetic.Refund
	var payload []byte
	var completedAt sql.NullTime
	err := queryer.QueryRowContext(ctx, `SELECT refund_id,project_id,payment_id,order_id,refund_no,amount,reason,status,version,completed_at,COALESCE(provider_payload,JSON_OBJECT()) FROM refunds WHERE project_id=? AND operation_type='REFUND' AND idempotency_key=?`, projectID, key).Scan(&value.ID, &value.ProjectID, &value.PaymentID, &value.OrderID, &value.RefundNo, &value.Amount, &value.Reason, &value.Status, &value.Version, &completedAt, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Refund{}, "", false, nil
	}
	if err != nil {
		return aesthetic.Refund{}, "", false, err
	}
	value.ConfirmedAt = completedAt.Time
	var metadata struct {
		RequestHash string `json:"requestHash"`
	}
	_ = json.Unmarshal(payload, &metadata)
	return value, metadata.RequestHash, true, nil
}

func ensureBusinessDateUnlocked(ctx context.Context, tx *sql.Tx, projectID int64, at time.Time) error {
	var status string
	businessDate, err := shanghaiDate(at)
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT status FROM daily_closures WHERE project_id=? AND business_date=? FOR UPDATE`, projectID, businessDate).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return aesthetic.ValidateDailyCloseMutable(status)
}

func shanghaiDate(value time.Time) (string, error) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return "", err
	}
	return value.In(location).Format(time.DateOnly), nil
}
