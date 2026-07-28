// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_menu_iframe_test.go
// 功能说明：验证非菜单内嵌页面的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNotMenuIframeMigrationKeepsMetadataAndDoesNotInventTargetColumns 验证非菜单内嵌页面数据库迁移元数据的预期行为、异常边界和回归约束。
func TestNotMenuIframeMigrationKeepsMetadataAndDoesNotInventTargetColumns(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "019_not_menu_iframe_contract.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{"emis_module", "not_menu_iframe", "not-menu-iframe", "emis_not_menu_iframe", "emis_route"} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("iframe migration is missing %q", required)
		}
	}
	if strings.Contains(strings.ToLower(sqlText), "target_url") || strings.Contains(strings.ToLower(sqlText), "iframe_url") {
		t.Fatal("iframe migration must not invent a target URL column")
	}
}

// TestNotMenuIframeAvailabilityIsExplicitlyUnavailable 验证非菜单内嵌页面不可用状态的预期行为、异常边界和回归约束。
func TestNotMenuIframeAvailabilityIsExplicitlyUnavailable(t *testing.T) {
	availability, err := (&Store{}).NotMenuIframeAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.ModuleCode != NotMenuIframeModuleCode || availability.Status != "UNAVAILABLE" {
		t.Fatalf("unexpected iframe availability: %+v", availability)
	}
	if availability.Reason == "" {
		t.Fatal("unavailable boundary must explain the blocking contract")
	}
	if availability.TargetConfigured || len(availability.MissingContracts) != 4 {
		t.Fatalf("unavailable boundary must list every blocking contract: %+v", availability)
	}
	wanted := map[string]bool{
		"project_scoped_persisted_target": false,
		"verified_project_menu_ownership": false,
		"allowed_url_schemes":             false,
		"allowed_target_hosts":            false,
	}
	for _, contract := range availability.MissingContracts {
		if _, exists := wanted[contract]; exists {
			wanted[contract] = true
		}
	}
	for contract, found := range wanted {
		if !found {
			t.Fatalf("unavailable boundary did not identify %q", contract)
		}
	}
	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "targetUrl") {
		t.Fatalf("unavailable payload must not expose an iframe target: %s", encoded)
	}
}

// TestUnavailableNotMenuIframeContractReturnsIndependentEvidence 验证不可用状态非菜单内嵌页面契约的预期行为、异常边界和回归约束。
func TestUnavailableNotMenuIframeContractReturnsIndependentEvidence(t *testing.T) {
	first := UnavailableNotMenuIframeContract(101)
	first.MissingContracts[0] = "mutated"
	second := UnavailableNotMenuIframeContract(202)
	if second.ProjectID != 202 || second.MissingContracts[0] != "project_scoped_persisted_target" {
		t.Fatalf("contract evidence leaked across projects or callers: %+v", second)
	}
}
