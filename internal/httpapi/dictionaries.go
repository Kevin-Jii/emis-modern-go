// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：dictionaries.go
// 功能说明：负责字典相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/dictionary"
	"emis-unified-go/internal/model"
)

// apiProjectDictionaryItems 处理字典接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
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
	if !apihelper.AttachCampusContextForProject(w, r, user, projectID) {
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

// requireDictionaryPermission 校验并取得字典权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireDictionaryPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasAnyBusinessPermission(user, projectID, authz.PermQuery) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区业务字典查询权限")
	return false
}
