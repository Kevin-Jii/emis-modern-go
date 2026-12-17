// Package notificationstore 是通知域（项目级通知维护与用户通知中心）
// 的持久化实现（第 2b 步自 internal/store 搬出），实现
// notificationapi.Store 接口。ErrNotificationInvalidInput 与
// ErrNotificationRecipientUnavailable 在本包 notification.go 唯一定义；
// 通用错误别名 domainerr，保证 errors.Is 身份一致。
package notificationstore

import (
	"context"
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

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 与 internal/store 同名常量保持一致（域拆分过渡期各包一份）。
const activeProjectUserWhere = `u.status='0' AND r.status='0'
	AND (r.valid_from IS NULL OR r.valid_from<=NOW())
	AND (r.valid_until IS NULL OR r.valid_until>NOW())
	AND (ur.valid_from IS NULL OR ur.valid_from<=NOW())
	AND (ur.valid_until IS NULL OR ur.valid_until>NOW())`
