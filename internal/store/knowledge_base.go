// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：knowledge_base.go
// 功能说明：负责知识库相关的数据查询、事务写入、项目隔离和审计落库。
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
	"slices"
	"sort"
	"strings"
)

var (
	ErrInvalidKnowledgeBase      = errors.New("knowledge base input is invalid")
	ErrKnowledgeBaseAccessDenied = errors.New("department cannot access the knowledge base")
)

var knowledgeBaseValueTypes = map[string]bool{
	"text": true, "date": true, "time": true, "number": true,
	"list": true, "single": true, "multiple": true, "system_dictionary": true, "image": true,
}

// ListKnowledgeBases 查询知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListKnowledgeBases(ctx context.Context, projectID int64, activeOnly bool) ([]model.KnowledgeBase, error) {
	query := `SELECT knowledge_base_id, project_id, base_code, base_name, COALESCE(description,''), order_num, status, version
		FROM knowledge_bases WHERE project_id=?`
	args := []any{projectID}
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "knowledge_bases", ""); clause != "" {
		query += ` AND ` + clause
		args = append(args, clauseArgs...)
	}
	if activeOnly {
		query += ` AND status='0'`
	}
	query += ` ORDER BY order_num, knowledge_base_id`
	return queryKnowledgeBases(ctx, s.db, query, args...)
}

// ListAvailableKnowledgeBases 查询可用知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListAvailableKnowledgeBases(ctx context.Context, projectID int64, user model.User) ([]model.KnowledgeBase, error) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return s.ListKnowledgeBases(ctx, projectID, true)
	}
	if user.DeptID <= 0 {
		return []model.KnowledgeBase{}, nil
	}
	query := `SELECT kb.knowledge_base_id, kb.project_id, kb.base_code, kb.base_name,
		COALESCE(kb.description,''), kb.order_num, kb.status, kb.version
		FROM knowledge_bases kb
		JOIN department_knowledge_bases dkb
		  ON dkb.project_id=kb.project_id AND dkb.knowledge_base_id=kb.knowledge_base_id
		WHERE kb.project_id=? AND dkb.dept_id=? AND kb.status='0'`
	args := []any{projectID, user.DeptID}
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "knowledge_bases", "kb"); clause != "" {
		query += ` AND ` + clause
		args = append(args, clauseArgs...)
	}
	query += ` ORDER BY kb.order_num, kb.knowledge_base_id`
	return queryKnowledgeBases(ctx, s.db, query, args...)
}

// queryKnowledgeBases 执行查询知识库，并保持调用方约定的输入、输出和错误边界。
func queryKnowledgeBases(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]model.KnowledgeBase, error) {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.KnowledgeBase, 0)
	for rows.Next() {
		var item model.KnowledgeBase
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Code, &item.Name, &item.Description, &item.OrderNum, &item.Status, &item.Version); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// GetKnowledgeBase 读取知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetKnowledgeBase(ctx context.Context, projectID, knowledgeBaseID int64) (model.KnowledgeBase, error) {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return model.KnowledgeBase{}, err
	}
	var item model.KnowledgeBase
	err := s.db.QueryRowContext(ctx, `SELECT knowledge_base_id, project_id, base_code, base_name, COALESCE(description,''), order_num, status, version
		FROM knowledge_bases WHERE project_id=? AND knowledge_base_id=?`, projectID, knowledgeBaseID).
		Scan(&item.ID, &item.ProjectID, &item.Code, &item.Name, &item.Description, &item.OrderNum, &item.Status, &item.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return model.KnowledgeBase{}, ErrNotFound
	}
	return item, err
}

