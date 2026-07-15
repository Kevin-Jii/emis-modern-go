package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestEquipmentPermissionsSeparateInventoryAndLeaseOperations(t *testing.T) {
	server := &Server{}
	leaseUser := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, equipmentLeaseModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate))},
	}}
	if !server.requireEquipmentDevicePermission(httptest.NewRecorder(), leaseUser, 12, http.MethodGet) {
		t.Fatal("lease query permission must read shared device facts")
	}
	response := httptest.NewRecorder()
	if server.requireEquipmentDevicePermission(response, leaseUser, 12, http.MethodPost) || response.Code != http.StatusForbidden {
		t.Fatal("lease permission must not create inventory devices")
	}

	inventoryUser := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, equipmentInventoryModule, authz.PermissionMaskCode(authz.PermCreate))},
	}}
	if !server.requireEquipmentDevicePermission(httptest.NewRecorder(), inventoryUser, 12, http.MethodPost) {
		t.Fatal("BASIC_DEVICE create permission must create inventory devices")
	}
	if server.requireEquipmentDevicePermission(httptest.NewRecorder(), inventoryUser, 13, http.MethodPost) {
		t.Fatal("equipment permission must not cross project boundaries")
	}
}

func TestEquipmentRESTMethodsUsePatchForLifecycleChanges(t *testing.T) {
	if !equipmentDevicePathAllowsMethod(0, http.MethodGet) || !equipmentDevicePathAllowsMethod(0, http.MethodPost) {
		t.Fatal("device collection must support GET and POST")
	}
	if !equipmentDevicePathAllowsMethod(7, http.MethodPut) || !equipmentDevicePathAllowsMethod(7, http.MethodDelete) {
		t.Fatal("device detail must support PUT and DELETE")
	}
	if equipmentMethodPermission(http.MethodPatch) != authz.PermUpdate {
		t.Fatal("PATCH lifecycle operations must require the update bit")
	}
	if equipmentDevicePathAllowsMethod(7, http.MethodPost) || equipmentDevicePathAllowsMethod(0, http.MethodDelete) {
		t.Fatal("legacy all-POST semantics must not leak into device REST")
	}
}
