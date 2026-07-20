package model

import "testing"

func TestImitateLoginEntryValidation(t *testing.T) {
	valid := ImitateLoginEntry{EmployeeNo: "admin", VisitCard: "V-1", Mode: "1", SystemID: "SYS-1"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid entry rejected: %v", err)
	}
	invalid := valid
	invalid.Mode = "7"
	if err := invalid.Validate(); err == nil {
		t.Fatal("unsupported mode should be rejected")
	}
}
