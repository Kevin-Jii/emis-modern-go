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
	ListFirstAidDynamicForms(context.Context) ([]model.FirstAidDynamicFormDocument, error)
	GetFirstAidDynamicForm(context.Context, string) (model.FirstAidDynamicFormDocument, error)
	SaveFirstAidDynamicForm(context.Context, int64, int64, model.FirstAidDynamicFormDocument) (model.FirstAidDynamicFormDocument, error)
	DeleteFirstAidDynamicForm(context.Context, string, int64) error
	ListFirstAidDynamicFormRecords(context.Context, int64, model.FirstAidDynamicFormRecordQuery) ([]model.FirstAidDynamicFormRecord, int64, error)
	GetFirstAidDynamicFormRecord(context.Context, int64, int64) (model.FirstAidDynamicFormRecord, error)
	CreateFirstAidDynamicFormRecord(context.Context, int64, int64, model.FirstAidDynamicFormRecord) (model.FirstAidDynamicFormRecord, error)
	UpdateFirstAidDynamicFormRecord(context.Context, int64, int64, int64, model.FirstAidDynamicFormRecord) (model.FirstAidDynamicFormRecord, error)
	DeleteFirstAidDynamicFormRecord(context.Context, int64, int64, int64) error

	ListFirstAidPatients(context.Context, int64, model.User, model.FirstAidPatientQuery) (model.FirstAidPatientPage, error)
	GetFirstAidPatient(context.Context, int64, model.User, int64, string) (model.FirstAidPatientDetail, error)
	CreateFirstAidPatient(context.Context, int64, model.User, model.FirstAidPatientCreateInput) (model.FirstAidPatientDetail, error)
	UpdateFirstAidPatient(context.Context, int64, model.User, int64, model.FirstAidPatientUpdateInput) (model.FirstAidPatientDetail, error)
	ListFirstAidPatientEncounters(context.Context, int64, model.User, int64, string) ([]model.FirstAidEncounter, error)
	CreateFirstAidPatientEncounter(context.Context, int64, model.User, int64, model.FirstAidEncounterCreateInput) (model.FirstAidEncounter, error)
	TransitionFirstAidEncounter(context.Context, int64, model.User, int64, model.FirstAidEncounterTransitionInput) (model.FirstAidEncounter, error)
}

// Service exposes first-aid use cases without leaking the concrete store into
// HTTP handlers.
type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListForms(ctx context.Context) ([]model.FirstAidDynamicFormDocument, error) {
	return s.repository.ListFirstAidDynamicForms(ctx)
}

func (s *Service) GetForm(ctx context.Context, formID string) (model.FirstAidDynamicFormDocument, error) {
	return s.repository.GetFirstAidDynamicForm(ctx, formID)
}

func (s *Service) SaveForm(ctx context.Context, projectID, actorID int64, form model.FirstAidDynamicFormDocument) (model.FirstAidDynamicFormDocument, error) {
	return s.repository.SaveFirstAidDynamicForm(ctx, projectID, actorID, form)
}

func (s *Service) DeleteForm(ctx context.Context, formID string, version int64) error {
	return s.repository.DeleteFirstAidDynamicForm(ctx, formID, version)
}

func (s *Service) ListFormRecords(ctx context.Context, projectID int64, query model.FirstAidDynamicFormRecordQuery) ([]model.FirstAidDynamicFormRecord, int64, error) {
	return s.repository.ListFirstAidDynamicFormRecords(ctx, projectID, query)
}

func (s *Service) GetFormRecord(ctx context.Context, projectID, recordID int64) (model.FirstAidDynamicFormRecord, error) {
	return s.repository.GetFirstAidDynamicFormRecord(ctx, projectID, recordID)
}

func (s *Service) CreateFormRecord(ctx context.Context, projectID, actorID int64, record model.FirstAidDynamicFormRecord) (model.FirstAidDynamicFormRecord, error) {
	return s.repository.CreateFirstAidDynamicFormRecord(ctx, projectID, actorID, record)
}

func (s *Service) UpdateFormRecord(ctx context.Context, projectID, actorID, recordID int64, record model.FirstAidDynamicFormRecord) (model.FirstAidDynamicFormRecord, error) {
	return s.repository.UpdateFirstAidDynamicFormRecord(ctx, projectID, actorID, recordID, record)
}

func (s *Service) DeleteFormRecord(ctx context.Context, projectID, recordID, version int64) error {
	return s.repository.DeleteFirstAidDynamicFormRecord(ctx, projectID, recordID, version)
}

func (s *Service) ListPatients(ctx context.Context, projectID int64, user model.User, query model.FirstAidPatientQuery) (model.FirstAidPatientPage, error) {
	return s.repository.ListFirstAidPatients(ctx, projectID, user, query)
}

func (s *Service) GetPatient(ctx context.Context, projectID int64, user model.User, patientID int64, centerType string) (model.FirstAidPatientDetail, error) {
	return s.repository.GetFirstAidPatient(ctx, projectID, user, patientID, centerType)
}

func (s *Service) CreatePatient(ctx context.Context, projectID int64, user model.User, input model.FirstAidPatientCreateInput) (model.FirstAidPatientDetail, error) {
	return s.repository.CreateFirstAidPatient(ctx, projectID, user, input)
}

func (s *Service) UpdatePatient(ctx context.Context, projectID int64, user model.User, patientID int64, input model.FirstAidPatientUpdateInput) (model.FirstAidPatientDetail, error) {
	return s.repository.UpdateFirstAidPatient(ctx, projectID, user, patientID, input)
}

func (s *Service) ListPatientEncounters(ctx context.Context, projectID int64, user model.User, patientID int64, centerType string) ([]model.FirstAidEncounter, error) {
	return s.repository.ListFirstAidPatientEncounters(ctx, projectID, user, patientID, centerType)
}

func (s *Service) CreatePatientEncounter(ctx context.Context, projectID int64, user model.User, patientID int64, input model.FirstAidEncounterCreateInput) (model.FirstAidEncounter, error) {
	return s.repository.CreateFirstAidPatientEncounter(ctx, projectID, user, patientID, input)
}

func (s *Service) TransitionEncounter(ctx context.Context, projectID int64, user model.User, encounterID int64, input model.FirstAidEncounterTransitionInput) (model.FirstAidEncounter, error) {
	return s.repository.TransitionFirstAidEncounter(ctx, projectID, user, encounterID, input)
}
