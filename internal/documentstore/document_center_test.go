// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：document_center_test.go
// 功能说明：验证文档中心的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentstore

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

	"emis-unified-go/internal/model"
)

var documentTemplateListDriverSequence uint64

type documentTemplateListDriver struct {
	queries *[]string
}

// Open 创建文档模板列表测试连接，满足 database/sql 驱动接口。
func (testDriver *documentTemplateListDriver) Open(string) (driver.Conn, error) {
	return &documentTemplateListConn{testDriver: testDriver}, nil
}

type documentTemplateListConn struct {
	testDriver *documentTemplateListDriver
}

// Prepare 明确返回不支持预编译语句，确保测试只走 QueryContext 路径。
func (conn *documentTemplateListConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported")
}

// Close 关闭无资源的测试连接并返回成功。
func (conn *documentTemplateListConn) Close() error { return nil }

// Begin 明确返回不支持事务，避免测试误走未实现路径。
func (conn *documentTemplateListConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported")
}

// QueryContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (conn *documentTemplateListConn) QueryContext(_ context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	*conn.testDriver.queries = append(*conn.testDriver.queries, query)
	switch {
	case strings.Contains(query, "FROM document_templates"):
		values := [][]driver.Value{
			{int64(41), int64(12), "ER-NOTE", "急诊病历", "desc", "病程记录", int64(3), "急诊科", int64(1), true, `[{"id":"patient-name","locked":true}]`, int64(3), "DRAFT", "A4", "PORTRAIT", `{}`, `<header>院区</header>`, `<footer>页码</footer>`, `<article>模板正文一</article>`, `body{font-size:14px}`, "2026-07-26T09:00:00", "2026-07-26T10:00:00"},
			{int64(42), int64(12), "OP-NOTE", "手术记录", "desc", "手术记录", int64(4), "手术科", int64(2), false, `[]`, int64(2), "PUBLISHED", "A4", "PORTRAIT", `{}`, "", "", `<article>模板正文二</article>`, "", "2026-07-26T09:00:00", "2026-07-26T10:00:00"},
		}
		if strings.Contains(query, "template_id=?") {
			if len(arguments) < 2 {
				return nil, errors.New("template detail query is missing template id")
			}
			switch arguments[1].Value {
			case int64(41):
				values = values[:1]
			case int64(42):
				values = values[1:]
			default:
				values = make([][]driver.Value, 0)
			}
		}
		return &documentTemplateListRows{
			columns: []string{"template_id", "project_id", "code", "name", "description", "template_type", "department_id", "department_name", "sort_order", "enabled", "protected_fields_json", "version", "status", "paper_size", "orientation", "margins_json", "header_html", "footer_html", "body_html", "print_css", "create_time", "update_time"},
			values:  values,
		}, nil
	case strings.Contains(query, "FROM document_template_permissions"):
		if strings.Contains(query, "template_id=?") {
			if len(arguments) < 2 {
				return nil, errors.New("template permission query is missing template id")
			}
			values := make([][]driver.Value, 0)
			if arguments[1].Value == int64(41) {
				values = [][]driver.Value{{int64(7), "000100"}, {int64(8), "001100"}}
			}
			return &documentTemplateListRows{
				columns: []string{"role_id", "permission_mask"},
				values:  values,
			}, nil
		}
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

// Columns 返回测试结果集预设的列名，满足数据库驱动 Rows 接口。
func (rows *documentTemplateListRows) Columns() []string { return rows.columns }

// Close 关闭内存测试结果集，无需释放额外资源。
func (rows *documentTemplateListRows) Close() error { return nil }

// Next 逐行复制测试数据到驱动目标切片，耗尽后返回 EOF。
func (rows *documentTemplateListRows) Next(destination []driver.Value) error {
	if rows.index >= len(rows.values) {
		return io.EOF
	}
	copy(destination, rows.values[rows.index])
	rows.index++
	return nil
}

type documentTemplateScannerFunc func(...any) error

// Scan 调用测试提供的扫描函数，把目标参数交给具体用例填充。
func (f documentTemplateScannerFunc) Scan(destinations ...any) error {
	return f(destinations...)
}

// TestDocumentCenterMigrationDefinesProjectScopedResources 验证文档中心数据库迁移资源的预期行为、异常边界和回归约束。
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

// TestDocumentListQueryDoesNotReturnEmbeddedHTML 验证文档列表查询页面内容的预期行为、异常边界和回归约束。
func TestDocumentListQueryDoesNotReturnEmbeddedHTML(t *testing.T) {
	if !strings.Contains(documentListSelect, "'' AS content_html") {
		t.Fatal("document list query must omit large document HTML payloads")
	}
	if !strings.Contains(documentSelect, "visit_no, content_html") {
		t.Fatal("document detail query must continue returning document HTML")
	}
}

// TestListDocumentTemplatesBatchesPermissionsWithoutDroppingContent 验证列表文档模板批量权限的预期行为、异常边界和回归约束。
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
	if items[0].TemplateType != "病程记录" || items[0].DepartmentID != 3 || items[0].DepartmentName != "急诊科" || items[0].SortOrder != 1 || !items[0].Enabled {
		t.Fatalf("template maintenance fields were not scanned: %#v", items[0])
	}
	if len(items[0].ProtectedFields) != 1 || items[0].ProtectedFields[0]["id"] != "patient-name" || items[0].ProtectedFields[0]["locked"] != true {
		t.Fatalf("protected field metadata was not preserved: %#v", items[0].ProtectedFields)
	}
	if len(items[0].Permissions) != 2 || items[0].Permissions[1].RoleID != 8 || items[0].Permissions[1].PermissionMask != "000012" {
		t.Fatalf("permissions were not grouped onto the first template: %#v", items[0].Permissions)
	}
	if len(items[1].Permissions) != 1 || items[1].Permissions[0].RoleID != 9 {
		t.Fatalf("permissions were not grouped onto the second template: %#v", items[1].Permissions)
	}
}

