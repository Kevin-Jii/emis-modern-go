package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
)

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

func TestNurseWorkstationReadyAdvertisesVerifiedResources(t *testing.T) {
	availability := model.NurseWorkstationReady(12)
	if availability.Availability != "READY" || availability.LegacyPageCount != 18 || availability.DirectAPIContractCount != 10 {
		t.Fatalf("unexpected nurse workstation capability: %+v", availability)
	}
	if availability.TableName != "nurse_workstation_records" || len(availability.SupportedResources) != 10 {
		t.Fatalf("ready capability must advertise persisted resources: %+v", availability)
	}
}

func TestNurseWorkstationRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/nurse-workstation/status", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated nurse workstation response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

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
