// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：base_data_test.go
// 功能说明：验证基础数据的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package basedataapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"sort"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestRegisterBaseDataRoutesDeclaresFrontendContract 验证基础数据路由契约的预期行为、异常边界和回归约束。
func TestRegisterBaseDataRoutesDeclaresFrontendContract(t *testing.T) {
	router := chi.NewRouter()
	server := &Server{}
	server.registerBaseDataRoutes(router)
	var routes []string
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes = append(routes, method+" "+route)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(routes)
	wanted := []string{
		"DELETE /base-data/data",
		"GET /base-data/data",
		"GET /base-data/list",
		"GET /base-data/list-condition",
		"POST /base-data/data",
		"POST /base-data/submit-approva",
		"PUT /base-data/data",
	}
	sort.Strings(wanted)
	if !reflect.DeepEqual(routes, wanted) {
		t.Fatalf("unexpected base-data routes: %#v", routes)
	}
}

// TestBaseDataPermissionsStayInsideProjectAndMapLegacyAuthors 验证基础数据权限旧版兼容的预期行为、异常边界和回归约束。
func TestBaseDataPermissionsStayInsideProjectAndMapLegacyAuthors(t *testing.T) {
	mask := authz.StandardPermissionMask
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, baseDataModuleCode, authz.PermissionMaskCode(mask))},
	}}
	if got := baseDataListAuthor(user, 12, true); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("unexpected legacy listAuthor mapping: %#v", got)
	}
	if got := baseDataListAuthor(user, 13, true); len(got) != 0 {
		t.Fatalf("permissions crossed project boundary: %#v", got)
	}
	if got := baseDataListAuthor(user, 12, false); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 6}) {
		t.Fatalf("approval author must require model metadata: %#v", got)
	}
}

// TestBaseDataMutationRequiresVersionAndStripsServerFields 验证基础数据变更版本服务字段的预期行为、异常边界和回归约束。
func TestBaseDataMutationRequiresVersionAndStripsServerFields(t *testing.T) {
	payload := map[string]any{
		"ID": json.Number("19"), "version": json.Number("4"), "modelCode": "VALID_MODEL",
		"state": "3", "createdAt": "server", "title": "真实记录",
	}
	modelCode, values, recordID, version, err := baseDataMutationPayload(payload, true)
	if err != nil {
		t.Fatal(err)
	}
	if modelCode != "VALID_MODEL" || recordID != 19 || version != 4 {
		t.Fatalf("identity contract was not preserved: %q %d %d", modelCode, recordID, version)
	}
	if !reflect.DeepEqual(values, map[string]any{"title": "真实记录"}) {
		t.Fatalf("server-owned fields leaked into dynamic values: %#v", values)
	}
	delete(payload, "version")
	if _, _, _, _, err := baseDataMutationPayload(payload, true); err == nil {
		t.Fatal("PUT payload without version must be rejected")
	}
}

// TestParseBaseDataListQueryRejectsNonStringAndOversizedPaging 验证基础数据列表查询的预期行为、异常边界和回归约束。
func TestParseBaseDataListQueryRejectsNonStringAndOversizedPaging(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "/?conditions=%7B%22name%22%3A12%7D", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseBaseDataListQuery(request); err == nil {
		t.Fatal("non-string condition values must be rejected")
	}
	request, err = http.NewRequest(http.MethodGet, "/?pageSize=201", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseBaseDataListQuery(request); err == nil {
		t.Fatal("oversized pages must be rejected")
	}
}
