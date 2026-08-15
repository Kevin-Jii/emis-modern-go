package aesthetic

import (
	"context"
	"errors"
	"testing"
)

type fileTestRepository struct {
	Repository
	attachmentCalls int
	previewCalls    int
}

func (r *fileTestRepository) AttachTreatmentFile(_ context.Context, actor Actor, treatmentID int64, input TreatmentAttachmentInput) (TreatmentAttachment, error) {
	r.attachmentCalls++
	return TreatmentAttachment{ID: 1, ProjectID: actor.ProjectID, TreatmentRecordID: treatmentID, FileID: input.FileID, SHA256: input.SHA256, Purpose: input.Purpose, Version: 1, TreatmentVersion: input.Version + 1}, nil
}

func (r *fileTestRepository) PreviewImport(_ context.Context, actor Actor, input ImportJobInput) (ImportJob, error) {
	r.previewCalls++
	return ImportJob{ID: 2, ProjectID: actor.ProjectID, ImportType: input.ImportType, FileName: input.FileName, ObjectKey: input.ObjectKey, Checksum: input.Checksum, Status: "PENDING", Version: 1}, nil
}

type fileClientStub struct {
	metadata PlatformFileMetadata
	err      error
}

func (c *fileClientStub) GetFileMetadata(context.Context, int64, int64) (PlatformFileMetadata, error) {
	return c.metadata, c.err
}

func TestTreatmentAttachmentChecksPurposeAndBusinessAssociation(t *testing.T) {
	digest := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	repository := &fileTestRepository{}
	files := &fileClientStub{metadata: PlatformFileMetadata{
		FileID: 11, ProjectID: 22, SHA256: digest, Purpose: "TREATMENT_PRE_PHOTO",
		BusinessType: "TREATMENT", BusinessID: "33", Status: "AVAILABLE",
	}}
	service := NewServiceWithFiles(repository, files)
	actor := Actor{ProjectID: 22, UserID: 44}
	input := TreatmentAttachmentInput{FileID: 11, SHA256: digest, Purpose: "BEFORE_PHOTO", Version: 1}

	if _, err := service.AttachTreatmentFile(context.Background(), actor, 33, input); err != nil {
		t.Fatalf("valid file association rejected: %v", err)
	}
	if repository.attachmentCalls != 1 {
		t.Fatalf("repository calls = %d", repository.attachmentCalls)
	}

	files.metadata.Purpose = "TREATMENT_POST_PHOTO"
	if _, err := service.AttachTreatmentFile(context.Background(), actor, 33, input); !errors.Is(err, ErrFileEvidence) {
		t.Fatalf("wrong purpose error = %v", err)
	}
	files.metadata.Purpose = "TREATMENT_PRE_PHOTO"
	files.metadata.BusinessID = "99"
	if _, err := service.AttachTreatmentFile(context.Background(), actor, 33, input); !errors.Is(err, ErrFileEvidence) {
		t.Fatalf("wrong business association error = %v", err)
	}
	if repository.attachmentCalls != 1 {
		t.Fatalf("invalid evidence reached repository: calls=%d", repository.attachmentCalls)
	}
}

func TestPreviewImportRequiresPlatformImportPurpose(t *testing.T) {
	digest := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	repository := &fileTestRepository{}
	files := &fileClientStub{metadata: PlatformFileMetadata{FileID: 7, ProjectID: 8, SHA256: digest, Purpose: "IMPORT_AESTHETIC", Status: "AVAILABLE"}}
	service := NewServiceWithFiles(repository, files)
	input := ImportJobInput{ImportType: "CUSTOMERS", FileID: 7, FileName: "customers.xlsx", SHA256: digest}
	value, err := service.PreviewImport(context.Background(), Actor{ProjectID: 8, UserID: 9}, input)
	if err != nil {
		t.Fatalf("valid import evidence rejected: %v", err)
	}
	if value.ObjectKey != "platform-file:7" || value.Checksum != digest || repository.previewCalls != 1 {
		t.Fatalf("preview normalization failed: value=%+v calls=%d", value, repository.previewCalls)
	}
	files.metadata.Purpose = "AESTHETIC_IMPORT"
	if _, err := service.PreviewImport(context.Background(), Actor{ProjectID: 8, UserID: 9}, input); err != nil {
		t.Fatalf("legacy import purpose rejected: %v", err)
	}
	files.metadata.Purpose = "CONSENT_DOCUMENT"
	if _, err := service.PreviewImport(context.Background(), Actor{ProjectID: 8, UserID: 9}, input); !errors.Is(err, ErrFileEvidence) {
		t.Fatalf("wrong import purpose error = %v", err)
	}
}
