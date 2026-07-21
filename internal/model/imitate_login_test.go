package model

import (
	"strings"
	"testing"
)

func TestImitateLoginEntryValidation(t *testing.T) {
	valid := ImitateLoginEntry{EmployeeNo: "admin_1", VisitCard: "V-1", Mode: "1", SystemID: "SYS-1", PatientNumber: "MZ-1"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid entry rejected: %v", err)
	}

	tests := map[string]func(*ImitateLoginEntry){
		"missing employee":    func(entry *ImitateLoginEntry) { entry.EmployeeNo = "" },
		"employee whitespace": func(entry *ImitateLoginEntry) { entry.EmployeeNo = " admin" },
		"employee control":    func(entry *ImitateLoginEntry) { entry.EmployeeNo = "admin\nroot" },
		"visit punctuation":   func(entry *ImitateLoginEntry) { entry.VisitCard = "V/1" },
		"unsupported mode":    func(entry *ImitateLoginEntry) { entry.Mode = "7" },
		"long system id":      func(entry *ImitateLoginEntry) { entry.SystemID = strings.Repeat("S", 65) },
		"patient whitespace":  func(entry *ImitateLoginEntry) { entry.PatientNumber = "MZ 1" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			invalid := valid
			mutate(&invalid)
			if err := invalid.Validate(); err == nil {
				t.Fatal("invalid entry should be rejected")
			}
		})
	}

	valid.PatientNumber = ""
	if err := valid.Validate(); err != nil {
		t.Fatalf("optional patientNumber may be omitted: %v", err)
	}
}