// CreateKnowledgeBase 创建知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateKnowledgeBase(ctx context.Context, projectID, userID int64, input model.KnowledgeBase) (model.KnowledgeBase, error) {
	input.ProjectID = projectID
	if err := normalizeKnowledgeBase(&input); err != nil {
		return model.KnowledgeBase{}, err
	}
	if err := requireEnabledProject(ctx, s.db, projectID); err != nil {
		return model.KnowledgeBase{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO knowledge_bases(
		project_id, base_code, base_name, description, order_num, status, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, projectID, input.Code, input.Name, input.Description, input.OrderNum, input.Status, userID, userID)
	if err != nil {
		return model.KnowledgeBase{}, fmt.Errorf("create knowledge base: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.KnowledgeBase{}, err
	}
	if err := stampPlatformRow(ctx, s.db, "knowledge_bases", id, projectID); err != nil {
		return model.KnowledgeBase{}, err
	}
	return s.GetKnowledgeBase(ctx, projectID, id)
}

// UpdateKnowledgeBase 更新知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateKnowledgeBase(ctx context.Context, projectID, knowledgeBaseID, userID int64, input model.KnowledgeBase) (model.KnowledgeBase, error) {
	input.ProjectID = projectID
	if input.Version <= 0 {
		return model.KnowledgeBase{}, ErrInvalidKnowledgeBase
	}
	if err := normalizeKnowledgeBase(&input); err != nil {
		return model.KnowledgeBase{}, err
	}
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return model.KnowledgeBase{}, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE knowledge_bases SET base_code=?, base_name=?, description=?, order_num=?, status=?,
		version=version+1, updated_by=? WHERE project_id=? AND knowledge_base_id=? AND version=?`, input.Code, input.Name,
		input.Description, input.OrderNum, input.Status, userID, projectID, knowledgeBaseID, input.Version)
	if err != nil {
		return model.KnowledgeBase{}, fmt.Errorf("update knowledge base: %w", err)
	}
	if err := requireKnowledgeBaseMutation(result); err != nil {
		return model.KnowledgeBase{}, err
	}
	return s.GetKnowledgeBase(ctx, projectID, knowledgeBaseID)
}

// DeleteKnowledgeBase 删除知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteKnowledgeBase(ctx context.Context, projectID, knowledgeBaseID int64) error {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM knowledge_bases WHERE project_id=? AND knowledge_base_id=?`, projectID, knowledgeBaseID)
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

// ListKnowledgeBaseNodes 查询知识库节点，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListKnowledgeBaseNodes(ctx context.Context, projectID, knowledgeBaseID int64, activeOnly bool) ([]model.KnowledgeBaseNode, error) {
	return s.listKnowledgeBaseNodes(ctx, projectID, knowledgeBaseID, activeOnly, true)
}

// ListKnowledgeBaseNodeSummaries 查询知识库节点汇总，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListKnowledgeBaseNodeSummaries(ctx context.Context, projectID, knowledgeBaseID int64, activeOnly bool) ([]model.KnowledgeBaseNode, error) {
	return s.listKnowledgeBaseNodes(ctx, projectID, knowledgeBaseID, activeOnly, false)
}

// listKnowledgeBaseNodes 查询知识库节点，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listKnowledgeBaseNodes(ctx context.Context, projectID, knowledgeBaseID int64, activeOnly, includeOptions bool) ([]model.KnowledgeBaseNode, error) {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return nil, err
	}
	query := `SELECT node_id, project_id, knowledge_base_id, parent_id, COALESCE(identifier,''), node_code, node_name,
		COALESCE(business_domain,''), max_length, value_type, COALESCE(dictionary_type,''), order_num, status, version,
		(SELECT COUNT(*) FROM knowledge_base_node_options option_count
		 WHERE option_count.project_id=knowledge_base_nodes.project_id AND option_count.node_id=knowledge_base_nodes.node_id)
		FROM knowledge_base_nodes WHERE project_id=? AND knowledge_base_id=?`
	if activeOnly {
		query += ` AND status='0'`
	}
	query += ` ORDER BY order_num, node_id`
	rows, err := s.db.QueryContext(ctx, query, projectID, knowledgeBaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	nodes := make([]model.KnowledgeBaseNode, 0)
	for rows.Next() {
		var node model.KnowledgeBaseNode
		if err := rows.Scan(&node.ID, &node.ProjectID, &node.KnowledgeBaseID, &node.ParentID, &node.Identifier,
			&node.Code, &node.Name, &node.BusinessDomain, &node.MaxLength, &node.ValueType, &node.DictionaryType,
			&node.OrderNum, &node.Status, &node.Version,
			&node.OptionCount); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !includeOptions || len(nodes) == 0 {
		return nodes, nil
	}
	index := make(map[int64]int, len(nodes))
	for nodeIndex := range nodes {
		index[nodes[nodeIndex].ID] = nodeIndex
	}
	optionQuery := `SELECT option_id, node_id, option_text, option_value, COALESCE(pinyin_code,''),
		COALESCE(wubi_code,''), COALESCE(comment,''), order_num, status
		FROM knowledge_base_node_options WHERE project_id=? AND knowledge_base_id=?`
	if activeOnly {
		optionQuery += ` AND status='0'`
	}
	optionQuery += ` ORDER BY node_id, order_num, option_id`
	optionRows, err := s.db.QueryContext(ctx, optionQuery, projectID, knowledgeBaseID)
	if err != nil {
		return nil, err
	}
	defer optionRows.Close()
	for optionRows.Next() {
		var option model.KnowledgeBaseNodeOption
		var nodeID int64
		if err := optionRows.Scan(&option.ID, &nodeID, &option.Text, &option.Value, &option.PinyinCode,
			&option.WubiCode, &option.Comment, &option.OrderNum, &option.Status); err != nil {
			return nil, err
		}
		if nodeIndex, ok := index[nodeID]; ok {
			nodes[nodeIndex].Options = append(nodes[nodeIndex].Options, option)
		}
	}
	return nodes, optionRows.Err()
}

// GetKnowledgeBaseNode 读取知识库节点，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, nodeID int64) (model.KnowledgeBaseNode, error) {
	nodes, err := s.ListKnowledgeBaseNodeSummaries(ctx, projectID, knowledgeBaseID, false)
	if err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	for _, node := range nodes {
		if node.ID == nodeID {
			options, optionErr := s.ListKnowledgeBaseNodeOptions(ctx, projectID, knowledgeBaseID, nodeID, false, 0)
			if optionErr != nil {
				return model.KnowledgeBaseNode{}, optionErr
			}
			node.Options = options
			return node, nil
		}
	}
	return model.KnowledgeBaseNode{}, ErrNotFound
}

