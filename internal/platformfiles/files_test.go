package platformfiles

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryRepository struct {
	mu     sync.Mutex
	nextID int64
	files  map[int64]File
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{nextID: 1, files: make(map[int64]File)}
}

func (r *memoryRepository) CreatePlatformFileIntent(_ context.Context, file File) (File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	file.ID = r.nextID
	r.nextID++
	file.CreatedAt = time.Now().UTC()
	file.UpdatedAt = file.CreatedAt
	r.files[file.ID] = file
	return file, nil
}

func (r *memoryRepository) GetPlatformFile(_ context.Context, projectID, fileID int64) (File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	file, ok := r.files[fileID]
	if !ok || file.ProjectID != projectID {
		return File{}, ErrNotFound
	}
	return file, nil
}

func (r *memoryRepository) ListPlatformFiles(_ context.Context, projectID int64, query FileListQuery) (FileList, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	query = NormalizeFileListQuery(query)
	if query.RestrictPurposes && len(query.AllowedPurposes) == 0 {
		return FileList{Files: []File{}, Page: query.Page, PageSize: query.PageSize, TotalPages: 1}, nil
	}
	allowed := map[string]bool{}
	for _, purpose := range query.AllowedPurposes {
		allowed[purpose] = true
	}
	matched := make([]File, 0)
	for id := r.nextID - 1; id >= 1; id-- {
		file, ok := r.files[id]
		if !ok || file.ProjectID != projectID {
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
		// 列表不得带出对象键和上传令牌哈希。
		file.ObjectKey, file.UploadTokenHash = "", ""
		matched = append(matched, file)
	}
	total := int64(len(matched))
	totalPages := FileListTotalPages(total, query.PageSize)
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
	return FileList{Files: append([]File(nil), matched[start:end]...), Page: query.Page, PageSize: query.PageSize, Total: total, TotalPages: totalPages}, nil
}

func (r *memoryRepository) ListPlatformFilePurposes(_ context.Context, projectID int64) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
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

func (r *memoryRepository) CompletePlatformFile(_ context.Context, projectID, fileID, version int64, checksum string, size int64) (File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	file, ok := r.files[fileID]
	if !ok || file.ProjectID != projectID {
		return File{}, ErrNotFound
	}
	if file.Version != version || file.Status != StatusPending {
		return File{}, ErrConcurrentChange
	}
	now := time.Now().UTC()
	file.Status, file.SHA256, file.SizeBytes = StatusAvailable, checksum, size
	file.UploadTokenHash, file.CompletedAt, file.Version = "", &now, file.Version+1
	r.files[fileID] = file
	return file, nil
}

func (r *memoryRepository) QuarantinePlatformFile(_ context.Context, projectID, fileID, version int64) (File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	file, ok := r.files[fileID]
	if !ok || file.ProjectID != projectID {
		return File{}, ErrNotFound
	}
	if file.Version != version {
		return File{}, ErrConcurrentChange
	}
	now := time.Now().UTC()
	file.Status, file.QuarantinedAt, file.Version = StatusQuarantined, &now, file.Version+1
	r.files[fileID] = file
	return file, nil
}

func newFileTestService(t *testing.T, maxBytes int64) (*Service, *memoryRepository) {
	t.Helper()
	repository := newMemoryRepository()
	objects, err := NewLocalObjectStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(repository, objects, maxBytes, time.Minute)
	return service, repository
}

func createTestIntent(t *testing.T, service *Service, projectID int64, body []byte, checksum string) UploadIntent {
	t.Helper()
	intent, err := service.CreateIntent(context.Background(), CreateIntentInput{
		ProjectID: projectID, OriginalName: "evidence.jpg", ContentType: "image/jpeg",
		SizeBytes: int64(len(body)), SHA256: checksum, Purpose: "TREATMENT_PRE_PHOTO", UploadedBy: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	return intent
}

func jpegBody(value string) []byte {
	return append([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}, []byte(value)...)
}

func TestServiceCompletesAndDownloadsVerifiedFile(t *testing.T) {
	body := jpegBody("verified clinical evidence")
	service, _ := newFileTestService(t, 1024)
	intent := createTestIntent(t, service, 12, body, "")
	if _, err := service.Upload(context.Background(), 12, intent.File.ID, intent.UploadToken, bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	completed, err := service.Complete(context.Background(), 12, intent.File.ID, intent.UploadToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != StatusAvailable || completed.Version != 2 || len(completed.SHA256) != 64 {
		t.Fatalf("unexpected completed file: %+v", completed)
	}
	_, reader, err := service.Download(context.Background(), 12, intent.File.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	downloaded, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(downloaded, body) {
		t.Fatalf("unexpected download: body=%q err=%v", downloaded, err)
	}
}

func TestServiceRejectsCrossProjectLookupAndInvalidToken(t *testing.T) {
	service, _ := newFileTestService(t, 1024)
	intent := createTestIntent(t, service, 12, jpegBody("abc"), "")
	if _, err := service.Metadata(context.Background(), 13, intent.File.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-project metadata must be hidden, got %v", err)
	}
	if _, err := service.Upload(context.Background(), 12, intent.File.ID, "forged", strings.NewReader("abc")); !errors.Is(err, ErrInvalidUploadToken) {
		t.Fatalf("forged upload token must fail, got %v", err)
	}
}

func TestServiceRejectsOversizeUpload(t *testing.T) {
	service, _ := newFileTestService(t, 4)
	if _, err := service.CreateIntent(context.Background(), CreateIntentInput{
		ProjectID: 12, OriginalName: "large.jpg", ContentType: "image/jpeg", SizeBytes: 5,
		Purpose: "TREATMENT_PRE_PHOTO", UploadedBy: 7,
	}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize intent must fail, got %v", err)
	}
	intent := createTestIntent(t, service, 12, nil, "")
	if _, err := service.Upload(context.Background(), 12, intent.File.ID, intent.UploadToken, strings.NewReader("12345")); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize body must fail, got %v", err)
	}
}

func TestServiceRemovesObjectOnChecksumMismatch(t *testing.T) {
	body := jpegBody("evidence")
	service, _ := newFileTestService(t, 1024)
	intent := createTestIntent(t, service, 12, body, strings.Repeat("0", 64))
	if _, err := service.Upload(context.Background(), 12, intent.File.ID, intent.UploadToken, bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Complete(context.Background(), 12, intent.File.ID, intent.UploadToken, ""); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("checksum mismatch must fail, got %v", err)
	}
	if _, _, err := service.Download(context.Background(), 12, intent.File.ID); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("failed file must not be downloadable, got %v", err)
	}
}

func TestServiceQuarantineRequiresVersionAndBlocksDownload(t *testing.T) {
	body := jpegBody("signed consent")
	service, _ := newFileTestService(t, 1024)
	intent := createTestIntent(t, service, 12, body, "")
	if _, err := service.Upload(context.Background(), 12, intent.File.ID, intent.UploadToken, bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	completed, err := service.Complete(context.Background(), 12, intent.File.ID, intent.UploadToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Quarantine(context.Background(), 12, intent.File.ID, completed.Version-1); !errors.Is(err, ErrConcurrentChange) {
		t.Fatalf("stale version must fail, got %v", err)
	}
	quarantined, err := service.Quarantine(context.Background(), 12, intent.File.ID, completed.Version)
	if err != nil || quarantined.Status != StatusQuarantined {
		t.Fatalf("unexpected quarantine result: file=%+v err=%v", quarantined, err)
	}
	if _, _, err := service.Download(context.Background(), 12, intent.File.ID); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("quarantined file must not be downloadable, got %v", err)
	}
}

func TestServiceRejectsContentTypeMismatch(t *testing.T) {
	service, _ := newFileTestService(t, 1024)
	body := []byte("this is not a jpeg")
	intent := createTestIntent(t, service, 12, body, "")
	if _, err := service.Upload(context.Background(), 12, intent.File.ID, intent.UploadToken, bytes.NewReader(body)); !errors.Is(err, ErrContentTypeMismatch) {
		t.Fatalf("disguised content must fail, got %v", err)
	}
}

func TestLocalObjectStoreRejectsTraversal(t *testing.T) {
	objects, err := NewLocalObjectStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := objects.Put(context.Background(), "../outside", strings.NewReader("x"), 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("path traversal must fail, got %v", err)
	}
}

func TestServiceListFiltersAndOmitsSensitiveFields(t *testing.T) {
	service, repository := newFileTestService(t, 0)
	first, err := repository.CreatePlatformFileIntent(context.Background(), File{ProjectID: 12, OriginalName: " consents.pdf", Purpose: "SIGNATURE", Status: StatusAvailable, Version: 1, ObjectKey: "secret-key", UploadTokenHash: "token-hash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreatePlatformFileIntent(context.Background(), File{ProjectID: 12, OriginalName: "import.csv", Purpose: "IMPORT_SOURCE", Status: StatusPending, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreatePlatformFileIntent(context.Background(), File{ProjectID: 13, OriginalName: "other.pdf", Purpose: "SIGNATURE", Status: StatusAvailable, Version: 1}); err != nil {
		t.Fatal(err)
	}
	page, err := service.List(context.Background(), 12, FileListQuery{Keyword: "consent", Status: StatusAvailable, Purpose: "SIGNATURE", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Files) != 1 || page.Files[0].ID != first.ID || page.Files[0].ObjectKey != "" || page.Files[0].UploadTokenHash != "" {
		t.Fatalf("list must filter and hide sensitive fields: %#v", page)
	}
	restricted, err := service.List(context.Background(), 12, FileListQuery{RestrictPurposes: true, AllowedPurposes: []string{"SIGNATURE"}, PageSize: 20})
	if err != nil || restricted.Total != 1 || restricted.Files[0].Purpose != "SIGNATURE" {
		t.Fatalf("purpose restriction failed: %#v %v", restricted, err)
	}
}
