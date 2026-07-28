// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：knowledge_dictionary.go
// 功能说明：负责知识库字典相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/model"
)

// ResolveKnowledgeDictionary 解析知识库字典，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ResolveKnowledgeDictionary(ctx context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error) {
	var library model.KnowledgeBase
	var node model.KnowledgeBaseNode
	err := s.db.QueryRowContext(ctx, `SELECT kb.knowledge_base_id, kb.project_id, kb.base_code, kb.base_name,
		COALESCE(kb.description,''), kb.order_num, kb.status, kb.version,
		n.node_id, n.project_id, n.knowledge_base_id, n.parent_id, COALESCE(n.identifier,''), n.node_code,
		n.node_name, COALESCE(n.business_domain,''), n.max_length, n.value_type, COALESCE(n.dictionary_type,''),
		n.order_num, n.status, n.version,
		(SELECT COUNT(*) FROM knowledge_base_node_options o WHERE o.project_id=n.project_id AND o.node_id=n.node_id)
		FROM knowledge_bases kb
		JOIN knowledge_base_nodes n ON n.project_id=kb.project_id AND n.knowledge_base_id=kb.knowledge_base_id
		WHERE kb.project_id=? AND kb.base_code=? AND n.node_code=? LIMIT 1`, projectID, baseCode, nodeCode).
		Scan(&library.ID, &library.ProjectID, &library.Code, &library.Name, &library.Description, &library.OrderNum,
			&library.Status, &library.Version, &node.ID, &node.ProjectID, &node.KnowledgeBaseID, &node.ParentID,
			&node.Identifier, &node.Code, &node.Name, &node.BusinessDomain, &node.MaxLength, &node.ValueType,
			&node.DictionaryType, &node.OrderNum, &node.Status, &node.Version, &node.OptionCount)
	if errors.Is(err, sql.ErrNoRows) {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, ErrNotFound
	}
	return library, node, err
}

// ListKnowledgeDictionaryEntries 查询知识库字典条目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListKnowledgeDictionaryEntries(ctx context.Context, projectID int64, baseCode, nodeCode string, query model.KnowledgeDictionaryQuery) (model.KnowledgeDictionaryPage, error) {
	library, node, err := s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryPage{}, err
	}
	query = normalizeKnowledgeDictionaryQuery(query)
	where, args := knowledgeDictionaryWhere(projectID, library.ID, node.ID, query)
	result := model.KnowledgeDictionaryPage{Page: query.Page, PageSize: query.PageSize}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM knowledge_base_node_options `+where, args...).Scan(&result.Total); err != nil {
		return model.KnowledgeDictionaryPage{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(status='0'), 0), COALESCE(SUM(status='1'), 0)
		FROM knowledge_base_node_options WHERE project_id=? AND knowledge_base_id=? AND node_id=?`, projectID, library.ID, node.ID).
		Scan(&result.ActiveCount, &result.InactiveCount); err != nil {
		return model.KnowledgeDictionaryPage{}, err
	}
	totalPages := knowledgeDictionaryTotalPages(result.Total, query.PageSize)
	if result.Page > totalPages {
		result.Page = totalPages
	}
	offset := (result.Page - 1) * result.PageSize
	rows, err := s.db.QueryContext(ctx, `SELECT option_id, project_id, knowledge_base_id, node_id,
		option_value, option_text, COALESCE(pinyin_code,''), COALESCE(wubi_code,''), COALESCE(comment,''),
		order_num, status, version FROM knowledge_base_node_options `+where+`
		ORDER BY order_num, option_id LIMIT ? OFFSET ?`, append(args, result.PageSize, offset)...)
	if err != nil {
		return model.KnowledgeDictionaryPage{}, err
	}
	defer rows.Close()
	result.Entries = make([]model.KnowledgeDictionaryEntry, 0, result.PageSize)
	for rows.Next() {
		var entry model.KnowledgeDictionaryEntry
		if err := rows.Scan(&entry.ID, &entry.ProjectID, &entry.KnowledgeBaseID, &entry.NodeID, &entry.Code,
			&entry.Name, &entry.PinyinCode, &entry.WubiCode, &entry.Comment, &entry.OrderNum, &entry.Status,
			&entry.Version); err != nil {
			return model.KnowledgeDictionaryPage{}, err
		}
		result.Entries = append(result.Entries, entry)
	}
	return result, rows.Err()
}

// GetKnowledgeDictionaryEntry 读取知识库字典条目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, entryID int64) (model.KnowledgeDictionaryEntry, error) {
	library, node, err := s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	var entry model.KnowledgeDictionaryEntry
	err = s.db.QueryRowContext(ctx, `SELECT option_id, project_id, knowledge_base_id, node_id,
		option_value, option_text, COALESCE(pinyin_code,''), COALESCE(wubi_code,''), COALESCE(comment,''),
		order_num, status, version FROM knowledge_base_node_options
		WHERE project_id=? AND knowledge_base_id=? AND node_id=? AND option_id=?`, projectID, library.ID, node.ID, entryID).
		Scan(&entry.ID, &entry.ProjectID, &entry.KnowledgeBaseID, &entry.NodeID, &entry.Code, &entry.Name,
			&entry.PinyinCode, &entry.WubiCode, &entry.Comment, &entry.OrderNum, &entry.Status, &entry.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return model.KnowledgeDictionaryEntry{}, ErrNotFound
	}
	return entry, err
}

