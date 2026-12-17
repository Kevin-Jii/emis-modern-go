// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：quality_indicators.go
// 功能说明：负责质控指标相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package qualityapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/qualitystore"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

// registerQualityIndicatorRoutes 注册质控指标相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerQualityIndicatorRoutes(project chi.Router) {
	// GET /quality/init-report-page：查询质控报表页面。
	project.Get("/quality/init-report-page", s.apiProjectQualityInitReportPage)
	// GET /quality/report-data：查询质控报表数据。
	project.Get("/quality/report-data", s.apiProjectQualityReportData)
	// GET /quality/report-table-data：查询质控报表表格数据。
	project.Get("/quality/report-table-data", s.apiProjectQualityReportTableData)
}

// apiProjectQualityInitReportPage 处理质控报表页面接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectQualityInitReportPage(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.qualityIndicatorRequestUser(w, r, authz.PermQuery)
	if !ok {
		return
	}
	reportCode, ok := s.qualityIndicatorReportCode(w, r)
	if !ok {
		return
	}
	report, err := s.store.QualityIndicatorReport(r.Context(), projectID, reportCode)
	if err != nil {
		s.writeQualityIndicatorStoreError(w, err)
		return
	}
	canExport := report.ExportEnabled && authz.HasBusinessPermission(
		user, projectID, model.QualityIndicatorModuleCode, authz.PermExport,
	)
	w.Header().Set("ETag", qualityIndicatorETag(report))
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": qualityIndicatorReportPage(report, canExport),
	})
}

// apiProjectQualityReportData 处理质控报表数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectQualityReportData(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.qualityIndicatorRequestUser(w, r, authz.PermQuery)
	if !ok {
		return
	}
	reportCode, ok := s.qualityIndicatorReportCode(w, r)
	if !ok {
		return
	}
	query, err := parseQualityIndicatorQuery(r.URL.Query().Get("map"), now())
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	report, err := s.store.QualityIndicatorReport(r.Context(), projectID, reportCode)
	if err != nil {
		s.writeQualityIndicatorStoreError(w, err)
		return
	}
	report = filterQualityIndicatorReport(report, query.IndicatorCode)
	evaluations, err := s.store.EvaluateQualityIndicators(r.Context(), projectID, user, report, query.DateRange)
	if err != nil {
		s.writeQualityIndicatorStoreError(w, err)
		return
	}
	w.Header().Set("ETag", qualityIndicatorETag(report))
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": "success",
		"data": map[string]any{
			report.Code:     qualityIndicatorTrend(evaluations, query.DateRange),
			"summary":       qualityIndicatorSummary(evaluations),
			"dateRange":     query.DateRange,
			"configVersion": report.Version,
			"dataSource":    "DATABASE",
		},
	})
}

// apiProjectQualityReportTableData 处理质控报表表格数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectQualityReportTableData(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.qualityIndicatorRequestUser(w, r, authz.PermQuery)
	if !ok {
		return
	}
	reportCode, ok := s.qualityIndicatorReportCode(w, r)
	if !ok {
		return
	}
	query, err := parseQualityIndicatorQuery(r.URL.Query().Get("map"), now())
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := parseQualityIndicatorPage(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	report, err := s.store.QualityIndicatorReport(r.Context(), projectID, reportCode)
	if err != nil {
		s.writeQualityIndicatorStoreError(w, err)
		return
	}
	if !page.IsNeedPage && report.PaginationEnabled {
		if !report.ExportEnabled {
			s.writeAPIError(w, http.StatusForbidden, "QUALITY_EXPORT_DISABLED", "当前急诊质量报表未启用导出")
			return
		}
		if !s.requireQualityIndicatorPermission(w, user, projectID, authz.PermExport) {
			return
		}
	}
	report = filterQualityIndicatorReport(report, query.IndicatorCode)
	evaluations, err := s.store.EvaluateQualityIndicators(r.Context(), projectID, user, report, query.DateRange)
	if err != nil {
		s.writeQualityIndicatorStoreError(w, err)
		return
	}
	details := qualityIndicatorDetails(evaluations, query.DateRange)
	total := len(details)
	if page.IsNeedPage {
		details = qualityIndicatorPageSlice(details, page.PageNum, page.PageSize)
	}
	w.Header().Set("ETag", qualityIndicatorETag(report))
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": "success",
		"data": map[string]any{
			"data":          details,
			"page":          map[string]any{"total": total, "pageNum": page.PageNum, "pageSize": page.PageSize},
			"configVersion": report.Version,
			"dateRange":     query.DateRange,
			"dataSource":    "DATABASE",
		},
	})
}

