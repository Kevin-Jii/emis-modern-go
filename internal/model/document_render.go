package model

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// 文书渲染/续打/模板快照契约（电子病历编辑器现代化后端补齐）。
//
// 模板快照：文书创建时把字段定义、正文、打印样式固化进文书，
// 之后编辑/签名/打印一律以快照为准，模板改版不回溯已建文书。
// 快照缺失的历史文书回退当前模板（见 ApplyDocumentTemplateSnapshot
// 的调用方约定：snapshot 为 nil 时原样使用当前模板）。

// DocumentTemplateSnapshot 是文书创建时固化的模板快照。
type DocumentTemplateSnapshot struct {
	TemplateID      int64                            `json:"templateId"`
	TemplateVersion int64                            `json:"templateVersion"`
	Code            string                           `json:"code"`
	Name            string                           `json:"name"`
	ProtectedFields []DocumentTemplateProtectedField `json:"protectedFields"`
	BodyHTML        string                           `json:"bodyHtml"`
	PrintCSS        string                           `json:"printCss"`
	HeaderHTML      string                           `json:"headerHtml"`
	FooterHTML      string                           `json:"footerHtml"`
	PaperSize       string                           `json:"paperSize"`
	Orientation     string                           `json:"orientation"`
	Margins         map[string]any                   `json:"margins"`
}

// NewDocumentTemplateSnapshot 从模板当前状态生成快照。
func NewDocumentTemplateSnapshot(template DocumentTemplate) *DocumentTemplateSnapshot {
	fields := template.ProtectedFields
	if fields == nil {
		fields = make([]DocumentTemplateProtectedField, 0)
	}
	margins := template.Margins
	if margins == nil {
		margins = map[string]any{}
	}
	return &DocumentTemplateSnapshot{
		TemplateID: template.ID, TemplateVersion: template.Version,
		Code: template.Code, Name: template.Name,
		ProtectedFields: fields, BodyHTML: template.BodyHTML,
		PrintCSS: template.PrintCSS, HeaderHTML: template.HeaderHTML,
		FooterHTML: template.FooterHTML, PaperSize: template.PaperSize,
		Orientation: template.Orientation, Margins: margins,
	}
}

// ApplyTo 把快照覆盖到模板上，得到该文书生效的模板视图：
// 字段定义/正文/打印样式/页眉页脚/纸张/边距/版本以快照为准，
// 模板的启停状态等运营属性仍取当前模板。
func (snapshot *DocumentTemplateSnapshot) ApplyTo(template DocumentTemplate) DocumentTemplate {
	if snapshot == nil {
		return template
	}
	template.Version = snapshot.TemplateVersion
	template.Code = snapshot.Code
	template.Name = snapshot.Name
	template.ProtectedFields = snapshot.ProtectedFields
	template.BodyHTML = snapshot.BodyHTML
	template.PrintCSS = snapshot.PrintCSS
	template.HeaderHTML = snapshot.HeaderHTML
	template.FooterHTML = snapshot.FooterHTML
	template.PaperSize = snapshot.PaperSize
	template.Orientation = snapshot.Orientation
	template.Margins = snapshot.Margins
	return template
}

const (
	DocumentRenderModeFull         = "full"
	DocumentRenderModeContinuation = "continuation"
)

// DocumentRenderInput 是渲染请求：空 body 等价于 {mode:"full"}。
// continuation（续打）只渲染 sinceVersion 之后新增/变更的正文块，
// topBlankMm 为页首预留空白（已打印区域高度），pageRange 形如
// "2"、"2-3"、"2,4-5"（1 起，含端点），只输出选定页。
type DocumentRenderInput struct {
	Mode         string  `json:"mode"`
	SinceVersion int64   `json:"sinceVersion"`
	TopBlankMm   float64 `json:"topBlankMm"`
	PageRange    string  `json:"pageRange"`
}

