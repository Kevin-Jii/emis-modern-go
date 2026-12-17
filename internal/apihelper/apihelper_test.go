package apihelper

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/model"
)

func TestPositiveVariantsKeepSemantics(t *testing.T) {
	if _, err := PositiveIntWithDefault(" 5", 1); err == nil {
		t.Fatal("PositiveIntWithDefault 不应去空白")
	}
	if value, err := PositiveIntWithDefaultTrimmed(" 5 ", 1); err != nil || value != 5 {
		t.Fatalf("Trimmed = %d, %v", value, err)
	}
	if _, err := PositivePathID(" 5"); err == nil {
		t.Fatal("PositivePathID 不应去空白")
	}
	if value, err := PositivePathIDTrimmed(" 5 "); err != nil || value != 5 {
		t.Fatalf("PositivePathIDTrimmed = %d, %v", value, err)
	}
}

func TestPageQueryVariants(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?pageNum=2&pageSize=500", nil)
	if _, size, err := PageQuery(req, 20); err != nil || size != 500 {
		t.Fatalf("PageQuery size = %d, %v", size, err)
	}
	if _, size, err := PageQueryCapped(req, 20); err != nil || size != 100 {
		t.Fatalf("PageQueryCapped size = %d, %v", size, err)
	}
}

func TestRequiredVersionWithIfMatch(t *testing.T) {
	req := httptest.NewRequest(http.MethodPut, "/", nil)
	req.Header.Set("If-Match", "7")
	if value, err := RequiredVersionWithIfMatch(req); err != nil || value != 7 {
		t.Fatalf("RequiredVersionWithIfMatch = %d, %v", value, err)
	}
	if _, err := RequiredVersion(req); err == nil {
		t.Fatal("RequiredVersion 不应读 If-Match")
	}
}

func TestUserCanAccessProject(t *testing.T) {
	user := model.User{ProjectRoles: map[int64][]string{3: {"doctor"}}}
	if !UserCanAccessProject(user, 3) || UserCanAccessProject(user, 4) {
		t.Fatal("项目访问判定错误")
	}
}
