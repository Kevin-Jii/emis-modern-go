package nurseworkstation

import (
	"context"
	"testing"

	"emis-unified-go/internal/model"
)

type fakeRepository struct {
	createdState     string
	transitionState  string
	transitionSource []string
}

func (f *fakeRepository) ListNurseRecords(context.Context, int64, model.User, model.NurseRecordQuery) (model.NurseRecordPage, error) {
	return model.NurseRecordPage{}, nil
}
func (f *fakeRepository) GetNurseRecord(context.Context, int64, string, int64, model.User) (model.NurseRecord, error) {
	return model.NurseRecord{}, nil
}
func (f *fakeRepository) CreateNurseRecordAudited(_ context.Context, _ int64, resource string, _ model.User, input model.NurseRecordInput, state string, _ AuditEvent) (model.NurseRecord, error) {
	f.createdState = state
	return model.NurseRecord{Resource: resource, Fields: input.Fields, State: state}, nil
}
func (f *fakeRepository) UpdateNurseRecordAudited(context.Context, int64, string, int64, model.User, model.NurseRecordInput, AuditEvent) (model.NurseRecord, error) {
	return model.NurseRecord{}, nil
}
func (f *fakeRepository) DeleteNurseRecordAudited(context.Context, int64, string, int64, int64, model.User, AuditEvent) error {
	return nil
}
func (f *fakeRepository) TransitionNurseRecordAudited(_ context.Context, _ int64, _ string, _ int64, _ int64, _ model.User, state string, from []string, _ map[string]any, _ AuditEvent) (model.NurseRecord, error) {
	f.transitionState = state
	f.transitionSource = from
	return model.NurseRecord{State: state}, nil
}
func (f *fakeRepository) ListNurseDepartmentStatistics(context.Context, int64, model.User, string, string) ([]model.NurseDepartmentStatistic, error) {
	return nil, nil
}

func TestCreateShiftValidatesLegacyRequiredFields(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	input := model.NurseRecordInput{
		EmgSeq: 12,
		Fields: map[string]any{
			"handoverPerson": "护士甲", "receiver": "护士乙", "liablePerson": "护士丙", "handOverTime": "2026-07-17 08:00:00",
		},
	}
	created, err := service.Create(context.Background(), 9, model.NurseResourceShifts, model.User{}, input, AuditEvent{})
	if err != nil || created.State != "ACTIVE" || repository.createdState != "ACTIVE" {
		t.Fatalf("valid legacy shift was not created: record=%+v err=%v", created, err)
	}
	delete(input.Fields, "receiver")
	if _, err := service.Create(context.Background(), 9, model.NurseResourceShifts, model.User{}, input, AuditEvent{}); err == nil {
		t.Fatal("shift without receiver must be rejected")
	}
}

func TestChargeRejectsUnknownLegacyFieldAndInvalidQuantity(t *testing.T) {
	service := NewService(&fakeRepository{})
	base := model.NurseRecordInput{EmgSeq: 1, Fields: map[string]any{"fymc": "护理费", "sl": float64(1)}}
	if _, err := service.Create(context.Background(), 9, model.NurseResourceCharges, model.User{}, base, AuditEvent{}); err != nil {
		t.Fatalf("known charge fields should pass: %v", err)
	}
	base.Fields["serverOwned"] = true
	if _, err := service.Create(context.Background(), 9, model.NurseResourceCharges, model.User{}, base, AuditEvent{}); err == nil {
		t.Fatal("unknown charge field must be rejected")
	}
	delete(base.Fields, "serverOwned")
	base.Fields["sl"] = float64(0)
	if _, err := service.Create(context.Background(), 9, model.NurseResourceCharges, model.User{}, base, AuditEvent{}); err == nil {
		t.Fatal("non-positive charge quantity must be rejected")
	}
}

func TestOrderTransitionUsesVersionedStateMachine(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	updated, err := service.Transition(context.Background(), 9, model.NurseResourceOrders, 4, "execute", model.User{}, model.NurseTransitionInput{Version: 3, Fields: map[string]any{"bzxx": "已核对"}}, AuditEvent{})
	if err != nil || updated.State != "EXECUTED" || repository.transitionState != "EXECUTED" {
		t.Fatalf("execute transition failed: record=%+v err=%v", updated, err)
	}
	if len(repository.transitionSource) == 0 {
		t.Fatal("transition must constrain the source state")
	}
	if _, err := service.Transition(context.Background(), 9, model.NurseResourceInspections, 4, "execute", model.User{}, model.NurseTransitionInput{Version: 3, Fields: map[string]any{}}, AuditEvent{}); err == nil {
		t.Fatal("inspection must not accept order actions")
	}
}

func TestDoctorCanStopPendingOrder(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	updated, err := service.Transition(context.Background(), 9, model.NurseResourceOrders, 4, "stop", model.User{}, model.NurseTransitionInput{
		Version: 3,
		Fields:  map[string]any{"stopTime": "2026-07-17 10:30:00", "stopReason": "病情调整"},
	}, AuditEvent{})
	if err != nil || updated.State != "STOPPED" || repository.transitionState != "STOPPED" {
		t.Fatalf("stop transition failed: record=%+v err=%v", updated, err)
	}
	if len(repository.transitionSource) != 3 {
		t.Fatalf("stop transition must only accept editable order states: %+v", repository.transitionSource)
	}
}

func TestDoctorCanConfirmDraftOrder(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	updated, err := service.Transition(context.Background(), 9, model.NurseResourceOrders, 4, "confirm", model.User{}, model.NurseTransitionInput{
		Version: 2,
		Fields:  map[string]any{"confirmedAt": "2026-07-27 10:30:00", "confirmedBy": "医生甲"},
	}, AuditEvent{})
	if err != nil || updated.State != "ACTIVE" || repository.transitionState != "ACTIVE" {
		t.Fatalf("confirm transition failed: record=%+v err=%v", updated, err)
	}
	if len(repository.transitionSource) != 1 || repository.transitionSource[0] != "PENDING" {
		t.Fatalf("confirm must only accept draft orders: %+v", repository.transitionSource)
	}
}
