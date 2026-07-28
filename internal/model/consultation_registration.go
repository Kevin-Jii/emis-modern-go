// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：consultation_registration.go
// 功能说明：定义会诊登记相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ConsultationRegistrationModule 定义会诊登记模块使用的固定值或共享状态。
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

// ConsultationRegistrationRow 定义会诊登记使用的数据结构。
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

// Normalize 规范化会诊登记列表的员工号筛选，并校验其与当前用户身份的一致性。
func (query ConsultationRegistrationListQuery) Normalize(user User) (string, error) {
	return normalizeConsultationEmployee(query.EmployeeNo, user)
}

// Normalize 校验签入用户、员工号和签入时间，并构建可供存储层执行的会诊签入命令。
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

// normalizeConsultationEmployee 归一化会诊员工，并保持调用方约定的输入、输出和错误边界。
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

// consultationValidationError 执行会诊错误，并保持调用方约定的输入、输出和错误边界。
func consultationValidationError(message string) error {
	return fmt.Errorf("%w: %s", ErrConsultationRegistrationValidation, message)
}
