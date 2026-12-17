package migration

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestIndependentBaselinesMatchOwnedTables(t *testing.T) {
	t.Parallel()
	assertBaselineTables(t, filepath.Join("..", "..", "migrations", "emergency", "001_baseline.sql"), EmergencySchemaTables)
	assertBaselineTables(t, filepath.Join("..", "..", "migrations", "firstaid", "001_baseline.sql"), FirstAidSchemaTables)
	assertBaselineTables(t, filepath.Join("..", "..", "migrations", "forms", "001_baseline.sql"), FormsSchemaTables)
}

func TestBusinessBaselinesForbidPlatformForeignKeys(t *testing.T) {
	t.Parallel()
	forbidden := regexp.MustCompile(`(?i)REFERENCES\s+(projects|users|departments|roles|files|platform_menus|project_menus)\s*\(`)
	for _, rel := range []string{
		filepath.Join("..", "..", "migrations", "emergency"),
		filepath.Join("..", "..", "migrations", "firstaid"),
		filepath.Join("..", "..", "migrations", "aesthetic"),
		filepath.Join("..", "..", "migrations", "forms"),
	} {
		entries, err := os.ReadDir(rel)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
				continue
			}
			content, err := os.ReadFile(filepath.Join(rel, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if forbidden.Find(content) != nil {
				t.Errorf("%s/%s contains a cross-database foreign key", filepath.Base(rel), entry.Name())
			}
		}
	}
}

func assertBaselineTables(t *testing.T, path string, want []string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^CREATE TABLE IF NOT EXISTS ([A-Za-z0-9_]+) `)
	var got []string
	for _, match := range re.FindAllStringSubmatch(string(content), -1) {
		got = append(got, match[1])
	}
	if len(got) != len(want) {
		t.Fatalf("%s table count: got %d want %d\ngot=%v\nwant=%v", path, len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s table[%d]=%q want %q", path, i, got[i], want[i])
		}
	}
}
