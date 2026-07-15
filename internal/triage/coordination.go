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
	// ErrInvalidCoordination indicates malformed participant or narrative fields.
	ErrInvalidCoordination = errors.New("群伤协调记录字段无效")
	coordinationCode       = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
)

// MassCasualtyCoordination records organization and follow-up for one incident.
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

// MassCasualtyCoordinationInput is the writable coordination DTO. Project,
// event ownership, status, timestamps, and audit fields are server-controlled.
type MassCasualtyCoordinationInput struct {
	ParticipantTypeCodes   []string `json:"participantTypeCodes"`
	ParticipantNames       string   `json:"participantNames"`
	ExistingIssues         string   `json:"existingIssues"`
	ImprovementSuggestions string   `json:"improvementSuggestions"`
	Version                int64    `json:"version"`
}

// CoordinationRepository is the nested persistence boundary for incident
// coordination records. Writes must include audit data in the same transaction.
type CoordinationRepository interface {
	ListMassCasualtyCoordinations(context.Context, int64, int64, model.User) ([]MassCasualtyCoordination, error)
	CreateMassCasualtyCoordinationAudited(context.Context, int64, int64, model.User, MassCasualtyCoordinationInput, AuditEvent) (MassCasualtyCoordination, error)
	UpdateMassCasualtyCoordinationAudited(context.Context, int64, int64, int64, model.User, MassCasualtyCoordinationInput, AuditEvent) (MassCasualtyCoordination, error)
	DeleteMassCasualtyCoordinationAudited(context.Context, int64, int64, int64, int64, model.User, AuditEvent) error
}

// CoordinationService validates nested coordination records before persistence.
type CoordinationService struct {
	repository CoordinationRepository
}

// NewCoordinationService creates an incident coordination service.
func NewCoordinationService(repository CoordinationRepository) *CoordinationService {
	return &CoordinationService{repository: repository}
}

// List returns active coordination records after the repository verifies parent access.
func (s *CoordinationService) List(ctx context.Context, projectID, eventID int64, user model.User) ([]MassCasualtyCoordination, error) {
	if projectID <= 0 || eventID <= 0 || s == nil || s.repository == nil {
		return nil, ErrInvalidCoordination
	}
	return s.repository.ListMassCasualtyCoordinations(ctx, projectID, eventID, user)
}

// Create validates and atomically inserts a coordination with its audit event.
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

// Update validates and atomically updates one versioned coordination and audit.
func (s *CoordinationService) Update(ctx context.Context, projectID, eventID, coordinationID int64, user model.User, input MassCasualtyCoordinationInput, event AuditEvent) (MassCasualtyCoordination, error) {
	if projectID <= 0 || eventID <= 0 || coordinationID <= 0 || input.Version <= 0 || s == nil || s.repository == nil {
		return MassCasualtyCoordination{}, ErrInvalidCoordination
	}
	if err := normalizeCoordinationInput(&input); err != nil {
		return MassCasualtyCoordination{}, err
	}
	return s.repository.UpdateMassCasualtyCoordinationAudited(ctx, projectID, eventID, coordinationID, user, input, event)
}

// Delete soft-deletes one coordination using its current optimistic version.
func (s *CoordinationService) Delete(ctx context.Context, projectID, eventID, coordinationID, version int64, user model.User, event AuditEvent) error {
	if projectID <= 0 || eventID <= 0 || coordinationID <= 0 || version <= 0 || s == nil || s.repository == nil {
		return ErrInvalidCoordination
	}
	return s.repository.DeleteMassCasualtyCoordinationAudited(ctx, projectID, eventID, coordinationID, version, user, event)
}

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
