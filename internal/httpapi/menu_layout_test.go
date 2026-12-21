package httpapi

import (
	"net/url"
	"testing"

	"emis-unified-go/internal/model"
)

func TestMenuLayoutPayloadAndLegacyRoutes(t *testing.T) {
	menu := menuFromPayload(url.Values{"menuName": {"急诊首页"}, "layout": {"bigscreen"}})
	if menu.Layout != model.MenuLayoutBigscreen {
		t.Fatalf("payload layout lost: %#v", menu)
	}
	routes := buildLegacyMenus([]model.Menu{
		{ID: 1, Name: "急诊首页", Path: "home/dashboard", Component: "emergency-homepage", MenuType: "C", Layout: "bigscreen"},
		{ID: 2, Name: "预检登记", Path: "pre-triage/register", Component: "pre-triage-registration", MenuType: "C", Layout: "fullscreen"},
		{ID: 3, Name: "患者列表", Path: "pre-triage/patients", Component: "pre-triage-patients", MenuType: "C"},
		{ID: 4, Name: "脏数据", Path: "x", Component: "x", MenuType: "C", Layout: "wide"},
	})
	want := []string{"bigscreen", "fullscreen", "standard", "standard"}
	if len(routes) != len(want) {
		t.Fatalf("routes=%#v", routes)
	}
	for i, layout := range want {
		if routes[i]["layout"] != layout {
			t.Fatalf("route %d layout=%v want %s", i, routes[i]["layout"], layout)
		}
		meta, ok := routes[i]["meta"].(map[string]any)
		if !ok || meta["layout"] != layout {
			t.Fatalf("route %d meta layout missing: %#v", i, routes[i])
		}
	}
}
