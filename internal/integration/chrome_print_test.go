// Package integration（集成）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：chrome_print_test.go
// 功能说明：验证浏览器打印的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestDocumentPrintHTMLComposesTemplateAndEscapesFields 验证文档打印页面内容模板字段的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLComposesTemplateAndEscapesFields(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": `<h1>{{document.title}}</h1><main>{{document.content}}</main><p>{{patient.name}}</p>`,
		"bodyHtml":         `<p>Clinical <strong>content</strong></p>`,
		"title":            `<unsafe>`,
		"patientName":      `A & B`,
		"paperSize":        "A3",
		"orientation":      "LANDSCAPE",
		"margins":          `{"top":10,"right":11,"bottom":12,"left":13}`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`<h1>&lt;unsafe&gt;</h1>`, `<main><p>Clinical <strong>content</strong></p></main>`,
		`<p>A &amp; B</p>`, `@page{size:A3 landscape !important;margin:10mm 11mm 12mm 13mm !important;}`,
		`default-src 'none'`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("rendered HTML is missing %q: %s", expected, markup)
		}
	}
}

// TestDocumentPrintHTMLDoesNotRecursivelyInsertTemplate 验证文档打印页面内容模板的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLDoesNotRecursivelyInsertTemplate(t *testing.T) {
	templateBody := `<h1>{{document.title}}</h1><p>{{document.content}}</p>`
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": templateBody,
		"bodyHtml":         templateBody,
		"title":            "Test",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(markup, "<h1>Test</h1>") != 1 || strings.Contains(markup, "{{document.content}}") {
		t.Fatalf("template must render once without unresolved content tokens: %s", markup)
	}
}

// TestDocumentPrintHTMLDoesNotReapplyTemplateToComposedBody 验证文档打印页面内容模板的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLDoesNotReapplyTemplateToComposedBody(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": `<section data-template-shell><main>{{document.content}}</main><span>{{page.number}} / {{page.count}}</span></section>`,
		"bodyHtml":         `<!-- editor metadata --><article class="clinical-document" data-document-composed-template="true"><h1>{{document.title}}</h1><p>已组合正文</p></article>`,
		"headerHtml":       `<div data-region="header">{{hospital.name}}</div>`,
		"footerHtml":       `<div data-region="footer">医师：{{doctor.name}}</div>`,
		"printCss":         `.clinical-document{font-size:14px;}`,
		"title":            "急诊病历",
		"hospitalName":     "惠亚医院",
		"doctorName":       "李医生",
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`<article class="clinical-document" data-document-composed-template="true"><h1>急诊病历</h1><p>已组合正文</p></article>`,
		`<div class="document-print-header"><div data-region="header">惠亚医院</div></div>`,
		`<div class="document-print-footer"><div data-region="footer">医师：李医生</div></div>`,
		`.clinical-document{font-size:14px;}`,
		`@page{@bottom-center{content:"第 " counter(page) " / " counter(pages) " 页";}}`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("composed document print HTML is missing %q: %s", expected, markup)
		}
	}
	if strings.Contains(markup, "data-template-shell") || strings.Count(markup, "已组合正文") != 1 {
		t.Fatalf("composed document body must not be wrapped in the template again: %s", markup)
	}
}

// TestDocumentPrintHTMLOnlyHonorsComposedMarkerOnRoot 验证文档打印页面内容的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLOnlyHonorsComposedMarkerOnRoot(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": `<section data-template-shell>{{document.content}}</section>`,
		"bodyHtml":         `<article><div data-document-composed-template="true">嵌套标记</div></article>`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(markup, `<section data-template-shell><article>`) {
		t.Fatalf("nested marker must not suppress normal template composition: %s", markup)
	}
}

// TestDocumentPrintHTMLDoesNotPrependSlotlessTemplateToCompleteBody 验证文档打印页面内容模板的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLDoesNotPrependSlotlessTemplateToCompleteBody(t *testing.T) {
	templateBody := `<article data-repro><h1>{{document.title}}</h1><p>病程记录</p></article>`
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": templateBody,
		"bodyHtml":         `<article data-repro><h1>急诊首次病程记录</h1><p>病程记录</p></article>`,
		"title":            "急诊首次病程记录",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(markup, "data-repro") != 1 || strings.Contains(markup, `<div class="document-print-content">`) {
		t.Fatalf("slotless complete document must render once: %s", markup)
	}
	if !strings.Contains(markup, `<body class="document-print-content"><article data-repro>`) {
		t.Fatalf("slotless content must stay a direct body child while receiving print defaults: %s", markup)
	}
}

// TestDocumentPrintHTMLAcceptsWhitespaceInContentToken 验证文档打印页面内容令牌的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLAcceptsWhitespaceInContentToken(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": `<main>{{ document.content }}</main>`,
		"bodyHtml":         `<p>病程记录</p>`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(markup, "病程记录") != 1 || strings.Contains(markup, "document.content") {
		t.Fatalf("spaced document content token must be replaced once: %s", markup)
	}
}

