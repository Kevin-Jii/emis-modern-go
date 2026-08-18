// Package aesthetic contains the application-facing contract for the aesthetic service.
package aesthetic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidProject = errors.New("project ID must be positive")

// Capability describes a bounded area owned by the aesthetic service. A planned
// capability is deliberately not an assertion that its operational API exists.
type Capability struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type Bootstrap struct {
	ProjectID int64        `json:"projectId"`
	Service   string       `json:"service"`
	Modules   []Capability `json:"modules"`
}

type Service struct {
	repository Repository
	files      PlatformFileClient
}

func NewServiceWithFiles(repository Repository, files PlatformFileClient) *Service {
	return &Service{repository: repository, files: files}
}

func NewService(repositories ...Repository) *Service {
	var repository Repository
	if len(repositories) > 0 {
		repository = repositories[0]
	}
	return &Service{repository: repository}
}

// Bootstrap returns only the bounded capabilities represented by the initial
// aesthetic schema. Operational APIs will promote their status separately.
func (s *Service) Bootstrap(_ context.Context, projectID int64) (Bootstrap, error) {
	if projectID <= 0 {
		return Bootstrap{}, ErrInvalidProject
	}
	return Bootstrap{
		ProjectID: projectID,
		Service:   "aesthetic",
		Modules: []Capability{
			{Key: "customers", Name: "客户档案", Status: "ready"},
			{Key: "catalog", Name: "项目与套餐", Status: "ready"},
			{Key: "appointments", Name: "资源预约", Status: "ready"},
			{Key: "consultations", Name: "咨询方案", Status: "ready"},
			{Key: "orders", Name: "订单收退款", Status: "ready"},
			{Key: "treatments", Name: "治疗记录", Status: "ready"},
			{Key: "follow-ups", Name: "随访", Status: "ready"},
			{Key: "daily-closes", Name: "日结报表", Status: "ready"},
			{Key: "imports", Name: "导入任务", Status: "ready"},
		},
	}, nil
}

func (s *Service) Repository() Repository {
	if s == nil {
		return nil
	}
	return s.repository
}

func (s *Service) AttachTreatmentFile(ctx context.Context, actor Actor, treatmentID int64, input TreatmentAttachmentInput) (TreatmentAttachment, error) {
	if s == nil || s.repository == nil || s.files == nil || actor.ProjectID <= 0 || actor.UserID <= 0 || treatmentID <= 0 || input.FileID <= 0 || input.Version <= 0 || !isSHA256(input.SHA256) {
		return TreatmentAttachment{}, ErrFileEvidence
	}
	purpose := strings.ToUpper(strings.TrimSpace(input.Purpose))
	if purpose != "CONSENT" && purpose != "BEFORE_PHOTO" && purpose != "AFTER_PHOTO" && purpose != "CLINICAL_DOCUMENT" {
		return TreatmentAttachment{}, ErrFileEvidence
	}
	metadata, err := s.files.GetFileMetadata(ctx, actor.ProjectID, input.FileID)
	if err != nil {
		return TreatmentAttachment{}, err
	}
	platformPurpose := map[string]string{
		"CONSENT": "CONSENT_DOCUMENT", "BEFORE_PHOTO": "TREATMENT_PRE_PHOTO",
		"AFTER_PHOTO": "TREATMENT_POST_PHOTO", "CLINICAL_DOCUMENT": "TREATMENT_DOCUMENT",
	}[purpose]
	if metadata.ProjectID != actor.ProjectID || metadata.FileID != input.FileID || !strings.EqualFold(metadata.SHA256, input.SHA256) || strings.ToUpper(metadata.Status) != "AVAILABLE" || strings.ToUpper(metadata.Purpose) != platformPurpose {
		return TreatmentAttachment{}, ErrFileEvidence
	}
	if metadata.BusinessType != "" && (strings.ToUpper(metadata.BusinessType) != "TREATMENT" || metadata.BusinessID != fmt.Sprintf("%d", treatmentID)) {
		return TreatmentAttachment{}, ErrFileEvidence
	}
	input.Purpose = purpose
	input.SHA256 = strings.ToLower(input.SHA256)
	return s.repository.AttachTreatmentFile(ctx, actor, treatmentID, input)
}

