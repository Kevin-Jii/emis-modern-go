package views

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestDashboardRendersAccountSettings(t *testing.T) {
	data := PortalPageData{
		User: model.User{
			ID: 7, EmployeeNo: "E1007", RealName: "张医生", DeptName: "急诊科",
			Phone: "13800138000", Email: "doctor@example.com",
		},
		UserInitial: "张",
		CurrentTime: "2026年7月25日 22:24:36",
	}
	var output bytes.Buffer
	if err := DashboardPage(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	markup := output.String()
	for _, expected := range []string{
		"修改个人信息", "修改密码", "/api/v1/auth/profile", "/api/v1/auth/password",
		"data-account-menu-trigger", "data-account-dialog=\"profile\"", "data-account-dialog=\"password\"",
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("dashboard account settings missing %q", expected)
		}
	}
}
