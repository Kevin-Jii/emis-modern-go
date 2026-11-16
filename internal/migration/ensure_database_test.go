package migration

import "testing"

func TestCreateDatabaseSQLAcceptsSafeNames(t *testing.T) {
	got, err := createDatabaseSQL("emis_emergency")
	if err != nil {
		t.Fatal(err)
	}
	want := "CREATE DATABASE IF NOT EXISTS `emis_emergency` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCreateDatabaseSQLRejectsUnsafeNames(t *testing.T) {
	for _, name := range []string{"", "emis-emergency", "emis emergency", "emis`auth", "emis;drop"} {
		if _, err := createDatabaseSQL(name); err == nil {
			t.Fatalf("expected rejection for %q", name)
		}
	}
}

func TestAdminDSNAndDatabaseClearsDatabaseName(t *testing.T) {
	admin, name, err := adminDSNAndDatabase("user:pass@tcp(127.0.0.1:3306)/emis_emergency?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	if name != "emis_emergency" {
		t.Fatalf("database name = %q", name)
	}
	if admin == "" || name == "" {
		t.Fatal("expected admin DSN and database name")
	}
	cfg, err := parseAdmin(admin)
	if err != nil {
		t.Fatal(err)
	}
	if cfg != "" {
		t.Fatalf("admin DSN should have empty database name, got %q", cfg)
	}
}

func parseAdmin(dsn string) (string, error) {
	admin, name, err := adminDSNAndDatabase(dsn)
	if err != nil {
		return "", err
	}
	if admin == "" && name == "" {
		return "", nil
	}
	_, name, err = adminDSNAndDatabase(admin)
	return name, err
}
