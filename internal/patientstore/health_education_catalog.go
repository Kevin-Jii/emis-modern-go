// Package patientstore 持久化健康教育目录维护数据。
package patientstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
)

const healthEducationCatalogItemColumns = `item_id, project_id, item_no, parent_no, item_name, spell_code,
	enable_state, show_order, content, remark, department_id, owner_user_id, version,
	DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')`

// ListHealthEducationCatalogItems 查询项目内健康教育目录，包含停用条目，供维护页使用。
func (s *Store) ListHealthEducationCatalogItems(ctx context.Context, projectID int64, user model.User, query model.HealthEducationCatalogItemQuery) ([]model.HealthEducationCatalogItem, error) {
	where := []string{"project_id=?"}
	args := []any{projectID}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		where = append(where, "(item_no LIKE ? OR item_name LIKE ? OR spell_code LIKE ? OR content LIKE ?)")
		like := "%" + keyword + "%"
		args = append(args, like, like, like, like)
	}
	if parentNo := strings.TrimSpace(query.ParentNo); parentNo != "" {
		where = append(where, "parent_no=?")
		args = append(args, parentNo)
	}
	if query.EnableState != nil {
		where = append(where, "enable_state=?")
		args = append(args, *query.EnableState)
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patient_health_education_items", "", campusID, narrowing, &where, &args)
	rows, err := s.db.QueryContext(ctx, `SELECT `+healthEducationCatalogItemColumns+`
		FROM patient_health_education_items WHERE `+strings.Join(where, " AND ")+`
		ORDER BY show_order, item_no, item_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.HealthEducationCatalogItem, 0)
	for rows.Next() {
		item, err := scanHealthEducationCatalogItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetHealthEducationCatalogItem 按项目读取单条健康教育目录。
func (s *Store) GetHealthEducationCatalogItem(ctx context.Context, projectID, itemID int64, user model.User) (model.HealthEducationCatalogItem, error) {
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "patient_health_education_items", campusID, narrowing,
		"item_id=? AND project_id=?", itemID, projectID); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	item, err := scanHealthEducationCatalogItem(s.db.QueryRowContext(ctx, `SELECT `+healthEducationCatalogItemColumns+`
		FROM patient_health_education_items WHERE item_id=? AND project_id=?`, itemID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.HealthEducationCatalogItem{}, ErrNotFound
	}
	return item, err
}

// CreateHealthEducationCatalogItemAudited 新增健康教育目录，并与审计同事务提交。
func (s *Store) CreateHealthEducationCatalogItemAudited(ctx context.Context, projectID int64, user model.User, input model.HealthEducationCatalogItemInput, event model.PatientOperationAuditEvent) (model.HealthEducationCatalogItem, error) {
	input = model.NormalizeHealthEducationCatalogItemInput(input, true)
	if err := model.ValidateHealthEducationCatalogItemInput(input, true); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := ensureHealthEducationCatalogParent(ctx, tx, projectID, input.ParentNo, ""); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO patient_health_education_items(
		project_id, item_no, parent_no, item_name, spell_code, enable_state, show_order,
		content, remark, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		projectID, input.ItemNo, input.ParentNo, input.ItemName, input.SpellCode, *input.EnableState, input.ShowOrder,
		input.Content, input.Remark, user.DeptID, user.ID)
	if err != nil {
		return model.HealthEducationCatalogItem{}, mapHealthEducationCatalogWriteError(err)
	}
	itemID, err := result.LastInsertId()
	if err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := campusctx.Stamp(ctx, tx, "patient_health_education_items", "item_id=? AND project_id=?", itemID, projectID); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"itemId": itemID, "itemNo": input.ItemNo, "version": 1,
	}); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	return s.GetHealthEducationCatalogItem(ctx, projectID, itemID, user)
}

// UpdateHealthEducationCatalogItemAudited 按 version 更新健康教育目录，并与审计同事务提交。
func (s *Store) UpdateHealthEducationCatalogItemAudited(ctx context.Context, projectID, itemID int64, user model.User, input model.HealthEducationCatalogItemInput, event model.PatientOperationAuditEvent) (model.HealthEducationCatalogItem, error) {
	input = model.NormalizeHealthEducationCatalogItemInput(input, false)
	if err := model.ValidateHealthEducationCatalogItemInput(input, false); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedHealthEducationCatalogItem(ctx, tx, projectID, itemID, user)
	if err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if current.Version != input.Version {
		return model.HealthEducationCatalogItem{}, ErrConflict
	}
	if input.ItemNo != "" && input.ItemNo != current.ItemNo {
		return model.HealthEducationCatalogItem{}, ErrConflict
	}
	if err := ensureHealthEducationCatalogParent(ctx, tx, projectID, input.ParentNo, current.ItemNo); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := ensureHealthEducationCatalogNoCycle(ctx, tx, projectID, current.ItemNo, input.ParentNo); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE patient_health_education_items
		SET parent_no=?, item_name=?, spell_code=?, enable_state=?, show_order=?, content=?, remark=?, version=version+1
		WHERE item_id=? AND project_id=? AND version=?`,
		input.ParentNo, input.ItemName, input.SpellCode, *input.EnableState, input.ShowOrder, input.Content, input.Remark,
		itemID, projectID, input.Version)
	if err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"itemId": itemID, "itemNo": current.ItemNo, "version": input.Version + 1,
	}); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	return s.GetHealthEducationCatalogItem(ctx, projectID, itemID, user)
}

