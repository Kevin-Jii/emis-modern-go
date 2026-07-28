// Package triage（分诊）提供分诊规则、群伤事件、协同成员和提醒业务编排能力。
//
// 文件名称：mass_casualty.go
// 功能说明：实现群伤相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"context"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

var (
	// ErrInvalidMassCasualtyEvent 定义相关群伤伤员事件使用的固定值或共享状态。
	ErrInvalidMassCasualtyEvent = errors.New("群伤事件字段无效")
	// ErrInvalidMassCasualtyVersion 定义相关群伤伤员版本使用的固定值或共享状态。
	ErrInvalidMassCasualtyVersion = errors.New("群伤事件版本无效")
)

// MassCasualtyEvent 定义群伤伤员事件使用的数据结构。
type MassCasualtyEvent struct {
	ID            int64  `json:"id"`
	ProjectID     int64  `json:"projectId"`
	OccurredAt    string `json:"occurredAt"`
	EventTypeCode string `json:"eventTypeCode"`
	Location      string `json:"location"`
	Content       string `json:"content"`
	BatchCount    int    `json:"batchCount"`
	PeopleCount   int    `json:"peopleCount"`
	DepartmentID  int64  `json:"departmentId"`
	OwnerUserID   int64  `json:"ownerUserId"`
	Status        string `json:"status"`
	Version       int64  `json:"version"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// MassCasualtyEventInput 定义群伤伤员事件输入使用的数据结构。
type MassCasualtyEventInput struct {
	OccurredAt    string `json:"occurredAt"`
	EventTypeCode string `json:"eventTypeCode"`
	Location      string `json:"location"`
	Content       string `json:"content"`
	Version       int64  `json:"version"`
}

// MassCasualtyEventQuery 定义群伤伤员事件查询使用的数据结构。
type MassCasualtyEventQuery struct {
	Condition string
	PageNum   int
	PageSize  int
}

// MassCasualtyEventPage 定义群伤伤员事件页面使用的数据结构。
type MassCasualtyEventPage struct {
	Rows     []MassCasualtyEvent `json:"rows"`
	Total    int                 `json:"total"`
	PageNum  int                 `json:"pageNum"`
	PageSize int                 `json:"pageSize"`
}

// MassCasualtyRepository 定义群伤伤员使用的接口契约。
type MassCasualtyRepository interface {
	ListMassCasualtyEvents(context.Context, int64, model.User, MassCasualtyEventQuery) (MassCasualtyEventPage, error)
	CreateMassCasualtyEventAudited(context.Context, int64, model.User, MassCasualtyEventInput, AuditEvent) (MassCasualtyEvent, error)
	UpdateMassCasualtyEventAudited(context.Context, int64, int64, model.User, MassCasualtyEventInput, AuditEvent) (MassCasualtyEvent, error)
	DeleteMassCasualtyEventAudited(context.Context, int64, int64, int64, model.User, AuditEvent) error
}

// MassCasualtyService 定义群伤伤员服务使用的数据结构。
type MassCasualtyService struct {
	repository MassCasualtyRepository
}

// NewMassCasualtyService 创建群伤服务，并保持调用方约定的输入、输出和错误边界。
func NewMassCasualtyService(repository MassCasualtyRepository) *MassCasualtyService {
	return &MassCasualtyService{repository: repository}
}

// List 规范化分页与筛选条件后查询用户数据范围内的群伤事件。
func (s *MassCasualtyService) List(ctx context.Context, projectID int64, user model.User, query MassCasualtyEventQuery) (MassCasualtyEventPage, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return MassCasualtyEventPage{}, ErrInvalidMassCasualtyEvent
	}
	query.Condition = strings.TrimSpace(query.Condition)
	if len(query.Condition) > 200 {
		return MassCasualtyEventPage{}, ErrInvalidMassCasualtyEvent
	}
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		return MassCasualtyEventPage{}, ErrInvalidMassCasualtyEvent
	}
	return s.repository.ListMassCasualtyEvents(ctx, projectID, user, query)
}

// Create 校验群伤事件输入并以初始版本创建事件，同时记录审计信息。
func (s *MassCasualtyService) Create(ctx context.Context, projectID int64, user model.User, input MassCasualtyEventInput, event AuditEvent) (MassCasualtyEvent, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return MassCasualtyEvent{}, ErrInvalidMassCasualtyEvent
	}
	input.Version = 0
	if err := validateMassCasualtyInput(&input); err != nil {
		return MassCasualtyEvent{}, err
	}
	return s.repository.CreateMassCasualtyEventAudited(ctx, projectID, user, input, event)
}

// Update 校验事件标识、版本和业务字段后更新群伤事件。
func (s *MassCasualtyService) Update(ctx context.Context, projectID, eventID int64, user model.User, input MassCasualtyEventInput, event AuditEvent) (MassCasualtyEvent, error) {
	if projectID <= 0 || eventID <= 0 || s == nil || s.repository == nil {
		return MassCasualtyEvent{}, ErrInvalidMassCasualtyEvent
	}
	if input.Version <= 0 {
		return MassCasualtyEvent{}, ErrInvalidMassCasualtyVersion
	}
	if err := validateMassCasualtyInput(&input); err != nil {
		return MassCasualtyEvent{}, err
	}
	return s.repository.UpdateMassCasualtyEventAudited(ctx, projectID, eventID, user, input, event)
}

// Delete 按项目、事件和版本删除群伤事件，并由仓储层保证审计一致性。
func (s *MassCasualtyService) Delete(ctx context.Context, projectID, eventID, version int64, user model.User, event AuditEvent) error {
	if projectID <= 0 || eventID <= 0 || version <= 0 || s == nil || s.repository == nil {
		return ErrInvalidMassCasualtyVersion
	}
	return s.repository.DeleteMassCasualtyEventAudited(ctx, projectID, eventID, version, user, event)
}

// validateMassCasualtyInput 校验群伤输入，并保持调用方约定的输入、输出和错误边界。
func validateMassCasualtyInput(input *MassCasualtyEventInput) error {
	input.OccurredAt = strings.TrimSpace(input.OccurredAt)
	input.EventTypeCode = strings.TrimSpace(input.EventTypeCode)
	input.Location = strings.TrimSpace(input.Location)
	input.Content = strings.TrimSpace(input.Content)
	if _, err := time.ParseInLocation("2006-01-02 15:04:05", input.OccurredAt, time.Local); err != nil {
		return ErrInvalidMassCasualtyEvent
	}
	if input.EventTypeCode == "" || len(input.EventTypeCode) > 64 || input.Location == "" || len(input.Location) > 255 || len(input.Content) > 5000 {
		return ErrInvalidMassCasualtyEvent
	}
	return nil
}
