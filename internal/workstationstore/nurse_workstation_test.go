// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：nurse_workstation_test.go
// 功能说明：验证护士工作站的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationstore

import (
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/model"
)

// TestNurseExecutionFieldsPreserveVerifiedOrderContract 验证护士字段医嘱契约的预期行为、异常边界和回归约束。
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

// TestNurseRecordWhereCombinesProjectResourceAndDataScope 验证护士记录筛选条件资源数据范围的预期行为、异常边界和回归约束。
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
