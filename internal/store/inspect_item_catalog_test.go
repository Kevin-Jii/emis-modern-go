// Package store 提供平台存储层的自动化测试。
//
// 文件名称：inspect_item_catalog_test.go
// 功能说明：验证迁移和领域模型没有检查检验项目目录表或维护契约。
package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInspectItemCatalogHasNoLocalTables 验证检查检验项目没有可复用的本地目录表。
func TestInspectItemCatalogHasNoLocalTables(t *testing.T) {
	routeSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "002_emis_routes.sql"))
	if err != nil {
		t.Fatal(err)
	}
	routeText := string(routeSQL)
	for _, required := range []string{
		"basic-manage-project/index.vue",
		"basic-manage-project/addEdit/index.vue",
		"basic-manage-project/addEditPosition/index.vue",
		"basic-manage-project/jcInspectTab/index.vue",
		"basic-manage-project/jyInspectTab/index.vue",
	} {
		if !strings.Contains(routeText, required) {
			t.Fatalf("legacy route registry is missing %s", required)
		}
	}

	orderCatalogSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "070_doctor_order_entry.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(orderCatalogSQL), "item_kind IN ('SERVICE', 'TEXT')") {
		t.Fatal("doctor order catalog must stay limited to SERVICE and TEXT items")
	}

	nurseSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "025_nurse_workstation_resources.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nurseSQL), "'inspections'") {
		t.Fatal("nurse workstation records must keep inspections as a patient record type")
	}

	err = filepath.Walk(filepath.Join("..", "..", "migrations"), func(path string, info os.FileInfo, walkErr error) error {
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
		for _, blocked := range []string{
			"create table if not exists inspect_items",
			"create table if not exists inspection_items",
			"create table if not exists exam_items",
			"create table if not exists lab_items",
			"create table if not exists examination_items",
			"create table if not exists laboratory_items",
			"create table if not exists inspect_item_catalog",
			"create table if not exists exam_item_catalog",
			"create table inspect_items",
			"create table inspection_items",
			"create table exam_items",
			"create table lab_items",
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

	err = filepath.Walk(filepath.Join("..", "model"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".go") || strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		modelText := string(content)
		for _, blocked := range []string{
			"InspectItemCatalog",
			"InspectionItemCatalog",
			"ExamItemCatalog",
			"LabItemCatalog",
			"BASIC_INSPECT",
			"INSPECT_ITEM",
		} {
			if strings.Contains(modelText, blocked) {
				t.Fatalf("%s must not invent blocked inspect item catalog contract %s", path, blocked)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
