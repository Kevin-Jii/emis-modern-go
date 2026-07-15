// Package triage implements project-scoped pre-triage configuration use cases.
package triage

import (
	"context"
	"errors"
	"sort"
	"strings"

	"emis-unified-go/internal/model"
)

const maxTimeoutMinutes = 24 * 60

var (
	// ErrInvalidTimeoutRules indicates a malformed, duplicate, or empty rule batch.
	ErrInvalidTimeoutRules = errors.New("分诊超时规则无效")
	levelNames             = map[string]string{
		"0": "一级",
		"1": "二级",
		"2": "三级",
		"3": "四级a",
		"4": "四级b",
	}
)

// TimeoutRule is one project-wide triage-level timeout. Department and owner
// fields record where the rule originated but do not create per-department copies.
type TimeoutRule struct {
	ID              int64  `json:"id"`
	ProjectID       int64  `json:"projectId"`
	TriageLevelCode string `json:"triageLevelCode"`
	TriageLevelName string `json:"triageLevelName"`
	TimeoutMinutes  *int   `json:"timeoutMinutes"`
	DepartmentID    int64  `json:"departmentId"`
	OwnerUserID     int64  `json:"ownerUserId"`
	Status          string `json:"status"`
	Version         int64  `json:"version"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// TimeoutRuleInput is the writable portion of a timeout rule. Project,
// ownership, status, timestamps, and canonical level names are server-owned.
type TimeoutRuleInput struct {
	TriageLevelCode string `json:"triageLevelCode"`
	TimeoutMinutes  *int   `json:"timeoutMinutes"`
	Version         int64  `json:"version"`
}

// AuditEvent contains immutable request context persisted with a rule batch.
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository is the MySQL boundary required by the triage service. Put must
// commit every supplied level and the audit event in one transaction.
type Repository interface {
	ListTriageTimeoutRules(context.Context, int64) ([]TimeoutRule, error)
	PutTriageTimeoutRulesAudited(context.Context, int64, model.User, []TimeoutRuleInput, AuditEvent) ([]TimeoutRule, error)
}

// Service validates project-level triage rules and coordinates persistence.
// It performs no external-system calls and does not open database transactions.
type Service struct {
	repository Repository
}

// NewService creates a triage service using the supplied repository.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List returns all active timeout rules for one project in triage-level order.
func (s *Service) List(ctx context.Context, projectID int64) ([]TimeoutRule, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return nil, ErrInvalidTimeoutRules
	}
	return s.repository.ListTriageTimeoutRules(ctx, projectID)
}

// Put validates and atomically creates or updates the supplied rule levels.
// A version of zero creates a missing level; positive versions use optimistic locking.
func (s *Service) Put(ctx context.Context, projectID int64, user model.User, inputs []TimeoutRuleInput, event AuditEvent) ([]TimeoutRule, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return nil, ErrInvalidTimeoutRules
	}
	normalized, err := normalizeTimeoutRules(inputs)
	if err != nil {
		return nil, err
	}
	return s.repository.PutTriageTimeoutRulesAudited(ctx, projectID, user, normalized, event)
}

func normalizeTimeoutRules(inputs []TimeoutRuleInput) ([]TimeoutRuleInput, error) {
	if len(inputs) == 0 || len(inputs) > len(levelNames) {
		return nil, ErrInvalidTimeoutRules
	}
	seen := make(map[string]struct{}, len(inputs))
	hasConfiguredTimeout := false
	normalized := make([]TimeoutRuleInput, 0, len(inputs))
	for _, input := range inputs {
		input.TriageLevelCode = strings.TrimSpace(input.TriageLevelCode)
		if _, known := levelNames[input.TriageLevelCode]; !known || input.Version < 0 {
			return nil, ErrInvalidTimeoutRules
		}
		if _, duplicate := seen[input.TriageLevelCode]; duplicate {
			return nil, ErrInvalidTimeoutRules
		}
		seen[input.TriageLevelCode] = struct{}{}
		if input.TimeoutMinutes != nil {
			if *input.TimeoutMinutes <= 0 || *input.TimeoutMinutes > maxTimeoutMinutes {
				return nil, ErrInvalidTimeoutRules
			}
			hasConfiguredTimeout = true
		}
		normalized = append(normalized, input)
	}
	if !hasConfiguredTimeout {
		return nil, ErrInvalidTimeoutRules
	}
	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i].TriageLevelCode < normalized[j].TriageLevelCode
	})
	return normalized, nil
}

// LevelName returns the canonical Chinese label for a supported level code.
func LevelName(code string) (string, bool) {
	name, ok := levelNames[code]
	return name, ok
}
