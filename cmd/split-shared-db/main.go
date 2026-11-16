// 文件名称：main.go
// 功能说明：把急诊和急救业务表从共享库复制到各自的独立数据库，不删除源库数据。
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/migration"
)

func main() {
	os.Exit(run())
}

func run() int {
	var (
		sourceDSN     string
		emergencyDSN  string
		firstaidDSN   string
		force         bool
		skipEmergency bool
		skipFirstAid  bool
	)
	flag.StringVar(&sourceDSN, "source", strings.TrimSpace(os.Getenv("EMIS_SHARED_MYSQL_DSN")), "shared/platform source DSN (or EMIS_SHARED_MYSQL_DSN)")
	flag.StringVar(&emergencyDSN, "emergency", strings.TrimSpace(os.Getenv("EMIS_EMERGENCY_MYSQL_DSN")), "emergency destination DSN (or EMIS_EMERGENCY_MYSQL_DSN)")
	flag.StringVar(&firstaidDSN, "firstaid", strings.TrimSpace(os.Getenv("EMIS_FIRSTAID_MYSQL_DSN")), "first-aid destination DSN (or EMIS_FIRSTAID_MYSQL_DSN)")
	flag.BoolVar(&force, "force", false, "truncate destination tables before copy if they already contain rows")
	flag.BoolVar(&skipEmergency, "skip-emergency", false, "do not copy emergency tables")
	flag.BoolVar(&skipFirstAid, "skip-firstaid", false, "do not copy first-aid tables")
	flag.Parse()
	if strings.TrimSpace(sourceDSN) == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/split-shared-db --source DSN [--emergency DSN] [--firstaid DSN] [--force]")
		return 2
	}
	if !skipEmergency && strings.TrimSpace(emergencyDSN) == "" {
		fmt.Fprintln(os.Stderr, "emergency DSN is required unless --skip-emergency is set")
		return 2
	}
	if !skipFirstAid && strings.TrimSpace(firstaidDSN) == "" {
		fmt.Fprintln(os.Stderr, "first-aid DSN is required unless --skip-firstaid is set")
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	source, err := openDB(sourceDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open source database: %v\n", err)
		return 1
	}
	defer source.Close()

	if !skipEmergency {
		if err := copyService(ctx, source, emergencyDSN, "emergency", migration.EmergencyDataTables, force, backfillEmergencyStaff); err != nil {
			fmt.Fprintf(os.Stderr, "copy emergency data: %v\n", err)
			return 1
		}
	}
	if !skipFirstAid {
		if err := copyService(ctx, source, firstaidDSN, "firstaid", migration.FirstAidDataTables, force, nil); err != nil {
			fmt.Fprintf(os.Stderr, "copy first-aid data: %v\n", err)
			return 1
		}
	}
	fmt.Println("copy finished; source database was not modified or dropped")
	return 0
}

func copyService(ctx context.Context, source *sql.DB, destDSN, name string, tables []string, force bool, after func(context.Context, *sql.DB, *sql.DB) error) error {
	dest, err := openDB(destDSN)
	if err != nil {
		return err
	}
	defer dest.Close()
	fmt.Printf("copying %d tables into %s\n", len(tables), name)
	if _, err := dest.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS=0"); err != nil {
		return err
	}
	defer func() { _, _ = dest.ExecContext(context.Background(), "SET FOREIGN_KEY_CHECKS=1") }()
	for _, table := range tables {
		if err := copyTable(ctx, source, dest, table, force); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	if after != nil {
		if err := after(ctx, source, dest); err != nil {
			return err
		}
	}
	return nil
}

func copyTable(ctx context.Context, source, dest *sql.DB, table string, force bool) error {
	if err := ensureDestinationTable(ctx, dest, table); err != nil {
		return err
	}
	var destCount int64
	if err := dest.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&destCount); err != nil {
		return err
	}
	if destCount > 0 && !force {
		return fmt.Errorf("destination table already has %d rows (re-run with --force to truncate it first)", destCount)
	}
	if destCount > 0 {
		if _, err := dest.ExecContext(ctx, "DELETE FROM `"+table+"`"); err != nil {
			return fmt.Errorf("clear destination: %w", err)
		}
	}
	columns, err := sharedCopyColumns(ctx, source, dest, table)
	if err != nil {
		return err
	}
	if len(columns) == 0 {
		return errors.New("no shared copyable columns")
	}
	quoted := make([]string, len(columns))
	placeholders := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = "`" + column + "`"
		placeholders[i] = "?"
	}
	query := "SELECT " + strings.Join(quoted, ", ") + " FROM `" + table + "`"
	insert := "INSERT INTO `" + table + "` (" + strings.Join(quoted, ", ") + ") VALUES (" + strings.Join(placeholders, ", ") + ")"
	rows, err := source.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("select source: %w", err)
	}
	defer rows.Close()
	tx, err := dest.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, insert)
	if err != nil {
		return err
	}
	defer stmt.Close()
	var copied int64
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if _, err := stmt.ExecContext(ctx, values...); err != nil {
			return err
		}
		copied++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	var sourceCount int64
	if err := source.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&sourceCount); err != nil {
		return err
	}
	fmt.Printf("  %s: copied %d / %d rows\n", table, copied, sourceCount)
	if copied != sourceCount {
		return fmt.Errorf("row count mismatch for %s: copied %d source %d", table, copied, sourceCount)
	}
	return nil
}

