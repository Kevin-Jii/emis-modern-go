// Package aestheticstore persists the aesthetic bounded context in its own MySQL database.
package aestheticstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/migration"
)

type Store struct {
	db  *sql.DB
	now func() time.Time
}

func Open(cfg config.Config) (*Store, error) {
	if strings.TrimSpace(cfg.MySQL.DSN) == "" {
		return nil, errors.New("aesthetic MySQL DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := migration.EnsureDatabase(ctx, cfg.MySQL.DSN); err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", cfg.MySQL.DSN)
	if err != nil {
		return nil, fmt.Errorf("open aesthetic database: %w", err)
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
		return nil, fmt.Errorf("connect aesthetic database: %w", err)
	}
	cancelPing()
	if cfg.MySQL.AutoMigrate {
		manager, err := migration.New(db, cfg.MySQL.MigrationDir)
		if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("prepare aesthetic migrations: %w", err)
		}
		if _, err := manager.Up(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply aesthetic migrations: %w", err)
		}
	}
	return New(db), nil
}

func New(db *sql.DB) *Store {
	return &Store{db: db, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// PingContext verifies that the aesthetic database is reachable.
func (s *Store) PingContext(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("aesthetic store is not initialized")
	}
	if err := s.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping aesthetic database: %w", err)
	}
	return nil
}

func (s *Store) begin(ctx context.Context, isolation sql.IsolationLevel) (*sql.Tx, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("aesthetic store is not initialized")
	}
	return s.db.BeginTx(ctx, &sql.TxOptions{Isolation: isolation})
}

func (s *Store) writeChange(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, aggregate string, aggregateID int64, action string, before, after any) error {
	beforeJSON, err := json.Marshal(before)
	if err != nil {
		return err
	}
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return err
	}
	createdAt := s.now()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_logs(project_id, aggregate_type, aggregate_id, action, actor_user_id, actor_name, before_json, after_json, occurred_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, actor.ProjectID, aggregate, strconv.FormatInt(aggregateID, 10), action, actor.UserID, actor.Name, beforeJSON, afterJSON, createdAt); err != nil {
		return fmt.Errorf("write aesthetic audit: %w", err)
	}
	payload, err := json.Marshal(map[string]any{
		"projectId": actor.ProjectID, "actorUserId": actor.UserID, "action": action,
		"before": before, "after": after, "occurredAt": createdAt,
	})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO outbox_events(event_id, aggregate_type, aggregate_id, event_type, project_id, payload, occurred_at, available_at)
		VALUES(?,?,?,?,?,?,?,?)`, newEventID(), aggregate, strconv.FormatInt(aggregateID, 10), aggregate+"."+action, actor.ProjectID, payload, createdAt, createdAt); err != nil {
		return fmt.Errorf("write aesthetic outbox event: %w", err)
	}
	return nil
}

func newEventID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		stamp := sha256.Sum256([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)))
		copy(value[:], stamp[:16])
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

func requestHash(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(payload)
	return hex.EncodeToString(hash[:]), nil
}

func isDuplicate(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func placeholders(count int) string {
	if count <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func rowsAffectedOne(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return aesthetic.ErrVersionConflict
	}
	return nil
}

func validateActor(actor aesthetic.Actor) error {
	if actor.ProjectID <= 0 || actor.UserID <= 0 {
		return aesthetic.ErrInvalidInput
	}
	return nil
}

func normalizeStatus(value, fallback string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return fallback
	}
	return value
}
