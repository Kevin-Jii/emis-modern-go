// Package triageapi（分诊接口）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：triage_reminders_test.go
// 功能说明：验证候诊超时提醒在缺少确认持久化契约时保持只读列表，不注册推断写接口。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-12-20 21:41:00 +0000
package triageapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// TestTimeoutReminderListRoutesStayReadOnly 验证候诊超时提醒只注册已有只读列表路由。
func TestTimeoutReminderListRoutesStayReadOnly(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)

	foundList := map[string]bool{}
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.Contains(route, "outtimelist") || strings.Contains(route, "timeout-reminder") {
			foundList[method+" "+route] = true
			if method != http.MethodGet {
				t.Errorf("timeout reminder route must stay read-only: %s %s", method, route)
			}
		}
		for _, blocked := range []string{
			"timeout-reminder-confirm",
			"timeout-reminders/confirm",
			"outtimeconfirm",
			"outtime-confirm",
		} {
			if strings.Contains(route, blocked) {
				t.Errorf("timeout reminder routes must not invent confirm path %s", route)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"GET /api/v1/projects/{projectId}/pre-triage/outtimelist",
		"GET /api/v1/projects/{projectId}/triage-room/outtimelist",
	} {
		if !foundList[required] {
			t.Fatalf("missing timeout reminder list route %s", required)
		}
	}
}

// TestTimeoutReminderConfirmHasNoPersistenceContract 验证患者表、超时规则表和 OpenAPI 都没有提醒确认契约。
func TestTimeoutReminderConfirmHasNoPersistenceContract(t *testing.T) {
	migrationRoot := filepath.Join("..", "..", "migrations")
	var patientsSQL strings.Builder
	var timeoutRulesSQL strings.Builder
	err := filepath.Walk(migrationRoot, func(path string, info os.FileInfo, walkErr error) error {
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
		patientsSQL.WriteString(sqlStatementsForTable(sqlText, "patients"))
		timeoutRulesSQL.WriteString(sqlStatementsForTable(sqlText, "triage_timeout_rules"))
		for _, blockedTable := range []string{
			"triage_timeout_reminder_confirm",
			"triage_timeout_reminders",
			"timeout_reminder_confirmations",
		} {
			if strings.Contains(sqlText, "create table") && strings.Contains(sqlText, blockedTable) {
				t.Fatalf("migration %s invents reminder confirmation table %s", path, blockedTable)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	patientsText := patientsSQL.String()
	if !strings.Contains(patientsText, "create table if not exists patients") && !strings.Contains(patientsText, "create table patients") {
		t.Fatal("patients schema was not found in reviewed migrations")
	}
	for _, blocked := range []string{
		"reminder_confirm",
		"timeout_confirm",
		"timeout_reminder",
		"acknowledged_at",
		"ack_reminder",
	} {
		if strings.Contains(patientsText, blocked) {
			t.Fatalf("patients schema must not invent reminder confirmation field %s", blocked)
		}
	}

	timeoutRulesText := timeoutRulesSQL.String()
	if !strings.Contains(timeoutRulesText, "triage_timeout_rules") {
		t.Fatal("triage_timeout_rules schema was not found")
	}
	for _, blocked := range []string{"confirm", "acknowledged", "reminder_status"} {
		if strings.Contains(timeoutRulesText, blocked) {
			t.Fatalf("triage_timeout_rules must stay a threshold table, found %s", blocked)
		}
	}

	openapi, err := os.ReadFile(filepath.Join("..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	openapiText := string(openapi)
	for _, required := range []string{
		"/v1/projects/{projectId}/pre-triage/outtimelist:",
		"/v1/projects/{projectId}/triage-room/outtimelist:",
	} {
		if !strings.Contains(openapiText, required) {
			t.Fatalf("openapi is missing timeout reminder list path %s", required)
		}
	}
	for _, blocked := range []string{
		"/triage/timeout-reminders/{emgSeq}/confirmation",
		"/triage/timeout-reminders/confirm",
		"/pre-triage/outtimeconfirm",
	} {
		if strings.Contains(openapiText, blocked) {
			t.Fatalf("openapi must not invent reminder confirmation path %s", blocked)
		}
	}
}

func sqlStatementsForTable(sqlText, table string) string {
	var matched strings.Builder
	for _, statement := range strings.Split(sqlText, ";") {
		trimmed := strings.TrimSpace(statement)
		if trimmed == "" {
			continue
		}
		createsTable := strings.Contains(trimmed, "create table") &&
			(strings.Contains(trimmed, "exists "+table) ||
				strings.Contains(trimmed, "table "+table+" ") ||
				strings.Contains(trimmed, "table "+table+"(") ||
				strings.Contains(trimmed, "table "+table+"\n"))
		altersTable := strings.Contains(trimmed, "alter table "+table)
		if createsTable || altersTable {
			matched.WriteString(trimmed)
			matched.WriteByte('\n')
		}
	}
	return matched.String()
}
