package applicationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBasicManageFormTemplatePrintMigrationRegistersExistingPages 验证基础管理表单、文书模板和文书打印菜单接到已有组件键。
func TestBasicManageFormTemplatePrintMigrationRegistersExistingPages(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "092_basic_manage_form_template_print.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/basic-manage-form'",
		"'/basic-manage-templates'",
		"'/basic-manage-templates/designer'",
		"'/basic-doc-print'",
		"'dynamic-form-designer'",
		"'document-platform'",
		"'document-template-designer'",
		"DYNAMIC_FORM_DESIGNER",
		"DOCUMENT_CENTER",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("basic manage page migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{".vue' AS component_key", "src/", "views/"} {
		if strings.Contains(sqlText, forbidden) {
			t.Fatalf("basic manage page migration must persist symbolic component keys, found %q", forbidden)
		}
	}
}
