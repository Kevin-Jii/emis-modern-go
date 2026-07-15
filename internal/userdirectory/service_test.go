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

func (r *repositoryStub) ListProjectUsers(_ context.Context, projectID int64, searchText string, _ int) ([]User, error) {
	r.projectID = projectID
	r.searchText = searchText
	return r.searchUsers, nil
}

func (r *repositoryStub) ListProjectUserRoles(_ context.Context, projectID int64, employeeNo string) ([]string, error) {
	r.projectID = projectID
	r.employeeNo = employeeNo
	return r.roles, nil
}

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

func TestRolesRequiresEmployeeNumber(t *testing.T) {
	if _, err := NewService(&repositoryStub{}).Roles(context.Background(), 12, ""); err == nil {
		t.Fatal("employee number is required for a role lookup")
	}
}