// Normalize 填充默认值并校验渲染参数；documentVersion 为当前文书
// 版本，续打的 sinceVersion 必须小于它（等于=无新增，拒绝续打
// 空白页；大于=参数错误）。
func (input *DocumentRenderInput) Normalize(documentVersion int64) error {
	input.Mode = strings.ToLower(strings.TrimSpace(input.Mode))
	if input.Mode == "" {
		input.Mode = DocumentRenderModeFull
	}
	if input.Mode != DocumentRenderModeFull && input.Mode != DocumentRenderModeContinuation {
		return fmt.Errorf("mode 必须是 full 或 continuation")
	}
	if input.TopBlankMm < 0 || input.TopBlankMm > 260 {
		return fmt.Errorf("topBlankMm 必须在 0-260 之间")
	}
	input.PageRange = strings.TrimSpace(input.PageRange)
	if input.PageRange != "" {
		if _, err := ParseDocumentPageRange(input.PageRange); err != nil {
			return err
		}
	}
	if input.Mode == DocumentRenderModeContinuation {
		if input.SinceVersion <= 0 {
			return fmt.Errorf("续打必须提供 sinceVersion（上次打印的文书版本）")
		}
		if input.SinceVersion > documentVersion {
			return fmt.Errorf("sinceVersion 不能大于当前文书版本 %d", documentVersion)
		}
		if input.SinceVersion == documentVersion {
			return ErrDocumentContinuationNoNewContent
		}
	}
	return nil
}

// ErrDocumentContinuationNoNewContent 表示续打的 sinceVersion 已是
// 当前版本，没有新增内容可打。
var ErrDocumentContinuationNoNewContent = errors.New("continuation render has no new content since the given version")

// ParseDocumentPageRange 解析 "2,4-5" 为有序去重的页码集合。
func ParseDocumentPageRange(raw string) ([]int, error) {
	pages := make(map[int]bool)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("pageRange 格式无效：%q", raw)
		}
		startText, endText, isRange := strings.Cut(part, "-")
		start, err := strconv.Atoi(strings.TrimSpace(startText))
		if err != nil || start <= 0 {
			return nil, fmt.Errorf("pageRange 格式无效：%q", raw)
		}
		end := start
		if isRange {
			end, err = strconv.Atoi(strings.TrimSpace(endText))
			if err != nil || end < start {
				return nil, fmt.Errorf("pageRange 格式无效：%q", raw)
			}
		}
		if end-start > 500 {
			return nil, fmt.Errorf("pageRange 页数过多：%q", raw)
		}
		for page := start; page <= end; page++ {
			pages[page] = true
		}
	}
	result := make([]int, 0, len(pages))
	for page := range pages {
		result = append(result, page)
	}
	sort.Ints(result)
	return result, nil
}

// DocumentRenderContentHash 计算渲染内容哈希：生效正文 + 打印样式
// + 续打参数，落 render job 做打印溯源（同内容同参数哈希一致）。
func DocumentRenderContentHash(bodyHTML, printCSS string, input DocumentRenderInput) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		bodyHTML, printCSS, input.Mode,
		strconv.FormatInt(input.SinceVersion, 10),
		strconv.FormatFloat(input.TopBlankMm, 'f', -1, 64),
		input.PageRange,
	}, "\n")))
	return hex.EncodeToString(sum[:])
}

var documentBlockTags = map[string]bool{
	"p": true, "div": true, "section": true, "article": true,
	"table": true, "ul": true, "ol": true, "blockquote": true,
	"pre": true, "figure": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "hr": true,
}

var documentTagPattern = regexp.MustCompile(`(?s)<!--.*?-->|</?([A-Za-z][A-Za-z0-9]*)((?:[^>"']|"[^"]*"|'[^']*')*?)(/?)>`)

