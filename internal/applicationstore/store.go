// Package applicationstore 是应用中心域的持久化实现（第 2b 步自
// internal/store 搬出），实现 applicationapi.Store 接口。
// ErrBusinessApplication* 与 ErrApplicationMenu* 在本包
// application_center.go 唯一定义；通用错误别名 domainerr，保证
// errors.Is 身份一致。
package applicationstore

import (
	"database/sql"

	"emis-unified-go/internal/domainerr"
)

var (
	ErrNotFound = domainerr.ErrNotFound
	ErrConflict = domainerr.ErrConflict
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}
