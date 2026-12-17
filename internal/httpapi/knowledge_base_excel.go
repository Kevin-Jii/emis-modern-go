// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：knowledge_base_excel.go
// 功能说明：负责知识库表格相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"bytes"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/knowledgebaseexcel"
	"emis-unified-go/internal/model"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	knowledgeBaseExcelMaxRequestBytes = 64 << 20
	knowledgeBaseExcelMaxFileBytes    = 32 << 20
	knowledgeBaseExcelMaxFiles        = 8
)

// pageKnowledgeBaseExcelImport 处理知识库表格页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseExcelImport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, knowledgeBaseExcelMaxRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "Excel 上传内容过大或格式无效", http.StatusBadRequest)
		return
	}
	projectID := int64Value(r.FormValue("projectId"))
	knowledgeBaseID := int64Value(r.FormValue("knowledgeBaseId"))
	nodeID := int64Value(r.FormValue("nodeId"))
	destination := knowledgeBasePageURL(projectID, knowledgeBaseID, nodeID, "")
	if projectID <= 0 {
		http.Error(w, "项目 ID 无效", http.StatusBadRequest)
		return
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", "update", projectID) {
		http.Error(w, "没有执行导入的权限", http.StatusForbidden)
		return
	}
	headers := r.MultipartForm.File["file"]
	if len(headers) == 0 || len(headers) > knowledgeBaseExcelMaxFiles {
		s.redirectKnowledgeBaseExcelError(w, r, destination, fmt.Errorf("请选择 1 到 %d 个 XLSX 文件", knowledgeBaseExcelMaxFiles))
		return
	}
	files := make([]knowledgebaseexcel.File, 0, len(headers))
	for _, header := range headers {
		if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
			s.redirectKnowledgeBaseExcelError(w, r, destination, fmt.Errorf("仅支持 XLSX 文件: %s", header.Filename))
			return
		}
		file, err := header.Open()
		if err != nil {
			s.redirectKnowledgeBaseExcelError(w, r, destination, err)
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(file, knowledgeBaseExcelMaxFileBytes+1))
		file.Close()
		if readErr != nil {
			s.redirectKnowledgeBaseExcelError(w, r, destination, readErr)
			return
		}
		if len(data) > knowledgeBaseExcelMaxFileBytes {
			s.redirectKnowledgeBaseExcelError(w, r, destination, fmt.Errorf("文件超过 32 MB: %s", header.Filename))
			return
		}
		files = append(files, knowledgebaseexcel.File{Name: header.Filename, Data: data})
	}
	imports, err := knowledgebaseexcel.ParseFiles(files)
	if err != nil {
		s.redirectKnowledgeBaseExcelError(w, r, destination, err)
		return
	}
	if len(imports) > 1 && !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", "create", projectID) {
		http.Error(w, "批量导入需要新增知识库权限", http.StatusForbidden)
		return
	}
	totalNodes := 0
	totalOptions := 0
	lastResult := model.KnowledgeBaseImportResult{}
	for _, imported := range imports {
		targetKnowledgeBaseID := int64(0)
		targetNodeID := int64(0)
		if len(imports) == 1 {
			targetKnowledgeBaseID = knowledgeBaseID
			targetNodeID = nodeID
		}
		if imported.ForceNewLibrary {
			targetKnowledgeBaseID = 0
			targetNodeID = 0
		}
		needsCreatePermission := targetKnowledgeBaseID == 0 || (imported.Kind == knowledgebaseexcel.KindOptions && targetNodeID == 0)
		if needsCreatePermission && !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", "create", projectID) {
			http.Error(w, "没有新增知识库或节点的权限", http.StatusForbidden)
			return
		}
		var result model.KnowledgeBaseImportResult
		if imported.Kind == knowledgebaseexcel.KindLibrary {
			result, err = s.store.ImportKnowledgeBasePackage(r.Context(), projectID, targetKnowledgeBaseID, user.ID, imported.Package)
		} else {
			result, err = s.store.ImportKnowledgeBaseOptions(r.Context(), projectID, targetKnowledgeBaseID, targetNodeID, user.ID, imported.SheetName, imported.SuggestedCode, imported.Options)
		}
		if err != nil {
			s.redirectKnowledgeBaseExcelError(w, r, destination, err)
			return
		}
		lastResult = result
		totalNodes += result.NodeCount
		totalOptions += result.OptionCount
	}
	s.audit(r, user, "knowledge-base", "import", fmt.Sprintf("Excel 导入：%d 个节点，%d 个选项", totalNodes, totalOptions))
	redirectNodeID := lastResult.NodeID
	destination = knowledgeBasePageURL(projectID, lastResult.KnowledgeBaseID, redirectNodeID, "")
	notice := fmt.Sprintf("Excel 导入成功：%d 组 Excel 数据，%d 个节点，%d 个选项", len(imports), totalNodes, totalOptions)
	http.Redirect(w, r, redirectWithNotice(destination, notice), http.StatusSeeOther)
}

