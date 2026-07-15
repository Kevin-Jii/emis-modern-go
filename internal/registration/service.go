// Package registration defines the application service boundary for project
// registration records, vaccinations, and epidemiology surveys.
package registration

import (
	"context"

	"emis-unified-go/internal/model"
)

// AuditEvent describes the immutable request context persisted with a write.
// Repositories must commit it in the same transaction as the business change.
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository is the persistence contract for registration services. Every
// method is project-scoped; audited write methods are atomic with audit_logs.
type Repository interface {
	ListRegistrations(context.Context, string, int64, model.User, model.RegistrationListQuery) (model.RegistrationPage, error)
	GetRegistration(context.Context, string, int64, int64, model.User) (any, error)
	CreateRegistrationAudited(context.Context, string, model.User, any, AuditEvent) (any, error)
	UpdateRegistrationAudited(context.Context, string, int64, int64, model.User, any, AuditEvent) (any, error)
	DeleteRegistrationAudited(context.Context, string, int64, int64, model.User, AuditEvent) error

	ListDogVaccinations(context.Context, int64, model.User, model.RegistrationListQuery) (model.RegistrationPage, error)
	GetDogVaccination(context.Context, int64, int64, model.User) (model.DogVaccination, error)
	CreateDogVaccinationAudited(context.Context, int64, model.User, model.DogVaccination, AuditEvent) (model.DogVaccination, error)
	CreateDogVaccinationsAudited(context.Context, int64, model.User, []model.DogVaccination, AuditEvent) ([]model.DogVaccination, error)
	UpdateDogVaccinationAudited(context.Context, int64, int64, model.User, model.DogVaccination, AuditEvent) (model.DogVaccination, error)
	DeleteDogVaccinationAudited(context.Context, int64, int64, model.User, AuditEvent) error

	GetEpidemiologySurvey(context.Context, int64, int64, model.User) (model.EpidemiologySurvey, error)
	PutEpidemiologySurveyAudited(context.Context, int64, int64, model.User, model.EpidemiologySurvey, AuditEvent) (model.EpidemiologySurvey, error)
}

// Service coordinates registration use cases through a typed repository. DTO
// validation and permission checks occur in the HTTP boundary; repository
// methods enforce project, row scope, optimistic locking, and write atomicity.
type Service struct {
	repository Repository
}

// NewService creates a registration application service.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List returns a project and row-scope filtered registration page.
func (s *Service) List(ctx context.Context, resource string, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	return s.repository.ListRegistrations(ctx, resource, projectID, user, query)
}

// Get returns one registration visible to the caller.
func (s *Service) Get(ctx context.Context, resource string, projectID, registrationID int64, user model.User) (any, error) {
	return s.repository.GetRegistration(ctx, resource, projectID, registrationID, user)
}

// Create atomically persists a registration and its audit event.
func (s *Service) Create(ctx context.Context, resource string, user model.User, value any, event AuditEvent) (any, error) {
	return s.repository.CreateRegistrationAudited(ctx, resource, user, value, event)
}

// Update atomically applies an optimistic-lock update and its audit event.
func (s *Service) Update(ctx context.Context, resource string, projectID, registrationID int64, user model.User, value any, event AuditEvent) (any, error) {
	return s.repository.UpdateRegistrationAudited(ctx, resource, projectID, registrationID, user, value, event)
}

// Delete atomically removes a registration and writes its audit event.
func (s *Service) Delete(ctx context.Context, resource string, projectID, registrationID int64, user model.User, event AuditEvent) error {
	return s.repository.DeleteRegistrationAudited(ctx, resource, projectID, registrationID, user, event)
}

// ListVaccinations returns project and row-scope filtered dog vaccinations.
func (s *Service) ListVaccinations(ctx context.Context, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	return s.repository.ListDogVaccinations(ctx, projectID, user, query)
}

// GetVaccination returns one dog vaccination visible to the caller.
func (s *Service) GetVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User) (model.DogVaccination, error) {
	return s.repository.GetDogVaccination(ctx, projectID, vaccinationID, user)
}

// CreateVaccination atomically persists one vaccination and its audit event.
func (s *Service) CreateVaccination(ctx context.Context, projectID int64, user model.User, value model.DogVaccination, event AuditEvent) (model.DogVaccination, error) {
	return s.repository.CreateDogVaccinationAudited(ctx, projectID, user, value, event)
}

// CreateVaccinations atomically persists a vaccination batch and one audit event.
func (s *Service) CreateVaccinations(ctx context.Context, projectID int64, user model.User, values []model.DogVaccination, event AuditEvent) ([]model.DogVaccination, error) {
	return s.repository.CreateDogVaccinationsAudited(ctx, projectID, user, values, event)
}

// UpdateVaccination atomically updates one vaccination and its audit event.
func (s *Service) UpdateVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User, value model.DogVaccination, event AuditEvent) (model.DogVaccination, error) {
	return s.repository.UpdateDogVaccinationAudited(ctx, projectID, vaccinationID, user, value, event)
}

// DeleteVaccination atomically removes one vaccination and writes its audit event.
func (s *Service) DeleteVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User, event AuditEvent) error {
	return s.repository.DeleteDogVaccinationAudited(ctx, projectID, vaccinationID, user, event)
}

// GetEpidemiology returns the survey linked to a visible fever registration.
func (s *Service) GetEpidemiology(ctx context.Context, projectID, feverID int64, user model.User) (model.EpidemiologySurvey, error) {
	return s.repository.GetEpidemiologySurvey(ctx, projectID, feverID, user)
}

// PutEpidemiology atomically creates or updates a survey and its audit event.
func (s *Service) PutEpidemiology(ctx context.Context, projectID, feverID int64, user model.User, value model.EpidemiologySurvey, event AuditEvent) (model.EpidemiologySurvey, error) {
	return s.repository.PutEpidemiologySurveyAudited(ctx, projectID, feverID, user, value, event)
}
