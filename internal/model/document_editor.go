package model

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 电子病历编辑器契约。字段定义存放在模板 protectedFields 中（历史
// 字段名保留），每项 schema：
//
//	{
//	  "key": "chiefComplaint",        // 必填，文书内唯一；兼容旧 "id"
//	  "label": "主诉",                  // 必填（缺省回退 key）
//	  "type": "text|textarea|number|date|datetime|select|radio|checkbox|boolean",
//	  "section": "病史",                // 段落分组，可空
//	  "required": true,                 // 签名/定稿时必填，草稿可空
//	  "readonly": false,                // 兼容旧 "locked"
//	  "placeholder": "请输入…",
//	  "defaultValue": …,
//	  "options": [{"label":"有","value":"yes"}],   // select/radio/checkbox 静态选项
//	  "dictionaryType": "SEX",          // 选项源：业务字典（平台 dictionaries/items）
//	  "knowledge": {"libraryCode":"…","nodeCode":"…"} // 选项源：知识库节点
//	}
//
// select/radio/checkbox 必须给出 options、dictionaryType、knowledge
// 三者之一。文书结构化值存 documents.field_values_json，键为字段
// key；正文占位符 {{field.<key>}} 在服务端组合时替换。

const (
	DocumentSignatureUnsigned = "UNSIGNED"
	DocumentSignatureSigned   = "SIGNED"
)

var documentFieldTypes = map[string]bool{
	"text": true, "textarea": true, "number": true, "date": true,
	"datetime": true, "select": true, "radio": true, "checkbox": true,
	"boolean": true,
}

var documentFieldKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.\-]*$`)

// DocumentFieldOption 是字段静态下拉选项。
type DocumentFieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// DocumentFieldKnowledgeRef 引用知识库节点作为选项源；知识库在平台
// 服务，编辑器按 libraryCode/nodeCode 经平台接口取选项，急诊服务
// 不跨库校验选项成员。
type DocumentFieldKnowledgeRef struct {
	LibraryCode string `json:"libraryCode"`
	NodeCode    string `json:"nodeCode"`
}

// DocumentFieldDefinition 是解析后的结构化字段定义。
type DocumentFieldDefinition struct {
	Key            string                     `json:"key"`
	Label          string                     `json:"label"`
	Type           string                     `json:"type"`
	Section        string                     `json:"section,omitempty"`
	Required       bool                       `json:"required"`
	Readonly       bool                       `json:"readonly"`
	Placeholder    string                     `json:"placeholder,omitempty"`
	DefaultValue   any                        `json:"defaultValue,omitempty"`
	Options        []DocumentFieldOption      `json:"options,omitempty"`
	DictionaryType string                     `json:"dictionaryType,omitempty"`
	Knowledge      *DocumentFieldKnowledgeRef `json:"knowledge,omitempty"`
}

// ParseDocumentFieldDefinitions 把模板 protectedFields 解析为类型化
// 字段定义并校验 schema；旧格式 {"id":"patient-name","locked":true}
// 兼容为 key=patient-name、type=text、readonly=true。
func ParseDocumentFieldDefinitions(raw []DocumentTemplateProtectedField) ([]DocumentFieldDefinition, error) {
	definitions := make([]DocumentFieldDefinition, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for index, entry := range raw {
		definition, err := parseDocumentFieldDefinition(entry)
		if err != nil {
			return nil, fmt.Errorf("protectedFields[%d]: %w", index, err)
		}
		if seen[definition.Key] {
			return nil, fmt.Errorf("protectedFields[%d]: 字段 key %q 重复", index, definition.Key)
		}
		seen[definition.Key] = true
		definitions = append(definitions, definition)
	}
	return definitions, nil
}

func parseDocumentFieldDefinition(entry DocumentTemplateProtectedField) (DocumentFieldDefinition, error) {
	var definition DocumentFieldDefinition
	definition.Key = protectedFieldString(entry, "key")
	if definition.Key == "" {
		definition.Key = protectedFieldString(entry, "id")
	}
	if !documentFieldKeyPattern.MatchString(definition.Key) {
		return definition, fmt.Errorf("字段 key %q 无效（须以字母开头，仅含字母/数字/_/./-）", definition.Key)
	}
	definition.Label = protectedFieldString(entry, "label")
	if definition.Label == "" {
		definition.Label = definition.Key
	}
	definition.Type = strings.ToLower(protectedFieldString(entry, "type"))
	if definition.Type == "" {
		definition.Type = "text"
	}
	if !documentFieldTypes[definition.Type] {
		return definition, fmt.Errorf("字段 %q 类型 %q 不支持", definition.Key, definition.Type)
	}
	definition.Section = protectedFieldString(entry, "section")
	definition.Placeholder = protectedFieldString(entry, "placeholder")
	definition.DictionaryType = protectedFieldString(entry, "dictionaryType")
	definition.Required = protectedFieldBool(entry, "required")
	definition.Readonly = protectedFieldBool(entry, "readonly") || protectedFieldBool(entry, "locked")
	if value, ok := entry["defaultValue"]; ok {
		definition.DefaultValue = value
	}
	if rawOptions, ok := entry["options"]; ok && rawOptions != nil {
		options, err := parseDocumentFieldOptions(rawOptions)
		if err != nil {
			return definition, fmt.Errorf("字段 %q: %w", definition.Key, err)
		}
		definition.Options = options
	}
	if rawKnowledge, ok := entry["knowledge"]; ok && rawKnowledge != nil {
		knowledge, err := parseDocumentFieldKnowledge(rawKnowledge)
		if err != nil {
			return definition, fmt.Errorf("字段 %q: %w", definition.Key, err)
		}
		definition.Knowledge = knowledge
	}
	if definition.Type == "select" || definition.Type == "radio" || definition.Type == "checkbox" {
		if len(definition.Options) == 0 && definition.DictionaryType == "" && definition.Knowledge == nil {
			return definition, fmt.Errorf("字段 %q 为 %s 类型，必须提供 options、dictionaryType 或 knowledge 选项源", definition.Key, definition.Type)
		}
	}
	return definition, nil
}

func parseDocumentFieldOptions(raw any) ([]DocumentFieldOption, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var options []DocumentFieldOption
	if err := json.Unmarshal(encoded, &options); err != nil {
		return nil, fmt.Errorf("options 必须是 [{label,value}] 数组")
	}
	seen := make(map[string]bool, len(options))
	for _, option := range options {
		if strings.TrimSpace(option.Value) == "" {
			return nil, fmt.Errorf("options 存在空 value")
		}
		if seen[option.Value] {
			return nil, fmt.Errorf("options value %q 重复", option.Value)
		}
		seen[option.Value] = true
	}
	return options, nil
}

func parseDocumentFieldKnowledge(raw any) (*DocumentFieldKnowledgeRef, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var knowledge DocumentFieldKnowledgeRef
	if err := json.Unmarshal(encoded, &knowledge); err != nil ||
		strings.TrimSpace(knowledge.LibraryCode) == "" || strings.TrimSpace(knowledge.NodeCode) == "" {
		return nil, fmt.Errorf("knowledge 必须包含 libraryCode 与 nodeCode")
	}
	return &knowledge, nil
}

func protectedFieldString(entry DocumentTemplateProtectedField, key string) string {
	if value, ok := entry[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func protectedFieldBool(entry DocumentTemplateProtectedField, key string) bool {
	value, _ := entry[key].(bool)
	return value
}

// ValidateDocumentFieldValues 校验结构化字段值：未知键、类型不符、
// 静态选项外的值记入 invalid；requireComplete 时必填缺失记入
// missing（草稿保存传 false，签名/定稿传 true）。模板无字段定义时
// 任意 fieldValues 都视为未知键——结构化编辑必须先有字段定义。
func ValidateDocumentFieldValues(definitions []DocumentFieldDefinition, values map[string]any, requireComplete bool) (missing, invalid []string) {
	byKey := make(map[string]DocumentFieldDefinition, len(definitions))
	for _, definition := range definitions {
		byKey[definition.Key] = definition
	}
	for key, value := range values {
		definition, ok := byKey[key]
		if !ok {
			invalid = append(invalid, key+"（未在模板字段定义中）")
			continue
		}
		if documentFieldValueEmpty(value) {
			continue
		}
		if reason := validateDocumentFieldValue(definition, value); reason != "" {
			invalid = append(invalid, key+"（"+reason+"）")
		}
	}
	if requireComplete {
		for _, definition := range definitions {
			if definition.Required && documentFieldValueEmpty(values[definition.Key]) {
				missing = append(missing, definition.Key)
			}
		}
	}
	sort.Strings(missing)
	sort.Strings(invalid)
	return missing, invalid
}

func documentFieldValueEmpty(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	default:
		return false
	}
}

func validateDocumentFieldValue(definition DocumentFieldDefinition, value any) string {
	switch definition.Type {
	case "number":
		switch value.(type) {
		case float64, json.Number:
			return ""
		case string:
			if _, err := strconv.ParseFloat(strings.TrimSpace(value.(string)), 64); err == nil {
				return ""
			}
		}
		return "必须是数字"
	case "boolean":
		if _, ok := value.(bool); ok {
			return ""
		}
		return "必须是布尔值"
	case "date":
		text, ok := value.(string)
		if !ok {
			return "必须是 YYYY-MM-DD 日期字符串"
		}
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(text)); err != nil {
			return "必须是 YYYY-MM-DD 日期字符串"
		}
		return ""
	case "datetime":
		text, ok := value.(string)
		if !ok {
			return "必须是日期时间字符串"
		}
		for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", time.RFC3339} {
			if _, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
				return ""
			}
		}
		return "必须是 YYYY-MM-DD HH:mm:ss 日期时间字符串"
	case "select", "radio":
		text, ok := value.(string)
		if !ok {
			return "必须是选项 value 字符串"
		}
		return validateDocumentFieldOptionMembership(definition, []string{text})
	case "checkbox":
		items, ok := value.([]any)
		if !ok {
			return "必须是选项 value 数组"
		}
		texts := make([]string, 0, len(items))
		for _, item := range items {
			text, ok := item.(string)
			if !ok {
				return "必须是选项 value 数组"
			}
			texts = append(texts, text)
		}
		return validateDocumentFieldOptionMembership(definition, texts)
	default: // text, textarea
		if _, ok := value.(string); !ok {
			return "必须是字符串"
		}
		return ""
	}
}

// 静态 options 在服务端校验成员；字典/知识库选项源在平台服务，
// 急诊服务不跨库校验（编辑器按选项源接口取数后提交）。
func validateDocumentFieldOptionMembership(definition DocumentFieldDefinition, values []string) string {
	if len(definition.Options) == 0 {
		return ""
	}
	allowed := make(map[string]bool, len(definition.Options))
	for _, option := range definition.Options {
		allowed[option.Value] = true
	}
	for _, value := range values {
		if !allowed[value] {
			return "值不在选项范围内"
		}
	}
	return ""
}

var documentFieldTokenPattern = regexp.MustCompile(`\{\{\s*field\.([A-Za-z][A-Za-z0-9_.\-]*)\s*\}\}`)

// ComposeDocumentContent 把模板正文中的 {{field.<key>}} 替换为字段
// 值文本（HTML 转义；select/radio 显示选项 label；checkbox 以顿号
// 连接）。缺失值替换为空并在 missing 中返回，供调用方决定是否拦截。
func ComposeDocumentContent(bodyHTML string, definitions []DocumentFieldDefinition, values map[string]any) (string, []string) {
	byKey := make(map[string]DocumentFieldDefinition, len(definitions))
	for _, definition := range definitions {
		byKey[definition.Key] = definition
	}
	missingSet := make(map[string]bool)
	content := documentFieldTokenPattern.ReplaceAllStringFunc(bodyHTML, func(match string) string {
		key := documentFieldTokenPattern.FindStringSubmatch(match)[1]
		value, exists := values[key]
		if !exists || documentFieldValueEmpty(value) {
			missingSet[key] = true
			return ""
		}
		return html.EscapeString(documentFieldDisplayText(byKey[key], value))
	})
	missing := make([]string, 0, len(missingSet))
	for key := range missingSet {
		missing = append(missing, key)
	}
	sort.Strings(missing)
	return content, missing
}

func documentFieldDisplayText(definition DocumentFieldDefinition, value any) string {
	labels := make(map[string]string, len(definition.Options))
	for _, option := range definition.Options {
		label := option.Label
		if label == "" {
			label = option.Value
		}
		labels[option.Value] = label
	}
	switch typed := value.(type) {
	case string:
		if label, ok := labels[typed]; ok {
			return label
		}
		return typed
	case bool:
		if typed {
			return "是"
		}
		return "否"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			parts = append(parts, documentFieldDisplayText(definition, item))
		}
		return strings.Join(parts, "、")
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(encoded)
	}
}

// DocumentDraftInput 是编辑器草稿自动保存请求：version 为乐观锁，
// contentHtml 可空（服务端按模板正文 + fieldValues 组合）。
type DocumentDraftInput struct {
	Version     int64          `json:"version"`
	Title       string         `json:"title"`
	ContentHTML string         `json:"contentHtml"`
	FieldValues map[string]any `json:"fieldValues"`
}

// DocumentSignInput 是签名请求。signatureImage 可空：为空时只记录
// 签名人/时间署名，绝不生成假签名图。
type DocumentSignInput struct {
	Version        int64  `json:"version"`
	SignatureImage string `json:"signatureImage"`
}

// DocumentReviseInput 是已签文书修订请求：reason 必填，version
// 为原签名文书乐观锁（可空，传了必须与当前版本一致否则 409）。
type DocumentReviseInput struct {
	Version int64  `json:"version"`
	Reason  string `json:"reason"`
}

// 版本快照变更类型。
const (
	DocumentChangeCreate     = "CREATE"
	DocumentChangeEdit       = "EDIT"
	DocumentChangeDraft      = "DRAFT"
	DocumentChangeSign       = "SIGN"
	DocumentChangeReviseFork = "REVISE_FORK"
	DocumentChangeReviseSign = "REVISE_SIGN"
	DocumentChangeSuperseded = "SUPERSEDED"
)

// DocumentVersionSnapshot 是文书版本历史一项（列表不带正文，详情带）。
type DocumentVersionSnapshot struct {
	DocumentID      int64          `json:"documentId"`
	Version         int64          `json:"version"`
	Title           string         `json:"title"`
	ContentHTML     string         `json:"contentHtml,omitempty"`
	FieldValues     map[string]any `json:"fieldValues,omitempty"`
	Status          string         `json:"status"`
	SignatureStatus string         `json:"signatureStatus"`
	// ChangeType: CREATE/EDIT/DRAFT/SIGN/REVISE_FORK/REVISE_SIGN/
	// SUPERSEDED；ChangeReason 为修订原因（修订链版本才有）。
	ChangeType    string `json:"changeType"`
	ChangeReason  string `json:"changeReason,omitempty"`
	CreatedBy     int64  `json:"createdBy"`
	CreatedByName string `json:"createdByName,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

