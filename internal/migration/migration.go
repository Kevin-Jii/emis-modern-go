// Package migration（数据库迁移）提供的能力包括：数据库迁移编排、兼容校验与版本管理能力。
//
// 文件名称：migration.go
// 功能说明：实现数据库迁移相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

	// legacyChecksumAliases 定义旧版兼容校验和使用的固定值或共享状态。
	legacyChecksumAliases = map[string][]string{
		"076_document_template_designer.sql": {
			"bbb7d7b5fade72c1162ea2384e0c4a92b7405d602498691e3f20e2d0cadbf6f8",
		},
	}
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

// Manager 持有 Goose 提供器、原始迁移索引、虚拟文件映射和 MySQL 会话锁，统一管理迁移生命周期。
type Manager struct {
	db        *sql.DB
	provider  *goose.Provider
	sources   map[int64]source
	byName    map[string]source
	byVirtual map[string]source
	locker    mysqlSessionLocker
}

// New 校验迁移目录并构建只读迁移文件系统，再创建启用数据库级会话锁的 Goose 提供器。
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

// Up 完成旧迁移账本对账和历史清单校验后，按版本顺序执行全部待应用迁移。
func (m *Manager) Up(ctx context.Context) ([]*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	results, err := m.provider.Up(ctx)
	m.displayResults(results)
	m.displayError(err)
	return results, err
}

// UpByOne 完成迁移前置校验后只执行下一条待应用迁移。
func (m *Manager) UpByOne(ctx context.Context) (*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	result, err := m.provider.UpByOne(ctx)
	m.displayResult(result)
	m.displayError(err)
	return result, err
}

// UpTo 完成迁移前置校验后执行到指定版本，目标版本之后的迁移保持未应用状态。
func (m *Manager) UpTo(ctx context.Context, version int64) ([]*goose.MigrationResult, error) {
	if err := m.prepare(ctx); err != nil {
		return nil, err
	}
	results, err := m.provider.UpTo(ctx, version)
	m.displayResults(results)
	m.displayError(err)
	return results, err
}

// Down 先确认当前版本允许回滚，再撤销最近一条已应用迁移；前向迁移会被明确拒绝。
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

// DownTo 预先检查目标版本以上的每条迁移均可回滚，全部通过后才批量回退。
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

// Redo 在确认当前迁移可逆后先回滚再重新应用；重新应用失败时会返回已完成的回滚结果。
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

// Status 完成账本对账后返回迁移状态，并同步输出每条迁移的来源文件与校验信息。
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

// displayResults 逐项恢复迁移结果中的真实源文件名，避免向命令行暴露内部虚拟路径。
func (m *Manager) displayResults(results []*goose.MigrationResult) {
	for _, result := range results {
		m.displayResult(result)
	}
}

// displayResult 在结果非空时恢复其迁移源文件的真实显示路径。
func (m *Manager) displayResult(result *goose.MigrationResult) {
	if result != nil {
		m.displaySource(result.Source)
	}
}

// displayError 执行错误，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
func (m *Manager) displayError(err error) {
	var partial *goose.PartialError
	if errors.As(err, &partial) {
		m.displayResults(partial.Applied)
		m.displayResult(partial.Failed)
	}
}

// displaySource 把适配文件系统中的虚拟路径映射回原始迁移文件名，仅改变展示信息不影响校验和。
func (m *Manager) displaySource(display *goose.Source) {
	if display == nil {
		return
	}
	if entry, ok := m.byVirtual[display.Path]; ok {
		display.Path = entry.name
	}
}

// Versions 执行版本，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
func (m *Manager) Versions(ctx context.Context) (current, target int64, err error) {
	if err := m.prepare(ctx); err != nil {
		return 0, 0, err
	}
	return m.provider.GetVersions(ctx)
}

// ensureReversible 校验目标版本存在且包含可执行的回滚段，阻止回滚仅支持前进的历史迁移。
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

// prepare 在每次迁移操作前校验历史文件清单并把旧版 schema_migrations 账本安全迁移到 Goose 账本。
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

// bootstrapLegacyLedger 执行初始化数据旧版兼容，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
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
	defer tx.Rollback() // 实现说明：此处保留该处理步骤，用于维持当前业务结果和边界条件。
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

// readAppliedVersions 读取版本，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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

