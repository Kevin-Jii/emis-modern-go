package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

var documentTemplateListDriverSequence uint64

type documentTemplateListDriver struct {
	queries *[]string
}

func (testDriver *documentTemplateListDriver) Open(string) (driver.Conn, error) {
	return &documentTemplateListConn{testDriver: testDriver}, nil
}

type documentTemplateListConn struct {
	testDriver *documentTemplateListDriver
}

func (conn *documentTemplateListConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported")
}

func (conn *documentTemplateListConn) Close() error { return nil }

func (conn *documentTemplateListConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported")
}

func (conn *documentTemplateListConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	*conn.testDriver.queries = append(*conn.testDriver.queries, query)
	switch {
	case strings.Contains(query, "FROM document_templates"):
		return &documentTemplateListRows{
			columns: []string{"template_id", "project_id", "code", "name", "description", "version", "status", "paper_size", "orientation", "margins_json", "header_html", "footer_html", "body_html", "print_css", "create_time", "update_time"},
			values: [][]driver.Value{
				{int64(41), int64(12), "ER-NOTE", "急诊病历", "desc", int64(3), "DRAFT", "A4", "PORTRAIT", `{}`, `<header>院区</header>`, `<footer>页码</footer>`, `<article>模板正文一</article>`, `body{font-size:14px}`, "2026-07-26T09:00:00", "2026-07-26T10:00:00"},
				{int64(42), int64(12), "OP-NOTE", "手术记录", "desc", int64(2), "PUBLISHED", "A4", "PORTRAIT", `{}`, "", "", `<article>模板正文二</article>`, "", "2026-07-26T09:00:00", "2026-07-26T10:00:00"},
			},
		}, nil
	case strings.Contains(query, "FROM document_template_permissions"):
		return &documentTemplateListRows{
			columns: []string{"template_id", "role_id", "permission_mask"},
			values: [][]driver.Value{
				{int64(41), int64(7), "000004"},
				{int64(41), int64(8), "000012"},
				{int64(42), int64(9), "000001"},
			},
		}, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
}

type documentTemplateListRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (rows *documentTemplateListRows) Columns() []string { return rows.columns }

func (rows *documentTemplateListRows) Close() error { return nil }

func (rows *documentTemplateListRows) Next(destination []driver.Value) error {
	if rows.index >= len(rows.values) {
		return io.EOF
	}
	copy(destination, rows.values[rows.index])
	rows.index++
	return nil
}

type documentTemplateScannerFunc func(...any) error

func (f documentTemplateScannerFunc) Scan(destinations ...any) error {
	return f(destinations...)
}

func TestDocumentCenterMigrationDefinesProjectScopedResources(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "029_document_center.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, field := range []string{
		"document_templates", "project_id BIGINT NOT NULL", "code VARCHAR", "name VARCHAR", "description VARCHAR",
		"version BIGINT", "status VARCHAR", "paper_size VARCHAR", "orientation VARCHAR", "margins_json JSON",
		"body_html MEDIUMTEXT", "print_css MEDIUMTEXT", "document_template_permissions", "documents", "template_id BIGINT",
		"template_version BIGINT", "title VARCHAR", "patient_id BIGINT", "patient_name VARCHAR", "visit_no VARCHAR",
		"content_html MEDIUMTEXT", "document_render_jobs", "output_blob MEDIUMBLOB",
	} {
		if !strings.Contains(sql, field) {
			t.Fatalf("document center migration is missing %q", field)
		}
	}
	for _, constraint := range []string{
		"uk_document_templates_project_code (project_id, code)",
		"fk_document_templates_project FOREIGN KEY (project_id) REFERENCES projects(project_id)",
		"fk_documents_template FOREIGN KEY (template_id, project_id) REFERENCES document_templates(template_id, project_id)",
		"fk_document_render_jobs_document FOREIGN KEY (document_id, project_id) REFERENCES documents(document_id, project_id)",
	} {
		if !strings.Contains(sql, constraint) {
			t.Fatalf("document center migration is missing isolation constraint %q", constraint)
		}
	}
}

