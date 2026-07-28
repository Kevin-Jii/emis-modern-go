// Package knowledgebaseexcel（知识库表格处理）提供知识库和节点选项工作簿的导入、兼容解析与导出能力。
//
// 文件名称：workbook.go
// 功能说明：实现知识库表格处理相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package knowledgebaseexcel

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"emis-unified-go/internal/model"
)

const (
	KindLibrary = "library"
	KindOptions = "options"
	maxRows     = 200000
)

var nonCodeCharacter = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

type ImportWorkbook struct {
	Kind            string
	SheetName       string
	SuggestedCode   string
	ForceNewLibrary bool
	Package         model.KnowledgeBaseImportPackage
	Options         []model.KnowledgeBaseNodeOption
}

type File struct {
	Name string
	Data []byte
}

// Parse 读取单个 Excel 文件并交由统一解析流程识别知识库或节点选项工作簿。
func Parse(reader io.Reader, filename string) (ImportWorkbook, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return ImportWorkbook{}, err
	}
	imports, err := ParseFiles([]File{{Name: filename, Data: data}})
	if err != nil {
		return ImportWorkbook{}, err
	}
	if len(imports) != 1 {
		return ImportWorkbook{}, errors.New("Excel 导入结果数量无效")
	}
	return imports[0], nil
}

// ParseFiles 解析文件，并保持调用方约定的输入、输出和错误边界。
func ParseFiles(files []File) ([]ImportWorkbook, error) {
	if len(files) == 0 {
		return nil, errors.New("请选择 Excel 文件")
	}
	type workbookFile struct {
		file   File
		sheets []string
	}
	workbooks := make([]workbookFile, 0, len(files))
	for _, file := range files {
		book, err := excelize.OpenReader(bytes.NewReader(file.Data))
		if err != nil {
			return nil, fmt.Errorf("打开 %s 失败: %w", file.Name, err)
		}
		workbooks = append(workbooks, workbookFile{file: file, sheets: book.GetSheetList()})
		book.Close()
	}
	legacyNodes := -1
	legacyOptions := -1
	for index, workbook := range workbooks {
		if containsSheet(workbook.sheets, "知识库数据") {
			legacyNodes = index
		}
		if containsSheet(workbook.sheets, "知识库选择项") {
			legacyOptions = index
		}
	}
	if (legacyNodes >= 0) != (legacyOptions >= 0) {
		return nil, errors.New("旧版知识库导入需要同时选择知识库数据和知识库选择项文件")
	}
	used := make(map[int]bool)
	result := make([]ImportWorkbook, 0, len(files))
	if legacyNodes >= 0 {
		parsed, err := parseLegacyWorkbookPair(workbooks[legacyNodes].file, workbooks[legacyOptions].file)
		if err != nil {
			return nil, err
		}
		result = append(result, parsed)
		used[legacyNodes] = true
		used[legacyOptions] = true
	}
	for index, workbook := range workbooks {
		if used[index] {
			continue
		}
		parsed, err := parseSingle(workbook.file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", workbook.file.Name, err)
		}
		result = append(result, parsed)
	}
	return result, nil
}

// parseSingle 打开工作簿并根据工作表名称选择知识库目录或节点选项解析器。
func parseSingle(file File) (ImportWorkbook, error) {
	reader := bytes.NewReader(file.Data)
	book, err := excelize.OpenReader(reader)
	if err != nil {
		return ImportWorkbook{}, fmt.Errorf("打开 Excel 失败: %w", err)
	}
	defer book.Close()
	sheets := book.GetSheetList()
	if len(sheets) == 0 {
		return ImportWorkbook{}, errors.New("Excel 中没有工作表")
	}
	if containsSheet(sheets, "知识库") && containsSheet(sheets, "节点") {
		return parseLibraryWorkbook(book)
	}
	return parseOptionWorkbook(book, sheets[0], file.Name)
}

