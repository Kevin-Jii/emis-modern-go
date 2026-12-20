// Package config（配置）提供的能力包括：应用配置加载、默认值处理与合法性校验能力。
//
// 文件名称：config.go
// 功能说明：实现配置相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gopkg.in/yaml.v3"

	"emis-unified-go/internal/platformauth"
)

type Config struct {
	Server        ServerConfig        `yaml:"server"`
	MySQL         MySQLConfig         `yaml:"mysql"`
	Auth          AuthConfig          `yaml:"auth"`
	Files         FileConfig          `yaml:"files"`
	CORS          CORSConfig          `yaml:"cors"`
	Logging       LoggingConfig       `yaml:"logging"`
	Integrations  IntegrationsConfig  `yaml:"integrations"`
	Services      ServicesConfig      `yaml:"services"`
	DesktopUpdate DesktopUpdateConfig `yaml:"desktop_update"`
}

// DesktopUpdateConfig 是桌面端（emis-desktop）版本发布配置，纯配置驱动、
// 无 DB 迁移：platform 公开接口 GET /api/v1/desktop/version 读此段判断
// 是否有更新，GET /api/v1/desktop/updates/{file} 从 ManifestDir 托管
// MyGo updater 清单与归档。Enabled=false 或 LatestVersion 为空即无更新。
// 发布新版：改 LatestVersion/DownloadURL（或把 mygo build 生成的清单与
// 归档放进 ManifestDir）后重启 platform 生效；常用项可用环境变量覆盖
// （EMIS_DESKTOP_UPDATE_*，见 applyDesktopUpdateEnvOverrides）。
// 业务服务装配时被 isolateBusinessConfig 清除（platform 专属）。
type DesktopUpdateConfig struct {
	Enabled             bool   `yaml:"enabled"`
	LatestVersion       string `yaml:"latest_version"`
	MinSupportedVersion string `yaml:"min_supported_version"`
	// DownloadURL 为通用下载地址；DownloadURLs 按平台
	// （darwin-arm64/windows-amd64/linux-amd64 等 GOOS-GOARCH）覆盖，
	// 请求 platform 命中时优先用对应地址，否则回退 DownloadURL。
	DownloadURL  string            `yaml:"download_url"`
	DownloadURLs map[string]string `yaml:"download_urls"`
	ReleaseNotes string            `yaml:"release_notes"`
	// Mandatory 为 true 时，有新版即强制更新（forceUpdate）。
	Mandatory   bool   `yaml:"mandatory"`
	PublishedAt string `yaml:"published_at"`
	// ManifestDir 托管 MyGo updater 清单文件（update-<platform>.json、
	// *.tar.gz、*.delta、SHA256SUMS、install.sh）。相对路径按项目根
	// 解析（与 files.storage_dir 一致），默认 var/desktop-updates。
	ManifestDir string `yaml:"manifest_dir"`
}

type FileConfig struct {
	StorageDir       string `yaml:"storage_dir"`
	MaxUploadBytes   int64  `yaml:"max_upload_bytes"`
	UploadTTLMinutes int    `yaml:"upload_ttl_minutes"`
}

type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type MySQLConfig struct {
	DSN              string            `yaml:"dsn"`
	ServiceDatabases map[string]string `yaml:"service_databases"`
	MigrationDir     string            `yaml:"migration_dir"`
	// FormsDSN / FormsMigrationDir 是动态表单独立服务（cmd/forms，
	// 默认端口 8900）独立库 emis_forms 的连接与迁移目录。解析顺序：env
	// EMIS_FORMS_MYSQL_DSN > yaml forms_dsn > service_databases.forms
	// （env EMIS_FORMS_MYSQL_DATABASE 可覆盖库名）> 默认库 emis_forms
	// （以主 DSN 换库名）。除 forms 外的业务服务装配时被
	// isolateBusinessConfig 清除。
	FormsDSN          string `yaml:"forms_dsn"`
	FormsMigrationDir string `yaml:"forms_migration_dir"`
	// SchemaFile 表示数据库结构文件，具体取值受所属结构的业务规则约束。
	SchemaFile      string `yaml:"schema_file"`
	AutoMigrate     bool   `yaml:"auto_migrate"`
	MaxOpenConns    int    `yaml:"max_open_conns"`
	MaxIdleConns    int    `yaml:"max_idle_conns"`
	ConnMaxLifetime int    `yaml:"conn_max_lifetime_minutes"`
}

