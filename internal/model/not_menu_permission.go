package model

// NotMenuPermissionAvailability describes the verified migration boundary for
// the legacy hidden permission bridge. It never contains menus, permissions,
// a redirect target, or identity values copied from the legacy query string.
type NotMenuPermissionAvailability struct {
	ProjectID                        int64    `json:"projectId,omitempty"`
	ModuleCode                       string   `json:"moduleCode"`
	SourcePrefix                     string   `json:"sourcePrefix"`
	TableName                        string   `json:"tableName"`
	LegacyRoute                      string   `json:"legacyRoute"`
	CapabilityScope                  string   `json:"capabilityScope"`
	Status                           string   `json:"status"`
	ErrorCode                        string   `json:"errorCode"`
	AuthenticationRequired           bool     `json:"authenticationRequired"`
	ProjectAccessRequired            bool     `json:"projectAccessRequired"`
	BusinessAuthorizationEstablished bool     `json:"businessAuthorizationEstablished"`
	RedirectSupported                bool     `json:"redirectSupported"`
	LegacyQueryContextTrusted        bool     `json:"legacyQueryContextTrusted"`
	LegacyClientBehavior             []string `json:"legacyClientBehavior"`
	MissingContracts                 []string `json:"missingContracts"`
	Message                          string   `json:"message"`
}
