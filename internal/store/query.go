package store

import (
	"context"
	"database/sql"

	"emis-unified-go/internal/model"
)

// queryRows 执行查询并逐行扫描为 []T，收敛列表查询的重复骨架。
func queryRows[T any](ctx context.Context, db *sql.DB, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// scanProject 扫描项目行（ListProjects/ListBoundProjects 共用列序）。
func scanProject(rows *sql.Rows) (model.Project, error) {
	var project model.Project
	var enabled int
	err := rows.Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID)
	project.Enabled = enabled == 1
	return project, err
}
