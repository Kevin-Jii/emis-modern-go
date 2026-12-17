package formsapi

import (
	"net/http"

	"emis-unified-go/internal/httpresponse"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
}

func int64Value(value string) int64 { return httpresponse.Int64Value(value) }
