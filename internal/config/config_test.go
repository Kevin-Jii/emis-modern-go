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
	for _, service := range []string{"emergency", "firstaid", "aesthetic", "forms"} {
		if strings.TrimSpace(cfg.MySQL.ServiceDatabases[service]) == "" {
			t.Fatalf("example config missing service database for %s: %+v", service, cfg.MySQL.ServiceDatabases)
		}
	}
}

// TestFormsDatabaseResolution 验证动态表单独立库 DSN 解析：默认
// emis_forms、service_databases.forms、env 覆盖、forms 服务保留
// 自身配置（端口 8900）而其他业务服务隔离清除。
func TestFormsDatabaseResolution(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	contents := "mysql:\n  dsn: user:password@tcp(127.0.0.1:3306)/emis_auth?parseTime=true\n  service_databases:\n    firstaid: emis_firstaid\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)

	platform, err := LoadForService("platform", 8921)
	if err != nil {
		t.Fatal(err)
	}
	if platform.MySQL.FormsDSN != "user:password@tcp(127.0.0.1:3306)/emis_forms?parseTime=true" {
		t.Fatalf("default forms DSN = %q", platform.MySQL.FormsDSN)
	}
	if filepath.Base(platform.MySQL.FormsMigrationDir) != "forms" {
		t.Fatalf("forms migration dir = %q", platform.MySQL.FormsMigrationDir)
	}

	t.Setenv("EMIS_FORMS_MYSQL_DATABASE", "emis_forms_test")
	platform, err = LoadForService("platform", 8921)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(platform.MySQL.FormsDSN, "/emis_forms_test?") {
		t.Fatalf("env forms database not applied: %q", platform.MySQL.FormsDSN)
	}

	t.Setenv("EMIS_FORMS_MYSQL_DSN", "forms-user:secret@tcp(127.0.0.1:3306)/custom_forms")
	platform, err = LoadForService("platform", 8921)
	if err != nil {
		t.Fatal(err)
	}
	if platform.MySQL.FormsDSN != "forms-user:secret@tcp(127.0.0.1:3306)/custom_forms" {
		t.Fatalf("env forms DSN not applied: %q", platform.MySQL.FormsDSN)
	}

	firstaid, err := LoadForService("firstaid", 8923)
	if err != nil {
		t.Fatal(err)
	}
	if firstaid.MySQL.FormsDSN != "" || firstaid.MySQL.FormsMigrationDir != "" {
		t.Fatalf("business service must not retain forms config: %+v", firstaid.MySQL)
	}

	forms, err := LoadForService("forms", 8900)
	if err != nil {
		t.Fatal(err)
	}
	if forms.Server.Port != 8900 || forms.MySQL.FormsDSN == "" || filepath.Base(forms.MySQL.FormsMigrationDir) != "forms" {
		t.Fatalf("forms service must retain forms config on port 8900: port=%d mysql=%+v", forms.Server.Port, forms.MySQL)
	}
	if forms.Auth.SigningPrivateKey != "" || forms.Services != (ServicesConfig{}) {
		t.Fatalf("forms service must not retain platform config: auth=%+v services=%+v", forms.Auth, forms.Services)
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
	}{{"emergency", 8922}, {"firstaid", 8923}, {"aesthetic", 8924}, {"forms", 8900}} {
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

// writeIsolationConfig 写入一份填满平台专属项与业务保留项的临时配置，
// 并把相关环境变量固定为已知值，避免外部环境干扰隔离断言。
func writeIsolationConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	contents := `mysql:
  dsn: user:password@tcp(127.0.0.1:3306)/emis_auth?parseTime=true
auth:
  dev_password: dev-pass
  dev_captcha: "9999"
  issuer: test-issuer
  audience: test-audience
  signing_key_id: test-kid
  introspection_url: https://platform:8941/oauth2/introspect
  introspection_service_token: svc-token
  mtls_ca_file: /certs/ca.crt
  mtls_cert_file: /certs/client.crt
  mtls_key_file: /certs/client.key
  mtls_server_name: emis-platform.internal
  mtls_listen: 0.0.0.0:8941
files:
  storage_dir: platform-files
  max_upload_bytes: 4096
  upload_ttl_minutes: 30
integrations:
  mpi:
    enabled: true
    base_url: http://mpi.internal
    token: mpi-token
  his:
    enabled: true
    base_url: http://his.internal
  print:
    enabled: true
    chrome_path: /usr/bin/chromium
services:
  emergency_url: http://127.0.0.1:8922
  first_aid_url: http://127.0.0.1:8923
  aesthetic_url: http://127.0.0.1:8924
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	// 合法 Ed25519 seed（32 字节全零的 base64），platform 路径校验须通过。
	t.Setenv("EMIS_AUTH_SIGNING_PRIVATE_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	for _, key := range []string{
		"EMIS_AUTH_PORT", "EMIS_AUTH_INTROSPECTION_URL", "EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN",
		"EMIS_AUTH_MTLS_CA_FILE", "EMIS_AUTH_MTLS_CERT_FILE", "EMIS_AUTH_MTLS_KEY_FILE",
		"EMIS_AUTH_MTLS_SERVER_NAME", "EMIS_AUTH_MTLS_LISTEN",
		"EMIS_FILES_STORAGE_DIR", "EMIS_FILES_MAX_UPLOAD_BYTES",
		"EMIS_EMERGENCY_URL", "EMIS_FIRSTAID_URL", "EMIS_AESTHETIC_URL", "EMIS_FORMS_URL",
		"EMIS_EMERGENCY_PORT", "EMIS_FIRSTAID_PORT", "EMIS_AESTHETIC_PORT", "EMIS_PLATFORM_PORT", "EMIS_FORMS_PORT",
		"EMIS_EMERGENCY_MYSQL_DSN", "EMIS_FIRSTAID_MYSQL_DSN", "EMIS_AESTHETIC_MYSQL_DSN", "EMIS_FORMS_MYSQL_DSN",
		"EMIS_EMERGENCY_MYSQL_DATABASE", "EMIS_FIRSTAID_MYSQL_DATABASE", "EMIS_AESTHETIC_MYSQL_DATABASE", "EMIS_FORMS_MYSQL_DATABASE",
		"EMIS_EMERGENCY_MIGRATION_DIR", "EMIS_FIRSTAID_MIGRATION_DIR", "EMIS_AESTHETIC_MIGRATION_DIR", "EMIS_FORMS_MIGRATION_DIR",
	} {
		t.Setenv(key, "")
	}
	return path
}

// TestLoadForServiceIsolatesBusinessConfig 验证业务服务不保留平台专属配置项，
// 且 introspection/mTLS 客户端等业务必需项不受影响（微服务拆分 2d）。
func TestLoadForServiceIsolatesBusinessConfig(t *testing.T) {
	writeIsolationConfig(t)

	for _, service := range []struct {
		name string
		port int
	}{{"emergency", 8922}, {"firstaid", 8923}, {"aesthetic", 8924}, {"forms", 8900}} {
		cfg, err := LoadForService(service.name, service.port)
		if err != nil {
			t.Fatalf("%s: %v", service.name, err)
		}
		if cfg.Auth.SigningPrivateKey != "" || cfg.Auth.DevPassword != "" ||
			cfg.Auth.DevCaptcha != "" || cfg.Auth.MTLSListen != "" {
			t.Errorf("%s: platform auth items not cleared: %+v", service.name, cfg.Auth)
		}
		if cfg.Files != (FileConfig{}) {
			t.Errorf("%s: files config not cleared: %+v", service.name, cfg.Files)
		}
		if cfg.Services != (ServicesConfig{}) {
			t.Errorf("%s: services config not cleared: %+v", service.name, cfg.Services)
		}
		if cfg.Auth.IntrospectionURL != "https://platform:8941/oauth2/introspect" ||
			cfg.Auth.IntrospectionServiceToken != "svc-token" ||
			cfg.Auth.MTLSCAFile != "/certs/ca.crt" ||
			cfg.Auth.MTLSCertFile != "/certs/client.crt" ||
			cfg.Auth.MTLSKeyFile != "/certs/client.key" ||
			cfg.Auth.MTLSServerName != "emis-platform.internal" ||
			cfg.Auth.Issuer != "test-issuer" || cfg.Auth.Audience != "test-audience" ||
			cfg.Auth.SigningKeyID != "test-kid" {
			t.Errorf("%s: retained auth items changed: %+v", service.name, cfg.Auth)
		}
		if service.name == "emergency" {
			if cfg.Integrations.MPI.BaseURL != "http://mpi.internal" ||
				cfg.Integrations.HIS.BaseURL != "http://his.internal" ||
				!cfg.Integrations.Print.Enabled {
				t.Errorf("emergency: integrations must be retained: %+v", cfg.Integrations)
			}
		} else if cfg.Integrations != (IntegrationsConfig{}) {
			t.Errorf("%s: integrations not cleared: %+v", service.name, cfg.Integrations)
		}
	}
}

// TestLoadForServicePlatformKeepsPlatformConfig 验证 platform 与未知服务名
// 不清除任何平台专属项（未知服务名保持现状）。
func TestLoadForServicePlatformKeepsPlatformConfig(t *testing.T) {
	writeIsolationConfig(t)

	for _, service := range []string{"platform", "unknown-service"} {
		cfg, err := LoadForService(service, 8921)
		if err != nil {
			t.Fatalf("%s: %v", service, err)
		}
		if cfg.Auth.SigningPrivateKey == "" || cfg.Auth.DevPassword != "dev-pass" ||
			cfg.Auth.DevCaptcha != "9999" || cfg.Auth.MTLSListen != "0.0.0.0:8941" {
			t.Errorf("%s: platform auth items must be retained: %+v", service, cfg.Auth)
		}
		if cfg.Files.MaxUploadBytes != 4096 || cfg.Services.EmergencyURL != "http://127.0.0.1:8922" ||
			cfg.Integrations.MPI.BaseURL != "http://mpi.internal" {
			t.Errorf("%s: platform config must be retained: files=%+v services=%+v integrations=%+v",
				service, cfg.Files, cfg.Services, cfg.Integrations)
		}
	}
}

// TestLoadForServiceBusinessIgnoresInvalidSigningKey 验证业务服务不校验
// 平台签名私钥：残留的无效私钥不阻止业务进程启动，且返回前已被清除；
// platform 仍校验并拒绝无效私钥。
func TestLoadForServiceBusinessIgnoresInvalidSigningKey(t *testing.T) {
	writeIsolationConfig(t)
	t.Setenv("EMIS_AUTH_SIGNING_PRIVATE_KEY", "not-a-valid-key!!")

	for _, service := range []string{"emergency", "firstaid", "aesthetic", "forms"} {
		cfg, err := LoadForService(service, 8922)
		if err != nil {
			t.Fatalf("%s: invalid platform signing key must not block business service: %v", service, err)
		}
		if cfg.Auth.SigningPrivateKey != "" {
			t.Errorf("%s: signing private key not cleared", service)
		}
	}
	if _, err := LoadForService("platform", 8921); err == nil {
		t.Fatal("platform must reject invalid signing private key")
	}
	if _, err := Load(); err == nil {
		t.Fatal("unified Load must reject invalid signing private key")
	}
}

// TestLoadDesktopUpdateConfigAndEnvOverrides 验证桌面端版本发布配置段
// 解析、环境变量覆盖、平台键规范化与清单目录相对路径解析。
func TestLoadDesktopUpdateConfigAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, "config")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "config.yaml")
	content := []byte("mysql:\n  dsn: test\ndesktop_update:\n  enabled: true\n  latest_version: \"0.2.0\"\n  min_supported_version: \"0.1.0\"\n  download_url: https://example.com/generic.tar.gz\n  download_urls:\n    Darwin-ARM64: https://example.com/mac.tar.gz\n    windows-amd64: \"\"\n  release_notes: yaml notes\n  mandatory: false\n  published_at: \"2026-12-21T00:00:00+08:00\"\n  manifest_dir: var/desktop-updates\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EMIS_AUTH_CONFIG", path)
	t.Setenv("EMIS_DESKTOP_UPDATE_LATEST_VERSION", "0.3.0")
	t.Setenv("EMIS_DESKTOP_UPDATE_MANDATORY", "true")
	t.Setenv("EMIS_DESKTOP_UPDATE_DOWNLOAD_URL", "https://example.com/env.tar.gz")
	t.Setenv("EMIS_DESKTOP_UPDATE_RELEASE_NOTES", "env notes")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	update := cfg.DesktopUpdate
	if !update.Enabled || !update.Mandatory || update.LatestVersion != "0.3.0" ||
		update.MinSupportedVersion != "0.1.0" || update.DownloadURL != "https://example.com/env.tar.gz" ||
		update.ReleaseNotes != "env notes" || update.PublishedAt == "" {
		t.Fatalf("unexpected desktop update config: %+v", update)
	}
	if update.DownloadURLs["darwin-arm64"] != "https://example.com/mac.tar.gz" {
		t.Fatalf("platform key not normalized: %+v", update.DownloadURLs)
	}
	if _, exists := update.DownloadURLs["windows-amd64"]; exists {
		t.Fatalf("empty platform url must be dropped: %+v", update.DownloadURLs)
	}
	wantManifestDir := filepath.Join(dir, "var", "desktop-updates")
	if update.ManifestDir != wantManifestDir {
		t.Fatalf("manifest dir=%q want %q", update.ManifestDir, wantManifestDir)
	}

	// 业务服务不保留 desktop_update（platform 专属）。
	business, err := LoadForService("emergency", 8922)
	if err != nil {
		t.Fatal(err)
	}
	if business.DesktopUpdate.Enabled || business.DesktopUpdate.LatestVersion != "" ||
		business.DesktopUpdate.ManifestDir != "" || business.DesktopUpdate.DownloadURLs != nil {
		t.Fatalf("business service must clear desktop_update: %+v", business.DesktopUpdate)
	}
}

// TestLoadDesktopUpdateDefaultsAndInvalidBool 验证未配置时默认关闭、
// 清单目录有默认值，布尔环境变量非法时拒绝启动。
func TestLoadDesktopUpdateDefaultsAndInvalidBool(t *testing.T) {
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

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DesktopUpdate.Enabled || cfg.DesktopUpdate.LatestVersion != "" {
		t.Fatalf("desktop update must default disabled: %+v", cfg.DesktopUpdate)
	}
	if want := filepath.Join(dir, "var", "desktop-updates"); cfg.DesktopUpdate.ManifestDir != want {
		t.Fatalf("default manifest dir=%q want %q", cfg.DesktopUpdate.ManifestDir, want)
	}

	t.Setenv("EMIS_DESKTOP_UPDATE_ENABLED", "yes-please")
	if _, err := Load(); err == nil {
		t.Fatal("invalid EMIS_DESKTOP_UPDATE_ENABLED must be rejected")
	}
}
