package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/infusionlabel"
)

func TestInfusionLabelRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/nurse-workstation/infusion-labels", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestInfusionLabelQueryUsesSafeDefaults(t *testing.T) {
	query, err := infusionLabelQuery(httptest.NewRequest(http.MethodGet, "/?executionDate=2026-07-21", nil))
	if err != nil {
		t.Fatal(err)
	}
	if query.PageNumber != 1 || query.PageSize != 15 || query.PrintStatus != infusionlabel.PrintStatusUnprinted {
		t.Fatalf("unexpected query defaults: %#v", query)
	}
}

func TestInfusionLabelQueryRejectsInvalidPageAndEncounter(t *testing.T) {
	for _, target := range []string{"/?pageSize=101", "/?emgSeq=not-a-number", "/?pageNum=0"} {
		if _, err := infusionLabelQuery(httptest.NewRequest(http.MethodGet, target, nil)); err == nil {
			t.Fatalf("invalid query must fail: %s", target)
		}
	}
}