// DeleteHealthEducationCatalogItemAudited 删除没有下级的健康教育目录条目，并与审计同事务提交。
func (s *Store) DeleteHealthEducationCatalogItemAudited(ctx context.Context, projectID, itemID, version int64, user model.User, event model.PatientOperationAuditEvent) error {
	if err := model.ValidatePatientVersion(version); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedHealthEducationCatalogItem(ctx, tx, projectID, itemID, user)
	if err != nil {
		return err
	}
	if current.Version != version {
		return ErrConflict
	}
	var childCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM patient_health_education_items
		WHERE project_id=? AND parent_no=?`, projectID, current.ItemNo).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM patient_health_education_items
		WHERE item_id=? AND project_id=? AND version=?`, itemID, projectID, version)
	if err != nil {
		return err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"itemId": itemID, "itemNo": current.ItemNo, "version": version,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

type healthEducationCatalogScanner interface {
	Scan(dest ...any) error
}

func scanHealthEducationCatalogItem(scanner healthEducationCatalogScanner) (model.HealthEducationCatalogItem, error) {
	var item model.HealthEducationCatalogItem
	err := scanner.Scan(&item.ItemID, &item.ProjectID, &item.ItemNo, &item.ParentNo, &item.ItemName, &item.SpellCode,
		&item.EnableState, &item.ShowOrder, &item.Content, &item.Remark, &item.DepartmentID, &item.OwnerUserID,
		&item.Version, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func lockedHealthEducationCatalogItem(ctx context.Context, tx *sql.Tx, projectID, itemID int64, user model.User) (model.HealthEducationCatalogItem, error) {
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, tx, ErrNotFound, "patient_health_education_items", campusID, narrowing,
		"item_id=? AND project_id=?", itemID, projectID); err != nil {
		return model.HealthEducationCatalogItem{}, err
	}
	item, err := scanHealthEducationCatalogItem(tx.QueryRowContext(ctx, `SELECT `+healthEducationCatalogItemColumns+`
		FROM patient_health_education_items WHERE item_id=? AND project_id=? FOR UPDATE`, itemID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.HealthEducationCatalogItem{}, ErrNotFound
	}
	return item, err
}

func ensureHealthEducationCatalogParent(ctx context.Context, tx *sql.Tx, projectID int64, parentNo, currentItemNo string) error {
	if parentNo == model.HealthEducationCatalogRootParentNo {
		return nil
	}
	if currentItemNo != "" && parentNo == currentItemNo {
		return ErrConflict
	}
	var parentID int64
	err := tx.QueryRowContext(ctx, `SELECT item_id FROM patient_health_education_items
		WHERE project_id=? AND item_no=?`, projectID, parentNo).Scan(&parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func ensureHealthEducationCatalogNoCycle(ctx context.Context, tx *sql.Tx, projectID int64, itemNo, parentNo string) error {
	seen := map[string]bool{itemNo: true}
	current := parentNo
	for current != "" && current != model.HealthEducationCatalogRootParentNo {
		if seen[current] {
			return ErrConflict
		}
		seen[current] = true
		var nextParent string
		err := tx.QueryRowContext(ctx, `SELECT parent_no FROM patient_health_education_items
			WHERE project_id=? AND item_no=?`, projectID, current).Scan(&nextParent)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		current = nextParent
	}
	return nil
}

func mapHealthEducationCatalogWriteError(err error) error {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return ErrConflict
	}
	return err
}
