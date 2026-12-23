// Package equipmentstore 验证仪器维护与仪器护理没有可复用的本地表。
//
// 文件名称：instrument_contract_test.go
// 功能说明：确认设备台账表和旧路由登记都不能当作仪器页契约。
package equipmentstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInstrumentPagesHaveNoLocalTables 验证迁移中没有仪器专用表，且旧路由把仪器页与设备台账分开登记。
func TestInstrumentPagesHaveNoLocalTables(t *testing.T) {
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
		for _, blocked := range []string{
			"create table if not exists instruments",
			"create table if not exists instrument_devices",
			"create table if not exists instrument_maintenance",
			"create table if not exists instrument_nursing",
			"create table if not exists basic_instruments",
			"create table instruments",
			"create table instrument_maintenance",
			"create table instrument_nursing",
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

	equipmentSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "011_equipment_management.sql"))
	if err != nil {
		t.Fatal(err)
	}
	equipmentText := string(equipmentSQL)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS equipment_devices",
		"device_type_code",
		"device_no",
		"AVAILABLE",
		"LOANED",
		"REPAIRING",
	} {
		if !strings.Contains(equipmentText, required) {
			t.Fatalf("equipment ledger migration is missing %q", required)
		}
	}

	routeSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "002_emis_routes.sql"))
	if err != nil {
		t.Fatal(err)
	}
	routeText := string(routeSQL)
	for _, required := range []string{
		"src/views/menu-manage-basic/basic-device-manage/index.vue",
		"src/views/menu-manage-basic/basic-Instrument-maintenance/index.vue",
		"src/views/menu-manage-basic/basic-Instrument-nursing/index.vue",
		"src/views/menu-basic-manage/basic-Instrument-maintenance/index.vue",
	} {
		if !strings.Contains(routeText, required) {
			t.Fatalf("legacy route registry is missing %q", required)
		}
	}

	modelContent, err := os.ReadFile(filepath.Join("..", "equipment", "service.go"))
	if err != nil {
		t.Fatal(err)
	}
	modelText := string(modelContent)
	if !strings.Contains(modelText, "type Device struct") {
		t.Fatal("equipment model must keep the reviewed device ledger type")
	}
	for _, blocked := range []string{"InstrumentMaintenance", "InstrumentNursing", "type Instrument struct"} {
		if strings.Contains(modelText, blocked) {
			t.Fatalf("equipment model must not invent blocked contract %s", blocked)
		}
	}
}
