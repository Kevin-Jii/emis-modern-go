package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestProjectPatientPath(t *testing.T) {
	projectID, action, ok := projectPatientPath("/api/v1/projects/101/patients/fields")
	if !ok || projectID != 101 || action != "fields" {
		t.Fatalf("unexpected patient fields path: %d %q %v", projectID, action, ok)
	}
	if isProjectPatientPath("/api/v1/projects/101/patients/unknown") {
		t.Fatal("unknown patient subpath must be rejected")
	}
}

func TestPatientQueryFromLegacyValues(t *testing.T) {
	query := patientQueryFromValues(url.Values{
		"pageNum": {"2"}, "pageSize": {"60"}, "condition": {"张"},
		"startTime": {"2026-07-01"}, "endTime": {"2026-07-14"},
		"ageType": {"6"}, "ageOne": {"18"}, "ageTwo": {"65"},
		"usingBed": {"1"}, "classiFication": {"A"},
	})
	if query.PageNum != 2 || query.PageSize != 60 || query.Condition != "张" || query.AgeType != "6" || query.ClassiFication != "A" {
		t.Fatalf("unexpected patient query: %+v", query)
	}
}

func TestPatientListResponseKeepsLegacyPaginationShape(t *testing.T) {
	response := patientListResponse(model.PatientPage{Rows: []model.Patient{{EmgSeq: 7}}, Total: 1, PageNum: 1, PageSize: 20})
	if response["total"] != 1 {
		t.Fatalf("missing top-level total: %#v", response)
	}
	page, ok := response["page"].(map[string]any)
	if !ok || page["total"] != 1 {
		t.Fatalf("missing legacy page total: %#v", response)
	}
}

func TestPatientPermissionUsesQueryBitOnly(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/patients", nil)
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {authz.BusinessCode(101, "PATIENT", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requirePatientPermission(httptest.NewRecorder(), request, user, 101) {
		t.Fatal("patient query permission should pass")
	}
	denied := httptest.NewRecorder()
	if server.requirePatientPermission(denied, request, model.User{}, 101) {
		t.Fatal("unscoped user must not query patients")
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d", denied.Code)
	}
}

func TestPatientFieldDefinitionsMarkSensitiveIdentityFields(t *testing.T) {
	fields := patientFieldDefinitions()
	var foundID, foundName bool
	for _, field := range fields {
		if field.Key == "idNbr" {
			foundID = field.Sensitive
		}
		if field.Key == "cstNam" {
			foundName = field.Queryable && field.Label == "患者姓名"
		}
	}
	if !foundID || !foundName {
		t.Fatalf("patient field metadata lost sensitivity/query information")
	}
}
