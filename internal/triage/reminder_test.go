// Package triage（分诊）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：reminder_test.go
// 功能说明：验证提醒的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"testing"
	"time"

	"emis-unified-go/internal/model"
)

// TestBuildTimeoutRemindersUsesLevelRulesAndSkipsResolvedPatients 验证超时提醒规则患者的预期行为、异常边界和回归约束。
func TestBuildTimeoutRemindersUsesLevelRulesAndSkipsResolvedPatients(t *testing.T) {
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.Local)
	timeout := 20
	patients := []model.Patient{
		{EmgSeq: 1, EmgDepCod: "1", EmgDat: "2026-07-15 11:30:00"},
		{EmgSeq: 2, EmgDepCod: "1", EmgDat: "2026-07-15 11:50:00"},
		{EmgSeq: 3, EmgDepCod: "1", EmgDat: "2026-07-15 11:00:00", CstDspCod: "DISCHARGED"},
		{EmgSeq: 4, EmgDepCod: "9", EmgDat: "2026-07-15 10:00:00"},
	}
	reminders := BuildTimeoutReminders(patients, []TimeoutRule{{TriageLevelCode: "1", TimeoutMinutes: &timeout}}, now)
	if len(reminders) != 1 || reminders[0].EmgSeq != 1 || reminders[0].Outtime != 30 || reminders[0].TimeoutMinutes != timeout {
		t.Fatalf("unexpected timeout reminders: %#v", reminders)
	}
}

// TestBuildTimeoutRemindersAcceptsDateTimeWithTimezone 验证超时提醒日期的预期行为、异常边界和回归约束。
func TestBuildTimeoutRemindersAcceptsDateTimeWithTimezone(t *testing.T) {
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	timeout := 10
	reminders := BuildTimeoutReminders([]model.Patient{{EmgDepCod: "0", EmgDat: "2026-07-15T03:40:00Z"}}, []TimeoutRule{{TriageLevelCode: "0", TimeoutMinutes: &timeout}}, now)
	if len(reminders) != 1 || reminders[0].Outtime != 20 {
		t.Fatalf("expected timezone-aware timeout reminder, got %#v", reminders)
	}
}
