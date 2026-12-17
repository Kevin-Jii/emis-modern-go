// Package nursingstore 是护理管理域的持久化实现（第 2b 步自
// internal/store 搬出），实现 nursingapi.Store 接口。
package nursingstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

// NurseRecordStore 是入院评估创建依赖的护士记录写入面，由
// workstationstore 实现（复用其事务+审计实现，不再复制一份）。
type NurseRecordStore interface {
	CreateNurseRecordAudited(ctx context.Context, projectID int64, resource string, user model.User, input model.NurseRecordInput, state string, event nurseworkstation.AuditEvent) (model.NurseRecord, error)
}

type Store struct {
	db           *sql.DB
	nurseRecords NurseRecordStore
}

func New(db *sql.DB, nurseRecords NurseRecordStore) *Store {
	return &Store{db: db, nurseRecords: nurseRecords}
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
