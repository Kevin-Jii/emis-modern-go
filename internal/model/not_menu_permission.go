package model

// NotMenuPermissionAvailability describes the migration boundary for the
// legacy hidden permission bridge. It contains capability metadata only; it
// is not a substitute for the legacy platform menu payload.
type NotMenuPermissionAvailability struct {
	ModuleCode   string `json:"moduleCode"`
	SourcePrefix string `json:"sourcePrefix"`
	TableName    string `json:"tableName"`
	LegacyRoute  string `json:"legacyRoute"`
	Status       string `json:"status"`
	ErrorCode    string `json:"errorCode"`
	Message      string `json:"message"`
}
