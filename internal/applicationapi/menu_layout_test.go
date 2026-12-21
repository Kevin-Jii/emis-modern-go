package applicationapi

import (
	"testing"

	"emis-unified-go/internal/model"
)

func TestBusinessApplicationMenuLayoutValidation(t *testing.T) {
	page := model.BusinessApplicationMenu{
		NodeType: model.BusinessApplicationMenuNodePage, Key: "emergency-homepage-dashboard",
		Title: "急诊首页", Path: "/home/dashboard", ComponentKey: "emergency-homepage",
		IconKey: "monitor", Layout: "BIGSCREEN",
	}
	normalizeBusinessApplicationMenu(&page)
	if page.Layout != model.MenuLayoutBigscreen {
		t.Fatalf("layout not normalized: %#v", page)
	}
	if err := validateBusinessApplicationMenu(page, true); err != nil {
		t.Fatalf("bigscreen page rejected: %v", err)
	}
	page.Layout = "wide"
	normalizeBusinessApplicationMenu(&page)
	if err := validateBusinessApplicationMenu(page, true); err == nil {
		t.Fatal("invalid layout must be rejected")
	}
	directory := model.BusinessApplicationMenu{
		NodeType: model.BusinessApplicationMenuNodeDirectory, Key: "group",
		Title: "分组", IconKey: "folder", Layout: "fullscreen",
	}
	normalizeBusinessApplicationMenu(&directory)
	if err := validateBusinessApplicationMenu(directory, true); err == nil {
		t.Fatal("directory layout must stay standard")
	}
}
