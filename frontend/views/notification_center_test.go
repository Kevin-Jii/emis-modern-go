package views

import (
	"context"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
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

func TestNurseSchedulePageRendersPeriodModesAndGlobalNotification(t *testing.T) {
	data := NurseSchedulePageData{
		User:        model.User{RealName: "测试护士"},
		UserInitial: "护",
		Projects:    []model.Project{{ID: 12, Name: "急诊综合系统"}},
		ProjectID:   12,
		CanUpdate:   true,
	}
	var rendered strings.Builder
	if err := NurseSchedulePage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, required := range []string{"护士排班", "data-schedule-mode=\"7\"", "data-schedule-mode=\"14\"", "data-schedule-mode=\"month\"", "data-notification-center", "保存排班"} {
		if !strings.Contains(html, required) {
			t.Fatalf("nurse schedule page is missing %q", required)
		}
	}
}
