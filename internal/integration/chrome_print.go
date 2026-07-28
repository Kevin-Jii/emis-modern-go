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
	pageNumberTokenPattern      = regexp.MustCompile(`(?i)\{\{\s*page\.number\s*\}\}`)
	pageCountTokenPattern       = regexp.MustCompile(`(?i)\{\{\s*page\.count\s*\}\}`)
	pageCounterPairPattern      = regexp.MustCompile(`(?i)(?:第\s*)?\{\{\s*page\.number\s*\}\}\s*(?:页\s*)?(?:[/／]|of)\s*(?:共\s*)?\{\{\s*page\.count\s*\}\}(?:\s*页)?`)
	pageNumberLabelPattern      = regexp.MustCompile(`(?i)(?:第\s*)?\{\{\s*page\.number\s*\}\}(?:\s*页)?`)
	pageCountLabelPattern       = regexp.MustCompile(`(?i)(?:共\s*)?\{\{\s*page\.count\s*\}\}(?:\s*页)?`)
)

// ChromePrintService renders Document Center HTML with a local Chrome or
// Chromium executable. Printer queue submission remains an external concern.
type ChromePrintService struct {
	executable string
	timeout    time.Duration
}

// NewChromePrintService resolves a configured or standard Chrome executable.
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

// Render creates an actual PDF and returns its bytes to the project-scoped
// render-job store.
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

func chromeRenderError(logPath string, err error) error {
	output, _ := os.ReadFile(logPath)
	detail := strings.TrimSpace(string(output))
	if len(detail) > 800 {
		detail = detail[:800]
	}
	return &Error{Kind: ErrorUpstream, System: "PRINT", Operation: "Render", Err: fmt.Errorf("chrome: %w: %s", err, detail)}
}

// Submit deliberately does not pretend that a local PDF render was sent to a
// physical printer.
func (s *ChromePrintService) Submit(context.Context, PrintRequest) (PrintJob, error) {
	return PrintJob{}, &Error{Kind: ErrorUnavailable, System: "PRINT", Operation: "Submit"}
}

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

func fileURL(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

func documentPrintHTML(request PrintRequest) (string, error) {
	parameters := request.Parameters
	body := strings.TrimSpace(parameters["bodyHtml"])
	templateBody := strings.TrimSpace(parameters["templateBodyHtml"])
	if body == "" && templateBody == "" {
		return "", errors.New("document HTML is empty")
	}

	// Slotless visual templates are stored as a complete document body by the editor.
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

func documentHTMLSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r' || value == '\f'
}

func replaceDocumentPrintTokens(content string, parameters map[string]string) string {
	replacements := map[string]string{
		"{{document.title}}":  parameters["title"],
		"{{document.date}}":   parameters["date"],
		"{{patient.name}}":    parameters["patientName"],
		"{{patient.visitNo}}": parameters["visitNo"],
		"{{doctor.name}}":     parameters["doctorName"],
	}
	for token, value := range replacements {
		content = strings.ReplaceAll(content, token, html.EscapeString(value))
	}
	hospitalName := html.EscapeString(parameters["hospitalName"])
	content = hospitalNameTokenPattern.ReplaceAllStringFunc(content, func(string) string { return hospitalName })
	content = pageCounterPairPattern.ReplaceAllString(content, "")
	content = pageNumberLabelPattern.ReplaceAllString(content, "")
	content = pageCountLabelPattern.ReplaceAllString(content, "")
	content = documentContentTokenPattern.ReplaceAllString(content, "")
	return content
}

func documentFixedRegion(region, content string, parameters map[string]string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	return `<div class="document-print-` + region + `">` + replaceDocumentPrintTokens(content, parameters) + `</div>`
}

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

func formatMargin(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func neutralizeClosingStyle(css string) string {
	replacer := strings.NewReplacer("</style", "", "</STYLE", "", "</Style", "")
	return replacer.Replace(css)
}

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