// pageKnowledgeBaseLibraryExport 处理知识库目录页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseLibraryExport(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseExcelReadContext(w, r)
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(chi.URLParam(r, "knowledgeBaseId"))
	library, err := s.store.GetKnowledgeBase(r.Context(), projectID, knowledgeBaseID)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "知识库不存在")
		return
	}
	nodes, err := s.store.ListKnowledgeBaseNodes(r.Context(), projectID, knowledgeBaseID, false)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "知识库导出失败")
		return
	}
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportLibrary(buffer, library, nodes); err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "知识库导出失败")
		return
	}
	s.audit(r, user, "knowledge-base", "export", "导出知识库 Excel")
	writeKnowledgeBaseExcelDownload(w, knowledgeBaseExcelFilename(library.Name, "知识库"), buffer.Bytes())
}

// pageKnowledgeBaseNodeOptionsExport 处理知识库节点选项页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageKnowledgeBaseNodeOptionsExport(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.knowledgeBaseExcelReadContext(w, r)
	if !ok {
		return
	}
	knowledgeBaseID := int64Value(r.URL.Query().Get("knowledge_base_id"))
	nodeID := int64Value(chi.URLParam(r, "nodeId"))
	node, err := s.store.GetKnowledgeBaseNode(r.Context(), projectID, knowledgeBaseID, nodeID)
	if err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "知识库节点不存在")
		return
	}
	if !knowledgeBaseNodeSupportsOptions(node.ValueType) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "当前节点不支持选项导出")
		return
	}
	buffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(buffer, node.Name, node.Options); err != nil {
		s.writeKnowledgeBaseAPIError(w, err, "节点选项导出失败")
		return
	}
	s.audit(r, user, "knowledge-base", "export", "导出知识库节点选项 Excel")
	writeKnowledgeBaseExcelDownload(w, knowledgeBaseExcelFilename(node.Name, "选项"), buffer.Bytes())
}

// knowledgeBaseExcelReadContext 执行知识库表格上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) knowledgeBaseExcelReadContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return 0, model.User{}, false
	}
	projectID := int64Value(r.URL.Query().Get("project_id"))
	if projectID <= 0 {
		http.Error(w, "项目 ID 无效", http.StatusBadRequest)
		return 0, model.User{}, false
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, "knowledge-base", "read", projectID) {
		http.Error(w, "没有导出知识库的权限", http.StatusForbidden)
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// redirectKnowledgeBaseExcelError 执行知识库表格错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) redirectKnowledgeBaseExcelError(w http.ResponseWriter, r *http.Request, destination string, err error) {
	message := strings.TrimSpace(err.Error())
	if message == "" {
		message = "Excel 导入失败"
	}
	if len([]rune(message)) > 240 {
		message = string([]rune(message)[:240])
	}
	separator := "?"
	if strings.Contains(destination, "?") {
		separator = "&"
	}
	http.Redirect(w, r, destination+separator+"error="+url.QueryEscape(message), http.StatusSeeOther)
}

// writeKnowledgeBaseExcelDownload 写入知识库表格下载，并保持调用方约定的输入、输出和错误边界。
func writeKnowledgeBaseExcelDownload(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", "knowledge-base.xlsx", url.PathEscape(filename)))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// knowledgeBaseExcelFilename 执行知识库表格，并保持调用方约定的输入、输出和错误边界。
func knowledgeBaseExcelFilename(name, suffix string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "知识库"
	}
	return fmt.Sprintf("%s-%s.xlsx", name, suffix)
}
