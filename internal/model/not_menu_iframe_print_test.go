// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_menu_iframe_print_test.go
// 功能说明：验证非菜单内嵌页面打印的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestNotMenuIframePrintCapabilityDeclaresUnavailableContractsAndInputs 验证非菜单内嵌页面打印能力状态不可用状态契约输入的预期行为、异常边界和回归约束。
func TestNotMenuIframePrintCapabilityDeclaresUnavailableContractsAndInputs(t *testing.T) {
	payload, err := json.Marshal(IframePrintCapability{
		ModuleCode:         "NOT_MENU_IFRAME_PRINT",
		SourcePrefix:       "not-menu-iframe-print",
		TableName:          "emis_not_menu_iframe_print",
		Status:             "MODULE_UNAVAILABLE",
		PayloadSource:      "parent_window_dom",
		ServerDataContract: false,
		Message:            "unavailable",
	})
	if err != nil {
		t.Fatal(err)
	}

	var capability map[string]any
	if err := json.Unmarshal(payload, &capability); err != nil {
		t.Fatal(err)
	}
	wantMissingContracts := []any{
		"trusted_server_print_data_source",
		"versioned_server_print_template_contract",
		"trusted_server_print_execution_adapter",
	}
	if !reflect.DeepEqual(capability["missingContracts"], wantMissingContracts) {
		t.Fatalf("missing contracts must be explicit: %s", payload)
	}
	for _, field := range []string{"acceptsRemoteUrl", "acceptsHtml", "persistsHtml"} {
		value, exists := capability[field]
		if !exists || value != false {
			t.Fatalf("server print boundary must declare %s=false: %s", field, payload)
		}
	}
}
