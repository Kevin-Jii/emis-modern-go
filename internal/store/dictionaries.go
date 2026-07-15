package store

import (
	"context"
	"fmt"
	"strings"

	"emis-unified-go/internal/dictionary"
)

// ListDictionaryItems implements dictionary.Repository with a project-scoped
// MySQL query. It returns active reference values only and has no side effects.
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
	args := make([]any, 0, len(typeCodes)+1)
	args = append(args, projectID)
	for _, typeCode := range typeCodes {
		args = append(args, typeCode)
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
