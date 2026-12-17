package aestheticapi

import (
	"emis-unified-go/internal/aesthetic"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) closeDay(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.DailyCloseInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CloseDay(r.Context(), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) getDailyClose(w http.ResponseWriter, r *http.Request) {
	projectID, _, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	value, err := s.service.Repository().GetDailyClose(r.Context(), projectID, r.PathValue("businessDate"))
	if errors.Is(err, aesthetic.ErrNotFound) && r.URL.Query().Get("allowMissing") == "true" {
		writeJSON(w, http.StatusOK, responseEnvelope{Data: nil})
		return
	}
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) requestDailyCloseReopen(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "dailyClosureId")
	if !ok {
		return
	}
	var input aesthetic.DailyCloseReopenInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().RequestDailyCloseReopen(r.Context(), actor, id, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) approveDailyCloseReopen(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "reopenRequestId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.DailyCloseReopenApprovalInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().ApproveDailyCloseReopen(r.Context(), actor, id, version, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	_, actor, token, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.ImportJobInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.PreviewImport(aesthetic.WithAccessToken(r.Context(), token), actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Version, err)
}

func (s *Server) commitImport(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "importJobId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	value, err := s.service.Repository().CommitImport(r.Context(), actor, id, version, key)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}

func (s *Server) listImportErrors(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "importJobId")
	if !ok {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	query := aesthetic.PageQuery{Page: page, PageSize: pageSize}
	if !strings.EqualFold(r.URL.Query().Get("format"), "csv") {
		value, err := s.service.Repository().ListImportErrors(r.Context(), principal.projectID, id, query)
		value.Permissions = permissionsForModule(principal.user, principal.projectID, "AESTHETIC_IMPORT", false)
		s.writeResult(w, http.StatusOK, value, 0, err)
		return
	}
	s.writeImportErrorsCSV(w, r, principal.projectID, id)
}

func (s *Server) writeImportErrorsCSV(w http.ResponseWriter, r *http.Request, projectID, importID int64) {
	const pageSize = 1000
	all := make([]map[string]any, 0)
	for page := 1; ; page++ {
		value, err := s.service.Repository().ListImportErrors(r.Context(), projectID, importID, aesthetic.PageQuery{Page: page, PageSize: pageSize})
		if err != nil {
			s.handleError(w, err)
			return
		}
		all = append(all, value.Items...)
		if int64(len(all)) >= value.Total || len(value.Items) == 0 {
			break
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="aesthetic-import-errors-`+strconv.FormatInt(importID, 10)+`.csv"`)
	w.WriteHeader(http.StatusOK)
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"rowNumber", "errorCode", "errorMessage", "data"})
	for _, item := range all {
		data, _ := json.Marshal(item["data"])
		_ = writer.Write([]string{formatCSVValue(item["rowNumber"]), formatCSVValue(item["errorCode"]), formatCSVValue(item["errorMessage"]), string(data)})
	}
	writer.Flush()
}

func formatCSVValue(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(toJSONScalar(value)), "\x00", ""))
}

func toJSONScalar(value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return string(payload)
}

func (s *Server) createImport(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var input aesthetic.ImportJobInput
	if !decodeRequest(w, r, &input) {
		return
	}
	value, err := s.service.Repository().CreateImportJob(r.Context(), actor, key, input)
	status := http.StatusCreated
	if value.IdempotentReplay {
		status = http.StatusOK
	}
	s.writeResult(w, status, value, value.Version, err)
}

func (s *Server) transitionImport(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.requestActor(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	id, ok := pathID(w, r, "importId")
	if !ok {
		return
	}
	version, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var input aesthetic.ImportProgressInput
	if !decodeRequest(w, r, &input) {
		return
	}
	input.Version = version
	value, err := s.service.Repository().UpdateImportJob(r.Context(), actor, id, input)
	s.writeResult(w, http.StatusOK, value, value.Version, err)
}
