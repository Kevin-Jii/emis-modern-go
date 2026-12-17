// Package firstaidstore 是急救域的持久化实现（第 2a 步自
// internal/store 搬出），实现 firstaid.Repository 接口。
package firstaidstore

import (
	"context"
	"database/sql"
	"strings"

	"emis-unified-go/internal/domainerr"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 与 internal/store 同名 helper 保持一致（域拆分过渡期各包一份）。
func projectDepartmentID(_ context.Context, _ sqlExecutor, projectID, departmentID int64) (int64, error) {
	if projectID <= 0 || departmentID <= 0 {
		return 0, nil
	}
	// Department IDs come from the authenticated platform identity and are stored as external identifiers.
	return departmentID, nil
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
