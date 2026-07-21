package model

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ConsultationRegistrationModule is the project-scoped permission module for
// the legacy not-menu-consultation-reg entry point.
const ConsultationRegistrationModule = "NOT_MENU_CONSULTATION_REG"

const (
	ConsultationRegistrationSourceEMIS   = "EMIS"
	ConsultationRegistrationSourceJinyun = "JINYUN"
)

var (
	ErrConsultationRegistrationValidation       = errors.New("invalid consultation registration input")
	ErrConsultationRegistrationIdentityMismatch = errors.New("consultation employee does not match authenticated user")

	consultationEmployeePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	consultationSequencePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,63}$`)
	consultationDepartmentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

// ConsultationRegistrationRow is the normalized pending-consultation shape
// consumed by the migrated Vue page. Patient identity fields always come from
// the project-scoped patients table rather than from denormalized input.
type ConsultationRegistrationRow struct {
	ConsultationSequence string `json:"cstSeq"`
	PatientName          string `json:"cstNam"`
	Diagnosis            string `json:"cstZd"`
	Topic                string `json:"hzTopic"`
	DepartmentName       string `json:"cstDepName"`
	VisitCard            string `json:"vstCad"`
	NotifiedAt           string `json:"cstTzDat"`
	Version              int64  `json:"version"`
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

type ConsultationRegistrationSignCommand struct {
	EmployeeNo            string
	SignTime              time.Time
	ConsultationSequences []string
	DepartmentCode        string
}

type ConsultationRegistrationAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// Normalize binds a list request to the authenticated employee. The legacy
// empid query parameter is accepted only when it names that same principal.
func (query ConsultationRegistrationListQuery) Normalize(user User) (string, error) {
	return normalizeConsultationEmployee(query.EmployeeNo, user)
}

// Normalize validates and parses the complete sign command before a database
// transaction starts. A batch is deliberately bounded to keep locking finite.
func (input ConsultationRegistrationSignInput) Normalize(user User) (ConsultationRegistrationSignCommand, error) {
	if user.ID <= 0 || strings.TrimSpace(user.Username) == "" {
		return ConsultationRegistrationSignCommand{}, consultationValidationError("当前登录用户身份无效")
	}
	employeeNo, err := normalizeConsultationEmployee(input.EmployeeNo, user)
	if err != nil {
		return ConsultationRegistrationSignCommand{}, err
	}

	signTimeText := strings.TrimSpace(input.SignTime)
	signTime, err := time.ParseInLocation("2006-01-02 15:04:05", signTimeText, time.Local)
	if err != nil {
		return ConsultationRegistrationSignCommand{}, consultationValidationError("signTime 必须使用 YYYY-MM-DD HH:mm:ss 格式")
	}

	sequenceText := strings.TrimSpace(input.ConsultationSequenceCSV)
	if sequenceText == "" || len(sequenceText) > 6499 {
		return ConsultationRegistrationSignCommand{}, consultationValidationError("consultationSequenceCsv 必须包含 1 至 100 个会诊序号")
	}
	parts := strings.Split(sequenceText, ",")
	if len(parts) == 0 || len(parts) > 100 {
		return ConsultationRegistrationSignCommand{}, consultationValidationError("consultationSequenceCsv 必须包含 1 至 100 个会诊序号")
	}
	sequences := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		sequence := strings.TrimSpace(part)
		if !consultationSequencePattern.MatchString(sequence) {
			return ConsultationRegistrationSignCommand{}, consultationValidationError("会诊序号格式无效")
		}
		if _, exists := seen[sequence]; exists {
			return ConsultationRegistrationSignCommand{}, consultationValidationError("会诊序号不能重复")
		}
		seen[sequence] = struct{}{}
		sequences = append(sequences, sequence)
	}

	departmentCode := strings.TrimSpace(input.DepartmentCode)
	if departmentCode != "" && !consultationDepartmentPattern.MatchString(departmentCode) {
		return ConsultationRegistrationSignCommand{}, consultationValidationError("departmentCode 科室编码格式无效")
	}
	return ConsultationRegistrationSignCommand{
		EmployeeNo: employeeNo, SignTime: signTime,
		ConsultationSequences: sequences, DepartmentCode: departmentCode,
	}, nil
}

func normalizeConsultationEmployee(requested string, user User) (string, error) {
	principal := strings.TrimSpace(user.EmployeeNo)
	if principal == "" {
		principal = strings.TrimSpace(user.Username)
	}
	if !consultationEmployeePattern.MatchString(principal) {
		return "", consultationValidationError("当前登录用户缺少有效工号")
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return principal, nil
	}
	if username := strings.TrimSpace(user.Username); username != "" && requested == username {
		return principal, nil
	}
	if !consultationEmployeePattern.MatchString(requested) {
		return "", consultationValidationError("employeeNo 工号格式无效")
	}
	if requested != principal {
		return "", ErrConsultationRegistrationIdentityMismatch
	}
	return principal, nil
}

func consultationValidationError(message string) error {
	return fmt.Errorf("%w: %s", ErrConsultationRegistrationValidation, message)
}
