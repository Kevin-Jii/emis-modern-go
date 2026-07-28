// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：account_test.go
// 功能说明：验证账户的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/url"
	"strings"
	"testing"
)

// TestValidateAccountProfile 验证校验账户个人资料的预期行为、异常边界和回归约束。
func TestValidateAccountProfile(t *testing.T) {
	input, err := validateAccountProfile(url.Values{
		"realName":    {"  张医生  "},
		"phonenumber": {"+86 138-0013-8000"},
		"email":       {"doctor@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if input.RealName != "张医生" || input.Phone != "+86 138-0013-8000" || input.Email != "doctor@example.com" {
		t.Fatalf("unexpected normalized profile: %+v", input)
	}
}

// TestValidateAccountProfileRejectsInvalidContactFields 验证校验账户个人资料字段的预期行为、异常边界和回归约束。
func TestValidateAccountProfileRejectsInvalidContactFields(t *testing.T) {
	tests := []struct {
		name    string
		values  url.Values
		message string
	}{
		{name: "missing name", values: url.Values{"realName": {" "}}, message: "姓名不能为空"},
		{name: "invalid phone", values: url.Values{"realName": {"张医生"}, "phonenumber": {"13800ext"}}, message: "手机号格式不正确"},
		{name: "invalid email", values: url.Values{"realName": {"张医生"}, "email": {"not-an-email"}}, message: "邮箱格式不正确"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := validateAccountProfile(test.values)
			if err == nil || err.Error() != test.message {
				t.Fatalf("expected %q, got %v", test.message, err)
			}
		})
	}
}

// TestValidateAccountPassword 验证校验账户密码的预期行为、异常边界和回归约束。
func TestValidateAccountPassword(t *testing.T) {
	input, err := validateAccountPassword(url.Values{
		"currentPassword": {"old-pass-123"},
		"newPassword":     {"new-pass-456"},
		"confirmPassword": {"new-pass-456"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if input.CurrentPassword != "old-pass-123" || input.NewPassword != "new-pass-456" {
		t.Fatalf("unexpected password input: %+v", input)
	}
}

// TestValidateAccountPasswordRejectsUnsafeValues 验证校验账户密码的预期行为、异常边界和回归约束。
func TestValidateAccountPasswordRejectsUnsafeValues(t *testing.T) {
	tests := []struct {
		name    string
		values  url.Values
		message string
	}{
		{name: "missing current", values: url.Values{"newPassword": {"new-pass-456"}, "confirmPassword": {"new-pass-456"}}, message: "请输入原密码"},
		{name: "short new", values: url.Values{"currentPassword": {"old-pass"}, "newPassword": {"short"}, "confirmPassword": {"short"}}, message: "新密码至少需要8个字符"},
		{name: "mismatch", values: url.Values{"currentPassword": {"old-pass"}, "newPassword": {"new-pass-456"}, "confirmPassword": {"new-pass-789"}}, message: "两次输入的新密码不一致"},
		{name: "unchanged", values: url.Values{"currentPassword": {"same-pass"}, "newPassword": {"same-pass"}, "confirmPassword": {"same-pass"}}, message: "新密码不能与原密码相同"},
		{name: "bcrypt limit", values: url.Values{"currentPassword": {"old-pass"}, "newPassword": {strings.Repeat("a", 73)}, "confirmPassword": {strings.Repeat("a", 73)}}, message: "密码不能超过72个字节"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := validateAccountPassword(test.values)
			if err == nil || err.Error() != test.message {
				t.Fatalf("expected %q, got %v", test.message, err)
			}
		})
	}
}
