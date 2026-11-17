package overlay_test

import (
	"testing"
	"time"

	"emis-desktop/internal/overlay"
	"github.com/egoist/mygo/ui"
)

func overlayTester(view func(c *ui.Context), motion bool) *ui.Tester {
	return ui.NewTesterWith(view, 800, 600, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: !motion},
	})
}

func TestDialogOpensClosesAndDismisses(t *testing.T) {
	open := false
	tt := overlayTester(func(c *ui.Context) {
		if ui.Button(c, "打开对话框").Clicked() {
			open = true
		}
		overlay.Dialog(c, &open, func() {
			ui.Text(c, "对话框内容")
			if ui.Button(c, "关闭对话框").Clicked() {
				open = false
			}
		})
	}, false)
	if tt.HasText("对话框内容") {
		t.Fatal("关闭时应隐藏对话框内容")
	}
	if err := tt.Click("打开对话框"); err != nil {
		t.Fatal(err)
	}
	if !open || !tt.HasText("对话框内容") {
		t.Fatalf("打开后应看到对话框: open=%v texts=%q", open, tt.Texts())
	}
	if err := tt.Click("关闭对话框"); err != nil {
		t.Fatal(err)
	}
	if open || tt.HasText("对话框内容") {
		t.Fatalf("关闭后应卸下对话框: open=%v texts=%q", open, tt.Texts())
	}

	if err := tt.Click("打开对话框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if open || tt.HasText("对话框内容") {
		t.Fatalf("Escape 应关闭对话框: open=%v texts=%q", open, tt.Texts())
	}

	if err := tt.Click("打开对话框"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(8, 8)
	if open || tt.HasText("对话框内容") {
		t.Fatalf("点击遮罩应关闭对话框: open=%v texts=%q", open, tt.Texts())
	}
}

func TestDrawerOpensClosesAndKeepsPanelClicks(t *testing.T) {
	open := false
	tt := overlayTester(func(c *ui.Context) {
		if ui.Button(c, "打开抽屉").Clicked() {
			open = true
		}
		overlay.Drawer(c, &open, func() {
			ui.Text(c, "抽屉内容")
			if ui.Button(c, "关闭抽屉").Clicked() {
				open = false
			}
		})
	}, false)
	if err := tt.Click("打开抽屉"); err != nil {
		t.Fatal(err)
	}
	if !open || !tt.HasText("抽屉内容") {
		t.Fatalf("打开后应看到抽屉: open=%v texts=%q", open, tt.Texts())
	}
	if err := tt.Click("抽屉内容"); err != nil {
		t.Fatal(err)
	}
	if !open || !tt.HasText("抽屉内容") {
		t.Fatalf("点击抽屉内容不应关闭: open=%v texts=%q", open, tt.Texts())
	}
	tt.ClickAt(8, 300)
	if open || tt.HasText("抽屉内容") {
		t.Fatalf("点击遮罩应关闭抽屉: open=%v texts=%q", open, tt.Texts())
	}
}

func TestDialogExitAnimationKeepsContentUntilFinished(t *testing.T) {
	open := true
	tt := overlayTester(func(c *ui.Context) {
		overlay.Dialog(c, &open, func() {
			ui.Text(c, "退出动画")
		})
	}, true)
	if !tt.HasText("退出动画") {
		t.Fatalf("打开时应看到内容: %q", tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("退出动画") {
		t.Fatalf("进入动画结束后应仍能看到内容: %q", tt.Texts())
	}
	open = false
	tt.Frame()
	if !tt.HasText("退出动画") {
		t.Fatal("退出动画进行中应继续绘制内容")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.HasText("退出动画") {
		t.Fatalf("退出动画结束后应卸下内容: %q", tt.Texts())
	}
}
