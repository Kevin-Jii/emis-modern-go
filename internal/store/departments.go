// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
)

// ListDepartments 查询部门（含二期院区限定 CampusIDs，空集合 = 通用部门）。
func (s *Store) ListDepartments(ctx context.Context, projectID int64) ([]model.Department, error) {
	departments, err := storehelper.QueryRows(ctx, s.db, `SELECT dept_id, project_id, parent_id, dept_name, COALESCE(dept_code,''), order_num, status FROM departments WHERE project_id=? ORDER BY order_num, dept_id`, func(rows *sql.Rows) (model.Department, error) {
		var department model.Department
		err := rows.Scan(&department.ID, &department.ProjectID, &department.ParentID, &department.Name, &department.Code, &department.OrderNum, &department.Status)
		return department, err
	}, projectID)
	if err != nil {
		return nil, err
	}
	s.attachDepartmentCampuses(ctx, departments)
	return departments, nil
}

// expandDepartmentIDs 执行部门，并保持调用方约定的输入、输出和错误边界。
func (s *Store) expandDepartmentIDs(ctx context.Context, projectID int64, roots []int64) ([]int64, error) {
	departments, err := s.ListDepartments(ctx, projectID)
	if err != nil {
		return nil, err
	}
	children := make(map[int64][]int64)
	for _, department := range departments {
		children[department.ParentID] = append(children[department.ParentID], department.ID)
	}
	selected := make(map[int64]bool)
	queue := append([]int64(nil), roots...)
	for len(queue) > 0 {
		departmentID := queue[0]
		queue = queue[1:]
		if selected[departmentID] {
			continue
		}
		selected[departmentID] = true
		queue = append(queue, children[departmentID]...)
	}
	result := make([]int64, 0, len(selected))
	for _, department := range departments {
		if selected[department.ID] {
			result = append(result, department.ID)
		}
	}
	return result, nil
}
