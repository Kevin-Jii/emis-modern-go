package patientapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/patientstore"
)

type healthEducationCatalogStoreStub struct {
	items []model.HealthEducationCatalogItem
	err   error
}

func (s *healthEducationCatalogStoreStub) ListPatients(context.Context, int64, model.User, model.PatientListQuery) (model.PatientPage, error) {
	return model.PatientPage{}, nil
}
func (s *healthEducationCatalogStoreStub) GetPatientByEmgSeq(context.Context, int64, int64, model.User) (model.Patient, error) {
	return model.Patient{}, nil
}
func (s *healthEducationCatalogStoreStub) ListPatientStatistics(context.Context, int64, model.User, model.PatientListQuery) (model.PatientStatistics, error) {
	return model.PatientStatistics{}, nil
}
func (s *healthEducationCatalogStoreStub) DeletePatientAudited(context.Context, int64, int64, int64, model.User, model.PatientOperationAuditEvent) error {
	return nil
}
func (s *healthEducationCatalogStoreStub) SignPatientAudited(context.Context, int64, int64, model.PatientSignatureInput, model.User, model.PatientOperationAuditEvent) (model.Patient, error) {
	return model.Patient{}, nil
}
func (s *healthEducationCatalogStoreStub) UpdatePatientGreenChannelAudited(context.Context, int64, int64, model.PatientGreenChannelInput, model.User, model.PatientOperationAuditEvent) (model.Patient, error) {
	return model.Patient{}, nil
}
func (s *healthEducationCatalogStoreStub) CreatePatientOutcomeAudited(context.Context, int64, int64, model.User, model.PatientOutcomeCreateInput, model.PatientOperationAuditEvent) (model.RegistrationEditOutcome, error) {
	return model.RegistrationEditOutcome{}, nil
}
func (s *healthEducationCatalogStoreStub) ListPatientVitalSigns(context.Context, int64, int64, model.User, string, string) ([]model.PatientVitalSign, error) {
	return nil, nil
}
func (s *healthEducationCatalogStoreStub) ListPatientHealthEducation(context.Context, int64, int64, model.User) ([]model.PatientHealthEducation, error) {
	return nil, nil
}
func (s *healthEducationCatalogStoreStub) ListPatientHealthEducationCatalog(context.Context, int64) (model.PatientHealthEducationCatalog, error) {
	return model.PatientHealthEducationCatalog{Tree: []model.PatientHealthEducationCatalogNode{}, Options: map[string][]model.RegistrationEditDictionaryItem{}}, nil
}
func (s *healthEducationCatalogStoreStub) CreatePatientHealthEducationAudited(context.Context, int64, int64, model.User, model.PatientHealthEducationInput, model.PatientOperationAuditEvent) (model.PatientHealthEducation, error) {
	return model.PatientHealthEducation{}, nil
}
func (s *healthEducationCatalogStoreStub) DeletePatientHealthEducationAudited(context.Context, int64, int64, int64, int64, model.User, model.PatientOperationAuditEvent) error {
	return nil
}
func (s *healthEducationCatalogStoreStub) ListPatientVisitHistory(context.Context, int64, int64, model.User) ([]model.Patient, error) {
	return nil, nil
}
func (s *healthEducationCatalogStoreStub) CreatePatientPrintJobAudited(context.Context, int64, int64, model.User, string, model.PatientOperationAuditEvent) (model.PatientPrintJob, error) {
	return model.PatientPrintJob{}, nil
}
func (s *healthEducationCatalogStoreStub) ListHealthEducationCatalogItems(_ context.Context, _ int64, _ model.User, _ model.HealthEducationCatalogItemQuery) ([]model.HealthEducationCatalogItem, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.items, nil
}
func (s *healthEducationCatalogStoreStub) GetHealthEducationCatalogItem(_ context.Context, _ int64, itemID int64, _ model.User) (model.HealthEducationCatalogItem, error) {
	if s.err != nil {
		return model.HealthEducationCatalogItem{}, s.err
	}
	for _, item := range s.items {
		if item.ItemID == itemID {
			return item, nil
		}
	}
	return model.HealthEducationCatalogItem{}, patientstore.ErrNotFound
}
func (s *healthEducationCatalogStoreStub) CreateHealthEducationCatalogItemAudited(_ context.Context, projectID int64, user model.User, input model.HealthEducationCatalogItemInput, _ model.PatientOperationAuditEvent) (model.HealthEducationCatalogItem, error) {
	if s.err != nil {
		return model.HealthEducationCatalogItem{}, s.err
	}
	item := model.HealthEducationCatalogItem{
		ItemID: 21, ProjectID: projectID, ItemNo: input.ItemNo, ParentNo: input.ParentNo, ItemName: input.ItemName,
		SpellCode: input.SpellCode, EnableState: *input.EnableState, ShowOrder: input.ShowOrder, Content: input.Content,
		Remark: input.Remark, DepartmentID: user.DeptID, OwnerUserID: user.ID, Version: 1,
	}
	s.items = append(s.items, item)
	return item, nil
}
func (s *healthEducationCatalogStoreStub) UpdateHealthEducationCatalogItemAudited(_ context.Context, _ int64, itemID int64, _ model.User, input model.HealthEducationCatalogItemInput, _ model.PatientOperationAuditEvent) (model.HealthEducationCatalogItem, error) {
	if s.err != nil {
		return model.HealthEducationCatalogItem{}, s.err
	}
	for index, item := range s.items {
		if item.ItemID == itemID {
			if item.Version != input.Version {
				return model.HealthEducationCatalogItem{}, patientstore.ErrConflict
			}
			item.ParentNo = input.ParentNo
			item.ItemName = input.ItemName
			item.EnableState = *input.EnableState
			item.Version++
			s.items[index] = item
			return item, nil
		}
	}
	return model.HealthEducationCatalogItem{}, patientstore.ErrNotFound
}
func (s *healthEducationCatalogStoreStub) DeleteHealthEducationCatalogItemAudited(_ context.Context, _ int64, itemID, version int64, _ model.User, _ model.PatientOperationAuditEvent) error {
	if s.err != nil {
		return s.err
	}
	for index, item := range s.items {
		if item.ItemID == itemID {
			if item.Version != version {
				return patientstore.ErrConflict
			}
			s.items = append(s.items[:index], s.items[index+1:]...)
			return nil
		}
	}
	return patientstore.ErrNotFound
}