// SplitDocumentTopLevelBlocks 把正文 HTML 切成顶层块序列：顶层块
// 元素（p/div/section/table/标题等，含嵌套）各成一块，块间裸文本
// 非空时自成一块。续打 diff 以块为单位。
func SplitDocumentTopLevelBlocks(contentHTML string) []string {
	blocks := make([]string, 0)
	depth := 0
	blockStart := -1
	textStart := 0
	flushText := func(end int) {
		if text := strings.TrimSpace(contentHTML[textStart:end]); text != "" {
			blocks = append(blocks, contentHTML[textStart:end])
		}
	}
	for _, match := range documentTagPattern.FindAllStringSubmatchIndex(contentHTML, -1) {
		tagStart, tagEnd := match[0], match[1]
		if match[2] < 0 { // 注释
			continue
		}
		name := strings.ToLower(contentHTML[match[2]:match[3]])
		closing := strings.HasPrefix(contentHTML[tagStart:tagEnd], "</")
		selfClosing := match[6] >= 0 && contentHTML[match[6]:match[7]] == "/"
		if !documentBlockTags[name] {
			continue
		}
		if depth == 0 && !closing {
			flushText(tagStart)
			if name == "hr" || selfClosing {
				blocks = append(blocks, contentHTML[tagStart:tagEnd])
				textStart = tagEnd
				continue
			}
			blockStart = tagStart
			depth = 1
			continue
		}
		if depth > 0 {
			if closing {
				depth--
				if depth == 0 && blockStart >= 0 {
					blocks = append(blocks, contentHTML[blockStart:tagEnd])
					blockStart = -1
					textStart = tagEnd
				}
			} else if !selfClosing && name != "hr" {
				depth++
			}
		}
	}
	if blockStart >= 0 {
		blocks = append(blocks, contentHTML[blockStart:])
	} else {
		flushText(len(contentHTML))
	}
	return blocks
}

// BuildDocumentContinuationContent 生成续打正文：当前正文相对
// since 正文新增/变更的顶层块（多重集差，保序），页首预留
// topBlankMm 空白。changed=false 表示无新增块（调用方应拒绝
// 续打或只打签名块，由调用方决定）。
func BuildDocumentContinuationContent(currentHTML, sinceHTML string, sinceVersion int64, topBlankMm float64) (string, bool) {
	remaining := make(map[string]int)
	for _, block := range SplitDocumentTopLevelBlocks(sinceHTML) {
		remaining[strings.TrimSpace(block)]++
	}
	added := make([]string, 0)
	for _, block := range SplitDocumentTopLevelBlocks(currentHTML) {
		key := strings.TrimSpace(block)
		if remaining[key] > 0 {
			remaining[key]--
			continue
		}
		added = append(added, block)
	}
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf(
		`<div data-render-mode="continuation" data-since-version="%d">`, sinceVersion))
	if topBlankMm > 0 {
		builder.WriteString(fmt.Sprintf(
			`<div data-continuation-blank="true" style="height:%smm"></div>`,
			strconv.FormatFloat(topBlankMm, 'f', -1, 64)))
	}
	for _, block := range added {
		builder.WriteString(block)
	}
	builder.WriteString(`</div>`)
	return builder.String(), len(added) > 0
}

var documentSignatureTokenPattern = regexp.MustCompile(
	`(?i)\{\{\s*(signature\.(name|date|time|image)|signedbyname|signedat|signatureimage)\s*\}\}|data-signature\s*=`)

// DocumentContentHasSignatureMark 判断正文/页眉/页脚是否已自带签名
// 占位（token 或 data-signature 节点）；已带则渲染时只注入参数
// 替换，不再追加签名块，避免双签名。
func DocumentContentHasSignatureMark(parts ...string) bool {
	for _, part := range parts {
		if documentSignatureTokenPattern.MatchString(part) {
			return true
		}
	}
	return false
}

// DocumentSignatureBlockHTML 生成签名入印块：签名图（有才印，绝不
// 造假）+ 签名人 + 签名时间。未签名（name 与 at 皆空）返回空串。
func DocumentSignatureBlockHTML(signedByName, signedAt, signatureImage string) string {
	signedByName = strings.TrimSpace(signedByName)
	signedAt = strings.TrimSpace(signedAt)
	if signedByName == "" && signedAt == "" {
		return ""
	}
	var builder strings.Builder
	builder.WriteString(`<div class="document-signature" data-signature-block="true" style="margin-top:8mm;text-align:right">`)
	builder.WriteString(`<span>签名：</span>`)
	if image := strings.TrimSpace(signatureImage); strings.HasPrefix(image, "data:image/") {
		builder.WriteString(`<img alt="签名" style="height:12mm;vertical-align:middle" src="`)
		builder.WriteString(html.EscapeString(image))
		builder.WriteString(`"/>`)
	}
	if signedByName != "" {
		builder.WriteString(`<span data-signature="name">` + html.EscapeString(signedByName) + `</span>`)
	}
	if signedAt != "" {
		builder.WriteString(`<span data-signature="date" style="margin-left:6mm">` +
			html.EscapeString(strings.Replace(signedAt, "T", " ", 1)) + `</span>`)
	}
	builder.WriteString(`</div>`)
	return builder.String()
}

