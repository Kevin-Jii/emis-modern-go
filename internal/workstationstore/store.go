// Package workstationstore 是护士/医生工作站域的持久化实现（第 2b 步自
// internal/store 搬出），实现 nurseworkstation.Repository 与
// infusionlabel.Repository 接口。
package workstationstore

import (
	"context"
	"database/sql"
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
