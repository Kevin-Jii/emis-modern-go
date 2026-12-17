// Package firstaidstore 是急救域的持久化实现（第 2a 步自
// internal/store 搬出），实现 firstaid.Repository 接口。
package firstaidstore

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

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 与 internal/store 同名 helper 保持一致（域拆分过渡期各包一份）。
func projectDepartmentID(_ context.Context, _ sqlExecutor, projectID, departmentID int64) (int64, error) {
	if projectID <= 0 || departmentID <= 0 {
		return 0, nil
	}
	// Department IDs come from the authenticated platform identity and are stored as external identifiers.
	return departmentID, nil
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

// Open 按急救服务自己的 DSN 打开数据库（参照 aestheticstore.Open）：
// 建库、连接池、探活，auto_migrate 时跑本服务迁移目录。
func Open(cfg config.Config) (*Store, error) {
	if strings.TrimSpace(cfg.MySQL.DSN) == "" {
		return nil, errors.New("firstaid MySQL DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := migration.EnsureDatabase(ctx, cfg.MySQL.DSN); err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", cfg.MySQL.DSN)
	if err != nil {
		return nil, fmt.Errorf("open firstaid database: %w", err)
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
		return nil, fmt.Errorf("connect firstaid database: %w", err)
	}
	cancelPing()
	if cfg.MySQL.AutoMigrate {
		manager, err := migration.New(db, cfg.MySQL.MigrationDir)
		if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("prepare firstaid migrations: %w", err)
		}
		if _, err := manager.Up(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("run firstaid migrations: %w", err)
		}
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// WriteAuditLog 写急救库本地审计表（与 internal/store 同结构）。
func (s *Store) WriteAuditLog(ctx context.Context, user model.User, module, action, method, path, detail, ip string) error {
	encodedDetail, err := json.Marshal(map[string]string{"message": detail})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, module, action, method, path, ip, encodedDetail)
	return err
}