// parseLegacyWorkbookPair 解析旧版兼容，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func parseLegacyWorkbookPair(nodeFile, optionFile File) (ImportWorkbook, error) {
	nodeBook, err := excelize.OpenReader(bytes.NewReader(nodeFile.Data))
	if err != nil {
		return ImportWorkbook{}, err
	}
	defer nodeBook.Close()
	optionBook, err := excelize.OpenReader(bytes.NewReader(optionFile.Data))
	if err != nil {
		return ImportWorkbook{}, err
	}
	defer optionBook.Close()
	nodeRows, err := nodeBook.GetRows("知识库数据")
	if err != nil {
		return ImportWorkbook{}, err
	}
	optionRows, err := optionBook.GetRows("知识库选择项")
	if err != nil {
		return ImportWorkbook{}, err
	}
	nodeTable, err := newTable(nodeRows)
	if err != nil {
		return ImportWorkbook{}, err
	}
	optionTable, err := newTable(optionRows)
	if err != nil {
		return ImportWorkbook{}, err
	}
	optionsByID := make(map[string][]model.KnowledgeBaseNodeOption)
	seenOptions := make(map[string]map[string]bool)
	for index, row := range optionTable.rows {
		dictionaryID := optionTable.required(row, "字典ID", "dictid")
		value := optionTable.required(row, "选项值", "value")
		text := optionTable.required(row, "选项文本", "text")
		if dictionaryID == "" || value == "" || text == "" {
			return ImportWorkbook{}, fmt.Errorf("知识库选择项第 %d 行数据不完整", index+2)
		}
		if seenOptions[dictionaryID] == nil {
			seenOptions[dictionaryID] = make(map[string]bool)
		}
		if seenOptions[dictionaryID][value] {
			return ImportWorkbook{}, fmt.Errorf("字典 %s 的选项值重复: %s", dictionaryID, value)
		}
		seenOptions[dictionaryID][value] = true
		optionsByID[dictionaryID] = append(optionsByID[dictionaryID], model.KnowledgeBaseNodeOption{Value: value, Text: strings.TrimSpace(text), OrderNum: len(optionsByID[dictionaryID]) + 1, Status: "0"})
	}
	type legacyNode struct {
		id       string
		parentID string
		code     string
		node     model.KnowledgeBaseNodeMutation
	}
	legacyNodes := make([]legacyNode, 0, len(nodeTable.rows))
	codeByID := make(map[string]string, len(nodeTable.rows))
	for index, row := range nodeTable.rows {
		id := nodeTable.required(row, "ID")
		name := nodeTable.required(row, "名称", "name")
		if id == "" || name == "" {
			return ImportWorkbook{}, fmt.Errorf("知识库数据第 %d 行的 ID 和名称不能为空", index+2)
		}
		code := nodeTable.value(row, "编码", "code")
		if code == "" {
			code = "group_" + id
		}
		if _, exists := codeByID[id]; exists {
			return ImportWorkbook{}, fmt.Errorf("知识库节点 ID 重复: %s", id)
		}
		codeByID[id] = code
		valueType, typeErr := parseLegacyValueType(nodeTable.value(row, "样式", "style"))
		if typeErr != nil {
			return ImportWorkbook{}, fmt.Errorf("知识库数据第 %d 行: %w", index+2, typeErr)
		}
		legacyNodes = append(legacyNodes, legacyNode{
			id: id, parentID: nodeTable.value(row, "父ID", "parentid"), code: code,
			node: model.KnowledgeBaseNodeMutation{
				Identifier: firstNonEmpty(nodeTable.value(row, "英文名称", "englishname"), "legacy_"+id),
				Code:       code, Name: name, BusinessDomain: nodeTable.value(row, "业务域", "businessdomain"),
				MaxLength: parseOrder(nodeTable.value(row, "长度", "maxlength"), 0), ValueType: valueType,
				OrderNum: index + 1, Status: "0", OptionsProvided: true, Options: optionsByID[id],
			},
		})
	}
	nodes := make([]model.KnowledgeBaseImportNode, 0, len(legacyNodes))
	for _, legacy := range legacyNodes {
		parentCode := ""
		if legacy.parentID != "" && legacy.parentID != "0" {
			var exists bool
			parentCode, exists = codeByID[legacy.parentID]
			if !exists {
				return ImportWorkbook{}, fmt.Errorf("父节点 ID 不存在: %s", legacy.parentID)
			}
		}
		nodes = append(nodes, model.KnowledgeBaseImportNode{ParentCode: parentCode, Node: legacy.node})
	}
	for dictionaryID := range optionsByID {
		if _, exists := codeByID[dictionaryID]; !exists {
			return ImportWorkbook{}, fmt.Errorf("选项引用的字典 ID 不存在: %s", dictionaryID)
		}
	}
	return ImportWorkbook{
		Kind: KindLibrary, SheetName: "知识库数据", SuggestedCode: "vital_signs", ForceNewLibrary: true,
		Package: model.KnowledgeBaseImportPackage{
			Library: model.KnowledgeBase{Code: "vital_signs", Name: "体征", Description: "旧版知识库 Excel 导入", Status: "0"},
			Nodes:   nodes,
		},
	}, nil
}

