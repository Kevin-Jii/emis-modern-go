// Package platformfiles implements project-scoped file metadata and object storage workflows.
package platformfiles

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	StatusPending     = "UPLOAD_PENDING"
	StatusAvailable   = "AVAILABLE"
	StatusQuarantined = "QUARANTINED"
)

var (
	ErrNotFound            = errors.New("platform file not found")
	ErrInvalidInput        = errors.New("invalid platform file input")
	ErrInvalidUploadToken  = errors.New("invalid or expired upload token")
	ErrChecksumMismatch    = errors.New("file checksum mismatch")
	ErrContentTypeMismatch = errors.New("file content type mismatch")
	ErrTooLarge            = errors.New("file exceeds configured size limit")
	ErrNotAvailable        = errors.New("file is not available")
	ErrConcurrentChange    = errors.New("platform file was modified concurrently")
)

var purposePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

type File struct {
	ID                int64      `json:"fileId"`
	ProjectID         int64      `json:"projectId"`
	OriginalName      string     `json:"originalName"`
	ObjectKey         string     `json:"-"`
	ContentType       string     `json:"contentType"`
	DeclaredSizeBytes int64      `json:"declaredSizeBytes"`
	SizeBytes         int64      `json:"sizeBytes"`
	SHA256            string     `json:"sha256"`
	Purpose           string     `json:"purpose"`
	BusinessType      string     `json:"businessType,omitempty"`
	BusinessID        string     `json:"businessId,omitempty"`
	Status            string     `json:"status"`
	UploadedBy        int64      `json:"uploadedBy"`
	UploadTokenHash   string     `json:"-"`
	UploadExpiresAt   time.Time  `json:"uploadExpiresAt,omitempty"`
	CompletedAt       *time.Time `json:"completedAt,omitempty"`
	QuarantinedAt     *time.Time `json:"quarantinedAt,omitempty"`
	Version           int64      `json:"version"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

type CreateIntentInput struct {
	ProjectID    int64
	OriginalName string
	ContentType  string
	SizeBytes    int64
	SHA256       string
	Purpose      string
	BusinessType string
	BusinessID   string
	UploadedBy   int64
}

type UploadIntent struct {
	File        File   `json:"file"`
	UploadToken string `json:"uploadToken"`
}

type FileListQuery struct {
	Keyword          string
	Status           string
	Purpose          string
	RestrictPurposes bool
	AllowedPurposes  []string
	Page             int
	PageSize         int
}

type FileList struct {
	Files      []File `json:"files"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	Total      int64  `json:"total"`
	TotalPages int    `json:"totalPages,omitempty"`
}

type Repository interface {
	CreatePlatformFileIntent(context.Context, File) (File, error)
	GetPlatformFile(context.Context, int64, int64) (File, error)
	ListPlatformFiles(context.Context, int64, FileListQuery) (FileList, error)
	ListPlatformFilePurposes(context.Context, int64) ([]string, error)
	CompletePlatformFile(context.Context, int64, int64, int64, string, int64) (File, error)
	QuarantinePlatformFile(context.Context, int64, int64, int64) (File, error)
}

type ObjectStore interface {
	Put(context.Context, string, io.Reader, int64) (int64, string, error)
	Inspect(context.Context, string, int64) (int64, string, error)
	Open(context.Context, string) (io.ReadCloser, error)
	Quarantine(context.Context, string) error
	Remove(context.Context, string) error
}

type Service struct {
	repository Repository
	objects    ObjectStore
	maxBytes   int64
	uploadTTL  time.Duration
	now        func() time.Time
}

func NewService(repository Repository, objects ObjectStore, maxBytes int64, uploadTTL time.Duration) *Service {
	if maxBytes <= 0 {
		maxBytes = 25 << 20
	}
	if uploadTTL <= 0 {
		uploadTTL = 15 * time.Minute
	}
	return &Service{repository: repository, objects: objects, maxBytes: maxBytes, uploadTTL: uploadTTL, now: time.Now}
}

