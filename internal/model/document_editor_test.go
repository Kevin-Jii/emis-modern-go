package model

import (
	"strings"
	"testing"
)

func TestParseDocumentFieldDefinitionsLegacyAndStructured(t *testing.T) {
	definitions, err := ParseDocumentFieldDefinitions([]DocumentTemplateProtectedField{
		{"id": "patient-name", "locked": true},
		{"key": "chiefComplaint", "label": "主诉", "type": "textarea", "section": "病史", "required": true},
		{"key": "allergy", "label": "过敏史", "type": "select", "options": []any{
			map[string]any{"label": "无", "value": "none"},
			map[string]any{"label": "有", "value": "yes"},
		}},
		{"key": "sex", "label": "性别", "type": "select", "dictionaryType": "SEX"},
		{"key": "diagnosis", "label": "诊断", "type": "select", "knowledge": map[string]any{"libraryCode": "DISEASE", "nodeCode": "MAIN"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if definitions[0].Key != "patient-name" || definitions[0].Type != "text" || !definitions[0].Readonly {
		t.Fatalf("legacy protected field not normalized: %+v", definitions[0])
	}
	if !definitions[1].Required || definitions[1].Section != "病史" {
		t.Fatalf("structured field lost metadata: %+v", definitions[1])
	}
	if len(definitions[2].Options) != 2 || definitions[3].DictionaryType != "SEX" ||
		definitions[4].Knowledge == nil || definitions[4].Knowledge.NodeCode != "MAIN" {
		t.Fatalf("option sources not parsed: %+v", definitions)
	}
}

func TestParseDocumentFieldDefinitionsRejectsInvalidSchema(t *testing.T) {
	cases := [][]DocumentTemplateProtectedField{
		{{"key": "a", "type": "select"}},   // 无选项源
		{{"key": "a"}, {"key": "a"}},       // 重复 key
		{{"key": "1bad"}},                  // 非法 key
		{{"key": "a", "type": "richtext"}}, // 不支持类型
		{{"key": "a", "type": "select", "options": []any{map[string]any{"label": "x"}}}},  // 空 value
		{{"key": "a", "type": "select", "knowledge": map[string]any{"libraryCode": "L"}}}, // 知识库引用不完整
	}
	for index, raw := range cases {
		if _, err := ParseDocumentFieldDefinitions(raw); err == nil {
			t.Fatalf("case %d: invalid schema must be rejected", index)
		}
	}
}

func TestValidateDocumentFieldValuesDraftVsComplete(t *testing.T) {
	definitions, err := ParseDocumentFieldDefinitions([]DocumentTemplateProtectedField{
		{"key": "chiefComplaint", "type": "textarea", "required": true},
		{"key": "temperature", "type": "number"},
		{"key": "allergy", "type": "select", "options": []any{map[string]any{"label": "无", "value": "none"}}},
		{"key": "visitDate", "type": "date"},
	})
	if err != nil {
		t.Fatal(err)
	}
	missing, invalid := ValidateDocumentFieldValues(definitions, map[string]any{
		"temperature": "hot", "allergy": "maybe", "visitDate": "2026/01/01", "unknownKey": "x",
	}, false)
	if len(missing) != 0 {
		t.Fatalf("draft must allow missing required fields: %v", missing)
	}
	if len(invalid) != 4 {
		t.Fatalf("invalid values not reported: %v", invalid)
	}
	missing, invalid = ValidateDocumentFieldValues(definitions, map[string]any{"temperature": 36.7}, true)
	if len(missing) != 1 || missing[0] != "chiefComplaint" || len(invalid) != 0 {
		t.Fatalf("complete validation wrong: missing=%v invalid=%v", missing, invalid)
	}
}

func TestComposeDocumentContentSubstitutesFieldTokens(t *testing.T) {
	definitions, err := ParseDocumentFieldDefinitions([]DocumentTemplateProtectedField{
		{"key": "chiefComplaint", "type": "textarea", "required": true},
		{"key": "allergy", "type": "select", "options": []any{map[string]any{"label": "无过敏", "value": "none"}}},
		{"key": "symptoms", "type": "checkbox", "options": []any{
			map[string]any{"label": "发热", "value": "fever"},
			map[string]any{"label": "咳嗽", "value": "cough"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	content, missing := ComposeDocumentContent(
		`<p>主诉：{{field.chiefComplaint}}</p><p>过敏：{{ field.allergy }}</p><p>{{field.symptoms}}</p><p>{{field.absent}}</p>`,
		definitions,
		map[string]any{"chiefComplaint": "<b>腹痛</b>", "allergy": "none", "symptoms": []any{"fever", "cough"}},
	)
	if !strings.Contains(content, "&lt;b&gt;腹痛&lt;/b&gt;") || !strings.Contains(content, "无过敏") ||
		!strings.Contains(content, "发热、咳嗽") {
		t.Fatalf("composed content wrong: %s", content)
	}
	if len(missing) != 1 || missing[0] != "absent" {
		t.Fatalf("missing token field not reported: %v", missing)
	}
}
