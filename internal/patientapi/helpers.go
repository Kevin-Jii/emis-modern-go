package patientapi

import (
	"emis-unified-go/internal/httpresponse"
	"io"
	"net/http"
	"net/url"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
}

func (s *Server) writeMessage(w http.ResponseWriter, code int, message string) {
	httpresponse.WriteMessage(w, code, message)
}

func defaultErrorCode(status int) string { return httpresponse.DefaultErrorCode(status) }

func decodeStrictJSON(r *http.Request, target any) error {
	return httpresponse.DecodeStrictJSON(r, target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	return httpresponse.DecodeStrictJSONReader(reader, target)
}

func firstValue(values url.Values, keys ...string) string {
	return httpresponse.FirstValue(values, keys...)
}

func int64Value(value string) int64 { return httpresponse.Int64Value(value) }