func (s *Service) CreateIntent(ctx context.Context, input CreateIntentInput) (UploadIntent, error) {
	if s == nil || s.repository == nil || s.objects == nil {
		return UploadIntent{}, ErrNotAvailable
	}
	name, err := validateName(input.OriginalName)
	if err != nil || input.ProjectID <= 0 || input.UploadedBy <= 0 || input.SizeBytes < 0 || input.SizeBytes > s.maxBytes {
		if input.SizeBytes > s.maxBytes {
			return UploadIntent{}, ErrTooLarge
		}
		return UploadIntent{}, ErrInvalidInput
	}
	purpose := strings.ToUpper(strings.TrimSpace(input.Purpose))
	if !purposePattern.MatchString(purpose) {
		return UploadIntent{}, ErrInvalidInput
	}
	contentType := normalizeContentType(input.ContentType, name)
	if !AllowedContentType(contentType) {
		return UploadIntent{}, ErrInvalidInput
	}
	checksum := normalizeChecksum(input.SHA256)
	if checksum == "" && strings.TrimSpace(input.SHA256) != "" {
		return UploadIntent{}, ErrInvalidInput
	}
	token, err := randomHex(32)
	if err != nil {
		return UploadIntent{}, err
	}
	objectID, err := randomHex(20)
	if err != nil {
		return UploadIntent{}, err
	}
	extension := strings.ToLower(filepath.Ext(name))
	objectKey := fmt.Sprintf("projects/%d/%s/%s%s", input.ProjectID, s.now().UTC().Format("2006/01/02"), objectID, extension)
	created, err := s.repository.CreatePlatformFileIntent(ctx, File{
		ProjectID: input.ProjectID, OriginalName: name, ObjectKey: objectKey,
		ContentType: contentType, DeclaredSizeBytes: input.SizeBytes, SHA256: checksum,
		Purpose: purpose, BusinessType: strings.TrimSpace(input.BusinessType),
		BusinessID: strings.TrimSpace(input.BusinessID), UploadedBy: input.UploadedBy,
		UploadTokenHash: tokenHash(token), UploadExpiresAt: s.now().UTC().Add(s.uploadTTL),
		Status: StatusPending, Version: 1,
	})
	if err != nil {
		return UploadIntent{}, err
	}
	return UploadIntent{File: created, UploadToken: token}, nil
}

func (s *Service) List(ctx context.Context, projectID int64, query FileListQuery) (FileList, error) {
	if s == nil || s.repository == nil {
		return FileList{}, ErrNotAvailable
	}
	if projectID <= 0 {
		return FileList{}, ErrInvalidInput
	}
	return s.repository.ListPlatformFiles(ctx, projectID, NormalizeFileListQuery(query))
}

func (s *Service) ListPurposes(ctx context.Context, projectID int64) ([]string, error) {
	if s == nil || s.repository == nil {
		return nil, ErrNotAvailable
	}
	if projectID <= 0 {
		return nil, ErrInvalidInput
	}
	return s.repository.ListPlatformFilePurposes(ctx, projectID)
}

func (s *Service) Metadata(ctx context.Context, projectID, fileID int64) (File, error) {
	if s == nil || s.repository == nil || projectID <= 0 || fileID <= 0 {
		return File{}, ErrInvalidInput
	}
	return s.repository.GetPlatformFile(ctx, projectID, fileID)
}

func (s *Service) Upload(ctx context.Context, projectID, fileID int64, token string, body io.Reader) (File, error) {
	file, err := s.Metadata(ctx, projectID, fileID)
	if err != nil {
		return File{}, err
	}
	if err := s.validateUpload(file, token); err != nil {
		return File{}, err
	}
	size, checksum, err := s.objects.Put(ctx, file.ObjectKey, body, s.maxBytes)
	if err != nil {
		return File{}, err
	}
	if file.DeclaredSizeBytes > 0 && size != file.DeclaredSizeBytes {
		_ = s.objects.Remove(ctx, file.ObjectKey)
		return File{}, ErrInvalidInput
	}
	detected, err := s.detectContentType(ctx, file.ObjectKey)
	if err != nil {
		_ = s.objects.Remove(ctx, file.ObjectKey)
		return File{}, err
	}
	if !contentTypeCompatible(file.ContentType, detected) {
		_ = s.objects.Remove(ctx, file.ObjectKey)
		return File{}, ErrContentTypeMismatch
	}
	file.SizeBytes, file.SHA256 = size, checksum
	return file, nil
}

func (s *Service) Complete(ctx context.Context, projectID, fileID int64, token, requestedChecksum string) (File, error) {
	file, err := s.Metadata(ctx, projectID, fileID)
	if err != nil {
		return File{}, err
	}
	if err := s.validateUpload(file, token); err != nil {
		return File{}, err
	}
	size, actualChecksum, err := s.objects.Inspect(ctx, file.ObjectKey, s.maxBytes)
	if err != nil {
		return File{}, err
	}
	rawRequestedChecksum := strings.TrimSpace(requestedChecksum)
	requestedChecksum = normalizeChecksum(rawRequestedChecksum)
	if rawRequestedChecksum != "" && requestedChecksum == "" {
		return File{}, ErrInvalidInput
	}
	if (file.DeclaredSizeBytes > 0 && file.DeclaredSizeBytes != size) ||
		(file.SHA256 != "" && !sameSecret(file.SHA256, actualChecksum)) ||
		(requestedChecksum != "" && !sameSecret(requestedChecksum, actualChecksum)) {
		_ = s.objects.Remove(ctx, file.ObjectKey)
		return File{}, ErrChecksumMismatch
	}
	return s.repository.CompletePlatformFile(ctx, projectID, fileID, file.Version, actualChecksum, size)
}

