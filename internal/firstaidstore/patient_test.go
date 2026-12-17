package firstaidstore

import (
	"fmt"
	"testing"

	"emis-unified-go/internal/model"
)

func TestAppendFirstAidPatientScope(t *testing.T) {
	user := model.User{ID: 8, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{31, 32}}},
	}}
	where := []string{"p.project_id=?"}
	args := []any{int64(12)}
	appendFirstAidPatientScope(&where, &args, user, 12, "e")
	if fmt.Sprint(where) != "[p.project_id=? (e.owner_user_id=? OR e.department_id IN (?,?))]" {
		t.Fatalf("unexpected scope clauses: %v", where)
	}
	if fmt.Sprint(args) != "[12 8 31 32]" {
		t.Fatalf("unexpected scope args: %v", args)
	}
}

func TestAppendFirstAidPatientScopeDeniesMissingGrant(t *testing.T) {
	where := []string{"p.project_id=?"}
	args := []any{int64(12)}
	appendFirstAidPatientScope(&where, &args, model.User{}, 12, "e")
	if where[len(where)-1] != "1=0" {
		t.Fatalf("missing data scope must be denied: %v", where)
	}
}