type AuthConfig struct {
	TokenTTLHours             int    `yaml:"token_ttl_hours"`
	DevPassword               string `yaml:"dev_password"`
	DevCaptcha                string `yaml:"dev_captcha"`
	Issuer                    string `yaml:"issuer"`
	Audience                  string `yaml:"audience"`
	SigningKeyID              string `yaml:"signing_key_id"`
	SigningPrivateKey         string `yaml:"signing_private_key"`
	IntrospectionURL          string `yaml:"introspection_url"`
	IntrospectionServiceToken string `yaml:"introspection_service_token"`
	// 服务间 mTLS（2026-12-17 拍板）：证书齐全时业务服务带客户端
	// 证书调 introspection，platform 在 MTLSListen 上开 mTLS 端口；
	// 过渡期 service token 保留回退。路径可经环境变量按服务覆盖。
	MTLSCAFile     string `yaml:"mtls_ca_file"`
	MTLSCertFile   string `yaml:"mtls_cert_file"`
	MTLSKeyFile    string `yaml:"mtls_key_file"`
	MTLSServerName string `yaml:"mtls_server_name"`
	MTLSListen     string `yaml:"mtls_listen"`
}

type CORSConfig struct {
	AllowedOrigins []string `yaml:"allowed_origins"`
}

type LoggingConfig struct {
	Level            string   `yaml:"level"`
	Encoding         string   `yaml:"encoding"`
	Development      bool     `yaml:"development"`
	OutputPaths      []string `yaml:"output_paths"`
	ErrorOutputPaths []string `yaml:"error_output_paths"`
}

// IntegrationsConfig 定义相关配置使用的数据结构。
type IntegrationsConfig struct {
	MPI   ExternalSystemConfig `yaml:"mpi"`
	HIS   ExternalSystemConfig `yaml:"his"`
	LIS   ExternalSystemConfig `yaml:"lis"`
	PACS  ExternalSystemConfig `yaml:"pacs"`
	CA    ExternalSystemConfig `yaml:"ca"`
	Print ExternalSystemConfig `yaml:"print"`
}