// ListKnowledgeBaseNodeOptions 查询知识库节点选项，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListKnowledgeBaseNodeOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID int64, activeOnly bool, limit int) ([]model.KnowledgeBaseNodeOption, error) {
	return s.searchKnowledgeBaseNodeOptions(ctx, projectID, knowledgeBaseID, nodeID, "", activeOnly, limit)
}

// SearchKnowledgeBaseNodeOptions 检索知识库节点选项，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SearchKnowledgeBaseNodeOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID int64, keyword string, activeOnly bool, limit int) ([]model.KnowledgeBaseNodeOption, error) {
	return s.searchKnowledgeBaseNodeOptions(ctx, projectID, knowledgeBaseID, nodeID, strings.TrimSpace(keyword), activeOnly, limit)
}

// SearchKnowledgeBaseOptions 检索知识库选项，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SearchKnowledgeBaseOptions(ctx context.Context, projectID, knowledgeBaseID int64, keyword string, activeOnly bool, limit int) (map[int64][]model.KnowledgeBaseNodeOption, error) {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return nil, err
	}
	query := `SELECT opt.option_id, opt.node_id, opt.option_text, opt.option_value,
		COALESCE(opt.pinyin_code,''), COALESCE(opt.wubi_code,''), COALESCE(opt.comment,''),
		opt.order_num, opt.status
		FROM knowledge_base_node_options opt
		JOIN knowledge_base_nodes node ON node.project_id=opt.project_id
			AND node.knowledge_base_id=opt.knowledge_base_id AND node.node_id=opt.node_id
		WHERE opt.project_id=? AND opt.knowledge_base_id=?`
	args := []any{projectID, knowledgeBaseID}
	if activeOnly {
		query += ` AND opt.status='0' AND node.status='0'`
	}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		query += ` AND (LOWER(opt.option_text) LIKE LOWER(?) OR LOWER(opt.option_value) LIKE LOWER(?)
			OR LOWER(opt.pinyin_code) LIKE LOWER(?) OR LOWER(opt.wubi_code) LIKE LOWER(?)
			OR LOWER(opt.comment) LIKE LOWER(?))`
		args = append(args, pattern, pattern, pattern, pattern, pattern)
	}
	query += ` ORDER BY node.order_num, node.node_id, opt.order_num, opt.option_id`
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64][]model.KnowledgeBaseNodeOption)
	for rows.Next() {
		var nodeID int64
		var option model.KnowledgeBaseNodeOption
		if err := rows.Scan(&option.ID, &nodeID, &option.Text, &option.Value, &option.PinyinCode,
			&option.WubiCode, &option.Comment, &option.OrderNum, &option.Status); err != nil {
			return nil, err
		}
		result[nodeID] = append(result[nodeID], option)
	}
	return result, rows.Err()
}

