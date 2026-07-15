package triage

import (
	"context"
	"errors"
	"testing"

	"emis-unified-go/internal/model"
)

type massCasualtyRepositoryStub struct {
	projectID int64
	eventID   int64
	version   int64
	query     MassCasualtyEventQuery
	input     MassCasualtyEventInput
	event     AuditEvent
	result    MassCasualtyEvent
}

func (r *massCasualtyRepositoryStub) ListMassCasualtyEvents(_ context.Context, projectID int64, _ model.User, query MassCasualtyEventQuery) (MassCasualtyEventPage, error) {
	r.projectID, r.query = projectID, query
	return MassCasualtyEventPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

func (r *massCasualtyRepositoryStub) CreateMassCasualtyEventAudited(_ context.Context, projectID int64, _ model.User, input MassCasualtyEventInput, event AuditEvent) (MassCasualtyEvent, error) {
	r.projectID, r.input, r.event = projectID, input, event
	return r.result, nil
}

func (r *massCasualtyRepositoryStub) UpdateMassCasualtyEventAudited(_ context.Context, projectID, eventID int64, _ model.User, input MassCasualtyEventInput, event AuditEvent) (MassCasualtyEvent, error) {
	r.projectID, r.eventID, r.input, r.event = projectID, eventID, input, event
	return r.result, nil
}

func (r *massCasualtyRepositoryStub) DeleteMassCasualtyEventAudited(_ context.Context, projectID, eventID, version int64, _ model.User, event AuditEvent) error {
	r.projectID, r.eventID, r.version, r.event = projectID, eventID, version, event
	return nil
}

func TestMassCasualtyServiceNormalizesListPage(t *testing.T) {
	repository := &massCasualtyRepositoryStub{}
	page, err := NewMassCasualtyService(repository).List(context.Background(), 12, model.User{}, MassCasualtyEventQuery{Condition: "  车祸  "})
	if err != nil {
		t.Fatal(err)
	}
	if repository.query.Condition != "车祸" || page.PageNum != 1 || page.PageSize != 20 {
		t.Fatalf("unexpected normalized query or page: %#v %#v", repository.query, page)
	}
}

func TestMassCasualtyServiceValidatesCreateAndUpdateVersions(t *testing.T) {
	repository := &massCasualtyRepositoryStub{}
	service := NewMassCasualtyService(repository)
	input := MassCasualtyEventInput{
		OccurredAt: "2026-07-14 02:30:00", EventTypeCode: "TRAFFIC", Location: "急诊入口", Content: "多车事故", Version: 8,
	}
	if _, err := service.Create(context.Background(), 12, model.User{}, input, AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	if repository.input.Version != 0 {
		t.Fatal("create must ignore a client-supplied version")
	}
	input.Version = 0
	if _, err := service.Update(context.Background(), 12, 91, model.User{}, input, AuditEvent{}); !errors.Is(err, ErrInvalidMassCasualtyVersion) {
		t.Fatalf("update without a version must fail, got %v", err)
	}
	input.Version = 2
	if _, err := service.Update(context.Background(), 12, 91, model.User{}, input, AuditEvent{}); err != nil || repository.eventID != 91 {
		t.Fatalf("valid update was not delegated: id=%d err=%v", repository.eventID, err)
	}
}

func TestMassCasualtyServiceRejectsInvalidFields(t *testing.T) {
	service := NewMassCasualtyService(&massCasualtyRepositoryStub{})
	inputs := []MassCasualtyEventInput{
		{OccurredAt: "invalid", EventTypeCode: "A", Location: "B"},
		{OccurredAt: "2026-07-14 02:30:00", EventTypeCode: "", Location: "B"},
		{OccurredAt: "2026-07-14 02:30:00", EventTypeCode: "A", Location: ""},
	}
	for index, input := range inputs {
		if _, err := service.Create(context.Background(), 12, model.User{}, input, AuditEvent{}); !errors.Is(err, ErrInvalidMassCasualtyEvent) {
			t.Fatalf("case %d should fail validation, got %v", index, err)
		}
	}
}
