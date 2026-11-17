package loading_test

import (
	"testing"

	"emis-desktop/internal/loading"
	"github.com/egoist/mygo/ui"
)

func TestOverlayShowsMessageAndIgnoresDismiss(t *testing.T) {
	open := true
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Text(c, "底层内容")
		if ui.Button(c, "底层按钮").Clicked() {
			t.Fatal("加载遮罩不应让底层按钮被点到")
		}
		loading.Overlay(c, open, "正在登录…")
	}, 800, 600)
	if !tt.HasText("正在登录…") {
		t.Fatalf("打开遮罩时应看到加载文案: %q", tt.Texts())
	}
	if err := tt.Click("底层按钮"); err == nil {
		t.Fatal("加载遮罩应挡住底层按钮")
	}
	tt.Key(0, ui.KeyEscape)
	if !open || !tt.HasText("正在登录…") {
		t.Fatalf("Escape 不应关闭加载遮罩: open=%v texts=%q", open, tt.Texts())
	}
	tt.ClickAt(8, 8)
	if !open || !tt.HasText("正在登录…") {
		t.Fatalf("点击遮罩不应关闭加载: open=%v texts=%q", open, tt.Texts())
	}
	open = false
	tt.Frame()
	if tt.HasText("正在登录…") {
		t.Fatalf("关闭后应卸下加载遮罩: %q", tt.Texts())
	}
}

func TestInlineAndStatusShowSpinnerMessage(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			loading.Status(c, "正在读取跨院区应用…")
			loading.Inline(c, "正在加载管理数据…")
		})
	}, 800, 600)
	if !tt.HasText("正在读取跨院区应用…") || !tt.HasText("正在加载管理数据…") {
		t.Fatalf("行内加载应显示文案: %q", tt.Texts())
	}
}
