// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：doctor_workstation_test.go
// 功能说明：验证医生工作站的业务行为、异常边界和兼容约束。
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

// TestDoctorWorkstationPermissionStaysInsideProject 验证医生工作站权限的预期行为、异常边界和回归约束。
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

// TestDoctorModulesCannotCrossClinicalActions 验证医生模块临床操作的预期行为、异常边界和回归约束。
func TestDoctorModulesCannotCrossClinicalActions(t *testing.T) {
	if !doctorModuleAllowsOperation(model.DoctorOrderModule, model.NurseResourceOrders, "confirm", http.MethodPatch) {
		t.Fatal("order module must allow confirming a draft order")
	}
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

// TestDoctorOrderEntryOnlyAcceptsDoctorOrderModule 验证医生医嘱录入医生医嘱模块的预期行为、异常边界和回归约束。
func TestDoctorOrderEntryOnlyAcceptsDoctorOrderModule(t *testing.T) {
	if !doctorOrderEntryModuleAllowed(model.DoctorOrderModule) {
		t.Fatal("DOCTOR_ORDER query permission must authorize order-entry context")
	}
	if doctorOrderEntryModuleAllowed(model.DoctorOrderRevocationModule) ||
		doctorOrderEntryModuleAllowed(model.DoctorFeeCancellationModule) {
		t.Fatal("revocation and fee permissions must not authorize order-entry patient context")
	}
}

// TestDoctorOrderEntryPatientUsesDoctorOrderQueryPermission 验证医生医嘱录入患者医生医嘱查询权限的预期行为、异常边界和回归约束。
func TestDoctorOrderEntryPatientUsesDoctorOrderQueryPermission(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/doctor-workstation/order-entry/patient?moduleCode=DOCTOR_ORDER&emgSeq=1", nil)
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.DoctorOrderModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	module, ok := server.requireDoctorModulePermission(httptest.NewRecorder(), request, user, 12, model.NurseResourceOrders, authz.PermQuery)
	if !ok || module != model.DoctorOrderModule {
		t.Fatalf("doctor order query permission was rejected: module=%q ok=%v", module, ok)
	}
	denied := httptest.NewRecorder()
	if _, ok := server.requireDoctorModulePermission(denied, request, model.User{}, 12, model.NurseResourceOrders, authz.PermQuery); ok || denied.Code != http.StatusForbidden {
		t.Fatalf("missing doctor order query permission must be forbidden: status=%d", denied.Code)
	}
}

// TestDoctorOrderEntryPatientRequiresPositiveEmgSeq 验证医生医嘱录入患者的预期行为、异常边界和回归约束。
func TestDoctorOrderEntryPatientRequiresPositiveEmgSeq(t *testing.T) {
	for _, query := range []string{"", "?emgSeq=0", "?emgSeq=invalid"} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/doctor-workstation/order-entry/patient"+query, nil)
		if _, err := doctorOrderEmgSeq(request); err == nil {
			t.Fatalf("invalid patient context query was accepted: %q", query)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/doctor-workstation/order-entry/patient?emgSeq=12031", nil)
	if emgSeq, err := doctorOrderEmgSeq(request); err != nil || emgSeq != 12031 {
		t.Fatalf("valid patient context query was rejected: emgSeq=%d err=%v", emgSeq, err)
	}
}

// TestDoctorWorkstationRoutesRequireAuthentication 验证医生工作站路由认证的预期行为、异常边界和回归约束。
func TestDoctorWorkstationRoutesRequireAuthentication(t *testing.T) {
	router := chi.NewRouter()
	server := New(nil, nil, nil, nil, nil, nil, nil)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	handler := router
	for _, path := range []string{
		"/api/v1/projects/12/doctor-workstation/status",
		"/api/v1/projects/12/doctor-workstation/orders?moduleCode=DOCTOR_ORDER",
		"/api/v1/projects/12/doctor-workstation/order-entry/patient?moduleCode=DOCTOR_ORDER&emgSeq=1",
		"/api/v1/projects/12/doctor-workstation/order-entry/options?moduleCode=DOCTOR_ORDER",
		"/api/v1/projects/12/doctor-workstation/order-entry/items?moduleCode=DOCTOR_ORDER&kind=MEDICATION",
		"/api/v1/projects/12/doctor-workstation/order-entry/parent-orders?moduleCode=DOCTOR_ORDER&emgSeq=1",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("unexpected unauthenticated response for %s: status=%d body=%s", path, recorder.Code, recorder.Body.String())
		}
	}
}

// TestDoctorOrderFieldsNormalizeModernAndLegacyNames 验证医生医嘱字段旧版兼容的预期行为、异常边界和回归约束。
func TestDoctorOrderFieldsNormalizeModernAndLegacyNames(t *testing.T) {
	fields := map[string]any{
		"orderKind": "medication", "orderName": "氯化钠注射液", "itemCode": "YP001",
		"orderType": "temporary", "spec": "100ml", "dosage": float64(100),
		"dosageUnit": "mL", "routeCode": "IVGTT", "routeName": "静脉滴注",
		"frequencyCode": "ONCE", "frequencyName": "立即", "days": float64(1),
		"startTime": "2026-07-27 10:00:00",
	}
	if err := normalizeDoctorOrderFields(fields); err != nil {
		t.Fatal(err)
	}
	if fields["orderKind"] != model.DoctorOrderKindMedication || fields["yzlx"] != "2" ||
		fields["ypgg"] != "100ml" || fields["drugQuan"] != float64(100) || fields["supplyCode"] != "IVGTT" {
		t.Fatalf("modern fields were not normalized to shared legacy aliases: %#v", fields)
	}
	if err := validateDoctorOrderFields(fields); err != nil {
		t.Fatalf("valid medication order was rejected: %v", err)
	}
}

// TestDoctorMedicationOrderRequiresClinicalAssociations 验证医生药品医嘱临床的预期行为、异常边界和回归约束。
func TestDoctorMedicationOrderRequiresClinicalAssociations(t *testing.T) {
	fields := map[string]any{
		"orderKind": "MEDICATION", "orderName": "测试药品", "itemCode": "YP001",
		"orderType": "TEMPORARY", "dosage": float64(1), "dosageUnit": "mg",
		"routeCode": "PO", "routeName": "口服", "frequencyCode": "QD",
		"days": float64(1), "startTime": "2026-07-27 10:00:00",
	}
	if err := normalizeDoctorOrderFields(fields); err != nil {
		t.Fatal(err)
	}
	if err := validateDoctorOrderFields(fields); err == nil || !strings.Contains(err.Error(), "执行频次") {
		t.Fatalf("frequency code/name mismatch must be rejected: %v", err)
	}
}

// TestDoctorOrderCreationRequiresPatientDiagnosis 验证医生医嘱患者的预期行为、异常边界和回归约束。
func TestDoctorOrderCreationRequiresPatientDiagnosis(t *testing.T) {
	if doctorPatientHasDiagnosis(model.Patient{}) {
		t.Fatal("patient without diagnosis must not be allowed to create orders")
	}
	if !doctorPatientHasDiagnosis(model.Patient{PreDgnCod: "J18.9"}) ||
		!doctorPatientHasDiagnosis(model.Patient{HisYsZd: "肺炎"}) {
		t.Fatal("either coded or HIS diagnosis should authorize order creation")
	}
}

// TestDoctorOrderNumberIsServerGenerated 验证医生医嘱服务的预期行为、异常边界和回归约束。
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