// TestDocumentPrintHTMLRendersFixedHeaderFooterAndHospitalName 验证文档打印页面内容渲染的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLRendersFixedHeaderFooterAndHospitalName(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml":     `<p>患者文书</p>`,
		"headerHtml":   `<div data-region="header">{{ hospital.name }}</div>`,
		"footerHtml":   `<div data-region="footer">{{HOSPITAL.NAME}}</div>`,
		"hospitalName": `<惠亚医院>`,
		"paperSize":    "A4",
		"orientation":  "PORTRAIT",
		"margins":      `{"top":10,"right":11,"bottom":12,"left":13}`,
		"printCss":     `@page{margin:24mm 11mm 22mm 13mm !important;}`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`@page{size:A4 portrait !important;margin:10mm 11mm 12mm 13mm !important;}`,
		`.document-print-header{position:fixed;top:0;left:0;right:0;height:14mm;overflow:hidden;z-index:1000;}`,
		`.document-print-footer{position:fixed;bottom:0;left:0;right:0;height:10mm;overflow:hidden;z-index:1000;}`,
		`.document-print-content{padding-top:14mm;padding-bottom:10mm;box-decoration-break:clone;-webkit-box-decoration-break:clone;}`,
		`<div class="document-print-header"><div data-region="header">&lt;惠亚医院&gt;</div></div>`,
		`<div class="document-print-footer"><div data-region="footer">&lt;惠亚医院&gt;</div></div>`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("rendered HTML is missing %q: %s", expected, markup)
		}
	}
	if strings.Count(markup, "&lt;惠亚医院&gt;") != 2 || hospitalNameTokenPattern.MatchString(markup) {
		t.Fatalf("hospital token must be escaped and resolved in both fixed regions: %s", markup)
	}
	frontendPageRule := `@page{margin:24mm 11mm 22mm 13mm !important;}`
	backendPageRule := `@page{size:A4 portrait !important;margin:10mm 11mm 12mm 13mm !important;}`
	if strings.Index(markup, backendPageRule) < strings.Index(markup, frontendPageRule) {
		t.Fatalf("backend page geometry must override persisted frontend print CSS: %s", markup)
	}
}

// TestDocumentPrintHTMLPreservesHighlightAndChartBackgroundColors 验证文档打印页面内容的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLPreservesHighlightAndChartBackgroundColors(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml": `<mark style="background-color:#fde047">重点文字</mark><figure style="background:#cffafe">牙周图</figure>`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`-webkit-print-color-adjust:exact;print-color-adjust:exact;`,
		`background-color:#fde047`,
		`background:#cffafe`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("print HTML is missing background color support %q: %s", expected, markup)
		}
	}
}

// TestDocumentPrintHTMLAddsScopedTableDefaults 验证文档打印页面内容表格的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLAddsScopedTableDefaults(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml": `<table><thead><tr><th>牙位</th></tr></thead><tbody><tr><td>18</td></tr></tbody></table>`,
		"printCss": `.document-print-content td{border-color:#111;}`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`:where(.document-print-content table){width:100%;max-width:100%;border-collapse:collapse;border-spacing:0;table-layout:fixed;}`,
		`:where(.document-print-content th,.document-print-content td){padding:1.5mm;border:1px solid #cfd8dc;vertical-align:top;overflow-wrap:anywhere;word-break:break-word;}`,
		`:where(.document-print-content th){background:#f3f6f8;font-weight:650;}`,
		`:where(.document-print-content thead){display:table-header-group;}`,
		`:where(.document-print-content tfoot){display:table-footer-group;}`,
		`:where(.document-print-content tr){break-inside:avoid;page-break-inside:avoid;}`,
		`<body class="document-print-content"><table>`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("print HTML is missing scoped table default %q: %s", expected, markup)
		}
	}
	defaults := strings.Index(markup, `:where(.document-print-content table)`)
	override := strings.Index(markup, `.document-print-content td{border-color:#111;}`)
	if defaults < 0 || override < defaults {
		t.Fatalf("template print CSS must be able to override table defaults: %s", markup)
	}
}

// TestDocumentPrintHTMLKeepsHistoricalPeriodontalChartRegionsTogether 验证文档打印页面内容的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLKeepsHistoricalPeriodontalChartRegionsTogether(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml": `<figure data-periodontal-chart="legacy-payload"><figcaption>牙周图</figcaption><section>牙位图</section><div>牙面图例</div></figure>`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`figure[data-periodontal-chart]{break-inside:auto!important;page-break-inside:auto!important;}`,
		`figure[data-periodontal-chart]>figcaption{break-after:avoid;page-break-after:avoid;}`,
		`figure[data-periodontal-chart]>section{break-inside:avoid;page-break-inside:avoid;}`,
		`figure[data-periodontal-chart]>div:last-child{break-before:avoid;page-break-before:avoid;}`,
		`<figure data-periodontal-chart="legacy-payload"><figcaption>牙周图</figcaption><section>牙位图</section><div>牙面图例</div></figure>`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("print HTML is missing periodontal pagination support %q: %s", expected, markup)
		}
	}
}

