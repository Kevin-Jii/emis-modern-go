// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：gradeforms_test.go
// 功能说明：验证评分表的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// TestGradeformsRouteRegistrationRequiresAuthentication 验证评分表路由登记认证的预期行为、异常边界和回归约束。
func TestGradeformsRouteRegistrationRequiresAuthentication(t *testing.T) {
	server := New(nil, integration.Adapters{}, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerGradeformsRoutes)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/gradeforms/braden?emgSeq=1", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated gradeforms response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestDecodeGradeformInputAcceptsNestedAndLegacyTopLevelFields 验证评分表输入旧版兼容字段的预期行为、异常边界和回归约束。
func TestDecodeGradeformInputAcceptsNestedAndLegacyTopLevelFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{
		"recordId": 7,
		"formType": "rating",
		"emgSeq": "11",
		"version": 2,
		"fields": {"hlDate": "2026-07-21 10:00:00"},
		"measureZtys": 0
	}`))
	input, err := decodeGradeformInput(request, model.GradeformRating, 7)
	if err != nil {
		t.Fatal(err)
	}
	if input.EmgSeq != 11 || input.Version != 2 || input.Fields["hlDate"] == nil || input.Fields["measureZtys"] == nil {
		t.Fatalf("legacy fields were not preserved: %+v", input)
	}
}

// TestDecodeGradeformInputPreservesStructuredFieldsAndLargeNumbers 验证评分表输入字段的预期行为、异常边界和回归约束。
func TestDecodeGradeformInputPreservesStructuredFieldsAndLargeNumbers(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{
		"emgSeqStr":"11",
		"fields":{
			"hlDate":"2026-07-21 10:00:00",
			"externalSequence":9007199254740993,
			"sections":{"Braden":{"score":""}}
		}
	}`))
	input, err := decodeGradeformInput(request, model.GradeformSysAssess, 0)
	if err != nil {
		t.Fatal(err)
	}
	if input.Fields["externalSequence"].(json.Number).String() != "9007199254740993" {
		t.Fatalf("large numeric field was not preserved: %#v", input.Fields)
	}
	if err := model.ValidateGradeformInput(model.GradeformSysAssess, input, true); err != nil {
		t.Fatalf("decoded structured fields should validate: %v", err)
	}
}

// TestDecodeGradeformInputRejectsControlledAndConflictingLegacyFields 验证评分表输入旧版兼容字段的预期行为、异常边界和回归约束。
func TestDecodeGradeformInputRejectsControlledAndConflictingLegacyFields(t *testing.T) {
	for name, body := range map[string]string{
		"controlled owner":       `{"emgSeq":11,"ownerUserId":9,"crtDat":"2026-07-21 10:00:00"}`,
		"conflicting patient":    `{"emgSeq":11,"emgSeqStr":12,"crtDat":"2026-07-21 10:00:00"}`,
		"conflicting record":     `{"emgSeq":11,"xtpgSeq":8,"version":1,"crtDat":"2026-07-21 10:00:00"}`,
		"conflicting gcs record": `{"emgSeq":11,"gcsSeq":8,"version":1,"crtDat":"2026-07-21 10:00:00"}`,
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
			if _, err := decodeGradeformInput(request, model.GradeformSysAssess, 7); err == nil {
				t.Fatal("conflicting or controlled legacy field must be rejected")
			}
		})
	}
}

// TestGradeformsPermissionIsProjectScopedAndUsesCRUDMask 验证评分表权限增删改查的预期行为、异常边界和回归约束。
func TestGradeformsPermissionIsProjectScopedAndUsesCRUDMask(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.GradeformsPermissionModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requireGradeformPermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("project query bit should authorize gradeforms list/detail")
	}
	if server.requireGradeformPermission(httptest.NewRecorder(), user, 12, authz.PermCreate) {
		t.Fatal("query/update mask must not authorize create")
	}
	if server.requireGradeformPermission(httptest.NewRecorder(), user, 13, authz.PermQuery) {
		t.Fatal("gradeforms permission must not cross project boundaries")
	}
}

// TestGradeformMethodBoundarySeparatesCollectionAndDetail 验证评分表详情的预期行为、异常边界和回归约束。
func TestGradeformMethodBoundarySeparatesCollectionAndDetail(t *testing.T) {
	if gradeformMethodAllowed(0, http.MethodDelete) || gradeformMethodAllowed(4, http.MethodPost) {
		t.Fatal("gradeforms collection/detail method boundary is incorrect")
	}
	if !gradeformMethodAllowed(0, http.MethodPost) || !gradeformMethodAllowed(4, http.MethodDelete) {
		t.Fatal("expected gradeforms CRUD methods to be accepted")
	}
}

// TestGradeformAssessmentKindQueryIsWhitelistedAndSysAssessOnly 验证评分表评估查询的预期行为、异常边界和回归约束。
func TestGradeformAssessmentKindQueryIsWhitelistedAndSysAssessOnly(t *testing.T) {
	if value, err := gradeformAssessmentKindQuery(model.GradeformSysAssess, "fall-bed-yw"); err != nil || value != "fall-bed-yw" {
		t.Fatalf("known system assessment kind should pass: value=%q err=%v", value, err)
	}
	if _, err := gradeformAssessmentKindQuery(model.GradeformSysAssess, "unknown-scale"); err == nil {
		t.Fatal("unknown system assessment kind must be rejected")
	}
	if _, err := gradeformAssessmentKindQuery(model.GradeformBraden, "braden"); err == nil {
		t.Fatal("assessmentKind query must not be accepted by another form type")
	}
}
