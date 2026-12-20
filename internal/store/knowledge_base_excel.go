// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：knowledge_base_excel.go
// 功能说明：负责知识库表格相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
)

// ImportKnowledgeBasePackage 执行导入知识库，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ImportKnowledgeBasePackage(ctx context.Context, projectID, knowledgeBaseID, userID int64, input model.KnowledgeBaseImportPackage) (model.KnowledgeBaseImportResult, error) {
	input.Library.ProjectID = projectID
	if err := normalizeKnowledgeBase(&input.Library); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	for index := range input.Nodes {
		input.Nodes[index].Node.ParentID = 0
		input.Nodes[index].Node.OptionsProvided = true
		if err := normalizeKnowledgeBaseNodeMutation(&input.Nodes[index].Node); err != nil {
			return model.KnowledgeBaseImportResult{}, fmt.Errorf("node %s: %w", input.Nodes[index].Node.Code, err)
		}
	}
	if err := validateKnowledgeBaseImportGraph(input.Nodes); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	defer tx.Rollback()
	if err := requireEnabledProject(ctx, tx, projectID); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	if knowledgeBaseID <= 0 {
		baseCode, codeErr := uniqueKnowledgeBaseImportCode(ctx, tx, projectID, input.Library.Code)
		if codeErr != nil {
			return model.KnowledgeBaseImportResult{}, codeErr
		}
		input.Library.Code = baseCode
		result, insertErr := tx.ExecContext(ctx, `INSERT INTO knowledge_bases(
			project_id, base_code, base_name, description, order_num, status, created_by, updated_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, projectID, input.Library.Code, input.Library.Name, input.Library.Description,
			input.Library.OrderNum, input.Library.Status, userID, userID)
		if insertErr != nil {
			return model.KnowledgeBaseImportResult{}, fmt.Errorf("create imported knowledge base: %w", insertErr)
		}
		knowledgeBaseID, err = result.LastInsertId()
		if err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
		if err := stampPlatformRow(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID); err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
	} else {
		if err := ensurePlatformRowVisible(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
		result, updateErr := tx.ExecContext(ctx, `UPDATE knowledge_bases SET base_code=?, base_name=?, description=?, order_num=?, status=?,
			version=version+1, updated_by=? WHERE project_id=? AND knowledge_base_id=?`, input.Library.Code, input.Library.Name,
			input.Library.Description, input.Library.OrderNum, input.Library.Status, userID, projectID, knowledgeBaseID)
		if updateErr != nil {
			return model.KnowledgeBaseImportResult{}, fmt.Errorf("update imported knowledge base: %w", updateErr)
		}
		rows, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return model.KnowledgeBaseImportResult{}, rowsErr
		}
		if rows == 0 {
			return model.KnowledgeBaseImportResult{}, ErrNotFound
		}
		if _, deleteErr := tx.ExecContext(ctx, `DELETE FROM knowledge_base_nodes WHERE project_id=? AND knowledge_base_id=?`, projectID, knowledgeBaseID); deleteErr != nil {
			return model.KnowledgeBaseImportResult{}, deleteErr
		}
	}

	result := model.KnowledgeBaseImportResult{KnowledgeBaseID: knowledgeBaseID, NodeCount: len(input.Nodes)}
	nodeIDs := make(map[string]int64, len(input.Nodes))
	pending := append([]model.KnowledgeBaseImportNode(nil), input.Nodes...)
	for len(pending) > 0 {
		progress := false
		next := pending[:0]
		for _, imported := range pending {
			parentID := int64(0)
			if imported.ParentCode != "" {
				var exists bool
				parentID, exists = nodeIDs[imported.ParentCode]
				if !exists {
					next = append(next, imported)
					continue
				}
			}
			imported.Node.ParentID = parentID
			if err := validateKnowledgeBaseNodeReferences(ctx, tx, projectID, knowledgeBaseID, 0, imported.Node); err != nil {
				return model.KnowledgeBaseImportResult{}, err
			}
			inserted, insertErr := tx.ExecContext(ctx, `INSERT INTO knowledge_base_nodes(
				project_id, knowledge_base_id, parent_id, identifier, node_code, node_name, business_domain, max_length,
				value_type, dictionary_type, order_num, status, created_by, updated_by
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, knowledgeBaseID, parentID,
				storehelper.NullableString(imported.Node.Identifier), imported.Node.Code, imported.Node.Name,
				storehelper.NullableString(imported.Node.BusinessDomain), imported.Node.MaxLength, imported.Node.ValueType,
				storehelper.NullableString(imported.Node.DictionaryType), imported.Node.OrderNum, imported.Node.Status, userID, userID)
			if insertErr != nil {
				return model.KnowledgeBaseImportResult{}, fmt.Errorf("create imported node %s: %w", imported.Node.Code, insertErr)
			}
			nodeID, idErr := inserted.LastInsertId()
			if idErr != nil {
				return model.KnowledgeBaseImportResult{}, idErr
			}
			if err := stampPlatformRow(ctx, tx, "knowledge_base_nodes", nodeID, projectID); err != nil {
				return model.KnowledgeBaseImportResult{}, err
			}
			nodeIDs[imported.Node.Code] = nodeID
			result.OptionCount += len(imported.Node.Options)
			if err := replaceKnowledgeBaseNodeOptions(ctx, tx, projectID, knowledgeBaseID, nodeID, imported.Node.Options); err != nil {
				return model.KnowledgeBaseImportResult{}, err
			}
			progress = true
		}
		if !progress {
			return model.KnowledgeBaseImportResult{}, ErrInvalidKnowledgeBase
		}
		pending = next
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	return result, nil
}