// CreateKnowledgeDictionaryEntry 创建知识库字典条目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, input model.KnowledgeDictionaryMutation) (model.KnowledgeDictionaryEntry, error) {
	if err := normalizeKnowledgeDictionaryMutation(&input, false); err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	library, node, err := s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO knowledge_base_node_options(
		project_id, knowledge_base_id, node_id, option_text, option_value, pinyin_code, wubi_code, comment, order_num, status
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, library.ID, node.ID, input.Name, input.Code,
		nullableString(input.PinyinCode), nullableString(input.WubiCode), nullableString(input.Comment), input.OrderNum, input.Status)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, fmt.Errorf("create knowledge dictionary entry: %w", err)
	}
	entryID, err := result.LastInsertId()
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	return s.GetKnowledgeDictionaryEntry(ctx, projectID, baseCode, nodeCode, entryID)
}

// UpdateKnowledgeDictionaryEntry 更新知识库字典条目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, entryID int64, input model.KnowledgeDictionaryMutation) (model.KnowledgeDictionaryEntry, error) {
	if err := normalizeKnowledgeDictionaryMutation(&input, true); err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	library, node, err := s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE knowledge_base_node_options SET option_text=?, option_value=?,
		pinyin_code=?, wubi_code=?, comment=?, order_num=?, status=?, version=version+1
		WHERE project_id=? AND knowledge_base_id=? AND node_id=? AND option_id=? AND version=?`, input.Name, input.Code,
		nullableString(input.PinyinCode), nullableString(input.WubiCode), nullableString(input.Comment), input.OrderNum,
		input.Status, projectID, library.ID, node.ID, entryID, input.Version)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, fmt.Errorf("update knowledge dictionary entry: %w", err)
	}
	if err := requireKnowledgeBaseMutation(result); err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	return s.GetKnowledgeDictionaryEntry(ctx, projectID, baseCode, nodeCode, entryID)
}

// DeleteKnowledgeDictionaryEntry 删除知识库字典条目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteKnowledgeDictionaryEntry(ctx context.Context, projectID int64, baseCode, nodeCode string, entryID int64) error {
	library, node, err := s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM knowledge_base_node_options
		WHERE project_id=? AND knowledge_base_id=? AND node_id=? AND option_id=?`, projectID, library.ID, node.ID, entryID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// normalizeKnowledgeDictionaryQuery 归一化知识库字典查询，并保持调用方约定的输入、输出和错误边界。
func normalizeKnowledgeDictionaryQuery(query model.KnowledgeDictionaryQuery) model.KnowledgeDictionaryQuery {
	query.Keyword = strings.TrimSpace(query.Keyword)
	query.Status = strings.TrimSpace(query.Status)
	if query.Status != "0" && query.Status != "1" {
		query.Status = ""
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize != 20 && query.PageSize != 50 && query.PageSize != 100 {
		query.PageSize = 50
	}
	return query
}

// knowledgeDictionaryWhere 执行知识库字典筛选条件，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryWhere(projectID, knowledgeBaseID, nodeID int64, query model.KnowledgeDictionaryQuery) (string, []any) {
	where := `WHERE project_id=? AND knowledge_base_id=? AND node_id=?`
	args := []any{projectID, knowledgeBaseID, nodeID}
	if query.Status != "" {
		where += ` AND status=?`
		args = append(args, query.Status)
	}
	if query.Keyword != "" {
		keyword := "%" + query.Keyword + "%"
		where += ` AND (option_value LIKE ? OR option_text LIKE ? OR COALESCE(pinyin_code,'') LIKE ? OR COALESCE(wubi_code,'') LIKE ?)`
		args = append(args, keyword, keyword, keyword, keyword)
	}
	return where, args
}

// knowledgeDictionaryTotalPages 计算知识库字典页面，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryTotalPages(total int64, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

// normalizeKnowledgeDictionaryMutation 归一化知识库字典变更，并保持调用方约定的输入、输出和错误边界。
func normalizeKnowledgeDictionaryMutation(input *model.KnowledgeDictionaryMutation, requireVersion bool) error {
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.PinyinCode = strings.TrimSpace(input.PinyinCode)
	input.WubiCode = strings.TrimSpace(input.WubiCode)
	input.Comment = strings.TrimSpace(input.Comment)
	input.Status = normalizeKnowledgeBaseStatus(input.Status)
	if input.Code == "" || input.Name == "" || len(input.Code) > 255 || len(input.Name) > 255 ||
		len(input.PinyinCode) > 100 || len(input.WubiCode) > 100 || len(input.Comment) > 500 || input.OrderNum < 0 ||
		(requireVersion && input.Version <= 0) {
		return ErrInvalidKnowledgeBase
	}
	return nil
}
