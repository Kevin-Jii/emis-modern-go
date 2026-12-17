// Package coordinationstore 是协同域（群伤协同、急诊协同、急诊首页）
// 的持久化实现（第 2b 步自 internal/store 搬出），实现
// coordinationapi.Store 与 triage.CoordinationRepository 接口。
// ErrEmergencyTimestampContract 在本包 emergency_homepage.go 唯一定义；
// 通用错误别名 domainerr，保证 errors.Is 身份一致。
package coordinationstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

// MassCasualtyEventStore 是群伤协同依赖的群伤事件可见性查询面，
// 由 triagestore 实现（接口注入，不直接依赖 triagestore 包）。
type MassCasualtyEventStore interface {
	VisibleMassCasualtyEvent(ctx context.Context, projectID, eventID int64, user model.User) (triage.MassCasualtyEvent, error)
}

type Store struct {
	db     *sql.DB
	events MassCasualtyEventStore
}

func New(db *sql.DB, events MassCasualtyEventStore) *Store {
	return &Store{db: db, events: events}
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// getMassCasualtyEvent 经注入的群伤事件查询面校验事件存在与数据范围。
func (s *Store) getMassCasualtyEvent(ctx context.Context, projectID, eventID int64, user model.User) (triage.MassCasualtyEvent, error) {
	if s.events == nil {
		return triage.MassCasualtyEvent{}, ErrNotFound
	}
	return s.events.VisibleMassCasualtyEvent(ctx, projectID, eventID, user)
}

// 以下 helper 与 internal/store 同名实现保持一致（域拆分过渡期各包一份）。
// writeTriageAudit 须在调用方事务内执行以保持审计原子性，故本包保留一份，
// 不经 triagestore 的非事务审计入口。

func writeTriageAudit(ctx context.Context, executor sqlExecutor, user model.User, event triage.AuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return nil
	}
	detailFields := map[string]any{"message": event.Detail}
	for key, value := range metadata {
		detailFields[key] = value
	}
	detail, err := json.Marshal(detailFields)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

func expectAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func splitCodes(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func joinCodes(values []string) string {
	clean := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			clean = append(clean, value)
		}
	}
	return strings.Join(clean, ",")
}

func patientScope(user model.User, projectID int64) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1 = 0", nil
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses = append(clauses, "owner_user_id = ?")
			args = append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, "department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}
