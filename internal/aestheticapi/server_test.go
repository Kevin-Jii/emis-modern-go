package aestheticapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/model"
)

type fakeVerifier struct {
	user  model.User
	err   error
	token string
	calls int
}

type permissionListRepository struct {
	aesthetic.Repository
}

func (permissionListRepository) List(_ context.Context, _ int64, _ string, query aesthetic.PageQuery) (aesthetic.Page, error) {
	return aesthetic.Page{Items: []map[string]any{}, Page: query.Page, PageSize: query.PageSize}, nil
}

type queryCaptureRepository struct {
	aesthetic.Repository
	resource string
	query    aesthetic.PageQuery
}

func (r *queryCaptureRepository) List(_ context.Context, _ int64, resource string, query aesthetic.PageQuery) (aesthetic.Page, error) {
	r.resource = resource
	r.query = query
	return aesthetic.Page{Items: []map[string]any{}, Page: query.Page, PageSize: query.PageSize}, nil
}

func (v *fakeVerifier) Verify(_ context.Context, token string) (identity.Principal, error) {
	v.calls++
	v.token = token
	return model.PrincipalFromUser(v.user), v.err
}

func TestHealthDoesNotRequireIdentity(t *testing.T) {
	verifier := &fakeVerifier{}
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if verifier.calls != 0 {
		t.Fatal("health endpoint must not call the identity service")
	}
}

