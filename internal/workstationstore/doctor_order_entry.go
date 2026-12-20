// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：doctor_order_entry.go
// 功能说明：负责医生医嘱录入相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
)

// ListDoctorMedicationSystems 查询医生药品系统，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDoctorMedicationSystems(ctx context.Context, projectID int64) ([]model.DoctorOrderOption, error) {
	query := `SELECT DISTINCT system_code, system_name
		FROM medications WHERE project_id=? AND status='0' AND system_code<>''`
	args := []any{projectID}
	if campusID, narrowing := campusctx.FilterWithoutUser(ctx); narrowing {
		if clause, clauseArgs := campusctx.WhereClause(ctx, s.db, "medications", "", campusID, true); clause != "" {
			query += ` AND ` + clause
			args = append(args, clauseArgs...)
		}
	}
	query += ` ORDER BY system_name, system_code`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list doctor medication systems: %w", err)
	}
	defer rows.Close()
	result := make([]model.DoctorOrderOption, 0)
	for rows.Next() {
		var option model.DoctorOrderOption
		if err := rows.Scan(&option.Code, &option.Name); err != nil {
			return nil, err
		}
		result = append(result, option)
	}
	return result, rows.Err()
}

// ListDoctorOrderCatalogItems 查询医生医嘱，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDoctorOrderCatalogItems(ctx context.Context, projectID int64, query model.DoctorOrderCatalogQuery) (model.DoctorOrderCatalogPage, error) {
	query.Kind = strings.ToUpper(strings.TrimSpace(query.Kind))
	query.Condition = strings.TrimSpace(query.Condition)
	query.SystemCode = strings.TrimSpace(query.SystemCode)
	if projectID <= 0 || query.PageNum <= 0 || query.PageSize <= 0 || query.PageSize > 100 {
		return model.DoctorOrderCatalogPage{}, errors.New("invalid doctor order catalog query")
	}
	switch query.Kind {
	case model.DoctorOrderKindMedication:
		return s.listDoctorMedications(ctx, projectID, query)
	case model.DoctorOrderKindService, model.DoctorOrderKindText:
		return s.listDoctorOrderTemplates(ctx, projectID, query)
	default:
		return model.DoctorOrderCatalogPage{}, errors.New("invalid doctor order kind")
	}
}

// GetDoctorOrderCatalogItem 读取医生医嘱，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDoctorOrderCatalogItem(ctx context.Context, projectID int64, kind, itemCode string) (model.DoctorOrderCatalogItem, error) {
	kind = strings.ToUpper(strings.TrimSpace(kind))
	itemCode = strings.TrimSpace(itemCode)
	if projectID <= 0 || itemCode == "" {
		return model.DoctorOrderCatalogItem{}, ErrNotFound
	}
	var item model.DoctorOrderCatalogItem
	var skinTestRequired int
	switch kind {
	case model.DoctorOrderKindMedication:
		medQuery := `SELECT drug_code, drug_name, COALESCE(generic_name,''),
			COALESCE(system_code,''), COALESCE(system_name,''), COALESCE(specification,''),
			COALESCE(dosage_form,''), COALESCE(NULLIF(dose_unit,''), unit, ''),
			COALESCE(NULLIF(package_unit,''), unit, ''), conversion_ratio, default_dosage,
			default_route_code, default_route_name, default_frequency_code,
			default_frequency_name, price, inventory_quantity, skin_test_required, warning_flag
			FROM medications WHERE project_id=? AND drug_code=? AND status='0'`
		medArgs := []any{projectID, itemCode}
		if campusID, narrowing := campusctx.FilterWithoutUser(ctx); narrowing {
			if clause, clauseArgs := campusctx.WhereClause(ctx, s.db, "medications", "", campusID, true); clause != "" {
				medQuery += ` AND ` + clause
				medArgs = append(medArgs, clauseArgs...)
			}
		}
		medQuery += ` ORDER BY campus_id DESC LIMIT 1`
		if !campusctx.ColumnExists(ctx, s.db, "medications") {
			medQuery = strings.Replace(medQuery, " ORDER BY campus_id DESC", "", 1)
		}
		err := s.db.QueryRowContext(ctx, medQuery, medArgs...).Scan(
			&item.ItemCode, &item.ItemName, &item.GenericName, &item.SystemCode, &item.SystemName,
			&item.Specification, &item.DosageForm, &item.DosageUnit, &item.QuantityUnit,
			&item.ConversionRatio, &item.DefaultDosage, &item.DefaultRouteCode, &item.DefaultRouteName,
			&item.DefaultFrequencyCode, &item.DefaultFrequencyName, &item.Price,
			&item.InventoryQuantity, &skinTestRequired, &item.WarningFlag,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return model.DoctorOrderCatalogItem{}, ErrNotFound
		}
		if err != nil {
			return model.DoctorOrderCatalogItem{}, err
		}
	case model.DoctorOrderKindService, model.DoctorOrderKindText:
		err := s.db.QueryRowContext(ctx, `SELECT item_code, item_name, system_code, system_name,
			COALESCE(specification,''), COALESCE(dosage_form,''), COALESCE(dosage_unit,''), COALESCE(quantity_unit,''),
			conversion_ratio, default_dosage, default_route_code, default_route_name, default_frequency_code,
			default_frequency_name, price, skin_test_required, warning_flag
			FROM doctor_order_catalog_items
			WHERE project_id=? AND item_kind=? AND item_code=? AND status='0' LIMIT 1`, projectID, kind, itemCode).Scan(
			&item.ItemCode, &item.ItemName, &item.SystemCode, &item.SystemName,
			&item.Specification, &item.DosageForm, &item.DosageUnit, &item.QuantityUnit,
			&item.ConversionRatio, &item.DefaultDosage,
			&item.DefaultRouteCode, &item.DefaultRouteName, &item.DefaultFrequencyCode,
			&item.DefaultFrequencyName, &item.Price, &skinTestRequired, &item.WarningFlag,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return model.DoctorOrderCatalogItem{}, ErrNotFound
		}
		if err != nil {
			return model.DoctorOrderCatalogItem{}, err
		}
	default:
		return model.DoctorOrderCatalogItem{}, ErrNotFound
	}
	item.Kind = kind
	item.SkinTestRequired = skinTestRequired == 1
	return item, nil
}

