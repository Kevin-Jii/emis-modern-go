// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"crypto/rand"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
)

// ListProjects 查询项目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjects(ctx context.Context) ([]model.Project, error) {
	return storehelper.QueryRows(ctx, s.db, `SELECT project_id, code, name, COALESCE(description,''), COALESCE(base_url,''), enabled, system_id FROM projects ORDER BY project_id`, scanProject)
}

// ListBoundProjects 查询项目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListBoundProjects(ctx context.Context) ([]model.Project, error) {
	return storehelper.QueryRows(ctx, s.db, `SELECT DISTINCT p.project_id, p.code, p.name, COALESCE(p.description,''), COALESCE(p.base_url,''), p.enabled, p.system_id FROM projects p JOIN campus_projects cp ON cp.project_id=p.project_id JOIN campuses c ON c.campus_id=cp.campus_id WHERE c.enabled=1 ORDER BY p.project_id`, scanProject)
}

// BoundProjectByID 执行标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) BoundProjectByID(ctx context.Context, projectID int64) (model.Project, error) {
	var project model.Project
	var enabled int
	err := s.db.QueryRowContext(ctx, `SELECT p.project_id, p.code, p.name, COALESCE(p.description,''), COALESCE(p.base_url,''), p.enabled, p.system_id FROM projects p WHERE p.project_id=? AND p.enabled=1 AND EXISTS (SELECT 1 FROM campus_projects cp JOIN campuses c ON c.campus_id=cp.campus_id WHERE cp.project_id=p.project_id AND c.enabled=1)`, projectID).Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID)
	project.Enabled = enabled == 1
	return project, err
}

// CreateProject 生成服务端控制的项目编码和系统标识，写入项目后返回数据库分配的主键。
func (s *Store) CreateProject(ctx context.Context, project model.Project) (model.Project, error) {
	code, systemID, err := generateProjectIdentifiers()
	if err != nil {
		return model.Project{}, err
	}
	project.Code = code
	project.SystemID = systemID
	result, err := s.db.ExecContext(ctx, `INSERT INTO projects(code, name, description, base_url, system_id, enabled) VALUES (?, ?, ?, ?, ?, ?)`, project.Code, project.Name, project.Description, project.BaseURL, project.SystemID, boolInt(project.Enabled))
	if err != nil {
		return model.Project{}, err
	}
	project.ID, err = result.LastInsertId()
	return project, err
}

// UpdateProject 仅更新项目可编辑字段，保留服务端生成的编码和系统标识不变。
func (s *Store) UpdateProject(ctx context.Context, project model.Project) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET name=?, description=?, base_url=?, enabled=? WHERE project_id=?`, project.Name, project.Description, project.BaseURL, boolInt(project.Enabled), project.ID)
	return err
}

// generateProjectIdentifiers 使用 128 位安全随机数同时生成短项目编码和完整系统标识，保证两者可关联且碰撞概率足够低。
func generateProjectIdentifiers() (string, string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", "", err
	}
	encoded := strings.ToUpper(hex.EncodeToString(value))
	return "PRJ-" + encoded[:16], "SYS-" + encoded, nil
}

// generateCampusCode 使用安全随机数生成固定八位院区编码，不足位数以前导零补齐。
func generateCampusCode() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%08d", value.Int64()), nil
}

// DeleteProject 在同一事务中先清理院区绑定再删除项目，任一步失败均回滚。
func (s *Store) DeleteProject(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM campus_projects WHERE project_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE project_id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ProjectBySystemID 执行系统标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ProjectBySystemID(ctx context.Context, systemID string) (model.Project, error) {
	var project model.Project
	var enabled int
	err := s.db.QueryRowContext(ctx, `SELECT project_id, code, name, COALESCE(description,''), COALESCE(base_url,''), enabled, system_id FROM projects WHERE system_id=? AND enabled=1`, systemID).Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID)
	project.Enabled = enabled == 1
	return project, err
}
