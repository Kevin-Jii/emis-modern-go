package httpapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/platformfiles"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

const maxPlatformFileJSONBytes = 32 << 10

type platformFileIntentRequest struct {
	FileName     string `json:"fileName"`
	ContentType  string `json:"contentType"`
	SizeBytes    int64  `json:"sizeBytes"`
	SHA256       string `json:"sha256"`
	Purpose      string `json:"purpose"`
	BusinessType string `json:"businessType"`
	BusinessID   string `json:"businessId"`
}

type platformFileCompleteRequest struct {
	SHA256 string `json:"sha256"`
}

func (s *Server) registerPlatformFileRoutes(project chi.Router) {
	project.Get("/files", s.apiPlatformFileList)
	project.Post("/files/upload-intents", s.apiPlatformFileIntent)
	project.Put("/files/{fileId}/content", s.apiPlatformFileUpload)
	project.Post("/files/{fileId}/complete", s.apiPlatformFileComplete)
	project.Get("/files/{fileId}", s.apiPlatformFileMetadata)
	project.Get("/files/{fileId}/download", s.apiPlatformFileDownload)
	project.Delete("/files/{fileId}", s.apiPlatformFileQuarantine)
}

func (s *Server) apiPlatformFileList(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.platformFileRequestContext(w, r)
	if !ok {
		return
	}
	if !apihelper.UserCanAccessProject(user, projectID) {
		s.writePlatformFileError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限", nil)
		return
	}
	if s.platformFileService == nil {
		s.writePlatformFileError(w, http.StatusServiceUnavailable, "FILE_STORAGE_UNAVAILABLE", "文件服务暂时不可用", nil)
		return
	}
	query := platformFileListQueryFromRequest(r)
	if !s.platformFileListUnrestricted(user, projectID) {
		purposes, err := s.platformFileService.ListPurposes(r.Context(), projectID)
		if err != nil {
			s.handlePlatformFileError(w, err)
			return
		}
		query.RestrictPurposes = true
		for _, purpose := range purposes {
			if s.platformFilePermissionAllowed(user, projectID, purpose, authz.PermQuery, "read") {
				query.AllowedPurposes = append(query.AllowedPurposes, purpose)
			}
		}
		if query.Purpose != "" && !containsPlatformFilePurpose(query.AllowedPurposes, query.Purpose) {
			query.AllowedPurposes = nil
		}
	}
	page, err := s.platformFileService.List(r.Context(), projectID, query)
	if err != nil {
		s.handlePlatformFileError(w, err)
		return
	}
	page.TotalPages = platformfiles.FileListTotalPages(page.Total, page.PageSize)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

func (s *Server) platformFileListUnrestricted(user model.User, projectID int64) bool {
	return apihelper.IsSuperAdmin(user) || user.ProjectAdmins[projectID] || apihelper.ResourcePermissionAllowedForProject(user, "files", "read", projectID)
}

func platformFileListQueryFromRequest(r *http.Request) platformfiles.FileListQuery {
	values := r.URL.Query()
	keyword := strings.TrimSpace(values.Get("q"))
	if keyword == "" {
		keyword = strings.TrimSpace(values.Get("keyword"))
	}
	pageSize := strings.TrimSpace(values.Get("pageSize"))
	if pageSize == "" {
		pageSize = strings.TrimSpace(values.Get("page_size"))
	}
	return platformfiles.FileListQuery{
		Keyword:  keyword,
		Status:   strings.TrimSpace(values.Get("status")),
		Purpose:  strings.TrimSpace(values.Get("purpose")),
		Page:     int(int64Value(values.Get("page"))),
		PageSize: int(int64Value(pageSize)),
	}
}

func containsPlatformFilePurpose(purposes []string, target string) bool {
	target = strings.ToUpper(strings.TrimSpace(target))
	for _, purpose := range purposes {
		if strings.ToUpper(strings.TrimSpace(purpose)) == target {
			return true
		}
	}
	return false
}

func (s *Server) apiPlatformFileIntent(w http.ResponseWriter, r *http.Request) {

	projectID, user, ok := s.platformFileRequestContext(w, r)
	if !ok {
		return
	}
	var input platformFileIntentRequest
	if err := decodePlatformFileJSON(r, &input); err != nil {
		s.writePlatformFileError(w, http.StatusBadRequest, "VALIDATION_ERROR", "上传意图参数无效", err.Error())
		return
	}
	if !s.platformFilePermissionAllowed(user, projectID, input.Purpose, authz.PermCreate, "create") {
		s.writePlatformFileError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有创建该用途文件的权限", nil)
		return
	}
	if s.platformFileService == nil {
		s.writePlatformFileError(w, http.StatusServiceUnavailable, "FILE_STORAGE_UNAVAILABLE", "文件服务暂时不可用", nil)
		return
	}
	intent, err := s.platformFileService.CreateIntent(r.Context(), platformfiles.CreateIntentInput{
		ProjectID: projectID, OriginalName: input.FileName, ContentType: input.ContentType,
		SizeBytes: input.SizeBytes, SHA256: input.SHA256, Purpose: input.Purpose,
		BusinessType: input.BusinessType, BusinessID: input.BusinessID, UploadedBy: user.ID,
	})
	if err != nil {
		s.handlePlatformFileError(w, err)
		return
	}
	base := fmt.Sprintf("/api/v1/projects/%d/files/%d", projectID, intent.File.ID)
	s.audit(r, user, "PLATFORM_FILE", "CREATE_UPLOAD_INTENT", fmt.Sprintf("fileId=%d purpose=%s", intent.File.ID, intent.File.Purpose))
	s.writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{
		"file": intent.File, "uploadToken": intent.UploadToken,
		"uploadUrl": base + "/content", "completeUrl": base + "/complete",
	}})
}

