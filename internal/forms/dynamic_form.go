// Package forms 是平台共享的动态表单能力（动态表单平台化第 1 步自
// internal/firstaid 迁入）：模型、仓储契约与应用服务。表结构与接口
// 保持不变，数据落在独立库 emis_forms（见 migrations/forms）。
package forms

import (
	"context"
	"encoding/json"
	"errors"
)

var (
	// ErrFormCodeConflict 表单编码在全局唯一约束下冲突。
	ErrFormCodeConflict = errors.New("dynamic form code conflict")
	// ErrUnavailable 动态表单服务未装配（如 emis_forms 不可达）时返回。
	ErrUnavailable = errors.New("dynamic form service unavailable")
)

const (
	DynamicFormDesignModule = "DYNAMIC_FORM_DESIGNER"
	DynamicFormRecordModule = "DYNAMIC_FORM_RECORD"
)

type Document struct {
	ID             string          `json:"id"`
	ProjectID      int64           `json:"projectId"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Status         string          `json:"status"`
	Definition     json.RawMessage `json:"definition"`
	StorageVersion int64           `json:"storageVersion"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

type Record struct {
	ID          int64           `json:"recordId"`
	ProjectID   int64           `json:"projectId"`
	FormID      string          `json:"formId"`
	FormCode    string          `json:"formCode"`
	SubjectType string          `json:"subjectType"`
	SubjectID   string          `json:"subjectId"`
	Values      json.RawMessage `json:"values"`
	Status      string          `json:"status"`
	Version     int64           `json:"version"`
	CreatedBy   int64           `json:"createdBy"`
	UpdatedBy   int64           `json:"updatedBy"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

type RecordQuery struct {
	FormCode    string
	SubjectType string
	SubjectID   string
	PageNum     int
	PageSize    int
}

// Repository 是动态表单持久化契约，由 internal/formsstore 实现。
type Repository interface {
	ListDynamicForms(context.Context) ([]Document, error)
	GetDynamicForm(context.Context, string) (Document, error)
	SaveDynamicForm(context.Context, int64, int64, Document) (Document, error)
	DeleteDynamicForm(context.Context, string, int64) error
	ListDynamicFormRecords(context.Context, int64, RecordQuery) ([]Record, int64, error)
	GetDynamicFormRecord(context.Context, int64, int64) (Record, error)
	CreateDynamicFormRecord(context.Context, int64, int64, Record) (Record, error)
	UpdateDynamicFormRecord(context.Context, int64, int64, int64, Record) (Record, error)
	DeleteDynamicFormRecord(context.Context, int64, int64, int64) error
}

// Service 暴露动态表单用例；repository 为 nil 时各方法返回
// ErrUnavailable，handler 映射为 500 而不是 panic（平台降级启动）。
type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListForms(ctx context.Context) ([]Document, error) {
	if s == nil || s.repository == nil {
		return nil, ErrUnavailable
	}
	return s.repository.ListDynamicForms(ctx)
}

func (s *Service) GetForm(ctx context.Context, formID string) (Document, error) {
	if s == nil || s.repository == nil {
		return Document{}, ErrUnavailable
	}
	return s.repository.GetDynamicForm(ctx, formID)
}

func (s *Service) SaveForm(ctx context.Context, projectID, actorID int64, form Document) (Document, error) {
	if s == nil || s.repository == nil {
		return Document{}, ErrUnavailable
	}
	return s.repository.SaveDynamicForm(ctx, projectID, actorID, form)
}

func (s *Service) DeleteForm(ctx context.Context, formID string, version int64) error {
	if s == nil || s.repository == nil {
		return ErrUnavailable
	}
	return s.repository.DeleteDynamicForm(ctx, formID, version)
}

func (s *Service) ListFormRecords(ctx context.Context, projectID int64, query RecordQuery) ([]Record, int64, error) {
	if s == nil || s.repository == nil {
		return nil, 0, ErrUnavailable
	}
	return s.repository.ListDynamicFormRecords(ctx, projectID, query)
}

func (s *Service) GetFormRecord(ctx context.Context, projectID, recordID int64) (Record, error) {
	if s == nil || s.repository == nil {
		return Record{}, ErrUnavailable
	}
	return s.repository.GetDynamicFormRecord(ctx, projectID, recordID)
}

func (s *Service) CreateFormRecord(ctx context.Context, projectID, actorID int64, record Record) (Record, error) {
	if s == nil || s.repository == nil {
		return Record{}, ErrUnavailable
	}
	return s.repository.CreateDynamicFormRecord(ctx, projectID, actorID, record)
}

func (s *Service) UpdateFormRecord(ctx context.Context, projectID, actorID, recordID int64, record Record) (Record, error) {
	if s == nil || s.repository == nil {
		return Record{}, ErrUnavailable
	}
	return s.repository.UpdateDynamicFormRecord(ctx, projectID, actorID, recordID, record)
}

func (s *Service) DeleteFormRecord(ctx context.Context, projectID, recordID, version int64) error {
	if s == nil || s.repository == nil {
		return ErrUnavailable
	}
	return s.repository.DeleteDynamicFormRecord(ctx, projectID, recordID, version)
}