// ListDoctorParentOrders 查询医生医嘱，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDoctorParentOrders(ctx context.Context, projectID, emgSeq int64, user model.User, condition string) ([]model.DoctorParentOrder, error) {
	where := []string{
		"r.project_id=?", "r.record_type='orders'", "r.emg_seq=?", "r.status='ACTIVE'",
		"r.record_state IN ('PENDING','ACTIVE','SPLIT')",
		"COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.parentOrderId')) AS UNSIGNED),0)=0",
	}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if condition = strings.TrimSpace(condition); condition != "" {
		value := "%" + condition + "%"
		where = append(where, "(r.business_no LIKE ? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.orderName')) LIKE ?)")
		args = append(args, value, value)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.record_id, r.business_no,
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.orderName')),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.ypgg')),''),
		COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.drugQuan')) AS DECIMAL(14,4)),0),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.zxdw')),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.supplyCode')),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.supplyName')),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.frequCode')),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.frequName')),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.startTime')),''),
		r.record_state, r.version
		FROM nurse_workstation_records r WHERE `+strings.Join(where, " AND ")+`
		ORDER BY r.occurred_at DESC, r.record_id DESC LIMIT 100`, args...)
	if err != nil {
		return nil, fmt.Errorf("list doctor parent orders: %w", err)
	}
	defer rows.Close()
	result := make([]model.DoctorParentOrder, 0)
	for rows.Next() {
		var item model.DoctorParentOrder
		if err := rows.Scan(&item.RecordID, &item.OrderNo, &item.OrderName, &item.Specification,
			&item.Dosage, &item.DosageUnit, &item.RouteCode, &item.RouteName,
			&item.FrequencyCode, &item.FrequencyName, &item.StartTime, &item.State, &item.Version); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// listDoctorMedications 查询医生药品，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listDoctorMedications(ctx context.Context, projectID int64, query model.DoctorOrderCatalogQuery) (model.DoctorOrderCatalogPage, error) {
	where := []string{"project_id=?", "status='0'"}
	args := []any{projectID}
	if campusID, narrowing := campusctx.FilterWithoutUser(ctx); narrowing {
		campusctx.AppendWhere(ctx, s.db, "medications", "", campusID, true, &where, &args)
	}
	if query.Condition != "" {
		value := "%" + query.Condition + "%"
		where = append(where, "(drug_code LIKE ? OR drug_name LIKE ? OR generic_name LIKE ? OR pinyin_code LIKE ?)")
		args = append(args, value, value, value, value)
	}
	if query.SystemCode != "" {
		where = append(where, "system_code=?")
		args = append(args, query.SystemCode)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM medications WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.DoctorOrderCatalogPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT drug_code, drug_name, COALESCE(generic_name,''),
		COALESCE(system_code,''), COALESCE(system_name,''), COALESCE(specification,''),
		COALESCE(dosage_form,''), COALESCE(NULLIF(dose_unit,''), unit, ''),
		COALESCE(NULLIF(package_unit,''), unit, ''), conversion_ratio, default_dosage,
		default_route_code, default_route_name, default_frequency_code,
		default_frequency_name, price, inventory_quantity, skin_test_required, warning_flag
		FROM medications WHERE `+whereSQL+` ORDER BY drug_name, medication_id LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return model.DoctorOrderCatalogPage{}, err
	}
	defer rows.Close()
	items := make([]model.DoctorOrderCatalogItem, 0)
	for rows.Next() {
		item := model.DoctorOrderCatalogItem{Kind: model.DoctorOrderKindMedication}
		var skinTestRequired int
		if err := rows.Scan(&item.ItemCode, &item.ItemName, &item.GenericName, &item.SystemCode,
			&item.SystemName, &item.Specification, &item.DosageForm, &item.DosageUnit,
			&item.QuantityUnit, &item.ConversionRatio, &item.DefaultDosage, &item.DefaultRouteCode, &item.DefaultRouteName,
			&item.DefaultFrequencyCode, &item.DefaultFrequencyName, &item.Price,
			&item.InventoryQuantity, &skinTestRequired, &item.WarningFlag); err != nil {
			return model.DoctorOrderCatalogPage{}, err
		}
		item.SkinTestRequired = skinTestRequired == 1
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return model.DoctorOrderCatalogPage{}, err
	}
	return model.DoctorOrderCatalogPage{Rows: items, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// listDoctorOrderTemplates 查询医生医嘱模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listDoctorOrderTemplates(ctx context.Context, projectID int64, query model.DoctorOrderCatalogQuery) (model.DoctorOrderCatalogPage, error) {
	where := []string{"project_id=?", "item_kind=?", "status='0'"}
	args := []any{projectID, query.Kind}
	if query.Condition != "" {
		value := "%" + query.Condition + "%"
		where = append(where, "(item_code LIKE ? OR item_name LIKE ? OR pinyin_code LIKE ?)")
		args = append(args, value, value, value)
	}
	if query.SystemCode != "" {
		where = append(where, "system_code=?")
		args = append(args, query.SystemCode)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM doctor_order_catalog_items WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.DoctorOrderCatalogPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT item_code, item_name, system_code, system_name,
		COALESCE(specification,''), COALESCE(dosage_form,''), COALESCE(dosage_unit,''), COALESCE(quantity_unit,''),
		conversion_ratio, default_dosage, default_route_code, default_route_name, default_frequency_code,
		default_frequency_name, price, skin_test_required, warning_flag
		FROM doctor_order_catalog_items WHERE `+whereSQL+`
		ORDER BY item_name, catalog_item_id LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return model.DoctorOrderCatalogPage{}, err
	}
	defer rows.Close()
	items := make([]model.DoctorOrderCatalogItem, 0)
	for rows.Next() {
		item := model.DoctorOrderCatalogItem{Kind: query.Kind}
		var skinTestRequired int
		if err := rows.Scan(&item.ItemCode, &item.ItemName, &item.SystemCode, &item.SystemName,
			&item.Specification, &item.DosageForm, &item.DosageUnit, &item.QuantityUnit,
			&item.ConversionRatio, &item.DefaultDosage,
			&item.DefaultRouteCode, &item.DefaultRouteName, &item.DefaultFrequencyCode,
			&item.DefaultFrequencyName, &item.Price, &skinTestRequired, &item.WarningFlag); err != nil {
			return model.DoctorOrderCatalogPage{}, err
		}
		item.SkinTestRequired = skinTestRequired == 1
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return model.DoctorOrderCatalogPage{}, err
	}
	return model.DoctorOrderCatalogPage{Rows: items, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}