func (s *Server) apiPlatformFileUpload(w http.ResponseWriter, r *http.Request) {
	projectID, fileID, user, file, ok := s.platformFileExistingRequest(w, r)
	if !ok {
		return
	}
	if !s.platformFilePermissionAllowed(user, projectID, file.Purpose, authz.PermUpdate, "update") {
		s.writePlatformFileError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有上传该用途文件的权限", nil)
		return
	}
	uploaded, err := s.platformFileService.Upload(r.Context(), projectID, fileID, platformUploadToken(r), r.Body)
	if err != nil {
		s.handlePlatformFileError(w, err)
		return
	}
	s.audit(r, user, "PLATFORM_FILE", "UPLOAD_CONTENT", fmt.Sprintf("fileId=%d size=%d", fileID, uploaded.SizeBytes))
	s.writeJSON(w, http.StatusOK, map[string]any{"data": uploaded})
}

func (s *Server) apiPlatformFileComplete(w http.ResponseWriter, r *http.Request) {
	projectID, fileID, user, file, ok := s.platformFileExistingRequest(w, r)
	if !ok {
		return
	}
	if !s.platformFilePermissionAllowed(user, projectID, file.Purpose, authz.PermUpdate, "update") {
		s.writePlatformFileError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有完成该用途文件上传的权限", nil)
		return
	}
	var input platformFileCompleteRequest
	if r.ContentLength != 0 {
		if err := decodePlatformFileJSON(r, &input); err != nil {
			s.writePlatformFileError(w, http.StatusBadRequest, "VALIDATION_ERROR", "上传完成参数无效", err.Error())
			return
		}
	}
	completed, err := s.platformFileService.Complete(r.Context(), projectID, fileID, platformUploadToken(r), input.SHA256)
	if err != nil {
		s.handlePlatformFileError(w, err)
		return
	}
	s.audit(r, user, "PLATFORM_FILE", "COMPLETE_UPLOAD", fmt.Sprintf("fileId=%d sha256=%s", fileID, completed.SHA256))
	s.writeJSON(w, http.StatusOK, map[string]any{"data": completed})
}

