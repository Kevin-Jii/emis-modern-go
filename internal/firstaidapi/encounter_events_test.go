package firstaidapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/firstaid"
	"emis-unified-go/internal/model"
)

type encounterEventsRepository struct {
	firstaid.Repository
	events          []firstaid.FirstAidEncounterEvent
	err             error
	lastProjectID   int64
	lastEncounterID int64
}

func (r *encounterEventsRepository) ListFirstAidEncounterEvents(_ context.Context, projectID int64, _ model.User, encounterID int64) ([]firstaid.FirstAidEncounterEvent, error) {
	r.lastProjectID = projectID
	r.lastEncounterID = encounterID
	if r.err != nil {
		return nil, r.err
	}
	if r.events == nil {
		return []firstaid.FirstAidEncounterEvent{}, nil
	}
	return r.events, nil
}

func firstAidPatientQueryUser(projectID int64) model.User {
	return model.User{
		ID:           7,
		ProjectRoles: map[int64][]string{projectID: {"staff"}},
		ProjectPermissions: map[int64][]string{
			projectID: {authz.BusinessCode(projectID, firstaid.FirstAidPatientModule, authz.PermissionMaskCode(authz.PermQuery))},
		},
	}
}

func encounterEventsRouter(user model.User, authenticated bool, repository firstaid.Repository) http.Handler {
	var currentUser func(*http.Request) (model.User, bool)
	if authenticated {
		currentUser = func(*http.Request) (model.User, bool) { return user, true }
	}
	server := New(firstaid.NewService(repository), currentUser, nil)
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func TestFirstAidEncounterEventsRequireQueryPermission(t *testing.T) {
	user := model.User{ID: 7, ProjectRoles: map[int64][]string{12: {"staff"}}}
	router := encounterEventsRouter(user, true, &encounterEventsRepository{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events", nil))
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFirstAidEncounterEventsRejectCrossProjectAccess(t *testing.T) {
	router := encounterEventsRouter(firstAidPatientQueryUser(13), true, &encounterEventsRepository{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events", nil))
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "PROJECT_ACCESS_DENIED") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFirstAidEncounterEventsRejectInvalidEncounterID(t *testing.T) {
	router := encounterEventsRouter(firstAidPatientQueryUser(12), true, &encounterEventsRepository{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/abc/events", nil))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFirstAidEncounterEventsReturnExistingRows(t *testing.T) {
	repository := &encounterEventsRepository{events: []firstaid.FirstAidEncounterEvent{{
		ID: 21, EncounterID: 7, EventType: "STATUS_CHANGED", FromStatus: "REGISTERED", ToStatus: "IN_TREATMENT",
		Note: "开始救治", ActorID: 7, ActorName: "值班医生", OccurredAt: "2026-12-20T10:00:00", CreatedAt: "2026-12-20T10:00:00",
	}}}
	router := encounterEventsRouter(firstAidPatientQueryUser(12), true, repository)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if repository.lastProjectID != 12 || repository.lastEncounterID != 7 {
		t.Fatalf("repository args project=%d encounter=%d", repository.lastProjectID, repository.lastEncounterID)
	}
	var payload struct {
		Data []firstaid.FirstAidEncounterEvent `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data) != 1 || payload.Data[0].ID != 21 || payload.Data[0].EventType != "STATUS_CHANGED" {
		t.Fatalf("unexpected events: %#v", payload.Data)
	}
}

func TestFirstAidEncounterEventsReturnEmptyTimeline(t *testing.T) {
	router := encounterEventsRouter(firstAidPatientQueryUser(12), true, &encounterEventsRepository{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"data":[]`) {
		t.Fatalf("empty timeline must return an empty array: %s", response.Body.String())
	}
}

func TestFirstAidEncounterEventsSurfaceStoreErrors(t *testing.T) {
	cases := []struct {
		err       error
		status    int
		errorCode string
	}{
		{domainerr.ErrNotFound, http.StatusNotFound, "NOT_FOUND"},
		{domainerr.ErrAccessDenied, http.StatusForbidden, "DATA_SCOPE_DENIED"},
		{domainerr.ErrConflict, http.StatusConflict, "VERSION_CONFLICT"},
	}
	for _, testCase := range cases {
		router := encounterEventsRouter(firstAidPatientQueryUser(12), true, &encounterEventsRepository{err: testCase.err})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events", nil))
		if response.Code != testCase.status || !strings.Contains(response.Body.String(), testCase.errorCode) {
			t.Fatalf("%v: status=%d body=%s", testCase.err, response.Code, response.Body.String())
		}
	}

	router := encounterEventsRouter(firstAidPatientQueryUser(12), true, &encounterEventsRepository{err: context.Canceled})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/first-aid/encounters/7/events", nil))
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "INTERNAL_ERROR") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFirstAidEncounterEventsOpenAPI(t *testing.T) {
	openapi, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(openapi)
	if !strings.Contains(text, "/v1/projects/{projectId}/first-aid/encounters/{encounterId}/events:") {
		t.Fatal("openapi must document encounter events read path")
	}
	if strings.Contains(text, "/encounters/{encounterId}/follow-ups") || strings.Contains(text, "/encounters/{encounterId}/attachments") {
		t.Fatal("openapi must not invent follow-up or attachment contracts")
	}
}