// searchKnowledgeBaseNodeOptions 检索知识库节点选项，并保持调用方约定的输入、输出和错误边界。
func (s *Store) searchKnowledgeBaseNodeOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID int64, keyword string, activeOnly bool, limit int) ([]model.KnowledgeBaseNodeOption, error) {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return nil, err
	}
	query := `SELECT option_id, option_text, option_value, COALESCE(pinyin_code,''), COALESCE(wubi_code,''),
		COALESCE(comment,''), order_num, status FROM knowledge_base_node_options
		WHERE project_id=? AND knowledge_base_id=? AND node_id=?`
	args := []any{projectID, knowledgeBaseID, nodeID}
	if activeOnly {
		query += ` AND status='0'`
	}
	if keyword != "" {
		pattern := "%" + keyword + "%"
		query += ` AND (LOWER(option_text) LIKE LOWER(?) OR LOWER(option_value) LIKE LOWER(?)
			OR LOWER(pinyin_code) LIKE LOWER(?) OR LOWER(wubi_code) LIKE LOWER(?) OR LOWER(comment) LIKE LOWER(?))`
		args = append(args, pattern, pattern, pattern, pattern, pattern)
	}
	query += ` ORDER BY order_num, option_id`
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]model.KnowledgeBaseNodeOption, 0)
	for rows.Next() {
		var option model.KnowledgeBaseNodeOption
		if err := rows.Scan(&option.ID, &option.Text, &option.Value, &option.PinyinCode, &option.WubiCode,
			&option.Comment, &option.OrderNum, &option.Status); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

// CreateKnowledgeBaseNode 创建知识库节点，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, userID int64, input model.KnowledgeBaseNodeMutation) (model.KnowledgeBaseNode, error) {
	if err := normalizeKnowledgeBaseNodeMutation(&input); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	defer tx.Rollback()
	if err := ensurePlatformRowVisible(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	if err := validateKnowledgeBaseNodeReferences(ctx, tx, projectID, knowledgeBaseID, 0, input); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO knowledge_base_nodes(
		project_id, knowledge_base_id, parent_id, identifier, node_code, node_name, business_domain, max_length,
		value_type, dictionary_type, order_num, status, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, knowledgeBaseID, input.ParentID,
		storehelper.NullableString(input.Identifier), input.Code, input.Name, storehelper.NullableString(input.BusinessDomain), input.MaxLength,
		input.ValueType, storehelper.NullableString(input.DictionaryType),
		input.OrderNum, input.Status, userID, userID)
	if err != nil {
		return model.KnowledgeBaseNode{}, fmt.Errorf("create knowledge base node: %w", err)
	}
	nodeID, err := result.LastInsertId()
	if err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	if err := stampPlatformRow(ctx, tx, "knowledge_base_nodes", nodeID, projectID); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	if err := replaceKnowledgeBaseNodeOptions(ctx, tx, projectID, knowledgeBaseID, nodeID, input.Options); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	return s.GetKnowledgeBaseNode(ctx, projectID, knowledgeBaseID, nodeID)
}

// UpdateKnowledgeBaseNode 更新知识库节点，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, nodeID, userID int64, input model.KnowledgeBaseNodeMutation) (model.KnowledgeBaseNode, error) {
	if input.Version <= 0 {
		return model.KnowledgeBaseNode{}, ErrInvalidKnowledgeBase
	}
	if err := normalizeKnowledgeBaseNodeMutation(&input); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	defer tx.Rollback()
	if err := ensurePlatformRowVisible(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	var currentVersion int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM knowledge_base_nodes
		WHERE project_id=? AND knowledge_base_id=? AND node_id=? FOR UPDATE`, projectID, knowledgeBaseID, nodeID).Scan(&currentVersion); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.KnowledgeBaseNode{}, ErrNotFound
		}
		return model.KnowledgeBaseNode{}, err
	}
	if currentVersion != input.Version {
		return model.KnowledgeBaseNode{}, ErrConflict
	}
	if err := validateKnowledgeBaseNodeReferences(ctx, tx, projectID, knowledgeBaseID, nodeID, input); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE knowledge_base_nodes SET parent_id=?, identifier=?, node_code=?, node_name=?,
		business_domain=?, max_length=?, value_type=?, dictionary_type=?, order_num=?, status=?, version=version+1, updated_by=?
		WHERE project_id=? AND knowledge_base_id=? AND node_id=? AND version=?`, input.ParentID, storehelper.NullableString(input.Identifier),
		input.Code, input.Name, storehelper.NullableString(input.BusinessDomain), input.MaxLength, input.ValueType,
		storehelper.NullableString(input.DictionaryType), input.OrderNum, input.Status,
		userID, projectID, knowledgeBaseID, nodeID, input.Version)
	if err != nil {
		return model.KnowledgeBaseNode{}, fmt.Errorf("update knowledge base node: %w", err)
	}
	if err := requireKnowledgeBaseMutation(result); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	if input.OptionsProvided {
		if err := replaceKnowledgeBaseNodeOptions(ctx, tx, projectID, knowledgeBaseID, nodeID, input.Options); err != nil {
			return model.KnowledgeBaseNode{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeBaseNode{}, err
	}
	return s.GetKnowledgeBaseNode(ctx, projectID, knowledgeBaseID, nodeID)
}

// DeleteKnowledgeBaseNode 删除知识库节点，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteKnowledgeBaseNode(ctx context.Context, projectID, knowledgeBaseID, nodeID int64) error {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return err
	}
	var childCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM knowledge_base_nodes
		WHERE project_id=? AND knowledge_base_id=? AND parent_id=?`, projectID, knowledgeBaseID, nodeID).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return errors.New("当前节点仍有下级节点，请先调整或删除下级节点")
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM knowledge_base_nodes WHERE project_id=? AND knowledge_base_id=? AND node_id=?`, projectID, knowledgeBaseID, nodeID)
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

