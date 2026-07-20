package model

import (
	"fmt"
	"strings"
)

// NotThirdLoginEntry is the non-secret context accepted from the legacy
// /thirdLogin entry. It intentionally has no password, token, URL, or decoded
// CanShuZ field because the upstream SSO contract is not verified.
type NotThirdLoginEntry struct {
	EmployeeNo           string `json:"employeeNo"`
	SystemID             string `json:"systemId"`
	HospitalCode         string `json:"hospitalCode"`
	LegacyContextPresent bool   `json:"legacyContextPresent"`
}

func (entry NotThirdLoginEntry) Validate() error {
	if strings.TrimSpace(entry.EmployeeNo) == "" {
		return fmt.Errorf("employeeNo 不能为空")
	}
	if strings.TrimSpace(entry.SystemID) == "" {
		return fmt.Errorf("systemId 不能为空")
	}
	if strings.TrimSpace(entry.HospitalCode) == "" {
		return fmt.Errorf("hospitalCode 不能为空")
	}
	return nil
}
