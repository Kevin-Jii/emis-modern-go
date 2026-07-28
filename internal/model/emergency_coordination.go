// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：emergency_coordination.go
// 功能说明：定义急诊协同相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type EmergencyCoordinationKind string

const (
	EmergencyKindPatientFlow   EmergencyCoordinationKind = "PATIENT_FLOW"
	EmergencyKindTriageQueue   EmergencyCoordinationKind = "TRIAGE_QUEUE"
	EmergencyKindGreenPathway  EmergencyCoordinationKind = "GREEN_PATHWAY"
	EmergencyKindCriticalValue EmergencyCoordinationKind = "CRITICAL_VALUE"
	EmergencyKindResuscitation EmergencyCoordinationKind = "RESUSCITATION"
	EmergencyKindDisposition   EmergencyCoordinationKind = "DISPOSITION"
)

const (
	EmergencyFlowModule          = "EMERGENCY_FLOW"
	EmergencyTriageQueueModule   = "EMERGENCY_TRIAGE_QUEUE"
	EmergencyPathwayModule       = "EMERGENCY_PATHWAY"
	EmergencyCriticalValueModule = "EMERGENCY_CRITICAL_VALUE"
	EmergencyResuscitationModule = "EMERGENCY_RESUSCITATION"
	EmergencyDispositionModule   = "EMERGENCY_DISPOSITION"
)

var emergencyResourceKinds = map[string]EmergencyCoordinationKind{
	"patient-flows":   EmergencyKindPatientFlow,
	"triage-queue":    EmergencyKindTriageQueue,
	"green-pathways":  EmergencyKindGreenPathway,
	"critical-values": EmergencyKindCriticalValue,
	"resuscitations":  EmergencyKindResuscitation,
	"dispositions":    EmergencyKindDisposition,
}

var emergencyKindModules = map[EmergencyCoordinationKind]string{
	EmergencyKindPatientFlow:   EmergencyFlowModule,
	EmergencyKindTriageQueue:   EmergencyTriageQueueModule,
	EmergencyKindGreenPathway:  EmergencyPathwayModule,
	EmergencyKindCriticalValue: EmergencyCriticalValueModule,
	EmergencyKindResuscitation: EmergencyResuscitationModule,
	EmergencyKindDisposition:   EmergencyDispositionModule,
}

var emergencyInitialStatuses = map[EmergencyCoordinationKind]string{
	EmergencyKindPatientFlow:   "WAITING",
	EmergencyKindTriageQueue:   "WAITING",
	EmergencyKindGreenPathway:  "ACTIVE",
	EmergencyKindCriticalValue: "NEW",
	EmergencyKindResuscitation: "ACTIVE",
	EmergencyKindDisposition:   "PENDING",
}

var emergencyStatusTransitions = map[EmergencyCoordinationKind]map[string]map[string]bool{
	EmergencyKindPatientFlow: transitionMap(map[string][]string{
		"WAITING":          {"CONSULTING", "RESUSCITATION", "OBSERVATION", "CANCELLED"},
		"CONSULTING":       {"RESUSCITATION", "OBSERVATION", "ADMIT_PENDING", "TRANSFER_PENDING", "DISCHARGED"},
		"RESUSCITATION":    {"CONSULTING", "OBSERVATION", "ADMIT_PENDING", "TRANSFER_PENDING", "CLOSED"},
		"OBSERVATION":      {"CONSULTING", "ADMIT_PENDING", "TRANSFER_PENDING", "DISCHARGED"},
		"ADMIT_PENDING":    {"ADMITTED", "OBSERVATION", "CANCELLED"},
		"TRANSFER_PENDING": {"TRANSFERRED", "OBSERVATION", "CANCELLED"},
	}),
	EmergencyKindTriageQueue: transitionMap(map[string][]string{
		"WAITING":           {"CALLED", "REASSESS_REQUIRED", "CANCELLED"},
		"CALLED":            {"IN_SERVICE", "PASSED", "WAITING", "REASSESS_REQUIRED"},
		"PASSED":            {"WAITING", "CALLED", "CANCELLED"},
		"REASSESS_REQUIRED": {"WAITING", "CALLED", "CANCELLED"},
		"IN_SERVICE":        {"COMPLETED", "REASSESS_REQUIRED"},
	}),
	EmergencyKindGreenPathway: transitionMap(map[string][]string{
		"ACTIVE": {"PAUSED", "COMPLETED", "CANCELLED"},
		"PAUSED": {"ACTIVE", "COMPLETED", "CANCELLED"},
	}),
	EmergencyKindCriticalValue: transitionMap(map[string][]string{
		"NEW":          {"NOTIFIED", "ACKNOWLEDGED", "ESCALATED", "CANCELLED"},
		"NOTIFIED":     {"ACKNOWLEDGED", "ESCALATED", "CANCELLED"},
		"ESCALATED":    {"ACKNOWLEDGED", "PROCESSING", "CANCELLED"},
		"ACKNOWLEDGED": {"PROCESSING", "RESOLVED"},
		"PROCESSING":   {"RESOLVED", "ESCALATED"},
	}),
	EmergencyKindResuscitation: transitionMap(map[string][]string{
		"ACTIVE":      {"STABILIZED", "TRANSFERRED", "TERMINATED"},
		"STABILIZED":  {"ACTIVE", "TRANSFERRED", "CLOSED"},
		"TRANSFERRED": {"CLOSED"},
		"TERMINATED":  {"CLOSED"},
	}),
	EmergencyKindDisposition: transitionMap(map[string][]string{
		"PENDING":    {"ACCEPTED", "REJECTED", "CANCELLED"},
		"ACCEPTED":   {"IN_TRANSIT", "COMPLETED", "CANCELLED"},
		"IN_TRANSIT": {"COMPLETED", "CANCELLED"},
		"REJECTED":   {"PENDING", "CANCELLED"},
	}),
}

