// Package views（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：notification_center_test.go
// 功能说明：验证通知中心的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package views

import (
	"context"
	"strings"
	"testing"
)

// TestNotificationCenterRendersAllClinicalCategories 验证通知中心渲染全部临床分类的预期行为、异常边界和回归约束。
func TestNotificationCenterRendersAllClinicalCategories(t *testing.T) {
	var rendered strings.Builder
	if err := NotificationCenter("resource").Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, required := range []string{"消息中心", "危急值提醒", "会诊提醒", "床位提醒", "检查完成", "待审核", "data-notification-read-all"} {
		if !strings.Contains(html, required) {
			t.Fatalf("notification center is missing %q", required)
		}
	}
}