func (s *Server) apiPlatformFileMetadata(w http.ResponseWriter, r *http.Request) {
	projectID, _, user, file, ok := s.platformFileExistingRequest(w, r)
	if !ok {
		return
	}
	if !s.platformFilePermissionAllowed(user, projectID, file.Purpose, authz.PermQuery, "read") {
		s.writePlatformFileError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有查看该用途文件的权限", nil)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"data": file})
}

func (s *Server) apiPlatformFileDownload(w http.ResponseWriter, r *http.Request) {
	projectID, fileID, user, file, ok := s.platformFileExistingRequest(w, r)
	if !ok {
		return
	}
	if !s.platformFilePermissionAllowed(user, projectID, file.Purpose, authz.PermQuery, "read") {
		s.writePlatformFileError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有下载该用途文件的权限", nil)
		return
	}
	metadata, reader, err := s.platformFileService.Download(r.Context(), projectID, fileID)
	if err != nil {
		s.handlePlatformFileError(w, err)
		return
	}
	defer reader.Close()
	s.audit(r, user, "PLATFORM_FILE", "DOWNLOAD", fmt.Sprintf("fileId=%d purpose=%s", fileID, metadata.Purpose))
	w.Header().Set("Content-Type", metadata.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(metadata.SizeBytes, 10))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": metadata.OriginalName}))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

func (s *Server) apiPlatformFileQuarantine(w http.ResponseWriter, r *http.Request) {
	projectID, fileID, user, file, ok := s.platformFileExistingRequest(w, r)
	if !ok {
		return
	}
	if !s.platformFilePermissionAllowed(user, projectID, file.Purpose, authz.PermDelete, "delete") {
		s.writePlatformFileError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有隔离该用途文件的权限", nil)
		return
	}
	version, err := platformFileIfMatch(r.Header.Get("If-Match"))
	if err != nil {
		s.writePlatformFileError(w, http.StatusPreconditionRequired, "VERSION_REQUIRED", "删除文件必须提供 If-Match 版本", nil)
		return
	}
	quarantined, err := s.platformFileService.Quarantine(r.Context(), projectID, fileID, version)
	if err != nil {
		s.handlePlatformFileError(w, err)
		return
	}
	s.audit(r, user, "PLATFORM_FILE", "QUARANTINE", fmt.Sprintf("fileId=%d version=%d", fileID, quarantined.Version))
	s.writeJSON(w, http.StatusOK, map[string]any{"data": quarantined})
}

func (s *Server) platformFileRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writePlatformFileError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效", nil)
		return 0, model.User{}, false
	}
	user, authenticated := s.currentUser(r)
	if !authenticated {
		s.writePlatformFileError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效", nil)
		return 0, model.User{}, false
	}
	if !apihelper.AttachCampusContextForProject(w, r, user, projectID) {
		return 0, model.User{}, false
	}
	return projectID, user, true
}

func (s *Server) platformFileExistingRequest(w http.ResponseWriter, r *http.Request) (int64, int64, model.User, platformfiles.File, bool) {
	projectID, user, ok := s.platformFileRequestContext(w, r)
	if !ok {
		return 0, 0, model.User{}, platformfiles.File{}, false
	}
	fileID, err := strconv.ParseInt(chi.URLParam(r, "fileId"), 10, 64)
	if err != nil || fileID <= 0 {
		s.writePlatformFileError(w, http.StatusBadRequest, "VALIDATION_ERROR", "文件 ID 无效", nil)
		return 0, 0, model.User{}, platformfiles.File{}, false
	}
	if s.platformFileService == nil {
		s.writePlatformFileError(w, http.StatusServiceUnavailable, "FILE_STORAGE_UNAVAILABLE", "文件服务暂时不可用", nil)
		return 0, 0, model.User{}, platformfiles.File{}, false
	}
	file, err := s.platformFileService.Metadata(r.Context(), projectID, fileID)
	if err != nil {
		s.handlePlatformFileError(w, err)
		return 0, 0, model.User{}, platformfiles.File{}, false
	}
	return projectID, fileID, user, file, true
}

