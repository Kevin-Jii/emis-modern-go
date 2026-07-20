package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

// apiProjectConsultationRegistration exposes the verified project/auth
// boundary for the legacy consultation sign-in page. The data source itself is
// intentionally unavailable until its clinical contract is confirmed.
func (s *Server) apiProjectConsultationRegistration(w http.ResponseWriter, r *http.Request) {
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

	var requiredBit uint64
	switch r.URL.Path {
	case "/api/v1/projects/" + chi.URLParam(r, "projectId") + "/consultation-registration/consultants":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
			return
		}
		requiredBit = authz.PermQuery
	case "/api/v1/projects/" + chi.URLParam(r, "projectId") + "/consultation-registration/sign":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
			return
		}
		requiredBit = authz.PermApprove
	default:
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "会诊登记接口不存在")
		return
	}
	if !s.requireConsultationRegistrationPermission(w, user, projectID, requiredBit) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		rows, listErr := s.store.ListConsultationRegistrations(r.Context(), projectID, user, model.ConsultationRegistrationListQuery{
			EmployeeNo: r.URL.Query().Get("empid"),
		})
		if errors.Is(listErr, store.ErrConsultationRegistrationUnavailable) {
			s.writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "会诊登记数据源尚未完成契约确认，当前无法查询")
			return
		}
		if listErr != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询会诊登记失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
	case http.MethodPost:
		var input model.ConsultationRegistrationSignInput
		if decodeErr := decodeStrictJSON(r, &input); decodeErr != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", decodeErr.Error())
			return
		}
		if signErr := s.store.SignConsultationRegistrations(r.Context(), projectID, user, input); errors.Is(signErr, store.ErrConsultationRegistrationUnavailable) {
			s.writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "会诊审签事务尚未完成契约确认，当前无法提交")
		} else if signErr != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "提交会诊审签失败")
		} else {
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
		}
	}
}

func (s *Server) requireConsultationRegistrationPermission(w http.ResponseWriter, user model.User, projectID int64, requiredBit uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.ConsultationRegistrationModule, requiredBit) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code":       http.StatusForbidden,
		"message":    "没有该院区会诊登记的操作权限",
		"projectId":  projectID,
		"permission": authz.BusinessCode(projectID, model.ConsultationRegistrationModule, authz.PermissionMaskCode(requiredBit)),
		"errorCode":  "PERMISSION_DENIED",
	})
	return false
}
