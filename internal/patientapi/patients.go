// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：patients.go
// 功能说明：负责患者相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

const patientModuleCode = "PATIENT"

// apiProjectPatients 处理患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatients(w http.ResponseWriter, r *http.Request) {
	projectID, action, ok := projectPatientPath(r.URL.Path)
	if !ok {
		s.writeMessage(w, http.StatusNotFound, "患者接口路径无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, http.StatusUnauthorized, "登录已失效")
		return
	}
	if r.Method != http.MethodGet {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	if !s.requirePatientPermission(w, r, user, projectID) {
		return
	}
	if action == "fields" {
		s.writeJSON(w, http.StatusOK, map[string]any{
			"code": 200, "message": "success",
			"data": map[string]any{"moduleCode": patientModuleCode, "fields": patientFieldDefinitions()},
		})
		return
	}
	query := patientQueryFromValues(r.URL.Query())
	page, err := s.store.ListPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writeMessage(w, http.StatusInternalServerError, "查询患者列表失败")
		return
	}
	s.writeJSON(w, http.StatusOK, patientListResponse(page))
}

// apiProjectGreenWayPatients 处理绿色通道患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectGreenWayPatients(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requirePatientPermission(w, r, user, projectID) {
		return
	}
	query := patientQueryFromValues(r.URL.Query())
	query.GrnChl = "1"
	page, err := s.store.ListPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询绿色通道患者失败")
		return
	}
	s.writeJSON(w, http.StatusOK, patientListResponse(page))
}

// requirePatientPermission 校验并取得患者权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePatientPermission(w http.ResponseWriter, r *http.Request, user model.User, projectID int64) bool {
	if projectID <= 0 {
		s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
		return false
	}
	if !s.requirePatientOperationPermission(w, user, projectID, authz.PermQuery) {
		return false
	}
	return true
}

// legacyPatientList 执行旧版兼容患者列表，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyPatientList(w http.ResponseWriter, r *http.Request, payload url.Values, path string) {
	token := firstValue(payload, "access_token", "token")
	if token == "" {
		token = bearerToken(r)
	}
	user, ok := s.currentUserFromToken(r.Context(), token)
	if !ok {
		s.writeMessage(w, http.StatusUnauthorized, "登录状态已过期")
		return
	}
	projectID, err := s.resolveLegacyProject(r, payload, user)
	if err != nil {
		s.writeMessage(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.requirePatientPermission(w, r, user, projectID) {
		return
	}
	page, err := s.store.ListPatients(r.Context(), projectID, user, patientQueryFromValues(payload))
	if err != nil {
		s.writeMessage(w, http.StatusInternalServerError, "查询患者列表失败")
		return
	}
	if path == "emg/pageLgLqPatient" {
		response := patientListResponse(page)
		response["data"] = map[string]any{"list": page.Rows, "pjZlsj": page.PjZlsj}
		s.writeJSON(w, http.StatusOK, response)
		return
	}
	s.writeJSON(w, http.StatusOK, patientListResponse(page))
}

// resolveLegacyProject 解析旧版兼容，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) resolveLegacyProject(r *http.Request, payload url.Values, user model.User) (int64, error) {
	if projectID := int64Value(firstValue(payload, "projectId", "project_id")); projectID > 0 {
		if !userCanAccessProject(user, projectID) {
			return 0, fmt.Errorf("没有该院区访问权限")
		}
		return projectID, nil
	}
	if systemID := firstValue(payload, "systemid", "systemId"); systemID != "" {
		project, err := s.legacy.ProjectBySystemID(r.Context(), systemID)
		if err != nil {
			return 0, fmt.Errorf("院区不存在")
		}
		if !userCanAccessProject(user, project.ID) {
			return 0, fmt.Errorf("没有该院区访问权限")
		}
		return project.ID, nil
	}

	projectIDs := make(map[int64]bool)
	for projectID := range user.ProjectRoles {
		if projectID > 0 {
			projectIDs[projectID] = true
		}
	}
	for projectID := range user.ProjectMenuGrants {
		if projectID > 0 {
			projectIDs[projectID] = true
		}
	}
	if len(projectIDs) == 1 {
		for projectID := range projectIDs {
			return projectID, nil
		}
	}
	// 关键逻辑：保留旧版数据或调用契约，并严格维持项目隔离和用户数据权限，并明确空值与回退行为。
	project, err := s.legacy.ProjectBySystemID(r.Context(), "2001705")
	if err == nil && userCanAccessProject(user, project.ID) {
		return project.ID, nil
	}
	return 0, fmt.Errorf("患者接口需要 projectId 或 systemid")
}

