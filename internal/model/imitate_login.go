package model

import "fmt"

// ImitateLoginEntry is the validated, non-secret context received from the
// legacy third-party entry link. It intentionally has no password or token
// field because the current Go service cannot verify the upstream contract.
type ImitateLoginEntry struct {
	EmployeeNo    string `json:"employeeNo"`
	VisitCard     string `json:"visitCard"`
	Mode          string `json:"mode"`
	SystemID      string `json:"systemId"`
	PatientNumber string `json:"patientNumber,omitempty"`
}

func (entry ImitateLoginEntry) Validate() error {
	if entry.EmployeeNo == "" {
		return fmt.Errorf("employeeNo 不能为空")
	}
	if entry.VisitCard == "" {
		return fmt.Errorf("visitCard 不能为空")
	}
	switch entry.Mode {
	case "1", "2", "3", "4", "5", "6":
	default:
		return fmt.Errorf("mode 必须是 1 至 6")
	}
	if entry.SystemID == "" {
		return fmt.Errorf("systemId 不能为空")
	}
	return nil
}
