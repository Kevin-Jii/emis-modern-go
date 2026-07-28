// Package userdirectory（用户目录）提供项目人员检索和人员角色查询能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package userdirectory

import (
	"context"
	"errors"
	"strings"
)

var (
	// ErrInvalidQuery 定义相关查询使用的固定值或共享状态。
	ErrInvalidQuery = errors.New("人员目录查询参数无效")
)

// User 定义用户使用的数据结构。
type User struct {
	UserID         int64  `json:"userId"`
	EmployeeNo     string `json:"employeeNo"`
	UserName       string `json:"userName"`
	RealName       string `json:"realName"`
	DepartmentID   int64  `json:"departmentId"`
	DepartmentName string `json:"departmentName"`
}

// Repository 定义相关使用的接口契约。
type Repository interface {
	ListProjectUsers(ctx context.Context, projectID int64, searchText string, limit int) ([]User, error)
	ListProjectUserRoles(ctx context.Context, projectID int64, employeeNo string) ([]string, error)
}

// Service 定义服务使用的数据结构。
type Service struct {
	repository Repository
}

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// Search 校验项目和检索词长度后，最多返回 50 名匹配的项目人员。
func (s *Service) Search(ctx context.Context, projectID int64, rawSearchText string) ([]User, error) {
	searchText := strings.TrimSpace(rawSearchText)
	if projectID <= 0 || len([]rune(searchText)) > 100 || s == nil || s.repository == nil {
		return nil, ErrInvalidQuery
	}
	return s.repository.ListProjectUsers(ctx, projectID, searchText, 50)
}

// Roles 执行角色，并保持调用方约定的输入、输出和错误边界。
func (s *Service) Roles(ctx context.Context, projectID int64, rawEmployeeNo string) ([]string, error) {
	employeeNo := strings.TrimSpace(rawEmployeeNo)
	if projectID <= 0 || employeeNo == "" || len([]rune(employeeNo)) > 64 || s == nil || s.repository == nil {
		return nil, ErrInvalidQuery
	}
	return s.repository.ListProjectUserRoles(ctx, projectID, employeeNo)
}
