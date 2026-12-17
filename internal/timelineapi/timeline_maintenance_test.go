// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：timeline_maintenance_test.go
// 功能说明：验证时间轴维护的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package timelineapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/timelinestore"
)

// TestTimelineMaintenanceRoutesRequireAuthentication 验证时间轴维护路由认证的预期行为、异常边界和回归约束。
func TestTimelineMaintenanceRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerTimelineMaintenanceRoutes)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/timeline-maintenance/definitions"},
		{http.MethodPost, "/api/v1/projects/12/timeline-maintenance/definitions"},
		{http.MethodGet, "/api/v1/projects/12/timeline-maintenance/definitions/3"},
		{http.MethodPut, "/api/v1/projects/12/timeline-maintenance/definitions/3"},
		{http.MethodDelete, "/api/v1/projects/12/timeline-maintenance/definitions/3?version=1"},
		{http.MethodGet, "/api/v1/projects/12/timeline-maintenance/components/ATLS_TRAUMA"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestTimelineMaintenancePermissionIsProjectScoped 验证时间轴维护权限的预期行为、异常边界和回归约束。
func TestTimelineMaintenancePermissionIsProjectScoped(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.TimelineMaintenanceModule,
			authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requireTimelineMaintenancePermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("query permission should be accepted")
	}
	if server.requireTimelineMaintenancePermission(httptest.NewRecorder(), user, 12, authz.PermCreate) {
		t.Fatal("query/update mask must not authorize create")
	}
	if server.requireTimelineMaintenancePermission(httptest.NewRecorder(), user, 13, authz.PermQuery) {
		t.Fatal("timeline permission must not cross projects")
	}
}

// TestNormalizeTimelineDefinitionInputOrdersAndNormalizesDocument 验证时间轴定义输入医嘱文档的预期行为、异常边界和回归约束。
func TestNormalizeTimelineDefinitionInputOrdersAndNormalizesDocument(t *testing.T) {
	minMinutes, maxMinutes := 5, 10
	input := model.TimelineDefinitionInput{
		Code: "CLIENT_SUPPLIED_CODE", Name: " 创伤急救流程 ", Status: "published", Version: 4,
		Stages: []model.TimelineStage{{
			ID: "stage_pre", Name: "院前与交接", Color: "#0b5ba8", DurationLabel: "5-10 min",
			MinMinutes: &minMinutes, MaxMinutes: &maxMinutes, SortOrder: 91,
			Nodes: []model.TimelineNode{{ID: "node_atmist", Code: " atmist ", Name: "创伤预警 ATMIST", SortOrder: 77}},
		}},
	}
	if err := normalizeTimelineDefinitionInput(&input, true, 9); err != nil {
		t.Fatal(err)
	}
	if input.ID != 9 || input.Code != "" || input.Status != model.TimelineStatusPublished {
		t.Fatalf("identity was not normalized: %+v", input)
	}
	if input.Stages[0].SortOrder != 1 || input.Stages[0].Nodes[0].SortOrder != 1 || input.Stages[0].Nodes[0].Code != "ATMIST" {
		t.Fatalf("document ordering was not normalized: %+v", input.Stages[0])
	}
}

// TestNewTimelineCodeIsServerOwned 验证创建编码符合展示接口约束且每次生成不同。
func TestNewTimelineCodeIsServerOwned(t *testing.T) {
	first := newTimelineCode()
	second := newTimelineCode()
	if !timelineCodePattern.MatchString(first) || !timelineCodePattern.MatchString(second) {
		t.Fatalf("generated timeline codes are invalid: %q %q", first, second)
	}
	if first == second {
		t.Fatalf("generated timeline codes must be unique: %q", first)
	}
}

// TestNormalizeTimelineDefinitionInputRejectsInvalidClinicalTimeline 验证时间轴定义输入临床时间轴的预期行为、异常边界和回归约束。
func TestNormalizeTimelineDefinitionInputRejectsInvalidClinicalTimeline(t *testing.T) {
	validStage := model.TimelineStage{
		ID: "stage_one", Name: "初次评估", Color: "#B42318",
		Nodes: []model.TimelineNode{{ID: "node_one", Name: "快速评估"}},
	}
	requests := []model.TimelineDefinitionInput{
		{Code: "bad code", Name: "创伤流程", Status: "DRAFT", Stages: []model.TimelineStage{validStage}},
		{Code: "ATLS", Name: "创伤流程", Status: "ACTIVE", Stages: []model.TimelineStage{validStage}},
		{Code: "ATLS", Name: "创伤流程", Status: "DRAFT", Stages: nil},
		{Code: "ATLS", Name: "创伤流程", Status: "DRAFT", Stages: []model.TimelineStage{
			validStage,
			{ID: "stage_two", Name: "复苏", Color: "red", Nodes: []model.TimelineNode{{ID: "node_one", Name: "重复节点"}}},
		}},
	}
	for index := range requests {
		if err := normalizeTimelineDefinitionInput(&requests[index], false, 0); err == nil {
			t.Fatalf("invalid timeline %d was accepted: %+v", index, requests[index])
		}
	}
}

// TestTimelineMaintenanceErrorsExposeConflictAndDuplicateCode 验证时间轴维护错误编码的预期行为、异常边界和回归约束。
func TestTimelineMaintenanceErrorsExposeConflictAndDuplicateCode(t *testing.T) {
	server := &Server{}
	for err, expected := range map[error]string{
		domainerr.ErrConflict:               "CONCURRENT_MODIFICATION",
		domainerr.ErrNotFound:               "TIMELINE_NOT_FOUND",
		timelinestore.ErrTimelineCodeExists: "TIMELINE_CODE_EXISTS",
		errors.New("database offline"):      "TIMELINE_DATA_SOURCE_ERROR",
	} {
		response := httptest.NewRecorder()
		server.writeTimelineMaintenanceError(response, err, "fallback")
		if !strings.Contains(response.Body.String(), expected) {
			t.Fatalf("error %v did not map to %s: %s", err, expected, response.Body.String())
		}
	}
}
