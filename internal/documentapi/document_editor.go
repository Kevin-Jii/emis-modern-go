package documentapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
)

// 电子病历编辑器后端支撑：结构化字段定义（模板 protectedFields
// schema）、选项源引用、草稿自动保存、签名锁定、版本历史与打印
// 入口的一次取数（bootstrap）。选项的实际取值：静态 options 随
// bootstrap 返回；dictionary/knowledge 在平台服务，编辑器按
// optionSources 的引用调平台接口（dictionaries/items、知识库节点）。

// apiDocumentEditorBootstrap GET /document-center/editor/bootstrap
// ?templateId=|templateCode=&documentId=（documentId 可空=新建）。
func (s *Server) apiDocumentEditorBootstrap(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	if r.Method != http.MethodGet {
		documentCenterMethodNotAllowed(w, http.MethodGet)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, authz.PermQuery, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	query := r.URL.Query()
	templateID, err := optionalPositiveInt64(query.Get("templateId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "templateId 无效")
		return
	}
	documentID, err := optionalPositiveInt64(query.Get("documentId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "documentId 无效")
		return
	}
	templateCode := strings.TrimSpace(query.Get("templateCode"))

	var document *model.Document
	if documentID > 0 {
		item, err := s.store.GetDocument(r.Context(), projectID, documentID)
		if errors.Is(err, domainerr.ErrNotFound) {
			s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书不存在")
			return
		}
		if err != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书失败")
			return
		}
		document = &item
		if templateID == 0 && templateCode == "" {
			templateID = item.TemplateID
		}
	}
	var template model.DocumentTemplate
	switch {
	case templateID > 0:
		template, err = s.store.GetDocumentTemplate(r.Context(), projectID, templateID)
	case templateCode != "":
		template, err = s.store.GetDocumentTemplateByCode(r.Context(), projectID, templateCode)
	default:
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "必须提供 templateId、templateCode 或 documentId")
		return
	}
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书模板不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书模板失败")
		return
	}
	if document != nil && document.TemplateID != template.ID {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "文书与模板不匹配")
		return
	}
	// 已建文书以创建时固化的模板快照为准（字段定义/正文/打印样式），
	// 模板改版不回溯；无快照的历史文书回退当前模板。
	if document != nil && document.TemplateSnapshot != nil {
		template = document.TemplateSnapshot.ApplyTo(template)
	}
	fields, err := model.ParseDocumentFieldDefinitions(template.ProtectedFields)
	if err != nil {
		s.writeAPIError(w, http.StatusUnprocessableEntity, "TEMPLATE_FIELDS_INVALID", "模板字段定义无效："+err.Error())
		return
	}
	bootstrap := model.DocumentEditorBootstrap{
		Template:      template,
		Fields:        fields,
		Sections:      documentEditorSections(fields),
		OptionSources: documentEditorOptionSources(fields),
		Document:      document,
		Editable:      document == nil || (document.SignatureStatus != model.DocumentSignatureSigned && document.Status != "VOID"),
		CanRevise: document != nil && document.SignatureStatus == model.DocumentSignatureSigned &&
			document.Status != "VOID" && document.SupersededBy == 0,
		RevisePath: fmt.Sprintf("/api/v1/projects/%d/document-center/documents/{documentId}/revise", projectID),
		Print: model.DocumentEditorPrint{
			RenderPath:   fmt.Sprintf("/api/v1/projects/%d/document-center/documents/{documentId}/render", projectID),
			JobPath:      fmt.Sprintf("/api/v1/projects/%d/document-center/render-jobs/{jobId}", projectID),
			JobFilePath:  fmt.Sprintf("/api/v1/projects/%d/document-center/render-jobs/{jobId}/file", projectID),
			NursingPrint: fmt.Sprintf("/api/v1/projects/%d/nursing-management/print", projectID),
		},
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": bootstrap})
}

func documentEditorSections(fields []model.DocumentFieldDefinition) []string {
	sections := make([]string, 0)
	seen := make(map[string]bool)
	for _, field := range fields {
		if field.Section != "" && !seen[field.Section] {
			seen[field.Section] = true
			sections = append(sections, field.Section)
		}
	}
	return sections
}

func documentEditorOptionSources(fields []model.DocumentFieldDefinition) []model.DocumentEditorOptionSource {
	sources := make([]model.DocumentEditorOptionSource, 0)
	for _, field := range fields {
		switch {
		case len(field.Options) > 0:
			sources = append(sources, model.DocumentEditorOptionSource{
				FieldKey: field.Key, SourceType: "static", Options: field.Options,
			})
		case field.DictionaryType != "":
			sources = append(sources, model.DocumentEditorOptionSource{
				FieldKey: field.Key, SourceType: "dictionary", DictionaryType: field.DictionaryType,
			})
		case field.Knowledge != nil:
			sources = append(sources, model.DocumentEditorOptionSource{
				FieldKey: field.Key, SourceType: "knowledge", Knowledge: field.Knowledge,
			})
		}
	}
	return sources
}