// DocumentEditorOptionSource 告诉编辑器某字段的选项从哪里取：
// static 直接用 options；dictionary 调平台
// GET /projects/{id}/dictionaries/items?typeCodes=<dictionaryType>；
// knowledge 调平台知识库节点接口按 libraryCode/nodeCode 定位。
type DocumentEditorOptionSource struct {
	FieldKey       string                     `json:"fieldKey"`
	SourceType     string                     `json:"sourceType"` // static | dictionary | knowledge
	Options        []DocumentFieldOption      `json:"options,omitempty"`
	DictionaryType string                     `json:"dictionaryType,omitempty"`
	Knowledge      *DocumentFieldKnowledgeRef `json:"knowledge,omitempty"`
}

// DocumentEditorBootstrap 是编辑器打开文书时的一次取数：模板、字段
// 定义（含段落分组）、选项源、文书与签名状态、打印入口。
type DocumentEditorBootstrap struct {
	Template      DocumentTemplate             `json:"template"`
	Fields        []DocumentFieldDefinition    `json:"fields"`
	Sections      []string                     `json:"sections"`
	OptionSources []DocumentEditorOptionSource `json:"optionSources"`
	Document      *Document                    `json:"document,omitempty"`
	Editable      bool                         `json:"editable"`
	// CanRevise: 已签名且未被取代的文书可发起修订（POST revisePath）。
	CanRevise  bool                `json:"canRevise"`
	RevisePath string              `json:"revisePath,omitempty"`
	Print      DocumentEditorPrint `json:"print"`
}

