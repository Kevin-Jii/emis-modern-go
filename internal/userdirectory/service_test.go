// Package userdirectory（用户目录）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：service_test.go
// 功能说明：验证服务的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package userdirectory

import (
	"context"
	"testing"
)

type repositoryStub struct {
	projectID   int64
	searchText  string
	employeeNo  string
	searchUsers []User
	roles       []string
}

// ListProjectUsers 查询用户，并保持调用方约定的输入、输出和错误边界。
func (r *repositoryStub) ListProjectUsers(_ context.Context, projectID int64, searchText string, _ int) ([]User, error) {
	r.projectID = projectID
	r.searchText = searchText
	return r.searchUsers, nil
}

// ListProjectUserRoles 查询用户角色，并保持调用方约定的输入、输出和错误边界。
func (r *repositoryStub) ListProjectUserRoles(_ context.Context, projectID int64, employeeNo string) ([]string, error) {
	r.projectID = projectID
	r.employeeNo = employeeNo
	return r.roles, nil
}

// TestSearchKeepsProjectScope 验证检索数据范围的预期行为、异常边界和回归约束。
func TestSearchKeepsProjectScope(t *testing.T) {
	repository := &repositoryStub{searchUsers: []User{{EmployeeNo: "D001", RealName: "张医生"}}}
	users, err := NewService(repository).Search(context.Background(), 12, " 张医生 ")
	if err != nil {
		t.Fatal(err)
	}
	if repository.projectID != 12 || repository.searchText != "张医生" || len(users) != 1 {
		t.Fatalf("unexpected project directory query: %#v", repository)
	}
}

// TestRolesRequiresEmployeeNumber 验证角色员工的预期行为、异常边界和回归约束。
func TestRolesRequiresEmployeeNumber(t *testing.T) {
	if _, err := NewService(&repositoryStub{}).Roles(context.Background(), 12, ""); err == nil {
		t.Fatal("employee number is required for a role lookup")
	}
}
