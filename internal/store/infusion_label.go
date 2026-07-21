package store

import (
	"context"
	"encoding/json"
	"errors"

	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/model"
)

// RecordInfusionLabelAudit persists an external-operation attempt or outcome.
// Callers intentionally omit patient names, visit cards, prescription numbers,
// medication values, and raw HIS or PrintService payloads from metadata.
func (s *Store) RecordInfusionLabelAudit(ctx context.Context, user model.User, event infusionlabel.AuditEvent, metadata map[string]any) error {
	if s == nil || s.db == nil {
		return errors.New("infusion-label audit storage is unavailable")
	}
	detailFields := make(map[string]any, len(metadata)+1)
	for key, value := range metadata {
		detailFields[key] = value
	}
	detailFields["message"] = event.Detail
	detail, err := json.Marshal(detailFields)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
