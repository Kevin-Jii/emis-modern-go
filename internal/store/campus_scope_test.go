package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// fakeCampusState 模拟 campuses 存在性与 user_campuses/project_menu_campuses
// 写入，供集合维护逻辑在无真实数据库时测试。
type fakeCampusState struct {
	campuses     map[int64]bool
	userCampuses map[int64]int64 // campusID -> isDefault
	menuCampuses map[int64]bool
	execs        []string
}

var (
	fakeCampusMu      sync.Mutex
	currentFakeCampus *fakeCampusState
	fakeCampusOnce    sync.Once
)

type fakeCampusDriver struct{}

func (fakeCampusDriver) Open(string) (driver.Conn, error) { return fakeCampusConn{}, nil }

type fakeCampusConn struct{}

func (fakeCampusConn) Prepare(query string) (driver.Stmt, error) {
	return fakeCampusStmt{query: query}, nil
}
func (fakeCampusConn) Close() error              { return nil }
func (fakeCampusConn) Begin() (driver.Tx, error) { return fakeCampusTx{}, nil }

func (fakeCampusConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	fakeCampusMu.Lock()
	defer fakeCampusMu.Unlock()
	state := currentFakeCampus
	state.execs = append(state.execs, query)
	switch {
	case strings.HasPrefix(query, "DELETE FROM user_campuses"):
		state.userCampuses = map[int64]int64{}
	case strings.HasPrefix(query, "INSERT INTO user_campuses"):
		state.userCampuses[args[1].Value.(int64)] = args[2].Value.(int64)
	case strings.HasPrefix(query, "DELETE FROM project_menu_campuses"):
		state.menuCampuses = map[int64]bool{}
	case strings.HasPrefix(query, "INSERT INTO project_menu_campuses"):
		state.menuCampuses[args[1].Value.(int64)] = true
	}
	return driver.RowsAffected(1), nil
}

func (fakeCampusConn) QueryContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Rows, error) {
	fakeCampusMu.Lock()
	defer fakeCampusMu.Unlock()
	if len(args) == 1 && currentFakeCampus.campuses[args[0].Value.(int64)] {
		return &fakeCampusRows{remaining: 1}, nil
	}
	return &fakeCampusRows{}, nil
}

type fakeCampusTx struct{}

func (fakeCampusTx) Commit() error   { return nil }
func (fakeCampusTx) Rollback() error { return nil }

type fakeCampusStmt struct{ query string }

func (fakeCampusStmt) Close() error  { return nil }
func (fakeCampusStmt) NumInput() int { return -1 }
func (s fakeCampusStmt) Exec(args []driver.Value) (driver.Result, error) {
	named := make([]driver.NamedValue, len(args))
	for i, arg := range args {
		named[i] = driver.NamedValue{Ordinal: i + 1, Value: arg}
	}
	return fakeCampusConn{}.ExecContext(context.Background(), s.query, named)
}
func (s fakeCampusStmt) Query(args []driver.Value) (driver.Rows, error) {
	named := make([]driver.NamedValue, len(args))
	for i, arg := range args {
		named[i] = driver.NamedValue{Ordinal: i + 1, Value: arg}
	}
	return fakeCampusConn{}.QueryContext(context.Background(), s.query, named)
}

type fakeCampusRows struct{ remaining int }

func (*fakeCampusRows) Columns() []string { return []string{"1"} }
func (*fakeCampusRows) Close() error      { return nil }
func (r *fakeCampusRows) Next(dest []driver.Value) error {
	if r.remaining == 0 {
		return io.EOF
	}
	r.remaining--
	dest[0] = int64(1)
	return nil
}

func openFakeCampusDB(t *testing.T, campuses ...int64) (*sql.DB, *fakeCampusState) {
	t.Helper()
	fakeCampusOnce.Do(func() { sql.Register("fake-campus-scope", fakeCampusDriver{}) })
	state := &fakeCampusState{
		campuses:     map[int64]bool{},
		userCampuses: map[int64]int64{},
		menuCampuses: map[int64]bool{},
	}
	for _, id := range campuses {
		state.campuses[id] = true
	}
	fakeCampusMu.Lock()
	currentFakeCampus = state
	fakeCampusMu.Unlock()
	db, err := sql.Open("fake-campus-scope", "")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db, state
}

