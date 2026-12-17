package personnelapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// 与 internal/httpapi 同名 helper 保持一致（域拆分过渡期各包一份）。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("personnelapi: write json response: %v", err)
	}
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
}

func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}

func equipmentPageQuery(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := positiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	return pageNum, pageSize, nil
}

func positiveIntWithDefault(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

func decodeStrictJSON(r *http.Request, target any) error {
	return decodeStrictJSONReader(io.LimitReader(r.Body, 1<<20), target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	return nil
}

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