// qualityIndicatorRequestUser 执行质控指标请求用户，并保持调用方约定的输入、输出和错误边界。
func (s *Server) qualityIndicatorRequestUser(w http.ResponseWriter, r *http.Request, requiredBit uint64) (int64, model.User, bool) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !s.requireQualityIndicatorPermission(w, user, projectID, requiredBit) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "质控指标数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireQualityIndicatorPermission 校验并取得质控指标权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireQualityIndicatorPermission(w http.ResponseWriter, user model.User, projectID int64, requiredBit uint64) bool {
	if projectID > 0 && authz.HasBusinessPermission(user, projectID, model.QualityIndicatorModuleCode, requiredBit) {
		return true
	}
	action := "查询"
	if requiredBit == authz.PermExport {
		action = "导出"
	}
	permission := authz.BusinessCode(
		projectID, model.QualityIndicatorModuleCode, authz.PermissionMaskCode(requiredBit),
	)
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有急诊质量指标" + action + "权限",
		"msg": "没有急诊质量指标" + action + "权限", "errorCode": "PERMISSION_DENIED",
		"projectId": projectID, "permission": permission,
	})
	return false
}

// qualityIndicatorReportCode 生成质控指标报表编码，并保持调用方约定的输入、输出和错误边界。
func (s *Server) qualityIndicatorReportCode(w http.ResponseWriter, r *http.Request) (string, bool) {
	reportCode := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("baobiaobh")))
	if reportCode == "" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "baobiaobh 不能为空")
		return "", false
	}
	if reportCode != model.QualityIndicatorReportCode {
		s.writeAPIError(w, http.StatusNotFound, "QUALITY_REPORT_NOT_FOUND", "急诊质量报表不存在")
		return "", false
	}
	return reportCode, true
}

// writeQualityIndicatorStoreError 写入质控指标存储错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeQualityIndicatorStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, qualitystore.ErrQualityIndicatorReportNotConfigured) {
		s.writeAPIError(w, http.StatusServiceUnavailable, "QUALITY_CONFIGURATION_UNAVAILABLE", "当前项目尚未持久化急诊质量指标配置")
		return
	}
	s.zapLogger().Error("quality indicator database query", zap.Error(err))
	s.writeAPIError(w, http.StatusInternalServerError, "QUALITY_DATA_SOURCE_ERROR", "急诊质量指标真实数据库查询失败")
}

type qualityIndicatorQuery struct {
	DateRange     model.QualityIndicatorDateRange
	IndicatorCode string
}

// parseQualityIndicatorQuery 解析质控指标查询，并保持调用方约定的输入、输出和错误边界。
func parseQualityIndicatorQuery(raw string, clock time.Time) (qualityIndicatorQuery, error) {
	values := make(map[string]any)
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &values); err != nil {
			return qualityIndicatorQuery{}, errors.New("map 必须是合法的 JSON 对象")
		}
	}
	normalized := make(map[string]string, len(values))
	for key, value := range values {
		normalized[strings.ToUpper(strings.TrimSpace(key))] = strings.TrimSpace(fmt.Sprint(value))
	}
	today := clock.Format("2006-01-02")
	beginText := firstQualityQueryValue(normalized, "BEGINTIME", "STARTTIME", "BEGIN_DATE")
	endText := firstQualityQueryValue(normalized, "ENDTIME", "END_DATE")
	if beginText == "" {
		beginText = today
	}
	if endText == "" {
		endText = today
	}
	begin, beginErr := time.ParseInLocation("2006-01-02", beginText, clock.Location())
	end, endErr := time.ParseInLocation("2006-01-02", endText, clock.Location())
	if beginErr != nil || endErr != nil {
		return qualityIndicatorQuery{}, errors.New("BEGINTIME 和 ENDTIME 必须使用 YYYY-MM-DD 格式")
	}
	if end.Before(begin) {
		return qualityIndicatorQuery{}, errors.New("ENDTIME 不能早于 BEGINTIME")
	}
	if end.Sub(begin) > 365*24*time.Hour {
		return qualityIndicatorQuery{}, errors.New("单次急诊质量查询最多支持 366 天")
	}
	return qualityIndicatorQuery{
		DateRange:     model.QualityIndicatorDateRange{BeginDate: beginText, EndDate: endText},
		IndicatorCode: strings.ToUpper(firstQualityQueryValue(normalized, "INDICATOR_CODE", "INDICATORCODE")),
	}, nil
}

