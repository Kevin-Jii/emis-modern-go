// Package workstationapi 提供工作站域 HTTP 接口的自动化测试。
//
// 文件名称：inspect_item_catalog_test.go
// 功能说明：验证护士检验查询和医生医嘱目录不能当作基础管理检查检验项目目录。
package workstationapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
)

// TestInspectItemCatalogIsNotWorkstationRecordOrOrderCatalog 验证工作站现有检验记录和医嘱目录不是检查检验项目维护契约。
func TestInspectItemCatalogIsNotWorkstationRecordOrOrderCatalog(t *testing.T) {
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
	if !strings.Contains(joined, "/nurse-workstation/records/{resource}") {
		t.Fatal("nurse workstation must keep inspections as a patient record resource")
	}
	if !strings.Contains(joined, "/doctor-workstation/order-entry/items") {
		t.Fatal("doctor workstation must keep order-entry items as an order catalog")
	}
	for _, blocked := range []string{
		"/inspect-items",
		"/inspection-items",
		"/exam-items",
		"/lab-items",
		"/basic-manage-project",
		"/inspect-item-catalog",
	} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("workstation routes must not invent blocked inspect item catalog path %s", blocked)
		}
	}

	foundInspections := false
	for _, resource := range model.NurseWorkstationResources {
		if resource == model.NurseResourceInspections {
			foundInspections = true
			break
		}
	}
	if !foundInspections {
		t.Fatal("nurse workstation resources must keep inspections as patient records")
	}
}
