// Package integration（集成）提供的能力包括：外部临床系统契约、容错边界与适配能力。
//
// 文件名称：chrome_print.go
// 功能说明：实现浏览器打印相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultChromePrintTimeout = 30 * time.Second
	documentHeaderHeightMM    = 14
	documentFooterHeightMM    = 10
)

var (
	documentContentTokenPattern = regexp.MustCompile(`(?i)\{\{\s*document\.content\s*\}\}`)
	hospitalNameTokenPattern    = regexp.MustCompile(`(?i)\{\{\s*hospital\.name\s*\}\}`)
	documentTitleTokenPattern   = regexp.MustCompile(`(?i)\{\{\s*document\.title\s*\}\}`)
	documentDateTokenPattern    = regexp.MustCompile(`(?i)\{\{\s*document\.date\s*\}\}`)
	patientNameTokenPattern     = regexp.MustCompile(`(?i)\{\{\s*patient\.name\s*\}\}`)
	patientVisitNoTokenPattern  = regexp.MustCompile(`(?i)\{\{\s*patient\.visitno\s*\}\}`)
	doctorNameTokenPattern      = regexp.MustCompile(`(?i)\{\{\s*doctor\.name\s*\}\}`)
	pageNumberTokenPattern      = regexp.MustCompile(`(?i)\{\{\s*page\.number\s*\}\}`)
	pageCountTokenPattern       = regexp.MustCompile(`(?i)\{\{\s*page\.count\s*\}\}`)
	pageCounterPairPattern      = regexp.MustCompile(`(?i)(?:第\s*)?\{\{\s*page\.number\s*\}\}\s*(?:页\s*)?(?:[/／]|of)\s*(?:共\s*)?\{\{\s*page\.count\s*\}\}(?:\s*页)?`)
	signatureNameTokenPattern   = regexp.MustCompile(`(?i)\{\{\s*(?:signature\.name|signedbyname)\s*\}\}`)
	signatureDateTokenPattern   = regexp.MustCompile(`(?i)\{\{\s*(?:signature\.(?:date|time)|signedat)\s*\}\}`)
	signatureImageTokenPattern  = regexp.MustCompile(`(?i)\{\{\s*(?:signature\.image|signatureimage)\s*\}\}`)
	pageNumberLabelPattern      = regexp.MustCompile(`(?i)(?:第\s*)?\{\{\s*page\.number\s*\}\}(?:\s*页)?`)
	pageCountLabelPattern       = regexp.MustCompile(`(?i)(?:共\s*)?\{\{\s*page\.count\s*\}\}(?:\s*页)?`)
)

// ChromePrintService 保存可执行浏览器路径和单次 PDF 渲染超时，物理打印机提交不属于该服务职责。
type ChromePrintService struct {
	executable string
	timeout    time.Duration
}

// NewChromePrintService 按显式配置、环境变量、系统命令和常见安装路径解析浏览器，并规范化渲染超时。
func NewChromePrintService(configuredPath string, timeout time.Duration) (*ChromePrintService, error) {
	executable, err := findChromeExecutable(configuredPath)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = defaultChromePrintTimeout
	}
	return &ChromePrintService{executable: executable, timeout: timeout}, nil
}

