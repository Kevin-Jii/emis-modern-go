// Package firstaid contains the application boundary for pre-hospital first aid.
package firstaid

import (
	"context"
	"errors"

	"emis-unified-go/internal/model"
)

var (
	ErrFormCodeConflict        = errors.New("first aid form code conflict")
	ErrPatientIdentityConflict = errors.New("first aid patient identity conflict")
	ErrInvalidTransition       = errors.New("invalid first aid encounter transition")
)

// Repository is the persistence contract owned by the first-aid domain. The
// shared MySQL store implements it during the strangler migration; the
// independently deployed service can provide its own implementation later.
type Repository interface {
	ListFirstAidDynamicForms(context.Context) ([]FirstAidDynamicFormDocument, error)
	GetFirstAidDynamicForm(context.Context, string) (FirstAidDynamicFormDocument, error)
	SaveFirstAidDynamicForm(context.Context, int64, int64, FirstAidDynamicFormDocument) (FirstAidDynamicFormDocument, error)
	DeleteFirstAidDynamicForm(context.Context, string, int64) error
	ListFirstAidDynamicFormRecords(context.Context, int64, FirstAidDynamicFormRecordQuery) ([]FirstAidDynamicFormRecord, int64, error)
	GetFirstAidDynamicFormRecord(context.Context, int64, int64) (FirstAidDynamicFormRecord, error)
	CreateFirstAidDynamicFormRecord(context.Context, int64, int64, FirstAidDynamicFormRecord) (FirstAidDynamicFormRecord, error)
	UpdateFirstAidDynamicFormRecord(context.Context, int64, int64, int64, FirstAidDynamicFormRecord) (FirstAidDynamicFormRecord, error)
	DeleteFirstAidDynamicFormRecord(context.Context, int64, int64, int64) error

	ListFirstAidPatients(context.Context, int64, model.User, FirstAidPatientQuery) (FirstAidPatientPage, error)
	GetFirstAidPatient(context.Context, int64, model.User, int64, string) (FirstAidPatientDetail, error)
	CreateFirstAidPatient(context.Context, int64, model.User, FirstAidPatientCreateInput) (FirstAidPatientDetail, error)
	UpdateFirstAidPatient(context.Context, int64, model.User, int64, FirstAidPatientUpdateInput) (FirstAidPatientDetail, error)
	ListFirstAidPatientEncounters(context.Context, int64, model.User, int64, string) ([]FirstAidEncounter, error)
	CreateFirstAidPatientEncounter(context.Context, int64, model.User, int64, FirstAidEncounterCreateInput) (FirstAidEncounter, error)
	TransitionFirstAidEncounter(context.Context, int64, model.User, int64, FirstAidEncounterTransitionInput) (FirstAidEncounter, error)
	ListFirstAidEncounterEvents(context.Context, int64, model.User, int64) ([]FirstAidEncounterEvent, error)
}

// Service exposes first-aid use cases without leaking the concrete store into
// HTTP handlers.
type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListForms(ctx context.Context) ([]FirstAidDynamicFormDocument, error) {
	return s.repository.ListFirstAidDynamicForms(ctx)
}

func (s *Service) GetForm(ctx context.Context, formID string) (FirstAidDynamicFormDocument, error) {
	return s.repository.GetFirstAidDynamicForm(ctx, formID)
}

func (s *Service) SaveForm(ctx context.Context, projectID, actorID int64, form FirstAidDynamicFormDocument) (FirstAidDynamicFormDocument, error) {
	return s.repository.SaveFirstAidDynamicForm(ctx, projectID, actorID, form)
}

func (s *Service) DeleteForm(ctx context.Context, formID string, version int64) error {
	return s.repository.DeleteFirstAidDynamicForm(ctx, formID, version)
}

func (s *Service) ListFormRecords(ctx context.Context, projectID int64, query FirstAidDynamicFormRecordQuery) ([]FirstAidDynamicFormRecord, int64, error) {
	return s.repository.ListFirstAidDynamicFormRecords(ctx, projectID, query)
}

func (s *Service) GetFormRecord(ctx context.Context, projectID, recordID int64) (FirstAidDynamicFormRecord, error) {
	return s.repository.GetFirstAidDynamicFormRecord(ctx, projectID, recordID)
}

func (s *Service) CreateFormRecord(ctx context.Context, projectID, actorID int64, record FirstAidDynamicFormRecord) (FirstAidDynamicFormRecord, error) {
	return s.repository.CreateFirstAidDynamicFormRecord(ctx, projectID, actorID, record)
}

func (s *Service) UpdateFormRecord(ctx context.Context, projectID, actorID, recordID int64, record FirstAidDynamicFormRecord) (FirstAidDynamicFormRecord, error) {
	return s.repository.UpdateFirstAidDynamicFormRecord(ctx, projectID, actorID, recordID, record)
}

func (s *Service) DeleteFormRecord(ctx context.Context, projectID, recordID, version int64) error {
	return s.repository.DeleteFirstAidDynamicFormRecord(ctx, projectID, recordID, version)
}

func (s *Service) ListPatients(ctx context.Context, projectID int64, user model.User, query FirstAidPatientQuery) (FirstAidPatientPage, error) {
	return s.repository.ListFirstAidPatients(ctx, projectID, user, query)
}

func (s *Service) GetPatient(ctx context.Context, projectID int64, user model.User, patientID int64, centerType string) (FirstAidPatientDetail, error) {
	return s.repository.GetFirstAidPatient(ctx, projectID, user, patientID, centerType)
}

func (s *Service) CreatePatient(ctx context.Context, projectID int64, user model.User, input FirstAidPatientCreateInput) (FirstAidPatientDetail, error) {
	return s.repository.CreateFirstAidPatient(ctx, projectID, user, input)
}

func (s *Service) UpdatePatient(ctx context.Context, projectID int64, user model.User, patientID int64, input FirstAidPatientUpdateInput) (FirstAidPatientDetail, error) {
	return s.repository.UpdateFirstAidPatient(ctx, projectID, user, patientID, input)
}

func (s *Service) ListPatientEncounters(ctx context.Context, projectID int64, user model.User, patientID int64, centerType string) ([]FirstAidEncounter, error) {
	return s.repository.ListFirstAidPatientEncounters(ctx, projectID, user, patientID, centerType)
}

func (s *Service) CreatePatientEncounter(ctx context.Context, projectID int64, user model.User, patientID int64, input FirstAidEncounterCreateInput) (FirstAidEncounter, error) {
	return s.repository.CreateFirstAidPatientEncounter(ctx, projectID, user, patientID, input)
}

func (s *Service) TransitionEncounter(ctx context.Context, projectID int64, user model.User, encounterID int64, input FirstAidEncounterTransitionInput) (FirstAidEncounter, error) {
	return s.repository.TransitionFirstAidEncounter(ctx, projectID, user, encounterID, input)
}

func (s *Service) ListEncounterEvents(ctx context.Context, projectID int64, user model.User, encounterID int64) ([]FirstAidEncounterEvent, error) {
	return s.repository.ListFirstAidEncounterEvents(ctx, projectID, user, encounterID)
}
