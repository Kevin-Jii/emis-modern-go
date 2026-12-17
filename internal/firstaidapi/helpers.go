package firstaidapi

import (
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"io"
	"net/http"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
}

func userCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

func actionForMethod(method string) string {
	switch method {
	case http.MethodGet:
		return "read"
	case http.MethodPost:
		return "create"
	case http.MethodPut:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return ""
	}
}

func int64Value(value string) int64 { return httpresponse.Int64Value(value) }

func decodeStrictJSON(r *http.Request, target any) error {
	return httpresponse.DecodeStrictJSON(r, target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	return httpresponse.DecodeStrictJSONReader(reader, target)
}
