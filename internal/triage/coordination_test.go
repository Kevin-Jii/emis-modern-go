package triage

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"emis-unified-go/internal/model"
)

type coordinationRepositoryStub struct {
	projectID      int64
	eventID        int64
	coordinationID int64
	version        int64
	input          MassCasualtyCoordinationInput
}

func (r *coordinationRepositoryStub) ListMassCasualtyCoordinations(_ context.Context, projectID, eventID int64, _ model.User) ([]MassCasualtyCoordination, error) {
	r.projectID, r.eventID = projectID, eventID
	return []MassCasualtyCoordination{}, nil
}

func (r *coordinationRepositoryStub) CreateMassCasualtyCoordinationAudited(_ context.Context, projectID, eventID int64, _ model.User, input MassCasualtyCoordinationInput, _ AuditEvent) (MassCasualtyCoordination, error) {
	r.projectID, r.eventID, r.input = projectID, eventID, input
	return MassCasualtyCoordination{}, nil
}

func (r *coordinationRepositoryStub) UpdateMassCasualtyCoordinationAudited(_ context.Context, projectID, eventID, coordinationID int64, _ model.User, input MassCasualtyCoordinationInput, _ AuditEvent) (MassCasualtyCoordination, error) {
	r.projectID, r.eventID, r.coordinationID, r.input = projectID, eventID, coordinationID, input
	return MassCasualtyCoordination{}, nil
}

func (r *coordinationRepositoryStub) DeleteMassCasualtyCoordinationAudited(_ context.Context, projectID, eventID, coordinationID, version int64, _ model.User, _ AuditEvent) error {
	r.projectID, r.eventID, r.coordinationID, r.version = projectID, eventID, coordinationID, version
	return nil
}

func TestCoordinationServiceNormalizesParticipantCodes(t *testing.T) {
	repository := &coordinationRepositoryStub{}
	service := NewCoordinationService(repository)
	_, err := service.Create(context.Background(), 12, 91, model.User{}, MassCasualtyCoordinationInput{
		ParticipantTypeCodes: []string{" NURSE ", "DOCTOR", "NURSE"}, ExistingIssues: " 需要增援 ", Version: 8,
	}, AuditEvent{})
	if err != nil {
		t.Fatal(err)
	}
	if repository.input.Version != 0 || !reflect.DeepEqual(repository.input.ParticipantTypeCodes, []string{"DOCTOR", "NURSE"}) || repository.input.ExistingIssues != "需要增援" {
		t.Fatalf("unexpected normalized input: %#v", repository.input)
	}
}

func TestCoordinationServiceRejectsEmptyAndUnversionedUpdates(t *testing.T) {
	service := NewCoordinationService(&coordinationRepositoryStub{})
	if _, err := service.Create(context.Background(), 12, 91, model.User{}, MassCasualtyCoordinationInput{}, AuditEvent{}); !errors.Is(err, ErrInvalidCoordination) {
		t.Fatalf("empty coordination should fail, got %v", err)
	}
	if _, err := service.Update(context.Background(), 12, 91, 7, model.User{}, MassCasualtyCoordinationInput{ExistingIssues: "问题"}, AuditEvent{}); !errors.Is(err, ErrInvalidCoordination) {
		t.Fatalf("unversioned update should fail, got %v", err)
	}
}
