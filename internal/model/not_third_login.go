package model

import (
	"errors"
	"fmt"
)

const (
	NotThirdLoginOutcomeAuthenticationDenied = "authentication_denied"
	NotThirdLoginOutcomePermissionDenied     = "permission_denied"
	NotThirdLoginOutcomeValidationRejected   = "validation_rejected"
	NotThirdLoginOutcomeContractUnavailable  = "contract_unavailable"
	NotThirdLoginOutcomeRuntimeUnavailable   = "runtime_unavailable"
)

// NotThirdLoginContractStatus is evidence for the deliberately unavailable
// entry contract. It contains no identity, credential, patient, or target URL.
type NotThirdLoginContractStatus struct {
	ProjectID                         int64    `json:"projectId"`
	ModuleCode                        string   `json:"moduleCode"`
	SourcePrefix                      string   `json:"sourcePrefix"`
	TableName                         string   `json:"tableName"`
	LegacyRoute                       string   `json:"legacyRoute"`
	Status                            string   `json:"status"`
	ErrorCode                         string   `json:"errorCode"`
	IdentitySource                    string   `json:"identitySource"`
	TargetSource                      string   `json:"targetSource"`
	ExternalIdentityAdapterConfigured bool     `json:"externalIdentityAdapterConfigured"`
	TargetAllowlistConfigured         bool     `json:"targetAllowlistConfigured"`
	EntryReturned                     bool     `json:"entryReturned"`
	MissingContracts                  []string `json:"missingContracts"`
	Reason                            string   `json:"reason"`
}

// ValidateNotThirdLoginClientFields rejects every client-supplied field. The
// authenticated session is the only identity source and the project path is
// the only target selector until a signed external assertion contract exists.
func ValidateNotThirdLoginClientFields(fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	return errors.New("请求不得包含客户端身份、凭据、患者或跳转目标")
}

// NotThirdLoginAuditEvent records security outcomes without sensitive values.
type NotThirdLoginAuditEvent struct {
	ProjectID              int64  `json:"projectId"`
	Outcome                string `json:"outcome"`
	IdentitySource         string `json:"identitySource"`
	ClientIdentityAccepted bool   `json:"clientIdentityAccepted"`
	TargetReturned         bool   `json:"targetReturned"`
}

func (event NotThirdLoginAuditEvent) Validate() error {
	if event.ProjectID <= 0 {
		return errors.New("project is required")
	}
	switch event.Outcome {
	case NotThirdLoginOutcomeAuthenticationDenied,
		NotThirdLoginOutcomePermissionDenied,
		NotThirdLoginOutcomeValidationRejected,
		NotThirdLoginOutcomeContractUnavailable,
		NotThirdLoginOutcomeRuntimeUnavailable:
	default:
		return fmt.Errorf("unsupported not-third-login audit outcome %q", event.Outcome)
	}
	if event.IdentitySource != "authenticated_session" && event.IdentitySource != "none" {
		return errors.New("invalid identity source")
	}
	if event.ClientIdentityAccepted || event.TargetReturned {
		return errors.New("blocked not-third-login audit cannot accept client identity or return a target")
	}
	return nil
}
