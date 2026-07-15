// Package userdirectory provides project-scoped staff reference data.
package userdirectory

import (
	"context"
	"errors"
	"strings"
)

var (
	// ErrInvalidQuery indicates an invalid project, search text, or employee number.
	ErrInvalidQuery = errors.New("人员目录查询参数无效")
)

// User is a non-sensitive staff summary exposed to business selectors.
type User struct {
	UserID         int64  `json:"userId"`
	EmployeeNo     string `json:"employeeNo"`
	UserName       string `json:"userName"`
	RealName       string `json:"realName"`
	DepartmentID   int64  `json:"departmentId"`
	DepartmentName string `json:"departmentName"`
}

// Repository is the project-scoped persistence contract used by Service.
type Repository interface {
	ListProjectUsers(ctx context.Context, projectID int64, searchText string, limit int) ([]User, error)
	ListProjectUserRoles(ctx context.Context, projectID int64, employeeNo string) ([]string, error)
}

// Service validates user-directory requests and delegates reads to MySQL. It
// performs no writes, external calls, transactions, or audit mutations.
type Service struct {
	repository Repository
}

// NewService creates a user-directory service using the supplied repository.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// Search returns at most 50 active project members matching account, employee
// number, or real name. An empty search lists the first active members.
func (s *Service) Search(ctx context.Context, projectID int64, rawSearchText string) ([]User, error) {
	searchText := strings.TrimSpace(rawSearchText)
	if projectID <= 0 || len([]rune(searchText)) > 100 || s == nil || s.repository == nil {
		return nil, ErrInvalidQuery
	}
	return s.repository.ListProjectUsers(ctx, projectID, searchText, 50)
}

// Roles returns active role keys for a project member identified by employee
// number. Role and user time policies are enforced by the repository query.
func (s *Service) Roles(ctx context.Context, projectID int64, rawEmployeeNo string) ([]string, error) {
	employeeNo := strings.TrimSpace(rawEmployeeNo)
	if projectID <= 0 || employeeNo == "" || len([]rune(employeeNo)) > 64 || s == nil || s.repository == nil {
		return nil, ErrInvalidQuery
	}
	return s.repository.ListProjectUserRoles(ctx, projectID, employeeNo)
}
