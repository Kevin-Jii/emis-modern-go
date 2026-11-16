// 文件名称：ensure_database.go
// 功能说明：在连接业务库前按 DSN 自动创建缺失的 MySQL 数据库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-11-16 20:50:00 +0800
package migration

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-sql-driver/mysql"
)

var databaseNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// EnsureDatabase creates the database named in dsn when it does not already exist.
// The MySQL user must have CREATE privilege. An empty database name is ignored.
func EnsureDatabase(ctx context.Context, dsn string) error {
	adminDSN, name, err := adminDSNAndDatabase(dsn)
	if err != nil {
		return err
	}
	if name == "" {
		return nil
	}
	statement, err := createDatabaseSQL(name)
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", adminDSN)
	if err != nil {
		return fmt.Errorf("open MySQL server to create database %s: %w", name, err)
	}
	defer func() { _ = db.Close() }()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect MySQL server to create database %s: %w", name, err)
	}
	if _, err := db.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("create database %s: %w", name, err)
	}
	return nil
}

func adminDSNAndDatabase(dsn string) (string, string, error) {
	cfg, err := mysql.ParseDSN(strings.TrimSpace(dsn))
	if err != nil {
		return "", "", fmt.Errorf("parse MySQL DSN: %w", err)
	}
	name := strings.TrimSpace(cfg.DBName)
	cfg.DBName = ""
	return cfg.FormatDSN(), name, nil
}

func createDatabaseSQL(name string) (string, error) {
	if !databaseNamePattern.MatchString(name) {
		return "", fmt.Errorf("unsafe database name %q", name)
	}
	return fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", name), nil
}
