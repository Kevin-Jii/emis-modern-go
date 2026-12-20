package model

import "testing"

func TestValidateHealthEducationCatalogItemInputRequiresVerifiedFields(t *testing.T) {
	enabled := HealthEducationEnableStateEnabled
	input := HealthEducationCatalogItemInput{
		ItemNo: "00101", ItemName: "入院宣教", EnableState: &enabled, Content: "介绍病区环境",
	}
	if err := ValidateHealthEducationCatalogItemInput(input, true); err != nil {
		t.Fatalf("valid catalog item was rejected: %v", err)
	}
	input.ItemName = ""
	if err := ValidateHealthEducationCatalogItemInput(input, true); err == nil {
		t.Fatal("itemName must be required")
	}
	input.ItemName = "入院宣教"
	invalid := 2
	input.EnableState = &invalid
	if err := ValidateHealthEducationCatalogItemInput(input, true); err == nil {
		t.Fatal("enableState outside 0/1/3 must be rejected")
	}
	input.EnableState = &enabled
	input.Version = 0
	if err := ValidateHealthEducationCatalogItemInput(input, false); err == nil {
		t.Fatal("update must require version")
	}
}
