package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/documentapi"
	"emis-unified-go/internal/integration"
)

// TestBasicManagePrinterHasNoLocalContract 验证打印机配置没有可复用的本地表、模型和 REST。
func TestBasicManagePrinterHasNoLocalContract(t *testing.T) {
	blockedTables := []string{
		"create table if not exists printers",
		"create table if not exists printer_configs",
		"create table if not exists printer_configurations",
		"create table if not exists printer_settings",
		"create table if not exists basic_printers",
		"create table if not exists basic_manage_printers",
		"create table if not exists emis_printers",
		"create table if not exists emis_printer_configs",
	}
	err := filepath.Walk(filepath.Join("..", "..", "migrations"), func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".sql") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		sqlText := strings.ToLower(string(content))
		for _, blocked := range blockedTables {
			if strings.Contains(sqlText, blocked) {
				t.Fatalf("%s unexpectedly defines printer configuration table %s", path, blocked)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	routeSeed, err := os.ReadFile(filepath.Join("..", "..", "migrations", "002_emis_routes.sql"))
	if err != nil {
		t.Fatal(err)
	}
	routeText := string(routeSeed)
	for _, required := range []string{
		"menu_basic_manage_basic_manage_printer",
		"menu_manage_basic_basic_manage_printer",
		"src/views/menu-basic-manage/basic-manage-printer/index.vue",
		"src/views/menu-manage-basic/basic-manage-printer/index.vue",
	} {
		if !strings.Contains(routeText, required) {
			t.Fatalf("legacy printer route seed is missing %q", required)
		}
	}

	printMenu, err := os.ReadFile(filepath.Join("..", "..", "migrations", "099_basic_manage_form_template_print.sql"))
	if err != nil {
		t.Fatal(err)
	}
	printMenuText := strings.ToLower(string(printMenu))
	if strings.Contains(printMenuText, "printer") || strings.Contains(printMenuText, "basic-manage-printer") {
		t.Fatal("document print menu migration must not register printer configuration")
	}

	modelDir := filepath.Join("..", "model")
	modelEntries, err := os.ReadDir(modelDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range modelEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		content, readErr := os.ReadFile(filepath.Join(modelDir, entry.Name()))
		if readErr != nil {
			t.Fatal(readErr)
		}
		modelText := string(content)
		for _, blocked := range []string{"PrinterConfig", "PrinterConfiguration", "BASIC_PRINTER", "PRINTER_CONFIG"} {
			if strings.Contains(modelText, blocked) {
				t.Fatalf("%s unexpectedly defines printer configuration model %s", entry.Name(), blocked)
			}
		}
	}

	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", documentapi.New(nil, integration.Adapters{}, nil, nil).RegisterProjectRoutes)
	paths := make([]string, 0)
	if walkErr := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method != "" {
			paths = append(paths, route)
		}
		return nil
	}); walkErr != nil {
		t.Fatal(walkErr)
	}
	joined := strings.Join(paths, "\n")
	if !strings.Contains(joined, "/document-center/render-jobs") {
		t.Fatal("document print jobs must remain registered independently of printer configuration")
	}
	for _, blocked := range []string{
		"/printers",
		"/printer-configs",
		"/printer-configurations",
		"/printer-settings",
		"/basic-manage-printer",
		"/basic-manage/printers",
	} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("document center routes must not invent printer configuration path %s", blocked)
		}
	}

	openapi, err := os.ReadFile(filepath.Join("..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	openapiText := string(openapi)
	if !strings.Contains(openapiText, "/document-center/render-jobs") {
		t.Fatal("openapi must keep document render jobs as a print-task contract")
	}
	for _, blocked := range []string{
		"/printers",
		"/printer-configs",
		"/printer-configurations",
		"/printer-settings",
		"/basic-manage-printer",
		"BASIC_PRINTER",
		"PRINTER_CONFIG",
		"PrinterConfiguration",
	} {
		if strings.Contains(openapiText, blocked) {
			t.Fatalf("openapi must not invent printer configuration contract %s", blocked)
		}
	}
}
