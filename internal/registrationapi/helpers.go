package registrationapi

import (
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"errors"
	"net/http"
	"net/url"
	"strconv"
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

func firstValue(values url.Values, keys ...string) string {
	return httpresponse.FirstValue(values, keys...)
}

func int64Value(value string) int64 { return httpresponse.Int64Value(value) }

func (s *Server) writeMessage(w http.ResponseWriter, code int, message string) {
	httpresponse.WriteMessage(w, code, message)
}

func defaultErrorCode(status int) string { return httpresponse.DefaultErrorCode(status) }

func requiredVersion(r *http.Request) (int64, error) {
	return positivePathID(r.URL.Query().Get("version"))
}

func positivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive ID")
	}
	return value, nil
}