// Render 在独立临时目录中生成 HTML 并启动无头浏览器；持续校验 PDF 头尾完整性，成功、失败或超时后都清理进程和文件。
func (s *ChromePrintService) Render(ctx context.Context, request PrintRequest) (RenderedDocument, error) {
	if strings.TrimSpace(request.Parameters["bodyHtml"]) == "" && strings.TrimSpace(request.Parameters["templateBodyHtml"]) == "" {
		return RenderedDocument{}, &Error{Kind: ErrorUnavailable, System: "PRINT", Operation: "Render"}
	}
	markup, err := documentPrintHTML(request)
	if err != nil {
		return RenderedDocument{}, &Error{Kind: ErrorUpstream, System: "PRINT", Operation: "Render", Err: err}
	}
	tempDir, err := os.MkdirTemp("", "emis-document-render-*")
	if err != nil {
		return RenderedDocument{}, &Error{Kind: ErrorUpstream, System: "PRINT", Operation: "Render", Err: err}
	}
	defer os.RemoveAll(tempDir)

	inputPath := filepath.Join(tempDir, "document.html")
	outputPath := filepath.Join(tempDir, "document.pdf")
	if err := os.WriteFile(inputPath, []byte(markup), 0o600); err != nil {
		return RenderedDocument{}, &Error{Kind: ErrorUpstream, System: "PRINT", Operation: "Render", Err: err}
	}

	renderContext, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	args := chromePrintArguments(tempDir, inputPath, outputPath)
	logPath := filepath.Join(tempDir, "chrome.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return RenderedDocument{}, &Error{Kind: ErrorUpstream, System: "PRINT", Operation: "Render", Err: err}
	}
	command := exec.CommandContext(renderContext, s.executable, args...)
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return RenderedDocument{}, chromeRenderError(logPath, err)
	}
	waitResult := make(chan error, 1)
	go func() { waitResult <- command.Wait() }()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var pdf []byte
	for len(pdf) == 0 {
		select {
		case commandErr := <-waitResult:
			pdf, _ = validPDFFile(outputPath)
			if len(pdf) == 0 {
				_ = logFile.Close()
				if commandErr == nil {
					commandErr = errors.New("chrome did not create a valid PDF")
				}
				return RenderedDocument{}, chromeRenderError(logPath, commandErr)
			}
		case <-ticker.C:
			pdf, _ = validPDFFile(outputPath)
			if len(pdf) > 0 {
				_ = command.Process.Kill()
				<-waitResult
			}
		case <-renderContext.Done():
			_ = command.Process.Kill()
			<-waitResult
			_ = logFile.Close()
			return RenderedDocument{}, &Error{Kind: ErrorTimeout, System: "PRINT", Operation: "Render", Err: renderContext.Err()}
		}
	}
	_ = logFile.Close()

	documentID := strings.TrimSpace(request.DocumentID)
	if documentID == "" {
		documentID = "output"
	}
	return RenderedDocument{
		ContentType: "application/pdf",
		FileName:    "document-" + safeFileSegment(documentID) + ".pdf",
		Content:     pdf,
	}, nil
}

// validPDFFile 同时校验 PDF 文件头和末尾结束标记，避免读取浏览器尚未写完的中间文件。
func validPDFFile(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(content) < 5 || string(content[:5]) != "%PDF-" {
		return nil, errors.New("invalid PDF header")
	}
	tailStart := len(content) - 1024
	if tailStart < 0 {
		tailStart = 0
	}
	if !bytes.Contains(content[tailStart:], []byte("%%EOF")) {
		return nil, errors.New("PDF output is incomplete")
	}
	return content, nil
}

// chromeRenderError 截断浏览器日志后包装为统一上游错误，避免过大的诊断输出污染接口响应和日志。
func chromeRenderError(logPath string, err error) error {
	output, _ := os.ReadFile(logPath)
	detail := strings.TrimSpace(string(output))
	if len(detail) > 800 {
		detail = detail[:800]
	}
	return &Error{Kind: ErrorUpstream, System: "PRINT", Operation: "Render", Err: fmt.Errorf("chrome: %w: %s", err, detail)}
}

// Submit 明确返回不可用，因为本地 PDF 渲染成功不能被视为已经发送到物理打印机。
func (s *ChromePrintService) Submit(context.Context, PrintRequest) (PrintJob, error) {
	return PrintJob{}, &Error{Kind: ErrorUnavailable, System: "PRINT", Operation: "Submit"}
}

// findChromeExecutable 按配置优先级查找可执行浏览器，只接受存在、非目录且具有执行权限的文件。
func findChromeExecutable(configuredPath string) (string, error) {
	candidates := make([]string, 0, 8)
	if path := strings.TrimSpace(configuredPath); path != "" {
		candidates = append(candidates, path)
	}
	if path := strings.TrimSpace(os.Getenv("EMIS_PRINT_CHROME_PATH")); path != "" {
		candidates = append(candidates, path)
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, path)
		}
	}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		)
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", errors.New("chrome executable not found")
}

