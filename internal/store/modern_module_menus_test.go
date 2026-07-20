package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModernModuleMenuSeedExposesVue3EntryPoints(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "023_seed_modern_module_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'home/dashboard'",
		"'gradeforms'",
		"'basic-manage'",
		"'data/list'",
		"'grab-patient-list'",
		"'nursing'",
		"'personnel'",
		"'quality/indicators'",
		"'registration-edit/records'",
		"'observation-room'",
		"'doctor'",
		"views/emergency-homePage/homePage-index/index.vue",
		"views/menu-quota-quality/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("modern module menu seed is missing %q", required)
		}
	}
}

func TestEquipmentInventoryMenuPermissionRepairTargetsExistingRows(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "024_fix_equipment_inventory_menu_permission.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"pm.path = 'basic-device-manage'",
		"pm.component = 'views/menu-manage-basic/basic-device-manage/index.vue'",
		"pm.module_code = 'BASIC_DEVICE'",
		"CONCAT(pm.project_id, ':BASIC_DEVICE:0000')",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("equipment menu permission repair is missing %q", required)
		}
	}
}
