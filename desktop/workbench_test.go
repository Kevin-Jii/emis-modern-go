package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo/ui"
)

func testProjects(count int) []api.Project {
	projects := make([]api.Project, count)
	for i := range projects {
		projects[i] = api.Project{ID: int64(i + 1), Name: fmt.Sprintf("项目%02d", i+1), BaseURL: "https://business.example", Enabled: true}
	}
	return projects
}

func TestProjectSlotsMatchPortalPriority(t *testing.T) {
	slots := projectSlots(testProjects(3), 0)
	if slots[1] == nil || slots[1].ID != 1 || slots[6] == nil || slots[6].ID != 2 || slots[5] == nil || slots[5].ID != 3 {
		t.Fatalf("项目优先槽位错误: %#v", slots)
	}
	if projectPageCount(0) != 1 || projectPageCount(8) != 1 || projectPageCount(9) != 2 {
		t.Fatal("项目分页数量错误")
	}
}

func TestWorkbenchPaginationAndProjectLaunch(t *testing.T) {
	opener := &fakeOpener{}
	a := &app{
		screen: screenWorkbench, token: "token", opener: opener,
		user: api.User{RealName: "管理员", EmployeeNo: "A001"}, projects: testProjects(9),
	}
	tt := ui.NewTester(a.view, 1440, 900)
	if !tt.HasText("1  /  2") || !tt.HasText("项目01") || tt.HasText("项目09") {
		t.Fatalf("第一页内容错误: %q", tt.Texts())
	}
	if err := tt.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	if a.projectPage != 1 || !tt.HasText("项目09") || !tt.HasText("2  /  2") {
		t.Fatalf("第二页内容错误: page=%d texts=%q", a.projectPage, tt.Texts())
	}
	if err := tt.Click("项目09"); err != nil {
		t.Fatal(err)
	}
	if opener.target == "" {
		t.Fatal("点击项目未调用系统浏览器")
	}
}

func imagePixelDifference(expected, actual image.Image) (changed, maxDelta int) {
	if expected.Bounds() != actual.Bounds() {
		return expected.Bounds().Dx() * expected.Bounds().Dy(), 255
	}
	for y := expected.Bounds().Min.Y; y < expected.Bounds().Max.Y; y++ {
		for x := expected.Bounds().Min.X; x < expected.Bounds().Max.X; x++ {
			er, eg, eb, ea := expected.At(x, y).RGBA()
			ar, ag, ab, aa := actual.At(x, y).RGBA()
			delta := 0
			for _, pair := range [][2]uint32{{er, ar}, {eg, ag}, {eb, ab}, {ea, aa}} {
				d := int(pair[0]>>8) - int(pair[1]>>8)
				if d < 0 {
					d = -d
				}
				if d > delta {
					delta = d
				}
			}
			if delta > 0 {
				changed++
				if delta > maxDelta {
					maxDelta = delta
				}
			}
		}
	}
	return changed, maxDelta
}

func TestVisualBaselines(t *testing.T) {
	fixedTime := func() time.Time { return time.Date(2026, 11, 13, 18, 48, 0, 0, time.Local) }
	login := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{username: "admin"})
	login.showLogin("")
	menus := []api.PortalMenuGroup{
		{Key: "assets", Name: "平台资产", Items: []api.PortalMenu{{ID: 1, Name: "项目管理", Path: "/projects"}, {ID: 2, Name: "院区管理", Path: "/campuses"}}},
		{Key: "governance", Name: "权限治理", Items: []api.PortalMenu{{ID: 3, Name: "用户管理", Path: "/users"}, {ID: 4, Name: "角色管理", Path: "/roles"}}},
	}
	workbench := &app{screen: screenWorkbench, token: "token", opener: &fakeOpener{}, now: fixedTime, user: api.User{RealName: "管理员", EmployeeNo: "A001"}, projects: testProjects(6), menuGroups: menus}
	cases := []struct {
		name          string
		width, height int
		app           *app
	}{
		{"login-1440x900.png", 1440, 900, login},
		{"workbench-1440x900.png", 1440, 900, workbench},
		{"login-1024x768.png", 1024, 768, login},
		{"workbench-1024x768.png", 1024, 768, workbench},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(tc.app.view, tc.width, tc.height)
			// 品牌位图首次进入渲染树后再推进一帧，确保 golden 不受纹理上传时序影响。
			tt.Frame()
			path := filepath.Join("testdata", tc.name)
			if os.Getenv("UPDATE_VISUAL_BASELINES") == "1" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				file, err := os.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, tt.Image()); err != nil {
					file.Close()
					t.Fatal(err)
				}
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
			}
			golden, err := os.ReadFile(path)
			if err != nil || len(golden) < 1000 {
				t.Fatalf("视觉基线缺失或无效: %s (%v)", path, err)
			}
			var actual bytes.Buffer
			image := tt.Image()
			if err := png.Encode(&actual, image); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(actual.Bytes(), golden) {
				expected, err := png.Decode(bytes.NewReader(golden))
				if err != nil {
					t.Fatal(err)
				}
				changed, maxDelta := imagePixelDifference(expected, image)
				// MyGo 位图缩放偶尔在边缘产生不超过 8 个抗锯齿像素差；除此之外保持严格阈值。
				if changed > 64 || (changed > 8 && maxDelta > 3) {
					t.Fatalf("视觉与基线不一致（变化像素=%d，最大色差=%d）；确认变更后运行 UPDATE_VISUAL_BASELINES=1 go test ./...", changed, maxDelta)
				}
			}
		})
	}
}
