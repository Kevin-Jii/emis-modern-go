package campusctx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestRequestedHeaderPriority 验证 X-Campus-ID 请求头优先于
// campusId/campus_id 参数，参数之间 campusId 优先。
func TestRequestedHeaderPriority(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?campusId=2&campus_id=3", nil)
	request.Header.Set(Header, "1")
	if got := Requested(request); got != "1" {
		t.Fatalf("header priority: got %q, want 1", got)
	}
	request = httptest.NewRequest(http.MethodGet, "/?campusId=2&campus_id=3", nil)
	if got := Requested(request); got != "2" {
		t.Fatalf("campusId priority: got %q, want 2", got)
	}
	request = httptest.NewRequest(http.MethodGet, "/?campus_id=3", nil)
	if got := Requested(request); got != "3" {
		t.Fatalf("campus_id compat: got %q, want 3", got)
	}
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("X-Campus-Id", " 4 ")
	if got := Requested(request); got != "4" {
		t.Fatalf("header case/space: got %q, want 4", got)
	}
	if got := Requested(httptest.NewRequest(http.MethodGet, "/", nil)); got != "" {
		t.Fatalf("undeclared: got %q, want empty", got)
	}
}

// TestResolve 验证归属校验口径：未声明取默认/首个、无归属不限、
// 非法与越界分别报错。
func TestResolve(t *testing.T) {
	cases := []struct {
		campusIDs []int64
		def       int64
		requested string
		want      int64
		wantErr   error
	}{
		{[]int64{1, 2}, 2, "", 2, nil},
		{[]int64{3, 4}, 0, "", 3, nil},
		{nil, 0, "", 0, nil},
		{[]int64{1, 2}, 1, "2", 2, nil},
		{[]int64{1, 2}, 1, "3", 0, ErrCampusForbidden},
		{[]int64{1, 2}, 1, "abc", 0, ErrInvalidCampusID},
		{[]int64{1, 2}, 1, "0", 0, ErrInvalidCampusID},
		{[]int64{1, 2}, 1, "-1", 0, ErrInvalidCampusID},
		{nil, 0, "9", 9, nil}, // 无归属不限
		{nil, 0, "x", 0, ErrInvalidCampusID},
	}
	for _, tc := range cases {
		got, err := Resolve(tc.campusIDs, tc.def, tc.requested)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Resolve(%v,%d,%q) err=%v, want %v", tc.campusIDs, tc.def, tc.requested, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("Resolve(%v,%d,%q)=%d,%v want %d", tc.campusIDs, tc.def, tc.requested, got, err, tc.want)
		}
	}
}

// TestAttachInjectsContext 验证 Attach 原地注入：handler 同一 r 的
// Context 带当前院区与汇总声明；校验失败不修改 r。
func TestAttachInjectsContext(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?campusId=2&summary=1", nil)
	request.Header.Set(Header, "1")
	scope, err := Attach(request, []int64{1, 2}, 2)
	if err != nil || scope.CampusID != 1 || !scope.Declared || !scope.SummaryRequested {
		t.Fatalf("scope=%+v err=%v, want campus 1 declared summary", scope, err)
	}
	if got, ok := FromContext(request.Context()); !ok || got != scope {
		t.Fatalf("context scope=%+v ok=%v, want %+v", got, ok, scope)
	}
	if CampusID(request.Context()) != 1 {
		t.Fatalf("CampusID=%d, want 1", CampusID(request.Context()))
	}

	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(Header, "3")
	if _, err := Attach(request, []int64{1, 2}, 1); !errors.Is(err, ErrCampusForbidden) {
		t.Fatalf("foreign campus err=%v, want forbidden", err)
	}
	if _, ok := FromContext(request.Context()); ok {
		t.Fatal("failed Attach must not inject context")
	}

	// 非法请求头不回退到合法参数。
	request = httptest.NewRequest(http.MethodGet, "/?campusId=1", nil)
	request.Header.Set(Header, "abc")
	if _, err := Attach(request, []int64{1}, 1); !errors.Is(err, ErrInvalidCampusID) {
		t.Fatalf("invalid header err=%v, want invalid", err)
	}
}

// TestSummaryRequested 验证汇总声明参数与真值口径。
func TestSummaryRequested(t *testing.T) {
	for _, target := range []string{"/?summary=1", "/?summary=true", "/?allCampus=1", "/?allCampus=YES", "/?all_campus=on"} {
		if !SummaryRequested(httptest.NewRequest(http.MethodGet, target, nil)) {
			t.Fatalf("%s should request summary", target)
		}
	}
	for _, target := range []string{"/", "/?summary=0", "/?summary=false", "/?allCampus=", "/?summary=2"} {
		if SummaryRequested(httptest.NewRequest(http.MethodGet, target, nil)) {
			t.Fatalf("%s must not request summary", target)
		}
	}
}

// TestFromContextNoContext 验证无上下文口径（调用方据此不收窄）。
func TestFromContextNoContext(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("background context must have no scope")
	}
	if _, ok := FromContext(nil); ok {
		t.Fatal("nil context must have no scope")
	}
	if CampusID(context.Background()) != 0 {
		t.Fatal("no context campus must be 0")
	}
	ctx := WithCampusID(nil, 5)
	if scope, ok := FromContext(ctx); !ok || scope.CampusID != 5 || !scope.Declared {
		t.Fatalf("WithCampusID scope=%+v ok=%v", scope, ok)
	}
}