// TestDocumentPrintHTMLReplacesPageTokensAndStylesFillableUnderline 验证文档打印页面内容页面令牌的预期行为、异常边界和回归约束。
func TestDocumentPrintHTMLReplacesPageTokensAndStylesFillableUnderline(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml":   `<span class="document-fillable-underline">可填写文字</span>`,
		"footerHtml": `第 {{ page.number }} / {{PAGE.COUNT}} 页`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`@page{@bottom-center{content:"第 " counter(page) " / " counter(pages) " 页";}}`,
		`.document-fillable-underline{display:inline-block;min-width:4em;padding:0 .25em;border-bottom:1px solid currentColor;text-decoration:none;}`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("print HTML is missing page/fillable support %q: %s", expected, markup)
		}
	}
	if pageNumberTokenPattern.MatchString(markup) || pageCountTokenPattern.MatchString(markup) {
		t.Fatalf("page tokens must not remain unresolved: %s", markup)
	}
	if strings.Contains(markup, "第  /  页") {
		t.Fatalf("page token labels must move with the generated page counter: %s", markup)
	}
}

// TestDocumentPageCSSSupportsLabelOrientation 验证文档页面标签的预期行为、异常边界和回归约束。
func TestDocumentPageCSSSupportsLabelOrientation(t *testing.T) {
	css := documentPageCSS(map[string]string{"paperSize": "LABEL", "orientation": "LANDSCAPE"})
	if !strings.Contains(css, "size:150mm 100mm") {
		t.Fatalf("unexpected label page CSS: %s", css)
	}
}

// TestChromePrintArgumentsKeepInputAndOutputExplicit 验证浏览器打印输入的预期行为、异常边界和回归约束。
func TestChromePrintArgumentsKeepInputAndOutputExplicit(t *testing.T) {
	args := chromePrintArguments("/tmp/job", "/tmp/job/input file.html", "/tmp/job/output.pdf")
	joined := strings.Join(args, "\n")
	if !strings.Contains(joined, "--print-to-pdf=/tmp/job/output.pdf") || !strings.Contains(joined, "file:///tmp/job/input%20file.html") {
		t.Fatalf("unexpected chrome arguments: %v", args)
	}
}

