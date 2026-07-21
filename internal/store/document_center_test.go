package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestDocumentCenterMigrationHasNoFakeRenderPayload(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "029_document_center.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "status IN ('QUEUED', 'COMPLETED', 'FAILED')") || !strings.Contains(string(content), "error_code VARCHAR(64)") {
		t.Fatal("render jobs must persist explicit state and failure metadata")
	}
}