func ensureDestinationTable(ctx context.Context, dest *sql.DB, table string) error {
	var name string
	err := dest.QueryRowContext(ctx, `
		SELECT table_name FROM information_schema.tables
		WHERE table_schema=DATABASE() AND table_name=?`, table).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("destination table %s does not exist; run the service migrations first", table)
	}
	return err
}

func sharedCopyColumns(ctx context.Context, source, dest *sql.DB, table string) ([]string, error) {
	sourceCols, err := physicalColumns(ctx, source, table)
	if err != nil {
		return nil, fmt.Errorf("source columns: %w", err)
	}
	destCols, err := physicalColumns(ctx, dest, table)
	if err != nil {
		return nil, fmt.Errorf("destination columns: %w", err)
	}
	destSet := map[string]bool{}
	for _, column := range destCols {
		destSet[column] = true
	}
	var shared []string
	for _, column := range sourceCols {
		if destSet[column] {
			shared = append(shared, column)
		}
	}
	return shared, nil
}

func physicalColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT column_name
		FROM information_schema.columns
		WHERE table_schema=DATABASE() AND table_name=?
		  AND extra NOT LIKE '%GENERATED%'
		ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		columns = append(columns, name)
	}
	return columns, rows.Err()
}

func backfillEmergencyStaff(ctx context.Context, source, dest *sql.DB) error {
	if _, err := dest.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS=0"); err != nil {
		return err
	}
	// Best-effort enrichment while the source still has platform identity tables.
	// Failures are ignored when the source is already a platform-only database.
	result, err := dest.ExecContext(ctx, `
		UPDATE personnel_staff_profiles p
		JOIN `+quoteIdent(source, "users")+` u ON u.user_id=p.user_id
		SET
			p.employee_no=CASE WHEN p.employee_no='' THEN COALESCE(u.employee_no, '') ELSE p.employee_no END,
			p.display_name=CASE WHEN p.display_name='' THEN COALESCE(NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name, '') ELSE p.display_name END,
			p.sex=CASE WHEN p.sex='' THEN COALESCE(u.sex, '') ELSE p.sex END,
			p.phone=CASE WHEN p.phone='' THEN COALESCE(u.phonenumber, '') ELSE p.phone END`)
	if err != nil {
		// Cross-database join requires the destination account to see the source schema,
		// which is not always granted. Fall back to a Go-side update.
		return backfillEmergencyStaffFallback(ctx, source, dest)
	}
	_ = result
	_, _ = dest.ExecContext(ctx, `
		UPDATE personnel_staff_profiles p
		JOIN `+quoteIdent(source, "departments")+` d ON d.dept_id=p.department_id
		SET p.department_name=CASE WHEN p.department_name='' THEN COALESCE(d.dept_name, '') ELSE p.department_name END`)
	fmt.Println("  personnel_staff_profiles: attempted identity backfill from source users/departments")
	return nil
}

func backfillEmergencyStaffFallback(ctx context.Context, source, dest *sql.DB) error {
	rows, err := dest.QueryContext(ctx, `SELECT staff_id, user_id, department_id, employee_no, display_name, sex, phone, department_name FROM personnel_staff_profiles`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type staffRow struct {
		staffID, userID, deptID                       int64
		employeeNo, displayName, sex, phone, deptName string
	}
	var items []staffRow
	for rows.Next() {
		var item staffRow
		if err := rows.Scan(&item.staffID, &item.userID, &item.deptID, &item.employeeNo, &item.displayName, &item.sex, &item.phone, &item.deptName); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	updated := 0
	for _, item := range items {
		var employeeNo, displayName, sex, phone sql.NullString
		err := source.QueryRowContext(ctx, `
			SELECT COALESCE(employee_no, ''), COALESCE(NULLIF(real_name, ''), NULLIF(nick_name, ''), user_name, ''),
				COALESCE(sex, ''), COALESCE(phonenumber, '')
			FROM users WHERE user_id=?`, item.userID).Scan(&employeeNo, &displayName, &sex, &phone)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var deptName sql.NullString
		if item.deptID > 0 {
			_ = source.QueryRowContext(ctx, `SELECT COALESCE(dept_name, '') FROM departments WHERE dept_id=?`, item.deptID).Scan(&deptName)
		}
		if item.employeeNo == "" {
			item.employeeNo = employeeNo.String
		}
		if item.displayName == "" {
			item.displayName = displayName.String
		}
		if item.sex == "" {
			item.sex = sex.String
		}
		if item.phone == "" {
			item.phone = phone.String
		}
		if item.deptName == "" {
			item.deptName = deptName.String
		}
		if _, err := dest.ExecContext(ctx, `
			UPDATE personnel_staff_profiles
			SET employee_no=?, display_name=?, sex=?, phone=?, department_name=?
			WHERE staff_id=?`, item.employeeNo, item.displayName, item.sex, item.phone, item.deptName, item.staffID); err != nil {
			return err
		}
		updated++
	}
	fmt.Printf("  personnel_staff_profiles: backfilled %d rows from source users/departments\n", updated)
	return nil
}

func quoteIdent(db *sql.DB, table string) string {
	var schema string
	if err := db.QueryRow("SELECT DATABASE()").Scan(&schema); err != nil || schema == "" {
		return "`" + table + "`"
	}
	return "`" + schema + "`.`" + table + "`"
}

func openDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}
