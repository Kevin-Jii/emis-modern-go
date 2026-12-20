package firstaidapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestFirstAidPatientRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil)
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/first-aid/patients?centerType=stroke"},
		{http.MethodPost, "/api/v1/projects/12/first-aid/patients"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/patients/9?centerType=stroke"},
		{http.MethodPut, "/api/v1/projects/12/first-aid/patients/9"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/patients/9/encounters"},
		{http.MethodPost, "/api/v1/projects/12/first-aid/encounters/7/transitions"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

func TestFirstAidPatientQuery(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?centerType=chest-pain&status=completed&pageNum=2&pageSize=50&startTime=2026-07-01T08:00&endTime=2026-07-29T18:00", nil)
	query, err := firstAidPatientQuery(request)
	if err != nil {
		t.Fatal(err)
	}
	if query.CenterType != "chest-pain" || query.Status != "COMPLETED" || query.PageNum != 2 || query.PageSize != 50 {
		t.Fatalf("unexpected query: %#v", query)
	}
	if query.StartTime != "2026-07-01 08:00:00" || query.EndTime != "2026-07-29 18:00:00" {
		t.Fatalf("unexpected normalized time range: %#v", query)
	}
}

func TestFirstAidPatientQueryRequiresCenter(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?pageNum=1&pageSize=20", nil)
	if _, err := firstAidPatientQuery(request); err == nil {
		t.Fatal("centerType must be required")
	}
}
