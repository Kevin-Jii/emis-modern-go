package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"emis-unified-go/internal/model"
)

const (
	ThirdLoginForSzyyyModuleCode   = "THIRD_LOGIN_FOR_SZYYY"
	ThirdLoginForSzyyyActionCode   = "ENTRY"
	ThirdLoginForSzyyySourcePrefix = "third-login-for-szyyy"
	ThirdLoginForSzyyyLegacyRoute  = "/thirdLoginForSyzyy"
)

const (
	ThirdLoginForSzyyyAuditAuthenticationDenied = "authentication_denied"
	ThirdLoginForSzyyyAuditProjectDenied        = "project_access_denied"
	ThirdLoginForSzyyyAuditPermissionDenied     = "permission_denied"
	ThirdLoginForSzyyyAuditPayloadRejected      = "payload_rejected"
	ThirdLoginForSzyyyAuditAvailabilityFailed   = "availability_failed"
	ThirdLoginForSzyyyAuditContractUnavailable  = "contract_unavailable"
)

var (
	errThirdLoginForSzyyyAuditStoreUnavailable = errors.New("third login for szyyy audit store unavailable")
	thirdLoginForSzyyyMissingContracts         = [...]string{
		"verified_external_identity_adapter",
		"project_scoped_hospital_allowlist",
		"allowlisted_target_system_mapping",
		"verified_suzhou_municipal_hospital_contract",
	}
	thirdLoginForSzyyyAuditOutcomes = map[string]struct{}{
		ThirdLoginForSzyyyAuditAuthenticationDenied: {},
		ThirdLoginForSzyyyAuditProjectDenied:        {},
		ThirdLoginForSzyyyAuditPermissionDenied:     {},
		ThirdLoginForSzyyyAuditPayloadRejected:      {},
		ThirdLoginForSzyyyAuditAvailabilityFailed:   {},
		ThirdLoginForSzyyyAuditContractUnavailable:  {},
	}
)

type ThirdLoginForSzyyyAuditEvent struct {
	ProjectID int64
	Outcome   string
	Method    string
	Path      string
	IP        string
}

// ThirdLoginForSzyyyAvailability returns only capability metadata. The old
// source proves a password login for Shangyu Traditional Chinese Medicine
// Hospital, not a verifiable Suzhou Municipal Hospital identity assertion.
func (s *Store) ThirdLoginForSzyyyAvailability(_ context.Context, projectID int64) (model.ThirdLoginForSzyyyAvailability, error) {
	if projectID <= 0 {
		return model.ThirdLoginForSzyyyAvailability{}, fmt.Errorf("invalid project id")
	}
	missingContracts := make([]string, len(thirdLoginForSzyyyMissingContracts))
	copy(missingContracts, thirdLoginForSzyyyMissingContracts[:])
	return model.ThirdLoginForSzyyyAvailability{
		ProjectID:                         projectID,
		ModuleCode:                        ThirdLoginForSzyyyModuleCode,
		SourcePrefix:                      ThirdLoginForSzyyySourcePrefix,
		LegacyRoute:                       ThirdLoginForSzyyyLegacyRoute,
		Status:                            "unavailable",
		ErrorCode:                         "NOT_IMPLEMENTED",
		Reason:                            "旧项目证据指向上虞中医院账号密码流程，与宿州市立医院不一致；外部身份、医院白名单和目标系统契约均未验证",
		IdentitySource:                    "authenticated_session",
		ClientIdentityAccepted:            false,
		ExternalIdentityAdapterConfigured: false,
		AllowedHospitalCodes:              []string{},
		AllowedTargets:                    []string{},
		MissingContracts:                  missingContracts,
	}, nil
}

// WriteThirdLoginForSzyyyAudit records no request values. Identity remains in
// the standard audit columns and no credential, patient, hospital, or target
// claim can leak from the rejected request body into persistent storage.
func (s *Store) WriteThirdLoginForSzyyyAudit(ctx context.Context, user model.User, event ThirdLoginForSzyyyAuditEvent) error {
	if s == nil || s.db == nil {
		return errThirdLoginForSzyyyAuditStoreUnavailable
	}
	return writeThirdLoginForSzyyyAudit(ctx, s.db, user, event)
}

func writeThirdLoginForSzyyyAudit(ctx context.Context, executor sqlExecutor, user model.User, event ThirdLoginForSzyyyAuditEvent) error {
	if event.ProjectID <= 0 {
		return fmt.Errorf("invalid third login for szyyy audit project id")
	}
	if _, ok := thirdLoginForSzyyyAuditOutcomes[event.Outcome]; !ok {
		return fmt.Errorf("invalid third login for szyyy audit outcome")
	}
	if event.Method != http.MethodPost {
		return fmt.Errorf("invalid third login for szyyy audit method")
	}
	detail, err := json.Marshal(map[string]any{
		"projectId":                event.ProjectID,
		"outcome":                  event.Outcome,
		"identitySource":           "authenticated_session",
		"clientIdentityAccepted":   false,
		"hospitalAllowlistMatched": false,
		"targetAllowlistMatched":   false,
		"credentialProduced":       false,
		"patientDataReturned":      false,
		"entryReturned":            false,
	})
	if err != nil {
		return fmt.Errorf("encode third login for szyyy audit: %w", err)
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, ThirdLoginForSzyyyModuleCode, event.Outcome,
		event.Method, event.Path, event.IP, detail)
	if err != nil {
		return fmt.Errorf("write third login for szyyy audit: %w", err)
	}
	return nil
}