// DocumentEditorPrint 给出保存/签名/打印一体化所需的相对路径模板，
// {documentId}/{jobId} 由前端替换。
type DocumentEditorPrint struct {
	RenderPath   string `json:"renderPath"`
	JobPath      string `json:"jobPath"`
	JobFilePath  string `json:"jobFilePath"`
	NursingPrint string `json:"nursingPrintPath"`
}

// --- 内嵌字段节点契约 ---
//
// 编辑器把结构化字段内嵌进正文：
//   <span data-field-key="chiefComplaint">腹痛</span>
// fieldValues 是唯一真相源：保存（创建/更新/草稿/签名）时服务端
// 对账节点并以 fieldValues 重新生成节点显示文本（select 显示
// label、checkbox 顿号连接、HTML 转义），保证签印一致，节点文本
// 被手改不会落库。校验规则：
//   - 未知 key 节点、同一 key 重复节点 -> invalid；
//   - 正文含字段节点时（内嵌模式），签名/定稿要求每个必填字段
//     都有节点且值非空 -> 缺节点/空值记 missing；草稿不拦截必填；
//   - 只读字段：已有值（previousValues）或模板默认值一旦确立，
//     提交不同值 -> invalid；首次填入（系统回填）允许；
//   - 正文残留 {{field.<key>}} token 一并按 fieldValues 替换。
// 前端编辑节点文本时必须同步 fieldValues，否则保存后节点文本
// 会被 fieldValues 覆盖。

