package model

import (
	"fmt"
	"strings"
	"testing"
)

func TestSyncDocumentFieldNodesReconcilesAndRegenerates(t *testing.T) {
	definitions, err := ParseDocumentFieldDefinitions([]DocumentTemplateProtectedField{
		{"key": "chiefComplaint", "label": "主诉", "type": "textarea", "required": true},
		{"key": "allergy", "label": "过敏史", "type": "select", "options": []any{
			map[string]any{"label": "无过敏", "value": "none"},
		}},
		{"key": "patientName", "label": "姓名", "type": "text", "readonly": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]any{"chiefComplaint": "腹痛<b>", "allergy": "none", "patientName": "张三"}
	synced, missing, invalid := SyncDocumentFieldNodes(
		`<p>主诉：<span data-field-key="chiefComplaint">被手改的文本</span></p>`+
			`<p>过敏：<span class="f" data-field-key='allergy'>none</span></p>`+
			`<p>姓名：<span data-field-key="patientName">张三</span></p>`,
		definitions, values, map[string]any{"patientName": "张三"}, true)
	if len(missing) != 0 || len(invalid) != 0 {
		t.Fatalf("valid nodes rejected: missing=%v invalid=%v", missing, invalid)
	}
	if !strings.Contains(synced, "腹痛&lt;b&gt;") || strings.Contains(synced, "被手改") ||
		!strings.Contains(synced, "无过敏") {
		t.Fatalf("node display not regenerated from fieldValues: %s", synced)
	}

	// 未知/重复节点、必填缺节点、只读改值都要拦截。
	_, missing, invalid = SyncDocumentFieldNodes(
		`<span data-field-key="unknownKey">x</span><span data-field-key="allergy">无过敏</span>`+
			`<span data-field-key="allergy">无过敏</span><span data-field-key="patientName">李四</span>`,
		definitions,
		map[string]any{"allergy": "none", "patientName": "李四"},
		map[string]any{"patientName": "张三"}, true)
	if len(missing) != 1 || missing[0] != "chiefComplaint" {
		t.Fatalf("required field without node must be missing at sign: %v", missing)
	}
	joined := strings.Join(invalid, " ")
	for _, want := range []string{"unknownKey", "重复", "只读"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("invalid %q not reported: %v", want, invalid)
		}
	}

	// 草稿不拦截必填缺节点；无节点正文（侧栏模式）签名不要求节点。
	_, missing, _ = SyncDocumentFieldNodes(
		`<span data-field-key="allergy">无过敏</span>`, definitions, values, nil, false)
	if len(missing) != 0 {
		t.Fatalf("draft must allow missing required node: %v", missing)
	}
	_, missing, invalid = SyncDocumentFieldNodes(
		`<p>纯正文</p>`, definitions, values, nil, true)
	if len(missing) != 0 || len(invalid) != 0 {
		t.Fatalf("node-less content must not require nodes: %v %v", missing, invalid)
	}
}

func TestDocumentRenderInputNormalizeAndPageRange(t *testing.T) {
	input := DocumentRenderInput{}
	if err := input.Normalize(3); err != nil || input.Mode != DocumentRenderModeFull {
		t.Fatalf("empty render input must default to full: %+v %v", input, err)
	}
	for _, bad := range []DocumentRenderInput{
		{Mode: "partial"},
		{Mode: "continuation"},
		{Mode: "continuation", SinceVersion: 4},
		{Mode: "continuation", SinceVersion: 2, TopBlankMm: 300},
		{PageRange: "3-2"},
		{PageRange: "0"},
		{PageRange: "a"},
	} {
		if err := bad.Normalize(3); err == nil {
			t.Fatalf("invalid render input accepted: %+v", bad)
		}
	}
	same := DocumentRenderInput{Mode: "continuation", SinceVersion: 3}
	if err := same.Normalize(3); err != ErrDocumentContinuationNoNewContent {
		t.Fatalf("since==current must be no-new-content: %v", err)
	}
	pages, err := ParseDocumentPageRange("2,4-5,4")
	if err != nil || fmt.Sprint(pages) != "[2 4 5]" {
		t.Fatalf("page range parse wrong: %v %v", pages, err)
	}
}

func TestBuildDocumentContinuationContentDiffsBlocks(t *testing.T) {
	since := `<p>第一段</p><p>第二段</p>`
	current := `<p>第一段</p><p>第二段（已改）</p><div><p>新增段</p></div>`
	content, changed := BuildDocumentContinuationContent(current, since, 2, 42.5)
	if !changed || strings.Contains(content, "<p>第一段</p>") ||
		!strings.Contains(content, "第二段（已改）") || !strings.Contains(content, "新增段") ||
		!strings.Contains(content, `height:42.5mm`) ||
		!strings.Contains(content, `data-since-version="2"`) {
		t.Fatalf("continuation content wrong: %s", content)
	}
	if _, changed := BuildDocumentContinuationContent(since, since, 2, 0); changed {
		t.Fatal("identical content must report no change")
	}
	blocks := SplitDocumentTopLevelBlocks(`<div><p>嵌套</p><p>两段</p></div>裸文本<p>尾</p>`)
	if len(blocks) != 3 {
		t.Fatalf("top level blocks wrong: %q", blocks)
	}
}

func TestDocumentTemplateSnapshotApplyTo(t *testing.T) {
	template := DocumentTemplate{ID: 1, Version: 2, Code: "ER", BodyHTML: "旧正文",
		PrintCSS: ".old{}", ProtectedFields: []DocumentTemplateProtectedField{{"key": "a"}}}
	snapshot := NewDocumentTemplateSnapshot(template)
	template.Version = 3
	template.BodyHTML = "新正文"
	template.PrintCSS = ".new{}"
	effective := snapshot.ApplyTo(template)
	if effective.Version != 2 || effective.BodyHTML != "旧正文" || effective.PrintCSS != ".old{}" {
		t.Fatalf("snapshot must freeze template: %+v", effective)
	}
}

func TestDocumentSignatureBlockAndMarkDetection(t *testing.T) {
	if block := DocumentSignatureBlockHTML("", "", ""); block != "" {
		t.Fatalf("unsigned must not fabricate signature block: %s", block)
	}
	block := DocumentSignatureBlockHTML("王医生", "2026-12-21T10:00:00", "data:image/png;base64,AAAA")
	if !strings.Contains(block, "王医生") || !strings.Contains(block, "2026-12-21 10:00:00") ||
		!strings.Contains(block, "data:image/png") {
		t.Fatalf("signature block wrong: %s", block)
	}
	if !DocumentContentHasSignatureMark(`<p>{{signature.name}}</p>`) ||
		!DocumentContentHasSignatureMark(`<span data-signature="name"></span>`) ||
		DocumentContentHasSignatureMark(`<p>正文</p>`) {
		t.Fatal("signature mark detection wrong")
	}
}

// syntheticPDF 构造经典 xref 结构的 3 页 PDF（页对象 3/4/5）。
func syntheticPDF() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>",
	}
	var builder strings.Builder
	builder.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for index, body := range objects {
		offsets[index+1] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index+1, body)
	}
	xref := builder.Len()
	fmt.Fprintf(&builder, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for number := 1; number <= len(objects); number++ {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[number])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, xref)
	return []byte(builder.String())
}

func TestCountAndExtractPDFPages(t *testing.T) {
	pdf := syntheticPDF()
	if got := CountPDFPages(pdf); got != 3 {
		t.Fatalf("page count=%d want 3", got)
	}
	extracted, err := ExtractPDFPages(pdf, []int{2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := CountPDFPages(extracted); got != 2 {
		t.Fatalf("extracted page count=%d want 2: %s", got, extracted)
	}
	if !strings.Contains(string(extracted), "/Kids [4 0 R 5 0 R]") ||
		!strings.Contains(string(extracted), "/Count 2") {
		t.Fatalf("extracted kids/count wrong: %s", extracted)
	}
	if _, err := ExtractPDFPages(pdf, []int{4}); err == nil {
		t.Fatal("out of range page must be rejected")
	}
	if got := CountPDFPages([]byte("not pdf")); got != 0 {
		t.Fatalf("non-pdf page count=%d want 0", got)
	}
}
