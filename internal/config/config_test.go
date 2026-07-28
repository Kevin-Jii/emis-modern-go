package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExampleConfig(t *testing.T) {
	t.Setenv("EMIS_AUTH_CONFIG", "../../config/config.yaml")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port <= 0 || cfg.MySQL.DSN == "" || !cfg.MySQL.AutoMigrate || cfg.MySQL.MigrationDir == "" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.MySQL.SchemaFile != cfg.MySQL.MigrationDir {
		t.Fatalf("legacy schema_file alias is not synchronized: %+v", cfg.MySQL)
	}
}

func TestLoadSupportsLegacySchemaFile(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	content := []byte("mysql:\n  dsn: test\n  schema_file: migrations\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "migrations")
	if cfg.MySQL.MigrationDir != want || cfg.MySQL.SchemaFile != want {
		t.Fatalf("legacy migration path was not resolved: got %+v want %s", cfg.MySQL, want)
	}
}
