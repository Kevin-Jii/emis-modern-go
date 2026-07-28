// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：nursing_management_test.go
// 功能说明：验证护理管理的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import "testing"

// TestNursingManagementPermissionsRemainIndependentFromNurseWorkstation 验证护理管理权限护士工作站的预期行为、异常边界和回归约束。
func TestNursingManagementPermissionsRemainIndependentFromNurseWorkstation(t *testing.T) {
	modules := []string{
		NursingConditionPermissionModule,
		NursingHandoverPermissionModule,
		NursingDrugRegistrationPermissionModule,
		NursingSheetAssessmentPermissionModule,
		NursingSystemAssessmentPermissionModule,
		NursingExternalLinkPermissionModule,
	}
	seen := make(map[string]bool, len(modules))
	for _, module := range modules {
		if module == "" || module == NurseWorkstationModuleCode {
			t.Fatalf("nursing management permission must be non-empty and independent: %q", module)
		}
		if seen[module] {
			t.Fatalf("duplicate nursing management permission module: %s", module)
		}
		seen[module] = true
	}
}

// TestNursingExternalUnavailableNamesMissingDependency 验证护理外部系统不可用状态的预期行为、异常边界和回归约束。
func TestNursingExternalUnavailableNamesMissingDependency(t *testing.T) {
	status := NursingExternalUnavailable(12)
	if status.ProjectID != 12 || status.Status != "UNAVAILABLE" {
		t.Fatalf("unexpected external dependency status: %+v", status)
	}
	if status.ErrorCode != "EXTERNAL_DEPENDENCY_UNAVAILABLE" || status.Dependency == "" || status.Message == "" {
		t.Fatalf("external dependency failure must be explicit: %+v", status)
	}
}
