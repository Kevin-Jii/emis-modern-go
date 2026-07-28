// Package config（配置）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：config_test.go
// 功能说明：验证配置的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadExampleConfig 验证配置的预期行为、异常边界和回归约束。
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

// TestLoadSupportsLegacySchemaFile 验证旧版兼容数据库结构文件的预期行为、异常边界和回归约束。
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

// TestLoadAppliesLoggingDefaultsAndLevelOverride 验证日志默认值会生效且环境变量可以覆盖日志级别。
func TestLoadAppliesLoggingDefaultsAndLevelOverride(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	if err := os.WriteFile(path, []byte("mysql:\n  dsn: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	t.Setenv("EMIS_LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Logging.Level != "debug" || cfg.Logging.Encoding != "json" {
		t.Fatalf("unexpected logging defaults: %+v", cfg.Logging)
	}
	if len(cfg.Logging.OutputPaths) != 1 || cfg.Logging.OutputPaths[0] != "stdout" {
		t.Fatalf("unexpected logging output paths: %+v", cfg.Logging.OutputPaths)
	}
	if len(cfg.Logging.ErrorOutputPaths) != 1 || cfg.Logging.ErrorOutputPaths[0] != "stderr" {
		t.Fatalf("unexpected logging error paths: %+v", cfg.Logging.ErrorOutputPaths)
	}
}
