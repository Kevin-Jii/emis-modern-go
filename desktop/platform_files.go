package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"emis-desktop/internal/api"
)

func platformFileStatusLabel(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "UPLOAD_PENDING":
		return "上传中"
	case "AVAILABLE":
		return "完成"
	case "QUARANTINED":
		return "已隔离"
	default:
		return status
	}
}

func platformFileStatusValue(label string) string {
	switch label {
	case "上传中":
		return "UPLOAD_PENDING"
	case "完成":
		return "AVAILABLE"
	case "已隔离":
		return "QUARANTINED"
	default:
		return ""
	}
}

func (a *app) loadPlatformFilesAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, path := a.token, a.activeMenu.Path
	projectID := a.platformFileProjectID
	keyword, status, purpose := a.platformFileKeyword, a.platformFileStatus, a.platformFilePurpose
	page, pageSize := a.platformFilePage, a.platformFilePageSize
	if page < 1 {
		page = 1
	}
	if pageSize != 20 && pageSize != 50 && pageSize != 100 {
		pageSize = 50
	}
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		projects, err := a.api.Projects(ctx, token)
		selectedID := projectID
		if err == nil && selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var pageData api.PlatformFilePage
		if err == nil && selectedID > 0 {
			pageData, err = a.api.ListPlatformFiles(ctx, token, selectedID, api.PlatformFileQuery{
				Keyword: keyword, Status: status, Purpose: purpose, Page: page, PageSize: pageSize,
			})
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != path || (a.platformFileProjectID > 0 && selectedID != a.platformFileProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.projects = projects
			a.platformFileProjectID = selectedID
			a.platformFileProjectSelection = a.knowledgeBaseProjectLabel(selectedID)
			a.platformFiles = pageData.Files
			a.platformFileTotal = pageData.Total
			a.platformFilePage = pageData.Page
			if a.platformFilePage < 1 {
				a.platformFilePage = 1
			}
			a.platformFilePageSize = pageData.PageSize
			if a.platformFilePageSize != 20 && a.platformFilePageSize != 50 && a.platformFilePageSize != 100 {
				a.platformFilePageSize = pageSize
			}
			a.platformFileTotalPages = pageData.TotalPages
			a.platformFilePageSizeLabel = strconv.Itoa(a.platformFilePageSize)
		})
	})
}

func (a *app) selectPlatformFileProject(id int64) {
	if id <= 0 || id == a.platformFileProjectID {
		return
	}
	a.platformFileProjectID = id
	a.platformFileFormOpen, a.deleteConfirmOpen = false, false
	a.platformFilePage, a.platformFileKeyword, a.platformFileStatus, a.platformFilePurpose = 1, "", "", ""
	a.platformFileStatusLabel, a.adminError = "全部", ""
	a.loadPlatformFilesAdmin()
}

func (a *app) openPlatformFileUploadForm() {
	a.platformFileFormOpen, a.adminError = true, ""
	a.platformFileUploadName, a.platformFileUploadPath = "", ""
	if strings.TrimSpace(a.platformFileUploadPurpose) == "" {
		a.platformFileUploadPurpose = "PLATFORM"
	}
	a.platformFileUploadBusinessType, a.platformFileUploadBusinessID = "", ""
}

func (a *app) choosePlatformFileUpload() {
	if a.files == nil {
		return
	}
	path, err := a.files.OpenFile("选择要上传的文件")
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.platformFileUploadPath = path
	a.platformFileUploadName = filepath.Base(path)
}

func (a *app) uploadPlatformFile() {
	if a.adminLoading {
		return
	}
	if a.platformFileProjectID <= 0 {
		a.adminError = "请先选择项目"
		return
	}
	path := strings.TrimSpace(a.platformFileUploadPath)
	if path == "" {
		a.adminError = "请选择要上传的文件"
		return
	}
	purpose := strings.ToUpper(strings.TrimSpace(a.platformFileUploadPurpose))
	if purpose == "" {
		a.adminError = "请填写文件用途"
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.adminError = "读取上传文件失败"
		return
	}
	sum := sha256.Sum256(data)
	checksum := hex.EncodeToString(sum[:])
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	input := api.PlatformFileIntentInput{
		FileName: filepath.Base(path), ContentType: contentType, SizeBytes: int64(len(data)),
		SHA256: checksum, Purpose: purpose, BusinessType: strings.TrimSpace(a.platformFileUploadBusinessType),
		BusinessID: strings.TrimSpace(a.platformFileUploadBusinessID),
	}
	token, projectID, menuPath := a.token, a.platformFileProjectID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		intent, err := a.api.CreatePlatformFileIntent(ctx, token, projectID, input)
		if err == nil {
			_, err = a.api.UploadPlatformFileContent(ctx, token, intent.UploadToken, projectID, intent.File.ID, bytes.NewReader(data), int64(len(data)))
		}
		if err == nil {
			_, err = a.api.CompletePlatformFile(ctx, token, intent.UploadToken, projectID, intent.File.ID, checksum)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || menuPath != a.activeMenu.Path || projectID != a.platformFileProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.platformFileFormOpen = false
			a.platformFilePage = 1
			a.loadPlatformFilesAdmin()
		})
	})
}

func (a *app) downloadPlatformFile(file api.PlatformFile) {
	if a.adminLoading || a.files == nil || file.ID <= 0 {
		return
	}
	path, err := a.files.SaveFile("下载文件", file.OriginalName)
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.downloadPlatformFileToPath(file, path)
}

func (a *app) downloadPlatformFileToPath(file api.PlatformFile, path string) {
	if a.adminLoading || a.platformFileProjectID <= 0 || file.ID <= 0 {
		return
	}
	token, projectID, menuPath := a.token, a.platformFileProjectID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		name, data, err := a.api.DownloadPlatformFile(ctx, token, projectID, file.ID)
		if err == nil {
			if filepath.Ext(path) == "" && name != "" {
				path = path + filepath.Ext(name)
			}
			err = os.WriteFile(path, data, 0o644)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || menuPath != a.activeMenu.Path || projectID != a.platformFileProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
			}
		})
	})
}
