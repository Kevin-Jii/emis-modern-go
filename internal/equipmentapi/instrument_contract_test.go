// Package equipmentapi 验证仪器维护与仪器护理在缺少本地契约时不会注册推断路由。
//
// 文件名称：instrument_contract_test.go
// 功能说明：确认设备 REST 与 OpenAPI 不把仪器页伪装成已迁移契约。
package equipmentapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/docs"
)

// TestInstrumentPagesHaveNoReviewedREST 验证仪器维护与仪器护理没有可复用的项目级 REST。
func TestInstrumentPagesHaveNoReviewedREST(t *testing.T) {
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", New(nil, nil, nil).RegisterProjectRoutes)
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
	for _, required := range []string{
		"/equipment/devices",
		"/equipment/loans",
		"/equipment/repairs",
	} {
		if !strings.Contains(joined, required) {
			t.Fatalf("equipment routes are missing %s", required)
		}
	}
	for _, blocked := range []string{
		"/instruments",
		"/instrument-maintenance",
		"/instrument-nursing",
		"/equipment/instruments",
		"/basic-instruments",
	} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("equipment routes must not invent blocked path %s", blocked)
		}
	}

	openapi := string(docs.OpenAPI)
	if !strings.Contains(openapi, "/v1/projects/{projectId}/equipment/devices") {
		t.Fatal("openapi must keep the reviewed equipment device contract")
	}
	for _, blocked := range []string{
		"/instruments",
		"/instrument-maintenance",
		"/instrument-nursing",
		"/equipment/instruments",
		"InstrumentMaintenance",
		"InstrumentNursing",
	} {
		if strings.Contains(openapi, blocked) {
			t.Fatalf("openapi must not invent blocked contract %s", blocked)
		}
	}
}
