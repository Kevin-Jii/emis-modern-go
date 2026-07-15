package triage

import (
	"context"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

var (
	// ErrInvalidMassCasualtyEvent indicates invalid event fields or pagination.
	ErrInvalidMassCasualtyEvent = errors.New("群伤事件字段无效")
	// ErrInvalidMassCasualtyVersion indicates a missing optimistic-lock version.
	ErrInvalidMassCasualtyVersion = errors.New("群伤事件版本无效")
)

// MassCasualtyEvent is a project-scoped group-injury incident. Counts are
// server-owned summaries that later member resources update transactionally.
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

// MassCasualtyEventInput contains client-writable incident fields. Project,
// row ownership, counts, status, and timestamps are always server-owned.
type MassCasualtyEventInput struct {
	OccurredAt    string `json:"occurredAt"`
	EventTypeCode string `json:"eventTypeCode"`
	Location      string `json:"location"`
	Content       string `json:"content"`
	Version       int64  `json:"version"`
}

// MassCasualtyEventQuery defines a project list filter and page window.
type MassCasualtyEventQuery struct {
	Condition string
	PageNum   int
	PageSize  int
}

// MassCasualtyEventPage is the standard list response payload.
type MassCasualtyEventPage struct {
	Rows     []MassCasualtyEvent `json:"rows"`
	Total    int                 `json:"total"`
	PageNum  int                 `json:"pageNum"`
	PageSize int                 `json:"pageSize"`
}

// MassCasualtyRepository is the persistence boundary for incident CRUD. Every
// operation is project-scoped; writes must commit their audit event atomically.
type MassCasualtyRepository interface {
	ListMassCasualtyEvents(context.Context, int64, model.User, MassCasualtyEventQuery) (MassCasualtyEventPage, error)
	CreateMassCasualtyEventAudited(context.Context, int64, model.User, MassCasualtyEventInput, AuditEvent) (MassCasualtyEvent, error)
	UpdateMassCasualtyEventAudited(context.Context, int64, int64, model.User, MassCasualtyEventInput, AuditEvent) (MassCasualtyEvent, error)
	DeleteMassCasualtyEventAudited(context.Context, int64, int64, int64, model.User, AuditEvent) error
}

// MassCasualtyService validates incident use cases and delegates transaction,
// row-scope, concurrency, and audit enforcement to its repository.
type MassCasualtyService struct {
	repository MassCasualtyRepository
}

// NewMassCasualtyService creates the group-injury incident service.
func NewMassCasualtyService(repository MassCasualtyRepository) *MassCasualtyService {
	return &MassCasualtyService{repository: repository}
}

// List normalizes a page query and returns only rows visible to the caller.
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

// Create validates an event and atomically persists it with one audit record.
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

// Update validates a complete event and applies an optimistic-lock update with audit.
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

// Delete soft-deletes one visible event using its current optimistic version.
func (s *MassCasualtyService) Delete(ctx context.Context, projectID, eventID, version int64, user model.User, event AuditEvent) error {
	if projectID <= 0 || eventID <= 0 || version <= 0 || s == nil || s.repository == nil {
		return ErrInvalidMassCasualtyVersion
	}
	return s.repository.DeleteMassCasualtyEventAudited(ctx, projectID, eventID, version, user, event)
}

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
