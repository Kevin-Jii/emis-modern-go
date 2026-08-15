// Package aestheticapi exposes the independent aesthetic service over HTTP.
package aestheticapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/identity"
)

type Server struct {
	service  *aesthetic.Service
	verifier identity.Verifier
}

type responseEnvelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func New(service *aesthetic.Service, verifier identity.Verifier) http.Handler {
	if service == nil {
		service = aesthetic.NewService()
	}
	server := &Server{service: service, verifier: verifier}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /api/v1/projects/{projectId}/aesthetic/bootstrap", server.bootstrap)
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, responseEnvelope{Data: map[string]string{
		"status": "ok", "service": "aesthetic",
	}})
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	projectID, err := identity.ProjectID(r.PathValue("projectId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", "项目标识无效")
		return
	}
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "需要有效的 Bearer 访问令牌")
		return
	}
	if s.verifier == nil {
		writeError(w, http.StatusServiceUnavailable, "IDENTITY_SERVICE_UNAVAILABLE", "身份认证服务暂时不可用")
		return
	}
	user, err := s.verifier.Verify(r.Context(), token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "访问令牌无效或已失效")
		return
	}
	if !identity.HasProjectAccess(user, projectID) {
		writeError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "无权访问该项目")
		return
	}

	result, err := s.service.Bootstrap(r.Context(), projectID)
	if err != nil {
		if errors.Is(err, aesthetic.ErrInvalidProject) {
			writeError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", "项目标识无效")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
		return
	}
	writeJSON(w, http.StatusOK, responseEnvelope{Data: result})
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: apiError{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
