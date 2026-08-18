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

var treatmentDriverSequence atomic.Uint64

type treatmentDBScript struct {
	mu                                  sync.Mutex
	appointmentAt                       time.Time
	planStatus                          string
	orderStatus                         string
	orderPaid                           string
	staffScheduled                      bool
	consultationAppointmentCustomerID   int64
	consultationAppointmentConsultantID int64
	consultationAppointmentStatus       string
	consultationExists                  bool
	queries                             []string
	queryArgs                           [][]driver.NamedValue
	executions                          []string
	executionArgs                       [][]driver.NamedValue
	isolation                           driver.IsolationLevel
	committed                           bool
	rolledBack                          bool
}

type treatmentScriptDriver struct{ script *treatmentDBScript }

func (d treatmentScriptDriver) Open(string) (driver.Conn, error) {
	return &treatmentScriptConn{script: d.script}, nil
}

type treatmentScriptConn struct{ script *treatmentDBScript }

func (c *treatmentScriptConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported")
}

func (c *treatmentScriptConn) Close() error { return nil }

func (c *treatmentScriptConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *treatmentScriptConn) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	c.script.mu.Lock()
	c.script.isolation = opts.Isolation
	c.script.mu.Unlock()
	return &treatmentScriptTx{script: c.script}, nil
}