// DepartmentKnowledgeBaseIDs 执行部门知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DepartmentKnowledgeBaseIDs(ctx context.Context, projectID, departmentID int64) (map[int64]bool, error) {
	query := `SELECT knowledge_base_id FROM department_knowledge_bases
		WHERE project_id=? AND dept_id=?`
	args := []any{projectID, departmentID}
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "department_knowledge_bases", ""); clause != "" {
		query += ` AND ` + clause
		args = append(args, clauseArgs...)
	}
	query += ` ORDER BY knowledge_base_id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]bool)
	for rows.Next() {
		var knowledgeBaseID int64
		if err := rows.Scan(&knowledgeBaseID); err != nil {
			return nil, err
		}
		result[knowledgeBaseID] = true
	}
	return result, rows.Err()
}

// SetDepartmentKnowledgeBases 设置部门知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SetDepartmentKnowledgeBases(ctx context.Context, projectID, departmentID, userID int64, knowledgeBaseIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM departments WHERE project_id=? AND dept_id=? LIMIT 1`, projectID, departmentID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	knowledgeBaseIDs = normalizedPositiveIDs(knowledgeBaseIDs)
	for _, knowledgeBaseID := range knowledgeBaseIDs {
		if err := requireKnowledgeBase(ctx, tx, projectID, knowledgeBaseID); err != nil {
			return err
		}
		if err := ensurePlatformRowVisible(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
			return err
		}
	}
	// 三期：院区收窄时只清当前院区+通用关联，不误删其他院区授权。
	deleteQuery := `DELETE FROM department_knowledge_bases WHERE project_id=? AND dept_id=?`
	deleteArgs := []any{projectID, departmentID}
	if clause, clauseArgs := platformScopeClause(ctx, tx, "department_knowledge_bases", ""); clause != "" {
		deleteQuery += ` AND ` + clause
		deleteArgs = append(deleteArgs, clauseArgs...)
	}
	if _, err := tx.ExecContext(ctx, deleteQuery, deleteArgs...); err != nil {
		return err
	}
	for _, knowledgeBaseID := range knowledgeBaseIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO department_knowledge_bases(project_id, dept_id, knowledge_base_id, created_by)
			VALUES (?, ?, ?, ?)`, projectID, departmentID, knowledgeBaseID, userID); err != nil {
			return err
		}
		if err := campusctx.Stamp(ctx, tx, "department_knowledge_bases",
			"project_id=? AND dept_id=? AND knowledge_base_id=?", projectID, departmentID, knowledgeBaseID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// KnowledgeBaseAllowed 执行知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) KnowledgeBaseAllowed(ctx context.Context, projectID, knowledgeBaseID int64, user model.User) (bool, error) {
	if err := ensurePlatformRowVisible(ctx, s.db, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true, nil
	}
	if user.DeptID <= 0 {
		return false, nil
	}
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM department_knowledge_bases dkb
		JOIN knowledge_bases kb ON kb.project_id=dkb.project_id AND kb.knowledge_base_id=dkb.knowledge_base_id
		WHERE dkb.project_id=? AND dkb.dept_id=? AND dkb.knowledge_base_id=? AND kb.status='0' LIMIT 1`,
		projectID, user.DeptID, knowledgeBaseID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ListKnowledgeBaseDictionaryTypes 查询知识库字典，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListKnowledgeBaseDictionaryTypes(ctx context.Context) ([]string, error) {
	query := `SELECT dict_type FROM dict_types WHERE status='0'`
	args := []any{}
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "dict_types", ""); clause != "" {
		query += ` AND ` + clause
		args = append(args, clauseArgs...)
	}
	query += ` ORDER BY dict_name, dict_type`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