// TestGetDocumentTemplateReturnsFullContentAndPermissions 验证文档模板权限的预期行为、异常边界和回归约束。
func TestGetDocumentTemplateReturnsFullContentAndPermissions(t *testing.T) {
	queries := make([]string, 0)
	driverName := fmt.Sprintf("document-template-detail-%d", atomic.AddUint64(&documentTemplateListDriverSequence, 1))
	sql.Register(driverName, &documentTemplateListDriver{queries: &queries})
	database, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })

	item, err := (&Store{db: database}).GetDocumentTemplate(context.Background(), 12, 41)
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != 2 || !strings.Contains(queries[0], "project_id=? AND template_id=?") || !strings.Contains(queries[1], "template_id=?") {
		t.Fatalf("template detail must use project-scoped template and permission queries: %#v", queries)
	}
	if item.ID != 41 || item.Code != "ER-NOTE" || item.BodyHTML != `<article>模板正文一</article>` || item.HeaderHTML != `<header>院区</header>` || item.FooterHTML != `<footer>页码</footer>` {
		t.Fatalf("template detail content was not returned: %#v", item)
	}
	if len(item.Permissions) != 2 || item.Permissions[1].RoleID != 8 || item.Permissions[1].PermissionMask != "001100" {
		t.Fatalf("template detail permissions were not returned: %#v", item.Permissions)
	}
}

// TestGetDocumentTemplateReturnsNotFound 验证文档模板的预期行为、异常边界和回归约束。
func TestGetDocumentTemplateReturnsNotFound(t *testing.T) {
	queries := make([]string, 0)
	driverName := fmt.Sprintf("document-template-missing-%d", atomic.AddUint64(&documentTemplateListDriverSequence, 1))
	sql.Register(driverName, &documentTemplateListDriver{queries: &queries})
	database, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })

	_, err = (&Store{db: database}).GetDocumentTemplate(context.Background(), 12, 999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing template must return ErrNotFound, got %v", err)
	}
	if len(queries) != 1 {
		t.Fatalf("missing template must not query permissions: %#v", queries)
	}
}

// TestDocumentCenterMigrationHasNoFakeRenderPayload 验证文档中心数据库迁移渲染的预期行为、异常边界和回归约束。
func TestDocumentCenterMigrationHasNoFakeRenderPayload(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "029_document_center.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "status IN ('QUEUED', 'COMPLETED', 'FAILED')") || !strings.Contains(string(content), "error_code VARCHAR(64)") {
		t.Fatal("render jobs must persist explicit state and failure metadata")
	}
}

// TestDocumentTemplateHeaderFooterMigrationAddsIndependentFields 验证文档模板数据库迁移字段的预期行为、异常边界和回归约束。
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

// TestDocumentTemplateMaintenanceMigrationAddsFilteringAndProtectionFields 验证文档模板维护数据库迁移字段的预期行为、异常边界和回归约束。
func TestDocumentTemplateMaintenanceMigrationAddsFilteringAndProtectionFields(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "068_document_template_maintenance.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{
		"ALTER TABLE document_templates",
		"template_type VARCHAR(100) NOT NULL DEFAULT ''",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"department_name VARCHAR(200) NOT NULL DEFAULT ''",
		"sort_order INT NOT NULL DEFAULT 0",
		"enabled TINYINT(1) NOT NULL DEFAULT 1",
		"protected_fields_json JSON",
		"idx_document_templates_project_maintenance",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("document template maintenance migration is missing %q", required)
		}
	}
}