// TestChromePrintServiceRendersWithInstalledBrowser 验证浏览器打印服务渲染的预期行为、异常边界和回归约束。
func TestChromePrintServiceRendersWithInstalledBrowser(t *testing.T) {
	service, err := NewChromePrintService("", 30*time.Second)
	if err != nil {
		t.Skip("Chrome is not installed")
	}
	result, err := service.Render(context.Background(), PrintRequest{
		DocumentID: "42",
		Parameters: map[string]string{
			"title":            "PDF integration test",
			"templateBodyHtml": "<h1>{{document.title}}</h1>{{document.content}}",
			"bodyHtml":         "<p>Rendered by Chrome</p>",
			"paperSize":        "A4",
			"orientation":      "PORTRAIT",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ContentType != "application/pdf" || len(result.Content) < 5 || string(result.Content[:5]) != "%PDF-" {
		t.Fatalf("invalid PDF result: contentType=%s size=%d", result.ContentType, len(result.Content))
	}
}

// TestChromePrintServiceRendersSlotlessCompleteBodyAsOnePage 验证浏览器打印服务渲染页面的预期行为、异常边界和回归约束。
func TestChromePrintServiceRendersSlotlessCompleteBodyAsOnePage(t *testing.T) {
	service, err := NewChromePrintService("", 30*time.Second)
	if err != nil {
		t.Skip("Chrome is not installed")
	}
	result, err := service.Render(context.Background(), PrintRequest{
		DocumentID: "43",
		Parameters: map[string]string{
			"title":            "急诊首次病程记录",
			"templateBodyHtml": `<article data-repro style="height:240mm"><h1>{{document.title}}</h1></article>`,
			"bodyHtml":         `<article data-repro style="height:240mm"><h1>急诊首次病程记录</h1></article>`,
			"paperSize":        "A4",
			"orientation":      "PORTRAIT",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pageObjects := regexp.MustCompile(`/Type\s*/Page\b`).FindAll(result.Content, -1)
	if len(pageObjects) != 1 {
		t.Fatalf("slotless complete document must render as one PDF page, got %d", len(pageObjects))
	}
}

// TestChromePrintServiceRendersFixedRegionsWithoutAddingPages 验证浏览器打印服务渲染页面的预期行为、异常边界和回归约束。
func TestChromePrintServiceRendersFixedRegionsWithoutAddingPages(t *testing.T) {
	service, err := NewChromePrintService("", 30*time.Second)
	if err != nil {
		t.Skip("Chrome is not installed")
	}
	result, err := service.Render(context.Background(), PrintRequest{
		DocumentID: "44",
		Parameters: map[string]string{
			"bodyHtml":     `<section style="height:210mm;overflow:hidden"><h1>第一页正文</h1></section><section style="height:210mm;overflow:hidden"><h1>第二页正文</h1></section>`,
			"headerHtml":   `<div>{{hospital.name}} - 病例文书</div>`,
			"footerHtml":   `<div>打印页脚</div>`,
			"hospitalName": "惠亚医院",
			"paperSize":    "A4",
			"orientation":  "PORTRAIT",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pageObjects := regexp.MustCompile(`/Type\s*/Page\b`).FindAll(result.Content, -1)
	if len(pageObjects) != 2 {
		t.Fatalf("fixed header/footer must not add blank PDF pages, got %d", len(pageObjects))
	}
}

// TestChromePrintServiceKeepsOnePageWithFixedRegions 验证浏览器打印服务页面的预期行为、异常边界和回归约束。
func TestChromePrintServiceKeepsOnePageWithFixedRegions(t *testing.T) {
	service, err := NewChromePrintService("", 30*time.Second)
	if err != nil {
		t.Skip("Chrome is not installed")
	}
	result, err := service.Render(context.Background(), PrintRequest{
		DocumentID: "45",
		Parameters: map[string]string{
			"bodyHtml":    `<article style="height:240mm;overflow:hidden"><h1>单页正文</h1></article>`,
			"headerHtml":  `<div style="height:14mm">单页页眉</div>`,
			"footerHtml":  `<div style="height:10mm">单页页脚</div>`,
			"paperSize":   "A4",
			"orientation": "PORTRAIT",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pageObjects := regexp.MustCompile(`/Type\s*/Page\b`).FindAll(result.Content, -1)
	if len(pageObjects) != 1 {
		t.Fatalf("fixed header/footer must keep a fitting document on one PDF page, got %d", len(pageObjects))
	}
}

// TestChromePrintServiceDoesNotClaimUnsupportedPrintPayloads 验证浏览器打印服务打印的预期行为、异常边界和回归约束。
func TestChromePrintServiceDoesNotClaimUnsupportedPrintPayloads(t *testing.T) {
	service := &ChromePrintService{}
	_, err := service.Render(context.Background(), PrintRequest{TemplateCode: "external-printer-template"})
	if err == nil || PublicErrorCode(err) != string(ErrorUnavailable) {
		t.Fatalf("unsupported print payload must remain explicitly unavailable: %v", err)
	}
}

// TestDocumentPrintTokensAllowSpacesAndCase 验证编辑器写出的带空格/
// 大小写 token 与 hospital/page 一致被替换，不原样印到 PDF。
func TestDocumentPrintTokensAllowSpacesAndCase(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"templateBodyHtml": `<h1>{{ DOCUMENT.TITLE }}</h1><p>{{ patient.name }} {{Patient.VisitNo}} {{ doctor.name }} {{document.date}}</p>`,
		"title":            "入院护理评估单",
		"patientName":      "张三",
		"visitNo":          "V-100",
		"doctorName":       "李护士",
		"date":             "2026-07-21 08:00:00",
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"入院护理评估单", "张三", "V-100", "李护士", "2026-07-21"} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("markup missing %q: %s", expected, markup)
		}
	}
	if strings.Contains(markup, "{{") {
		t.Fatalf("unresolved token leaked into print HTML: %s", markup)
	}
}

func TestDocumentPrintHTMLSignatureTokens(t *testing.T) {
	markup, err := documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml":       `<p>签名：{{signature.name}} {{signature.date}} {{signature.image}}</p>`,
		"signedByName":   "王医生",
		"signedAt":       "2026-12-21 10:00:00",
		"signatureImage": "data:image/png;base64,AAAA",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(markup, "王医生") || !strings.Contains(markup, "2026-12-21 10:00:00") ||
		!strings.Contains(markup, `src="data:image/png;base64,AAAA"`) ||
		strings.Contains(markup, "{{signature") {
		t.Fatalf("signature tokens not replaced: %s", markup)
	}
	// 非 data URI 的签名图值清空，不注入任意地址。
	markup, err = documentPrintHTML(PrintRequest{Parameters: map[string]string{
		"bodyHtml":       `<p>{{signature.image}}</p>`,
		"signatureImage": "https://example.invalid/x.png",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(markup, "example.invalid") {
		t.Fatalf("non-data-uri signature image must be dropped: %s", markup)
	}
}
