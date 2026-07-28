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
	Integrations IntegrationsConfig `yaml:"integrations"`
}

type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type MySQLConfig struct {
	DSN          string `yaml:"dsn"`
	MigrationDir string `yaml:"migration_dir"`
	// SchemaFile is retained as a compatibility alias for existing deployments.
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

// IntegrationsConfig groups external clinical system connection settings.
// Empty or disabled entries never fall back to synthetic medical data.
type IntegrationsConfig struct {
	MPI   ExternalSystemConfig `yaml:"mpi"`
	HIS   ExternalSystemConfig `yaml:"his"`
	LIS   ExternalSystemConfig `yaml:"lis"`
	PACS  ExternalSystemConfig `yaml:"pacs"`
	CA    ExternalSystemConfig `yaml:"ca"`
	Print ExternalSystemConfig `yaml:"print"`
}

// ExternalSystemConfig describes one upstream endpoint and its resilience
// policy. Token values are read from deployment configuration, never logged.
type ExternalSystemConfig struct {
	Enabled        bool   `yaml:"enabled"`
	BaseURL        string `yaml:"base_url"`
	Token          string `yaml:"token"`
	ChromePath     string `yaml:"chrome_path"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	RetryMax       int    `yaml:"retry_max"`
}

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

func (c Config) Address() string {
	return c.Server.Host + ":" + strconv.Itoa(c.Server.Port)
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
