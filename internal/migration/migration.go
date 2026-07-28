package migration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"
	"text/template"

	"github.com/pressly/goose/v3"
)

const (
	gooseTableName             = "goose_db_version"
	legacyTableName            = "schema_migrations"
	lockTimeout                = 120
	historicalVersionCutoff    = 77
	historicalManifestChecksum = "7bce95ddc4146b5d12d49e6ddefc4db385071d6e44716bb843285aa754279bd8"
)

var (
	versionPattern = regexp.MustCompile(`^([0-9]+)_.+\.sql$`)
	upPattern      = regexp.MustCompile(`(?m)^\s*--\s*\+goose\s+Up\s*$`)
	downPattern    = regexp.MustCompile(`(?m)^\s*--\s*\+goose\s+Down\s*$`)
	namePattern    = regexp.MustCompile(`[^a-z0-9]+`)
)

type source struct {
	name        string
	virtualName string
	version     int64
	checksum    string
	forwardOnly bool
}

type legacyRecord struct {
	name      string
	checksum  string
	appliedAt string
}

// Manager owns all schema migration operations for the service and CLI.
type Manager struct {
	db        *sql.DB
	provider  *goose.Provider
	sources   map[int64]source
	byName    map[string]source
	byVirtual map[string]source
	locker    mysqlSessionLocker
}

// New builds a Goose provider while preserving the immutable historical SQL files.
func New(db *sql.DB, dir string) (*Manager, error) {
	if db == nil {
		return nil, errors.New("migration database is required")
	}
	migrationFS, sources, byName, byVirtual, err := buildMigrationFS(dir)
	if err != nil {
		return nil, err
	}
	locker := mysqlSessionLocker{timeoutSeconds: lockTimeout}
	provider, err := goose.NewProvider(
		goose.DialectMySQL,
		db,
		migrationFS,
		goose.WithTableName(gooseTableName),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSessionLocker(locker),
	)
	if err != nil {
		return nil, fmt.Errorf("create goose provider: %w", err)
	}
	return &Manager{
		db:        db,
		provider:  provider,
		sources:   sources,
		byName:    byName,
		byVirtual: byVirtual,
		locker:    locker,
	}, nil
}

func (m *Manager) Up(ctx context.Context) ([]*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	results, err := m.provider.Up(ctx)
	m.displayResults(results)
	m.displayError(err)
	return results, err
}

func (m *Manager) UpByOne(ctx context.Context) (*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	result, err := m.provider.UpByOne(ctx)
	m.displayResult(result)
	m.displayError(err)
	return result, err
}

func (m *Manager) UpTo(ctx context.Context, version int64) ([]*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	results, err := m.provider.UpTo(ctx, version)
	m.displayResults(results)
	m.displayError(err)
	return results, err
}

func (m *Manager) Down(ctx context.Context) (*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	current, err := m.provider.GetDBVersion(ctx)
	if err != nil {
		return nil, err
	}
	if err := m.ensureReversible(current); err != nil {
		return nil, err
	}
	result, err := m.provider.Down(ctx)
	m.displayResult(result)
	m.displayError(err)
	return result, err
}

func (m *Manager) DownTo(ctx context.Context, version int64) ([]*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	statuses, err := m.provider.Status(ctx)
	if err != nil {
		return nil, err
	}
	for _, status := range statuses {
		if status.State == goose.StateApplied && status.Source.Version > version {
			if err := m.ensureReversible(status.Source.Version); err != nil {
				return nil, err
			}
		}
	}
	results, err := m.provider.DownTo(ctx, version)
	m.displayResults(results)
	m.displayError(err)
	return results, err
}

func (m *Manager) Redo(ctx context.Context) ([]*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	current, err := m.provider.GetDBVersion(ctx)
	if err != nil {
		return nil, err
	}
	if err := m.ensureReversible(current); err != nil {
		return nil, err
	}
	down, err := m.provider.Down(ctx)
	if err != nil {
		return nil, err
	}
	up, err := m.provider.ApplyVersion(ctx, current, true)
	if err != nil {
		m.displayResult(down)
		return []*goose.MigrationResult{down}, err
	}
	m.displayResult(down)
	m.displayResult(up)
	return []*goose.MigrationResult{down, up}, nil
}

func (m *Manager) Status(ctx context.Context) ([]*goose.MigrationStatus, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	statuses, err := m.provider.Status(ctx)
	for _, status := range statuses {
		m.displaySource(status.Source)
	}
	return statuses, err
}

