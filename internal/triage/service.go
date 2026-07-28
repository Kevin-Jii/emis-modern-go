// Package triage（分诊）提供分诊规则、群伤事件、协同成员和提醒业务编排能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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
	// ErrInvalidTimeoutRules 定义相关超时使用的固定值或共享状态。
	ErrInvalidTimeoutRules = errors.New("分诊超时规则无效")
	levelNames             = map[string]string{
		"0": "一级",
		"1": "二级",
		"2": "三级",
		"3": "四级a",
		"4": "四级b",
	}
)

// TimeoutRule 定义超时规则使用的数据结构。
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

// TimeoutRuleInput 定义超时规则输入使用的数据结构。
type TimeoutRuleInput struct {
	TriageLevelCode string `json:"triageLevelCode"`
	TimeoutMinutes  *int   `json:"timeoutMinutes"`
	Version         int64  `json:"version"`
}

// AuditEvent 定义审计事件使用的数据结构。
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository 定义相关使用的接口契约。
type Repository interface {
	ListTriageTimeoutRules(context.Context, int64) ([]TimeoutRule, error)
	PutTriageTimeoutRulesAudited(context.Context, int64, model.User, []TimeoutRuleInput, AuditEvent) ([]TimeoutRule, error)
}

// Service 定义服务使用的数据结构。
type Service struct {
	repository Repository
}

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List 校验项目与仓储依赖后查询当前项目的分诊超时规则。
func (s *Service) List(ctx context.Context, projectID int64) ([]TimeoutRule, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return nil, ErrInvalidTimeoutRules
	}
	return s.repository.ListTriageTimeoutRules(ctx, projectID)
}

// Put 校验并规范化整组分诊超时规则，再通过带审计的仓储操作原子替换项目配置。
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

// normalizeTimeoutRules 归一化超时规则，并保持调用方约定的输入、输出和错误边界。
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

// LevelName 根据规范化后的分诊等级编码返回中文名称，并用布尔值标识编码是否受支持。
func LevelName(code string) (string, bool) {
	name, ok := levelNames[code]
	return name, ok
}