// parseLibraryWorkbook 解析知识库目录，并保持调用方约定的输入、输出和错误边界。
func parseLibraryWorkbook(book *excelize.File) (ImportWorkbook, error) {
	libraryRows, err := book.GetRows("知识库")
	if err != nil {
		return ImportWorkbook{}, err
	}
	libraryTable, err := newTable(libraryRows)
	if err != nil {
		return ImportWorkbook{}, fmt.Errorf("知识库工作表: %w", err)
	}
	if len(libraryTable.rows) != 1 {
		return ImportWorkbook{}, errors.New("知识库工作表必须且只能包含一条知识库记录")
	}
	libraryRow := libraryTable.rows[0]
	library := model.KnowledgeBase{
		Code:        libraryTable.required(libraryRow, "知识库编码", "编码", "basecode"),
		Name:        libraryTable.required(libraryRow, "知识库名称", "名称", "basename"),
		Description: libraryTable.value(libraryRow, "说明", "描述", "description"),
		OrderNum:    parseOrder(libraryTable.value(libraryRow, "排序", "ordernum"), 0),
		Status:      parseStatus(libraryTable.value(libraryRow, "状态", "status")),
	}
	if library.Code == "" || library.Name == "" {
		return ImportWorkbook{}, errors.New("知识库编码和知识库名称不能为空")
	}

	nodeRows, err := book.GetRows("节点")
	if err != nil {
		return ImportWorkbook{}, err
	}
	nodeTable, err := newTable(nodeRows)
	if err != nil {
		return ImportWorkbook{}, fmt.Errorf("节点工作表: %w", err)
	}
	nodes := make([]model.KnowledgeBaseImportNode, 0, len(nodeTable.rows))
	byCode := make(map[string]int)
	for index, row := range nodeTable.rows {
		code := nodeTable.required(row, "节点编码", "编码", "nodecode")
		name := nodeTable.required(row, "节点名称", "名称", "nodename")
		if code == "" || name == "" {
			return ImportWorkbook{}, fmt.Errorf("节点工作表第 %d 行的节点编码和节点名称不能为空", index+2)
		}
		if _, exists := byCode[code]; exists {
			return ImportWorkbook{}, fmt.Errorf("节点编码重复: %s", code)
		}
		valueType, typeErr := parseValueType(nodeTable.value(row, "类型", "valuetype"))
		if typeErr != nil {
			return ImportWorkbook{}, fmt.Errorf("节点工作表第 %d 行: %w", index+2, typeErr)
		}
		byCode[code] = index
		nodes = append(nodes, model.KnowledgeBaseImportNode{
			ParentCode: nodeTable.value(row, "父节点编码", "上级节点编码", "parentcode"),
			Node: model.KnowledgeBaseNodeMutation{
				Identifier:      nodeTable.value(row, "标识", "identifier"),
				Code:            code,
				Name:            name,
				BusinessDomain:  nodeTable.value(row, "业务域", "businessdomain"),
				MaxLength:       parseOrder(nodeTable.value(row, "长度", "maxlength"), 0),
				ValueType:       valueType,
				DictionaryType:  nodeTable.value(row, "系统字典", "字典类型", "dictionarytype"),
				OrderNum:        parseOrder(nodeTable.value(row, "排序", "ordernum"), index+1),
				Status:          parseStatus(nodeTable.value(row, "状态", "status")),
				OptionsProvided: true,
			},
		})
	}
	for _, node := range nodes {
		if node.ParentCode != "" {
			if _, exists := byCode[node.ParentCode]; !exists {
				return ImportWorkbook{}, fmt.Errorf("父节点编码不存在: %s", node.ParentCode)
			}
		}
	}

	if containsSheet(book.GetSheetList(), "选项") {
		optionRows, rowsErr := book.GetRows("选项")
		if rowsErr != nil {
			return ImportWorkbook{}, rowsErr
		}
		optionTable, tableErr := newTable(optionRows)
		if tableErr != nil {
			return ImportWorkbook{}, fmt.Errorf("选项工作表: %w", tableErr)
		}
		seen := make(map[string]map[string]bool)
		for index, row := range optionTable.rows {
			nodeCode := optionTable.required(row, "节点编码", "nodecode")
			value := optionTable.required(row, "选项值", "编码", "value", "optionvalue")
			text := optionTable.required(row, "选项文本", "名称", "text", "optiontext")
			nodeIndex, exists := byCode[nodeCode]
			if !exists {
				return ImportWorkbook{}, fmt.Errorf("选项工作表第 %d 行引用了不存在的节点: %s", index+2, nodeCode)
			}
			if value == "" || text == "" {
				return ImportWorkbook{}, fmt.Errorf("选项工作表第 %d 行的选项值和选项文本不能为空", index+2)
			}
			if seen[nodeCode] == nil {
				seen[nodeCode] = make(map[string]bool)
			}
			if seen[nodeCode][value] {
				return ImportWorkbook{}, fmt.Errorf("节点 %s 的选项值重复: %s", nodeCode, value)
			}
			seen[nodeCode][value] = true
			nodes[nodeIndex].Node.Options = append(nodes[nodeIndex].Node.Options, optionFromTable(optionTable, row, index+1, value, text))
		}
	}

	return ImportWorkbook{Kind: KindLibrary, SheetName: "知识库", SuggestedCode: library.Code, Package: model.KnowledgeBaseImportPackage{Library: library, Nodes: nodes}}, nil
}

