// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：infusion_label.go
// 功能说明：负责输液标签相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationstore

import (
	"context"
	"encoding/json"
	"errors"

	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/model"
)

// RecordInfusionLabelAudit 记录输液标签审计，并保持调用方约定的输入、输出和错误边界。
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
