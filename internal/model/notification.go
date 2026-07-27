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

func ValidNotificationCategory(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case NotificationCriticalValue, NotificationConsultation, NotificationBed, NotificationExamCompleted, NotificationPendingReview:
		return true
	default:
		return false
	}
}

func ValidNotificationSeverity(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case NotificationSeverityCritical, NotificationSeverityWarning, NotificationSeverityInfo:
		return true
	default:
		return false
	}
}

func ValidNotificationStatus(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case NotificationStatusActive, NotificationStatusDeleted:
		return true
	default:
		return false
	}
}