func (s *Server) platformFilePermissionAllowed(user model.User, projectID int64, purpose string, required uint64, legacyAction string) bool {
	if apihelper.IsSuperAdmin(user) || user.ProjectAdmins[projectID] {
		return true
	}
	if module := platformFilePermissionModule(purpose); module != "" && authz.HasBusinessPermission(user, projectID, module, required) {
		return true
	}
	return apihelper.ResourcePermissionAllowedForProject(user, "files", legacyAction, projectID)
}

func platformFilePermissionModule(purpose string) string {
	purpose = strings.ToUpper(strings.TrimSpace(purpose))
	switch {
	case strings.HasPrefix(purpose, "IMPORT_"):
		return "AESTHETIC_IMPORT"
	case strings.HasPrefix(purpose, "CUSTOMER_"):
		return "AESTHETIC_CUSTOMER"
	case purpose == "CONSENT_DOCUMENT", purpose == "SIGNATURE", purpose == "TREATMENT_DOCUMENT",
		strings.HasPrefix(purpose, "TREATMENT_"), strings.HasPrefix(purpose, "PRE_"), strings.HasPrefix(purpose, "POST_"):
		return "AESTHETIC_TREATMENT"
	default:
		return ""
	}
}

func (s *Server) handlePlatformFileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, platformfiles.ErrInvalidInput):
		s.writePlatformFileError(w, http.StatusBadRequest, "VALIDATION_ERROR", "文件参数无效", nil)
	case errors.Is(err, platformfiles.ErrTooLarge):
		s.writePlatformFileError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "文件超过允许大小", nil)
	case errors.Is(err, platformfiles.ErrInvalidUploadToken):
		s.writePlatformFileError(w, http.StatusUnauthorized, "INVALID_UPLOAD_TOKEN", "上传令牌无效或已过期", nil)
	case errors.Is(err, platformfiles.ErrChecksumMismatch):
		s.writePlatformFileError(w, http.StatusConflict, "CHECKSUM_MISMATCH", "文件校验和不匹配", nil)
	case errors.Is(err, platformfiles.ErrContentTypeMismatch):
		s.writePlatformFileError(w, http.StatusUnsupportedMediaType, "CONTENT_TYPE_MISMATCH", "文件内容与声明类型不一致", nil)
	case errors.Is(err, platformfiles.ErrConcurrentChange):
		s.writePlatformFileError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "文件已被其他请求修改", nil)
	case errors.Is(err, platformfiles.ErrNotFound):
		s.writePlatformFileError(w, http.StatusNotFound, "FILE_NOT_FOUND", "文件不存在", nil)
	case errors.Is(err, platformfiles.ErrNotAvailable):
		s.writePlatformFileError(w, http.StatusConflict, "FILE_NOT_AVAILABLE", "文件当前不可下载", nil)
	default:
		s.writePlatformFileError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "文件服务处理失败", nil)
	}
}

func (s *Server) writePlatformFileError(w http.ResponseWriter, status int, code, message string, details any) {
	if details == nil {
		details = map[string]any{}
	}
	s.writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message, "details": details}})
}

func decodePlatformFileJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxPlatformFileJSONBytes+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func platformUploadToken(r *http.Request) string {
	if value := strings.TrimSpace(r.Header.Get("X-Upload-Token")); value != "" {
		return value
	}
	return strings.TrimSpace(r.URL.Query().Get("uploadToken"))
}

func platformFileIfMatch(value string) (int64, error) {
	value = strings.TrimSpace(strings.TrimPrefix(value, "W/"))
	value = strings.Trim(value, "\"")
	version, err := strconv.ParseInt(value, 10, 64)
	if err != nil || version <= 0 {
		return 0, errors.New("invalid version")
	}
	return version, nil
}
