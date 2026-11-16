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
	"strings"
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

// TestLoadForServiceAppliesPortAndDSNOverrides 验证服务进程使用独立端口和数据库连接配置。
func TestLoadForServiceAppliesPortAndDSNOverrides(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  port: 8080\nmysql:\n  dsn: shared-dsn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	t.Setenv("EMIS_FIRSTAID_PORT", "9123")
	t.Setenv("EMIS_FIRSTAID_MYSQL_DSN", "firstaid-dsn")

	cfg, err := LoadForService("firstaid", 8923)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 9123 || cfg.MySQL.DSN != "firstaid-dsn" {
		t.Fatalf("service overrides were not applied: port=%d dsn=%q", cfg.Server.Port, cfg.MySQL.DSN)
	}
}

func TestLoadForServiceAppliesConfiguredDatabase(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	contents := "mysql:\n  dsn: user:password@tcp(127.0.0.1:3306)/emis_auth?parseTime=true\n  service_databases:\n    aesthetic: emis_aesthetic\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)

	cfg, err := LoadForService("aesthetic", 8924)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.DSN != "user:password@tcp(127.0.0.1:3306)/emis_aesthetic?parseTime=true" {
		t.Fatalf("configured service database was not applied: %q", cfg.MySQL.DSN)
	}
}

func TestLoadForServiceDatabaseEnvironmentOverride(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	contents := "mysql:\n  dsn: user:password@tcp(127.0.0.1:3306)/emis_auth\n  service_databases:\n    aesthetic: emis_aesthetic\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	t.Setenv("EMIS_AESTHETIC_MYSQL_DATABASE", "emis_aesthetic_test")

	cfg, err := LoadForService("aesthetic", 8924)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.DSN != "user:password@tcp(127.0.0.1:3306)/emis_aesthetic_test" {
		t.Fatalf("database environment override was not applied: %q", cfg.MySQL.DSN)
	}
}

// TestLoadForServiceRejectsInvalidPort 验证服务端口环境变量不会接受越界配置。
func TestLoadForServiceRejectsInvalidPort(t *testing.T) {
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
	t.Setenv("EMIS_EMERGENCY_PORT", "70000")

	if _, err := LoadForService("emergency", 8922); err == nil {
		t.Fatal("out-of-range service port must be rejected")
	}
}

func TestLoadAppliesPlatformFileDefaultsAndOverrides(t *testing.T) {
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
	t.Setenv("EMIS_FILES_STORAGE_DIR", "secured-files")
	t.Setenv("EMIS_FILES_MAX_UPLOAD_BYTES", "4096")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Files.StorageDir != filepath.Join(dir, "secured-files") || cfg.Files.MaxUploadBytes != 4096 || cfg.Files.UploadTTLMinutes != 15 {
		t.Fatalf("unexpected file configuration: %+v", cfg.Files)
	}
}

func TestLoadRejectsInvalidPlatformFileLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("mysql:\n  dsn: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	t.Setenv("EMIS_FILES_MAX_UPLOAD_BYTES", "unlimited")
	if _, err := Load(); err == nil {
		t.Fatal("invalid file size limit must be rejected")
	}
}

func TestLoadForServiceAppliesEmergencyAndFirstAidDatabases(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	contents := "mysql:\n  dsn: user:password@tcp(127.0.0.1:3306)/emis_auth?parseTime=true\n  service_databases:\n    emergency: emis_emergency\n    firstaid: emis_firstaid\n    aesthetic: emis_aesthetic\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)

	emergency, err := LoadForService("emergency", 8922)
	if err != nil {
		t.Fatal(err)
	}
	if emergency.MySQL.DSN != "user:password@tcp(127.0.0.1:3306)/emis_emergency?parseTime=true" {
		t.Fatalf("emergency database was not applied: %q", emergency.MySQL.DSN)
	}

	firstaid, err := LoadForService("firstaid", 8923)
	if err != nil {
		t.Fatal(err)
	}
	if firstaid.MySQL.DSN != "user:password@tcp(127.0.0.1:3306)/emis_firstaid?parseTime=true" {
		t.Fatalf("first-aid database was not applied: %q", firstaid.MySQL.DSN)
	}
}

func TestExampleConfigDeclaresIndependentServiceDatabases(t *testing.T) {
	t.Setenv("EMIS_AUTH_CONFIG", "../../config/config.example.yaml")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, service := range []string{"emergency", "firstaid", "aesthetic"} {
		if strings.TrimSpace(cfg.MySQL.ServiceDatabases[service]) == "" {
			t.Fatalf("example config missing service database for %s: %+v", service, cfg.MySQL.ServiceDatabases)
		}
	}
}

func TestLoadForServiceUsesServiceMigrationDirectory(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	contents := "mysql:\n  dsn: user:password@tcp(127.0.0.1:3306)/emis_auth?parseTime=true\n  service_databases:\n    emergency: emis_emergency\n    firstaid: emis_firstaid\n    aesthetic: emis_aesthetic\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)

	for _, service := range []struct {
		name string
		port int
	}{{"emergency", 8922}, {"firstaid", 8923}, {"aesthetic", 8924}} {
		cfg, err := LoadForService(service.name, service.port)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(cfg.MySQL.MigrationDir) != service.name {
			t.Fatalf("%s migration dir = %q, want suffix %s", service.name, cfg.MySQL.MigrationDir, service.name)
		}
	}

	t.Setenv("EMIS_EMERGENCY_MYSQL_DSN", "user:password@tcp(127.0.0.1:3306)/custom_emergency")
	cfg, err := LoadForService("emergency", 8922)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(cfg.MySQL.MigrationDir) != "emergency" {
		t.Fatalf("override DSN should still use emergency migrations, got %q", cfg.MySQL.MigrationDir)
	}

	platform, err := LoadForService("platform", 8921)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(platform.MySQL.MigrationDir) != "migrations" {
		t.Fatalf("platform migration dir = %q", platform.MySQL.MigrationDir)
	}
}
