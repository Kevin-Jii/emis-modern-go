package formsstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/migration"
	"emis-unified-go/internal/model"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// Open 按 forms DSN（cfg.MySQL.FormsDSN，默认库 emis_forms）打开
// 数据库：建库、连接池、探活，auto_migrate 时跑 migrations/forms。
func Open(cfg config.Config) (*Store, error) {
	if strings.TrimSpace(cfg.MySQL.FormsDSN) == "" {
		return nil, errors.New("forms MySQL DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := migration.EnsureDatabase(ctx, cfg.MySQL.FormsDSN); err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", cfg.MySQL.FormsDSN)
	if err != nil {
		return nil, fmt.Errorf("open forms database: %w", err)
	}
	db.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)
	if cfg.MySQL.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.MySQL.ConnMaxLifetime) * time.Minute)
	}
	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		cancelPing()
		_ = db.Close()
		return nil, fmt.Errorf("connect forms database: %w", err)
	}
	cancelPing()
	if cfg.MySQL.AutoMigrate {
		manager, err := migration.New(db, cfg.MySQL.FormsMigrationDir)
		if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("prepare forms migrations: %w", err)
		}
		if _, err := manager.Up(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("run forms migrations: %w", err)
		}
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// WriteAuditLog 写动态表单库本地审计表（与 internal/store 同结构，
// 表由 migrations/forms 基线/002 迁移创建）。
func (s *Store) WriteAuditLog(ctx context.Context, user model.User, module, action, method, path, detail, ip string) error {
	encodedDetail, err := json.Marshal(map[string]string{"message": detail})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, module, action, method, path, ip, encodedDetail)
	return err
}
