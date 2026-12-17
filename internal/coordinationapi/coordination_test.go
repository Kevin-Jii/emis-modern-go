// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：coordination_test.go
// 功能说明：验证协同的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationapi

import (
	"net/http"
	"testing"
)

// TestCoordinationPathUsesNestedRESTMethods 验证协同REST的预期行为、异常边界和回归约束。
func TestCoordinationPathUsesNestedRESTMethods(t *testing.T) {
	if !coordinationPathAllowsMethod(0, http.MethodGet) || !coordinationPathAllowsMethod(0, http.MethodPost) {
		t.Fatal("coordination collection must support GET and POST")
	}
	if !coordinationPathAllowsMethod(7, http.MethodPut) || !coordinationPathAllowsMethod(7, http.MethodDelete) {
		t.Fatal("coordination detail must support PUT and DELETE")
	}
	if coordinationPathAllowsMethod(7, http.MethodPost) || coordinationPathAllowsMethod(0, http.MethodDelete) {
		t.Fatal("legacy all-POST behavior must not leak into nested REST")
	}
}
