// Package migration（数据库迁移）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：migration_test.go
// 功能说明：验证数据库迁移的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

// TestBuildMigrationFSAdaptsLegacyFilesWithoutChangingChecksum 验证数据库迁移旧版兼容文件校验和的预期行为、异常边界和回归约束。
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

// TestBuildMigrationFSPreservesGooseMigration 验证数据库迁移的预期行为、异常边界和回归约束。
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

// TestValidateLegacyRecordsSortsVersionsAndChecksChecksum 验证校验旧版兼容记录排序版本校验和的预期行为、异常边界和回归约束。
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

// TestValidateLegacyRecordsAcceptsKnownChecksumPredecessor 验证校验旧版兼容记录校验和的预期行为、异常边界和回归约束。
func TestValidateLegacyRecordsAcceptsKnownChecksumPredecessor(t *testing.T) {
	sources := map[string]source{
		"076_document_template_designer.sql": {
			name:     "076_document_template_designer.sql",
			version:  76,
			checksum: "current",
		},
	}
	records := []legacyRecord{{
		name:      "076_document_template_designer.sql",
		checksum:  "bbb7d7b5fade72c1162ea2384e0c4a92b7405d602498691e3f20e2d0cadbf6f8",
		appliedAt: "2026-07-29 10:00:00",
	}}
	versions, err := validateLegacyRecords(records, sources)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(versions) != "[76]" {
		t.Fatalf("known predecessor resolved to unexpected versions: %v", versions)
	}
	records[0].checksum = "unknown"
	if _, err := validateLegacyRecords(records, sources); err == nil || !strings.Contains(err.Error(), "checksum changed") {
		t.Fatalf("unknown predecessor checksum must still fail, got %v", err)
	}
}

// TestValidateLegacyRecordsResolvesRenamedFileByChecksum 验证校验旧版兼容记录文件校验和的预期行为、异常边界和回归约束。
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

// TestValidateLegacyRecordsDeduplicatesOldAndCurrentFilenames 验证校验旧版兼容记录当前的预期行为、异常边界和回归约束。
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

// TestValidateLegacyRecordsAllowsArchivedMigrationInHistoricalGap 验证校验旧版兼容记录数据库迁移的预期行为、异常边界和回归约束。
func TestValidateLegacyRecordsAllowsArchivedMigrationInHistoricalGap(t *testing.T) {
	sources := map[string]source{
		"050_current.sql": {name: "050_current.sql", version: 50, checksum: "before"},
		"052_current.sql": {name: "052_current.sql", version: 52, checksum: "after"},
	}
	records := []legacyRecord{
		{name: "050_current.sql", checksum: "before", appliedAt: "2026-07-29 10:00:00"},
		{name: "051_pre_triage_reference_data.sql", checksum: "archived", appliedAt: "2026-07-29 10:01:00"},
		{name: "052_current.sql", checksum: "after", appliedAt: "2026-07-29 10:02:00"},
	}
	versions, err := validateLegacyRecords(records, sources)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(versions) != "[50 52]" {
		t.Fatalf("archived migration must not enter the Goose ledger: %v", versions)
	}
	if records[0].name != "050_current.sql" || records[1].name != "052_current.sql" {
		t.Fatalf("resolved records were not compacted around archived migration: %#v", records)
	}
}

// TestValidateLegacyRecordsAllowsArchivedMigrationWithReusedPrefix 验证校验旧版兼容记录数据库迁移的预期行为、异常边界和回归约束。
func TestValidateLegacyRecordsAllowsArchivedMigrationWithReusedPrefix(t *testing.T) {
	sources := map[string]source{
		"052_current.sql": {name: "052_current.sql", version: 52, checksum: "current"},
	}
	records := []legacyRecord{
		{name: "052_archived.sql", checksum: "archived", appliedAt: "2026-07-29 10:00:00"},
		{name: "052_current.sql", checksum: "current", appliedAt: "2026-07-29 10:01:00"},
	}
	versions, err := validateLegacyRecords(records, sources)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(versions) != "[52]" || records[0].name != "052_current.sql" {
		t.Fatalf("archived migration with reused prefix was not ignored: %v, %#v", versions, records)
	}
}

// TestValidateLegacyRecordsRejectsMissingFileOutsideHistoricalManifest 验证校验旧版兼容记录文件的预期行为、异常边界和回归约束。
func TestValidateLegacyRecordsRejectsMissingFileOutsideHistoricalManifest(t *testing.T) {
	records := []legacyRecord{
		{name: "078_removed.sql", checksum: "removed", appliedAt: "2026-07-29 10:00:00"},
	}
	if _, err := validateLegacyRecords(records, nil); err == nil || !strings.Contains(err.Error(), "no current SQL file") {
		t.Fatalf("expected post-manifest error, got %v", err)
	}
}

// TestBuildProjectMigrationSet 验证数据库迁移的预期行为、异常边界和回归约束。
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

// TestHistoricalManifestRejectsInsertedLowVersion 验证版本的预期行为、异常边界和回归约束。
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

func TestIndependentMigrationSetDoesNotUsePlatformManifest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "migrations", "aesthetic")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "001_baseline.sql"), []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\nSELECT 1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, sources, _, _, err := buildMigrationFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sources[1].name != "001_baseline.sql" {
		t.Fatalf("unexpected independent migration sources: %#v", sources)
	}
}

// TestCreateUsesNextSequentialGooseVersion 验证新增版本的预期行为、异常边界和回归约束。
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

// TestInstalledGooseValidatesProjectMigrationSet 验证校验数据库迁移的预期行为、异常边界和回归约束。
func TestInstalledGooseValidatesProjectMigrationSet(t *testing.T) {
	_, err := exec.LookPath("goose")
	if err != nil {
		t.Skip("goose CLI is not installed")
	}
	if err := Validate(t.Context(), filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
}

// TestMigrationVersionRejectsInvalidFilename 验证数据库迁移版本的预期行为、异常边界和回归约束。
func TestMigrationVersionRejectsInvalidFilename(t *testing.T) {
	if version, err := migrationVersion("077_add_table.sql"); err != nil || version != 77 {
		t.Fatalf("unexpected version result: %d, %v", version, err)
	}
	if _, err := migrationVersion("add_table.sql"); err == nil {
		t.Fatal("expected invalid filename error")
	}
}
