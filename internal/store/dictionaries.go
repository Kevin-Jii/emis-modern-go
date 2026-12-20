// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：dictionaries.go
// 功能说明：负责字典相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"fmt"
	"strings"

	"emis-unified-go/internal/dictionary"
)

// ListDictionaryItems 查询字典，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDictionaryItems(ctx context.Context, projectID int64, typeCodes []string) ([]dictionary.Item, error) {
	if projectID <= 0 || len(typeCodes) == 0 {
		return nil, dictionary.ErrInvalidTypeCodes
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(typeCodes)), ",")
	query := `SELECT dictionary_item_id, project_id, type_code, info_code, info,
		COALESCE(remark, ''), parent_code, order_num, status, version
		FROM project_dictionary_items
		WHERE project_id=? AND status='0' AND type_code IN (` + placeholders + `)
		ORDER BY type_code, order_num, dictionary_item_id`
	args := make([]any, 0, len(typeCodes)+2)
	args = append(args, projectID)
	for _, typeCode := range typeCodes {
		args = append(args, typeCode)
	}
	// 三期：项目字典按当前院区收窄（campus_id=0 通用项各院区可见）。
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "project_dictionary_items", ""); clause != "" {
		query = strings.Replace(query, "ORDER BY", "AND "+clause+" ORDER BY", 1)
		args = append(args, clauseArgs...)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list project dictionary items: %w", err)
	}
	defer rows.Close()
	items := make([]dictionary.Item, 0)
	for rows.Next() {
		var item dictionary.Item
		if err := rows.Scan(
			&item.ID, &item.ProjectID, &item.TypeCode, &item.InfoCode, &item.Info,
			&item.Remark, &item.ParentCode, &item.OrderNum, &item.Status, &item.Version,
		); err != nil {
			return nil, fmt.Errorf("scan project dictionary item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project dictionary items: %w", err)
	}
	return items, nil
}