var documentFieldNodeOpenPattern = regexp.MustCompile(
	`(?is)<(span|div|p|td|th|li|strong|em|b|i|u|label|a)\b([^>]*?\bdata-field-key\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))[^>]*)>`)

var documentFieldVoidNodePattern = regexp.MustCompile(
	`(?is)<(input|textarea)\b([^>]*?\bdata-field-key\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))[^>]*)>`)

// syncDocumentFieldNodeElements 扫描内嵌字段节点元素（同名标签嵌套
// 按深度找闭合标签），逐个回调对账并以 display 文本重写节点内容；
// 未闭合节点原样保留并记 invalid。
func syncDocumentFieldNodeElements(contentHTML string, noteNode func(key string) (DocumentFieldDefinition, bool), values map[string]any, invalid *[]string) string {
	var builder strings.Builder
	rest := contentHTML
	for {
		match := documentFieldNodeOpenPattern.FindStringSubmatchIndex(rest)
		if match == nil {
			builder.WriteString(rest)
			break
		}
		tag := rest[match[2]:match[3]]
		attrs := rest[match[4]:match[5]]
		key := ""
		for _, group := range []int{6, 8, 10} {
			if match[group] >= 0 {
				key = strings.TrimSpace(rest[match[group]:match[group+1]])
				break
			}
		}
		innerStart := match[1]
		closeStart, closeEnd := findDocumentElementClose(rest, innerStart, strings.ToLower(tag))
		if closeStart < 0 {
			*invalid = append(*invalid, key+"（内嵌节点未闭合）")
			builder.WriteString(rest[:innerStart])
			rest = rest[innerStart:]
			continue
		}
		builder.WriteString(rest[:match[0]])
		definition, ok := noteNode(key)
		if !ok {
			builder.WriteString(rest[match[0]:closeEnd])
		} else {
			display := ""
			if value, exists := values[key]; exists && !documentFieldValueEmpty(value) {
				display = html.EscapeString(documentFieldDisplayText(definition, value))
			}
			builder.WriteString("<" + tag + attrs + ">" + display + "</" + tag + ">")
		}
		rest = rest[closeEnd:]
	}
	return builder.String()
}

