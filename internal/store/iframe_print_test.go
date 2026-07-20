package store

import (
	"context"
	"testing"
)

func TestIframePrintCapabilityIsExplicitlyUnavailable(t *testing.T) {
	capability := (&Store{}).IframePrintCapability(context.Background(), 12)
	if capability.ModuleCode != "NOT_MENU_IFRAME_PRINT" || capability.SourcePrefix != "not-menu-iframe-print" || capability.TableName != "emis_not_menu_iframe_print" {
		t.Fatalf("unexpected iframe print metadata: %+v", capability)
	}
	if capability.Status != "MODULE_UNAVAILABLE" || capability.ServerDataContract || capability.PayloadSource != "parent_window_dom" {
		t.Fatalf("iframe print must remain an explicit client-owned boundary: %+v", capability)
	}
}
