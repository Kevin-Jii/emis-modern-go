package campusctx

import (
	"context"
	"testing"
)

func TestClauseForIncludesUnassigned(t *testing.T) {
	clause, args := clauseFor(7, true, "r")
	if clause != "r.campus_id IN (0, ?)" || len(args) != 1 || args[0] != int64(7) {
		t.Fatalf("clause=%q args=%v", clause, args)
	}
	clause, args = clauseFor(7, true, "")
	if clause != "campus_id IN (0, ?)" || len(args) != 1 {
		t.Fatalf("clause=%q args=%v", clause, args)
	}
	if clause, _ := clauseFor(7, false, ""); clause != "" {
		t.Fatalf("non-narrowing clause=%q, want empty", clause)
	}
	if clause, _ := clauseFor(0, true, ""); clause != "" {
		t.Fatalf("zero campus clause=%q, want empty", clause)
	}
}

func TestFilterWithoutUserIgnoresSummaryDeclaration(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{CampusID: 3, Declared: true, SummaryRequested: true})
	campusID, narrowing := FilterWithoutUser(ctx)
	if campusID != 3 || !narrowing {
		t.Fatalf("FilterWithoutUser=(%d,%v), want (3,true): summary declaration alone must not widen", campusID, narrowing)
	}
	if campusID, narrowing := FilterWithoutUser(context.Background()); campusID != 0 || narrowing {
		t.Fatalf("FilterWithoutUser(empty)=(%d,%v), want (0,false)", campusID, narrowing)
	}
}

func TestColumnExistsRejectsUnsafeTableAndNilQueryer(t *testing.T) {
	ctx := context.Background()
	if ColumnExists(ctx, nil, "patients") {
		t.Fatal("nil queryer must degrade to false")
	}
	if ColumnExists(ctx, nil, "patients; DROP TABLE patients") {
		t.Fatal("unsafe table name must degrade to false")
	}
}
