package equipmentapi

import (
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/integration"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
}

func (s *Server) writeExternalError(w http.ResponseWriter, err error) {
	status := integration.HTTPStatus(err)
	s.writeAPIError(w, status, integration.PublicErrorCode(err), "外部系统暂时不可用")
}

func decodeStrictJSON(r *http.Request, target any) error {
	return httpresponse.DecodeStrictJSON(r, target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	return httpresponse.DecodeStrictJSONReader(reader, target)
}

func positiveIntWithDefault(raw string, fallback int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}
