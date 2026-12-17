// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：emergency_homepage_test.go
// 功能说明：验证急诊首页的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationstore

import (
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/model"
)

// TestEmergencyPatientRangeKeepsProjectAndDepartmentScope 验证急诊患者部门数据范围的预期行为、异常边界和回归约束。
func TestEmergencyPatientRangeKeepsProjectAndDepartmentScope(t *testing.T) {
	start := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 1)
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{21, 22}}},
	}}

	where, args, err := emergencyPatientRange(user, 12, start, end)
	if err != nil {
		t.Fatal(err)
	}
	for _, clause := range []string{"project_id = ?", "emg_dat >= ?", "emg_dat < ?", "department_id IN (?,?)"} {
		if !strings.Contains(where, clause) {
			t.Fatalf("emergency range lost %q: %s", clause, where)
		}
	}
	if len(args) != 5 || args[0] != int64(12) || args[1] != "2026-07-01" || args[2] != "2026-07-02" || args[3] != int64(21) || args[4] != int64(22) {
		t.Fatalf("unexpected emergency range arguments: %#v", args)
	}
}

// TestEmergencyPatientRangeRejectsInvalidBoundary 验证急诊患者的预期行为、异常边界和回归约束。
func TestEmergencyPatientRangeRejectsInvalidBoundary(t *testing.T) {
	start := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.Local)
	if _, _, err := emergencyPatientRange(model.User{}, 12, start, start); err == nil {
		t.Fatal("equal emergency date boundaries must be rejected")
	}
	if _, _, err := emergencyPatientRange(model.User{}, 0, start, start.AddDate(0, 0, 1)); err == nil {
		t.Fatal("missing project must be rejected")
	}
}