// ExternalSystemConfig 定义外部系统系统配置使用的数据结构。
type ExternalSystemConfig struct {
	Enabled        bool   `yaml:"enabled"`
	BaseURL        string `yaml:"base_url"`
	Token          string `yaml:"token"`
	ChromePath     string `yaml:"chrome_path"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	RetryMax       int    `yaml:"retry_max"`
}

type ServicesConfig struct {
	EmergencyURL string `yaml:"emergency_url"`
	FirstAidURL  string `yaml:"first_aid_url"`
	AestheticURL string `yaml:"aesthetic_url"`
	FormsURL     string `yaml:"forms_url"`
}

// Load 读取 YAML 配置，应用环境变量覆盖、默认值和合法性校验，并返回最终运行配置。
// 统一进程（cmd/server）与迁移工具走此入口，保留签名私钥校验。
func Load() (Config, error) {
	return load(true)
}

// load 是 Load 与 LoadForService 的共同实现。validateSigningKey 为 false 时
// 不校验签名私钥：业务服务不持有平台私钥，其配置里即使残留该项也不应
// 影响业务进程启动（返回前由 isolateBusinessConfig 清除）。
func load(validateSigningKey bool) (Config, error) {
	configPath := envString("EMIS_AUTH_CONFIG", "config/config.yaml")
	path, content, err := readConfig(configPath)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(content, &cfg); err != nil {
		return Config{}, err
	}
	if value := os.Getenv("EMIS_AUTH_PORT"); value != "" {
		if port, err := strconv.Atoi(value); err == nil && port > 0 {
			cfg.Server.Port = port
		}
	}
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Auth.TokenTTLHours == 0 {
		cfg.Auth.TokenTTLHours = 8
	}
	if cfg.Auth.DevCaptcha == "" {
		cfg.Auth.DevCaptcha = "0000"
	}
	if cfg.Auth.Issuer == "" {
		cfg.Auth.Issuer = "emis-platform"
	}
	if cfg.Auth.Audience == "" {
		cfg.Auth.Audience = "emis-services"
	}
	if cfg.Auth.SigningKeyID == "" {
		cfg.Auth.SigningKeyID = "emis-platform-1"
	}
	if cfg.Auth.IntrospectionURL == "" {
		cfg.Auth.IntrospectionURL = "http://127.0.0.1:8921/oauth2/introspect"
	}
	if value := os.Getenv("EMIS_AUTH_SIGNING_PRIVATE_KEY"); value != "" {
		cfg.Auth.SigningPrivateKey = value
	}
	if value := os.Getenv("EMIS_AUTH_INTROSPECTION_URL"); value != "" {
		cfg.Auth.IntrospectionURL = value
	}
	if value := os.Getenv("EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN"); value != "" {
		cfg.Auth.IntrospectionServiceToken = value
	}
	for _, item := range []struct {
		env    string
		target *string
	}{
		{"EMIS_AUTH_MTLS_CA_FILE", &cfg.Auth.MTLSCAFile},
		{"EMIS_AUTH_MTLS_CERT_FILE", &cfg.Auth.MTLSCertFile},
		{"EMIS_AUTH_MTLS_KEY_FILE", &cfg.Auth.MTLSKeyFile},
		{"EMIS_AUTH_MTLS_SERVER_NAME", &cfg.Auth.MTLSServerName},
		{"EMIS_AUTH_MTLS_LISTEN", &cfg.Auth.MTLSListen},
	} {
		if value := os.Getenv(item.env); value != "" {
			*item.target = value
		}
	}
	if cfg.MySQL.MaxOpenConns == 0 {
		cfg.MySQL.MaxOpenConns = 10
	}
	if cfg.MySQL.MaxIdleConns == 0 {
		cfg.MySQL.MaxIdleConns = 5
	}
	if value := os.Getenv("EMIS_LOG_LEVEL"); value != "" {
		cfg.Logging.Level = value
	}
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	if cfg.Logging.Encoding == "" {
		cfg.Logging.Encoding = "json"
	}
	if len(cfg.Logging.OutputPaths) == 0 {
		cfg.Logging.OutputPaths = []string{"stdout"}
	}
	if len(cfg.Logging.ErrorOutputPaths) == 0 {
		cfg.Logging.ErrorOutputPaths = []string{"stderr"}
	}
	if value := os.Getenv("EMIS_FILES_STORAGE_DIR"); value != "" {
		cfg.Files.StorageDir = value
	}
	if value := os.Getenv("EMIS_FILES_MAX_UPLOAD_BYTES"); value != "" {
		parsed, parseErr := strconv.ParseInt(value, 10, 64)
		if parseErr != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("invalid EMIS_FILES_MAX_UPLOAD_BYTES")
		}
		cfg.Files.MaxUploadBytes = parsed
	}
	if cfg.Files.MaxUploadBytes <= 0 {
		cfg.Files.MaxUploadBytes = 25 << 20
	}
	if cfg.Files.UploadTTLMinutes <= 0 {
		cfg.Files.UploadTTLMinutes = 15
	}
	applyIntegrationDefaults(&cfg.Integrations)
	applyServiceDefaults(&cfg.Services)
	if cfg.MySQL.MigrationDir == "" {
		cfg.MySQL.MigrationDir = cfg.MySQL.SchemaFile
	}
	if cfg.MySQL.MigrationDir == "" {
		cfg.MySQL.MigrationDir = "migrations"
	}
	if !filepath.IsAbs(cfg.MySQL.MigrationDir) {
		projectRoot := filepath.Dir(filepath.Dir(path))
		cfg.MySQL.MigrationDir = filepath.Join(projectRoot, cfg.MySQL.MigrationDir)
	}
	if cfg.Files.StorageDir == "" {
		cfg.Files.StorageDir = "var/platform-files"
	}
	if !filepath.IsAbs(cfg.Files.StorageDir) {
		projectRoot := filepath.Dir(filepath.Dir(path))
		cfg.Files.StorageDir = filepath.Join(projectRoot, cfg.Files.StorageDir)
	}
	if err := applyDesktopUpdateConfig(&cfg.DesktopUpdate, path); err != nil {
		return Config{}, err
	}
	cfg.MySQL.SchemaFile = cfg.MySQL.MigrationDir
	resolveFormsDatabase(&cfg, path)
	if validateSigningKey && cfg.Auth.SigningPrivateKey != "" {
		if _, err := platformauth.NewManager(platformauth.Options{
			Issuer: cfg.Auth.Issuer, Audience: cfg.Auth.Audience, KeyID: cfg.Auth.SigningKeyID,
			PrivateKeyMaterial: cfg.Auth.SigningPrivateKey,
		}); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

// resolveFormsDatabase 解析动态表单独立库 emis_forms 的 DSN 与迁移目录。
// 主 DSN 为空或不可解析且未显式配置 forms_dsn 时 FormsDSN 保持为空，
// forms 服务装配时以明确错误退出。
func resolveFormsDatabase(cfg *Config, configPath string) {
	if value := strings.TrimSpace(os.Getenv("EMIS_FORMS_MYSQL_DSN")); value != "" {
		cfg.MySQL.FormsDSN = value
	}
	if strings.TrimSpace(cfg.MySQL.FormsDSN) == "" && strings.TrimSpace(cfg.MySQL.DSN) != "" {
		databaseName := strings.TrimSpace(cfg.MySQL.ServiceDatabases["forms"])
		if value := strings.TrimSpace(os.Getenv("EMIS_FORMS_MYSQL_DATABASE")); value != "" {
			databaseName = value
		}
		if databaseName == "" {
			databaseName = "emis_forms"
		}
		if dsn, err := mysql.ParseDSN(cfg.MySQL.DSN); err == nil {
			dsn.DBName = databaseName
			cfg.MySQL.FormsDSN = dsn.FormatDSN()
		}
	}
	if value := strings.TrimSpace(os.Getenv("EMIS_FORMS_MIGRATION_DIR")); value != "" {
		cfg.MySQL.FormsMigrationDir = value
	}
	if cfg.MySQL.FormsMigrationDir == "" {
		if filepath.Base(cfg.MySQL.MigrationDir) == "forms" {
			cfg.MySQL.FormsMigrationDir = cfg.MySQL.MigrationDir
		} else {
			cfg.MySQL.FormsMigrationDir = filepath.Join(cfg.MySQL.MigrationDir, "forms")
		}
	}
	if !filepath.IsAbs(cfg.MySQL.FormsMigrationDir) {
		projectRoot := filepath.Dir(filepath.Dir(configPath))
		cfg.MySQL.FormsMigrationDir = filepath.Join(projectRoot, cfg.MySQL.FormsMigrationDir)
	}
}

// LoadForService applies a service-specific port and optional database DSN
// while keeping the shared configuration contract.
//
// 配置隔离（微服务拆分 2d）：业务服务（emergency/firstaid/aesthetic/forms）
// 不校验、也不保留平台专属配置项，见 isolateBusinessConfig；platform
// 与未知服务名保持原有行为（校验签名私钥、不清除任何项）。
func LoadForService(serviceName string, defaultPort int) (Config, error) {
	cfg, err := load(!isBusinessService(serviceName))
	if err != nil {
		return Config{}, err
	}
	prefix := "EMIS_" + strings.ToUpper(strings.ReplaceAll(serviceName, "-", "_"))
	cfg.Server.Port = defaultPort
	if value := os.Getenv(prefix + "_PORT"); value != "" {
		port, parseErr := strconv.Atoi(value)
		if parseErr != nil || port <= 0 || port > 65535 {
			return Config{}, fmt.Errorf("invalid %s_PORT", prefix)
		}
		cfg.Server.Port = port
	}
	if value := os.Getenv(prefix + "_MYSQL_DSN"); value != "" {
		cfg.MySQL.DSN = value
	} else {
		databaseName := strings.TrimSpace(cfg.MySQL.ServiceDatabases[serviceName])
		if value := strings.TrimSpace(os.Getenv(prefix + "_MYSQL_DATABASE")); value != "" {
			databaseName = value
		}
		if databaseName != "" {
			dsn, parseErr := mysql.ParseDSN(cfg.MySQL.DSN)
			if parseErr != nil {
				return Config{}, fmt.Errorf("configure %s database: %w", serviceName, parseErr)
			}
			dsn.DBName = databaseName
			cfg.MySQL.DSN = dsn.FormatDSN()
		}
	}
	if err := applyServiceMigrationDir(&cfg, serviceName, prefix); err != nil {
		return Config{}, err
	}
	isolateBusinessConfig(&cfg, serviceName)
	return cfg, nil
}

// isBusinessService 判断是否为业务服务（非 platform、非统一进程）。
func isBusinessService(serviceName string) bool {
	switch serviceName {
	case "emergency", "firstaid", "aesthetic", "forms":
		return true
	default:
		return false
	}
}

// isolateBusinessConfig 清除业务服务不应持有的平台专属配置项：签名私钥、
// 开发口令/验证码、mTLS 服务端监听、平台文件存储、平台代理上游地址、
// 桌面端版本发布（desktop_update）。
// 保留业务服务仍需的 introspection 地址与服务令牌、mTLS 客户端证书三件套
// 与 ServerName、Issuer/Audience/SigningKeyID（本地验签与远程校验要用）。
// Integrations 中 MPI/HIS/Print 为急诊在用，emergency 保留；firstaid 与
// aesthetic 的装配不使用 Integrations，一并清零。
// platform 与未知服务名不清任何项。
func isolateBusinessConfig(cfg *Config, serviceName string) {
	if !isBusinessService(serviceName) {
		return
	}
	cfg.Auth.SigningPrivateKey = ""
	cfg.Auth.DevPassword = ""
	cfg.Auth.DevCaptcha = ""
	cfg.Auth.MTLSListen = ""
	if serviceName != "forms" {
		cfg.MySQL.FormsDSN = ""
		cfg.MySQL.FormsMigrationDir = ""
	}
	cfg.Files = FileConfig{}
	cfg.Services = ServicesConfig{}
	cfg.DesktopUpdate = DesktopUpdateConfig{}
	if serviceName != "emergency" {
		cfg.Integrations = IntegrationsConfig{}
	}
}

func applyServiceMigrationDir(cfg *Config, serviceName, prefix string) error {
	switch serviceName {
	case "emergency", "firstaid", "aesthetic", "forms":
	default:
		return nil
	}
	if value := strings.TrimSpace(os.Getenv(prefix + "_MIGRATION_DIR")); value != "" {
		if !filepath.IsAbs(value) {
			value = filepath.Join(filepath.Dir(cfg.MySQL.MigrationDir), value)
		}
		cfg.MySQL.MigrationDir = value
		cfg.MySQL.SchemaFile = value
		return nil
	}
	if filepath.Base(cfg.MySQL.MigrationDir) == serviceName {
		return nil
	}
	cfg.MySQL.MigrationDir = filepath.Join(cfg.MySQL.MigrationDir, serviceName)
	cfg.MySQL.SchemaFile = cfg.MySQL.MigrationDir
	return nil
}

// applyIntegrationDefaults 应用集成，并保持调用方约定的输入、输出和错误边界。
func applyIntegrationDefaults(integrations *IntegrationsConfig) {
	for _, system := range []*ExternalSystemConfig{
		&integrations.MPI, &integrations.HIS, &integrations.LIS,
		&integrations.PACS, &integrations.CA, &integrations.Print,
	} {
		if system.TimeoutSeconds <= 0 {
			system.TimeoutSeconds = 5
		}
		if system.RetryMax < 0 {
			system.RetryMax = 0
		}
	}
}

func applyServiceDefaults(services *ServicesConfig) {
	if services.EmergencyURL == "" {
		services.EmergencyURL = "http://127.0.0.1:8922"
	}
	if services.FirstAidURL == "" {
		services.FirstAidURL = "http://127.0.0.1:8923"
	}
	if services.AestheticURL == "" {
		services.AestheticURL = "http://127.0.0.1:8924"
	}
	if services.FormsURL == "" {
		services.FormsURL = "http://127.0.0.1:8900"
	}
	if value := os.Getenv("EMIS_EMERGENCY_URL"); value != "" {
		services.EmergencyURL = value
	}
	if value := os.Getenv("EMIS_FIRSTAID_URL"); value != "" {
		services.FirstAidURL = value
	}
	if value := os.Getenv("EMIS_AESTHETIC_URL"); value != "" {
		services.AestheticURL = value
	}
	if value := os.Getenv("EMIS_FORMS_URL"); value != "" {
		services.FormsURL = value
	}
}

// applyDesktopUpdateConfig 应用桌面端版本发布配置的环境变量覆盖、
// 字段规范化（去空白、平台键小写）与清单目录默认值/相对路径解析。
// 布尔环境变量非法时报错拒绝启动，避免拼写错误静默改变发布开关。
func applyDesktopUpdateConfig(update *DesktopUpdateConfig, configPath string) error {
	for _, item := range []struct {
		env    string
		target *bool
	}{
		{"EMIS_DESKTOP_UPDATE_ENABLED", &update.Enabled},
		{"EMIS_DESKTOP_UPDATE_MANDATORY", &update.Mandatory},
	} {
		if value := strings.TrimSpace(os.Getenv(item.env)); value != "" {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("invalid %s", item.env)
			}
			*item.target = parsed
		}
	}
	for _, item := range []struct {
		env    string
		target *string
	}{
		{"EMIS_DESKTOP_UPDATE_LATEST_VERSION", &update.LatestVersion},
		{"EMIS_DESKTOP_UPDATE_DOWNLOAD_URL", &update.DownloadURL},
		{"EMIS_DESKTOP_UPDATE_RELEASE_NOTES", &update.ReleaseNotes},
		{"EMIS_DESKTOP_UPDATE_MANIFEST_DIR", &update.ManifestDir},
	} {
		if value := os.Getenv(item.env); value != "" {
			*item.target = value
		}
	}
	update.LatestVersion = strings.TrimSpace(update.LatestVersion)
	update.MinSupportedVersion = strings.TrimSpace(update.MinSupportedVersion)
	update.DownloadURL = strings.TrimSpace(update.DownloadURL)
	update.ReleaseNotes = strings.TrimSpace(update.ReleaseNotes)
	update.PublishedAt = strings.TrimSpace(update.PublishedAt)
	if len(update.DownloadURLs) > 0 {
		normalized := make(map[string]string, len(update.DownloadURLs))
		for platform, url := range update.DownloadURLs {
			platform = strings.ToLower(strings.TrimSpace(platform))
			url = strings.TrimSpace(url)
			if platform != "" && url != "" {
				normalized[platform] = url
			}
		}
		update.DownloadURLs = normalized
	}
	update.ManifestDir = strings.TrimSpace(update.ManifestDir)
	if update.ManifestDir == "" {
		update.ManifestDir = filepath.Join("var", "desktop-updates")
	}
	if !filepath.IsAbs(update.ManifestDir) {
		projectRoot := filepath.Dir(filepath.Dir(configPath))
		update.ManifestDir = filepath.Join(projectRoot, update.ManifestDir)
	}
	return nil
}

// readConfig 读取配置，并保持调用方约定的输入、输出和错误边界。
func readConfig(configPath string) (string, []byte, error) {
	candidates := []string{configPath}
	if !filepath.IsAbs(configPath) {
		candidates = append(candidates,
			filepath.Join("..", configPath),
			filepath.Join("..", "..", configPath),
		)
	}
	var lastErr error
	for _, candidate := range candidates {
		content, err := os.ReadFile(candidate)
		if err == nil {
			absolute, absErr := filepath.Abs(candidate)
			if absErr != nil {
				return candidate, content, nil
			}
			return absolute, content, nil
		}
		lastErr = err
	}
	return "", nil, lastErr
}

// Address 执行地址，并保持调用方约定的输入、输出和错误边界。
func (c Config) Address() string {
	return c.Server.Host + ":" + strconv.Itoa(c.Server.Port)
}

// envString 优先读取非空环境变量，未配置时返回调用方提供的默认值。
func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
