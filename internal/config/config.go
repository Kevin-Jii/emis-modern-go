// Package config（配置）提供的能力包括：应用配置加载、默认值处理与合法性校验能力。
//
// 文件名称：config.go
// 功能说明：实现配置相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package config

import (
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server       ServerConfig       `yaml:"server"`
	MySQL        MySQLConfig        `yaml:"mysql"`
	Auth         AuthConfig         `yaml:"auth"`
	CORS         CORSConfig         `yaml:"cors"`
	Logging      LoggingConfig      `yaml:"logging"`
	Integrations IntegrationsConfig `yaml:"integrations"`
}

type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type MySQLConfig struct {
	DSN          string `yaml:"dsn"`
	MigrationDir string `yaml:"migration_dir"`
	// SchemaFile 表示数据库结构文件，具体取值受所属结构的业务规则约束。
	SchemaFile      string `yaml:"schema_file"`
	AutoMigrate     bool   `yaml:"auto_migrate"`
	MaxOpenConns    int    `yaml:"max_open_conns"`
	MaxIdleConns    int    `yaml:"max_idle_conns"`
	ConnMaxLifetime int    `yaml:"conn_max_lifetime_minutes"`
}

type AuthConfig struct {
	TokenTTLHours int    `yaml:"token_ttl_hours"`
	DevPassword   string `yaml:"dev_password"`
	DevCaptcha    string `yaml:"dev_captcha"`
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

// Load 读取 YAML 配置，应用环境变量覆盖、默认值和合法性校验，并返回最终运行配置。
func Load() (Config, error) {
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
	applyIntegrationDefaults(&cfg.Integrations)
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
	cfg.MySQL.SchemaFile = cfg.MySQL.MigrationDir
	return cfg, nil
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
