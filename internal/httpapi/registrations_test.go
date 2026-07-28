// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：registrations_test.go
// 功能说明：验证登记的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

// TestRegistrationConflictUsesStableHTTPContract 验证登记HTTP契约的预期行为、异常边界和回归约束。
func TestRegistrationConflictUsesStableHTTPContract(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	server.writeRegistrationStoreError(recorder, store.ErrConflict, "更新登记失败")
	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected conflict status, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "CONCURRENT_MODIFICATION") {
		t.Fatalf("missing conflict error code: %s", recorder.Body.String())
	}
}

// TestRegistrationAuditEventCapturesHTTPContext 验证登记审计事件HTTP上下文的预期行为、异常边界和回归约束。
func TestRegistrationAuditEventCapturesHTTPContext(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/registrations/general-patients/7", nil)
	request.RemoteAddr = "127.0.0.1:4567"
	event := registrationAuditEvent(request, "GENERAL_REGISTRATION", "update", "更新登记 7")
	if event.Module != "GENERAL_REGISTRATION" || event.Action != "update" || event.Method != http.MethodPut || event.Path != request.URL.Path || event.IP != request.RemoteAddr {
		t.Fatalf("unexpected registration audit event: %+v", event)
	}
}

// TestProjectRegistrationPath 验证登记的预期行为、异常边界和回归约束。
func TestProjectRegistrationPath(t *testing.T) {
	tests := []struct {
		path        string
		resource    string
		id          int64
		subresource string
		valid       bool
	}{
		{"/api/v1/projects/12/registrations/general-patients", model.RegistrationGeneral, 0, "", true},
		{"/api/v1/projects/12/registrations/dog-injuries/81", model.RegistrationDogInjury, 81, "", true},
		{"/api/v1/projects/12/registrations/dog-injuries/81/vaccinations", model.RegistrationDogInjury, 81, "vaccinations", true},
		{"/api/v1/projects/12/registrations/fever-patients/22/epidemiology", model.RegistrationFever, 22, "epidemiology", true},
		{"/api/v1/projects/12/registrations/unknown", "", 0, "", false},
		{"/api/v1/projects/12/registrations/infectious-diseases/nope", "", 0, "", false},
		{"/api/v1/projects/12/registrations/general-patients/1/epidemiology", "", 0, "", false},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			parsed, ok := projectRegistrationPath(test.path)
			if ok != test.valid {
				t.Fatalf("valid=%v, want %v: %+v", ok, test.valid, parsed)
			}
			if ok && (parsed.ProjectID != 12 || parsed.Resource != test.resource || parsed.ID != test.id || parsed.Subresource != test.subresource) {
				t.Fatalf("unexpected parsed path: %+v", parsed)
			}
		})
	}
}

// TestRegistrationPagePathsMapLegacyMenus 验证登记页面旧版兼容菜单的预期行为、异常边界和回归约束。
func TestRegistrationPagePathsMapLegacyMenus(t *testing.T) {
	tests := map[string]string{
		"/registration/dog-injection":     model.RegistrationVaccination,
		"/registration/dog-outpatient":    model.RegistrationDogInjury,
		"/registration/general-patients":  model.RegistrationGeneral,
		"/registration/triage-fever":      model.RegistrationFever,
		"/registration/triage-infectious": model.RegistrationInfectious,
	}
	for path, resource := range tests {
		if got := registrationPageResource(path); got != resource || !isRegistrationPagePath(path) {
			t.Fatalf("unexpected page mapping for %q: %q", path, got)
		}
		legacyPath := strings.TrimPrefix(path, "/")
		if got, ok := registrationResourceFromMenuPath(legacyPath); !ok || got != resource {
			t.Fatalf("unexpected menu mapping for %q: %q, %v", legacyPath, got, ok)
		}
		if got := registrationPagePath(resource, 12); !strings.Contains(got, "project_id=12") {
			t.Fatalf("page path lost project scope: %q", got)
		}
	}
	if isRegistrationPagePath("/registration/unknown") {
		t.Fatal("unknown registration page should not be routable")
	}
}

