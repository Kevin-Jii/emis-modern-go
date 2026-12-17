// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：infusion_label_test.go
// 功能说明：验证输液标签的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/infusionlabel"
)

// TestInfusionLabelRouteRequiresAuthentication 验证输液标签路由认证的预期行为、异常边界和回归约束。
func TestInfusionLabelRouteRequiresAuthentication(t *testing.T) {
	router := chi.NewRouter()
	server := New(nil, nil, nil, nil, nil, nil, nil)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	handler := router
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/nurse-workstation/infusion-labels", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestInfusionLabelQueryUsesSafeDefaults 验证输液标签查询的预期行为、异常边界和回归约束。
func TestInfusionLabelQueryUsesSafeDefaults(t *testing.T) {
	query, err := infusionLabelQuery(httptest.NewRequest(http.MethodGet, "/?executionDate=2026-07-21", nil))
	if err != nil {
		t.Fatal(err)
	}
	if query.PageNumber != 1 || query.PageSize != 15 || query.PrintStatus != infusionlabel.PrintStatusUnprinted {
		t.Fatalf("unexpected query defaults: %#v", query)
	}
}

// TestInfusionLabelQueryRejectsInvalidPageAndEncounter 验证输液标签查询页面的预期行为、异常边界和回归约束。
func TestInfusionLabelQueryRejectsInvalidPageAndEncounter(t *testing.T) {
	for _, target := range []string{"/?pageSize=101", "/?emgSeq=not-a-number", "/?pageNum=0"} {
		if _, err := infusionLabelQuery(httptest.NewRequest(http.MethodGet, target, nil)); err == nil {
			t.Fatalf("invalid query must fail: %s", target)
		}
	}
}
