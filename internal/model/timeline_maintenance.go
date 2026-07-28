package model

const TimelineMaintenanceModule = "TIMELINE_MAINTENANCE"

const (
	TimelineStatusDraft     = "DRAFT"
	TimelineStatusPublished = "PUBLISHED"
	TimelineStatusDisabled  = "DISABLED"
)

// TimelineDefinition is a project-owned clinical process configuration. The
// stage and node hierarchy is stored as one versioned document so editors can
// publish an internally consistent timeline in a single transaction.
type TimelineDefinition struct {
	ID          int64           `json:"timelineId"`
	ProjectID   int64           `json:"projectId"`
	Code        string          `json:"timelineCode"`
	Name        string          `json:"timelineName"`
	Description string          `json:"description"`
	Status      string          `json:"status"`
	Stages      []TimelineStage `json:"stages"`
	Version     int64           `json:"version"`
	CreatedBy   int64           `json:"createdBy"`
	UpdatedBy   int64           `json:"updatedBy"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

type TimelineDefinitionSummary struct {
	ID          int64  `json:"timelineId"`
	ProjectID   int64  `json:"projectId"`
	Code        string `json:"timelineCode"`
	Name        string `json:"timelineName"`
	Description string `json:"description"`
	Status      string `json:"status"`
	StageCount  int    `json:"stageCount"`
	NodeCount   int    `json:"nodeCount"`
	Version     int64  `json:"version"`
	UpdatedBy   int64  `json:"updatedBy"`
	UpdatedAt   string `json:"updatedAt"`
}

type TimelineStage struct {
	ID            string         `json:"stageId"`
	Name          string         `json:"stageName"`
	Color         string         `json:"color"`
	DurationLabel string         `json:"durationLabel"`
	MinMinutes    *int           `json:"minMinutes,omitempty"`
	MaxMinutes    *int           `json:"maxMinutes,omitempty"`
	SortOrder     int            `json:"sortOrder"`
	Nodes         []TimelineNode `json:"nodes"`
}

type TimelineNode struct {
	ID          string `json:"nodeId"`
	Code        string `json:"nodeCode"`
	Name        string `json:"nodeName"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
}

type TimelineDefinitionInput struct {
	ID          int64           `json:"timelineId"`
	Code        string          `json:"timelineCode"`
	Name        string          `json:"timelineName"`
	Description string          `json:"description"`
	Status      string          `json:"status"`
	Stages      []TimelineStage `json:"stages"`
	Version     int64           `json:"version"`
}

type TimelineDefinitionQuery struct {
	Keyword string
	Status  string
}

type TimelineAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}
