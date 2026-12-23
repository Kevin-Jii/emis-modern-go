// Package patientapi 提供患者域 HTTP 接口的自动化测试。
//
// 文件名称：inspect_item_catalog_test.go
// 功能说明：验证基础管理检查检验项目在缺少本地目录契约时不会把患者检查结果当成项目目录。
package patientapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/docs"
)

// TestInspectItemCatalogHasNoReviewedREST 验证检查检验项目目录在缺少本地契约时不会注册推断路由。
func TestInspectItemCatalogHasNoReviewedREST(t *testing.T) {
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", New(nil, nil, nil, nil, nil, nil, nil).RegisterProjectRoutes)
	paths := make([]string, 0)
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method != "" {
			paths = append(paths, route)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, "\n")
	if !strings.Contains(joined, "/patients/{emgSeq}/exam-results") {
		t.Fatal("patient routes must keep exam-results as a patient result query")
	}
	for _, blocked := range []string{
		"/inspect-items",
		"/inspection-items",
		"/exam-items",
		"/lab-items",
		"/examination-items",
		"/laboratory-items",
		"/basic-manage-project",
		"/inspect-item-catalog",
		"/exam-item-catalog",
	} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("patient routes must not invent blocked inspect item catalog path %s", blocked)
		}
	}

	openapi := string(docs.OpenAPI)
	for _, blocked := range []string{
		"/inspect-items",
		"/inspection-items",
		"/exam-items",
		"/lab-items",
		"/examination-items",
		"/laboratory-items",
		"/basic-manage-project",
		"/inspect-item-catalog",
		"BASIC_INSPECT",
		"INSPECT_ITEM",
	} {
		if strings.Contains(openapi, blocked) {
			t.Fatalf("openapi must not invent blocked inspect item catalog contract %s", blocked)
		}
	}
}
