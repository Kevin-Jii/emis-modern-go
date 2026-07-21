package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestEmergencyHomepageRegistersAllRoutesAndRequiresAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerEmergencyHomepageRoutes)

	for _, resource := range []string{
		"hui-zong-data",
		"current-day-jzk-hz-jz-tj",
		"zjyyfzfjtj",
		"jrfzfjtj",
		"current-month-jz-qs-tj",
		"current-day24-hours-jz-qs-tj",
		"today-gh-and-liu-guan",
	} {
		path := "/api/v1/projects/12/frist/" + resource
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("unexpected unauthenticated response for %s: status=%d body=%s", resource, response.Code, response.Body.String())
		}
	}
}

func TestEmergencyHomepagePermissionIsProjectScoped(t *testing.T) {
	permission := authz.BusinessCode(12, emergencyHomepagePermissionModule, authz.PermissionMaskCode(authz.PermQuery))
	user := model.User{ProjectPermissions: map[int64][]string{12: {permission}}}
	if !authz.HasBusinessPermission(user, 12, emergencyHomepagePermissionModule, authz.PermQuery) {
		t.Fatalf("expected emergency homepage query permission %q", permission)
	}
	if authz.HasBusinessPermission(user, 13, emergencyHomepagePermissionModule, authz.PermQuery) {
		t.Fatal("emergency homepage permission must not cross projects")
	}
}

func TestEmergencyDateRangeUsesExclusiveEndAndEndpointLimit(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?starttime=2026-07-01&endtime=2026-07-02", nil)
	start, end, err := emergencyDateRange(request, 1)
	if err != nil {
		t.Fatal(err)
	}
	if start.Format("2006-01-02") != "2026-07-01" || end.Format("2006-01-02") != "2026-07-02" {
		t.Fatalf("unexpected emergency date range: %s - %s", start, end)
	}

	request = httptest.NewRequest(http.MethodGet, "/?starttime=2026-07-01&endtime=2026-07-03", nil)
	if _, _, err := emergencyDateRange(request, 1); err == nil {
		t.Fatal("day statistic must reject a range longer than one day")
	}

	request = httptest.NewRequest(http.MethodGet, "/?starttime=2026/07/01&endtime=2026-07-02", nil)
	if _, _, err := emergencyDateRange(request, 31); err == nil {
		t.Fatal("non-contract date format must be rejected")
	}
}

func TestEmergencyUnavailableStatisticIsExplicit(t *testing.T) {
	server := &Server{}
	response := httptest.NewRecorder()
	server.writeEmergencyStatisticUnavailable(response, model.EmergencyStatisticUnavailable{
		Statistic:         "hui-zong-data",
		RequiredContracts: []string{"observation lifecycle"},
		AvailableSources:  []string{"patients"},
	})
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected explicit 501, got %d", response.Code)
	}
	body := response.Body.String()
	for _, required := range []string{"STATISTIC_CONTRACT_UNAVAILABLE", "hui-zong-data", "observation lifecycle"} {
		if !strings.Contains(body, required) {
			t.Fatalf("unavailable statistic response is missing %q: %s", required, body)
		}
	}
}
