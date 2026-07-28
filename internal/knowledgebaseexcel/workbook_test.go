// Package knowledgebaseexcel（知识库表格处理）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：workbook_test.go
// 功能说明：验证知识库表格处理的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package knowledgebaseexcel

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"

	"emis-unified-go/internal/model"
)

// TestParseFlatOptionWorkbookKeepsSearchCodes 验证选项检索编码的预期行为、异常边界和回归约束。
func TestParseFlatOptionWorkbookKeepsSearchCodes(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	book.SetSheetName("Sheet1", "手术编码数据")
	rows := [][]any{{"编码", "名称", "拼音码", "五笔码", "${comment}"}, {"38.86Z", "脐部动脉的结扎", "QBDMDJZ", "1", "备注"}}
	for rowIndex, row := range rows {
		for columnIndex, value := range row {
			cell, _ := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+1)
			book.SetCellValue("手术编码数据", cell, value)
		}
	}
	buffer := new(bytes.Buffer)
	if err := book.Write(buffer); err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(bytes.NewReader(buffer.Bytes()), "cm3.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Kind != KindOptions || parsed.SheetName != "手术编码数据" || len(parsed.Options) != 1 {
		t.Fatalf("unexpected parse result: %#v", parsed)
	}
	option := parsed.Options[0]
	if option.Value != "38.86Z" || option.Text != "脐部动脉的结扎" || option.PinyinCode != "QBDMDJZ" || option.WubiCode != "1" || option.Comment != "备注" {
		t.Fatalf("flat option fields were lost: %#v", option)
	}
}

// TestExportOptionsRoundTrips 验证导出选项的预期行为、异常边界和回归约束。
func TestExportOptionsRoundTrips(t *testing.T) {
	options := []model.KnowledgeBaseNodeOption{{Value: "S86.902", Text: "小腿开放性外伤累及肌腱", PinyinCode: "XTKFXWSLJJ", WubiCode: "1", OrderNum: 1, Status: "0"}}
	buffer := new(bytes.Buffer)
	if err := ExportOptions(buffer, "手术编码数据", options); err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(bytes.NewReader(buffer.Bytes()), "options.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Options) != 1 || parsed.Options[0].Value != options[0].Value || parsed.Options[0].PinyinCode != options[0].PinyinCode {
		t.Fatalf("exported options did not round trip: %#v", parsed.Options)
	}
}

// TestParseFilesJoinsLegacyKnowledgeBasePair 验证文件旧版兼容知识库的预期行为、异常边界和回归约束。
func TestParseFilesJoinsLegacyKnowledgeBasePair(t *testing.T) {
	nodes := excelize.NewFile()
	defer nodes.Close()
	nodes.SetSheetName("Sheet1", "知识库数据")
	writeTestRows(t, nodes, "知识库数据", [][]any{
		{"ID", "父ID", "类别", "样式", "编码", "名称", "英文名称", "业务域", "长度"},
		{"5", "0", "10", "", "", "一般情况", "general", "physical_exam", "32"},
		{"14", "5", "10", "list", "10", "语调", "tone", "physical_exam", "16"},
	})
	nodeBuffer := new(bytes.Buffer)
	if err := nodes.Write(nodeBuffer); err != nil {
		t.Fatal(err)
	}

	items := excelize.NewFile()
	defer items.Close()
	items.SetSheetName("Sheet1", "知识库选择项")
	writeTestRows(t, items, "知识库选择项", [][]any{{"字典ID", "选项值", "选项文本"}, {"14", "1", "语调正常"}})
	itemBuffer := new(bytes.Buffer)
	if err := items.Write(itemBuffer); err != nil {
		t.Fatal(err)
	}

	imports, err := ParseFiles([]File{{Name: "dict.xlsx", Data: nodeBuffer.Bytes()}, {Name: "dict_item.xlsx", Data: itemBuffer.Bytes()}})
	if err != nil {
		t.Fatal(err)
	}
	if len(imports) != 1 || !imports[0].ForceNewLibrary || imports[0].Package.Library.Name != "体征" || len(imports[0].Package.Nodes) != 2 {
		t.Fatalf("unexpected legacy import: %#v", imports)
	}
	root := imports[0].Package.Nodes[0]
	child := imports[0].Package.Nodes[1]
	if root.Node.Code != "group_5" || root.Node.Identifier != "general" || root.Node.BusinessDomain != "physical_exam" || root.Node.MaxLength != 32 {
		t.Fatalf("legacy root metadata was lost: %#v", root)
	}
	if child.ParentCode != "group_5" || len(child.Node.Options) != 1 || child.Node.Options[0].Text != "语调正常" {
		t.Fatalf("legacy child/options were not joined: %#v", child)
	}
}

// writeTestRows 把测试表头和数据行写入指定工作表，供导入解析用例构造工作簿。
func writeTestRows(t *testing.T, book *excelize.File, sheet string, rows [][]any) {
	t.Helper()
	for rowIndex, row := range rows {
		for columnIndex, value := range row {
			cell, _ := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+1)
			if err := book.SetCellValue(sheet, cell, value); err != nil {
				t.Fatal(err)
			}
		}
	}
}