func TestBootstrapAuthenticatesAndChecksProjectAccess(t *testing.T) {
	verifier := &fakeVerifier{user: model.User{
		ID: 7, ProjectRoles: map[int64][]string{12: {"aesthetic-consultant"}},
	}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer signed-token")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if verifier.calls != 1 || verifier.token != "signed-token" {
		t.Fatalf("unexpected verification: calls=%d token=%q", verifier.calls, verifier.token)
	}
	var payload struct {
		Data aesthetic.Bootstrap `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.ProjectID != 12 || len(payload.Data.Modules) != 9 {
		t.Fatalf("unexpected payload: %+v", payload.Data)
	}
}

func TestBootstrapRejectsMissingBearerToken(t *testing.T) {
	verifier := &fakeVerifier{}
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil))
	if response.Code != http.StatusUnauthorized || verifier.calls != 0 {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, verifier.calls, response.Body.String())
	}
}

func TestBootstrapRejectsInactiveToken(t *testing.T) {
	verifier := &fakeVerifier{err: errors.New("inactive")}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer expired")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBootstrapRejectsUserOutsideProject(t *testing.T) {
	verifier := &fakeVerifier{user: model.User{ID: 7, ProjectRoles: map[int64][]string{99: {"viewer"}}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBootstrapRejectsInvalidProjectID(t *testing.T) {
	verifier := &fakeVerifier{}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/not-a-number/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || verifier.calls != 0 {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, verifier.calls, response.Body.String())
	}
}

func TestListPassesBusinessFiltersToRepository(t *testing.T) {
	repository := &queryCaptureRepository{}
	verifier := &fakeVerifier{user: model.User{ID: 7, ProjectAdmins: map[int64]bool{12: true}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/appointments?page=2&pageSize=75&q=A-1&status=CONFIRMED&source=ONLINE&startDate=2026-08-01&endDate=2026-08-31&customerId=8", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(repository), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if repository.resource != "appointments" {
		t.Fatalf("resource=%q", repository.resource)
	}
	want := aesthetic.PageQuery{
		Page: 2, PageSize: 75, Query: "A-1", Status: "CONFIRMED", Source: "ONLINE",
		StartDate: "2026-08-01", EndDate: "2026-08-31", CustomerID: 8,
	}
	if repository.query != want {
		t.Fatalf("query=%+v want=%+v", repository.query, want)
	}
}

func TestSensitiveRoutesUseRequiredPermissionBits(t *testing.T) {
	tests := []struct {
		method string
		path   string
		module string
		bit    uint64
	}{
		{http.MethodGet, "/api/v1/projects/12/aesthetic/customers", "AESTHETIC_CUSTOMER", authz.PermQuery},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/catalog/items", "AESTHETIC_CATALOG", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/packages", "AESTHETIC_CATALOG", authz.PermCreate},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/customer-packages", "AESTHETIC_CATALOG", authz.PermQuery},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/resources", "AESTHETIC_CATALOG", authz.PermCreate},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/stores", "AESTHETIC_CUSTOMER", authz.PermQuery},
		{http.MethodPut, "/api/v1/projects/12/aesthetic/stores/7", "AESTHETIC_CUSTOMER", authz.PermUpdate},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/platform-store-mappings", "AESTHETIC_CUSTOMER", authz.PermQuery},
		{http.MethodPut, "/api/v1/projects/12/aesthetic/platform-store-mappings/7", "AESTHETIC_CUSTOMER", authz.PermUpdate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/customer-ownerships", "AESTHETIC_CUSTOMER", authz.PermCreate},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/customer-service-relations", "AESTHETIC_CUSTOMER", authz.PermQuery},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/work-schedules", "AESTHETIC_APPOINTMENT", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/visit-receptions", "AESTHETIC_APPOINTMENT", authz.PermCreate},
		{http.MethodPut, "/api/v1/projects/12/aesthetic/shift-definitions/7", "AESTHETIC_APPOINTMENT", authz.PermUpdate},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/employee-schedules", "AESTHETIC_APPOINTMENT", authz.PermQuery},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/appointments", "AESTHETIC_APPOINTMENT", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/consultations", "AESTHETIC_CONSULTATION", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/consultations/7/transitions", "AESTHETIC_CONSULTATION", authz.PermUpdate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/treatment-plans/7/transitions", "AESTHETIC_CONSULTATION", authz.PermApprove},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/orders", "AESTHETIC_ORDER", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/orders/7/payments/offline", "AESTHETIC_CASHIER", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/payments/7/refunds", "AESTHETIC_CASHIER", authz.PermApprove},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/consent-templates", "AESTHETIC_TREATMENT", authz.PermCreate},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/treatments/7/corrections", "AESTHETIC_TREATMENT", authz.PermApprove},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/followups", "AESTHETIC_FOLLOWUP", authz.PermCreate},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/dashboard", "AESTHETIC_REPORT", authz.PermQuery},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/imports/preview", "AESTHETIC_IMPORT", authz.PermImport},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/imports/7/commit", "AESTHETIC_IMPORT", authz.PermApprove},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/daily-closes/7/reopen-requests", "AESTHETIC_CASHIER", authz.PermApprove},
		{http.MethodPost, "/api/v1/projects/12/aesthetic/daily-closes/reopen-requests/8/approve", "AESTHETIC_CASHIER", authz.PermApprove},
		{http.MethodGet, "/api/v1/projects/12/aesthetic/daily-close-reopen-requests?status=PENDING", "AESTHETIC_CASHIER", authz.PermQuery},
	}
	for _, test := range tests {
		request := httptest.NewRequest(test.method, test.path, nil)
		module, bit := routePermission(request)
		if module != test.module || bit != test.bit {
			t.Errorf("%s %s permission = %s/%d, want %s/%d", test.method, test.path, module, bit, test.module, test.bit)
		}
	}
}

func TestImportPreviewRejectsUserWithoutImportBit(t *testing.T) {
	verifier := &fakeVerifier{user: model.User{
		ID: 7,
		ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, "AESTHETIC_IMPORT", authz.PermissionMaskCode(authz.PermQuery))},
		},
	}}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/aesthetic/imports/preview", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestListPermissionsComeFromVerifiedProjectPermissions(t *testing.T) {
	const projectID int64 = 12
	ordinaryMask := authz.PermQuery | authz.PermCreate | authz.PermExport
	tests := []struct {
		name string
		user model.User
		want aesthetic.Permissions
	}{
		{
			name: "ordinary role",
			user: model.User{ID: 7, ProjectPermissions: map[int64][]string{
				projectID: {authz.BusinessCode(projectID, "AESTHETIC_CUSTOMER", authz.PermissionMaskCode(ordinaryMask))},
			}},
			want: aesthetic.Permissions{Query: true, Create: true, Export: true},
		},
		{
			name: "project administrator",
			user: model.User{ID: 8, ProjectAdmins: map[int64]bool{projectID: true}},
			want: aesthetic.Permissions{Query: true, Create: true, Update: true, Delete: true, Export: true, Import: true, Approve: true},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/customers", nil)
			request.Header.Set("Authorization", "Bearer valid")
			response := httptest.NewRecorder()
			New(aesthetic.NewService(permissionListRepository{}), &fakeVerifier{user: test.user}).ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var payload struct {
				Data aesthetic.Page `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Data.Permissions != test.want {
				t.Fatalf("permissions=%+v want=%+v", payload.Data.Permissions, test.want)
			}
		})
	}
}
