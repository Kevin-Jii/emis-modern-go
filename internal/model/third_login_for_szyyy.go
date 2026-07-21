package model

// ThirdLoginForSzyyyEntry is intentionally empty. Identity comes from the
// authenticated server session; hospital and target selection require
// server-owned allowlists. The browser is not allowed to assert any of them.
type ThirdLoginForSzyyyEntry struct{}

// ThirdLoginForSzyyyAvailability describes the fail-closed migration boundary.
// Empty allowlists are intentional and mean that no entry can be issued.
type ThirdLoginForSzyyyAvailability struct {
	ProjectID                         int64    `json:"projectId"`
	ModuleCode                        string   `json:"moduleCode"`
	SourcePrefix                      string   `json:"sourcePrefix"`
	LegacyRoute                       string   `json:"legacyRoute"`
	Status                            string   `json:"status"`
	ErrorCode                         string   `json:"errorCode"`
	Reason                            string   `json:"reason"`
	IdentitySource                    string   `json:"identitySource"`
	ClientIdentityAccepted            bool     `json:"clientIdentityAccepted"`
	ExternalIdentityAdapterConfigured bool     `json:"externalIdentityAdapterConfigured"`
	AllowedHospitalCodes              []string `json:"allowedHospitalCodes"`
	AllowedTargets                    []string `json:"allowedTargets"`
	MissingContracts                  []string `json:"missingContracts"`
}
