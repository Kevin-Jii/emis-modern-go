// Package firstaidstore 是急救域的持久化实现（第 2a 步自
// internal/store 搬出），实现 firstaid.Repository 接口。
package firstaidstore

import "database/sql"

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}
