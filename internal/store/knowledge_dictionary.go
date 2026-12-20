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
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
)

type knowledgeDictionarySeed struct {
	BaseName    string
	Description string
	OrderNum    int
	NodeName    string
}

func knowledgeDictionarySeedSpec(baseCode, nodeCode string) (knowledgeDictionarySeed, bool) {
	switch {
	case baseCode == "SURGERY_DICTIONARY" && nodeCode == "SURGERY_DICTIONARY_ITEMS":
		return knowledgeDictionarySeed{BaseName: "手术字典", Description: "手术编码维护", OrderNum: 16, NodeName: "手术字典"}, true
	case baseCode == "DISEASE_DICTIONARY" && nodeCode == "DISEASE_DICTIONARY_ITEMS":
		return knowledgeDictionarySeed{BaseName: "疾病字典", Description: "疾病编码维护", OrderNum: 17, NodeName: "疾病字典"}, true
	default:
		return knowledgeDictionarySeed{}, false
	}
}

// EnsureKnowledgeDictionary 确保项目已初始化对应的手术或疾病字典库和节点；已存在则直接返回。
func (s *Store) EnsureKnowledgeDictionary(ctx context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error) {
	library, node, err := s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
	if err == nil {
		return library, node, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	spec, ok := knowledgeDictionarySeedSpec(baseCode, nodeCode)
	if !ok {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, ErrNotFound
	}
	if err := requireEnabledProject(ctx, s.db, projectID); err != nil {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var libraryID int64
	lookupQuery := `SELECT knowledge_base_id FROM knowledge_bases WHERE project_id=? AND base_code=?`
	lookupArgs := []any{projectID, baseCode}
	if clause, clauseArgs := platformScopeClause(ctx, tx, "knowledge_bases", ""); clause != "" {
		lookupQuery += ` AND ` + clause
		lookupArgs = append(lookupArgs, clauseArgs...)
	}
	if campusctx.ColumnExists(ctx, tx, "knowledge_bases") {
		lookupQuery += ` ORDER BY campus_id DESC`
	}
	lookupQuery += ` LIMIT 1`
	err = tx.QueryRowContext(ctx, lookupQuery, lookupArgs...).Scan(&libraryID)
	if errors.Is(err, sql.ErrNoRows) {
		result, execErr := tx.ExecContext(ctx, `INSERT INTO knowledge_bases(
			project_id, base_code, base_name, description, order_num, status, created_by, updated_by
		) VALUES (?, ?, ?, ?, ?, '0', 0, 0)`, projectID, baseCode, spec.BaseName, spec.Description, spec.OrderNum)
		if execErr != nil {
			return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, fmt.Errorf("ensure knowledge dictionary: %w", execErr)
		}
		libraryID, err = result.LastInsertId()
		if err != nil {
			return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
		}
		if err := stampPlatformRow(ctx, tx, "knowledge_bases", libraryID, projectID); err != nil {
			return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
		}
	} else if err != nil {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	var nodeID int64
	err = tx.QueryRowContext(ctx, `SELECT node_id FROM knowledge_base_nodes WHERE project_id=? AND knowledge_base_id=? AND node_code=?`, projectID, libraryID, nodeCode).Scan(&nodeID)
	if errors.Is(err, sql.ErrNoRows) {
		nodeResult, execErr := tx.ExecContext(ctx, `INSERT INTO knowledge_base_nodes(
			project_id, knowledge_base_id, parent_id, identifier, node_code, node_name, business_domain,
			max_length, value_type, dictionary_type, order_num, status, created_by, updated_by
		) VALUES (?, ?, 0, NULL, ?, ?, NULL, 0, 'list', NULL, 0, '0', 0, 0)`, projectID, libraryID, nodeCode, spec.NodeName)
		if execErr != nil {
			return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, fmt.Errorf("ensure knowledge dictionary node: %w", execErr)
		}
		if newNodeID, idErr := nodeResult.LastInsertId(); idErr == nil {
			if err := stampPlatformRow(ctx, tx, "knowledge_base_nodes", newNodeID, projectID); err != nil {
				return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
			}
		}
	} else if err != nil {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	return s.ResolveKnowledgeDictionary(ctx, projectID, baseCode, nodeCode)
}

// EnsureProjectKnowledgeDictionaries 为新建项目初始化手术字典和疾病字典。
func (s *Store) EnsureProjectKnowledgeDictionaries(ctx context.Context, projectID int64) error {
	for _, item := range []struct{ base, node string }{
		{"SURGERY_DICTIONARY", "SURGERY_DICTIONARY_ITEMS"},
		{"DISEASE_DICTIONARY", "DISEASE_DICTIONARY_ITEMS"},
	} {
		if _, _, err := s.EnsureKnowledgeDictionary(ctx, projectID, item.base, item.node); err != nil {
			return err
		}
	}
	return nil
}

// ResolveKnowledgeDictionary 解析知识库字典，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ResolveKnowledgeDictionary(ctx context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error) {
	var library model.KnowledgeBase
	var node model.KnowledgeBaseNode
	query := `SELECT kb.knowledge_base_id, kb.project_id, kb.base_code, kb.base_name,
		COALESCE(kb.description,''), kb.order_num, kb.status, kb.version,
		n.node_id, n.project_id, n.knowledge_base_id, n.parent_id, COALESCE(n.identifier,''), n.node_code,
		n.node_name, COALESCE(n.business_domain,''), n.max_length, n.value_type, COALESCE(n.dictionary_type,''),
		n.order_num, n.status, n.version,
		(SELECT COUNT(*) FROM knowledge_base_node_options o WHERE o.project_id=n.project_id AND o.node_id=n.node_id)
		FROM knowledge_bases kb
		JOIN knowledge_base_nodes n ON n.project_id=kb.project_id AND n.knowledge_base_id=kb.knowledge_base_id
		WHERE kb.project_id=? AND kb.base_code=? AND n.node_code=?`
	args := []any{projectID, baseCode, nodeCode}
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "knowledge_bases", "kb"); clause != "" {
		query += ` AND ` + clause
		args = append(args, clauseArgs...)
	}
	// 院区专属字典优先于通用字典（campus_id 大者先），迁移未跑时无此列排序。
	if campusctx.ColumnExists(ctx, s.db, "knowledge_bases") {
		query += ` ORDER BY kb.campus_id DESC`
	}
	query += ` LIMIT 1`
	err := s.db.QueryRowContext(ctx, query, args...).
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
		storehelper.NullableString(input.PinyinCode), storehelper.NullableString(input.WubiCode), storehelper.NullableString(input.Comment), input.OrderNum, input.Status)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, fmt.Errorf("create knowledge dictionary entry: %w", err)
	}
	entryID, err := result.LastInsertId()
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	if err := stampPlatformRow(ctx, s.db, "knowledge_base_node_options", entryID, projectID); err != nil {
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
		storehelper.NullableString(input.PinyinCode), storehelper.NullableString(input.WubiCode), storehelper.NullableString(input.Comment), input.OrderNum,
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
