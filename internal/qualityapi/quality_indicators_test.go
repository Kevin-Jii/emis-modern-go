// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：quality_indicators_test.go
// 功能说明：验证质控指标的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package qualityapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestQualityIndicatorPermissionsAreProjectScopedAndSeparateExport 验证质控指标权限导出的预期行为、异常边界和回归约束。
func TestQualityIndicatorPermissionsAreProjectScopedAndSeparateExport(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.QualityIndicatorModuleCode, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireQualityIndicatorPermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("query bit must read quality indicators")
	}
	for _, test := range []struct {
		projectID int64
		bit       uint64
	}{
		{projectID: 13, bit: authz.PermQuery},
		{projectID: 12, bit: authz.PermExport},
	} {
		response := httptest.NewRecorder()
		if server.requireQualityIndicatorPermission(response, user, test.projectID, test.bit) {
			t.Fatalf("unexpected permission for project=%d bit=%d", test.projectID, test.bit)
		}
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "PERMISSION_DENIED") {
			t.Fatalf("unexpected denial: code=%d body=%s", response.Code, response.Body.String())
		}
	}
}

// TestParseQualityIndicatorQueryValidatesDatesAndRange 验证质控指标查询校验日期的预期行为、异常边界和回归约束。
func TestParseQualityIndicatorQueryValidatesDatesAndRange(t *testing.T) {
	clock := time.Date(2026, time.July, 21, 10, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	query, err := parseQualityIndicatorQuery(`{"BEGINTIME":"2026-07-01","ENDTIME":"2026-07-21"}`, clock)
	if err != nil {
		t.Fatal(err)
	}
	if query.DateRange.BeginDate != "2026-07-01" || query.DateRange.EndDate != "2026-07-21" {
		t.Fatalf("unexpected date range: %+v", query.DateRange)
	}
	for _, raw := range []string{
		`{"BEGINTIME":"2026/07/01"}`,
		`{"BEGINTIME":"2026-07-22","ENDTIME":"2026-07-21"}`,
		`{"BEGINTIME":"2025-01-01","ENDTIME":"2026-07-21"}`,
		`not-json`,
	} {
		if _, err := parseQualityIndicatorQuery(raw, clock); err == nil {
			t.Fatalf("expected validation error for %s", raw)
		}
	}
}

// TestQualityIndicatorExportMayRequestAllRowsWithoutPageLimit 验证质控指标导出请求全部页面的预期行为、异常边界和回归约束。
func TestQualityIndicatorExportMayRequestAllRowsWithoutPageLimit(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/quality?isNeedPage=false&pageNum=1&pageSize=369", nil)
	page, err := parseQualityIndicatorPage(request)
	if err != nil {
		t.Fatal(err)
	}
	if page.IsNeedPage || page.PageSize != 369 {
		t.Fatalf("unexpected export page contract: %+v", page)
	}
	paged := httptest.NewRequest(http.MethodGet, "/quality?isNeedPage=true&pageSize=369", nil)
	if _, err := parseQualityIndicatorPage(paged); err == nil {
		t.Fatal("paged requests must retain the 100-row limit")
	}
}

// TestQualityIndicatorReportPageExposesOnlyComputableChartSeries 验证质控指标报表页面的预期行为、异常边界和回归约束。
func TestQualityIndicatorReportPageExposesOnlyComputableChartSeries(t *testing.T) {
	report := model.QualityIndicatorReport{
		ProjectID: 12, Code: model.QualityIndicatorReportCode, Name: "质量指标",
		ChartType: "1", TableEnabled: true, ExportEnabled: true, PaginationEnabled: true,
		Version: 3,
		Indicators: []model.QualityIndicatorRule{
			{Code: "COUNT_A", Name: "已配置指标", EvaluationStatus: model.QualityConfigurationConfigured, Version: 2},
			{Code: "RATE_B", Name: "待配置指标", EvaluationStatus: model.QualityConfigurationUnconfigured, Version: 1},
		},
	}
	page := qualityIndicatorReportPage(report, false)
	if page["version"] != int64(3) || page["daochubz"] != 0 {
		t.Fatalf("unexpected report version/export flags: %#v", page)
	}
	charts, ok := page["rptTuBiaoxxes"].([]map[string]any)
	if !ok || len(charts) != 1 {
		t.Fatalf("unexpected chart definitions: %#v", page["rptTuBiaoxxes"])
	}
	parameters, ok := charts[0]["rptTuBiaoParmList"].([]map[string]any)
	if !ok || len(parameters) != 2 || parameters[1]["xszKey"] != "COUNT_A" {
		t.Fatalf("unconfigured series leaked into chart: %#v", charts[0])
	}
}

// TestQualityIndicatorUnconfiguredDetailIsAuditable 验证质控指标详情的预期行为、异常边界和回归约束。
func TestQualityIndicatorUnconfiguredDetailIsAuditable(t *testing.T) {
	evaluations := []model.QualityIndicatorEvaluation{{
		Rule: model.QualityIndicatorRule{
			Code: "RATE_B", Name: "待配置指标", Description: "口径待确认",
			SourceTable: "PATIENTS", EventField: "EMG_DAT",
			ConfigurationStatus: model.QualityConfigurationUnconfigured,
			EvaluationStatus:    model.QualityConfigurationUnconfigured,
			UnconfiguredReason:  "分母待确认", Version: 4, UpdatedAt: "2026-07-21 10:00:00",
		},
		Status: model.QualityConfigurationUnconfigured, Reason: "分母待确认",
	}}
	rows := qualityIndicatorDetails(evaluations, model.QualityIndicatorDateRange{BeginDate: "2026-07-01", EndDate: "2026-07-21"})
	if len(rows) != 1 || rows[0]["配置状态"] != model.QualityConfigurationUnconfigured || rows[0]["未配置原因"] != "分母待确认" || rows[0]["配置版本"] != int64(4) {
		t.Fatalf("unconfigured result lost audit fields: %#v", rows)
	}
	if rows[0]["分子"] != nil || rows[0]["分母"] != nil || rows[0]["指标值"] != nil {
		t.Fatalf("unconfigured result must not expose synthetic zero values: %#v", rows[0])
	}
}

// TestQualityIndicatorRoutesReachAuthenticationBoundary 验证质控指标路由认证的预期行为、异常边界和回归约束。
func TestQualityIndicatorRoutesReachAuthenticationBoundary(t *testing.T) {
	server := New(nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerQualityIndicatorRoutes)
	for _, path := range []string{
		"/quality/init-report-page?baobiaobh=QUALITY_INDICATOR",
		"/quality/report-data?baobiaobh=QUALITY_INDICATOR",
		"/quality/report-table-data?baobiaobh=QUALITY_INDICATOR",
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12"+path, nil)
		router.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("route %s did not reach authentication boundary: code=%d body=%s", path, response.Code, response.Body.String())
		}
	}
}