func (s *Service) CreateConsentTemplate(ctx context.Context, actor Actor, input ConsentTemplateInput) (ConsentTemplate, error) {
	if s == nil || s.repository == nil {
		return ConsentTemplate{}, ErrFileEvidence
	}
	if strings.TrimSpace(input.DynamicFormID) != "" {
		if input.DynamicFormVersion <= 0 || len(input.DefinitionSnapshot) == 0 || !isSHA256(input.DefinitionSHA256) || !strings.EqualFold(rawJSONSHA256(input.DefinitionSnapshot), input.DefinitionSHA256) {
			return ConsentTemplate{}, ErrSignatureEvidence
		}
		input.DynamicFormID = strings.TrimSpace(input.DynamicFormID)
		input.DefinitionSHA256 = strings.ToLower(input.DefinitionSHA256)
		return s.repository.CreateConsentTemplate(ctx, actor, input)
	}
	if s.files == nil || input.FileID <= 0 || !isSHA256(input.FileSHA256) {
		return ConsentTemplate{}, ErrFileEvidence
	}
	metadata, err := s.files.GetFileMetadata(ctx, actor.ProjectID, input.FileID)
	if err != nil {
		return ConsentTemplate{}, err
	}
	if metadata.ProjectID != actor.ProjectID || metadata.FileID != input.FileID || !strings.EqualFold(metadata.SHA256, input.FileSHA256) || strings.ToUpper(metadata.Status) != "AVAILABLE" || strings.ToUpper(metadata.Purpose) != "CONSENT_DOCUMENT" {
		return ConsentTemplate{}, ErrFileEvidence
	}
	input.FileSHA256 = strings.ToLower(input.FileSHA256)
	return s.repository.CreateConsentTemplate(ctx, actor, input)
}

func (s *Service) SignConsent(ctx context.Context, actor Actor, input ConsentSignatureInput) (ConsentSignature, error) {
	if s == nil || s.repository == nil || input.Evidence.SignerUserID != actor.UserID {
		return ConsentSignature{}, ErrFileEvidence
	}
	if err := ValidateSignatureEvidence(input.Evidence); err != nil {
		return ConsentSignature{}, err
	}
	if len(input.FormData) > 0 {
		if !isSHA256(input.FormDataSHA256) || !strings.EqualFold(rawJSONSHA256(input.FormData), input.FormDataSHA256) {
			return ConsentSignature{}, ErrSignatureEvidence
		}
		input.FormDataSHA256 = strings.ToLower(input.FormDataSHA256)
		return s.repository.SignConsent(ctx, actor, input)
	}
	if s.files == nil || input.FileID <= 0 || !isSHA256(input.FileSHA256) {
		return ConsentSignature{}, ErrFileEvidence
	}
	metadata, err := s.files.GetFileMetadata(ctx, actor.ProjectID, input.FileID)
	if err != nil {
		return ConsentSignature{}, err
	}
	if metadata.ProjectID != actor.ProjectID || metadata.FileID != input.FileID || !strings.EqualFold(metadata.SHA256, input.FileSHA256) || strings.ToUpper(metadata.Status) != "AVAILABLE" || strings.ToUpper(metadata.Purpose) != "CONSENT_DOCUMENT" {
		return ConsentSignature{}, ErrFileEvidence
	}
	input.FileSHA256 = strings.ToLower(input.FileSHA256)
	return s.repository.SignConsent(ctx, actor, input)
}

func rawJSONSHA256(value json.RawMessage) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, value); err != nil {
		return ""
	}
	digest := sha256.Sum256(compact.Bytes())
	return hex.EncodeToString(digest[:])
}

func (s *Service) PreviewImport(ctx context.Context, actor Actor, input ImportJobInput) (ImportJob, error) {
	if s == nil || s.repository == nil || s.files == nil || input.FileID <= 0 || !isSHA256(input.SHA256) {
		return ImportJob{}, ErrFileEvidence
	}
	metadata, err := s.files.GetFileMetadata(ctx, actor.ProjectID, input.FileID)
	if err != nil {
		return ImportJob{}, err
	}
	purpose := strings.ToUpper(strings.TrimSpace(metadata.Purpose))
	if metadata.ProjectID != actor.ProjectID || metadata.FileID != input.FileID || !strings.EqualFold(metadata.SHA256, input.SHA256) || strings.ToUpper(metadata.Status) != "AVAILABLE" || (purpose != "IMPORT_AESTHETIC" && purpose != "AESTHETIC_IMPORT") {
		return ImportJob{}, ErrFileEvidence
	}
	input.Checksum = strings.ToLower(input.SHA256)
	input.ObjectKey = fmt.Sprintf("platform-file:%d", input.FileID)
	return s.repository.PreviewImport(ctx, actor, input)
}
