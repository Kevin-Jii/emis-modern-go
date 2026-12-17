// Package qualitystore 是质控指标域的持久化实现（第 2b 步自
// internal/store 搬出），实现 qualityapi.Store 接口。
package qualitystore

import (
	"database/sql"
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}
