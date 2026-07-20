package model

import "fmt"

// ThirdLoginForSzyyyEntry is the non-secret context accepted from the legacy
// third-party entry URL. Passwords, client credentials and opaque encrypted
// values are intentionally excluded until the upstream contract is verified.
type ThirdLoginForSzyyyEntry struct {
	EmployeeNo    string `json:"employeeNo"`
	SystemID      string `json:"systemId"`
	HospitalCode  string `json:"hospitalCode"`
	ContextSource string `json:"contextSource,omitempty"`
}

func (entry ThirdLoginForSzyyyEntry) Validate() error {
	if entry.EmployeeNo == "" {
		return fmt.Errorf("employeeNo 不能为空")
	}
	if entry.SystemID == "" {
		return fmt.Errorf("systemId 不能为空")
	}
	if entry.HospitalCode == "" {
		return fmt.Errorf("hospitalCode 不能为空")
	}
	if entry.ContextSource != "" && entry.ContextSource != "query" && entry.ContextSource != "encrypted" {
		return fmt.Errorf("contextSource 必须是 query 或 encrypted")
	}
	return nil
}

// ThirdLoginForSzyyyAvailability describes the deliberate migration boundary.
type ThirdLoginForSzyyyAvailability struct {
	ProjectID    int64  `json:"projectId"`
	ModuleCode   string `json:"moduleCode"`
	SourcePrefix string `json:"sourcePrefix"`
	TableName    string `json:"tableName"`
	LegacyRoute  string `json:"legacyRoute"`
	Status       string `json:"status"`
	ErrorCode    string `json:"errorCode"`
	Reason       string `json:"reason"`
}
