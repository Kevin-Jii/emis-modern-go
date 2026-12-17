// Package documentstore 是文档中心/评分表域的持久化实现（第 2b 步自
// internal/store 搬出），实现 documentapi.Store 接口。
package documentstore

import (
	"context"
	"database/sql"
	"strings"

	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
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

func projectDepartmentID(ctx context.Context, executor sqlExecutor, projectID, departmentID int64) (int64, error) {
	_ = ctx
	_ = executor
	if projectID <= 0 || departmentID <= 0 {
		return 0, nil
	}
	// Department IDs come from the authenticated platform identity and are stored as external identifiers.
	return departmentID, nil
}
