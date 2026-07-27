package views

import (
	"context"
	"strings"
	"testing"
)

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
