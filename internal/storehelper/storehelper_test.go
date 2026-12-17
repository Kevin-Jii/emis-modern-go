package storehelper

import (
	"database/sql"
	"errors"
	"testing"

	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
)

func TestScopeExactClauses(t *testing.T) {
	user := model.User{ID: 9, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		3: {{Scope: "SELF"}, {Scope: "DEPARTMENT", DepartmentIDs: []int64{1, 2}}},
	}}
	clause, args := RegistrationScope(user, 3, "r")
	if clause != "(r.owner_user_id=? OR r.department_id IN (?,?))" || len(args) != 3 {
		t.Fatalf("RegistrationScope = %q %v", clause, args)
	}
	clause, _ = PatientScope(user, 3)
	if clause != "(owner_user_id = ? OR department_id IN (?,?))" {
		t.Fatalf("PatientScope = %q", clause)
	}
	if clause, _ := RegistrationScope(model.User{}, 3, ""); clause != "1=0" {
		t.Fatalf("empty RegistrationScope = %q", clause)
	}
	if clause, _ := PatientScope(model.User{}, 3); clause != "1 = 0" {
		t.Fatalf("empty PatientScope = %q", clause)
	}
}

type fakeResult struct{ affected int64 }

func (r fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeResult) RowsAffected() (int64, error) { return r.affected, nil }

var _ sql.Result = fakeResult{}

func TestExpectAffected(t *testing.T) {
	if err := ExpectAffected(fakeResult{affected: 1}); err != nil {
		t.Fatal(err)
	}
	if err := ExpectAffected(fakeResult{}); !errors.Is(err, domainerr.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestSplitJoinCodes(t *testing.T) {
	if got := JoinCodes([]string{" a ", "", "b"}); got != "a,b" {
		t.Fatalf("JoinCodes = %q", got)
	}
	if got := SplitCodes("a, b,,c"); len(got) != 3 {
		t.Fatalf("SplitCodes = %v", got)
	}
}
