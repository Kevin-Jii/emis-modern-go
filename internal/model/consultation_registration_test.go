// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：consultation_registration_test.go
// 功能说明：验证会诊登记的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"testing"
)

// TestConsultationRegistrationInputNormalizesAuthenticatedEmployee 验证会诊登记输入员工的预期行为、异常边界和回归约束。
func TestConsultationRegistrationInputNormalizesAuthenticatedEmployee(t *testing.T) {
	user := User{ID: 7, Username: "nurse", EmployeeNo: "N001"}
	command, err := (ConsultationRegistrationSignInput{
		SignTime: "2026-07-21 09:30:00", ConsultationSequenceCSV: "CST-1, CST-2", DepartmentCode: "ER-01",
	}).Normalize(user)
	if err != nil {
		t.Fatal(err)
	}
	if command.EmployeeNo != "N001" || len(command.ConsultationSequences) != 2 || command.ConsultationSequences[1] != "CST-2" {
		t.Fatalf("unexpected normalized command: %#v", command)
	}
	employeeNo, err := (ConsultationRegistrationListQuery{EmployeeNo: "nurse"}).Normalize(user)
	if err != nil || employeeNo != "N001" {
		t.Fatalf("authenticated username alias must resolve to employee number: %q %v", employeeNo, err)
	}
}

// TestConsultationRegistrationInputRejectsImpersonationAndInvalidBatch 验证会诊登记输入批量的预期行为、异常边界和回归约束。
func TestConsultationRegistrationInputRejectsImpersonationAndInvalidBatch(t *testing.T) {
	user := User{ID: 7, Username: "nurse", EmployeeNo: "N001"}
	_, err := (ConsultationRegistrationListQuery{EmployeeNo: "N002"}).Normalize(user)
	if !errors.Is(err, ErrConsultationRegistrationIdentityMismatch) {
		t.Fatalf("expected identity mismatch, got %v", err)
	}
	_, err = (ConsultationRegistrationSignInput{
		EmployeeNo: "N001", SignTime: "2026-07-21 09:30:00", ConsultationSequenceCSV: "CST-1,CST-1",
	}).Normalize(user)
	if !errors.Is(err, ErrConsultationRegistrationValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}
