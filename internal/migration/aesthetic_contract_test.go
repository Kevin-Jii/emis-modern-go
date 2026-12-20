package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAestheticTreatmentProcedureNameMigration(t *testing.T) {
	dir := filepath.Join("..", "..", "migrations", "aesthetic")
	path := filepath.Join(dir, "011_treatment_procedure_name.sql")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"-- +goose Up",
		"ADD COLUMN procedure_name VARCHAR(160) NOT NULL DEFAULT ''",
		"JOIN catalog_items ci",
		"SET tr.procedure_name=ci.item_name",
		"-- +goose Down",
		"DROP COLUMN procedure_name",
	} {
		if !strings.Contains(string(content), fragment) {
			t.Errorf("migration is missing %q", fragment)
		}
	}

	_, sources, byName, _, err := buildMigrationFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sources[11].name != filepath.Base(path) || byName[filepath.Base(path)].version != 11 {
		t.Fatalf("unexpected aesthetic migration registration: source=%#v byName=%#v", sources[11], byName[filepath.Base(path)])
	}
}

func TestAestheticStorePlatformMappingMigrationContract(t *testing.T) {
	content := readAestheticMigration(t, "012_store_platform_mapping.sql")
	assertSQLFragments(t, content, []string{
		"-- +goose Up",
		"CREATE TABLE aesthetic_store_platform_mappings",
		"project_id BIGINT NOT NULL",
		"aesthetic_store_id BIGINT UNSIGNED NOT NULL",
		"platform_store_id BIGINT NOT NULL",
		"platform_org_id BIGINT NOT NULL",
		"platform_department_id BIGINT NOT NULL",
		"UNIQUE KEY uk_store_platform_mappings_project_id (project_id, platform_store_mapping_id)",
		"UNIQUE KEY uk_store_platform_mappings_local_store (project_id, aesthetic_store_id)",
		"UNIQUE KEY uk_store_platform_mappings_platform_store (project_id, platform_store_id)",
		"FOREIGN KEY (project_id, aesthetic_store_id) REFERENCES aesthetic_stores(project_id, aesthetic_store_id)",
		"INSERT INTO aesthetic_store_platform_mappings",
		"WHERE external_store_id IS NOT NULL AND external_store_id > 0",
		"-- +goose Down",
		"DROP TABLE aesthetic_store_platform_mappings",
		"MODIFY COLUMN external_store_id BIGINT NOT NULL",
		"ADD UNIQUE KEY uk_aesthetic_stores_external_store (project_id, external_store_id)",
		"ADD CONSTRAINT chk_aesthetic_stores_external_id CHECK (external_store_id > 0)",
	})
	assertSQLFragmentsAbsent(t, content, []string{
		"FOREIGN KEY (platform_store_id)",
		"FOREIGN KEY (platform_org_id)",
		"FOREIGN KEY (platform_department_id)",
		"REFERENCES projects(",
		"REFERENCES organizations(",
		"REFERENCES departments(",
	})
}

func TestAestheticDynamicFormConsentMigrationContract(t *testing.T) {
	content := readAestheticMigration(t, "013_dynamic_form_consents.sql")
	assertSQLFragments(t, content, []string{
		"-- +goose Up",
		"ALTER TABLE consent_templates",
		"MODIFY COLUMN file_id BIGINT NULL",
		"ADD COLUMN dynamic_form_id VARCHAR(128) NULL",
		"ADD COLUMN dynamic_form_version INT UNSIGNED NULL",
		"ADD COLUMN definition_snapshot JSON NULL",
		"ADD COLUMN definition_sha256 CHAR(64) NULL",
		"ADD UNIQUE KEY uk_consent_templates_dynamic_form_version (project_id, dynamic_form_id, dynamic_form_version)",
		"ADD CONSTRAINT chk_consent_templates_source CHECK",
		"ALTER TABLE consent_signatures",
		"ADD COLUMN form_data JSON NULL",
		"ADD COLUMN form_data_sha256 CHAR(64) NULL",
		"ADD CONSTRAINT chk_consent_signatures_source CHECK",
		"-- +goose Down",
		"CREATE PROCEDURE guard_dynamic_form_consent_rollback()",
		"SIGNAL SQLSTATE '45000'",
		"CALL guard_dynamic_form_consent_rollback()",
		"DROP CHECK chk_consent_signatures_source",
		"DROP COLUMN form_data_sha256",
		"DROP COLUMN definition_snapshot",
		"DROP COLUMN dynamic_form_version",
		"DROP COLUMN dynamic_form_id",
		"DROP INDEX uk_consent_templates_dynamic_form_version",
	})
	assertSQLFragmentsAbsent(t, content, []string{
		"DELETE FROM consent_signatures WHERE dynamic_form_id IS NOT NULL",
		"DELETE FROM consent_templates WHERE dynamic_form_id IS NOT NULL",
		"FOREIGN KEY (dynamic_form_id)",
		"REFERENCES first_aid_dynamic_forms",
		"REFERENCES dynamic_forms",
	})
}