var emergencyTerminalStatuses = map[string]bool{
	"ADMITTED": true, "TRANSFERRED": true, "DISCHARGED": true, "COMPLETED": true,
	"RESOLVED": true, "TERMINATED": true, "CLOSED": true, "CANCELLED": true,
}

type EmergencyCoordinationRecord struct {
	ID             int64                     `json:"recordId"`
	ProjectID      int64                     `json:"projectId"`
	Kind           EmergencyCoordinationKind `json:"kind"`
	RecordCode     string                    `json:"recordCode"`
	EmgSeq         int64                     `json:"emgSeq"`
	PatientName    string                    `json:"patientName"`
	VisitCard      string                    `json:"visitCard"`
	Title          string                    `json:"title"`
	Status         string                    `json:"status"`
	Priority       int                       `json:"priority"`
	CurrentNode    string                    `json:"currentNode"`
	Location       string                    `json:"location"`
	AssignedUserID int64                     `json:"assignedUserId,omitempty"`
	AssignedName   string                    `json:"assignedName,omitempty"`
	DepartmentID   int64                     `json:"departmentId"`
	OwnerUserID    int64                     `json:"ownerUserId"`
	DueAt          string                    `json:"dueAt,omitempty"`
	OccurredAt     string                    `json:"occurredAt"`
	ClosedAt       string                    `json:"closedAt,omitempty"`
	Details        map[string]any            `json:"details"`
	Version        int64                     `json:"version"`
	CreatedAt      string                    `json:"createdAt"`
	UpdatedAt      string                    `json:"updatedAt"`
}

type EmergencyCoordinationEvent struct {
	ID         int64          `json:"eventId"`
	ProjectID  int64          `json:"projectId"`
	RecordID   int64          `json:"recordId"`
	EventType  string         `json:"eventType"`
	FromStatus string         `json:"fromStatus,omitempty"`
	ToStatus   string         `json:"toStatus,omitempty"`
	Node       string         `json:"node,omitempty"`
	Note       string         `json:"note,omitempty"`
	Details    map[string]any `json:"details"`
	ActorID    int64          `json:"actorId"`
	ActorName  string         `json:"actorName"`
	EventAt    string         `json:"eventAt"`
	CreatedAt  string         `json:"createdAt"`
}

type EmergencyCoordinationRecordInput struct {
	EmgSeq         int64          `json:"emgSeq"`
	RecordCode     string         `json:"recordCode,omitempty"`
	Title          string         `json:"title"`
	Priority       int            `json:"priority"`
	CurrentNode    string         `json:"currentNode,omitempty"`
	Location       string         `json:"location,omitempty"`
	AssignedUserID int64          `json:"assignedUserId,omitempty"`
	DueAt          string         `json:"dueAt,omitempty"`
	OccurredAt     string         `json:"occurredAt,omitempty"`
	Details        map[string]any `json:"details,omitempty"`
}

type EmergencyCoordinationUpdateInput struct {
	Title          string         `json:"title"`
	Priority       int            `json:"priority"`
	CurrentNode    string         `json:"currentNode,omitempty"`
	Location       string         `json:"location,omitempty"`
	AssignedUserID int64          `json:"assignedUserId,omitempty"`
	DueAt          string         `json:"dueAt,omitempty"`
	Details        map[string]any `json:"details,omitempty"`
	Version        int64          `json:"version"`
}