// firstQualityQueryValue 按兼容键名顺序返回首个有效质控查询参数，并忽略字符串形式的空值。
func firstQualityQueryValue(values map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := values[key]; value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

type qualityIndicatorPageQuery struct {
	IsNeedPage bool
	PageNum    int
	PageSize   int
}

// parseQualityIndicatorPage 解析质控指标页面，并保持调用方约定的输入、输出和错误边界。
func parseQualityIndicatorPage(r *http.Request) (qualityIndicatorPageQuery, error) {
	page := qualityIndicatorPageQuery{IsNeedPage: true, PageNum: 1, PageSize: 15}
	if value := strings.TrimSpace(r.URL.Query().Get("isNeedPage")); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return qualityIndicatorPageQuery{}, errors.New("isNeedPage 必须是布尔值")
		}
		page.IsNeedPage = parsed
	}
	if value := strings.TrimSpace(r.URL.Query().Get("pageNum")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return qualityIndicatorPageQuery{}, errors.New("pageNum 必须是正整数")
		}
		page.PageNum = parsed
	}
	if value := strings.TrimSpace(r.URL.Query().Get("pageSize")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 || (page.IsNeedPage && parsed > 100) {
			return qualityIndicatorPageQuery{}, errors.New("分页查询的 pageSize 必须在 1 到 100 之间")
		}
		page.PageSize = parsed
	}
	return page, nil
}

// qualityIndicatorReportPage 执行质控指标报表页面，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorReportPage(report model.QualityIndicatorReport, canExport bool) map[string]any {
	parameters := []map[string]any{{"xszType": "X", "xszKey": "日期", "xszShowname": "日期"}}
	configuredCount := 0
	for _, rule := range report.Indicators {
		if rule.EvaluationStatus != model.QualityConfigurationConfigured {
			continue
		}
		configuredCount++
		parameters = append(parameters, map[string]any{
			"xszType": "S", "xszKey": rule.Code, "xszShowname": rule.Name,
			"configVersion": rule.Version,
		})
	}
	charts := make([]map[string]any, 0, 1)
	if configuredCount > 0 {
		charts = append(charts, map[string]any{
			"tubiaomc": report.Name + "趋势", "tubiaolx": report.ChartType,
			"rptTuBiaoParmList": parameters, "version": report.Version,
		})
	}
	status := model.QualityConfigurationUnconfigured
	if configuredCount > 0 {
		status = model.QualityConfigurationConfigured
	}
	return map[string]any{
		"projectId": report.ProjectID, "baobiaobh": report.Code, "baobiaomc": report.Name,
		"daochubz": boolFlag(canExport), "liebiaobz": boolFlag(report.TableEnabled),
		"fenyebz": boolFlag(report.PaginationEnabled), "version": report.Version,
		"configurationStatus": status, "updatedAt": report.UpdatedAt,
		"rptChaXunTjList": []map[string]any{
			{"xuhao": 1, "tishimc": "开始日期", "ziduanmc": "BEGINTIME", "tiaojianlx": "5"},
			{"xuhao": 2, "tishimc": "结束日期", "ziduanmc": "ENDTIME", "tiaojianlx": "6"},
		},
		"rptTuBiaoxxes": charts, "indicators": report.Indicators,
	}
}

// filterQualityIndicatorReport 执行筛选质控指标报表，并保持调用方约定的输入、输出和错误边界。
func filterQualityIndicatorReport(report model.QualityIndicatorReport, indicatorCode string) model.QualityIndicatorReport {
	if indicatorCode == "" {
		return report
	}
	filtered := make([]model.QualityIndicatorRule, 0, 1)
	for _, rule := range report.Indicators {
		if strings.EqualFold(rule.Code, indicatorCode) {
			filtered = append(filtered, rule)
		}
	}
	report.Indicators = filtered
	return report
}