// TestDocumentTemplateDesignerMigrationRegistersHiddenAllowlistedPage 验证文档模板数据库迁移页面的预期行为、异常边界和回归约束。
func TestDocumentTemplateDesignerMigrationRegistersHiddenAllowlistedPage(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "076_document_template_designer.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{
		"'document-template-designer'",
		"'/documents/templates/designer'",
		"'模板设计器'",
		"'DOCUMENT_CENTER'",
		"template_page.node_type='PAGE'",
		"template_page.menu_key='document-templates'",
		"template_page.parent_menu_id",
		"application.application_key='document-center'",
		"navigation_visible",
		"patient_context_required",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("document template designer migration is missing %q", required)
		}
	}
	if !strings.Contains(sql, "  1,\n  0,\n  0") {
		t.Fatal("template designer route must be enabled, hidden from navigation, and independent of patient context")
	}
}

// TestDocumentTemplateWhereSupportsMaintenanceFilters 验证文档模板筛选条件维护筛选的预期行为、异常边界和回归约束。
func TestDocumentTemplateWhereSupportsMaintenanceFilters(t *testing.T) {
	enabled := true
	where, args := documentTemplateWhere(12, model.DocumentTemplateQuery{
		Keyword: " 病程 ", TemplateType: "病程记录", DepartmentID: 3, Status: "PUBLISHED", Enabled: &enabled,
	})
	for _, clause := range []string{"project_id=?", "code LIKE ?", "template_type=?", "department_id=?", "status=?", "enabled=?"} {
		if !strings.Contains(where, clause) {
			t.Fatalf("template filter is missing %q: %s", clause, where)
		}
	}
	if len(args) != 8 || args[0] != int64(12) || args[1] != "%病程%" || args[4] != "病程记录" || args[5] != int64(3) || args[6] != "PUBLISHED" || args[7] != true {
		t.Fatalf("unexpected template filter args: %#v", args)
	}
}

// TestScanDocumentTemplateIncludesHeaderAndFooter 验证文档模板的预期行为、异常边界和回归约束。
func TestScanDocumentTemplateIncludesHeaderAndFooter(t *testing.T) {
	item, err := scanTemplate(documentTemplateScannerFunc(func(destinations ...any) error {
		if len(destinations) != 22 {
			t.Fatalf("unexpected template column count: %d", len(destinations))
		}
		*destinations[0].(*int64) = 41
		*destinations[1].(*int64) = 12
		*destinations[2].(*string) = "ER-NOTE"
		*destinations[3].(*string) = "急诊病历"
		*destinations[4].(*string) = "desc"
		*destinations[5].(*string) = "病程记录"
		*destinations[6].(*int64) = 3
		*destinations[7].(*string) = "急诊科"
		*destinations[8].(*int) = 9
		*destinations[9].(*bool) = true
		*destinations[10].(*string) = `[{"id":"patient-name","allowRemarks":false}]`
		*destinations[11].(*int64) = 3
		*destinations[12].(*string) = "DRAFT"
		*destinations[13].(*string) = "A4"
		*destinations[14].(*string) = "PORTRAIT"
		*destinations[15].(*string) = `{"top":10}`
		*destinations[16].(*string) = `<strong>{{hospital.name}}</strong>`
		*destinations[17].(*string) = `<span>第 1 页</span>`
		*destinations[18].(*string) = `<main>{{document.content}}</main>`
		*destinations[19].(*string) = `main{font-size:14px}`
		*destinations[20].(*string) = "2026-07-26T09:00:00"
		*destinations[21].(*string) = "2026-07-26T10:00:00"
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
	if item.TemplateType != "病程记录" || item.DepartmentID != 3 || item.SortOrder != 9 || len(item.ProtectedFields) != 1 {
		t.Fatalf("maintenance fields were not decoded: %#v", item)
	}
}

// TestDocumentClassificationHasNoLocalTables 验证文书分类没有可复用的本地分类目录表。
func TestDocumentClassificationHasNoLocalTables(t *testing.T) {
	err := filepath.Walk(filepath.Join("..", "..", "migrations"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".sql") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sqlText := strings.ToLower(string(content))
		for _, blocked := range []string{
			"create table if not exists document_classifications",
			"create table if not exists document_classification",
			"create table if not exists document_categories",
			"create table if not exists document_category",
			"create table if not exists document_template_types",
		} {
			if strings.Contains(sqlText, blocked) {
				t.Fatalf("%s unexpectedly defines %s", path, blocked)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	modelContent, err := os.ReadFile(filepath.Join("..", "model", "document_center.go"))
	if err != nil {
		t.Fatal(err)
	}
	modelText := string(modelContent)
	if !strings.Contains(modelText, "TemplateType") {
		t.Fatal("document template model must keep templateType as a template field")
	}
	for _, blocked := range []string{"DocumentClassification", "DocumentCategory", "DOCUMENT_CLASSIFICATION"} {
		if strings.Contains(modelText, blocked) {
			t.Fatalf("document center model must not invent blocked contract %s", blocked)
		}
	}
}