func healthEducationCatalogTestRouter(store Store, user model.User) http.Handler {
	router := chi.NewRouter()
	server := New(store, nil, nil, nil, func(*http.Request) (model.User, bool) {
		return user, user.ID > 0
	}, nil, nil)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func healthEducationCatalogUser(mask uint64) model.User {
	return model.User{
		ID: 7, DeptID: 3,
		ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, model.PatientOperationsPermissionModule, authz.PermissionMaskCode(mask))},
		},
	}
}

func TestHealthEducationCatalogListRequiresQueryPermission(t *testing.T) {
	handler := healthEducationCatalogTestRouter(&healthEducationCatalogStoreStub{}, healthEducationCatalogUser(authz.PermCreate))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/health-education/items", nil))
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("expected forbidden list, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHealthEducationCatalogCRUDUsesSemanticFieldsAndVersion(t *testing.T) {
	store := &healthEducationCatalogStoreStub{}
	handler := healthEducationCatalogTestRouter(store, healthEducationCatalogUser(authz.StandardPermissionMask))

	createBody := `{"itemNo":"00101","parentNo":"00100","itemName":"入院宣教","spellCode":"RYXJ","enableState":1,"showOrder":2,"content":"介绍病区","remark":""}`
	createResponse := httptest.NewRecorder()
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/health-education/items", strings.NewReader(createBody))
	createRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", createResponse.Code, createResponse.Body.String())
	}

	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/health-education/items?keyword=入院", nil))
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"itemNo":"00101"`) {
		t.Fatalf("list status=%d body=%s", listResponse.Code, listResponse.Body.String())
	}

	updateBody := `{"parentNo":"00100","itemName":"入院宣教（更新）","spellCode":"RYXJ","enableState":0,"showOrder":2,"content":"介绍病区","remark":"","version":1}`
	updateResponse := httptest.NewRecorder()
	updateRequest := httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/health-education/items/21", strings.NewReader(updateBody))
	updateRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(updateResponse, updateRequest)
	if updateResponse.Code != http.StatusOK || !strings.Contains(updateResponse.Body.String(), `"enableState":0`) {
		t.Fatalf("update status=%d body=%s", updateResponse.Code, updateResponse.Body.String())
	}

	conflictResponse := httptest.NewRecorder()
	conflictRequest := httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/health-education/items/21", strings.NewReader(updateBody))
	conflictRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(conflictResponse, conflictRequest)
	if conflictResponse.Code != http.StatusConflict || !strings.Contains(conflictResponse.Body.String(), "CONCURRENT_MODIFICATION") {
		t.Fatalf("expected version conflict, status=%d body=%s", conflictResponse.Code, conflictResponse.Body.String())
	}

	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, httptest.NewRequest(http.MethodDelete, "/api/v1/projects/12/health-education/items/21?version=2", nil))
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", deleteResponse.Code, deleteResponse.Body.String())
	}
}

func TestHealthEducationCatalogRejectsUnknownEnableState(t *testing.T) {
	handler := healthEducationCatalogTestRouter(&healthEducationCatalogStoreStub{}, healthEducationCatalogUser(authz.PermQuery))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/health-education/items?enableState=2", nil))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("expected validation error, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHealthEducationCatalogOpenAPIDocumentsMaintenancePaths(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{
		"/v1/projects/{projectId}/health-education/items",
		"/v1/projects/{projectId}/health-education/items/{itemId}",
		"/v1/projects/{projectId}/patients/health-education/catalog",
		"HealthEducationCatalogItem",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("openapi is missing %q", required)
		}
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(`{"itemNo":"00101"}`), &payload); err != nil {
		t.Fatal(err)
	}
}