type EmergencyCoordinationTransitionInput struct {
	TargetStatus string         `json:"targetStatus"`
	CurrentNode  string         `json:"currentNode,omitempty"`
	EventType    string         `json:"eventType,omitempty"`
	Note         string         `json:"note,omitempty"`
	EventAt      string         `json:"eventAt,omitempty"`
	Details      map[string]any `json:"details,omitempty"`
	Version      int64          `json:"version"`
}

type EmergencyCoordinationEventInput struct {
	EventType string         `json:"eventType"`
	Node      string         `json:"node,omitempty"`
	Note      string         `json:"note,omitempty"`
	EventAt   string         `json:"eventAt,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	Version   int64          `json:"version"`
}

type EmergencyCoordinationQuery struct {
	EmgSeq   int64
	Status   string
	Priority int
	Keyword  string
	PageNum  int
	PageSize int
}

type EmergencyCoordinationPage struct {
	Rows     []EmergencyCoordinationRecord `json:"rows"`
	Total    int                           `json:"total"`
	PageNum  int                           `json:"pageNum"`
	PageSize int                           `json:"pageSize"`
}

type EmergencyCoordinationSummaryItem struct {
	Kind    EmergencyCoordinationKind `json:"kind"`
	Status  string                    `json:"status"`
	Count   int                       `json:"count"`
	Overdue int                       `json:"overdue"`
}

type EmergencyCoordinationAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// EmergencyKindForResource 执行急诊资源，并保持调用方约定的输入、输出和错误边界。
func EmergencyKindForResource(resource string) (EmergencyCoordinationKind, bool) {
	kind, ok := emergencyResourceKinds[strings.ToLower(strings.TrimSpace(resource))]
	return kind, ok
}

// EmergencyModuleForKind 执行急诊模块，并保持调用方约定的输入、输出和错误边界。
func EmergencyModuleForKind(kind EmergencyCoordinationKind) (string, bool) {
	module, ok := emergencyKindModules[kind]
	return module, ok
}

// EmergencyInitialStatus 执行急诊状态，并保持调用方约定的输入、输出和错误边界。
func EmergencyInitialStatus(kind EmergencyCoordinationKind) string {
	return emergencyInitialStatuses[kind]
}

// EmergencyStatusTransitionAllowed 执行急诊状态，并保持调用方约定的输入、输出和错误边界。
func EmergencyStatusTransitionAllowed(kind EmergencyCoordinationKind, from, to string) bool {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	return emergencyStatusTransitions[kind][from][to]
}

// EmergencyStatusIsTerminal 执行急诊状态，并保持调用方约定的输入、输出和错误边界。
func EmergencyStatusIsTerminal(status string) bool {
	return emergencyTerminalStatuses[strings.ToUpper(strings.TrimSpace(status))]
}

// EmergencyStatusValid 执行急诊状态，并保持调用方约定的输入、输出和错误边界。
func EmergencyStatusValid(kind EmergencyCoordinationKind, status string) bool {
	status = strings.ToUpper(strings.TrimSpace(status))
	if status == EmergencyInitialStatus(kind) {
		return true
	}
	transitions, ok := emergencyStatusTransitions[kind]
	if !ok {
		return false
	}
	if _, ok := transitions[status]; ok {
		return true
	}
	for _, targets := range transitions {
		if targets[status] {
			return true
		}
	}
	return false
}

// NormalizeEmergencyRecordInput 归一化急诊记录输入，并保持调用方约定的输入、输出和错误边界。
func NormalizeEmergencyRecordInput(input *EmergencyCoordinationRecordInput) error {
	input.RecordCode = strings.ToUpper(strings.TrimSpace(input.RecordCode))
	input.Title = strings.TrimSpace(input.Title)
	input.CurrentNode = strings.TrimSpace(input.CurrentNode)
	input.Location = strings.TrimSpace(input.Location)
	if len(input.RecordCode) > 80 {
		return errors.New("recordCode must not exceed 80 characters")
	}
	if input.Priority == 0 {
		input.Priority = 3
	}
	var err error
	input.DueAt, err = NormalizeEmergencyTimestamp(input.DueAt)
	if err != nil {
		return fmt.Errorf("dueAt: %w", err)
	}
	input.OccurredAt, err = NormalizeEmergencyTimestamp(input.OccurredAt)
	if err != nil {
		return fmt.Errorf("occurredAt: %w", err)
	}
	if input.OccurredAt == "" {
		input.OccurredAt = time.Now().Format("2006-01-02 15:04:05")
	}
	return validateEmergencyRecordFields(input.EmgSeq, input.Title, input.Priority, input.CurrentNode, input.Location, input.AssignedUserID)
}

// NormalizeEmergencyUpdateInput 归一化急诊更新输入，并保持调用方约定的输入、输出和错误边界。
func NormalizeEmergencyUpdateInput(input *EmergencyCoordinationUpdateInput) error {
	input.Title = strings.TrimSpace(input.Title)
	input.CurrentNode = strings.TrimSpace(input.CurrentNode)
	input.Location = strings.TrimSpace(input.Location)
	var err error
	input.DueAt, err = NormalizeEmergencyTimestamp(input.DueAt)
	if err != nil {
		return fmt.Errorf("dueAt: %w", err)
	}
	if input.Version <= 0 {
		return errors.New("version must be positive")
	}
	return validateEmergencyRecordFields(1, input.Title, input.Priority, input.CurrentNode, input.Location, input.AssignedUserID)
}

// NormalizeEmergencyTransitionInput 归一化急诊输入，并保持调用方约定的输入、输出和错误边界。
func NormalizeEmergencyTransitionInput(kind EmergencyCoordinationKind, currentStatus string, input *EmergencyCoordinationTransitionInput) error {
	input.TargetStatus = strings.ToUpper(strings.TrimSpace(input.TargetStatus))
	input.CurrentNode = strings.TrimSpace(input.CurrentNode)
	input.EventType = strings.ToUpper(strings.TrimSpace(input.EventType))
	input.Note = strings.TrimSpace(input.Note)
	if input.EventType == "" {
		input.EventType = "STATUS_CHANGED"
	}
	var err error
	input.EventAt, err = NormalizeEmergencyTimestamp(input.EventAt)
	if err != nil {
		return fmt.Errorf("eventAt: %w", err)
	}
	if input.EventAt == "" {
		input.EventAt = time.Now().Format("2006-01-02 15:04:05")
	}
	if input.Version <= 0 {
		return errors.New("version must be positive")
	}
	if !EmergencyStatusTransitionAllowed(kind, currentStatus, input.TargetStatus) {
		return fmt.Errorf("transition from %s to %s is not allowed", currentStatus, input.TargetStatus)
	}
	return validateEmergencyEventFields(input.EventType, input.CurrentNode, input.Note)
}

// NormalizeEmergencyEventInput 归一化急诊事件输入，并保持调用方约定的输入、输出和错误边界。
func NormalizeEmergencyEventInput(input *EmergencyCoordinationEventInput) error {
	input.EventType = strings.ToUpper(strings.TrimSpace(input.EventType))
	input.Node = strings.TrimSpace(input.Node)
	input.Note = strings.TrimSpace(input.Note)
	var err error
	input.EventAt, err = NormalizeEmergencyTimestamp(input.EventAt)
	if err != nil {
		return fmt.Errorf("eventAt: %w", err)
	}
	if input.EventAt == "" {
		input.EventAt = time.Now().Format("2006-01-02 15:04:05")
	}
	if input.Version <= 0 {
		return errors.New("version must be positive")
	}
	return validateEmergencyEventFields(input.EventType, input.Node, input.Note)
}

// NormalizeEmergencyTimestamp 归一化急诊，并保持调用方约定的输入、输出和错误边界。
func NormalizeEmergencyTimestamp(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339, "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("timestamp format is invalid")
}

// validateEmergencyRecordFields 校验急诊记录字段，并保持调用方约定的输入、输出和错误边界。
func validateEmergencyRecordFields(emgSeq int64, title string, priority int, node, location string, assignedUserID int64) error {
	if emgSeq <= 0 {
		return errors.New("emgSeq must be positive")
	}
	if title == "" || len([]rune(title)) > 200 {
		return errors.New("title must contain 1 to 200 characters")
	}
	if priority < 1 || priority > 5 {
		return errors.New("priority must be between 1 and 5")
	}
	if len([]rune(node)) > 100 || len([]rune(location)) > 150 {
		return errors.New("currentNode or location exceeds the length limit")
	}
	if assignedUserID < 0 {
		return errors.New("assignedUserId must not be negative")
	}
	return nil
}

// validateEmergencyEventFields 校验急诊事件字段，并保持调用方约定的输入、输出和错误边界。
func validateEmergencyEventFields(eventType, node, note string) error {
	if eventType == "" || len(eventType) > 64 {
		return errors.New("eventType must contain 1 to 64 characters")
	}
	if len([]rune(node)) > 100 || len([]rune(note)) > 2000 {
		return errors.New("event node or note exceeds the length limit")
	}
	return nil
}

// transitionMap 把状态到目标状态列表转换为常量时间可查询的二维集合。
func transitionMap(source map[string][]string) map[string]map[string]bool {
	result := make(map[string]map[string]bool, len(source))
	for from, targets := range source {
		result[from] = make(map[string]bool, len(targets))
		for _, target := range targets {
			result[from][target] = true
		}
	}
	return result
}
