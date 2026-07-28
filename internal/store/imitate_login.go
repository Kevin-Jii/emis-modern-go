// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：imitate_login.go
// 功能说明：负责模拟登录相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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
	ImitateLoginModuleCode   = "IMITATE_LOGIN"
	ImitateLoginActionCode   = "ENTRY"
	ImitateLoginSourcePrefix = "not-menu-imitate-login"
	ImitateLoginTableName    = "emis_not_menu_imitate_login"
)

const (
	ImitateLoginAuditAuthenticationDenied = "authentication_denied"
	ImitateLoginAuditProjectDenied        = "project_access_denied"
	ImitateLoginAuditPermissionDenied     = "permission_denied"
	ImitateLoginAuditPayloadRejected      = "payload_rejected"
	ImitateLoginAuditIdentityMismatch     = "identity_mismatch"
	ImitateLoginAuditAvailabilityFailed   = "availability_failed"
	ImitateLoginAuditContractUnavailable  = "contract_unavailable"
)

var (
	errImitateLoginAuditStoreUnavailable = errors.New("imitate login audit store unavailable")
	imitateLoginMissingContracts         = [...]string{
		"verified_external_identity_assertion",
		"project_scoped_patient_resolution",
		"allowlisted_target_route_mapping",
	}
	imitateLoginAuditOutcomes = map[string]struct{}{
		ImitateLoginAuditAuthenticationDenied: {},
		ImitateLoginAuditProjectDenied:        {},
		ImitateLoginAuditPermissionDenied:     {},
		ImitateLoginAuditPayloadRejected:      {},
		ImitateLoginAuditIdentityMismatch:     {},
		ImitateLoginAuditAvailabilityFailed:   {},
		ImitateLoginAuditContractUnavailable:  {},
	}
)

type ImitateLoginAuditEvent struct {
	ProjectID int64
	Outcome   string
	Method    string
	Path      string
	IP        string
}

// ImitateLoginAvailability 执行模拟登录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ImitateLoginAvailability(_ context.Context, projectID int64) (model.ImitateLoginAvailability, error) {
	if projectID <= 0 {
		return model.ImitateLoginAvailability{}, fmt.Errorf("invalid project id")
	}
	missingContracts := make([]string, len(imitateLoginMissingContracts))
	copy(missingContracts, imitateLoginMissingContracts[:])
	return model.ImitateLoginAvailability{
		ProjectID:        projectID,
		ModuleCode:       ImitateLoginModuleCode,
		SourcePrefix:     ImitateLoginSourcePrefix,
		TableName:        ImitateLoginTableName,
		Status:           "unavailable",
		ErrorCode:        "NOT_IMPLEMENTED",
		Reason:           "外部身份断言、项目内患者解析和目标业务路由契约尚未完成验证",
		MissingContracts: missingContracts,
	}, nil
}

// WriteImitateLoginAudit 写入模拟登录审计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) WriteImitateLoginAudit(ctx context.Context, user model.User, event ImitateLoginAuditEvent) error {
	if s == nil || s.db == nil {
		return errImitateLoginAuditStoreUnavailable
	}
	return writeImitateLoginAudit(ctx, s.db, user, event)
}

// writeImitateLoginAudit 写入模拟登录审计，并保持调用方约定的输入、输出和错误边界。
func writeImitateLoginAudit(ctx context.Context, executor sqlExecutor, user model.User, event ImitateLoginAuditEvent) error {
	if event.ProjectID <= 0 {
		return fmt.Errorf("invalid imitate login audit project id")
	}
	if _, ok := imitateLoginAuditOutcomes[event.Outcome]; !ok {
		return fmt.Errorf("invalid imitate login audit outcome")
	}
	if event.Method != http.MethodPost {
		return fmt.Errorf("invalid imitate login audit method")
	}
	detail, err := json.Marshal(map[string]any{
		"projectId":             event.ProjectID,
		"outcome":               event.Outcome,
		"credentialProduced":    false,
		"patientDataReturned":   false,
		"targetAddressReturned": false,
	})
	if err != nil {
		return fmt.Errorf("encode imitate login audit: %w", err)
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, ImitateLoginModuleCode, event.Outcome,
		event.Method, event.Path, event.IP, detail)
	if err != nil {
		return fmt.Errorf("write imitate login audit: %w", err)
	}
	return nil
}
