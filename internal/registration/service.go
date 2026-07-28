// Package registration（登记）提供各类患者登记、犬伤注射和流行病学调查的业务编排能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registration

import (
	"context"

	"emis-unified-go/internal/model"
)

// AuditEvent 定义审计事件使用的数据结构。
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository 定义相关使用的接口契约。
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

// Service 定义服务使用的数据结构。
type Service struct {
	repository Repository
}

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List 按登记资源、项目和用户数据范围查询分页登记记录。
func (s *Service) List(ctx context.Context, resource string, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	return s.repository.ListRegistrations(ctx, resource, projectID, user, query)
}

// Get 按资源类型和登记标识读取当前用户可访问的登记详情。
func (s *Service) Get(ctx context.Context, resource string, projectID, registrationID int64, user model.User) (any, error) {
	return s.repository.GetRegistration(ctx, resource, projectID, registrationID, user)
}

// Create 创建指定类型的登记记录，并要求仓储层同步写入审计日志。
func (s *Service) Create(ctx context.Context, resource string, user model.User, value any, event AuditEvent) (any, error) {
	return s.repository.CreateRegistrationAudited(ctx, resource, user, value, event)
}

// Update 在项目和记录范围内更新指定登记，并要求仓储层同步写入审计日志。
func (s *Service) Update(ctx context.Context, resource string, projectID, registrationID int64, user model.User, value any, event AuditEvent) (any, error) {
	return s.repository.UpdateRegistrationAudited(ctx, resource, projectID, registrationID, user, value, event)
}

// Delete 删除当前用户有权管理的登记记录，并要求仓储层同步写入审计日志。
func (s *Service) Delete(ctx context.Context, resource string, projectID, registrationID int64, user model.User, event AuditEvent) error {
	return s.repository.DeleteRegistrationAudited(ctx, resource, projectID, registrationID, user, event)
}

// ListVaccinations 查询犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Service) ListVaccinations(ctx context.Context, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	return s.repository.ListDogVaccinations(ctx, projectID, user, query)
}

// GetVaccination 读取犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Service) GetVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User) (model.DogVaccination, error) {
	return s.repository.GetDogVaccination(ctx, projectID, vaccinationID, user)
}

// CreateVaccination 创建犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CreateVaccination(ctx context.Context, projectID int64, user model.User, value model.DogVaccination, event AuditEvent) (model.DogVaccination, error) {
	return s.repository.CreateDogVaccinationAudited(ctx, projectID, user, value, event)
}

// CreateVaccinations 创建犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CreateVaccinations(ctx context.Context, projectID int64, user model.User, values []model.DogVaccination, event AuditEvent) ([]model.DogVaccination, error) {
	return s.repository.CreateDogVaccinationsAudited(ctx, projectID, user, values, event)
}

// UpdateVaccination 更新犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Service) UpdateVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User, value model.DogVaccination, event AuditEvent) (model.DogVaccination, error) {
	return s.repository.UpdateDogVaccinationAudited(ctx, projectID, vaccinationID, user, value, event)
}

// DeleteVaccination 删除犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Service) DeleteVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User, event AuditEvent) error {
	return s.repository.DeleteDogVaccinationAudited(ctx, projectID, vaccinationID, user, event)
}

// GetEpidemiology 读取发热登记关联的流行病学调查表。
func (s *Service) GetEpidemiology(ctx context.Context, projectID, feverID int64, user model.User) (model.EpidemiologySurvey, error) {
	return s.repository.GetEpidemiologySurvey(ctx, projectID, feverID, user)
}

// PutEpidemiology 新增或更新发热登记关联的流行病学调查，并同步记录审计信息。
func (s *Service) PutEpidemiology(ctx context.Context, projectID, feverID int64, user model.User, value model.EpidemiologySurvey, event AuditEvent) (model.EpidemiologySurvey, error) {
	return s.repository.PutEpidemiologySurveyAudited(ctx, projectID, feverID, user, value, event)
}
