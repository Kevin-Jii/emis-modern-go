package migration

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildMigrationFSAdaptsLegacyFilesWithoutChangingChecksum(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "001_init.sql")
	original := []byte("CREATE TABLE example (id BIGINT PRIMARY KEY);\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	migrationFS, sources, _, _, err := buildMigrationFSWithManifest(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	adapted, err := migrationFS.Open("00001_001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	defer adapted.Close()
	content, err := io.ReadAll(adapted)
	if err != nil {
		t.Fatal(err)
	}
	got := string(content)
	for _, required := range []string{"-- +goose NO TRANSACTION", "-- +goose Up", "-- +goose Down", "SIGNAL SQLSTATE"} {
		if !strings.Contains(got, required) {
			t.Fatalf("adapted migration is missing %q: %s", required, got)
		}
	}
	wantChecksum := fmt.Sprintf("%x", sha256.Sum256(original))
	if sources[1].checksum != wantChecksum {
		t.Fatalf("raw migration checksum changed: got %s want %s", sources[1].checksum, wantChecksum)
	}
}

func TestBuildMigrationFSPreservesGooseMigration(t *testing.T) {
	dir := t.TempDir()
	content := []byte("-- +goose Up\nSELECT 1;\n\n-- +goose Down\nSELECT 2;\n")
	if err := os.WriteFile(filepath.Join(dir, "002_goose.sql"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	migrationFS, sources, _, _, err := buildMigrationFSWithManifest(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	file, err := migrationFS.Open("00002_002_goose.sql")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	buffer, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(buffer) != string(content) {
		t.Fatalf("goose migration was unexpectedly rewritten: %q", string(buffer))
	}
	if sources[2].forwardOnly {
		t.Fatal("migration with a Down section must be reversible")
	}
}

func TestValidateLegacyRecordsSortsVersionsAndChecksChecksum(t *testing.T) {
	sources := map[string]source{
		"001_init.sql": {name: "001_init.sql", version: 1, checksum: "aaa"},
		"002_next.sql": {name: "002_next.sql", version: 2, checksum: "bbb"},
	}
	records := []legacyRecord{
		{name: "002_next.sql", checksum: "BBB", appliedAt: "2026-07-29 10:01:00"},
		{name: "001_init.sql", checksum: "aaa", appliedAt: "2026-07-29 10:00:00"},
	}
	versions, err := validateLegacyRecords(records, sources)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(versions) != "[1 2]" {
		t.Fatalf("unexpected versions: %v", versions)
	}
	if records[0].name != "001_init.sql" || records[1].name != "002_next.sql" {
		t.Fatalf("legacy records were not aligned with sorted versions: %#v", records)
	}
	records[0].checksum = "changed"
	if _, err := validateLegacyRecords(records, sources); err == nil || !strings.Contains(err.Error(), "checksum changed") {
		t.Fatalf("expected checksum error, got %v", err)
	}
}

func TestValidateLegacyRecordsResolvesRenamedFileByChecksum(t *testing.T) {
	sources := map[string]source{
		"020_seed_consultation_registration_menu.sql": {
			name:     "020_seed_consultation_registration_menu.sql",
			version:  22,
			checksum: "same-content",
		},
	}
	records := []legacyRecord{
		{name: "019_seed_consultation_registration_menu.sql", checksum: "SAME-CONTENT", appliedAt: "2026-07-29 10:00:00"},
	}
	versions, err := validateLegacyRecords(records, sources)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(versions) != "[22]" {
		t.Fatalf("renamed legacy migration resolved to unexpected versions: %v", versions)
	}
}

func TestValidateLegacyRecordsDeduplicatesOldAndCurrentFilenames(t *testing.T) {
	sources := map[string]source{
		"020_seed_consultation_registration_menu.sql": {
			name:     "020_seed_consultation_registration_menu.sql",
			version:  22,
			checksum: "same-content",
		},
	}
	records := []legacyRecord{
		{name: "020_seed_consultation_registration_menu.sql", checksum: "same-content", appliedAt: "2026-07-29 10:02:00"},
		{name: "019_seed_consultation_registration_menu.sql", checksum: "same-content", appliedAt: "2026-07-29 10:00:00"},
	}
	versions, err := validateLegacyRecords(records, sources)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(versions) != "[22]" {
		t.Fatalf("duplicate renamed migration was not collapsed: %v", versions)
	}
	if records[0].appliedAt != "2026-07-29 10:00:00" {
		t.Fatalf("expected earliest application time, got %s", records[0].appliedAt)
	}
}

func TestBuildProjectMigrationSet(t *testing.T) {
	_, sources, byName, _, err := buildMigrationFS(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) == 0 || sources[1].name != "001_init.sql" {
		t.Fatalf("unexpected project migration set: %#v", sources)
	}
	if byName["019_seed_iframe_print_menu.sql"].version != 20 || byName["019_seed_not_menu_imitate_login.sql"].version != 21 {
		t.Fatalf("duplicate historical versions were not mapped in order: %#v", byName)
	}
	if byName["041_gradeforms.sql"].version != 41 {
		t.Fatalf("version mapping did not converge at the historical gap: %#v", byName["041_gradeforms.sql"])
	}
}

func TestHistoricalManifestRejectsInsertedLowVersion(t *testing.T) {
	paths, err := migrationPaths(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, filepath.Join("..", "..", "migrations", "019_inserted_late.sql"))
	sortMigrationPaths(paths)
	if err := validateHistoricalManifest(paths); err == nil || !strings.Contains(err.Error(), "historical migration manifest changed") {
		t.Fatalf("expected historical manifest error, got %v", err)
	}
}

func TestCreateUsesNextSequentialGooseVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "001_init.sql"), []byte("SELECT 1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := create(dir, "add example", false); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "002_add_example.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !upPattern.Match(content) || !downPattern.Match(content) {
		t.Fatalf("created migration is not a complete Goose migration: %s", content)
	}
}

func TestInstalledGooseValidatesProjectMigrationSet(t *testing.T) {
	_, err := exec.LookPath("goose")
	if err != nil {
		t.Skip("goose CLI is not installed")
	}
	if err := Validate(t.Context(), filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationVersionRejectsInvalidFilename(t *testing.T) {
	if version, err := migrationVersion("077_add_table.sql"); err != nil || version != 77 {
		t.Fatalf("unexpected version result: %d, %v", version, err)
	}
	if _, err := migrationVersion("add_table.sql"); err == nil {
		t.Fatal("expected invalid filename error")
	}
}