// parseOptionWorkbook 解析选项，并保持调用方约定的输入、输出和错误边界。
func parseOptionWorkbook(book *excelize.File, sheetName, filename string) (ImportWorkbook, error) {
	rows, err := book.GetRows(sheetName)
	if err != nil {
		return ImportWorkbook{}, err
	}
	table, err := newTable(rows)
	if err != nil {
		return ImportWorkbook{}, err
	}
	options := make([]model.KnowledgeBaseNodeOption, 0, len(table.rows))
	seen := make(map[string]bool)
	for index, row := range table.rows {
		value := table.required(row, "编码", "选项值", "value", "optionvalue")
		text := table.required(row, "名称", "选项文本", "text", "optiontext")
		if value == "" && text == "" {
			continue
		}
		if value == "" || text == "" {
			return ImportWorkbook{}, fmt.Errorf("第 %d 行的编码和名称不能为空", index+2)
		}
		if seen[value] {
			return ImportWorkbook{}, fmt.Errorf("编码重复: %s", value)
		}
		seen[value] = true
		options = append(options, optionFromTable(table, row, index+1, value, text))
	}
	if len(options) == 0 {
		return ImportWorkbook{}, errors.New("Excel 中没有可导入的数据")
	}
	if len(options) > maxRows {
		return ImportWorkbook{}, fmt.Errorf("Excel 数据超过 %d 行限制", maxRows)
	}
	return ImportWorkbook{
		Kind:          KindOptions,
		SheetName:     strings.TrimSpace(sheetName),
		SuggestedCode: suggestedCode(filename),
		Options:       options,
	}, nil
}

// optionFromTable 执行选项表格，并保持调用方约定的输入、输出和错误边界。
func optionFromTable(table tableData, row []string, defaultOrder int, value, text string) model.KnowledgeBaseNodeOption {
	return model.KnowledgeBaseNodeOption{
		Value:      value,
		Text:       text,
		PinyinCode: table.value(row, "拼音码", "拼音", "pinyin", "pinyincode"),
		WubiCode:   table.value(row, "五笔码", "五笔", "wubi", "wubicode"),
		Comment:    table.value(row, "备注", "说明", "comment", "${comment}"),
		OrderNum:   parseOrder(table.value(row, "排序", "序号", "ordernum"), defaultOrder),
		Status:     parseStatus(table.value(row, "状态", "status")),
	}
}