func (c *treatmentScriptConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.script.mu.Lock()
	defer c.script.mu.Unlock()
	c.script.queries = append(c.script.queries, query)
	c.script.queryArgs = append(c.script.queryArgs, append([]driver.NamedValue(nil), args...))
	switch {
	case strings.Contains(query, "SELECT aesthetic_store_id FROM aesthetic_stores"):
		return &treatmentScriptRows{columns: []string{"aesthetic_store_id"}, values: [][]driver.Value{{int64(1)}}}, nil
	case strings.Contains(query, "FROM aesthetic_store_platform_mappings"):
		return &treatmentScriptRows{
			columns: []string{"mapping_id", "project_id", "store_id", "platform_store_id", "platform_org_id", "platform_department_id", "status", "version", "created_at", "updated_at"},
			values:  [][]driver.Value{{int64(7), int64(12), int64(1), int64(101), int64(201), int64(301), "ACTIVE", int64(3), c.script.appointmentAt, c.script.appointmentAt}},
		}, nil
	case strings.Contains(query, "FROM aesthetic_stores WHERE project_id"):
		return &treatmentScriptRows{
			columns: []string{"id", "project_id", "organization_id", "code", "name", "external_store", "external_org", "external_department", "timezone", "status", "version", "created_at", "updated_at"},
			values:  [][]driver.Value{{int64(9), int64(12), int64(1), "OLD", "Old", int64(100), int64(200), int64(300), "Asia/Shanghai", "ACTIVE", int64(3), c.script.appointmentAt, c.script.appointmentAt}},
		}, nil
	case strings.Contains(query, "FROM aesthetic_organizations WHERE"):
		return &treatmentScriptRows{
			columns: []string{"id", "project_id", "parent_id", "code", "name", "type", "status", "version", "created_at", "updated_at"},
			values:  [][]driver.Value{{int64(1), int64(12), int64(0), "ORG-1", "Organization", "GROUP", "ACTIVE", int64(1), c.script.appointmentAt, c.script.appointmentAt}},
		}, nil
	case strings.Contains(query, "SELECT customer_id FROM customers"):
		return &treatmentScriptRows{columns: []string{"customer_id"}, values: [][]driver.Value{{int64(99)}}}, nil
	case strings.Contains(query, "SELECT c.customer_id,s.aesthetic_store_id"):
		return &treatmentScriptRows{columns: []string{"customer_id", "store_id"}, values: [][]driver.Value{{int64(99), int64(40)}}}, nil
	case strings.Contains(query, "SELECT customer_ownership_id,aesthetic_store_id FROM customer_ownerships"):
		return &treatmentScriptRows{columns: []string{"ownership_id", "store_id"}, values: [][]driver.Value{{int64(20), int64(30)}}}, nil
	case strings.Contains(query, "SELECT event_type,event_id,occurred_at,title,status"):
		return &treatmentScriptRows{
			columns: []string{"event_type", "event_id", "occurred_at", "title", "status"},
			values:  [][]driver.Value{{"ORDER", int64(7), c.script.appointmentAt, "Order O-1", "PAID"}},
		}, nil
	case strings.Contains(query, "FROM resources WHERE"):
		return &treatmentScriptRows{
			columns: []string{"resource_id", "slot_minutes", "resource_type", "external_user_id", "department_id", "aesthetic_store_id"},
			values: [][]driver.Value{
				{int64(1), int64(15), "STAFF", int64(77), int64(9), int64(5)},
				{int64(2), int64(15), "ROOM", int64(0), int64(9), int64(5)},
				{int64(3), int64(15), "EQUIPMENT", int64(0), int64(9), int64(5)},
			},
		}, nil
	case strings.Contains(query, "FROM treatment_plan_items"):
		return &treatmentScriptRows{
			columns: []string{"plan_status", "order_status", "total", "paid", "quantity", "fulfilled", "appointment_status", "start", "end", "department"},
			values:  [][]driver.Value{{c.script.planStatus, c.script.orderStatus, "100.00", c.script.orderPaid, "2.00", "1.00", "IN_SERVICE", c.script.appointmentAt, c.script.appointmentAt.Add(time.Hour), int64(9)}},
		}, nil
	case strings.Contains(query, "FROM appointment_resources"):
		values := [][]driver.Value(nil)
		if c.script.staffScheduled {
			values = [][]driver.Value{{int64(60), int64(77), int64(70)}}
		}
		return &treatmentScriptRows{columns: []string{"resource_id", "external_user_id", "employee_schedule_id"}, values: values}, nil
	case strings.Contains(query, "FROM resource_work_schedules ws"):
		return &treatmentScriptRows{columns: []string{"work_schedule_id"}}, nil
	case strings.Contains(query, "FROM appointments"):
		return &treatmentScriptRows{
			columns: []string{"customer_id", "consultant_user_id", "status"},
			values: [][]driver.Value{{
				c.script.consultationAppointmentCustomerID,
				c.script.consultationAppointmentConsultantID,
				c.script.consultationAppointmentStatus,
			}},
		}, nil
	case strings.Contains(query, "FROM consultations"):
		values := [][]driver.Value(nil)
		if c.script.consultationExists {
			values = [][]driver.Value{{int64(800)}}
		}
		return &treatmentScriptRows{columns: []string{"consultation_id"}, values: values}, nil
	case strings.Contains(query, "FROM treatment_plans WHERE"):
		return &treatmentScriptRows{
			columns: []string{"treatment_plan_id", "project_id", "consultation_id", "appointment_id", "customer_id", "plan_no", "title", "summary", "owner_user_id", "status", "version", "created_at", "updated_at"},
			values:  [][]driver.Value{{int64(903), int64(12), int64(1), int64(2), int64(3), "PLAN-001", "Plan", "Summary", int64(6), "DRAFT", int64(1), c.script.appointmentAt, c.script.appointmentAt}},
		}, nil
	case strings.Contains(query, "SELECT COUNT(*) FROM customer_packages"):
		return &treatmentScriptRows{columns: []string{"count"}, values: [][]driver.Value{{int64(1)}}}, nil
	case strings.Contains(query, "FROM customer_packages"):
		return &treatmentScriptRows{
			columns: []string{"payload"},
			values:  [][]driver.Value{{[]byte(`{"customerPackageId":1,"customerId":10,"packageId":2}`)}},
		}, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
}

func (c *treatmentScriptConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.script.mu.Lock()
	defer c.script.mu.Unlock()
	c.script.executions = append(c.script.executions, query)
	c.script.executionArgs = append(c.script.executionArgs, append([]driver.NamedValue(nil), args...))
	if placeholders := strings.Count(query, "?"); placeholders != len(args) {
		return nil, fmt.Errorf("placeholder count %d does not match argument count %d: %s", placeholders, len(args), query)
	}
	if strings.Contains(query, "INSERT INTO treatment_records") {
		return treatmentScriptResult{lastInsertID: 900, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO consultations") {
		return treatmentScriptResult{lastInsertID: 901, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO customers") {
		return treatmentScriptResult{lastInsertID: 902, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO treatment_plans") {
		return treatmentScriptResult{lastInsertID: 903, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO treatment_plan_items") {
		return treatmentScriptResult{lastInsertID: 904, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO aesthetic_stores") {
		return treatmentScriptResult{lastInsertID: 905, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO aesthetic_store_platform_mappings") {
		return treatmentScriptResult{lastInsertID: 906, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO customer_service_relations") {
		return treatmentScriptResult{lastInsertID: 906, rowsAffected: 1}, nil
	}
	if strings.Contains(query, "INSERT INTO visit_receptions") {
		return treatmentScriptResult{lastInsertID: 907, rowsAffected: 1}, nil
	}
	return treatmentScriptResult{rowsAffected: 1}, nil
}

type treatmentScriptResult struct {
	lastInsertID int64
	rowsAffected int64
}

func (r treatmentScriptResult) LastInsertId() (int64, error) { return r.lastInsertID, nil }
func (r treatmentScriptResult) RowsAffected() (int64, error) { return r.rowsAffected, nil }

type treatmentScriptTx struct{ script *treatmentDBScript }

func (tx *treatmentScriptTx) Commit() error {
	tx.script.mu.Lock()
	tx.script.committed = true
	tx.script.mu.Unlock()
	return nil
}

func (tx *treatmentScriptTx) Rollback() error {
	tx.script.mu.Lock()
	tx.script.rolledBack = true
	tx.script.mu.Unlock()
	return nil
}

type treatmentScriptRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r *treatmentScriptRows) Columns() []string { return r.columns }
func (r *treatmentScriptRows) Close() error      { return nil }

func (r *treatmentScriptRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}

func treatmentTestStore(t *testing.T, script *treatmentDBScript) (*Store, *sql.DB) {
	t.Helper()
	name := fmt.Sprintf("aesthetic-treatment-%d", treatmentDriverSequence.Add(1))
	sql.Register(name, treatmentScriptDriver{script: script})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	store := New(db)
	store.now = func() time.Time { return script.appointmentAt.Add(20 * time.Minute) }
	return store, db
}

func validTreatmentInput(start time.Time) aesthetic.TreatmentInput {
	end := start.Add(30 * time.Minute)
	return aesthetic.TreatmentInput{
		CustomerID: 10, OrderID: 20, OrderItemID: 21, TreatmentPlanItemID: 30,
		CatalogItemID: 40, AppointmentID: 50, TreatmentNo: "TR-001",
		ProcedureName: "Procedure", PerformedBy: 77, PerformedAt: start.Add(15 * time.Minute),
		TreatmentEndedAt: &end, ClinicalNotes: "completed as planned",
	}
}

func TestCreateTreatmentLocksAssociationsFulfillsOrderItemAndCommits(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start, planStatus: "APPROVED", orderStatus: "PAID", orderPaid: "100.00", staffScheduled: true}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	value, err := store.CreateTreatment(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77, Name: "Doctor"}, validTreatmentInput(start))
	if err != nil {
		t.Fatalf("CreateTreatment error: %v", err)
	}
	if value.ID != 900 || value.OrderID != 20 || value.TreatmentPlanItemID != 30 {
		t.Fatalf("unexpected treatment: %+v", value)
	}
	if script.isolation != driver.IsolationLevel(sql.LevelSerializable) || !script.committed {
		t.Fatalf("transaction isolation=%d committed=%t", script.isolation, script.committed)
	}
	if len(script.queries) != 2 || !strings.Contains(script.queries[0], "FOR UPDATE") || !strings.Contains(script.queries[1], "employee_schedules") || !strings.Contains(script.queries[1], "FOR UPDATE") {
		t.Fatalf("locking queries not executed: %#v", script.queries)
	}
	joined := strings.Join(script.executions, "\n")
	if !strings.Contains(joined, "fulfilled_quantity=fulfilled_quantity+1.00") || strings.Count(joined, "INSERT INTO audit_logs") != 2 || strings.Count(joined, "INSERT INTO outbox_events") != 2 {
		t.Fatalf("fulfillment/audit/outbox writes missing: %s", joined)
	}
}

func TestCreateTreatmentRejectsStaffWithoutEmployeeScheduleBeforeWrites(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start, planStatus: "APPROVED", orderStatus: "PAID", orderPaid: "100.00"}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	_, err := store.CreateTreatment(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, validTreatmentInput(start))
	if !errors.Is(err, aesthetic.ErrInvalidInput) {
		t.Fatalf("error=%v want=%v", err, aesthetic.ErrInvalidInput)
	}
	if len(script.executions) != 0 || script.committed || !script.rolledBack {
		t.Fatalf("unexpected writes/transaction state: writes=%d committed=%t rolledBack=%t", len(script.executions), script.committed, script.rolledBack)
	}
}

func TestCreateAppointmentRejectsStaffResourceWithoutEmployeeSchedule(t *testing.T) {
	start := time.Date(2026, 8, 16, 2, 0, 0, 0, time.UTC)
	script := &treatmentDBScript{appointmentAt: start}
	store, db := treatmentTestStore(t, script)
	defer db.Close()

	_, err := store.CreateAppointment(context.Background(), aesthetic.Actor{ProjectID: 12, UserID: 77}, aesthetic.AppointmentInput{
		CustomerID: 10, ServiceStoreID: 5, AppointmentNo: "APP-001", AppointmentType: "TREATMENT",
		ScheduledStart: start, ScheduledEnd: start.Add(time.Hour), ConsultantUserID: 77,
		DepartmentID: 9, ResourceIDs: []int64{1, 2, 3},
	})
	if !errors.Is(err, aesthetic.ErrAppointmentConflict) {
		t.Fatalf("error=%v want=%v", err, aesthetic.ErrAppointmentConflict)
	}
	if len(script.queries) != 3 || !strings.Contains(script.queries[2], "JOIN employee_schedules") {
		t.Fatalf("STAFF schedule query did not require employee schedule: %#v", script.queries)
	}
	if len(script.executions) != 0 || script.committed || !script.rolledBack {
		t.Fatalf("appointment was written without an employee schedule: writes=%d committed=%t rolledBack=%t", len(script.executions), script.committed, script.rolledBack)
	}
}