func TestAestheticStoreScopedAppointmentMigrationContract(t *testing.T) {
	content := readAestheticMigration(t, "015_store_scoped_appointments.sql")
	assertSQLFragments(t, content, []string{
		"-- +goose Up",
		"CREATE PROCEDURE guard_store_scoped_appointment_migration()",
		"SELECT 1 FROM resources WHERE aesthetic_store_id IS NULL",
		"SIGNAL SQLSTATE '45000'",
		"HAVING COUNT(DISTINCT r.aesthetic_store_id)<>1",
		"ADD COLUMN service_store_id BIGINT UNSIGNED NULL",
		"MODIFY COLUMN service_store_id BIGINT UNSIGNED NOT NULL",
		"MODIFY COLUMN aesthetic_store_id BIGINT UNSIGNED NOT NULL",
		"FOREIGN KEY (project_id, service_store_id) REFERENCES aesthetic_stores(project_id, aesthetic_store_id)",
		"FOREIGN KEY (project_id, appointment_id, service_store_id) REFERENCES appointments(project_id, appointment_id, service_store_id)",
		"FOREIGN KEY (project_id, resource_id, service_store_id) REFERENCES resources(project_id, resource_id, aesthetic_store_id)",
		"-- +goose Down",
		"DROP FOREIGN KEY fk_appointment_resources_resource_store",
		"DROP COLUMN service_store_id",
	})
	assertSQLFragmentsAbsent(t, content, []string{
		"UPDATE resources SET aesthetic_store_id=1",
		"DELETE FROM appointments",
		"REFERENCES projects(",
	})
}

func TestAestheticOrganizationWorkforceMigrationContract(t *testing.T) {
	content := readAestheticMigration(t, "014_organization_workforce_foundation.sql")
	assertSQLFragments(t, content, []string{
		"CREATE TABLE aesthetic_organizations",
		"parent_organization_id BIGINT UNSIGNED NULL",
		"FOREIGN KEY (project_id, parent_organization_id) REFERENCES aesthetic_organizations(project_id, organization_id)",
		"ADD COLUMN organization_id BIGINT UNSIGNED NULL",
		"CREATE TABLE aesthetic_departments",
		"platform_department_id BIGINT NOT NULL DEFAULT 0",
		"CREATE TABLE aesthetic_employees",
		"platform_user_id BIGINT NOT NULL",
		"UNIQUE KEY uk_aesthetic_employees_store_no (project_id, aesthetic_store_id, employee_no)",
		"CREATE TABLE customer_service_assignments",
		"CREATE TABLE department_schedules",
		"CREATE TABLE customer_service_assignment_transfer_batches",
		"ADD COLUMN aesthetic_employee_id BIGINT UNSIGNED NULL",
		"ADD COLUMN receptionist_employee_id BIGINT UNSIGNED NULL",
		"ADD COLUMN temporary_steward_employee_id BIGINT UNSIGNED NULL",
		"-- +goose Down",
	})
	assertSQLFragmentsAbsent(t, content, []string{
		"FOREIGN KEY (platform_user_id)",
		"FOREIGN KEY (platform_department_id)",
		"REFERENCES users(",
		"REFERENCES projects(",
	})
}

func TestAestheticLatestMigrationsAreDiscoverable(t *testing.T) {
	dir := filepath.Join("..", "..", "migrations", "aesthetic")
	paths, err := migrationPaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 || filepath.Base(paths[len(paths)-1]) != "016_campus_scope_phase3.sql" {
		t.Fatalf("latest aesthetic migration is not discoverable: %v", paths)
	}

	_, sources, byName, byVirtual, err := buildMigrationFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	for version, name := range map[int64]string{
		12: "012_store_platform_mapping.sql",
		13: "013_dynamic_form_consents.sql",
		14: "014_organization_workforce_foundation.sql",
		15: "015_store_scoped_appointments.sql",
		16: "016_campus_scope_phase3.sql",
	} {
		source, ok := sources[version]
		if !ok || source.name != name || source.forwardOnly {
			t.Fatalf("unexpected aesthetic migration %d registration: %#v", version, source)
		}
		if byName[name] != source || byVirtual[source.virtualName] != source {
			t.Fatalf("aesthetic migration %d indexes are inconsistent: source=%#v byName=%#v byVirtual=%#v", version, source, byName[name], byVirtual[source.virtualName])
		}
	}
}

func readAestheticMigration(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "aesthetic", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func assertSQLFragments(t *testing.T, content string, fragments []string) {
	t.Helper()
	normalized := normalizeSQL(content)
	for _, fragment := range fragments {
		if !strings.Contains(normalized, normalizeSQL(fragment)) {
			t.Errorf("migration is missing %q", fragment)
		}
	}
}

func assertSQLFragmentsAbsent(t *testing.T, content string, fragments []string) {
	t.Helper()
	normalized := normalizeSQL(content)
	for _, fragment := range fragments {
		if strings.Contains(normalized, normalizeSQL(fragment)) {
			t.Errorf("migration contains forbidden cross-service constraint %q", fragment)
		}
	}
}

func normalizeSQL(value string) string {
	return strings.ToUpper(strings.Join(strings.Fields(value), " "))
}
