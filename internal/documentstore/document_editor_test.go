package documentstore

import (
	"errors"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestPrepareDocumentContentComposesAndValidates(t *testing.T) {
	template := model.DocumentTemplate{
		BodyHTML: `<p>主诉：{{field.chiefComplaint}}</p>`,
		ProtectedFields: []model.DocumentTemplateProtectedField{
			{"key": "chiefComplaint", "label": "主诉", "type": "textarea", "required": true},
		},
	}
	content, valuesJSON, err := prepareDocumentContent(template, model.DocumentInput{
		FieldValues: map[string]any{"chiefComplaint": "腹痛"},
	}, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "腹痛") || !strings.Contains(valuesJSON, "chiefComplaint") {
		t.Fatalf("composed content/values wrong: %s %s", content, valuesJSON)
	}
	_, _, err = prepareDocumentContent(template, model.DocumentInput{FieldValues: map[string]any{}}, true, nil)
	var fieldErr *ErrDocumentFieldValuesInvalid
	if !errors.As(err, &fieldErr) || len(fieldErr.Missing) != 1 {
		t.Fatalf("final without required field must report missing: %v", err)
	}
	// 草稿允许必填暂缺，但未知键仍拒绝。
	if _, _, err := prepareDocumentContent(template, model.DocumentInput{
		ContentHTML: "<p>草稿</p>", FieldValues: map[string]any{},
	}, false, nil); err != nil {
		t.Fatalf("draft must allow missing required: %v", err)
	}
	if _, _, err := prepareDocumentContent(template, model.DocumentInput{
		ContentHTML: "<p>草稿</p>", FieldValues: map[string]any{"nope": "x"},
	}, false, nil); err == nil {
		t.Fatal("unknown field key must be rejected")
	}
}