// chromePrintArguments 构建无头打印参数，关闭后台联网和非必要组件，并把缓存及用户数据限制在临时目录。
func chromePrintArguments(tempDir, inputPath, outputPath string) []string {
	return []string{
		"--headless=new",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-default-apps",
		"--disable-dev-shm-usage",
		"--disable-extensions",
		"--disable-gpu",
		"--disable-sync",
		"--no-default-browser-check",
		"--no-first-run",
		"--no-pdf-header-footer",
		"--user-data-dir=" + filepath.Join(tempDir, "chrome-profile"),
		"--print-to-pdf=" + outputPath,
		fileURL(inputPath),
	}
}

// fileURL 生成文件地址，并保持调用方约定的输入、输出和错误边界。
func fileURL(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

// documentPrintHTML 执行文档打印页面内容，并保持调用方约定的输入、输出和错误边界。
func documentPrintHTML(request PrintRequest) (string, error) {
	parameters := request.Parameters
	body := strings.TrimSpace(parameters["bodyHtml"])
	templateBody := strings.TrimSpace(parameters["templateBodyHtml"])
	if body == "" && templateBody == "" {
		return "", errors.New("document HTML is empty")
	}

	// 实现说明：此处保留该处理步骤，用于维持当前业务结果和边界条件。
	content := body
	if templateBody != "" && !documentHasComposedTemplateRoot(body) {
		switch {
		case documentContentTokenPattern.MatchString(templateBody) && body != templateBody:
			content = documentContentTokenPattern.ReplaceAllStringFunc(templateBody, func(string) string { return body })
		case body == "":
			content = templateBody
		}
	}
	content = replaceDocumentPrintTokens(content, parameters)
	header := documentFixedRegion("header", parameters["headerHtml"], parameters)
	footer := documentFixedRegion("footer", parameters["footerHtml"], parameters)
	headerHeight, footerHeight := documentFixedRegionHeights(parameters)
	printedContent := content
	bodyAttributes := ` class="document-print-content"`
	if headerHeight > 0 || footerHeight > 0 {
		printedContent = `<div class="document-print-content">` + content + `</div>`
		bodyAttributes = ""
	}

	title := html.EscapeString(strings.TrimSpace(parameters["title"]))
	printCSS := neutralizeClosingStyle(parameters["printCss"])
	pageCSS := documentPageCSS(parameters) + documentPageCounterCSS(parameters)
	return "<!doctype html><html><head><meta charset=\"utf-8\">" +
		"<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; img-src data: blob:; style-src 'unsafe-inline'; font-src data:\">" +
		"<title>" + title + "</title><style>" +
		"html,body{margin:0;padding:0;color:#111;background:#fff;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;}" +
		"*{box-sizing:border-box;-webkit-print-color-adjust:exact;print-color-adjust:exact;}img{max-width:100%;}" +
		":where(.document-print-content table){width:100%;max-width:100%;border-collapse:collapse;border-spacing:0;table-layout:fixed;}" +
		":where(.document-print-content th,.document-print-content td){padding:1.5mm;border:1px solid #cfd8dc;vertical-align:top;overflow-wrap:anywhere;word-break:break-word;}" +
		":where(.document-print-content th){background:#f3f6f8;font-weight:650;}" +
		":where(.document-print-content thead){display:table-header-group;}:where(.document-print-content tfoot){display:table-footer-group;}" +
		":where(.document-print-content tr){break-inside:avoid;page-break-inside:avoid;}" +
		"figure[data-periodontal-chart]{break-inside:auto!important;page-break-inside:auto!important;}" +
		"figure[data-periodontal-chart]>figcaption{break-after:avoid;page-break-after:avoid;}" +
		"figure[data-periodontal-chart]>section{break-inside:avoid;page-break-inside:avoid;}" +
		"figure[data-periodontal-chart]>div:last-child{break-before:avoid;page-break-before:avoid;}" +
		fmt.Sprintf(".document-print-header{position:fixed;top:0;left:0;right:0;height:%dmm;overflow:hidden;z-index:1000;}.document-print-footer{position:fixed;bottom:0;left:0;right:0;height:%dmm;overflow:hidden;z-index:1000;}.document-print-content{padding-top:%dmm;padding-bottom:%dmm;box-decoration-break:clone;-webkit-box-decoration-break:clone;}.document-fillable-underline{display:inline-block;min-width:4em;padding:0 .25em;border-bottom:1px solid currentColor;text-decoration:none;}",
			documentHeaderHeightMM, documentFooterHeightMM, headerHeight, footerHeight) +
		printCSS + pageCSS + "</style></head><body" + bodyAttributes + ">" + header + footer + printedContent + "</body></html>", nil
}

// documentHasComposedTemplateRoot 执行文档模板，并保持调用方约定的输入、输出和错误边界。
func documentHasComposedTemplateRoot(content string) bool {
	content = strings.TrimSpace(content)
	for strings.HasPrefix(content, "<!--") {
		commentEnd := strings.Index(content, "-->")
		if commentEnd < 0 {
			return false
		}
		content = strings.TrimSpace(content[commentEnd+3:])
	}
	if len(content) < 3 || content[0] != '<' || content[1] == '/' || content[1] == '!' || content[1] == '?' {
		return false
	}

	index := 1
	for index < len(content) && !documentHTMLSpace(content[index]) && content[index] != '>' && content[index] != '/' {
		index++
	}
	if index == 1 {
		return false
	}

	for index < len(content) {
		for index < len(content) && documentHTMLSpace(content[index]) {
			index++
		}
		if index >= len(content) || content[index] == '>' || content[index] == '/' {
			return false
		}
		nameStart := index
		for index < len(content) && !documentHTMLSpace(content[index]) && content[index] != '=' && content[index] != '>' && content[index] != '/' {
			index++
		}
		if strings.EqualFold(content[nameStart:index], "data-document-composed-template") {
			return true
		}
		for index < len(content) && documentHTMLSpace(content[index]) {
			index++
		}
		if index >= len(content) || content[index] != '=' {
			continue
		}
		index++
		for index < len(content) && documentHTMLSpace(content[index]) {
			index++
		}
		if index >= len(content) {
			return false
		}
		if content[index] == '\'' || content[index] == '"' {
			quote := content[index]
			index++
			for index < len(content) && content[index] != quote {
				index++
			}
			if index < len(content) {
				index++
			}
			continue
		}
		for index < len(content) && !documentHTMLSpace(content[index]) && content[index] != '>' {
			index++
		}
	}
	return false
}

// documentHTMLSpace 执行文档页面内容，并保持调用方约定的输入、输出和错误边界。
func documentHTMLSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r' || value == '\f'
}

