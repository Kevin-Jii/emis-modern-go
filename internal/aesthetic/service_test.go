package aesthetic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type dynamicConsentRepository struct {
	Repository
	templateInput  ConsentTemplateInput
	signatureInput ConsentSignatureInput
}

func (r *dynamicConsentRepository) CreateConsentTemplate(_ context.Context, actor Actor, input ConsentTemplateInput) (ConsentTemplate, error) {
	r.templateInput = input
	return ConsentTemplate{ID: 1, ProjectID: actor.ProjectID, DynamicFormID: input.DynamicFormID, DynamicFormVersion: input.DynamicFormVersion, DefinitionSHA256: input.DefinitionSHA256, Version: 1}, nil
}

func (r *dynamicConsentRepository) SignConsent(_ context.Context, actor Actor, input ConsentSignatureInput) (ConsentSignature, error) {
	r.signatureInput = input
	return ConsentSignature{ID: 2, ProjectID: actor.ProjectID, ConsentTemplateID: input.ConsentTemplateID, FormData: input.FormData, FormDataSHA256: input.FormDataSHA256, Evidence: input.Evidence, Version: 1}, nil
}

func TestBootstrapReturnsImplementedCapabilityStatus(t *testing.T) {
	result, err := NewService().Bootstrap(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProjectID != 42 || result.Service != "aesthetic" {
		t.Fatalf("unexpected bootstrap identity: %+v", result)
	}
	wantKeys := []string{"customers", "catalog", "appointments", "consultations", "orders", "treatments", "follow-ups", "daily-closes", "imports"}
	if len(result.Modules) != len(wantKeys) {
		t.Fatalf("unexpected modules: %+v", result.Modules)
	}
	for index, key := range wantKeys {
		if result.Modules[index].Key != key || result.Modules[index].Status != "ready" {
			t.Fatalf("unexpected module at %d: %+v", index, result.Modules[index])
		}
	}
}

func TestBootstrapRejectsInvalidProject(t *testing.T) {
	_, err := NewService().Bootstrap(context.Background(), 0)
	if !errors.Is(err, ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
}

func TestDynamicConsentUsesDefinitionAndFormDataHashesWithoutPlatformFiles(t *testing.T) {
	repository := &dynamicConsentRepository{}
	service := NewService(repository)
	actor := Actor{ProjectID: 12, UserID: 77}
	definition := json.RawMessage(`{"code":"CONSENT","version":2}`)
	definitionHash := rawJSONSHA256(definition)
	template, err := service.CreateConsentTemplate(context.Background(), actor, ConsentTemplateInput{
		TemplateCode: "CONSENT", TemplateName: "Consent", TemplateRevision: 2,
		DynamicFormID: "form-consent", DynamicFormVersion: 2,
		DefinitionSnapshot: definition, DefinitionSHA256: strings.ToUpper(definitionHash),
	})
	if err != nil {
		t.Fatal(err)
	}
	if template.DynamicFormID != "form-consent" || repository.templateInput.DefinitionSHA256 != definitionHash {
		t.Fatalf("template=%+v input=%+v", template, repository.templateInput)
	}

	formData := json.RawMessage(`{"confirmed":true}`)
	formDataHash := rawJSONSHA256(formData)
	evidence := SignatureEvidence{
		SignerUserID: actor.UserID, SignerName: "Customer", SignerRole: "CUSTOMER", Method: "DRAWN_SIGNATURE",
		SignedAt: time.Now().UTC(), SignatureDigest: strings.Repeat("a", 64),
		SignedContentHash: ConsentContentHash(definitionHash, formDataHash), IPAddress: "127.0.0.1", UserAgent: "test",
	}
	signed, err := service.SignConsent(context.Background(), actor, ConsentSignatureInput{
		ConsentTemplateID: 1, CustomerID: 2, TemplateVersion: 1,
		FormData: formData, FormDataSHA256: strings.ToUpper(formDataHash), Evidence: evidence,
	})
	if err != nil {
		t.Fatal(err)
	}
	if signed.ID != 2 || repository.signatureInput.FormDataSHA256 != formDataHash || signed.Evidence.SignedContentHash != ConsentContentHash(definitionHash, formDataHash) {
		t.Fatalf("signature=%+v input=%+v", signed, repository.signatureInput)
	}
}

func TestDynamicConsentRejectsMismatchedSnapshotHash(t *testing.T) {
	service := NewService(&dynamicConsentRepository{})
	_, err := service.CreateConsentTemplate(context.Background(), Actor{ProjectID: 12, UserID: 77}, ConsentTemplateInput{
		TemplateCode: "CONSENT", TemplateName: "Consent", TemplateRevision: 1,
		DynamicFormID: "form-consent", DynamicFormVersion: 1,
		DefinitionSnapshot: json.RawMessage(`{"version":1}`), DefinitionSHA256: strings.Repeat("f", 64),
	})
	if !errors.Is(err, ErrSignatureEvidence) {
		t.Fatalf("expected signature evidence error, got %v", err)
	}
}