// normalizeKnowledgeBase 归一化知识库，并保持调用方约定的输入、输出和错误边界。
func normalizeKnowledgeBase(input *model.KnowledgeBase) error {
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Status = normalizeKnowledgeBaseStatus(input.Status)
	if input.ProjectID <= 0 || input.Code == "" || input.Name == "" || len(input.Code) > 100 || len(input.Name) > 150 || len(input.Description) > 500 || input.OrderNum < 0 {
		return ErrInvalidKnowledgeBase
	}
	return nil
}

// normalizeKnowledgeBaseNodeMutation 归一化知识库节点变更，并保持调用方约定的输入、输出和错误边界。
func normalizeKnowledgeBaseNodeMutation(input *model.KnowledgeBaseNodeMutation) error {
	input.Identifier = strings.TrimSpace(input.Identifier)
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.BusinessDomain = strings.TrimSpace(input.BusinessDomain)
	input.ValueType = strings.ToLower(strings.TrimSpace(input.ValueType))
	input.DictionaryType = strings.TrimSpace(input.DictionaryType)
	input.Status = normalizeKnowledgeBaseStatus(input.Status)
	if input.ParentID < 0 || input.Code == "" || input.Name == "" || len(input.Identifier) > 100 || len(input.Code) > 100 || len(input.Name) > 150 ||
		len(input.BusinessDomain) > 100 || input.MaxLength < 0 || input.OrderNum < 0 || !knowledgeBaseValueTypes[input.ValueType] {
		return ErrInvalidKnowledgeBase
	}
	if input.ValueType != "system_dictionary" {
		input.DictionaryType = ""
	} else if input.DictionaryType == "" {
		return ErrInvalidKnowledgeBase
	}
	if input.ValueType != "list" && input.ValueType != "single" && input.ValueType != "multiple" {
		input.Options = nil
		input.OptionsProvided = false
		return nil
	}
	return normalizeKnowledgeBaseOptions(&input.Options)
}

// normalizeKnowledgeBaseOptions 归一化知识库选项，并保持调用方约定的输入、输出和错误边界。
func normalizeKnowledgeBaseOptions(options *[]model.KnowledgeBaseNodeOption) error {
	seen := make(map[string]bool)
	normalized := make([]model.KnowledgeBaseNodeOption, 0, len(*options))
	for _, option := range *options {
		option.Text = strings.TrimSpace(option.Text)
		option.Value = strings.TrimSpace(option.Value)
		option.PinyinCode = strings.TrimSpace(option.PinyinCode)
		option.WubiCode = strings.TrimSpace(option.WubiCode)
		option.Comment = strings.TrimSpace(option.Comment)
		option.Status = normalizeKnowledgeBaseStatus(option.Status)
		if option.Text == "" && option.Value == "" {
			continue
		}
		if option.Text == "" || option.Value == "" || len(option.Text) > 255 || len(option.Value) > 255 ||
			len(option.PinyinCode) > 100 || len(option.WubiCode) > 100 || len(option.Comment) > 500 || option.OrderNum < 0 || seen[option.Value] {
			return ErrInvalidKnowledgeBase
		}
		seen[option.Value] = true
		normalized = append(normalized, option)
	}
	*options = normalized
	return nil
}

