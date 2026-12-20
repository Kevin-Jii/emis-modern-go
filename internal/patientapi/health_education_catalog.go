// Package patientapi 提供健康教育目录维护 REST。
package patientapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/patientstore"
)

func (s *Server) registerHealthEducationCatalogRoutes(project chi.Router) {
	// GET /health-education/items：查询健康教育目录维护列表。
	project.Get("/health-education/items", s.apiProjectHealthEducationCatalogItems)
	// POST /health-education/items：新增健康教育目录条目。
	project.Post("/health-education/items", s.apiProjectHealthEducationCatalogItems)
	// GET /health-education/items/{itemId}：查询健康教育目录条目。
	project.Get("/health-education/items/{itemId}", s.apiProjectHealthEducationCatalogItem)
	// PUT /health-education/items/{itemId}：更新健康教育目录条目。
	project.Put("/health-education/items/{itemId}", s.apiProjectHealthEducationCatalogItem)
	// DELETE /health-education/items/{itemId}：删除健康教育目录条目。
	project.Delete("/health-education/items/{itemId}", s.apiProjectHealthEducationCatalogItem)
}

func (s *Server) apiProjectHealthEducationCatalogItems(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.apiProjectHealthEducationCatalogItemList(w, r)
		return
	}
	s.apiProjectHealthEducationCatalogItemCreate(w, r)
}

func (s *Server) apiProjectHealthEducationCatalogItemList(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.patientOperationProjectContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	query, err := healthEducationCatalogItemQueryFromRequest(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	items, err := s.store.ListHealthEducationCatalogItems(r.Context(), projectID, user, query)
	if err != nil {
		s.writeHealthEducationCatalogError(w, err, "查询健康教育目录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": model.HealthEducationCatalogItemPage{
		Items: items,
		Permissions: model.HealthEducationCatalogPermissions{
			Read:   true,
			Create: authz.HasBusinessPermission(user, projectID, model.PatientOperationsPermissionModule, authz.PermCreate),
			Update: authz.HasBusinessPermission(user, projectID, model.PatientOperationsPermissionModule, authz.PermUpdate),
			Delete: authz.HasBusinessPermission(user, projectID, model.PatientOperationsPermissionModule, authz.PermDelete),
		},
	}})
}

func (s *Server) apiProjectHealthEducationCatalogItemCreate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.patientOperationProjectContext(w, r, authz.PermCreate)
	if !ok {
		return
	}
	var input model.HealthEducationCatalogItemInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input = model.NormalizeHealthEducationCatalogItemInput(input, true)
	if err := model.ValidateHealthEducationCatalogItemInput(input, true); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CreateHealthEducationCatalogItemAudited(r.Context(), projectID, user, input,
		patientOperationAuditEvent(r, "create_health_education_item", "新增健康教育目录 "+input.ItemNo))
	if err != nil {
		s.writeHealthEducationCatalogError(w, err, "新增健康教育目录失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "新增成功", "data": created})
}

func (s *Server) apiProjectHealthEducationCatalogItem(w http.ResponseWriter, r *http.Request) {
	permission := authz.PermQuery
	switch r.Method {
	case http.MethodPut:
		permission = authz.PermUpdate
	case http.MethodDelete:
		permission = authz.PermDelete
	}
	projectID, user, ok := s.patientOperationProjectContext(w, r, permission)
	if !ok {
		return
	}
	itemID, err := strconv.ParseInt(chi.URLParam(r, "itemId"), 10, 64)
	if err != nil || itemID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "itemId 必须是有效的目录条目 ID")
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, err := s.store.GetHealthEducationCatalogItem(r.Context(), projectID, itemID, user)
		if err != nil {
			s.writeHealthEducationCatalogError(w, err, "查询健康教育目录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": item})
	case http.MethodPut:
		var input model.HealthEducationCatalogItemInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		input = model.NormalizeHealthEducationCatalogItemInput(input, false)
		if err := model.ValidateHealthEducationCatalogItemInput(input, false); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.store.UpdateHealthEducationCatalogItemAudited(r.Context(), projectID, itemID, user, input,
			patientOperationAuditEvent(r, "update_health_education_item", "更新健康教育目录 "+strconv.FormatInt(itemID, 10)))
		if err != nil {
			s.writeHealthEducationCatalogError(w, err, "更新健康教育目录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case http.MethodDelete:
		version, err := apihelper.RequiredVersion(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除健康教育目录必须携带有效 version")
			return
		}
		err = s.store.DeleteHealthEducationCatalogItemAudited(r.Context(), projectID, itemID, version, user,
			patientOperationAuditEvent(r, "delete_health_education_item", "删除健康教育目录 "+strconv.FormatInt(itemID, 10)))
		if err != nil {
			s.writeHealthEducationCatalogError(w, err, "删除健康教育目录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func healthEducationCatalogItemQueryFromRequest(r *http.Request) (model.HealthEducationCatalogItemQuery, error) {
	query := model.HealthEducationCatalogItemQuery{
		Keyword:  strings.TrimSpace(r.URL.Query().Get("keyword")),
		ParentNo: strings.TrimSpace(r.URL.Query().Get("parentNo")),
	}
	rawState := strings.TrimSpace(r.URL.Query().Get("enableState"))
	if rawState == "" {
		return query, nil
	}
	state, err := strconv.Atoi(rawState)
	if err != nil || !model.ValidHealthEducationEnableState(state) {
		return model.HealthEducationCatalogItemQuery{}, errors.New("enableState 仅支持 0、1 或 3")
	}
	query.EnableState = &state
	return query, nil
}

func (s *Server) writeHealthEducationCatalogError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrConflict), errors.Is(err, patientstore.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "目录条目状态已变化，或编号冲突、仍有下级条目，请刷新后重试")
	case errors.Is(err, domainerr.ErrAccessDenied), errors.Is(err, patientstore.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "健康教育目录不在当前数据权限范围内")
	case errors.Is(err, domainerr.ErrNotFound), errors.Is(err, patientstore.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "健康教育目录条目或上级条目不存在")
	default:
		if err != nil && (strings.Contains(err.Error(), "不能为空") || strings.Contains(err.Error(), "长度超过") || strings.Contains(err.Error(), "仅支持") || strings.Contains(err.Error(), "version")) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
