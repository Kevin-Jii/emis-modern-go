// Package integration（集成）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：page_counter_visual_test.go
// 功能说明：验证页面的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// TestGeneratePageCounterFixture 验证页面的预期行为、异常边界和回归约束。
func TestGeneratePageCounterFixture(t *testing.T) {
	service, err := NewChromePrintService("", 30*time.Second)
	if err != nil {
		t.Skip("Chrome is not installed")
	}
	result, err := service.Render(context.Background(), PrintRequest{
		DocumentID: "page-counter",
		Parameters: map[string]string{
			"bodyHtml": `<section style="height:210mm;overflow:hidden"><span class="document-fillable-underline">第一页填写</span><p><mark style="background-color:#fde047">高亮文字</mark></p></section>` +
				`<section style="height:210mm;overflow:hidden;break-before:page"><figure style="margin:0"><figcaption>牙周图</figcaption><table style="margin-top:6mm;border-collapse:collapse"><tbody><tr><td style="padding:3mm;border:1px solid #667681;background-color:#dceef4">已选牙位 18</td><td style="padding:3mm;border:1px solid #667681">未选牙位 17</td></tr></tbody></table></figure></section>`,
			"headerHtml":  `<div style="height:14mm;background:#dcfce7">页码验证</div>`,
			"footerHtml":  `<div style="height:10mm;background:#e0e7ff">固定页脚 | 第 {{page.number}} / {{page.count}} 页</div>`,
			"paperSize":   "A4",
			"orientation": "PORTRAIT",
			"printCss":    `@page{margin:26mm 12mm 22mm 12mm !important;}`,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if pages := regexp.MustCompile(`/Type\s*/Page\b`).FindAll(result.Content, -1); len(pages) != 2 {
		t.Fatalf("page counter fixture must render exactly two pages, got %d", len(pages))
	}
	if err := os.WriteFile(filepath.Join(t.TempDir(), "page-counter.pdf"), result.Content, 0o600); err != nil {
		t.Fatal(err)
	}
}
