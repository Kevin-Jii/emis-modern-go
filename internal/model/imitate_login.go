package model

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const imitateLoginIdentifierMaxLength = 64

var imitateLoginIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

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
	if err := validateImitateLoginIdentifier("employeeNo", entry.EmployeeNo, true); err != nil {
		return err
	}
	if err := validateImitateLoginIdentifier("visitCard", entry.VisitCard, true); err != nil {
		return err
	}
	switch entry.Mode {
	case "1", "2", "3", "4", "5", "6":
	default:
		return fmt.Errorf("mode 必须是 1 至 6")
	}
	if err := validateImitateLoginIdentifier("systemId", entry.SystemID, true); err != nil {
		return err
	}
	return validateImitateLoginIdentifier("patientNumber", entry.PatientNumber, false)
}

func validateImitateLoginIdentifier(field, value string, required bool) error {
	if value == "" {
		if required {
			return fmt.Errorf("%s 不能为空", field)
		}
		return nil
	}
	if strings.TrimSpace(value) != value {
		return fmt.Errorf("%s 不能包含首尾空白", field)
	}
	if !utf8.ValidString(value) || len(value) > imitateLoginIdentifierMaxLength || !imitateLoginIdentifierPattern.MatchString(value) {
		return fmt.Errorf("%s 格式无效", field)
	}
	return nil
}

// ImitateLoginAvailability describes only migration capability. It contains
// no credential, patient context, or target-address field by design.
type ImitateLoginAvailability struct {
	ProjectID        int64    `json:"projectId"`
	ModuleCode       string   `json:"moduleCode"`
	SourcePrefix     string   `json:"sourcePrefix"`
	TableName        string   `json:"tableName"`
	Status           string   `json:"status"`
	ErrorCode        string   `json:"errorCode"`
	Reason           string   `json:"reason"`
	MissingContracts []string `json:"missingContracts"`
}