// ExportLibrary 执行导出知识库目录，并保持调用方约定的输入、输出和错误边界。
func ExportLibrary(writer io.Writer, library model.KnowledgeBase, nodes []model.KnowledgeBaseNode) error {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetSheetName("Sheet1", "知识库"); err != nil {
		return err
	}
	book.NewSheet("节点")
	book.NewSheet("选项")
	headerStyle, bodyStyle, err := workbookStyles(book)
	if err != nil {
		return err
	}
	if err := writeSheet(book, "知识库", []string{"知识库编码", "知识库名称", "说明", "排序", "状态"}, [][]any{{library.Code, library.Name, library.Description, library.OrderNum, statusLabel(library.Status)}}, []float64{36, 28, 54, 12, 12}, headerStyle, bodyStyle); err != nil {
		return err
	}
	parentCodes := make(map[int64]string, len(nodes))
	for _, node := range nodes {
		parentCodes[node.ID] = node.Code
	}
	nodeRows := make([][]any, 0, len(nodes))
	optionRows := make([][]any, 0)
	for _, node := range nodes {
		nodeRows = append(nodeRows, []any{node.Code, node.Name, node.Identifier, parentCodes[node.ParentID], valueTypeLabel(node.ValueType), node.DictionaryType, node.BusinessDomain, node.MaxLength, node.OrderNum, statusLabel(node.Status)})
		for _, option := range node.Options {
			optionRows = append(optionRows, []any{node.Code, option.Value, option.Text, option.PinyinCode, option.WubiCode, option.Comment, option.OrderNum, statusLabel(option.Status)})
		}
	}
	if err := writeSheet(book, "节点", []string{"节点编码", "节点名称", "标识", "父节点编码", "类型", "系统字典", "业务域", "长度", "排序", "状态"}, nodeRows, []float64{30, 34, 24, 30, 16, 24, 24, 12, 12, 12}, headerStyle, bodyStyle); err != nil {
		return err
	}
	if err := writeSheet(book, "选项", []string{"节点编码", "选项值", "选项文本", "拼音码", "五笔码", "备注", "排序", "状态"}, optionRows, []float64{30, 24, 50, 36, 20, 50, 12, 12}, headerStyle, bodyStyle); err != nil {
		return err
	}
	book.SetActiveSheet(0)
	return book.Write(writer)
}

// ExportOptions 构建导出选项，并保持调用方约定的输入、输出和错误边界。
func ExportOptions(writer io.Writer, sheetName string, options []model.KnowledgeBaseNodeOption) error {
	book := excelize.NewFile()
	defer book.Close()
	sheetName = safeSheetName(sheetName)
	if err := book.SetSheetName("Sheet1", sheetName); err != nil {
		return err
	}
	headerStyle, bodyStyle, err := workbookStyles(book)
	if err != nil {
		return err
	}
	rows := make([][]any, 0, len(options))
	for _, option := range options {
		rows = append(rows, []any{option.Value, option.Text, option.PinyinCode, option.WubiCode, option.Comment, option.OrderNum, statusLabel(option.Status)})
	}
	if err := writeSheet(book, sheetName, []string{"编码", "名称", "拼音码", "五笔码", "备注", "排序", "状态"}, rows, []float64{24, 50, 36, 20, 50, 12, 12}, headerStyle, bodyStyle); err != nil {
		return err
	}
	return book.Write(writer)
}

type tableData struct {
	headings map[string]int
	rows     [][]string
}

// newTable 创建表格，并保持调用方约定的输入、输出和错误边界。
func newTable(rows [][]string) (tableData, error) {
	if len(rows) < 2 {
		return tableData{}, errors.New("工作表至少需要表头和一行数据")
	}
	headings := make(map[string]int)
	for index, value := range rows[0] {
		key := normalizeHeading(value)
		if key != "" {
			headings[key] = index
		}
	}
	return tableData{headings: headings, rows: rows[1:]}, nil
}

// value 按候选表头顺序读取当前行的首个匹配单元格，并去除首尾空白。
func (table tableData) value(row []string, names ...string) string {
	for _, name := range names {
		index, exists := table.headings[normalizeHeading(name)]
		if exists && index < len(row) {
			return strings.TrimSpace(row[index])
		}
	}
	return ""
}

// required 读取必填列的规范化值；具体缺失校验由调用方结合行号生成业务错误。
func (table tableData) required(row []string, names ...string) string {
	return table.value(row, names...)
}

// normalizeHeading 统一表头大小写并移除空格、连接符和中英文括号，兼容不同导入模板写法。
func normalizeHeading(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.NewReplacer(" ", "", "_", "", "-", "", "（", "", "）", "", "(", "", ")", "").Replace(value)
}

// containsSheet 忽略工作表名称首尾空白，判断工作簿是否包含指定页面。
func containsSheet(sheets []string, name string) bool {
	for _, sheet := range sheets {
		if strings.TrimSpace(sheet) == name {
			return true
		}
	}
	return false
}

// parseOrder 解析医嘱，并保持调用方约定的输入、输出和错误边界。
func parseOrder(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

// firstNonEmpty 按参数顺序返回首个去除空白后仍非空的字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// parseStatus 解析状态，并保持调用方约定的输入、输出和错误边界。
func parseStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "停用", "禁用", "disabled", "inactive":
		return "1"
	default:
		return "0"
	}
}

