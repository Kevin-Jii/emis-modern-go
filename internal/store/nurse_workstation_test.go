package store

import (
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/model"
)

func TestNurseExecutionFieldsPreserveVerifiedOrderContract(t *testing.T) {
	executedAt := time.Date(2026, 7, 17, 8, 30, 0, 0, time.Local)
	fields := nurseExecutionFields(map[string]any{
		"orderNo": "YZ-12", "orderName": "静脉输液", "drugQuan": float64(1),
		"zxdw": "袋", "unknownClinicalField": "must not leak",
	}, model.User{EmployeeNo: "N001", RealName: "测试护士"}, executedAt)
	if fields["orderNo"] != "YZ-12" || fields["performanceOperCode"] != "N001" || fields["performanceOperName"] != "测试护士" {
		t.Fatalf("execution fields lost order or operator data: %#v", fields)
	}
	if fields["performanceTime"] != "2026-07-17 08:30:00" {
		t.Fatalf("unexpected execution time: %#v", fields["performanceTime"])
	}
	if _, exists := fields["unknownClinicalField"]; exists {
		t.Fatal("execution record must copy only its verified legacy field whitelist")
	}
}

func TestNurseRecordWhereCombinesProjectResourceAndDataScope(t *testing.T) {
	user := model.User{ID: 7, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}}},
	}}
	where, args := nurseRecordWhere(12, user, model.NurseRecordQuery{
		Resource: model.NurseResourceCharges, Condition: "张", PageNum: 1, PageSize: 20,
	})
	joined := strings.Join(where, " AND ")
	for _, required := range []string{"r.project_id=?", "r.record_type=?", "r.owner_user_id=?", "r.department_id IN (?,?)"} {
		if !strings.Contains(joined, required) {
			t.Fatalf("missing scoped clause %q in %s", required, joined)
		}
	}
	if len(args) < 8 || args[0] != int64(12) || args[1] != model.NurseResourceCharges {
		t.Fatalf("project/resource arguments were not first: %#v", args)
	}
}
