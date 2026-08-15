package aestheticstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func TestNormalizeImportTypeAliases(t *testing.T) {
	t.Parallel()
	for input, expected := range map[string]string{
		"catalog":         "CATALOG",
		"TREATMENT_ITEMS": "CATALOG",
		"transactions":    "ORDERS",
	} {
		actual, ok := normalizeImportType(input)
		if !ok || actual != expected {
			t.Fatalf("normalizeImportType(%q) = %q, %v; want %q, true", input, actual, ok, expected)
		}
	}
	if _, ok := normalizeImportType("INVENTORY"); ok {
		t.Fatal("unsupported import type was accepted")
	}
}

func TestValidateImportRowsRejectsDuplicateCustomerIdentity(t *testing.T) {
	t.Parallel()
	rows, failed, err := validateImportRows("CUSTOMERS", []aesthetic.ImportRowInput{
		{RowNumber: 4, Data: map[string]any{"customer_no": "C-1", "full_name": "Alice", "mobile": "13800000000", "status": "ACTIVE"}},
		{RowNumber: 5, Data: map[string]any{"customer_no": "C-2", "full_name": "Bob", "mobile": "13800000000", "status": "ACTIVE"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if failed != 2 {
		t.Fatalf("failed rows = %d; want 2", failed)
	}
	for _, row := range rows {
		if row.issue == nil || row.issue.code != "DUPLICATE_CUSTOMER_IDENTITY" {
			t.Fatalf("row %d issue = %#v", row.number, row.issue)
		}
	}
}

func TestValidateImportRowsRejectsIncompleteAppointmentResources(t *testing.T) {
	t.Parallel()
	base := map[string]any{
		"appointment_no": "A-1", "customer_no": "C-1", "appointment_type": "CONSULTATION",
		"start_at": "2026-08-17 09:00:00", "end_at": "2026-08-17 10:00:00",
		"consultant_employee_no": "101", "department_code": "201", "status": "CONFIRMED",
	}
	staff := cloneImportData(base)
	staff["resource_type"], staff["resource_code"] = "STAFF", "STAFF-1"
	room := cloneImportData(base)
	room["resource_type"], room["resource_code"] = "ROOM", "ROOM-1"
	rows, failed, err := validateImportRows("APPOINTMENTS", []aesthetic.ImportRowInput{{Data: staff}, {Data: room}})
	if err != nil {
		t.Fatal(err)
	}
	if failed != 2 {
		t.Fatalf("failed rows = %d; want 2", failed)
	}
	for _, row := range rows {
		if row.issue == nil || row.issue.code != "APPOINTMENT_RESOURCE_SET_INCOMPLETE" {
			t.Fatalf("row %d issue = %#v", row.number, row.issue)
		}
	}
}

func TestValidateImportRowsRejectsSignedTreatmentWithoutEvidenceChain(t *testing.T) {
	t.Parallel()
	rows, failed, err := validateImportRows("TREATMENTS", []aesthetic.ImportRowInput{{Data: map[string]any{
		"record_no": "T-1", "customer_no": "C-1", "item_code": "I-1", "practitioner_employee_no": "101",
		"started_at": "2026-08-17 09:00:00", "status": "SIGNED", "signed_content_hash": strings.Repeat("a", 64),
		"signature_digest": strings.Repeat("b", 64), "signed_at": "2026-08-17 10:00:00",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if failed != 1 || rows[0].issue == nil || rows[0].issue.status != "UNSUPPORTED" {
		t.Fatalf("unexpected validation result: failed=%d issue=%#v", failed, rows[0].issue)
	}
}

func TestValidateImportRowsAcceptsOpeningBalance(t *testing.T) {
	t.Parallel()
	rows, failed, err := validateImportRows("OPENING_BALANCES", []aesthetic.ImportRowInput{{RowNumber: 12, Data: map[string]any{
		"batch_no": "B-1", "source_row_no": "12", "customer_no": "C-1", "entry_type": "ACCOUNT_BALANCE",
		"amount_cny": "1280.50", "as_of_date": "2026-08-16",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if failed != 0 || rows[0].issue != nil {
		t.Fatalf("valid opening balance rejected: failed=%d issue=%#v", failed, rows[0].issue)
	}
}

func TestCommitImportRollsBackBusinessFailure(t *testing.T) {
	state := &importDriverState{failCustomerInsert: true}
	store, cleanup := newImportTestStore(t, state)
	defer cleanup()

	_, err := store.CommitImport(context.Background(), aesthetic.Actor{ProjectID: 7, UserID: 9, Name: "tester"}, 11, 1, "commit-key")
	if err == nil || !strings.Contains(err.Error(), "injected customer insert failure") {
		t.Fatalf("CommitImport error = %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.commits != 0 || state.rollbacks != 1 || state.completed {
		t.Fatalf("transaction state = commits:%d rollbacks:%d completed:%v", state.commits, state.rollbacks, state.completed)
	}
	for _, query := range state.execs {
		if strings.Contains(query, "UPDATE import_jobs") {
			t.Fatalf("job was marked completed after business failure: %s", query)
		}
	}
}

func TestCommitImportReplaysFirstCommittedResult(t *testing.T) {
	state := &importDriverState{}
	store, cleanup := newImportTestStore(t, state)
	defer cleanup()
	actor := aesthetic.Actor{ProjectID: 7, UserID: 9, Name: "tester"}

	first, err := store.CommitImport(context.Background(), actor, 11, 1, "commit-key")
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "COMPLETED" || first.IdempotentReplay {
		t.Fatalf("first result = %#v", first)
	}
	replay, err := store.CommitImport(context.Background(), actor, 11, 1, "commit-key")
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != first.ID || replay.Version != first.Version || !replay.IdempotentReplay {
		t.Fatalf("replay result = %#v; first = %#v", replay, first)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.commits != 1 || !state.completed {
		t.Fatalf("transaction state = commits:%d completed:%v", state.commits, state.completed)
	}
	customerInserts := 0
	for _, query := range state.execs {
		if strings.Contains(query, "INSERT INTO customers") {
			customerInserts++
		}
	}
	if customerInserts != 1 {
		t.Fatalf("customer insert count = %d; want 1", customerInserts)
	}
}

func cloneImportData(source map[string]any) map[string]any {
	result := make(map[string]any, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

var importDriverSequence atomic.Int64

type importDriverState struct {
	mu                 sync.Mutex
	failCustomerInsert bool
	pendingComplete    bool
	completed          bool
	commitHash         string
	committedAt        time.Time
	commits            int
	rollbacks          int
	execs              []string
}

type importTestDriver struct{ state *importDriverState }

func (driverValue *importTestDriver) Open(string) (driver.Conn, error) {
	return &importTestConn{state: driverValue.state}, nil
}

type importTestConn struct{ state *importDriverState }

func (conn *importTestConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (conn *importTestConn) Close() error                        { return nil }
func (conn *importTestConn) Begin() (driver.Tx, error) {
	return conn.BeginTx(context.Background(), driver.TxOptions{})
}
func (conn *importTestConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &importTestTx{state: conn.state}, nil
}

func (conn *importTestConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	compact := compactImportSQL(query)
	conn.state.mu.Lock()
	defer conn.state.mu.Unlock()
	switch {
	case strings.Contains(compact, "FROM import_jobs WHERE project_id=? AND commit_idempotency_key=?"):
		columns := []string{"import_job_id", "project_id", "source_type", "source_file_name", "source_digest", "status", "total_rows", "succeeded_rows", "failed_rows", "error_summary", "version", "completed_at", "commit_request_hash"}
		if !conn.state.completed {
			return &importTestRows{columns: columns}, nil
		}
		return &importTestRows{columns: columns, values: [][]driver.Value{{int64(11), int64(7), "CUSTOMERS", "customers.xlsx", strings.Repeat("a", 64), "COMPLETED", int64(1), int64(1), int64(0), "", int64(2), conn.state.committedAt, conn.state.commitHash}}}, nil
	case strings.Contains(compact, "FROM import_jobs WHERE project_id=? AND import_job_id=? FOR UPDATE"):
		return &importTestRows{
			columns: []string{"import_job_id", "project_id", "source_type", "source_file_name", "source_digest", "status", "total_rows", "succeeded_rows", "failed_rows", "error_summary", "version", "completed_at"},
			values:  [][]driver.Value{{int64(11), int64(7), "CUSTOMERS", "customers.xlsx", strings.Repeat("a", 64), "PENDING", int64(1), int64(1), int64(0), "", int64(1), nil}},
		}, nil
	case strings.Contains(compact, "FROM import_job_rows"):
		raw := `{"customer_no":"C-1","full_name":"Alice","status":"ACTIVE"}`
		return &importTestRows{columns: []string{"row_number", "raw_json"}, values: [][]driver.Value{{int64(1), []byte(raw)}}}, nil
	case strings.Contains(compact, "SELECT 1 FROM customers"):
		return &importTestRows{columns: []string{"1"}}, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", compact)
	}
}

func (conn *importTestConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	compact := compactImportSQL(query)
	conn.state.mu.Lock()
	defer conn.state.mu.Unlock()
	conn.state.execs = append(conn.state.execs, compact)
	if strings.Contains(compact, "INSERT INTO customers") && conn.state.failCustomerInsert {
		return nil, errors.New("injected customer insert failure")
	}
	if strings.Contains(compact, "UPDATE import_jobs") {
		conn.state.pendingComplete = true
		if len(args) >= 3 {
			conn.state.commitHash, _ = args[1].Value.(string)
			conn.state.committedAt, _ = args[2].Value.(time.Time)
		}
	}
	return importTestResult(100), nil
}

type importTestTx struct{ state *importDriverState }

func (tx *importTestTx) Commit() error {
	tx.state.mu.Lock()
	defer tx.state.mu.Unlock()
	tx.state.commits++
	if tx.state.pendingComplete {
		tx.state.completed = true
		tx.state.pendingComplete = false
	}
	return nil
}

func (tx *importTestTx) Rollback() error {
	tx.state.mu.Lock()
	defer tx.state.mu.Unlock()
	tx.state.rollbacks++
	tx.state.pendingComplete = false
	return nil
}

type importTestRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (rows *importTestRows) Columns() []string { return rows.columns }
func (rows *importTestRows) Close() error      { return nil }
func (rows *importTestRows) Next(destination []driver.Value) error {
	if rows.index >= len(rows.values) {
		return io.EOF
	}
	copy(destination, rows.values[rows.index])
	rows.index++
	return nil
}

type importTestResult int64

func (result importTestResult) LastInsertId() (int64, error) { return int64(result), nil }
func (result importTestResult) RowsAffected() (int64, error) { return 1, nil }

func newImportTestStore(t *testing.T, state *importDriverState) (*Store, func()) {
	t.Helper()
	driverName := fmt.Sprintf("aesthetic-import-test-%d", importDriverSequence.Add(1))
	sql.Register(driverName, &importTestDriver{state: state})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	store := New(db)
	fixedNow := time.Date(2026, 8, 16, 1, 2, 3, 0, time.UTC)
	store.now = func() time.Time { return fixedNow }
	return store, func() { _ = db.Close() }
}

func compactImportSQL(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

var (
	_ driver.Driver         = (*importTestDriver)(nil)
	_ driver.Conn           = (*importTestConn)(nil)
	_ driver.ConnBeginTx    = (*importTestConn)(nil)
	_ driver.QueryerContext = (*importTestConn)(nil)
	_ driver.ExecerContext  = (*importTestConn)(nil)
)
