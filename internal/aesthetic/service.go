// Package aesthetic contains the application-facing contract for the aesthetic service.
package aesthetic

import (
	"context"
	"errors"
)

var ErrInvalidProject = errors.New("project ID must be positive")

// Capability describes a bounded area owned by the aesthetic service. A planned
// capability is deliberately not an assertion that its operational API exists.
type Capability struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type Bootstrap struct {
	ProjectID int64        `json:"projectId"`
	Service   string       `json:"service"`
	Modules   []Capability `json:"modules"`
}

type Service struct{}

func NewService() *Service {
	return &Service{}
}

// Bootstrap returns only the bounded capabilities represented by the initial
// aesthetic schema. Operational APIs will promote their status separately.
func (s *Service) Bootstrap(_ context.Context, projectID int64) (Bootstrap, error) {
	if projectID <= 0 {
		return Bootstrap{}, ErrInvalidProject
	}
	return Bootstrap{
		ProjectID: projectID,
		Service:   "aesthetic",
		Modules: []Capability{
			{Key: "customers", Name: "客户档案", Status: "planned"},
			{Key: "appointments", Name: "预约管理", Status: "planned"},
			{Key: "treatment-plans", Name: "治疗方案", Status: "planned"},
		},
	}, nil
}
