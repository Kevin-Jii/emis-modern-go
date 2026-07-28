// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：schema_compat.go
// 功能说明：负责数据库结构相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import "context"

// ensureMassCasualtyEventProjectIndex 确保群伤事件，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ensureMassCasualtyEventProjectIndex(ctx context.Context) error {
	var tableCount int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema=DATABASE() AND table_name='mass_casualty_events'`).Scan(&tableCount); err != nil {
		return err
	}
	if tableCount == 0 {
		return nil
	}

	var indexCount int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.statistics
		WHERE table_schema=DATABASE()
		  AND table_name='mass_casualty_events'
		  AND index_name='uk_mass_casualty_event_project'`).Scan(&indexCount); err != nil {
		return err
	}
	if indexCount > 0 {
		return nil
	}

	_, err := s.db.ExecContext(ctx, `
		ALTER TABLE mass_casualty_events
		ADD UNIQUE KEY uk_mass_casualty_event_project (event_id, project_id)`)
	return err
}
