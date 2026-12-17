// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：room_observation_test.go
// 功能说明：验证抢救留观的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package roomapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestRoomObservationRoutesRequireAuthentication 验证抢救留观路由认证的预期行为、异常边界和回归约束。
func TestRoomObservationRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerRoomObservationRoutes)
	requests := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/room-observation/patients"},
		{http.MethodGet, "/api/v1/projects/12/room-observation/beds"},
		{http.MethodPost, "/api/v1/projects/12/room-observation/beds"},
		{http.MethodPut, "/api/v1/projects/12/room-observation/beds/2"},
		{http.MethodDelete, "/api/v1/projects/12/room-observation/beds/2?version=1"},
		{http.MethodGet, "/api/v1/projects/12/room-observation/waiting-patients"},
		{http.MethodPut, "/api/v1/projects/12/room-observation/beds/2/assignment"},
		{http.MethodDelete, "/api/v1/projects/12/room-observation/beds/2/assignment"},
	}
	for _, request := range requests {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestRoomObservationPermissionsRequireModuleAndPatientAccess 验证抢救留观权限模块患者的预期行为、异常边界和回归约束。
func TestRoomObservationPermissionsRequireModuleAndPatientAccess(t *testing.T) {
	server := &Server{}
	roomQuery := authz.BusinessCode(12, model.RoomObservationPermissionModule, authz.PermissionMaskCode(authz.PermQuery))
	roomUpdate := authz.BusinessCode(12, model.RoomObservationPermissionModule, authz.PermissionMaskCode(authz.PermUpdate))
	roomCreate := authz.BusinessCode(12, model.RoomObservationPermissionModule, authz.PermissionMaskCode(authz.PermCreate))
	roomDelete := authz.BusinessCode(12, model.RoomObservationPermissionModule, authz.PermissionMaskCode(authz.PermDelete))
	patientQuery := authz.BusinessCode(12, patientModuleCode, authz.PermissionMaskCode(authz.PermQuery))

	queryUser := model.User{ProjectPermissions: map[int64][]string{12: {roomQuery, patientQuery}}}
	if !server.requireRoomObservationPermissions(httptest.NewRecorder(), queryUser, 12, authz.PermQuery) {
		t.Fatal("room and patient query grants should allow reading")
	}
	deniedUpdate := httptest.NewRecorder()
	if server.requireRoomObservationPermissions(deniedUpdate, queryUser, 12, authz.PermUpdate) || !strings.Contains(deniedUpdate.Body.String(), roomUpdate) {
		t.Fatalf("query grant must not permit bed mutation: %s", deniedUpdate.Body.String())
	}
	missingPatient := httptest.NewRecorder()
	if server.requireRoomObservationPermissions(missingPatient, model.User{ProjectPermissions: map[int64][]string{12: {roomQuery}}}, 12, authz.PermQuery) {
		t.Fatal("room permission without patient query permission must be denied")
	}
	if !strings.Contains(missingPatient.Body.String(), "PATIENT_PERMISSION_DENIED") || !strings.Contains(missingPatient.Body.String(), patientQuery) {
		t.Fatalf("patient permission denial lost the actionable code: %s", missingPatient.Body.String())
	}
	updateUser := model.User{ProjectPermissions: map[int64][]string{12: {roomUpdate, patientQuery}}}
	if !server.requireRoomObservationPermissions(httptest.NewRecorder(), updateUser, 12, authz.PermUpdate) {
		t.Fatal("room update and patient query grants should allow mutation")
	}
	for permission, bit := range map[string]uint64{roomCreate: authz.PermCreate, roomDelete: authz.PermDelete} {
		user := model.User{ProjectPermissions: map[int64][]string{12: {permission, patientQuery}}}
		if !server.requireRoomObservationPermissions(httptest.NewRecorder(), user, 12, bit) {
			t.Fatalf("room inventory permission %d should allow its operation", bit)
		}
	}
}

// TestRoomObservationInventoryValidationMessages 验证抢救留观库存消息的预期行为、异常边界和回归约束。
func TestRoomObservationInventoryValidationMessages(t *testing.T) {
	for input, expected := range map[string]string{
		"bedNum is required":         "床位号不能为空",
		"unsupported bed type \"9\"": "床位类型仅支持",
		"version must be positive":   "有效 version",
	} {
		if actual := roomObservationValidationMessage(errors.New(input)); !strings.Contains(actual, expected) {
			t.Fatalf("validation %q was translated to %q", input, actual)
		}
	}
}

// TestParseRoomObservationPatientQueryValidatesPaginationAndDates 验证抢救留观患者查询校验日期的预期行为、异常边界和回归约束。
func TestParseRoomObservationPatientQueryValidatesPaginationAndDates(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?pageNum=2&pageSize=50&startTime=2026-07-01&endTime=2026-07-21&cstNam=%E5%BC%A0", nil)
	query, err := parseRoomObservationPatientQuery(request)
	if err != nil {
		t.Fatal(err)
	}
	if query.PageNum != 2 || query.PageSize != 50 || query.CstNam != "张" || query.StartTime != "2026-07-01" {
		t.Fatalf("frontend patient filters were not preserved: %+v", query)
	}
	for _, rawURL := range []string{
		"/?pageNum=0", "/?pageSize=101", "/?startTime=2026/07/01",
		"/?startTime=2026-07-22&endTime=2026-07-21",
	} {
		if _, err := parseRoomObservationPatientQuery(httptest.NewRequest(http.MethodGet, rawURL, nil)); err == nil {
			t.Fatalf("expected validation error for %s", rawURL)
		}
	}
}

// TestRoomObservationBedFilterMatchesMigratedVueContract 验证抢救留观床位筛选契约的预期行为、异常边界和回归约束。
func TestRoomObservationBedFilterMatchesMigratedVueContract(t *testing.T) {
	for input, expected := range map[string]bool{"": false, "2": false, "1": true} {
		actual, err := parseRoomObservationInBed(input)
		if err != nil || actual != expected {
			t.Fatalf("inBed=%q: actual=%v err=%v", input, actual, err)
		}
	}
	if _, err := parseRoomObservationInBed("true"); err == nil {
		t.Fatal("unsupported legacy inBed value must be rejected")
	}
}
