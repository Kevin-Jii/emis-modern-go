package triage

import (
	"testing"
	"time"

	"emis-unified-go/internal/model"
)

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

func TestBuildTimeoutRemindersAcceptsDateTimeWithTimezone(t *testing.T) {
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	timeout := 10
	reminders := BuildTimeoutReminders([]model.Patient{{EmgDepCod: "0", EmgDat: "2026-07-15T03:40:00Z"}}, []TimeoutRule{{TriageLevelCode: "0", TimeoutMinutes: &timeout}}, now)
	if len(reminders) != 1 || reminders[0].Outtime != 20 {
		t.Fatalf("expected timezone-aware timeout reminder, got %#v", reminders)
	}
}
