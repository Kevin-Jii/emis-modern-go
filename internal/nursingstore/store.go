// Package nursingstore 是护理管理域的持久化实现（第 2b 步自
// internal/store 搬出），实现 nursingapi.Store 接口。
package nursingstore

import (
	"context"
	"database/sql"
	"strings"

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

// 与 internal/store 同名 helper 保持一致（域拆分过渡期各包一份）。
func registrationScope(user model.User, projectID int64, alias string) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1=0", nil
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses, args = append(clauses, prefix+"owner_user_id=?"), append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, prefix+"department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}
