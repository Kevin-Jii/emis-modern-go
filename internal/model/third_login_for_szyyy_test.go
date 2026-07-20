package model

import "testing"

func TestThirdLoginForSzyyyEntryValidation(t *testing.T) {
	valid := ThirdLoginForSzyyyEntry{
		EmployeeNo:    "1001",
		SystemID:      "2002903",
		HospitalCode:  "11",
		ContextSource: "query",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid entry rejected: %v", err)
	}
	invalid := valid
	invalid.ContextSource = "password"
	if err := invalid.Validate(); err == nil {
		t.Fatal("unsupported context source should be rejected")
	}
}