func (m *Manager) displayResults(results []*goose.MigrationResult) {
	for _, result := range results {
		m.displayResult(result)
	}
}

func (m *Manager) displayResult(result *goose.MigrationResult) {
	if result != nil {
		m.displaySource(result.Source)
	}
}

func (m *Manager) displayError(err error) {
	var partial *goose.PartialError
	if errors.As(err, &partial) {
		m.displayResults(partial.Applied)
		m.displayResult(partial.Failed)
	}
}

func (m *Manager) displaySource(display *goose.Source) {
	if display == nil {
		return
	}
	if entry, ok := m.byVirtual[display.Path]; ok {
		display.Path = entry.name
	}
}

func (m *Manager) Versions(ctx context.Context) (current, target int64, err error) {
	if err := m.prepare(ctx); err != nil {
		return 0, 0, err
	}
	return m.provider.GetVersions(ctx)
}

func (m *Manager) ensureReversible(version int64) error {
	entry, ok := m.sources[version]
	if !ok {
		return fmt.Errorf("migration version %d does not exist", version)
	}
	if entry.forwardOnly {
		return fmt.Errorf("migration %s is forward-only and cannot be rolled back", entry.name)
	}
	return nil
}

func (m *Manager) prepare(ctx context.Context) (retErr error) {
	if _, err := m.provider.GetDBVersion(ctx); err != nil {
		return fmt.Errorf("initialize goose version table: %w", err)
	}
	conn, err := m.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() {
		retErr = errors.Join(retErr, conn.Close())
	}()
	if err := m.locker.SessionLock(ctx, conn); err != nil {
		return err
	}
	defer func() {
		retErr = errors.Join(retErr, m.locker.SessionUnlock(context.WithoutCancel(ctx), conn))
	}()
	return m.bootstrapLegacyLedger(ctx, conn)
}

