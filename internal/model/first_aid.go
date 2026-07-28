package model

import "encoding/json"

const (
	FirstAidApplicationModule = "FIRST_AID_APP"
	DynamicFormDesignModule   = "DYNAMIC_FORM_DESIGNER"
	DynamicFormRecordModule   = "DYNAMIC_FORM_RECORD"
)

type FirstAidDynamicFormDocument struct {
	ID             string          `json:"id"`
	ProjectID      int64           `json:"projectId"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Status         string          `json:"status"`
	Definition     json.RawMessage `json:"definition"`
	StorageVersion int64           `json:"storageVersion"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

type FirstAidDynamicFormRecord struct {
	ID          int64           `json:"recordId"`
	ProjectID   int64           `json:"projectId"`
	FormID      string          `json:"formId"`
	FormCode    string          `json:"formCode"`
	SubjectType string          `json:"subjectType"`
	SubjectID   string          `json:"subjectId"`
	Values      json.RawMessage `json:"values"`
	Status      string          `json:"status"`
	Version     int64           `json:"version"`
	CreatedBy   int64           `json:"createdBy"`
	UpdatedBy   int64           `json:"updatedBy"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

type FirstAidDynamicFormRecordQuery struct {
	FormCode    string
	SubjectType string
	SubjectID   string
	PageNum     int
	PageSize    int
}
