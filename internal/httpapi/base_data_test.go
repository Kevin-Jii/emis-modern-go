package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"sort"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestRegisterBaseDataRoutesDeclaresFrontendContract(t *testing.T) {
	router := chi.NewRouter()
	server := &Server{}
	server.registerBaseDataRoutes(router)
	var routes []string
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes = append(routes, method+" "+route)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(routes)
	wanted := []string{
		"DELETE /base-data/data",
		"GET /base-data/data",
		"GET /base-data/list",
		"GET /base-data/list-condition",
		"POST /base-data/data",
		"POST /base-data/submit-approva",
		"PUT /base-data/data",
	}
	sort.Strings(wanted)
	if !reflect.DeepEqual(routes, wanted) {
		t.Fatalf("unexpected base-data routes: %#v", routes)
	}
}

func TestBaseDataPermissionsStayInsideProjectAndMapLegacyAuthors(t *testing.T) {
	mask := authz.StandardPermissionMask
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, baseDataModuleCode, authz.PermissionMaskCode(mask))},
	}}
	if got := baseDataListAuthor(user, 12, true); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("unexpected legacy listAuthor mapping: %#v", got)
	}
	if got := baseDataListAuthor(user, 13, true); len(got) != 0 {
		t.Fatalf("permissions crossed project boundary: %#v", got)
	}
	if got := baseDataListAuthor(user, 12, false); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 6}) {
		t.Fatalf("approval author must require model metadata: %#v", got)
	}
}

func TestBaseDataMutationRequiresVersionAndStripsServerFields(t *testing.T) {
	payload := map[string]any{
		"ID": json.Number("19"), "version": json.Number("4"), "modelCode": "VALID_MODEL",
		"state": "3", "createdAt": "server", "title": "真实记录",
	}
	modelCode, values, recordID, version, err := baseDataMutationPayload(payload, true)
	if err != nil {
		t.Fatal(err)
	}
	if modelCode != "VALID_MODEL" || recordID != 19 || version != 4 {
		t.Fatalf("identity contract was not preserved: %q %d %d", modelCode, recordID, version)
	}
	if !reflect.DeepEqual(values, map[string]any{"title": "真实记录"}) {
		t.Fatalf("server-owned fields leaked into dynamic values: %#v", values)
	}
	delete(payload, "version")
	if _, _, _, _, err := baseDataMutationPayload(payload, true); err == nil {
		t.Fatal("PUT payload without version must be rejected")
	}
}

func TestParseBaseDataListQueryRejectsNonStringAndOversizedPaging(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "/?conditions=%7B%22name%22%3A12%7D", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseBaseDataListQuery(request); err == nil {
		t.Fatal("non-string condition values must be rejected")
	}
	request, err = http.NewRequest(http.MethodGet, "/?pageSize=201", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseBaseDataListQuery(request); err == nil {
		t.Fatal("oversized pages must be rejected")
	}
}