// ImportKnowledgeBaseOptions 构建导入知识库选项，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ImportKnowledgeBaseOptions(ctx context.Context, projectID, knowledgeBaseID, nodeID, userID int64, nodeName, suggestedCode string, options []model.KnowledgeBaseNodeOption) (model.KnowledgeBaseImportResult, error) {
	if err := normalizeKnowledgeBaseOptions(&options); err != nil || len(options) == 0 {
		return model.KnowledgeBaseImportResult{}, ErrInvalidKnowledgeBase
	}
	nodeName = strings.TrimSpace(nodeName)
	if nodeName == "" {
		nodeName = "Excel 选项"
	}
	suggestedCode = strings.TrimSpace(suggestedCode)
	if suggestedCode == "" {
		suggestedCode = "excel_options"
	}
	if len(suggestedCode) > 90 {
		suggestedCode = suggestedCode[:90]
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	defer tx.Rollback()
	if err := requireEnabledProject(ctx, tx, projectID); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	if knowledgeBaseID <= 0 {
		baseCode, codeErr := uniqueKnowledgeBaseImportCode(ctx, tx, projectID, suggestedCode)
		if codeErr != nil {
			return model.KnowledgeBaseImportResult{}, codeErr
		}
		created, createErr := tx.ExecContext(ctx, `INSERT INTO knowledge_bases(
			project_id, base_code, base_name, description, order_num, status, created_by, updated_by
		) VALUES (?, ?, ?, ?, 0, '0', ?, ?)`, projectID, baseCode, nodeName, "由 Excel 导入", userID, userID)
		if createErr != nil {
			return model.KnowledgeBaseImportResult{}, createErr
		}
		knowledgeBaseID, err = created.LastInsertId()
		if err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
		if err := stampPlatformRow(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID); err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
	} else if err := requireKnowledgeBase(ctx, tx, projectID, knowledgeBaseID); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	} else if err := ensurePlatformRowVisible(ctx, tx, "knowledge_bases", knowledgeBaseID, projectID, true); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	if nodeID <= 0 {
		nodeCode, codeErr := uniqueKnowledgeBaseNodeImportCode(ctx, tx, projectID, knowledgeBaseID, suggestedCode)
		if codeErr != nil {
			return model.KnowledgeBaseImportResult{}, codeErr
		}
		created, createErr := tx.ExecContext(ctx, `INSERT INTO knowledge_base_nodes(
			project_id, knowledge_base_id, parent_id, identifier, node_code, node_name, business_domain, max_length,
			value_type, dictionary_type, order_num, status, created_by, updated_by
		) VALUES (?, ?, 0, NULL, ?, ?, NULL, 0, 'list', NULL, 0, '0', ?, ?)`, projectID, knowledgeBaseID, nodeCode, nodeName, userID, userID)
		if createErr != nil {
			return model.KnowledgeBaseImportResult{}, createErr
		}
		nodeID, err = created.LastInsertId()
		if err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
		if err := stampPlatformRow(ctx, tx, "knowledge_base_nodes", nodeID, projectID); err != nil {
			return model.KnowledgeBaseImportResult{}, err
		}
	} else {
		var valueType string
		if err := tx.QueryRowContext(ctx, `SELECT value_type FROM knowledge_base_nodes
			WHERE project_id=? AND knowledge_base_id=? AND node_id=? FOR UPDATE`, projectID, knowledgeBaseID, nodeID).Scan(&valueType); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return model.KnowledgeBaseImportResult{}, ErrNotFound
			}
			return model.KnowledgeBaseImportResult{}, err
		}
		if valueType != "list" && valueType != "single" && valueType != "multiple" {
			return model.KnowledgeBaseImportResult{}, ErrInvalidKnowledgeBase
		}
	}
	if err := replaceKnowledgeBaseNodeOptions(ctx, tx, projectID, knowledgeBaseID, nodeID, options); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE knowledge_base_nodes SET version=version+1, updated_by=?
		WHERE project_id=? AND knowledge_base_id=? AND node_id=?`, userID, projectID, knowledgeBaseID, nodeID); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeBaseImportResult{}, err
	}
	return model.KnowledgeBaseImportResult{KnowledgeBaseID: knowledgeBaseID, NodeID: nodeID, NodeCount: 1, OptionCount: len(options)}, nil
}

// validateKnowledgeBaseImportGraph 校验知识库导入，并保持调用方约定的输入、输出和错误边界。
func validateKnowledgeBaseImportGraph(nodes []model.KnowledgeBaseImportNode) error {
	parents := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if _, exists := parents[node.Node.Code]; exists {
			return ErrInvalidKnowledgeBase
		}
		parents[node.Node.Code] = node.ParentCode
	}
	for code := range parents {
		seen := make(map[string]bool)
		current := code
		for current != "" {
			if seen[current] {
				return errors.New("知识库节点存在循环引用")
			}
			seen[current] = true
			parent, exists := parents[current]
			if !exists {
				return ErrInvalidKnowledgeBase
			}
			current = parent
		}
	}
	return nil
}

// uniqueKnowledgeBaseImportCode 生成知识库导入编码，并保持调用方约定的输入、输出和错误边界。
func uniqueKnowledgeBaseImportCode(ctx context.Context, tx *sql.Tx, projectID int64, suggested string) (string, error) {
	return uniqueKnowledgeBaseCode(ctx, tx, `SELECT COUNT(*) FROM knowledge_bases WHERE project_id=? AND base_code=?`, []any{projectID}, suggested)
}

// uniqueKnowledgeBaseNodeImportCode 生成知识库节点导入编码，并保持调用方约定的输入、输出和错误边界。
func uniqueKnowledgeBaseNodeImportCode(ctx context.Context, tx *sql.Tx, projectID, knowledgeBaseID int64, suggested string) (string, error) {
	return uniqueKnowledgeBaseCode(ctx, tx, `SELECT COUNT(*) FROM knowledge_base_nodes WHERE project_id=? AND knowledge_base_id=? AND node_code=?`, []any{projectID, knowledgeBaseID}, suggested)
}

// uniqueKnowledgeBaseCode 生成知识库编码，并保持调用方约定的输入、输出和错误边界。
func uniqueKnowledgeBaseCode(ctx context.Context, tx *sql.Tx, query string, prefixArgs []any, suggested string) (string, error) {
	for suffix := 1; suffix <= 999; suffix++ {
		candidate := suggested
		if suffix > 1 {
			candidate = fmt.Sprintf("%s_%d", suggested, suffix)
		}
		if len(candidate) > 100 {
			candidate = candidate[:100]
		}
		args := append(append([]any(nil), prefixArgs...), candidate)
		var count int
		if err := tx.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", errors.New("无法生成唯一知识库编码")
}
