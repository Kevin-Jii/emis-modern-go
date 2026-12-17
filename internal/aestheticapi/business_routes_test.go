package aestheticapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/model"
)

type businessRouteRepository struct {
	aesthetic.Repository
	commitCalls   int
	approveCalls  int
	listResource  string
	listQuery     aesthetic.PageQuery
	dailyCloseErr error
}

func (r *businessRouteRepository) List(_ context.Context, _ int64, resource string, query aesthetic.PageQuery) (aesthetic.Page, error) {
	r.listResource = resource
	r.listQuery = query
	return aesthetic.Page{
		Items: []map[string]any{{"reopenRequestId": int64(8), "dailyClosureId": int64(5), "status": "PENDING", "version": int64(4)}},
		Total: 1, Page: query.Page, PageSize: query.PageSize,
	}, nil
}

func (r *businessRouteRepository) CommitImport(_ context.Context, actor aesthetic.Actor, importID, version int64, key string) (aesthetic.ImportJob, error) {
	r.commitCalls++
	return aesthetic.ImportJob{ID: importID, ProjectID: actor.ProjectID, Status: "COMPLETED", Version: version + 1}, nil
}

func (r *businessRouteRepository) ListImportErrors(_ context.Context, projectID, importID int64, query aesthetic.PageQuery) (aesthetic.Page, error) {
	return aesthetic.Page{
		Items: []map[string]any{{"rowNumber": int64(3), "errorCode": "EMPTY_ROW", "errorMessage": "empty", "data": map[string]any{"name": ""}}},
		Total: 1, Page: query.Page, PageSize: query.PageSize,
	}, nil
}

func (r *businessRouteRepository) ApproveDailyCloseReopen(_ context.Context, actor aesthetic.Actor, requestID, version int64, input aesthetic.DailyCloseReopenApprovalInput) (aesthetic.DailyCloseReopenRequest, error) {
	r.approveCalls++
	return aesthetic.DailyCloseReopenRequest{ID: requestID, ProjectID: actor.ProjectID, DailyClosureID: 5, Status: "APPROVED", ApprovalReason: input.Reason, Version: version + 1}, nil
}

func (r *businessRouteRepository) GetDailyClose(_ context.Context, _ int64, _ string) (aesthetic.DailyClose, error) {
	return aesthetic.DailyClose{}, r.dailyCloseErr
}

func adminVerifier(projectID int64) *fakeVerifier {
	return &fakeVerifier{user: model.User{ID: 7, RealName: "Operator", ProjectAdmins: map[int64]bool{projectID: true}}}
}

func TestCommitImportRequiresVersionAndIdempotencyKey(t *testing.T) {
	repository := &businessRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))

	missingVersion := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/imports/9/commit", nil)
	missingVersion.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, missingVersion)
	if response.Code != http.StatusPreconditionRequired || repository.commitCalls != 0 {
		t.Fatalf("missing version: status=%d calls=%d body=%s", response.Code, repository.commitCalls, response.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/imports/9/commit", nil)
	request.Header.Set("Authorization", "Bearer valid")
	request.Header.Set("If-Match", `"1"`)
	request.Header.Set("Idempotency-Key", "import-commit-9")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.commitCalls != 1 || response.Header().Get("ETag") != `"2"` {
		t.Fatalf("commit: status=%d calls=%d etag=%q body=%s", response.Code, repository.commitCalls, response.Header().Get("ETag"), response.Body.String())
	}
}

func TestImportErrorsCanDownloadCSV(t *testing.T) {
	repository := &businessRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/imports/9/errors?format=csv", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("status=%d content-type=%q body=%s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	if body := response.Body.String(); !strings.Contains(body, "rowNumber,errorCode,errorMessage,data") || !strings.Contains(body, "EMPTY_ROW") {
		t.Fatalf("unexpected CSV: %s", body)
	}
}

func TestDailyCloseReopenApprovalUsesIfMatch(t *testing.T) {
	repository := &businessRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/daily-closes/reopen-requests/8/approve", strings.NewReader(`{"reason":"finance correction approved"}`))
	request.Header.Set("Authorization", "Bearer valid")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", `"4"`)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.approveCalls != 1 || response.Header().Get("ETag") != `"5"` {
		t.Fatalf("status=%d calls=%d etag=%q body=%s", response.Code, repository.approveCalls, response.Header().Get("ETag"), response.Body.String())
	}
}

func TestDailyCloseOptionalLookupReturnsNullOnlyForMissingRecord(t *testing.T) {
	repository := &businessRouteRepository{dailyCloseErr: aesthetic.ErrNotFound}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))

	optionalRequest := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/daily-closes/2026-08-16?allowMissing=true", nil)
	optionalRequest.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, optionalRequest)
	var envelope map[string]any
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &envelope) != nil || envelope["data"] != nil || envelope["requestId"] == "" || envelope["timestamp"] == nil {
		t.Fatalf("optional lookup: status=%d body=%s", response.Code, response.Body.String())
	}

	strictRequest := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/daily-closes/2026-08-16", nil)
	strictRequest.Header.Set("Authorization", "Bearer valid")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, strictRequest)
	if response.Code != http.StatusNotFound {
		t.Fatalf("strict lookup: status=%d body=%s", response.Code, response.Body.String())
	}

	repository.dailyCloseErr = aesthetic.ErrInvalidInput
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, optionalRequest)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("optional non-404 error: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDailyCloseReopenRequestsCanBeDiscovered(t *testing.T) {
	repository := &businessRouteRepository{}
	handler := New(aesthetic.NewService(repository), adminVerifier(12))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/daily-close-reopen-requests?status=PENDING&page=2&pageSize=10", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if repository.listResource != "daily-close-reopen-requests" || repository.listQuery.Status != "PENDING" || repository.listQuery.Page != 2 || repository.listQuery.PageSize != 10 {
		t.Fatalf("unexpected list call: resource=%q query=%+v", repository.listResource, repository.listQuery)
	}
	body := response.Body.String()
	if !strings.Contains(body, `"reopenRequestId":8`) || !strings.Contains(body, `"approve":true`) {
		t.Fatalf("list response is missing request or approve permission: %s", body)
	}
}
