// Package triage（分诊）提供分诊规则、群伤事件、协同成员和提醒业务编排能力。
//
// 文件名称：coordination.go
// 功能说明：实现协同相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"

	"emis-unified-go/internal/model"
)

var (
	// ErrInvalidCoordination 定义相关协同使用的固定值或共享状态。
	ErrInvalidCoordination = errors.New("群伤协调记录字段无效")
	coordinationCode       = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
)

// MassCasualtyCoordination 定义群伤伤员协同使用的数据结构。
type MassCasualtyCoordination struct {
	ID                     int64    `json:"id"`
	ProjectID              int64    `json:"projectId"`
	EventID                int64    `json:"eventId"`
	ParticipantTypeCodes   []string `json:"participantTypeCodes"`
	ParticipantNames       string   `json:"participantNames"`
	ExistingIssues         string   `json:"existingIssues"`
	ImprovementSuggestions string   `json:"improvementSuggestions"`
	DepartmentID           int64    `json:"departmentId"`
	OwnerUserID            int64    `json:"ownerUserId"`
	Status                 string   `json:"status"`
	Version                int64    `json:"version"`
	CreatedAt              string   `json:"createdAt"`
	UpdatedAt              string   `json:"updatedAt"`
}

// MassCasualtyCoordinationInput 定义群伤伤员协同输入使用的数据结构。
type MassCasualtyCoordinationInput struct {
	ParticipantTypeCodes   []string `json:"participantTypeCodes"`
	ParticipantNames       string   `json:"participantNames"`
	ExistingIssues         string   `json:"existingIssues"`
	ImprovementSuggestions string   `json:"improvementSuggestions"`
	Version                int64    `json:"version"`
}

// CoordinationRepository 定义协同使用的接口契约。
type CoordinationRepository interface {
	ListMassCasualtyCoordinations(context.Context, int64, int64, model.User) ([]MassCasualtyCoordination, error)
	CreateMassCasualtyCoordinationAudited(context.Context, int64, int64, model.User, MassCasualtyCoordinationInput, AuditEvent) (MassCasualtyCoordination, error)
	UpdateMassCasualtyCoordinationAudited(context.Context, int64, int64, int64, model.User, MassCasualtyCoordinationInput, AuditEvent) (MassCasualtyCoordination, error)
	DeleteMassCasualtyCoordinationAudited(context.Context, int64, int64, int64, int64, model.User, AuditEvent) error
}

// CoordinationService 定义协同服务使用的数据结构。
type CoordinationService struct {
	repository CoordinationRepository
}

// NewCoordinationService 创建协同服务，并保持调用方约定的输入、输出和错误边界。
func NewCoordinationService(repository CoordinationRepository) *CoordinationService {
	return &CoordinationService{repository: repository}
}

// List 校验项目和事件标识后查询用户可访问的群伤协同记录。
func (s *CoordinationService) List(ctx context.Context, projectID, eventID int64, user model.User) ([]MassCasualtyCoordination, error) {
	if projectID <= 0 || eventID <= 0 || s == nil || s.repository == nil {
		return nil, ErrInvalidCoordination
	}
	return s.repository.ListMassCasualtyCoordinations(ctx, projectID, eventID, user)
}

// Create 清理并校验群伤协同输入，以初始版本创建记录并同步写入审计日志。
func (s *CoordinationService) Create(ctx context.Context, projectID, eventID int64, user model.User, input MassCasualtyCoordinationInput, event AuditEvent) (MassCasualtyCoordination, error) {
	if projectID <= 0 || eventID <= 0 || s == nil || s.repository == nil {
		return MassCasualtyCoordination{}, ErrInvalidCoordination
	}
	input.Version = 0
	if err := normalizeCoordinationInput(&input); err != nil {
		return MassCasualtyCoordination{}, err
	}
	return s.repository.CreateMassCasualtyCoordinationAudited(ctx, projectID, eventID, user, input, event)
}

// Update 校验记录标识、乐观锁版本和协同字段后更新群伤协同记录。
func (s *CoordinationService) Update(ctx context.Context, projectID, eventID, coordinationID int64, user model.User, input MassCasualtyCoordinationInput, event AuditEvent) (MassCasualtyCoordination, error) {
	if projectID <= 0 || eventID <= 0 || coordinationID <= 0 || input.Version <= 0 || s == nil || s.repository == nil {
		return MassCasualtyCoordination{}, ErrInvalidCoordination
	}
	if err := normalizeCoordinationInput(&input); err != nil {
		return MassCasualtyCoordination{}, err
	}
	return s.repository.UpdateMassCasualtyCoordinationAudited(ctx, projectID, eventID, coordinationID, user, input, event)
}

// Delete 按项目、事件、记录和版本删除群伤协同记录，并保留审计链路。
func (s *CoordinationService) Delete(ctx context.Context, projectID, eventID, coordinationID, version int64, user model.User, event AuditEvent) error {
	if projectID <= 0 || eventID <= 0 || coordinationID <= 0 || version <= 0 || s == nil || s.repository == nil {
		return ErrInvalidCoordination
	}
	return s.repository.DeleteMassCasualtyCoordinationAudited(ctx, projectID, eventID, coordinationID, version, user, event)
}

// normalizeCoordinationInput 归一化协同输入，并保持调用方约定的输入、输出和错误边界。
func normalizeCoordinationInput(input *MassCasualtyCoordinationInput) error {
	seen := make(map[string]struct{}, len(input.ParticipantTypeCodes))
	codes := make([]string, 0, len(input.ParticipantTypeCodes))
	for _, raw := range input.ParticipantTypeCodes {
		code := strings.TrimSpace(raw)
		if !coordinationCode.MatchString(code) {
			return ErrInvalidCoordination
		}
		if _, exists := seen[code]; !exists {
			seen[code] = struct{}{}
			codes = append(codes, code)
		}
	}
	if len(codes) > 20 {
		return ErrInvalidCoordination
	}
	sort.Strings(codes)
	input.ParticipantTypeCodes = codes
	input.ParticipantNames = strings.TrimSpace(input.ParticipantNames)
	input.ExistingIssues = strings.TrimSpace(input.ExistingIssues)
	input.ImprovementSuggestions = strings.TrimSpace(input.ImprovementSuggestions)
	if len(input.ParticipantNames) > 2000 || len(input.ExistingIssues) > 5000 || len(input.ImprovementSuggestions) > 5000 {
		return ErrInvalidCoordination
	}
	if len(codes) == 0 && input.ParticipantNames == "" && input.ExistingIssues == "" && input.ImprovementSuggestions == "" {
		return ErrInvalidCoordination
	}
	return nil
}