func findDocumentElementClose(content string, start int, tag string) (int, int) {
	pattern := regexp.MustCompile(`(?is)</?` + tag + `\b[^>]*>`)
	depth := 1
	for _, match := range pattern.FindAllStringIndex(content[start:], -1) {
		text := content[start+match[0] : start+match[1]]
		if strings.HasPrefix(text, "</") {
			depth--
			if depth == 0 {
				return start + match[0], start + match[1]
			}
		} else if !strings.HasSuffix(text, "/>") {
			depth++
		}
	}
	return -1, -1
}

// SyncDocumentFieldNodes 对账并同步内嵌字段节点，返回同步后的正文
// 与 missing/invalid 明细（格式与 ValidateDocumentFieldValues 一致）。
// previousValues 为落库前的值（创建时传 nil，只读按默认值校验）。
func SyncDocumentFieldNodes(contentHTML string, definitions []DocumentFieldDefinition, values, previousValues map[string]any, requireComplete bool) (string, []string, []string) {
	byKey := make(map[string]DocumentFieldDefinition, len(definitions))
	for _, definition := range definitions {
		byKey[definition.Key] = definition
	}
	var missing, invalid []string
	seen := make(map[string]int)
	nodeKeys := make(map[string]bool)

	noteNode := func(key string) (DocumentFieldDefinition, bool) {
		nodeKeys[key] = true
		seen[key]++
		definition, ok := byKey[key]
		if !ok {
			invalid = append(invalid, key+"（内嵌节点未在模板字段定义中）")
			return definition, false
		}
		if seen[key] > 1 {
			invalid = append(invalid, key+"（内嵌节点重复）")
			return definition, false
		}
		return definition, true
	}

	synced := syncDocumentFieldNodeElements(contentHTML, noteNode, values, &invalid)
	// input/textarea 节点只对账不改写（value 由前端表单态维护，
	// 打印正文不应含表单控件；出现即按节点计入对账）。
	documentFieldVoidNodePattern.ReplaceAllStringFunc(synced, func(match string) string {
		parts := documentFieldVoidNodePattern.FindStringSubmatch(match)
		noteNode(firstNonEmpty(parts[3], parts[4], parts[5]))
		return match
	})

	if len(nodeKeys) > 0 && requireComplete {
		for _, definition := range definitions {
			if definition.Required && !nodeKeys[definition.Key] {
				missing = append(missing, definition.Key)
			}
		}
	}
	for _, definition := range definitions {
		if !definition.Readonly {
			continue
		}
		baseline, hasBaseline := previousValues[definition.Key]
		if !hasBaseline || documentFieldValueEmpty(baseline) {
			baseline, hasBaseline = definition.DefaultValue, definition.DefaultValue != nil
		}
		if !hasBaseline || documentFieldValueEmpty(baseline) {
			continue
		}
		if submitted, exists := values[definition.Key]; exists &&
			!documentFieldValueEmpty(submitted) &&
			documentFieldDisplayText(definition, submitted) != documentFieldDisplayText(definition, baseline) {
			invalid = append(invalid, definition.Key+"（只读字段不可修改）")
		}
	}

	// 残留 {{field.<key>}} token 按 fieldValues 替换（签印一致）；
	// 未知 token key 记 invalid，不把占位符印到纸上。
	synced = documentFieldTokenPattern.ReplaceAllStringFunc(synced, func(match string) string {
		key := documentFieldTokenPattern.FindStringSubmatch(match)[1]
		definition, ok := byKey[key]
		if !ok {
			invalid = append(invalid, key+"（占位符未在模板字段定义中）")
			return match
		}
		if value, exists := values[key]; exists && !documentFieldValueEmpty(value) {
			return html.EscapeString(documentFieldDisplayText(definition, value))
		}
		if requireComplete && definition.Required {
			missing = append(missing, key)
		}
		return ""
	})

	missing = uniqueSortedStrings(missing)
	invalid = uniqueSortedStrings(invalid)
	return synced, missing, invalid
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}
