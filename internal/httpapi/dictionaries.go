package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/dictionary"
	"emis-unified-go/internal/model"
)

// apiProjectDictionaryItems returns active project reference values grouped by
// type code. Input comes from the project path and typeCodes query parameter;
// the read has no transaction, audit mutation, or external-system side effect.
func (s *Server) apiProjectDictionaryItems(w http.ResponseWriter, r *http.Request) {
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
	if !s.requireDictionaryPermission(w, user, projectID) {
		return
	}
	result, err := s.dictionaryService.List(r.Context(), projectID, r.URL.Query().Get("typeCodes"))
	if errors.Is(err, dictionary.ErrInvalidTypeCodes) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "typeCodes 必须包含 1 至 100 个有效字典类型编码")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询业务字典失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": result,
	})
}

// requireDictionaryPermission permits shared, non-sensitive reference reads
// only when the user has a Query bit in at least one module of the same project.
func (s *Server) requireDictionaryPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasAnyBusinessPermission(user, projectID, authz.PermQuery) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区业务字典查询权限")
	return false
}
