package model

// ConsultationRegistrationModule is the project-scoped permission module for
// the legacy not-menu-consultation-reg entry point.
const ConsultationRegistrationModule = "NOT_MENU_CONSULTATION_REG"

// ConsultationRegistrationRow preserves the fields the legacy sign-in page
// rendered. The Go service deliberately does not populate this DTO until the
// HIS/EMIS consultation source contract is verified.
type ConsultationRegistrationRow struct {
	ConsultationSequence string `json:"cstSeq"`
	PatientName          string `json:"cstNam"`
	Diagnosis            string `json:"cstZd"`
	Topic                string `json:"hzTopic"`
	DepartmentName       string `json:"cstDepName"`
	VisitCard            string `json:"vstCad"`
	NotifiedAt           string `json:"cstTzDat"`
}

type ConsultationRegistrationListQuery struct {
	EmployeeNo string
}

type ConsultationRegistrationSignInput struct {
	EmployeeNo              string `json:"employeeNo"`
	SignTime                string `json:"signTime"`
	ConsultationSequenceCSV string `json:"consultationSequenceCsv"`
	DepartmentCode          string `json:"departmentCode"`
}
