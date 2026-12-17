package store

import (
	"database/sql"
	"emis-unified-go/internal/model"
)

// scanProject 扫描项目行（ListProjects/ListBoundProjects 共用列序）。
func scanProject(rows *sql.Rows) (model.Project, error) {
	var project model.Project
	var enabled int
	err := rows.Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID)
	project.Enabled = enabled == 1
	return project, err
}
