package config

import "testing"

func TestLoadExampleConfig(t *testing.T) {
	t.Setenv("EMIS_AUTH_CONFIG", "../../config/config.yaml")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port <= 0 || cfg.MySQL.DSN == "" || !cfg.MySQL.AutoMigrate || cfg.MySQL.SchemaFile == "" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