func (s *Service) Download(ctx context.Context, projectID, fileID int64) (File, io.ReadCloser, error) {
	file, err := s.Metadata(ctx, projectID, fileID)
	if err != nil {
		return File{}, nil, err
	}
	if file.Status != StatusAvailable {
		return File{}, nil, ErrNotAvailable
	}
	reader, err := s.objects.Open(ctx, file.ObjectKey)
	if err != nil {
		return File{}, nil, err
	}
	return file, reader, nil
}

func (s *Service) Quarantine(ctx context.Context, projectID, fileID, version int64) (File, error) {
	file, err := s.Metadata(ctx, projectID, fileID)
	if err != nil {
		return File{}, err
	}
	if version <= 0 || version != file.Version {
		return File{}, ErrConcurrentChange
	}
	if file.Status == StatusQuarantined {
		return file, nil
	}
	updated, err := s.repository.QuarantinePlatformFile(ctx, projectID, fileID, version)
	if err != nil {
		return File{}, err
	}
	if err := s.objects.Quarantine(ctx, file.ObjectKey); err != nil {
		return updated, err
	}
	return updated, nil
}

func (s *Service) detectContentType(ctx context.Context, key string) (string, error) {
	reader, err := s.objects.Open(ctx, key)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	buffer := make([]byte, 512)
	count, err := io.ReadFull(reader, buffer)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	return strings.ToLower(strings.Split(http.DetectContentType(buffer[:count]), ";")[0]), nil
}

func (s *Service) validateUpload(file File, token string) error {
	if file.Status != StatusPending || file.UploadExpiresAt.Before(s.now().UTC()) ||
		!sameSecret(file.UploadTokenHash, tokenHash(strings.TrimSpace(token))) {
		return ErrInvalidUploadToken
	}
	return nil
}

func AllowedContentType(value string) bool {
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0]))
	if strings.HasPrefix(value, "image/") {
		return value == "image/jpeg" || value == "image/png" || value == "image/webp" || value == "image/heic"
	}
	switch value {
	case "application/pdf", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/vnd.ms-excel", "text/csv", "application/zip", "application/octet-stream":
		return true
	default:
		return false
	}
}

func contentTypeCompatible(declared, detected string) bool {
	declared = strings.ToLower(strings.TrimSpace(strings.Split(declared, ";")[0]))
	detected = strings.ToLower(strings.TrimSpace(strings.Split(detected, ";")[0]))
	if declared == detected || declared == "application/octet-stream" {
		return true
	}
	switch declared {
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/zip":
		return detected == "application/zip"
	case "application/vnd.ms-excel", "text/csv":
		return detected == "text/plain" || detected == "application/octet-stream"
	case "image/heic":
		return detected == "application/octet-stream"
	default:
		return false
	}
}

func normalizeContentType(value, name string) string {
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0]))
	if value == "" {
		value = mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	}
	return value
}

func NormalizeFileListQuery(query FileListQuery) FileListQuery {
	query.Keyword = strings.TrimSpace(query.Keyword)
	query.Status = strings.ToUpper(strings.TrimSpace(query.Status))
	if query.Status != StatusPending && query.Status != StatusAvailable && query.Status != StatusQuarantined {
		query.Status = ""
	}
	query.Purpose = strings.ToUpper(strings.TrimSpace(query.Purpose))
	filtered := make([]string, 0, len(query.AllowedPurposes))
	seen := map[string]bool{}
	for _, purpose := range query.AllowedPurposes {
		purpose = strings.ToUpper(strings.TrimSpace(purpose))
		if purpose == "" || seen[purpose] {
			continue
		}
		seen[purpose] = true
		filtered = append(filtered, purpose)
	}
	query.AllowedPurposes = filtered
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize != 20 && query.PageSize != 50 && query.PageSize != 100 {
		query.PageSize = 50
	}
	return query
}

func FileListTotalPages(total int64, pageSize int) int {
	if pageSize <= 0 {
		return 1
	}
	pages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if pages < 1 {
		return 1
	}
	return pages
}

func validateName(value string) (string, error) {

	value = strings.TrimSpace(value)
	if value == "" || len(value) > 255 || value != filepath.Base(value) || strings.ContainsAny(value, "\x00/\\") ||
		strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", ErrInvalidInput
	}
	return value, nil
}

func normalizeChecksum(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return ""
	}
	return value
}

func tokenHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func sameSecret(left, right string) bool {
	if len(left) == 0 || len(left) != len(right) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func randomHex(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
