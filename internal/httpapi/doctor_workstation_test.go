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

func TestDoctorWorkstationPermissionStaysInsideProject(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.DoctorOrderModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireDoctorWorkstationQueryPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("doctor order query permission should expose the doctor workstation")
	}
	if server.requireDoctorWorkstationQueryPermission(httptest.NewRecorder(), user, 13) {
		t.Fatal("doctor workstation permission must not cross project boundaries")
	}
}

func TestDoctorModulesCannotCrossClinicalActions(t *testing.T) {
	if !doctorModuleAllowsOperation(model.DoctorOrderModule, model.NurseResourceOrders, "stop", http.MethodPatch) {
		t.Fatal("order module must allow stopping an order")
	}
	if doctorModuleAllowsOperation(model.DoctorOrderModule, model.NurseResourceOrders, "revoke", http.MethodPatch) {
		t.Fatal("order module must not grant the separate revocation action")
	}
	if doctorModuleAllowsOperation(model.DoctorOrderRevocationModule, model.NurseResourceCharges, "cancel", http.MethodPatch) {
		t.Fatal("order revocation must not grant fee cancellation")
	}
	if !doctorModuleAllowsOperation(model.DoctorFeeCancellationModule, model.NurseResourceCharges, "cancel", http.MethodPatch) {
		t.Fatal("fee cancellation module must allow charge cancellation")
	}
}

func TestDoctorWorkstationRoutesRequireAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	for _, path := range []string{
		"/api/v1/projects/12/doctor-workstation/status",
		"/api/v1/projects/12/doctor-workstation/orders?moduleCode=DOCTOR_ORDER",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("unexpected unauthenticated response for %s: status=%d body=%s", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestDoctorOrderNumberIsServerGenerated(t *testing.T) {
	first, err := newDoctorOrderNumber()
	if err != nil {
		t.Fatal(err)
	}
	second, err := newDoctorOrderNumber()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "YZ") || len(first) != 24 || first == second {
		t.Fatalf("unexpected generated order numbers: %q %q", first, second)
	}
}
