// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：modern_module_menus_test.go
// 功能说明：验证模块菜单的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestModernModuleMenuSeedExposesVue3EntryPoints 验证模块菜单条目的预期行为、异常边界和回归约束。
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

// TestEquipmentInventoryMenuPermissionRepairTargetsExistingRows 验证设备库存菜单权限维修的预期行为、异常边界和回归约束。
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

// TestDataListQualityGrabMenusRegisterVueComponents 验证数据列表、指标质量和抢救留观菜单切换到 Vue 3 组件键。
func TestDataListQualityGrabMenusRegisterVueComponents(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "093_data_list_quality_grab_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/data/list'",
		"'menu-data-list'",
		"'MENU_DATA_LIST'",
		"'/quality/indicators'",
		"'quota-quality'",
		"'MENU_QUOTA_QUALITY'",
		"'/grab-patient-list'",
		"'grab-observation-room'",
		"'PATIENT'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("data list quality grab menu migration is missing %q", required)
		}
	}
}

// TestDiseaseSurgeryDictionaryMenusRegisterVueComponents 验证疾病字典和手术字典菜单切换到 Vue 3 组件键。
func TestDiseaseSurgeryDictionaryMenusRegisterVueComponents(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "094_disease_surgery_dictionary_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/disease-dictionary'",
		"'disease-dictionary'",
		"'/surgery-dictionary'",
		"'surgery-dictionary'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("disease surgery dictionary menu migration is missing %q", required)
		}
	}
}

// TestMedicationAndBedMenusRegisterVueComponents 验证药品管理和床位管理菜单切换到 Vue 3 组件键。
func TestMedicationAndBedMenusRegisterVueComponents(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "095_medication_and_bed_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/medications'",
		"'medication-manage'",
		"'/basic-manage-bed'",
		"'basic-manage-bed'",
		"'MENU_ROOM_OBSERVATION'",
		"'views/menu-manage-basic/basic-manage-medical/index.vue'",
		"'views/menu-manage-basic/basic-manage-bed/index.vue'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("medication and bed menu migration is missing %q", required)
		}
	}
}

// TestKnowledgeBaseManageMenuRegistersVueComponent 验证知识库管理菜单切换到 Vue 3 组件键。
func TestKnowledgeBaseManageMenuRegistersVueComponent(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "096_knowledge_base_manage_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/knowledge-base'",
		"'knowledge-base-manage'",
		"'settings-knowledge-base'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("knowledge base manage menu migration is missing %q", required)
		}
	}
}

// TestPreTriageApplicationMenusRegisterVueComponents 验证预检分诊已迁移页面注册到应用菜单。
func TestPreTriageApplicationMenusRegisterVueComponents(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "097_pre_triage_application_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/pre-triage/patients'",
		"'pre-triage-patients'",
		"'/pre-triage/injury'",
		"'mass-casualty-events'",
		"'/pre-triage/grade'",
		"'triage-timeout-rules'",
		"'/pre-triage/greenway'",
		"'green-way-patients'",
		"'/pre-triage/reminder'",
		"'triage-timeout-reminders'",
		"'/pre-triage/equipment'",
		"'equipment-lease'",
		"'PRE_TRIAGE_INJURY'",
		"'PRE_TRIAGE_LEASE'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("pre-triage application menu migration is missing %q", required)
		}
	}
}

// TestRegistrationHomepageConsultationMenusRegisterVueComponents 验证挂号、首页和会诊菜单注册到应用中心。
func TestRegistrationHomepageConsultationMenusRegisterVueComponents(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "098_registration_homepage_consultation_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'registration'",
		"'/registration/general-patients'",
		"'registration-general-patients'",
		"'/registration/dog-injection'",
		"'registration-dog-injection'",
		"'/registration/triage-fever'",
		"'registration-fever'",
		"'/home/dashboard'",
		"'emergency-homepage'",
		"'/consultation-registration'",
		"'consultation-registration'",
		"'DOG_VACCINATION'",
		"'NOT_MENU_CONSULTATION_REG'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("registration homepage consultation menu migration is missing %q", required)
		}
	}
}