// qualityIndicatorTrend 执行质控指标，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorTrend(evaluations []model.QualityIndicatorEvaluation, dateRange model.QualityIndicatorDateRange) []map[string]any {
	rows := make([]map[string]any, 0)
	for _, date := range qualityIndicatorDates(dateRange) {
		row := map[string]any{"日期": date}
		for _, evaluation := range evaluations {
			if evaluation.Status != model.QualityConfigurationConfigured {
				continue
			}
			point, found := qualityIndicatorPointOn(evaluation.Points, date)
			if found {
				row[evaluation.Rule.Code] = point.Value
				continue
			}
			if evaluation.Rule.MetricType == model.QualityMetricCount {
				row[evaluation.Rule.Code] = 0
			} else {
				row[evaluation.Rule.Code] = nil
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// qualityIndicatorSummary 生成质控指标汇总，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorSummary(evaluations []model.QualityIndicatorEvaluation) []map[string]any {
	rows := make([]map[string]any, 0, len(evaluations))
	for _, evaluation := range evaluations {
		var numerator, denominator, value any
		if evaluation.Status == model.QualityConfigurationConfigured {
			numerator = evaluation.Numerator
			denominator = evaluation.Denominator
			value = evaluation.Value
		}
		rows = append(rows, map[string]any{
			"indicatorCode": evaluation.Rule.Code, "indicatorName": evaluation.Rule.Name,
			"status": evaluation.Status, "reason": evaluation.Reason,
			"numerator": numerator, "denominator": denominator,
			"value": value, "unit": evaluation.Rule.Unit,
			"sourceTable": evaluation.Rule.SourceTable, "eventField": evaluation.Rule.EventField,
			"numeratorRule": evaluation.Rule.NumeratorRule, "denominatorRule": evaluation.Rule.DenominatorRule,
			"configVersion": evaluation.Rule.Version, "configuredAt": evaluation.Rule.UpdatedAt,
		})
	}
	return rows
}

// qualityIndicatorDetails 执行质控指标详情，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorDetails(evaluations []model.QualityIndicatorEvaluation, dateRange model.QualityIndicatorDateRange) []map[string]any {
	rows := make([]map[string]any, 0)
	for _, evaluation := range evaluations {
		if evaluation.Status != model.QualityConfigurationConfigured {
			rows = append(rows, qualityIndicatorDetailRow(
				evaluation, dateRange.BeginDate+" 至 "+dateRange.EndDate, nil, nil, nil,
			))
			continue
		}
		for _, date := range qualityIndicatorDates(dateRange) {
			point, found := qualityIndicatorPointOn(evaluation.Points, date)
			if !found {
				point.Date = date
				if evaluation.Rule.MetricType == model.QualityMetricCount {
					zero := float64(0)
					point.Value = &zero
				}
			}
			rows = append(rows, qualityIndicatorDetailRow(
				evaluation, date, point.Numerator, point.Denominator, point.Value,
			))
		}
	}
	return rows
}

// qualityIndicatorDetailRow 执行质控指标详情，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorDetailRow(evaluation model.QualityIndicatorEvaluation, date string, numerator, denominator, value any) map[string]any {
	reason := evaluation.Reason
	if reason == "" && evaluation.Status != model.QualityConfigurationConfigured {
		reason = evaluation.Rule.UnconfiguredReason
	}
	return map[string]any{
		"ROW_ID": evaluation.Rule.Code + ":" + date,
		"日期":     date, "指标编码": evaluation.Rule.Code, "指标名称": evaluation.Rule.Name,
		"配置状态": evaluation.Status, "分子": numerator, "分母": denominator,
		"指标值": value, "单位": evaluation.Rule.Unit,
		"数据源": strings.ToLower(evaluation.Rule.SourceTable), "事件时间字段": strings.ToLower(evaluation.Rule.EventField),
		"分子规则": evaluation.Rule.NumeratorRule, "分母规则": evaluation.Rule.DenominatorRule,
		"口径说明": evaluation.Rule.Description, "未配置原因": reason,
		"配置版本": evaluation.Rule.Version, "配置更新时间": evaluation.Rule.UpdatedAt,
	}
}

// qualityIndicatorDates 执行质控指标日期，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorDates(dateRange model.QualityIndicatorDateRange) []string {
	begin, beginErr := time.Parse("2006-01-02", dateRange.BeginDate)
	end, endErr := time.Parse("2006-01-02", dateRange.EndDate)
	if beginErr != nil || endErr != nil || end.Before(begin) {
		return nil
	}
	dates := make([]string, 0, int(end.Sub(begin)/(24*time.Hour))+1)
	for date := begin; !date.After(end); date = date.AddDate(0, 0, 1) {
		dates = append(dates, date.Format("2006-01-02"))
	}
	return dates
}

// qualityIndicatorPointOn 执行质控指标，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorPointOn(points []model.QualityIndicatorPoint, date string) (model.QualityIndicatorPoint, bool) {
	for _, point := range points {
		if point.Date == date {
			return point, true
		}
	}
	return model.QualityIndicatorPoint{}, false
}

// qualityIndicatorPageSlice 执行质控指标页面，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorPageSlice(rows []map[string]any, pageNum, pageSize int) []map[string]any {
	start := (pageNum - 1) * pageSize
	if start >= len(rows) {
		return []map[string]any{}
	}
	end := start + pageSize
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end]
}

// qualityIndicatorETag 执行质控指标，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorETag(report model.QualityIndicatorReport) string {
	return fmt.Sprintf(`W/"quality-%d-%s-%d"`, report.ProjectID, report.Code, report.Version)
}

// boolFlag 把布尔值转换为接口和存储层使用的 1 或 0。
func boolFlag(value bool) int {
	if value {
		return 1
	}
	return 0
}