// validateKnowledgeBaseNodeReferences 校验知识库节点引用数据，并保持调用方约定的输入、输出和错误边界。
func validateKnowledgeBaseNodeReferences(ctx context.Context, executor sqlExecutor, projectID, knowledgeBaseID, nodeID int64, input model.KnowledgeBaseNodeMutation) error {
	if err := requireKnowledgeBase(ctx, executor, projectID, knowledgeBaseID); err != nil {
		return err
	}
	if input.ValueType == "system_dictionary" {
		if err := ensureDictionaryType(ctx, executor, input.DictionaryType); err != nil {
			return ErrInvalidKnowledgeBase
		}
	}
	current := input.ParentID
	for depth := 0; current > 0 && depth < 64; depth++ {
		if current == nodeID && nodeID > 0 {
			return errors.New("知识库节点不能移动到自身或下级节点")
		}
		var parentID int64
		if err := executor.QueryRowContext(ctx, `SELECT parent_id FROM knowledge_base_nodes
			WHERE project_id=? AND knowledge_base_id=? AND node_id=?`, projectID, knowledgeBaseID, current).Scan(&parentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errors.New("上级知识库节点不存在")
			}
			return err
		}
		current = parentID
	}
	if current > 0 {
		return errors.New("知识库节点层级过深或存在循环")
	}
	return nil
}

// replaceKnowledgeBaseNodeOptions 构建知识库节点选项，并保持调用方约定的输入、输出和错误边界。
func replaceKnowledgeBaseNodeOptions(ctx context.Context, executor sqlExecutor, projectID, knowledgeBaseID, nodeID int64, options []model.KnowledgeBaseNodeOption) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM knowledge_base_node_options WHERE project_id=? AND knowledge_base_id=? AND node_id=?`, projectID, knowledgeBaseID, nodeID); err != nil {
		return err
	}
	const batchSize = 500
	for start := 0; start < len(options); start += batchSize {
		end := min(start+batchSize, len(options))
		query := strings.Builder{}
		query.WriteString(`INSERT INTO knowledge_base_node_options(
			project_id, knowledge_base_id, node_id, option_text, option_value, pinyin_code, wubi_code, comment, order_num, status
		) VALUES `)
		args := make([]any, 0, (end-start)*10)
		for index, option := range options[start:end] {
			if index > 0 {
				query.WriteByte(',')
			}
			query.WriteString("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
			args = append(args, projectID, knowledgeBaseID, nodeID, option.Text, option.Value,
				storehelper.NullableString(option.PinyinCode), storehelper.NullableString(option.WubiCode), storehelper.NullableString(option.Comment), option.OrderNum, option.Status)
		}
		if _, err := executor.ExecContext(ctx, query.String(), args...); err != nil {
			return fmt.Errorf("save knowledge base options: %w", err)
		}
	}
	// 三期：新选项落章当前院区（只填 0）。
	return campusctx.Stamp(ctx, executor, "knowledge_base_node_options",
		"project_id=? AND knowledge_base_id=? AND node_id=?", projectID, knowledgeBaseID, nodeID)
}

// requireEnabledProject 校验项目存在且处于启用状态，未找到时返回统一的记录不存在错误。
func requireEnabledProject(ctx context.Context, executor sqlExecutor, projectID int64) error {
	var exists int
	if err := executor.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 LIMIT 1`, projectID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// requireKnowledgeBase 校验并取得知识库，并保持调用方约定的输入、输出和错误边界。
func requireKnowledgeBase(ctx context.Context, executor sqlExecutor, projectID, knowledgeBaseID int64) error {
	var exists int
	if err := executor.QueryRowContext(ctx, `SELECT 1 FROM knowledge_bases WHERE project_id=? AND knowledge_base_id=? LIMIT 1`, projectID, knowledgeBaseID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// requireKnowledgeBaseMutation 校验并取得知识库变更，并保持调用方约定的输入、输出和错误边界。
func requireKnowledgeBaseMutation(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrConflict
	}
	return nil
}

// normalizeKnowledgeBaseStatus 归一化知识库状态，并保持调用方约定的输入、输出和错误边界。
func normalizeKnowledgeBaseStatus(value string) string {
	if strings.TrimSpace(value) == "1" {
		return "1"
	}
	return "0"
}

// normalizedPositiveIDs 过滤非正数标识、去重并升序排列，保证后续关联写入顺序稳定。
func normalizedPositiveIDs(values []int64) []int64 {
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value > 0 && !slices.Contains(result, value) {
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}
