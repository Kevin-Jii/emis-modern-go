// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：basic_manage_material_contract_test.go
// 功能说明：核对物资管理缺少本地表、权限和 REST 契约，防止把邻近资源误当成已迁移接口。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-12-23 09:40:00 +0800
package httpapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/docs"
)

// TestBasicManageMaterialHasNoReviewedContract 验证物资管理在缺少本地契约时不会注册推断路由或表。
func TestBasicManageMaterialHasNoReviewedContract(t *testing.T) {
	server := &Server{}
	joinedRoutes := strings.Join(collectMaterialReviewRoutes(server), "\n")
	for _, required := range []string{
		"/equipment/devices",
		"/base-data",
	} {
		if !strings.Contains(joinedRoutes, required) {
			t.Fatalf("reviewed neighboring routes are missing %s", required)
		}
	}
	for _, blocked := range []string{
		"/materials",
		"/material",
		"/supplies",
		"/supply-items",
		"/basic-manage-material",
		"/inventories",
		"/inventory-items",
	} {
		if strings.Contains(joinedRoutes, blocked) {
			t.Fatalf("project routes must not invent blocked material path %s", blocked)
		}
	}

	openapi := string(docs.OpenAPI)
	for _, required := range []string{
		"/v1/projects/{projectId}/equipment/devices",
		"/v1/admin/{resource}",
	} {
		if !strings.Contains(openapi, required) {
			t.Fatalf("openapi is missing neighboring contract %s", required)
		}
	}
	for _, blocked := range []string{
		"/materials",
		"/material-items",
		"/supplies",
		"/supply-items",
		"/basic-manage-material",
		"BASIC_MATERIAL",
	} {
		if strings.Contains(openapi, blocked) {
			t.Fatalf("openapi must not invent blocked material contract %s", blocked)
		}
	}

	assertMaterialTablesAbsent(t)
	assertMaterialModelsAbsent(t)
	assertLegacyMaterialRouteIsPageOnly(t)
}

func collectMaterialReviewRoutes(server *Server) []string {
	paths := make([]string, 0)
	for _, profile := range []Profile{ProfilePlatform, ProfileEmergency, ProfileFirstAid, ProfileForms} {
		for _, pattern := range profileProjectPatterns(server, profile) {
			paths = append(paths, pattern.method+" "+pattern.pattern)
		}
	}
	return paths
}

func assertMaterialTablesAbsent(t *testing.T) {
	t.Helper()
	foundMedications := false
	foundEquipment := false
	err := filepath.Walk(filepath.Join("..", "..", "migrations"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".sql") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sqlText := strings.ToLower(string(content))
		if strings.Contains(sqlText, "create table if not exists medications") {
			foundMedications = true
		}
		if strings.Contains(sqlText, "create table if not exists equipment_devices") {
			foundEquipment = true
		}
		for _, blocked := range []string{
			"create table if not exists materials",
			"create table if not exists material_items",
			"create table if not exists material_catalog",
			"create table if not exists supplies",
			"create table if not exists supply_items",
			"create table if not exists basic_materials",
			"create table if not exists inventory_materials",
		} {
			if strings.Contains(sqlText, blocked) {
				t.Fatalf("%s unexpectedly defines %s", path, blocked)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !foundMedications {
		t.Fatal("medications table must remain the neighboring drug catalog, not a material substitute")
	}
	if !foundEquipment {
		t.Fatal("equipment_devices table must remain the neighboring device catalog, not a material substitute")
	}
}

func assertMaterialModelsAbsent(t *testing.T) {
	t.Helper()
	err := filepath.Walk(filepath.Join("..", "model"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		modelText := string(content)
		for _, blocked := range []string{
			"BASIC_MATERIAL",
			"MaterialManagement",
			"BasicMaterial",
			"MaterialCatalog",
		} {
			if strings.Contains(modelText, blocked) {
				t.Fatalf("%s must not invent blocked material contract %s", path, blocked)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func assertLegacyMaterialRouteIsPageOnly(t *testing.T) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "002_emis_routes.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	if !strings.Contains(sqlText, "basic-manage-material/index.vue") {
		t.Fatal("legacy route registry must keep the material management page path")
	}
	if strings.Contains(strings.ToLower(sqlText), "/emis/") {
		t.Fatal("legacy material route registry must not be treated as a migrated REST contract")
	}
}
