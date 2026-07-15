package triage

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"emis-unified-go/internal/model"
)

type repositoryStub struct {
	projectID int64
	inputs    []TimeoutRuleInput
	user      model.User
	event     AuditEvent
	result    []TimeoutRule
	err       error
}

func (r *repositoryStub) ListTriageTimeoutRules(_ context.Context, projectID int64) ([]TimeoutRule, error) {
	r.projectID = projectID
	return r.result, r.err
}

func (r *repositoryStub) PutTriageTimeoutRulesAudited(_ context.Context, projectID int64, user model.User, inputs []TimeoutRuleInput, event AuditEvent) ([]TimeoutRule, error) {
	r.projectID = projectID
	r.user = user
	r.inputs = append([]TimeoutRuleInput(nil), inputs...)
	r.event = event
	return r.result, r.err
}

func intPointer(value int) *int {
	return &value
}

func TestServicePutNormalizesAndForwardsAuditedBatch(t *testing.T) {
	repository := &repositoryStub{result: []TimeoutRule{{ProjectID: 12, TriageLevelCode: "0", Version: 2}}}
	service := NewService(repository)
	user := model.User{ID: 7, Username: "head-nurse"}
	event := AuditEvent{Module: "PRE_TRIAGE_REMINDER", Action: "update"}
	result, err := service.Put(context.Background(), 12, user, []TimeoutRuleInput{
		{TriageLevelCode: "3", TimeoutMinutes: intPointer(30), Version: 4},
		{TriageLevelCode: "0", TimeoutMinutes: intPointer(5), Version: 1},
	}, event)
	if err != nil {
		t.Fatal(err)
	}
	if repository.projectID != 12 || repository.user.ID != 7 || repository.event.Module != event.Module {
		t.Fatalf("service lost project, user, or audit context: %#v", repository)
	}
	want := []string{"0", "3"}
	got := []string{repository.inputs[0].TriageLevelCode, repository.inputs[1].TriageLevelCode}
	if !reflect.DeepEqual(got, want) || len(result) != 1 {
		t.Fatalf("unexpected normalized batch or result: got=%v result=%#v", got, result)
	}
}

func TestServicePutRejectsInvalidOrEmptyTimeouts(t *testing.T) {
	service := NewService(&repositoryStub{})
	tests := [][]TimeoutRuleInput{
		{},
		{{TriageLevelCode: "9", TimeoutMinutes: intPointer(5), Version: 1}},
		{{TriageLevelCode: "0", TimeoutMinutes: nil, Version: 1}},
		{{TriageLevelCode: "0", TimeoutMinutes: intPointer(0), Version: 1}},
		{{TriageLevelCode: "0", TimeoutMinutes: intPointer(5), Version: -1}},
		{{TriageLevelCode: "0", TimeoutMinutes: intPointer(5)}, {TriageLevelCode: "0", TimeoutMinutes: intPointer(6)}},
	}
	for index, inputs := range tests {
		if _, err := service.Put(context.Background(), 12, model.User{}, inputs, AuditEvent{}); !errors.Is(err, ErrInvalidTimeoutRules) {
			t.Fatalf("case %d should reject invalid rules, got %v", index, err)
		}
	}
}

func TestLevelNameUsesCanonicalLegacyLabels(t *testing.T) {
	if name, ok := LevelName("4"); !ok || name != "四级b" {
		t.Fatalf("unexpected level name: %q %v", name, ok)
	}
	if _, ok := LevelName("5"); ok {
		t.Fatal("unsupported level must not receive a generated name")
	}
}
