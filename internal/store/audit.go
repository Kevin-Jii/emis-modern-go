// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"emis-unified-go/internal/model"
	"encoding/json"
)

// WriteAuditLog 写入审计日志，并保持调用方约定的输入、输出和错误边界。
func (s *Store) WriteAuditLog(ctx context.Context, user model.User, module, action, method, path, detail, ip string) error {
	encodedDetail, err := json.Marshal(map[string]string{"message": detail})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, module, action, method, path, ip, encodedDetail)
	return err
}
