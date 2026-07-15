package triage

import (
	"sort"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

// TimeoutReminder is a patient who has exceeded the configured wait threshold
// for its triage level and has not yet been given an outcome.
type TimeoutReminder struct {
	model.Patient
	Outtime        int `json:"outtime"`
	TimeoutMinutes int `json:"timeoutMinutes"`
}

// BuildTimeoutReminders computes reminders from normalized patient rows and
// project-wide rules. Invalid timestamps and unconfigured levels are skipped.
func BuildTimeoutReminders(patients []model.Patient, rules []TimeoutRule, now time.Time) []TimeoutReminder {
	ruleByLevel := make(map[string]int, len(rules))
	for _, rule := range rules {
		if rule.TimeoutMinutes != nil && *rule.TimeoutMinutes > 0 {
			ruleByLevel[rule.TriageLevelCode] = *rule.TimeoutMinutes
		}
	}

	reminders := make([]TimeoutReminder, 0)
	for _, patient := range patients {
		if strings.TrimSpace(patient.CstDspCod) != "" || strings.TrimSpace(patient.SqlDat) != "" {
			continue
		}
		timeoutMinutes, ok := ruleByLevel[patient.EmgDepCod]
		if !ok {
			continue
		}
		startedAt, ok := parsePatientTime(patient.EmgDat, now.Location())
		if !ok {
			continue
		}
		outtime := int(now.Sub(startedAt).Minutes())
		if outtime < timeoutMinutes {
			continue
		}
		reminders = append(reminders, TimeoutReminder{
			Patient:        patient,
			Outtime:        outtime,
			TimeoutMinutes: timeoutMinutes,
		})
	}

	sort.SliceStable(reminders, func(i, j int) bool {
		if reminders[i].Outtime != reminders[j].Outtime {
			return reminders[i].Outtime > reminders[j].Outtime
		}
		return reminders[i].EmgDat < reminders[j].EmgDat
	})
	return reminders
}

func parsePatientTime(value string, location *time.Location) (time.Time, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	} {
		parsed, err := time.ParseInLocation(layout, value, location)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
