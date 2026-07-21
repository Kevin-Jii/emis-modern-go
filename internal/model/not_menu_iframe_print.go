package model

import "encoding/json"

var notMenuIframePrintMissingContracts = [...]string{
	"trusted_server_print_data_source",
	"versioned_server_print_template_contract",
	"trusted_server_print_execution_adapter",
}

// MarshalJSON keeps the capability response explicit about what the server
// cannot safely provide. The legacy page owns its transient DOM payload; it is
// not an API input or a persisted medical document.
func (capability IframePrintCapability) MarshalJSON() ([]byte, error) {
	type capabilityJSON struct {
		ModuleCode         string   `json:"moduleCode"`
		SourcePrefix       string   `json:"sourcePrefix"`
		TableName          string   `json:"tableName"`
		Status             string   `json:"status"`
		PayloadSource      string   `json:"payloadSource"`
		ServerDataContract bool     `json:"serverDataContract"`
		Message            string   `json:"message"`
		MissingContracts   []string `json:"missingContracts"`
		AcceptsRemoteURL   bool     `json:"acceptsRemoteUrl"`
		AcceptsHTML        bool     `json:"acceptsHtml"`
		PersistsHTML       bool     `json:"persistsHtml"`
	}

	return json.Marshal(capabilityJSON{
		ModuleCode:         capability.ModuleCode,
		SourcePrefix:       capability.SourcePrefix,
		TableName:          capability.TableName,
		Status:             capability.Status,
		PayloadSource:      capability.PayloadSource,
		ServerDataContract: capability.ServerDataContract,
		Message:            capability.Message,
		MissingContracts:   append([]string(nil), notMenuIframePrintMissingContracts[:]...),
	})
}
