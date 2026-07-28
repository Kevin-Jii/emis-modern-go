// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：notification.go
// 功能说明：定义通知相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"strings"
	"time"
)

const (
	NotificationManagementModule = "NOTIFICATION_MANAGEMENT"

	NotificationCriticalValue = "CRITICAL_VALUE"
	NotificationConsultation  = "CONSULTATION"
	NotificationBed           = "BED"
	NotificationExamCompleted = "EXAM_COMPLETED"
	NotificationPendingReview = "PENDING_REVIEW"

	NotificationSeverityCritical = "CRITICAL"
	NotificationSeverityWarning  = "WARNING"
	NotificationSeverityInfo     = "INFO"

	NotificationStatusActive  = "ACTIVE"
	NotificationStatusDeleted = "DELETED"
)

type Notification struct {
	ID                  int64  `json:"notificationId"`
	ProjectID           int64  `json:"projectId"`
	RecipientUserID     int64  `json:"recipientUserId"`
	RecipientEmployeeNo string `json:"recipientEmployeeNo"`
	RecipientName       string `json:"recipientName"`
	Category            string `json:"category"`
	Severity            string `json:"severity"`
	Title               string `json:"title"`
	Content             string `json:"content"`
	TargetURL           string `json:"targetUrl"`
	SourceType          string `json:"sourceType"`
	SourceID            string `json:"sourceId"`
	OccurredAt          string `json:"occurredAt"`
	Read                bool   `json:"read"`
	ReadAt              string `json:"readAt,omitempty"`
	Status              string `json:"status"`
	Version             int64  `json:"version"`
	CreatedAt           string `json:"createTime"`
	UpdatedAt           string `json:"updateTime"`
}

type NotificationQuery struct {
	UnreadOnly bool
	Category   string
	PageNum    int
	PageSize   int
}

type NotificationPage struct {
	Rows     []Notification `json:"rows"`
	Total    int            `json:"total"`
	PageNum  int            `json:"pageNum"`
	PageSize int            `json:"pageSize"`
}

type NotificationMaintenanceQuery struct {
	RecipientUserID int64
	Category        string
	Severity        string
	Status          string
	Keyword         string
	PageNum         int
	PageSize        int
}

type NotificationSummary struct {
	UnreadTotal    int            `json:"unreadTotal"`
	CriticalUnread int            `json:"criticalUnread"`
	CategoryCounts map[string]int `json:"categoryCounts"`
}

type NotificationCreateInput struct {
	ProjectID       int64
	RecipientUserID int64
	Category        string
	Severity        string
	Title           string
	Content         string
	TargetURL       string
	SourceType      string
	SourceID        string
	OccurredAt      time.Time
}

type NotificationAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// ValidNotificationCategory 执行通知分类，并保持调用方约定的输入、输出和错误边界。
func ValidNotificationCategory(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case NotificationCriticalValue, NotificationConsultation, NotificationBed, NotificationExamCompleted, NotificationPendingReview:
		return true
	default:
		return false
	}
}

// ValidNotificationSeverity 执行通知，并保持调用方约定的输入、输出和错误边界。
func ValidNotificationSeverity(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case NotificationSeverityCritical, NotificationSeverityWarning, NotificationSeverityInfo:
		return true
	default:
		return false
	}
}

// ValidNotificationStatus 执行通知状态，并保持调用方约定的输入、输出和错误边界。
func ValidNotificationStatus(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case NotificationStatusActive, NotificationStatusDeleted:
		return true
	default:
		return false
	}
}
