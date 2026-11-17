package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/platformfiles"
)

func TestPlatformFilePermissionUsesPurposeAndProjectBoundary(t *testing.T) {
	server := &Server{}
	user := model.User{
		Username:     "clinician",
		ProjectRoles: map[int64][]string{12: {"clinician"}, 13: {"clinician"}},
		ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, "AESTHETIC_TREATMENT", authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate))},
		},
	}
	if !server.platformFilePermissionAllowed(user, 12, "SIGNATURE", authz.PermQuery, "read") {
		t.Fatal("treatment query permission must allow signature download")
	}
	if server.platformFilePermissionAllowed(user, 13, "SIGNATURE", authz.PermQuery, "read") {
		t.Fatal("file permission must not cross project boundaries")
	}
	if server.platformFilePermissionAllowed(user, 12, "IMPORT_SOURCE", authz.PermCreate, "create") {
		t.Fatal("treatment permission must not grant import upload")
	}
	if server.platformFilePermissionAllowed(user, 12, "SIGNATURE", authz.PermDelete, "delete") {
		t.Fatal("missing delete bit must deny quarantine")
	}
}

func TestPlatformFilePermissionModuleMapping(t *testing.T) {
	tests := map[string]string{
		"CUSTOMER_DOCUMENT": "AESTHETIC_CUSTOMER",
		"IMPORT_SOURCE":     "AESTHETIC_IMPORT",
		"CONSENT_DOCUMENT":  "AESTHETIC_TREATMENT",
		"SIGNATURE":         "AESTHETIC_TREATMENT",
		"UNKNOWN":           "",
	}
	for purpose, expected := range tests {
		if actual := platformFilePermissionModule(purpose); actual != expected {
			t.Fatalf("purpose %s mapped to %s, want %s", purpose, actual, expected)
		}
	}
}

type platformFileListRepository struct {
	files []platformfiles.File
}

func (r *platformFileListRepository) CreatePlatformFileIntent(context.Context, platformfiles.File) (platformfiles.File, error) {
	return platformfiles.File{}, platformfiles.ErrNotAvailable
}

func (r *platformFileListRepository) GetPlatformFile(context.Context, int64, int64) (platformfiles.File, error) {
	return platformfiles.File{}, platformfiles.ErrNotFound
}

func (r *platformFileListRepository) CompletePlatformFile(context.Context, int64, int64, int64, string, int64) (platformfiles.File, error) {
	return platformfiles.File{}, platformfiles.ErrNotAvailable
}

func (r *platformFileListRepository) QuarantinePlatformFile(context.Context, int64, int64, int64) (platformfiles.File, error) {
	return platformfiles.File{}, platformfiles.ErrNotAvailable
}

func (r *platformFileListRepository) ListPlatformFilePurposes(_ context.Context, projectID int64) ([]string, error) {
	seen := map[string]bool{}
	purposes := make([]string, 0)
	for _, file := range r.files {
		if file.ProjectID != projectID || file.Purpose == "" || seen[file.Purpose] {
			continue
		}
		seen[file.Purpose] = true
		purposes = append(purposes, file.Purpose)
	}
	return purposes, nil
}

func (r *platformFileListRepository) ListPlatformFiles(_ context.Context, projectID int64, query platformfiles.FileListQuery) (platformfiles.FileList, error) {
	query = platformfiles.NormalizeFileListQuery(query)
	if query.RestrictPurposes && len(query.AllowedPurposes) == 0 {
		return platformfiles.FileList{Files: []platformfiles.File{}, Page: query.Page, PageSize: query.PageSize, TotalPages: 1}, nil
	}
	allowed := map[string]bool{}
	for _, purpose := range query.AllowedPurposes {
		allowed[purpose] = true
	}
	matched := make([]platformfiles.File, 0)
	for _, file := range r.files {
		if file.ProjectID != projectID {
			continue
		}
		if query.Status != "" && file.Status != query.Status {
			continue
		}
		if query.Purpose != "" && file.Purpose != query.Purpose {
			continue
		}
		if query.RestrictPurposes && !allowed[file.Purpose] {
			continue
		}
		if query.Keyword != "" && !strings.Contains(strings.ToLower(file.OriginalName), strings.ToLower(query.Keyword)) {
			continue
		}
		file.ObjectKey, file.UploadTokenHash = "", ""
		matched = append(matched, file)
	}
	total := int64(len(matched))
	totalPages := platformfiles.FileListTotalPages(total, query.PageSize)
	if query.Page > totalPages {
		query.Page = totalPages
	}
	start := (query.Page - 1) * query.PageSize
	if start > len(matched) {
		start = len(matched)
	}
	end := start + query.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return platformfiles.FileList{Files: append([]platformfiles.File(nil), matched[start:end]...), Page: query.Page, PageSize: query.PageSize, Total: total, TotalPages: totalPages}, nil
}

type platformFileNopObjectStore struct{}