// projectPatientPath 生成患者，并保持调用方约定的输入、输出和错误边界。
func projectPatientPath(path string) (int64, string, bool) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api/v1/projects/"), "/"), "/")
	if len(parts) < 2 || parts[1] != "patients" {
		return 0, "", false
	}
	projectID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || projectID <= 0 {
		return 0, "", false
	}
	if len(parts) == 2 {
		return projectID, "list", true
	}
	if len(parts) == 3 && parts[2] == "fields" {
		return projectID, "fields", true
	}
	return 0, "", false
}

// isProjectPatientPath 判断是否为患者，并保持调用方约定的输入、输出和错误边界。
func isProjectPatientPath(path string) bool {
	_, _, ok := projectPatientPath(path)
	return ok
}

// patientQueryFromValues 执行患者查询，并保持调用方约定的输入、输出和错误边界。
func patientQueryFromValues(values url.Values) model.PatientListQuery {
	query := model.PatientListQuery{
		PageNum:        int(int64Value(firstValue(values, "pageNum", "page", "pageNo"))),
		PageSize:       int(int64Value(firstValue(values, "pageSize", "limit"))),
		StartTime:      firstValue(values, "startTime", "start_date"),
		EndTime:        firstValue(values, "endTime", "end_date"),
		Condition:      firstValue(values, "condition"),
		CstNam:         firstValue(values, "cstNam"),
		VstCad:         firstValue(values, "vstCad"),
		CstDspCod:      firstValue(values, "cstDspCod"),
		EmgDepCod:      firstValue(values, "emgDepCod"),
		EmgFkCode:      firstValue(values, "emgFkCode"),
		ArvChlCod:      firstValue(values, "arvChlCod"),
		GrnChl:         firstValue(values, "grnChl"),
		UsingBed:       firstValue(values, "usingBed"),
		NoWriteWs:      firstValue(values, "noWriteWs"),
		SzStatus:       firstValue(values, "szStatus"),
		ShenqianStatus: firstValue(values, "shenqianStatus"),
		Max24HzlFlag:   firstValue(values, "max24hzlflag"),
		LssyFlag:       firstValue(values, "lssyFlag"),
		ZlsjFlag:       firstValue(values, "zlsjFlag"),
		DataType:       firstValue(values, "dataType"),
		CstHzqx:        firstValue(values, "cstHzqx", "hzZgqx"),
		ClassiFication: firstValue(values, "classiFication", "classification"),
		HzZgqx:         firstValue(values, "hzZgqx"),
		AgeType:        firstValue(values, "ageType"),
		AgeOne:         firstValue(values, "ageOne"),
		AgeTwo:         firstValue(values, "ageTwo"),
		TwiceTriage:    firstValue(values, "twiceTriage"),
		CqTimeSort:     firstValue(values, "cqTimeSort"),
	}
	return query
}