// replaceDocumentPrintTokens 执行文档打印令牌，并保持调用方约定的输入、输出和错误边界。
func replaceDocumentPrintTokens(content string, parameters map[string]string) string {
	// 全部 token 与 hospital/page 一致：允许 {{ patient.name }} 空格与
	// 大小写变体。此前其余 token 只做精确字符串替换，编辑器写出的
	// 带空格 token 会原样印到 PDF 上。
	for _, replacement := range []struct {
		pattern *regexp.Regexp
		value   string
	}{
		{documentTitleTokenPattern, parameters["title"]},
		{documentDateTokenPattern, parameters["date"]},
		{patientNameTokenPattern, parameters["patientName"]},
		{patientVisitNoTokenPattern, parameters["visitNo"]},
		{doctorNameTokenPattern, parameters["doctorName"]},
		{hospitalNameTokenPattern, parameters["hospitalName"]},
		{signatureNameTokenPattern, parameters["signedByName"]},
		{signatureDateTokenPattern, parameters["signedAt"]},
	} {
		escaped := html.EscapeString(replacement.value)
		content = replacement.pattern.ReplaceAllStringFunc(content, func(string) string { return escaped })
	}
	// 签名图 token 只接受图片 data URI（签名入印），其它值清空，
	// 绝不把任意字符串当图片地址注入打印 HTML。
	content = signatureImageTokenPattern.ReplaceAllStringFunc(content, func(string) string {
		image := strings.TrimSpace(parameters["signatureImage"])
		if !strings.HasPrefix(image, "data:image/") {
			return ""
		}
		return `<img alt="签名" style="height:12mm;vertical-align:middle" src="` +
			html.EscapeString(image) + `"/>`
	})
	content = pageCounterPairPattern.ReplaceAllString(content, "")
	content = pageNumberLabelPattern.ReplaceAllString(content, "")
	content = pageCountLabelPattern.ReplaceAllString(content, "")
	content = documentContentTokenPattern.ReplaceAllString(content, "")
	return content
}