func (m *Manager) bootstrapLegacyLedger(ctx context.Context, conn *sql.Conn) error {
	exists, err := tableExists(ctx, conn, legacyTableName)
	if err != nil {
		return fmt.Errorf("check legacy migration ledger: %w", err)
	}
	if !exists {
		return nil
	}
	records, err := readLegacyRecords(ctx, conn)
	if err != nil {
		return err
	}
	versions, err := validateLegacyRecords(records, m.byName)
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		return nil
	}
	applied, err := readAppliedVersions(ctx, conn)
	if err != nil {
		return err
	}
	if len(applied) > 0 {
		for _, version := range versions {
			if !applied[version] {
				return fmt.Errorf("goose migration ledger is partially initialized: legacy version %d is missing", version)
			}
		}
		return nil
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for index, version := range versions {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO goose_db_version(version_id, is_applied, tstamp) VALUES(?, 1, ?)`,
			version, records[index].appliedAt,
		); err != nil {
			return fmt.Errorf("bootstrap goose version %d: %w", version, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit goose migration ledger bootstrap: %w", err)
	}
	return nil
}

func readAppliedVersions(ctx context.Context, conn *sql.Conn) (map[int64]bool, error) {
	rows, err := conn.QueryContext(ctx, `SELECT version_id FROM goose_db_version WHERE version_id > 0 AND is_applied=1`)
	if err != nil {
		return nil, fmt.Errorf("read goose migration ledger: %w", err)
	}
	defer rows.Close()
	versions := make(map[int64]bool)
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		versions[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return versions, nil
}

func buildMigrationFS(path string) (fs.FS, map[int64]source, map[string]source, map[string]source, error) {
	return buildMigrationFSWithManifest(path, true)
}

func buildMigrationFSWithManifest(path string, enforceManifest bool) (fs.FS, map[int64]source, map[string]source, map[string]source, error) {
	paths, err := migrationPaths(path)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if enforceManifest {
		if err := validateHistoricalManifest(paths); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	migrationFS := fstest.MapFS{}
	sources := make(map[int64]source, len(paths))
	byName := make(map[string]source, len(paths))
	byVirtual := make(map[string]source, len(paths))
	var previousVersion int64
	for _, migrationPath := range paths {
		content, err := os.ReadFile(migrationPath)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		info, err := os.Stat(migrationPath)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		name := filepath.Base(migrationPath)
		fileVersion, err := migrationVersion(name)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		version := max(fileVersion, previousVersion+1)
		previousVersion = version
		virtualName := fmt.Sprintf("%05d_%s", version, name)
		if existing, ok := sources[version]; ok {
			return nil, nil, nil, nil, fmt.Errorf("internal migration version %d is duplicated by %s and %s", version, existing.name, name)
		}
		checksum := fmt.Sprintf("%x", sha256.Sum256(content))
		forwardOnly := !downPattern.Match(content)
		adapted := adaptMigration(content, !upPattern.Match(content), forwardOnly)
		migrationFS[virtualName] = &fstest.MapFile{
			Data:    adapted,
			Mode:    info.Mode(),
			ModTime: info.ModTime(),
		}
		entry := source{name: name, virtualName: virtualName, version: version, checksum: checksum, forwardOnly: forwardOnly}
		sources[version] = entry
		byName[name] = entry
		byVirtual[virtualName] = entry
	}
	return migrationFS, sources, byName, byVirtual, nil
}

func validateHistoricalManifest(paths []string) error {
	var manifest strings.Builder
	var historicalCount int
	for _, path := range paths {
		name := filepath.Base(path)
		version, err := migrationVersion(name)
		if err != nil {
			return err
		}
		if version > historicalVersionCutoff {
			continue
		}
		historicalCount++
		manifest.WriteString(name)
		manifest.WriteByte('\n')
	}
	if historicalCount == 0 {
		return nil
	}
	checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(manifest.String())))
	if checksum != historicalManifestChecksum {
		return fmt.Errorf(
			"historical migration manifest changed for versions 001-%03d; restore the original files and create a new migration above %03d",
			historicalVersionCutoff, historicalVersionCutoff,
		)
	}
	return nil
}

func adaptMigration(content []byte, legacy, forwardOnly bool) []byte {
	var builder strings.Builder
	if legacy {
		builder.WriteString("-- +goose NO TRANSACTION\n-- +goose Up\n")
	}
	builder.Write(content)
	if len(content) > 0 && content[len(content)-1] != '\n' {
		builder.WriteByte('\n')
	}
	if forwardOnly {
		builder.WriteString("\n-- +goose Down\n")
		builder.WriteString("SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='forward-only migration cannot be rolled back';\n")
	}
	return []byte(builder.String())
}

func migrationPaths(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		paths = append(paths, filepath.Join(path, entry.Name()))
	}
	sortMigrationPaths(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no SQL migrations found in %s", path)
	}
	return paths, nil
}

func sortMigrationPaths(paths []string) {
	sort.Slice(paths, func(i, j int) bool {
		leftName := filepath.Base(paths[i])
		rightName := filepath.Base(paths[j])
		leftVersion, leftErr := migrationVersion(leftName)
		rightVersion, rightErr := migrationVersion(rightName)
		if leftErr != nil || rightErr != nil || leftVersion == rightVersion {
			return leftName < rightName
		}
		return leftVersion < rightVersion
	})
}

func migrationVersion(name string) (int64, error) {
	matches := versionPattern.FindStringSubmatch(name)
	if len(matches) != 2 {
		return 0, fmt.Errorf("invalid migration filename %q: expected VERSION_name.sql", name)
	}
	version, err := strconv.ParseInt(matches[1], 10, 64)
	if err != nil || version < 1 {
		return 0, fmt.Errorf("invalid migration version in %q", name)
	}
	return version, nil
}

func tableExists(ctx context.Context, conn *sql.Conn, table string) (bool, error) {
	var exists bool
	err := conn.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.tables
			WHERE table_schema=DATABASE() AND table_name=?
		)`, table).Scan(&exists)
	return exists, err
}