// patientListResponse 构建患者列表响应，并保持调用方约定的输入、输出和错误边界。
func patientListResponse(page model.PatientPage) map[string]any {
	return map[string]any{
		"code":    200,
		"message": "success",
		"data":    map[string]any{"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
		"page":    map[string]any{"pageNum": page.PageNum, "pageSize": page.PageSize, "total": page.Total},
		"total":   page.Total,
	}
}

// patientFieldDefinitions 执行患者字段定义，并保持调用方约定的输入、输出和错误边界。
func patientFieldDefinitions() []model.PatientField {
	return []model.PatientField{
		{Key: "patientId", Label: "患者记录 ID", Type: "integer", Queryable: false, Description: "统一平台患者记录主键"},
		{Key: "projectId", Label: "项目 ID", Type: "integer", Queryable: false},
		{Key: "emgSeq", Label: "急诊就诊序号", Type: "integer", Queryable: false},
		{Key: "bingrenid", Label: "病人 ID", Type: "string", Queryable: false},
		{Key: "vstCad", Label: "就诊卡号", Type: "string", Queryable: true},
		{Key: "mzh", Label: "门诊号码", Type: "string", Queryable: false},
		{Key: "binganhao", Label: "病案号", Type: "string", Queryable: false},
		{Key: "sqlInpatientNum", Label: "住院号", Type: "string", Queryable: false},
		{Key: "cstNam", Label: "患者姓名", Type: "string", Queryable: true},
		{Key: "cstSexCod", Label: "性别编码", Type: "string", Queryable: false},
		{Key: "cstSexCodName", Label: "性别", Type: "string", Queryable: false},
		{Key: "idNbr", Label: "身份证号", Type: "string", Queryable: false, Sensitive: true},
		{Key: "pheNbr", Label: "电话号码", Type: "string", Queryable: false, Sensitive: true},
		{Key: "cstAdr", Label: "患者地址", Type: "string", Queryable: false, Sensitive: true},
		{Key: "bthDat", Label: "出生年月", Type: "date", Queryable: false, Sensitive: true},
		{Key: "cstAge", Label: "年龄", Type: "string", Queryable: true},
		{Key: "cstAgeCod", Label: "年龄单位编码", Type: "string", Queryable: false},
		{Key: "cstAgeCodeNam", Label: "年龄单位", Type: "string", Queryable: false},
		{Key: "emgDat", Label: "预检/收治日期", Type: "datetime", Queryable: true},
		{Key: "emgDepCod", Label: "急诊分级编码", Type: "string", Queryable: true},
		{Key: "emgDepCodName", Label: "急诊分级", Type: "string", Queryable: false},
		{Key: "emgAreCodName", Label: "急诊区域", Type: "string", Queryable: false},
		{Key: "emgFkCode", Label: "分科编码", Type: "string", Queryable: true},
		{Key: "emgFkCodName", Label: "分科", Type: "string", Queryable: false},
		{Key: "preDgnCod", Label: "初步印象/主诉", Type: "string", Queryable: false},
		{Key: "hisYsZd", Label: "医生诊断", Type: "string", Queryable: false},
		{Key: "cstDspCod", Label: "首诊/转归编码", Type: "string", Queryable: true},
		{Key: "cstDspCodName", Label: "首诊状态", Type: "string", Queryable: false},
		{Key: "cstDspCodNameNew", Label: "转归", Type: "string", Queryable: false},
		{Key: "cstHzqx", Label: "患者去向编码", Type: "string", Queryable: true},
		{Key: "cstHzqxName", Label: "患者去向", Type: "string", Queryable: false},
		{Key: "classiFication", Label: "患者分类编码", Type: "string", Queryable: true},
		{Key: "classiFicationName", Label: "患者分类", Type: "string", Queryable: false},
		{Key: "arvChlCod", Label: "送入方式编码", Type: "string", Queryable: true},
		{Key: "arvChlCodName", Label: "送入方式", Type: "string", Queryable: false},
		{Key: "grnChl", Label: "绿色通道编码", Type: "string", Queryable: false},
		{Key: "grnChlName", Label: "绿色通道", Type: "string", Queryable: false},
		{Key: "hlNum", Label: "护理文书数", Type: "string", Queryable: false},
		{Key: "wsNum", Label: "病历文书数", Type: "string", Queryable: false},
		{Key: "rqDate", Label: "入抢时间", Type: "datetime", Queryable: false},
		{Key: "rgDate", Label: "入观时间", Type: "datetime", Queryable: false},
		{Key: "sqlDat", Label: "转归时间", Type: "datetime", Queryable: false},
		{Key: "hzqxDat", Label: "患者去向时间", Type: "datetime", Queryable: false},
		{Key: "jhsj", Label: "叫号时间", Type: "datetime", Queryable: false},
		{Key: "jzsj", Label: "就诊时间", Type: "datetime", Queryable: false},
		{Key: "docDat", Label: "文书时间", Type: "datetime", Queryable: false},
		{Key: "rcsj", Label: "入床时间", Type: "datetime", Queryable: false},
		{Key: "lgZlsjStr", Label: "留观滞留时间", Type: "string", Queryable: false},
		{Key: "lqZlsjStr", Label: "留抢滞留时间", Type: "string", Queryable: false},
		{Key: "lqBedNam", Label: "抢床", Type: "string", Queryable: false},
		{Key: "fssBedNam", Label: "复苏床", Type: "string", Queryable: false},
		{Key: "lgBedNam", Label: "留观床", Type: "string", Queryable: false},
		{Key: "frlgBedNam", Label: "发热留观床", Type: "string", Queryable: false},
		{Key: "cyBed", Label: "出床", Type: "string", Queryable: false},
		{Key: "bedNum", Label: "床位号", Type: "string", Queryable: false},
		{Key: "emgBed", Label: "急诊床位", Type: "string", Queryable: false},
		{Key: "preUsrNam", Label: "分诊护士", Type: "string", Queryable: false},
		{Key: "doctorName", Label: "负责医生", Type: "string", Queryable: false},
		{Key: "modUsrNam", Label: "修改人", Type: "string", Queryable: false},
		{Key: "shenqianrName", Label: "审签人", Type: "string", Queryable: false},
		{Key: "shenqianStatus", Label: "审签状态", Type: "string", Queryable: true},
		{Key: "szStatus", Label: "首诊状态编码", Type: "string", Queryable: true},
		{Key: "noWriteWs", Label: "未写病历标识", Type: "string", Queryable: true},
		{Key: "lssyFlag", Label: "临时输液标识", Type: "string", Queryable: true},
		{Key: "newEmisFlag", Label: "新 EMIS 标识", Type: "string", Queryable: false},
		{Key: "twiceTriage", Label: "二次分诊标识", Type: "string", Queryable: true},
		{Key: "state", Label: "患者状态", Type: "string", Queryable: false},
	}
}