// documentFixedRegion 执行文档，并保持调用方约定的输入、输出和错误边界。
func documentFixedRegion(region, content string, parameters map[string]string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	return `<div class="document-print-` + region + `">` + replaceDocumentPrintTokens(content, parameters) + `</div>`
}

// documentFixedRegionHeights 执行文档，并保持调用方约定的输入、输出和错误边界。
func documentFixedRegionHeights(parameters map[string]string) (int, int) {
	headerHeight := 0
	footerHeight := 0
	if strings.TrimSpace(parameters["headerHtml"]) != "" {
		headerHeight = documentHeaderHeightMM
	}
	if strings.TrimSpace(parameters["footerHtml"]) != "" {
		footerHeight = documentFooterHeightMM
	}
	return headerHeight, footerHeight
}

// documentPageCSS 执行文档页面，并保持调用方约定的输入、输出和错误边界。
func documentPageCSS(parameters map[string]string) string {
	paperSize := strings.ToUpper(strings.TrimSpace(parameters["paperSize"]))
	if paperSize != "A3" && paperSize != "LABEL" {
		paperSize = "A4"
	}
	orientation := strings.ToUpper(strings.TrimSpace(parameters["orientation"]))
	if orientation != "LANDSCAPE" {
		orientation = "PORTRAIT"
	}
	size := paperSize + " " + strings.ToLower(orientation)
	if paperSize == "LABEL" {
		if orientation == "LANDSCAPE" {
			size = "150mm 100mm"
		} else {
			size = "100mm 150mm"
		}
	}
	margins := map[string]float64{"top": 12, "right": 12, "bottom": 12, "left": 12}
	var configured map[string]any
	if json.Unmarshal([]byte(parameters["margins"]), &configured) == nil {
		for key := range margins {
			if value, ok := configured[key].(float64); ok && value >= 0 && value <= 100 {
				margins[key] = value
			}
		}
	}
	return fmt.Sprintf("@page{size:%s !important;margin:%smm %smm %smm %smm !important;}", size,
		formatMargin(margins["top"]), formatMargin(margins["right"]),
		formatMargin(margins["bottom"]), formatMargin(margins["left"]))
}

// documentPageCounterCSS 执行文档页面，并保持调用方约定的输入、输出和错误边界。
func documentPageCounterCSS(parameters map[string]string) string {
	raw := strings.Join([]string{
		parameters["bodyHtml"],
		parameters["templateBodyHtml"],
		parameters["headerHtml"],
		parameters["footerHtml"],
	}, "\n")
	hasPageNumber := pageNumberTokenPattern.MatchString(raw)
	hasPageCount := pageCountTokenPattern.MatchString(raw)
	switch {
	case hasPageNumber && hasPageCount:
		return `@page{@bottom-center{content:"第 " counter(page) " / " counter(pages) " 页";}}`
	case hasPageNumber:
		return `@page{@bottom-center{content:"第 " counter(page) " 页";}}`
	case hasPageCount:
		return `@page{@bottom-center{content:"共 " counter(pages) " 页";}}`
	default:
		return ""
	}
}

// formatMargin 以不补无意义尾零的十进制格式输出页面边距数值。
func formatMargin(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// neutralizeClosingStyle 移除用户 CSS 中不同大小写的 style 结束标签，避免提前闭合模板样式块并注入后续 HTML。
func neutralizeClosingStyle(css string) string {
	replacer := strings.NewReplacer("</style", "", "</STYLE", "", "</Style", "")
	return replacer.Replace(css)
}

// safeFileSegment 执行文件，并保持调用方约定的输入、输出和错误边界。
func safeFileSegment(value string) string {
	var result strings.Builder
	for _, character := range value {
		if character >= '0' && character <= '9' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character == '-' || character == '_' {
			result.WriteRune(character)
		}
	}
	if result.Len() == 0 {
		return "output"
	}
	return result.String()
}