func readLegacyRecords(ctx context.Context, conn *sql.Conn) ([]legacyRecord, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT migration_name, checksum, DATE_FORMAT(applied_at, '%Y-%m-%d %H:%i:%s')
		FROM schema_migrations
		ORDER BY migration_name`)
	if err != nil {
		return nil, fmt.Errorf("read legacy migration ledger: %w", err)
	}
	defer rows.Close()
	var records []legacyRecord
	for rows.Next() {
		var record legacyRecord
		if err := rows.Scan(&record.name, &record.checksum, &record.appliedAt); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func validateLegacyRecords(records []legacyRecord, sources map[string]source) ([]int64, error) {
	type appliedMigration struct {
		version int64
		record  legacyRecord
	}
	applied := make([]appliedMigration, 0, len(records))
	seen := make(map[int64]string, len(records))
	for _, record := range records {
		entry, err := resolveLegacySource(record, sources)
		if err != nil {
			return nil, err
		}
		if previous, ok := seen[entry.version]; ok {
			return nil, fmt.Errorf("legacy migration version %d is duplicated by %s and %s", entry.version, previous, record.name)
		}
		seen[entry.version] = record.name
		applied = append(applied, appliedMigration{version: entry.version, record: record})
	}
	sort.Slice(applied, func(i, j int) bool { return applied[i].version < applied[j].version })
	versions := make([]int64, len(applied))
	for index := range applied {
		versions[index] = applied[index].version
		records[index] = applied[index].record
	}
	return versions, nil
}

func resolveLegacySource(record legacyRecord, sources map[string]source) (source, error) {
	if entry, ok := sources[record.name]; ok {
		if !strings.EqualFold(record.checksum, entry.checksum) {
			return source{}, fmt.Errorf(
				"migration %s checksum changed after it was applied (applied=%s current=%s)",
				record.name, record.checksum, entry.checksum,
			)
		}
		return entry, nil
	}
	var matches []source
	for _, entry := range sources {
		if strings.EqualFold(record.checksum, entry.checksum) {
			matches = append(matches, entry)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return source{}, fmt.Errorf("legacy migration %s matches multiple current SQL files by checksum", record.name)
	}
	return source{}, fmt.Errorf("legacy migration %s is recorded but no current SQL file has its checksum", record.name)
}

type mysqlSessionLocker struct {
	timeoutSeconds int
}

func (l mysqlSessionLocker) SessionLock(ctx context.Context, conn *sql.Conn) error {
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(LEFT(CONCAT('emis_unified_goose:', DATABASE()), 64), ?)`, l.timeoutSeconds).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		return errors.New("timed out waiting for migration lock")
	}
	return nil
}

func (l mysqlSessionLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	var released sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT RELEASE_LOCK(LEFT(CONCAT('emis_unified_goose:', DATABASE()), 64))`).Scan(&released); err != nil {
		return fmt.Errorf("release migration lock: %w", err)
	}
	if !released.Valid || released.Int64 != 1 {
		return errors.New("migration lock was not held by this session")
	}
	return nil
}

var migrationTemplate = template.Must(template.New("migration.sql").Parse(`-- +goose Up
-- Write the forward migration here.

-- +goose Down
-- Write the rollback here.
`))

// Create writes the next sequential Goose SQL migration into dir.
func Create(dir, name string) error {
	return create(dir, name, true)
}

func create(dir, name string, enforceManifest bool) error {
	normalizedName := strings.Trim(namePattern.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "_"), "_")
	if normalizedName == "" {
		return errors.New("migration name is required")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("migration path %s is not a directory", dir)
	}
	_, sources, _, _, err := buildMigrationFSWithManifest(dir, enforceManifest)
	if err != nil {
		return err
	}
	var latest int64
	for version := range sources {
		latest = max(latest, version)
	}
	path := filepath.Join(dir, fmt.Sprintf("%03d_%s.sql", latest+1, normalizedName))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create migration file: %w", err)
	}
	if err := migrationTemplate.Execute(file, nil); err != nil {
		_ = file.Close()
		return fmt.Errorf("write migration file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close migration file: %w", err)
	}
	fmt.Printf("Created new file: %s\n", path)
	return nil
}

// Validate parses the adapted migration set with the installed Goose CLI.
func Validate(ctx context.Context, dir string) error {
	goosePath, err := exec.LookPath("goose")
	if err != nil {
		return errors.New("goose CLI is required: go install github.com/pressly/goose/v3/cmd/goose@v3.27.3")
	}
	migrationFS, _, _, _, err := buildMigrationFS(dir)
	if err != nil {
		return err
	}
	tempDir, err := os.MkdirTemp("", "emis-goose-validate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir) //nolint:errcheck
	entries, err := fs.ReadDir(migrationFS, ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		content, err := fs.ReadFile(migrationFS, entry.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tempDir, entry.Name()), content, 0o600); err != nil {
			return err
		}
	}
	output, err := exec.CommandContext(ctx, goosePath, "-dir", tempDir, "validate").CombinedOutput()
	if err != nil {
		return fmt.Errorf("goose validate: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
