// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：imitate_login.go
// 功能说明：定义模拟登录相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const imitateLoginIdentifierMaxLength = 64

var imitateLoginIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

// ImitateLoginEntry 定义模拟登录登录条目使用的数据结构。
type ImitateLoginEntry struct {
	EmployeeNo    string `json:"employeeNo"`
	VisitCard     string `json:"visitCard"`
	Mode          string `json:"mode"`
	SystemID      string `json:"systemId"`
	PatientNumber string `json:"patientNumber,omitempty"`
}

// Validate 校验模拟登录所需的员工号、就诊卡、模式、系统标识及模式相关患者号。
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

// validateImitateLoginIdentifier 校验模拟登录，并保持调用方约定的输入、输出和错误边界。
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

// ImitateLoginAvailability 定义模拟登录登录使用的数据结构。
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