// TestRegistrationMethodsMapToPermissionBits 验证登记权限的预期行为、异常边界和回归约束。
func TestRegistrationMethodsMapToPermissionBits(t *testing.T) {
	tests := map[string]uint64{
		http.MethodGet:    authz.PermQuery,
		http.MethodPost:   authz.PermCreate,
		http.MethodPut:    authz.PermUpdate,
		http.MethodDelete: authz.PermDelete,
		http.MethodPatch:  authz.PermUpdate,
	}
	for method, expected := range tests {
		if actual := registrationPermissionBit(method); actual != expected {
			t.Fatalf("%s mapped to %d, want %d", method, actual, expected)
		}
	}
}

// TestRegistrationPathMethodRules 验证登记规则的预期行为、异常边界和回归约束。
func TestRegistrationPathMethodRules(t *testing.T) {
	collection := registrationAPIPath{Resource: model.RegistrationGeneral}
	detail := registrationAPIPath{Resource: model.RegistrationGeneral, ID: 1}
	vaccinations := registrationAPIPath{Resource: model.RegistrationDogInjury, ID: 1, Subresource: "vaccinations"}
	epidemiology := registrationAPIPath{Resource: model.RegistrationFever, ID: 1, Subresource: "epidemiology"}

	if !registrationPathAllowsMethod(collection, http.MethodPost) || registrationPathAllowsMethod(collection, http.MethodDelete) {
		t.Fatal("collection must allow GET/POST only")
	}
	if !registrationPathAllowsMethod(detail, http.MethodDelete) || registrationPathAllowsMethod(detail, http.MethodPost) {
		t.Fatal("detail must allow GET/PUT/DELETE only")
	}
	if !registrationPathAllowsMethod(vaccinations, http.MethodPost) || registrationPathAllowsMethod(vaccinations, http.MethodPut) {
		t.Fatal("vaccination subresource must allow GET/POST only")
	}
	if !registrationPathAllowsMethod(epidemiology, http.MethodPut) || registrationPathAllowsMethod(epidemiology, http.MethodPost) {
		t.Fatal("epidemiology subresource must allow GET/PUT only")
	}
}

// TestPrepareRegistrationUsesPathProjectAndRejectsImmutableOwnership 验证登记的预期行为、异常边界和回归约束。
func TestPrepareRegistrationUsesPathProjectAndRejectsImmutableOwnership(t *testing.T) {
	value := &model.GeneralRegistration{RegistrationRecord: model.RegistrationRecord{
		ProjectID: 999, PatientName: " 张三 ", RegisteredAt: "2026-07-14T09:30:00",
		DepartmentID: 888, OwnerUserID: 777, RegisteredByUserID: 666,
	}}
	user := model.User{ID: 7, DeptID: 18}
	if err := prepareRegistration(value, 12, user, true); err != nil {
		t.Fatal(err)
	}
	if value.ProjectID != 12 || value.PatientName != "张三" || value.RegisteredAt != "2026-07-14 09:30:00" {
		t.Fatalf("unexpected normalized registration: %+v", value.RegistrationRecord)
	}
	if value.DepartmentID != 0 || value.OwnerUserID != 0 || value.RegisteredByUserID != 0 {
		t.Fatalf("client ownership identifiers were not cleared: %+v", value.RegistrationRecord)
	}
}

// TestPrepareFeverRegistrationValidatesFormFields 验证登记校验表单字段的预期行为、异常边界和回归约束。
func TestPrepareFeverRegistrationValidatesFormFields(t *testing.T) {
	value := &model.FeverRegistration{RegistrationRecord: model.RegistrationRecord{
		PatientName: "李四", RegisteredAt: "2026-07-14 09:30:00", Age: "31",
	}, SymptomRegistration: model.SymptomRegistration{
		Temperature: "38.2", RespiratorySymptoms: []string{"1"},
		GastrointestinalSymptoms: []string{"0"}, OtherSymptoms: []string{"0"},
		TriageDestination: "1", PrecheckEmployeeNo: "N001",
	}, VisitType: "12"}
	if err := prepareRegistration(value, 12, model.User{}, true); err != nil {
		t.Fatal(err)
	}
	value.Temperature = "38.25"
	if err := prepareRegistration(value, 12, model.User{}, true); err == nil || !strings.Contains(err.Error(), "temperature") {
		t.Fatalf("expected temperature validation error, got %v", err)
	}
}