func (platformFileNopObjectStore) Put(context.Context, string, io.Reader, int64) (int64, string, error) {
	return 0, "", platformfiles.ErrNotAvailable
}
func (platformFileNopObjectStore) Inspect(context.Context, string, int64) (int64, string, error) {
	return 0, "", platformfiles.ErrNotAvailable
}
func (platformFileNopObjectStore) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, platformfiles.ErrNotAvailable
}
func (platformFileNopObjectStore) Quarantine(context.Context, string) error {
	return platformfiles.ErrNotAvailable
}
func (platformFileNopObjectStore) Remove(context.Context, string) error {
	return platformfiles.ErrNotAvailable
}

func newPlatformFileListHandler(repo *platformFileListRepository, user model.User) http.Handler {
	server := &Server{
		platformFileService: platformfiles.NewService(repo, platformFileNopObjectStore{}, 25<<20, time.Minute),
		identityVerifier:    dictionaryTestVerifier{user: user},
	}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerPlatformFileRoutes)
	return router
}

func platformFileAdminUser() model.User {
	return model.User{ID: 1, Username: "admin", ProjectAdmins: map[int64]bool{0: true}, Permissions: []string{"system:files:*"}}
}

func TestPlatformFileListRequiresAuthentication(t *testing.T) {
	handler := newPlatformFileListHandler(&platformFileListRepository{}, platformFileAdminUser())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/files", nil))
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("list must require auth: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPlatformFileListFiltersPagesAndHidesSensitiveFields(t *testing.T) {
	now := time.Now().UTC()
	repo := &platformFileListRepository{files: []platformfiles.File{
		{ID: 3, ProjectID: 12, OriginalName: "consent-final.pdf", Purpose: "SIGNATURE", Status: platformfiles.StatusAvailable, Version: 2, ObjectKey: "secret-key", UploadTokenHash: "token-hash", SHA256: "abc", SizeBytes: 12, CreatedAt: now, UpdatedAt: now},
		{ID: 2, ProjectID: 12, OriginalName: "import.csv", Purpose: "IMPORT_SOURCE", Status: platformfiles.StatusPending, Version: 1, ObjectKey: "import-key", UploadTokenHash: "import-token"},
		{ID: 1, ProjectID: 12, OriginalName: "consent-old.pdf", Purpose: "SIGNATURE", Status: platformfiles.StatusQuarantined, Version: 3, ObjectKey: "old-key"},
		{ID: 9, ProjectID: 13, OriginalName: "consent-other.pdf", Purpose: "SIGNATURE", Status: platformfiles.StatusAvailable, Version: 1},
	}}
	handler := newPlatformFileListHandler(repo, platformFileAdminUser())
	response := httptest.NewRecorder()
	request := authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/files?q=consent&status=AVAILABLE&purpose=SIGNATURE&page=1&pageSize=20", "")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("list failed: status=%d body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Code int                    `json:"code"`
		Data platformfiles.FileList `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Code != 200 || payload.Data.Total != 1 || len(payload.Data.Files) != 1 || payload.Data.Files[0].ID != 3 {
		t.Fatalf("unexpected list payload: %#v", payload)
	}
	if payload.Data.Files[0].ObjectKey != "" || payload.Data.Files[0].UploadTokenHash != "" {
		t.Fatalf("sensitive fields leaked: %#v", payload.Data.Files[0])
	}
	if strings.Contains(response.Body.String(), "secret-key") || strings.Contains(response.Body.String(), "token-hash") || strings.Contains(response.Body.String(), "objectKey") || strings.Contains(response.Body.String(), "uploadTokenHash") {
		t.Fatalf("list JSON leaked object key or upload token: %s", response.Body.String())
	}

	paged := httptest.NewRecorder()
	handler.ServeHTTP(paged, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/files?page=2&pageSize=20", ""))
	if paged.Code != http.StatusOK || !strings.Contains(paged.Body.String(), `"total":3`) {
		t.Fatalf("unfiltered list should stay in the same project: status=%d body=%s", paged.Code, paged.Body.String())
	}
}

func TestPlatformFileListFiltersPurposesByPermission(t *testing.T) {
	repo := &platformFileListRepository{files: []platformfiles.File{
		{ID: 3, ProjectID: 12, OriginalName: "consent.pdf", Purpose: "SIGNATURE", Status: platformfiles.StatusAvailable, Version: 1},
		{ID: 2, ProjectID: 12, OriginalName: "import.csv", Purpose: "IMPORT_SOURCE", Status: platformfiles.StatusAvailable, Version: 1},
	}}
	user := model.User{
		ID: 8, Username: "clinician",
		ProjectRoles: map[int64][]string{12: {"clinician"}},
		ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, "AESTHETIC_TREATMENT", authz.PermissionMaskCode(authz.PermQuery))},
		},
	}
	handler := newPlatformFileListHandler(repo, user)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/files", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("filtered list failed: status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "consent.pdf") || strings.Contains(response.Body.String(), "import.csv") {
		t.Fatalf("treatment user must not see import files: %s", response.Body.String())
	}
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/13/files", ""))
	if denied.Code != http.StatusForbidden {
		t.Fatalf("cross-project list must be denied: status=%d body=%s", denied.Code, denied.Body.String())
	}
}