// buildMigrationFS reads a migration set. Only the platform root migration
// directory owns the legacy 001-077 manifest; independent service directories
// start their own version sequence.
func buildMigrationFS(path string) (fs.FS, map[int64]source, map[string]source, map[string]source, error) {
	return buildMigrationFSWithManifest(path, isPlatformMigrationPath(path))
}

func isPlatformMigrationPath(path string) bool {
	cleaned := filepath.Clean(path)
	if strings.EqualFold(filepath.Ext(cleaned), ".sql") {
		cleaned = filepath.Dir(cleaned)
	}
	return filepath.Base(cleaned) == "migrations"
}

// buildMigrationFSWithManifest 构建数据库迁移，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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

// validateHistoricalManifest 只对历史截止版本生成有序文件名摘要，摘要变化时要求恢复原文件并新增更高版本迁移。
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

// adaptMigration 为旧版脚本补齐 Goose 指令，并为前向迁移生成明确失败的 Down 段，避免伪回滚。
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

// migrationPaths 执行数据库迁移，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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

// sortMigrationPaths 执行排序数据库迁移，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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

// migrationVersion 执行数据库迁移版本，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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

// tableExists 判断表格，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
func tableExists(ctx context.Context, conn *sql.Conn, table string) (bool, error) {
	var exists bool
	err := conn.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.tables
			WHERE table_schema=DATABASE() AND table_name=?
		)`, table).Scan(&exists)
	return exists, err
}

// readLegacyRecords 读取旧版兼容记录，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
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

// validateLegacyRecords 校验旧版兼容记录，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func validateLegacyRecords(records []legacyRecord, sources map[string]source) ([]int64, error) {
	type appliedMigration struct {
		version int64
		record  legacyRecord
	}
	applied := make([]appliedMigration, 0, len(records))
	seen := make(map[int64]int, len(records))
	for _, record := range records {
		entry, err := resolveLegacySource(record, sources)
		if err != nil {
			if isArchivedLegacyRecord(record, sources) {
				continue
			}
			return nil, err
		}
		if index, ok := seen[entry.version]; ok {
			if record.appliedAt < applied[index].record.appliedAt {
				applied[index].record = record
			}
			continue
		}
		seen[entry.version] = len(applied)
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

// isArchivedLegacyRecord 判断旧账本记录是否属于已归档历史脚本；同版本的新脚本不能冒充该记录。
func isArchivedLegacyRecord(record legacyRecord, sources map[string]source) bool {
	version, err := migrationVersion(record.name)
	if err != nil || version > historicalVersionCutoff {
		return false
	}
	_, current := sources[record.name]
	return !current
}

// resolveLegacySource 优先按文件名和校验和匹配旧记录，仅在校验和唯一时允许文件名迁移，并拒绝歧义匹配。
func resolveLegacySource(record legacyRecord, sources map[string]source) (source, error) {
	if entry, ok := sources[record.name]; ok {
		if !strings.EqualFold(record.checksum, entry.checksum) && !matchesLegacyChecksumAlias(record) {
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

// matchesLegacyChecksumAlias 执行旧版兼容校验和，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func matchesLegacyChecksumAlias(record legacyRecord) bool {
	for _, checksum := range legacyChecksumAliases[record.name] {
		if strings.EqualFold(record.checksum, checksum) {
			return true
		}
	}
	return false
}

type mysqlSessionLocker struct {
	timeoutSeconds int
}

// SessionLock 执行会话，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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

// SessionUnlock 执行会话，保持迁移版本和历史校验记录稳定，避免重复执行或篡改已应用迁移。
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
-- 在此编写正向迁移。

-- +goose Down
-- 在此编写回滚逻辑。
`))

// Create 在历史清单校验通过后，以当前最大版本加一创建不覆盖已有文件的 Goose 迁移模板。
func Create(dir, name string) error {
	return create(dir, name, isPlatformMigrationPath(dir))
}

// create 规范化迁移名称、可选校验历史清单，并以最大版本加一原子创建不会覆盖已有文件的模板。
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

// Validate 把适配后的迁移写入临时目录并调用固定版本 Goose CLI 校验语法和版本序列。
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
	defer os.RemoveAll(tempDir) // 校验结束后删除临时迁移副本，避免残留包含数据库结构信息的文件。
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
