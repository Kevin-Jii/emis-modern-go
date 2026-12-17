// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：consultation_registration_test.go
// 功能说明：验证会诊登记的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestConsultationRegistrationWhereCombinesProjectEmployeeAndPatientScope 验证会诊登记筛选条件员工患者数据范围的预期行为、异常边界和回归约束。
func TestConsultationRegistrationWhereCombinesProjectEmployeeAndPatientScope(t *testing.T) {
	user := model.User{ID: 7, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}}},
	}}
	where, args := consultationRegistrationWhere(12, user, "N001")
	joined := strings.Join(where, " AND ")
	for _, required := range []string{
		"cr.project_id=?", "cr.status='ACTIVE'", "cr.consultant_employee_no=?",
		"owner_user_id = ?", "department_id IN (?,?)",
	} {
		if !strings.Contains(joined, required) {
			t.Fatalf("missing scoped clause %q in %s", required, joined)
		}
	}
	if len(args) != 5 || args[0] != int64(12) || args[1] != "N001" || args[2] != int64(7) {
		t.Fatalf("unexpected scoped arguments: %#v", args)
	}
}

// TestConsultationRegistrationMigrationDefinesRealPatientBackedQueue 验证会诊登记数据库迁移患者的预期行为、异常边界和回归约束。
func TestConsultationRegistrationMigrationDefinesRealPatientBackedQueue(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "048_consultation_registration.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS consultation_registrations",
		"FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq)",
		"consultant_employee_no", "sign_state", "source_system", "version BIGINT NOT NULL DEFAULT 1",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
	if strings.Contains(text, "INSERT INTO consultation_registrations") {
		t.Fatal("consultation migration must not seed fabricated clinical rows")
	}
	source, err := os.ReadFile("consultation_registration.go")
	if err != nil {
		t.Fatal(err)
	}
	implementation := string(source)
	for _, required := range []string{"BeginTx", "FOR UPDATE", "version=version+1", "writeConsultationRegistrationAudit(ctx, tx", "tx.Commit"} {
		if !strings.Contains(implementation, required) {
			t.Fatalf("sign implementation is missing transactional invariant %q", required)
		}
	}
}

// TestConsultationRegistrationMigrationSeedsPermissionBoundary 验证会诊登记数据库迁移权限的预期行为、异常边界和回归约束。
func TestConsultationRegistrationMigrationSeedsPermissionBoundary(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "020_seed_consultation_registration_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{"consultationReg", "NOT_MENU_CONSULTATION_REG", "not-menu-consultation-reg/index.vue", "2001705"} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
}
