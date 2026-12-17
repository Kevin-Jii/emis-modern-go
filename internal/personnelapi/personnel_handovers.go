package personnelapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"fmt"
	"net/http"
)

// apiProjectPersonnelNurseHandovers 处理人员护士交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelNurseHandovers(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandovers(w, r, 1, model.PersonnelShiftChangeModule)
}

// apiProjectPersonnelDoctorHandovers 处理人员医生交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorHandovers(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandovers(w, r, 0, model.PersonnelDoctorHandoverModule)
}

// apiProjectPersonnelHandovers 处理人员交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandovers(w http.ResponseWriter, r *http.Request, jobFlag int, module string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) || !s.requirePersonnelPermission(w, user, projectID, module, authz.PermQuery) {
		return
	}
	query, err := personnelHandoverQuery(r, jobFlag)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelHandovers(r.Context(), projectID, user, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询交接记录失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, module)
}

// apiProjectPersonnelNurseHandoverMutation 处理人员护士交接班变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelNurseHandoverMutation(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverMutation(w, r, 1, model.PersonnelShiftChangeModule)
}

// apiProjectPersonnelDoctorHandoverMutation 处理人员医生交接班变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorHandoverMutation(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverMutation(w, r, 0, model.PersonnelDoctorHandoverModule)
}

// apiProjectPersonnelHandoverMutation 处理人员交接班变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandoverMutation(w http.ResponseWriter, r *http.Request, jobFlag int, module string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		permission, action := authz.PermCreate, "create"
		if r.Method == http.MethodPut {
			permission, action = authz.PermUpdate, "update"
		}
		if !s.requirePersonnelPermission(w, user, projectID, module, permission) {
			return
		}
		var input model.PersonnelHandoverInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		input.JobFlag = jobFlag
		if personnelHandoverInputInvalid(input, r.Method == http.MethodPut) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "交接人员、班次、明细或 version 无效")
			return
		}
		var value model.PersonnelHandover
		var err error
		if r.Method == http.MethodPost {
			value, err = s.store.CreatePersonnelHandoverAudited(r.Context(), projectID, user, input,
				personnelAuditEvent(r, module, action, "新增交接记录"))
		} else {
			value, err = s.store.UpdatePersonnelHandoverAudited(r.Context(), projectID, user, input,
				personnelAuditEvent(r, module, action, fmt.Sprintf("更新交接记录 %d", input.JJID)))
		}
		if err != nil {
			s.writePersonnelError(w, err, "保存交接记录失败")
			return
		}
		status := http.StatusOK
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
		s.writeJSON(w, status, map[string]any{"code": 200, "message": "success", "data": value})
	case http.MethodDelete:
		if !s.requirePersonnelPermission(w, user, projectID, module, authz.PermDelete) {
			return
		}
		handoverID, version, err := personnelDeleteIdentity(r, "jjid")
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 jjid 和 version")
			return
		}
		if err := s.store.DeletePersonnelHandoverAudited(r.Context(), projectID, handoverID, version, user,
			personnelAuditEvent(r, module, "delete", fmt.Sprintf("删除交接记录 %d", handoverID))); err != nil {
			s.writePersonnelError(w, err, "删除交接记录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		personnelMethodNotAllowed(w, s, "POST, PUT, DELETE")
	}
}

// apiProjectPersonnelNurseHandoverDetail 处理人员护士交接班详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelNurseHandoverDetail(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverDetail(w, r, 1, model.PersonnelShiftChangeModule)
}

// apiProjectPersonnelDoctorHandoverDetail 处理人员医生交接班详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorHandoverDetail(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverDetail(w, r, 0, model.PersonnelDoctorHandoverModule)
}

// apiProjectPersonnelHandoverDetail 处理人员交接班详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandoverDetail(w http.ResponseWriter, r *http.Request, jobFlag int, module string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) || !s.requirePersonnelPermission(w, user, projectID, module, authz.PermQuery) {
		return
	}
	handoverID, err := apihelper.PositivePathID(r.URL.Query().Get("jjid"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "jjid 无效")
		return
	}
	value, err := s.store.GetPersonnelHandover(r.Context(), projectID, handoverID, user)
	if err != nil {
		s.writePersonnelError(w, err, "查询交接详情失败")
		return
	}
	if value.JobFlag != jobFlag {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "交接记录不存在")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"jiaoJieBan": value, "jieBanMxList": value.Details,
	}})
}

// apiProjectPersonnelDoctorSearch 处理人员医生检索接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorSearch(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelDoctorHandoverModule, authz.PermQuery) {
		return
	}
	values, err := s.store.SearchPersonnelDoctors(r.Context(), projectID, user, r.URL.Query().Get("condition"))
	if err != nil {
		s.writePersonnelError(w, err, "查询医生列表失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": values})
}

// apiProjectPersonnelHandoverAffirm 处理人员交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandoverAffirm(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPost) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelDoctorHandoverModule, authz.PermUpdate) {
		return
	}
	var input struct {
		JJID    int64 `json:"jjid"`
		Version int64 `json:"version"`
	}
	if err := decodeStrictJSON(r, &input); err != nil || input.JJID <= 0 || input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "jjid 和 version 无效")
		return
	}
	value, err := s.store.AffirmPersonnelHandoverAudited(r.Context(), projectID, input.JJID, input.Version, user,
		personnelAuditEvent(r, model.PersonnelDoctorHandoverModule, "affirm", fmt.Sprintf("确认接班 %d", input.JJID)))
	if err != nil {
		s.writePersonnelError(w, err, "确认接班失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
}