// parseValueType 把中英文节点类型名称转换为内部枚举，不支持的类型返回包含原值的校验错误。
func parseValueType(value string) (string, error) {
	types := map[string]string{
		"文本": "text", "text": "text", "日期": "date", "date": "date", "时间": "time", "time": "time",
		"数值": "number", "number": "number", "列表": "list", "list": "list", "单选框": "single", "single": "single",
		"复选框": "multiple", "multiple": "multiple", "系统字典": "system_dictionary", "systemdictionary": "system_dictionary",
		"图片": "image", "image": "image",
	}
	key := normalizeHeading(value)
	if result := types[key]; result != "" {
		return result, nil
	}
	return "", fmt.Errorf("不支持的节点类型: %s", value)
}

// parseLegacyValueType 解析旧版兼容，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func parseLegacyValueType(value string) (string, error) {
	switch normalizeHeading(value) {
	case "", "text":
		return "text", nil
	case "list":
		return "list", nil
	case "num", "number":
		return "number", nil
	case "date":
		return "date", nil
	case "time":
		return "time", nil
	case "single":
		return "single", nil
	case "multiple":
		return "multiple", nil
	case "image", "img", "picture":
		return "image", nil
	default:
		return "", fmt.Errorf("不支持的旧版节点样式: %s", value)
	}
}

// statusLabel 生成状态标签，并保持调用方约定的输入、输出和错误边界。
func statusLabel(status string) string {
	if status == "1" {
		return "停用"
	}
	return "启用"
}

// valueTypeLabel 生成标签，并保持调用方约定的输入、输出和错误边界。
func valueTypeLabel(value string) string {
	return map[string]string{"text": "文本", "date": "日期", "time": "时间", "number": "数值", "list": "列表", "single": "单选框", "multiple": "复选框", "system_dictionary": "系统字典", "image": "图片"}[value]
}

// suggestedCode 生成编码，并保持调用方约定的输入、输出和错误边界。
func suggestedCode(filename string) string {
	value := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	value = nonCodeCharacter.ReplaceAllString(value, "_")
	value = strings.Trim(value, "_")
	if value == "" {
		return "excel_options"
	}
	if len(value) > 90 {
		value = value[:90]
	}
	return value
}

// safeSheetName 替换 Excel 禁止字符、补齐空名称并按 Unicode 字符限制到 31 个字符。
func safeSheetName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.NewReplacer("/", "_", "\\", "_", "?", "_", "*", "_", "[", "_", "]", "_", ":", "_").Replace(value)
	if value == "" {
		value = "节点选项"
	}
	if len([]rune(value)) > 31 {
		value = string([]rune(value)[:31])
	}
	return value
}

// workbookStyles 创建导出工作簿共用的表头和正文样式，并返回两个样式标识供流式写入复用。
func workbookStyles(book *excelize.File) (int, int, error) {
	header, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF", Family: "Microsoft YaHei", Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"374151"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    []excelize.Border{{Type: "bottom", Color: "9CA3AF", Style: 1}},
	})
	if err != nil {
		return 0, 0, err
	}
	body, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Family: "Microsoft YaHei", Size: 10},
		Alignment: &excelize.Alignment{Vertical: "center"},
		NumFmt:    49,
	})
	return header, body, err
}

// writeSheet 使用流式写入器输出表头和数据行，统一应用样式、列宽并确保缓冲内容刷新到工作簿。
func writeSheet(book *excelize.File, sheet string, headers []string, rows [][]any, widths []float64, headerStyle, bodyStyle int) error {
	stream, err := book.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	for index, width := range widths {
		if err := stream.SetColWidth(index+1, index+1, width); err != nil {
			return err
		}
	}
	headerCells := make([]any, len(headers))
	for index, header := range headers {
		headerCells[index] = excelize.Cell{StyleID: headerStyle, Value: header}
	}
	if err := stream.SetRow("A1", headerCells, excelize.RowOpts{Height: 24}); err != nil {
		return err
	}
	for rowIndex, row := range rows {
		cells := make([]any, len(headers))
		for columnIndex := range headers {
			var value any
			if columnIndex < len(row) {
				value = row[columnIndex]
			}
			cells[columnIndex] = excelize.Cell{StyleID: bodyStyle, Value: value}
		}
		cell, _ := excelize.CoordinatesToCellName(1, rowIndex+2)
		if err := stream.SetRow(cell, cells, excelize.RowOpts{Height: 21}); err != nil {
			return err
		}
	}
	if err := stream.Flush(); err != nil {
		return err
	}
	return book.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
}
