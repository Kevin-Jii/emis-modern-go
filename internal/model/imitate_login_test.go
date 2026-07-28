// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：imitate_login_test.go
// 功能说明：验证模拟登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"strings"
	"testing"
)

// TestImitateLoginEntryValidation 验证模拟登录条目的预期行为、异常边界和回归约束。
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