// apiDocumentDraft PUT /document-center/documents/{documentId}/draft
// 编辑器自动保存：乐观锁 version，必填可暂缺，已签名 409。
func (s *Server) apiDocumentDraft(w http.ResponseWriter, r *http.Request, projectID, documentID int64, user model.User) {
	if r.Method != http.MethodPut {
		documentCenterMethodNotAllowed(w, http.MethodPut)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, authz.PermUpdate, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	var input model.DocumentDraftInput
	if !s.decodeDocumentCenterRequest(w, r, &input) {
		return
	}
	if input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "version 必填（乐观锁）")
		return
	}
	item, err := s.store.SaveDocumentDraft(r.Context(), projectID, documentID, user.ID, user.RealName, input)
	s.writeDocumentCenterStoreError(w, err, "保存文书草稿失败", item)
}

// apiDocumentSign POST /document-center/documents/{documentId}/sign
// 签名定稿：必填字段完整才可签，签名后锁定。权限：文书中心更新
// 权限或自定义 SIGN 动作任一即可（SIGN 种子未下发前不堵死编辑器）。
func (s *Server) apiDocumentSign(w http.ResponseWriter, r *http.Request, projectID, documentID int64, user model.User) {
	if r.Method != http.MethodPost {
		documentCenterMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !documentCenterCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限")
		return
	}
	if !authz.HasBusinessPermission(user, projectID, documentCenterPermissionModule, authz.PermUpdate) &&
		!authz.HasCustomBusinessPermission(user, projectID, documentCenterPermissionModule, "SIGN") {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该文书中心操作权限", "errorCode": "PERMISSION_DENIED",
			"projectId": projectID, "permission": authz.BusinessCode(projectID, documentCenterPermissionModule, "SIGN"),
		})
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	var input model.DocumentSignInput
	if !s.decodeDocumentCenterRequest(w, r, &input) {
		return
	}
	if input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "version 必填（乐观锁）")
		return
	}
	item, err := s.store.SignDocument(r.Context(), projectID, documentID, user.ID, user.RealName, input)
	s.writeDocumentCenterStoreError(w, err, "文书签名失败", item)
}

// apiDocumentVersions GET /document-center/documents/{documentId}/versions
func (s *Server) apiDocumentVersions(w http.ResponseWriter, r *http.Request, projectID, documentID int64, user model.User) {
	if r.Method != http.MethodGet {
		documentCenterMethodNotAllowed(w, http.MethodGet)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, authz.PermQuery, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	items, err := s.store.ListDocumentVersions(r.Context(), projectID, documentID)
	s.writeDocumentCenterStoreError(w, err, "查询文书版本历史失败", items)
}

// apiDocumentVersion GET /document-center/documents/{documentId}/versions/{version}
func (s *Server) apiDocumentVersion(w http.ResponseWriter, r *http.Request, projectID, documentID, version int64, user model.User) {
	if r.Method != http.MethodGet {
		documentCenterMethodNotAllowed(w, http.MethodGet)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, authz.PermQuery, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	item, err := s.store.GetDocumentVersion(r.Context(), projectID, documentID, version)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书版本不存在（版本 "+strconv.FormatInt(version, 10)+"）")
		return
	}
	s.writeDocumentCenterStoreError(w, err, "查询文书版本失败", item)
}

// apiDocumentRevise POST /document-center/documents/{documentId}/revise
// 已签文书修订：body {version?, reason}，fork 修订草稿并返回它
// （201）；已有打开的修订草稿时幂等返回该草稿。权限与签名一致：
// 文书中心更新权限或自定义 SIGN 动作任一即可。
func (s *Server) apiDocumentRevise(w http.ResponseWriter, r *http.Request, projectID, documentID int64, user model.User) {
	if r.Method != http.MethodPost {
		documentCenterMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !documentCenterCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限")
		return
	}
	if !authz.HasBusinessPermission(user, projectID, documentCenterPermissionModule, authz.PermUpdate) &&
		!authz.HasCustomBusinessPermission(user, projectID, documentCenterPermissionModule, "SIGN") {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该文书中心操作权限", "errorCode": "PERMISSION_DENIED",
			"projectId": projectID, "permission": authz.BusinessCode(projectID, documentCenterPermissionModule, "SIGN"),
		})
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	var input model.DocumentReviseInput
	if !s.decodeDocumentCenterRequest(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Reason) == "" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "reason 必填（修订原因）")
		return
	}
	item, err := s.store.ReviseDocument(r.Context(), projectID, documentID, user.ID, user.RealName, input)
	if err != nil {
		s.writeDocumentCenterStoreError(w, err, "发起文书修订失败", item)
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": item})
}
