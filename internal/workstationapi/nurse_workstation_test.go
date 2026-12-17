// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：nurse_workstation_test.go
// 功能说明：验证护士工作站的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestNurseWorkstationPermissionUsesAnyPageQueryBitWithinProject 验证护士工作站权限页面查询的预期行为、异常边界和回归约束。
func TestNurseWorkstationPermissionUsesAnyPageQueryBitWithinProject(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "NURSE_EXPENSE_INQUIRY", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireNurseWorkstationQueryPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("any nurse workstation page query permission should expose the status boundary")
	}
	if server.requireNurseWorkstationQueryPermission(httptest.NewRecorder(), user, 13) {
		t.Fatal("nurse workstation permission must not cross project boundaries")
	}
	denied := httptest.NewRecorder()
	if server.requireNurseWorkstationQueryPermission(denied, model.User{}, 12) || denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden for missing nurse workstation permission, got %d", denied.Code)
	}
}

// TestNurseWorkstationReadyAdvertisesVerifiedResources 验证护士工作站资源的预期行为、异常边界和回归约束。
func TestNurseWorkstationReadyAdvertisesVerifiedResources(t *testing.T) {
	availability := model.NurseWorkstationReady(12)
	if availability.Availability != "READY" || availability.LegacyPageCount != 18 || availability.DirectAPIContractCount != 10 {
		t.Fatalf("unexpected nurse workstation capability: %+v", availability)
	}
	if availability.TableName != "nurse_workstation_records" || len(availability.SupportedResources) != 10 {
		t.Fatalf("ready capability must advertise persisted resources: %+v", availability)
	}
}

// TestNurseWorkstationRouteRequiresAuthentication 验证护士工作站路由认证的预期行为、异常边界和回归约束。
func TestNurseWorkstationRouteRequiresAuthentication(t *testing.T) {
	router := chi.NewRouter()
	server := New(nil, nil, nil, nil, nil, nil, nil)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	handler := router
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/nurse-workstation/status", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated nurse workstation response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestNurseWorkstationResourceModulesDoNotCrossMenuBoundaries 验证护士工作站资源模块菜单的预期行为、异常边界和回归约束。
func TestNurseWorkstationResourceModulesDoNotCrossMenuBoundaries(t *testing.T) {
	if !nurseResourceModules[model.NurseResourceCharges]["NURSE_COST_ENTRY"] {
		t.Fatal("cost entry must be allowed to use charge records")
	}
	if nurseResourceModules[model.NurseResourceCharges]["NURSE_SHIFT_CHANGE"] {
		t.Fatal("shift permission must not authorize charge records")
	}
	if nurseResourceModules[model.NurseResourceOrders]["NURSE_INFUSION_LABEL"] {
		t.Fatal("infusion labels must use the dedicated HIS and print workflow")
	}
	if nurseRecordMethodAllowed(0, "", http.MethodDelete) || !nurseRecordMethodAllowed(1, "cancel", http.MethodPatch) {
		t.Fatal("record route method boundary is incorrect")
	}
}

// TestNurseDepartmentStatisticsModuleIsARegisteredNurseModule 验证护士部门统计模块护士模块的预期行为、异常边界和回归约束。
func TestNurseDepartmentStatisticsModuleIsARegisteredNurseModule(t *testing.T) {
	found := false
	for _, module := range model.NurseWorkstationPermissionModules {
		if module == "NURSE_DEPARTMENT_STATISTICS" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("department statistics module must be registered")
	}
}