// TestSyncUserCampuses 验证用户院区集合维护：去重、默认标记、清空。
func TestSyncUserCampuses(t *testing.T) {
	db, state := openFakeCampusDB(t, 1, 2, 3)
	ctx := context.Background()
	if err := syncUserCampuses(ctx, db, 7, []int64{2, 1, 2}, 1); err != nil {
		t.Fatal(err)
	}
	if len(state.userCampuses) != 2 || state.userCampuses[1] != 1 || state.userCampuses[2] != 0 {
		t.Fatalf("userCampuses=%v, want {1:1 2:0}", state.userCampuses)
	}
	// 未指定默认取第一个。
	if err := syncUserCampuses(ctx, db, 7, []int64{3, 2}, 0); err != nil {
		t.Fatal(err)
	}
	if state.userCampuses[3] != 1 || state.userCampuses[2] != 0 {
		t.Fatalf("userCampuses=%v, want default=3", state.userCampuses)
	}
	// 空集合清空归属（恢复不收窄）。
	if err := syncUserCampuses(ctx, db, 7, nil, 0); err != nil {
		t.Fatal(err)
	}
	if len(state.userCampuses) != 0 {
		t.Fatalf("userCampuses=%v, want empty", state.userCampuses)
	}
}

// TestSyncUserCampusesValidation 验证默认不在集合内、院区不存在时拒绝且不落库。
func TestSyncUserCampusesValidation(t *testing.T) {
	db, state := openFakeCampusDB(t, 1, 2)
	ctx := context.Background()
	if err := syncUserCampuses(ctx, db, 7, []int64{1}, 2); err == nil {
		t.Fatal("default outside set must fail")
	}
	if err := syncUserCampuses(ctx, db, 7, nil, 1); err == nil {
		t.Fatal("default with empty set must fail")
	}
	if err := syncUserCampuses(ctx, db, 7, []int64{1, 99}, 1); err == nil {
		t.Fatal("nonexistent campus must fail")
	}
	if len(state.execs) != 0 {
		t.Fatalf("validation failure must not write, execs=%v", state.execs)
	}
}

// TestSyncMenuCampuses 验证菜单适用院区维护：写入、清空（全部适用）、不存在拒绝。
func TestSyncMenuCampuses(t *testing.T) {
	db, state := openFakeCampusDB(t, 1, 2)
	ctx := context.Background()
	if err := syncMenuCampuses(ctx, db, 5, []int64{1, 2, 1}); err != nil {
		t.Fatal(err)
	}
	if len(state.menuCampuses) != 2 || !state.menuCampuses[1] || !state.menuCampuses[2] {
		t.Fatalf("menuCampuses=%v, want {1,2}", state.menuCampuses)
	}
	if err := syncMenuCampuses(ctx, db, 5, []int64{}); err != nil {
		t.Fatal(err)
	}
	if len(state.menuCampuses) != 0 {
		t.Fatalf("menuCampuses=%v, want empty", state.menuCampuses)
	}
	if err := syncMenuCampuses(ctx, db, 5, []int64{99}); err == nil {
		t.Fatal("nonexistent campus must fail")
	}
}

// TestUserCampusAssignmentFromValues 验证 payload 存在性语义与解析校验。
func TestUserCampusAssignmentFromValues(t *testing.T) {
	if _, _, present, err := userCampusAssignmentFromValues(map[string]string{"realName": "张三"}); present || err != nil {
		t.Fatalf("absent fields present=%v err=%v, want false,nil", present, err)
	}
	ids, defaultID, present, err := userCampusAssignmentFromValues(map[string]string{"campusIds": "1,2", "defaultCampusId": "2"})
	if !present || err != nil || !slices.Equal(ids, []int64{1, 2}) || defaultID != 2 {
		t.Fatalf("ids=%v default=%d present=%v err=%v", ids, defaultID, present, err)
	}
	ids, defaultID, present, err = userCampusAssignmentFromValues(map[string]string{"campusIds": ""})
	if !present || err != nil || len(ids) != 0 || defaultID != 0 {
		t.Fatalf("clear ids=%v default=%d present=%v err=%v", ids, defaultID, present, err)
	}
	if _, _, _, err := userCampusAssignmentFromValues(map[string]string{"campusIds": "1,x"}); err == nil {
		t.Fatal("invalid campus id must fail")
	}
	if _, _, _, err := userCampusAssignmentFromValues(map[string]string{"defaultCampusId": "-1"}); err == nil {
		t.Fatal("negative default campus id must fail")
	}
}

// TestCampusScopeHelpers 验证集合规整与缺表错误识别（迁移未跑降级判定）。
func TestCampusScopeHelpers(t *testing.T) {
	if got := normalizeCampusIDs([]int64{0, 2, -1, 2, 1}); !slices.Equal(got, []int64{2, 1}) {
		t.Fatalf("normalizeCampusIDs=%v, want [2 1]", got)
	}
	if !isMissingTableError(&mysql.MySQLError{Number: 1146, Message: "Table 'emis_auth.user_campuses' doesn't exist"}) {
		t.Fatal("1146 must be missing table")
	}
	if isMissingTableError(errors.New("connection refused")) || isMissingTableError(nil) {
		t.Fatal("other errors must not be missing table")
	}
	ids, err := parseCampusIDList(" 1, 2,,1 ")
	if err != nil || !slices.Equal(ids, []int64{1, 2}) {
		t.Fatalf("parseCampusIDList=%v,%v", ids, err)
	}
}
