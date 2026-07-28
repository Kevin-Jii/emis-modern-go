// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：iframe_print_test.go
// 功能说明：验证内嵌页面打印的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"testing"
)

// TestIframePrintCapabilityIsExplicitlyUnavailable 验证内嵌页面打印能力状态不可用状态的预期行为、异常边界和回归约束。
func TestIframePrintCapabilityIsExplicitlyUnavailable(t *testing.T) {
	capability := (&Store{}).IframePrintCapability(context.Background(), 12)
	if capability.ModuleCode != "NOT_MENU_IFRAME_PRINT" || capability.SourcePrefix != "not-menu-iframe-print" || capability.TableName != "emis_not_menu_iframe_print" {
		t.Fatalf("unexpected iframe print metadata: %+v", capability)
	}
	if capability.Status != "MODULE_UNAVAILABLE" || capability.ServerDataContract || capability.PayloadSource != "parent_window_dom" {
		t.Fatalf("iframe print must remain an explicit client-owned boundary: %+v", capability)
	}
}