// --- PDF 页数与页范围抽取（无第三方依赖） ---
//
// Chrome/Skia print-to-pdf 输出经典 xref 表、页树扁平
// （/Type /Pages 的 /Kids 直接指向各 /Type /Page）。抽页时保留
// 全部对象、只改写 Pages 的 Kids/Count 并重建 xref，字体/资源
// 等共享对象原样保留。xref stream / 嵌套页树等不支持的结构
// 明确报错，绝不静默输出全量 PDF 冒充选定页。

var (
	pdfObjectPattern    = regexp.MustCompile(`(?m)^(\d+) (\d+) obj\b`)
	pdfKidsPattern      = regexp.MustCompile(`(?s)/Kids\s*\[(.*?)\]`)
	pdfKidRefPattern    = regexp.MustCompile(`(\d+) \d+ R`)
	pdfCountPattern     = regexp.MustCompile(`/Count\s+(\d+)`)
	pdfPagesTypePattern = regexp.MustCompile(`/Type\s*/Pages\b`)
	pdfPageTypePattern  = regexp.MustCompile(`/Type\s*/Page\b`)
	pdfSizePattern      = regexp.MustCompile(`/Size\s+\d+`)
)

type pdfObject struct {
	number int
	body   []byte // "N G obj ... endobj" 全文（不含尾随空白）
}

// parsePDFObjects 切分经典结构 PDF 的间接对象与 trailer 字典。
func parsePDFObjects(pdf []byte) (objects []pdfObject, trailer string, err error) {
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, "", errors.New("not a PDF document")
	}
	matches := pdfObjectPattern.FindAllSubmatchIndex(pdf, -1)
	if len(matches) == 0 {
		return nil, "", errors.New("PDF has no indirect objects")
	}
	for index, match := range matches {
		number, _ := strconv.Atoi(string(pdf[match[2]:match[3]]))
		end := len(pdf)
		if index+1 < len(matches) {
			end = matches[index+1][0]
		}
		segment := pdf[match[0]:end]
		if endObj := bytes.Index(segment, []byte("endobj")); endObj >= 0 {
			segment = segment[:endObj+len("endobj")]
		}
		objects = append(objects, pdfObject{number: number, body: bytes.TrimRight(segment, " \t\r\n")})
	}
	trailerIndex := bytes.LastIndex(pdf, []byte("trailer"))
	if trailerIndex < 0 {
		return nil, "", errors.New("PDF uses xref streams; page extraction unsupported")
	}
	trailerSegment := pdf[trailerIndex:]
	dictStart := bytes.Index(trailerSegment, []byte("<<"))
	dictEnd := bytes.Index(trailerSegment, []byte(">>"))
	if dictStart < 0 || dictEnd < 0 || dictEnd < dictStart {
		return nil, "", errors.New("PDF trailer dictionary not found")
	}
	trailer = string(trailerSegment[dictStart : dictEnd+2])
	return objects, trailer, nil
}

