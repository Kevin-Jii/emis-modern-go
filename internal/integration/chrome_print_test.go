package integration

import (
	"context"
	"strings"
	"testing"
	"time"
)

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
		`<p>A &amp; B</p>`, `@page{size:A3 landscape;margin:10mm 11mm 12mm 13mm;}`,
		`default-src 'none'`,
	} {
		if !strings.Contains(markup, expected) {
			t.Fatalf("rendered HTML is missing %q: %s", expected, markup)
		}
	}
}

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

func TestDocumentPageCSSSupportsLabelOrientation(t *testing.T) {
	css := documentPageCSS(map[string]string{"paperSize": "LABEL", "orientation": "LANDSCAPE"})
	if !strings.Contains(css, "size:150mm 100mm") {
		t.Fatalf("unexpected label page CSS: %s", css)
	}
}

func TestChromePrintArgumentsKeepInputAndOutputExplicit(t *testing.T) {
	args := chromePrintArguments("/tmp/job", "/tmp/job/input file.html", "/tmp/job/output.pdf")
	joined := strings.Join(args, "\n")
	if !strings.Contains(joined, "--print-to-pdf=/tmp/job/output.pdf") || !strings.Contains(joined, "file:///tmp/job/input%20file.html") {
		t.Fatalf("unexpected chrome arguments: %v", args)
	}
}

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

func TestChromePrintServiceDoesNotClaimUnsupportedPrintPayloads(t *testing.T) {
	service := &ChromePrintService{}
	_, err := service.Render(context.Background(), PrintRequest{TemplateCode: "external-printer-template"})
	if err == nil || PublicErrorCode(err) != string(ErrorUnavailable) {
		t.Fatalf("unsupported print payload must remain explicitly unavailable: %v", err)
	}
}