func TestDocumentListQueryDoesNotReturnEmbeddedHTML(t *testing.T) {
	if !strings.Contains(documentListSelect, "'' AS content_html") {
		t.Fatal("document list query must omit large document HTML payloads")
	}
	if !strings.Contains(documentSelect, "visit_no, content_html") {
		t.Fatal("document detail query must continue returning document HTML")
	}
}

func TestListDocumentTemplatesBatchesPermissionsWithoutDroppingContent(t *testing.T) {
	queries := make([]string, 0)
	driverName := fmt.Sprintf("document-template-list-%d", atomic.AddUint64(&documentTemplateListDriverSequence, 1))
	sql.Register(driverName, &documentTemplateListDriver{queries: &queries})
	database, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })

	items, err := (&Store{db: database}).ListDocumentTemplates(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != 2 {
		t.Fatalf("template list must use one template query and one permission query, got %d queries: %#v", len(queries), queries)
	}
	if !strings.Contains(queries[1], "WHERE project_id=?") || strings.Contains(queries[1], "template_id=?") {
		t.Fatalf("permissions must be loaded once for the project, query=%s", queries[1])
	}
	if len(items) != 2 || items[0].BodyHTML != `<article>模板正文一</article>` || items[0].HeaderHTML != `<header>院区</header>` {
		t.Fatalf("legacy template list content must remain compatible: %#v", items)
	}
	if len(items[0].Permissions) != 2 || items[0].Permissions[1].RoleID != 8 || items[0].Permissions[1].PermissionMask != "000012" {
		t.Fatalf("permissions were not grouped onto the first template: %#v", items[0].Permissions)
	}
	if len(items[1].Permissions) != 1 || items[1].Permissions[0].RoleID != 9 {
		t.Fatalf("permissions were not grouped onto the second template: %#v", items[1].Permissions)
	}
}

func TestDocumentCenterMigrationHasNoFakeRenderPayload(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "029_document_center.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "status IN ('QUEUED', 'COMPLETED', 'FAILED')") || !strings.Contains(string(content), "error_code VARCHAR(64)") {
		t.Fatal("render jobs must persist explicit state and failure metadata")
	}
}

func TestDocumentTemplateHeaderFooterMigrationAddsIndependentFields(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "062_document_template_header_footer.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{
		"ALTER TABLE document_templates",
		"ADD COLUMN header_html MEDIUMTEXT",
		"ADD COLUMN footer_html MEDIUMTEXT",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("document template header/footer migration is missing %q", required)
		}
	}
}

func TestScanDocumentTemplateIncludesHeaderAndFooter(t *testing.T) {
	item, err := scanTemplate(documentTemplateScannerFunc(func(destinations ...any) error {
		if len(destinations) != 16 {
			t.Fatalf("unexpected template column count: %d", len(destinations))
		}
		*destinations[0].(*int64) = 41
		*destinations[1].(*int64) = 12
		*destinations[2].(*string) = "ER-NOTE"
		*destinations[3].(*string) = "急诊病历"
		*destinations[4].(*string) = "desc"
		*destinations[5].(*int64) = 3
		*destinations[6].(*string) = "DRAFT"
		*destinations[7].(*string) = "A4"
		*destinations[8].(*string) = "PORTRAIT"
		*destinations[9].(*string) = `{"top":10}`
		*destinations[10].(*string) = `<strong>{{hospital.name}}</strong>`
		*destinations[11].(*string) = `<span>第 1 页</span>`
		*destinations[12].(*string) = `<main>{{document.content}}</main>`
		*destinations[13].(*string) = `main{font-size:14px}`
		*destinations[14].(*string) = "2026-07-26T09:00:00"
		*destinations[15].(*string) = "2026-07-26T10:00:00"
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if item.HeaderHTML != `<strong>{{hospital.name}}</strong>` || item.FooterHTML != `<span>第 1 页</span>` {
		t.Fatalf("header/footer fields were not scanned: %#v", item)
	}
	if item.Margins["top"] != float64(10) {
		t.Fatalf("margins were not decoded: %#v", item.Margins)
	}
}