// pdfPageOrder 返回页树 Kids 顺序的页对象号；结构不支持时报错。
func pdfPageOrder(objects []pdfObject) (pagesObjectIndex int, pageNumbers []int, err error) {
	byNumber := make(map[int]int, len(objects))
	for index, object := range objects {
		byNumber[object.number] = index
	}
	pagesObjectIndex = -1
	for index, object := range objects {
		if !pdfPagesTypePattern.Match(object.body) {
			continue
		}
		kids := pdfKidsPattern.FindSubmatch(object.body)
		if kids == nil {
			continue
		}
		refs := pdfKidRefPattern.FindAllSubmatch(kids[1], -1)
		numbers := make([]int, 0, len(refs))
		flat := true
		for _, ref := range refs {
			number, _ := strconv.Atoi(string(ref[1]))
			kidIndex, ok := byNumber[number]
			if !ok || !pdfPageTypePattern.Match(objects[kidIndex].body) ||
				pdfPagesTypePattern.Match(objects[kidIndex].body) {
				flat = false
				break
			}
			numbers = append(numbers, number)
		}
		if flat && len(numbers) > 0 {
			if pagesObjectIndex >= 0 {
				return -1, nil, errors.New("PDF has nested page tree; page extraction unsupported")
			}
			pagesObjectIndex = index
			pageNumbers = numbers
		}
	}
	if pagesObjectIndex < 0 {
		return -1, nil, errors.New("PDF page tree not found; page extraction unsupported")
	}
	return pagesObjectIndex, pageNumbers, nil
}

// CountPDFPages 返回 PDF 页数；无法解析时返回 0（不猜）。
func CountPDFPages(pdf []byte) int {
	objects, _, err := parsePDFObjects(pdf)
	if err == nil {
		if _, pageNumbers, orderErr := pdfPageOrder(objects); orderErr == nil {
			return len(pageNumbers)
		}
	}
	count := 0
	for _, match := range pdfPageTypePattern.FindAllIndex(pdf, -1) {
		_ = match
		count++
	}
	return count
}

// ExtractPDFPages 只保留选定页（1 起）重组 PDF；页码越界或结构
// 不支持时报错。
func ExtractPDFPages(pdf []byte, pages []int) ([]byte, error) {
	if len(pages) == 0 {
		return pdf, nil
	}
	objects, trailer, err := parsePDFObjects(pdf)
	if err != nil {
		return nil, err
	}
	pagesIndex, pageNumbers, err := pdfPageOrder(objects)
	if err != nil {
		return nil, err
	}
	selected := make([]int, 0, len(pages))
	for _, page := range pages {
		if page < 1 || page > len(pageNumbers) {
			return nil, fmt.Errorf("pageRange 页码 %d 超出 PDF 总页数 %d", page, len(pageNumbers))
		}
		selected = append(selected, pageNumbers[page-1])
	}
	kids := make([]string, 0, len(selected))
	for _, number := range selected {
		kids = append(kids, fmt.Sprintf("%d 0 R", number))
	}
	pagesBody := pdfKidsPattern.ReplaceAll(objects[pagesIndex].body,
		[]byte("/Kids ["+strings.Join(kids, " ")+"]"))
	pagesBody = pdfCountPattern.ReplaceAll(pagesBody,
		[]byte("/Count "+strconv.Itoa(len(selected))))
	objects[pagesIndex].body = pagesBody

	maxNumber := 0
	for _, object := range objects {
		if object.number > maxNumber {
			maxNumber = object.number
		}
	}
	var out bytes.Buffer
	headerEnd := bytes.IndexByte(pdf, '\n')
	if headerEnd < 0 {
		headerEnd = len(pdf) - 1
	}
	out.Write(pdf[:headerEnd+1])
	out.WriteString("%\xe2\xe3\xcf\xd3\n")
	offsets := make(map[int]int, len(objects))
	for _, object := range objects {
		offsets[object.number] = out.Len()
		out.Write(object.body)
		out.WriteString("\n")
	}
	xrefOffset := out.Len()
	size := maxNumber + 1
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", size)
	for number := 1; number < size; number++ {
		if offset, ok := offsets[number]; ok {
			fmt.Fprintf(&out, "%010d 00000 n \n", offset)
		} else {
			out.WriteString("0000000000 65535 f \n")
		}
	}
	trailer = pdfSizePattern.ReplaceAllString(trailer, "/Size "+strconv.Itoa(size))
	fmt.Fprintf(&out, "trailer\n%s\nstartxref\n%d\n%%%%EOF\n", trailer, xrefOffset)
	return out.Bytes(), nil
}
