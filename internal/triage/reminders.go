// Package triage（分诊）提供分诊规则、群伤事件、协同成员和提醒业务编排能力。
//
// 文件名称：reminders.go
// 功能说明：实现提醒相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"sort"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

// TimeoutReminder 定义超时提醒使用的数据结构。
type TimeoutReminder struct {
	model.Patient
	Outtime        int `json:"outtime"`
	TimeoutMinutes int `json:"timeoutMinutes"`
}

// BuildTimeoutReminders 构建超时提醒，并保持调用方约定的输入、输出和错误边界。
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

// parsePatientTime 解析患者，并保持调用方约定的输入、输出和错误边界。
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