// TestPrepareDogInjuryRequiresIdentityAndSex 验证犬伤登记必须提供患者身份信息和性别。
func TestPrepareDogInjuryRequiresIdentityAndSex(t *testing.T) {
	value := &model.DogInjuryRegistration{RegistrationRecord: model.RegistrationRecord{
		PatientName: "王五", IdentityNumber: "110105199001011234", SexCode: "0",
	}, WorkDate: "2026-07-14", HurtDate: "2026-07-13", HurtAnimalCode: "1",
		HurtCountCode: "1", WoundTreatmentCode: "1", WorkerName: "登记员"}
	if err := prepareRegistration(value, 12, model.User{}, true); err != nil {
		t.Fatal(err)
	}
	value.SexCode = ""
	if err := prepareRegistration(value, 12, model.User{}, true); err == nil || !strings.Contains(err.Error(), "sexCode") {
		t.Fatalf("expected required sexCode error, got %v", err)
	}
}

// TestDecodeDogVaccinationReturnsDecodedValue 验证犬伤注射的预期行为、异常边界和回归约束。
func TestDecodeDogVaccinationReturnsDecodedValue(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"dogInjuryId":8,"vaccinationDate":"2026-07-14","vaccineType":"1","vaccineBatchNumber":"B-20","nurseName":"王护士"}`))
	value, err := decodeDogVaccination(request)
	if err != nil {
		t.Fatal(err)
	}
	if value.DogInjuryID != 8 || value.VaccineBatchNumber != "B-20" || value.NurseName != "王护士" {
		t.Fatalf("unexpected vaccination payload: %+v", value)
	}
}

// TestDecodeDogVaccinationBatchAcceptsTypedArray 验证犬伤注射批量的预期行为、异常边界和回归约束。
func TestDecodeDogVaccinationBatchAcceptsTypedArray(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`[
		{"vaccinationDate":"2026-07-14","vaccineType":"1","vaccineBatchNumber":"B-20","nurseName":"王护士"},
		{"vaccinationDate":"2026-07-14","vaccineType":"2","vaccineBatchNumber":"IG-8","nurseName":"王护士"}
	]`))
	values, isBatch, err := decodeDogVaccinationBatch(request)
	if err != nil {
		t.Fatal(err)
	}
	if !isBatch || len(values) != 2 || values[1].VaccineType != "2" {
		t.Fatalf("unexpected vaccination batch: batch=%v values=%+v", isBatch, values)
	}
}

// TestDecodeDogVaccinationBatchRejectsDuplicateTypes 验证犬伤注射批量的预期行为、异常边界和回归约束。
func TestDecodeDogVaccinationBatchRejectsDuplicateTypes(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`[
		{"vaccinationDate":"2026-07-14","vaccineType":"1","vaccineBatchNumber":"B-20","nurseName":"王护士"},
		{"vaccinationDate":"2026-07-14","vaccineType":"1","vaccineBatchNumber":"B-21","nurseName":"王护士"}
	]`))
	_, _, err := decodeDogVaccinationBatch(request)
	if err == nil || !strings.Contains(err.Error(), "vaccineType") {
		t.Fatalf("expected duplicate vaccine type error, got %v", err)
	}
}

// TestDecodeRegistrationRejectsUnknownFields 验证登记字段的预期行为、异常边界和回归约束。
func TestDecodeRegistrationRejectsUnknownFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"patientName":"张三","unknownLegacyField":true}`))
	_, err := decodeRegistrationBody(request, model.RegistrationGeneral)
	if err == nil || !strings.Contains(err.Error(), "unknownLegacyField") {
		t.Fatalf("expected unknown-field error, got %v", err)
	}
}

// TestValidatedRegistrationQueryRejectsInvalidDateRange 验证登记查询日期的预期行为、异常边界和回归约束。
func TestValidatedRegistrationQueryRejectsInvalidDateRange(t *testing.T) {
	_, err := validatedRegistrationQuery(url.Values{"startDate": {"2026-07-15"}, "endDate": {"2026-07-14"}})
	if err == nil || !strings.Contains(err.Error(), "startDate") {
		t.Fatalf("expected invalid date range error, got %v", err)
	}
	query, err := validatedRegistrationQuery(url.Values{"startDate": {"2026-07-01"}, "endDate": {"2026-07-14"}})
	if err != nil || query.StartDate != "2026-07-01" || query.EndDate != "2026-07-14" {
		t.Fatalf("unexpected valid query: %+v, %v", query, err)
	}
}
