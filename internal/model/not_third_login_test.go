package model

import "testing"

func TestNotThirdLoginEntryValidation(t *testing.T) {
	valid := NotThirdLoginEntry{EmployeeNo: "E-1", SystemID: "SYS-1", HospitalCode: "11"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid entry rejected: %v", err)
	}
	for name, invalid := range map[string]NotThirdLoginEntry{
		"employee": {SystemID: "SYS-1", HospitalCode: "11"},
		"system":   {EmployeeNo: "E-1", HospitalCode: "11"},
		"hospital": {EmployeeNo: "E-1", SystemID: "SYS-1"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := invalid.Validate(); err == nil {
				t.Fatal("missing required context should be rejected")
			}
		})
	}
}
