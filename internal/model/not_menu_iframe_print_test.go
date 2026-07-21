package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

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
