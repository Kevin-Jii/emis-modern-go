// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：document_center.go
// 功能说明：负责文档中心相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentapi

import (
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/documentstore"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
)

const (
	documentCenterPermissionModule = model.DocumentCenterModuleCode
	documentCenterMaxRequestBytes  = int64(12 << 20)
)

// apiProjectDocumentCenter 处理文档中心接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDocumentCenter(w http.ResponseWriter, r *http.Request) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/projects/"+strconv.FormatInt(projectID, 10)+"/document-center")
	templateID, templateErr := optionalPositiveInt64(chi.URLParam(r, "templateId"))
	documentID, documentErr := optionalPositiveInt64(chi.URLParam(r, "documentId"))
	jobID, jobErr := optionalPositiveInt64(chi.URLParam(r, "jobId"))
	version, versionErr := optionalPositiveInt64(chi.URLParam(r, "version"))
	if templateErr != nil || documentErr != nil || jobErr != nil || versionErr != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "资源 ID 无效")
		return
	}

	switch {
	case path == "/templates" && templateID == 0:
		s.apiDocumentTemplates(w, r, projectID, user)
	case path == "/templates/"+strconv.FormatInt(templateID, 10) && templateID > 0:
		s.apiDocumentTemplate(w, r, projectID, templateID, user)
	case path == "/templates/"+strconv.FormatInt(templateID, 10)+"/publish" && templateID > 0:
		s.apiPublishDocumentTemplate(w, r, projectID, templateID, user)
	case path == "/templates/"+strconv.FormatInt(templateID, 10)+"/permissions" && templateID > 0:
		s.apiDocumentTemplatePermissions(w, r, projectID, templateID, user)
	case path == "/documents" && documentID == 0:
		s.apiDocuments(w, r, projectID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10)+"/render" && documentID > 0:
		s.apiRenderDocument(w, r, projectID, documentID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10) && documentID > 0:
		s.apiDocument(w, r, projectID, documentID, user)
	case path == "/render-jobs" && jobID == 0:
		s.apiRenderJobs(w, r, projectID, user)
	case path == "/render-jobs/"+strconv.FormatInt(jobID, 10) && jobID > 0:
		s.apiRenderJob(w, r, projectID, jobID, user)
	case path == "/render-jobs/"+strconv.FormatInt(jobID, 10)+"/file" && jobID > 0:
		s.apiRenderJobFile(w, r, projectID, jobID, user)
	case path == "/editor/bootstrap":
		s.apiDocumentEditorBootstrap(w, r, projectID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10)+"/draft" && documentID > 0:
		s.apiDocumentDraft(w, r, projectID, documentID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10)+"/sign" && documentID > 0:
		s.apiDocumentSign(w, r, projectID, documentID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10)+"/revise" && documentID > 0:
		s.apiDocumentRevise(w, r, projectID, documentID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10)+"/versions" && documentID > 0:
		s.apiDocumentVersions(w, r, projectID, documentID, user)
	case path == "/documents/"+strconv.FormatInt(documentID, 10)+"/versions/"+strconv.FormatInt(version, 10) && documentID > 0 && version > 0:
		s.apiDocumentVersion(w, r, projectID, documentID, version, user)
	default:
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Document Center 接口不存在")
	}
}

type documentTemplateReader interface {
	GetDocumentTemplate(context.Context, int64, int64) (model.DocumentTemplate, error)
}

// apiDocumentTemplate 处理文档模板接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDocumentTemplate(w http.ResponseWriter, r *http.Request, projectID, templateID int64, user model.User) {
	var reader documentTemplateReader
	if s.store != nil {
		reader = s.store
	}
	s.apiDocumentTemplateWithReader(w, r, projectID, templateID, user, reader)
}

// apiDocumentTemplateWithReader 处理文档模板接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDocumentTemplateWithReader(w http.ResponseWriter, r *http.Request, projectID, templateID int64, user model.User, reader documentTemplateReader) {
	if r.Method != http.MethodGet {
		documentCenterMethodNotAllowed(w, http.MethodGet)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, authz.PermQuery, "") {
		return
	}
	if reader == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	item, err := reader.GetDocumentTemplate(r.Context(), projectID, templateID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书模板不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书模板失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": item})
}

// apiDocumentTemplates 处理文档模板接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDocumentTemplates(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	requiredBit := authz.PermQuery
	if r.Method == http.MethodPost {
		requiredBit = authz.PermCreate
	} else if r.Method == http.MethodPut {
		requiredBit = authz.PermUpdate
	} else if r.Method != http.MethodGet {
		documentCenterMethodNotAllowed(w, "GET, POST, PUT")
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, requiredBit, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	switch r.Method {
	case http.MethodGet:
		query, paginated, err := documentTemplateQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		if !paginated {
			items, listErr := s.store.ListDocumentTemplates(r.Context(), projectID)
			if listErr != nil {
				s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书模板失败")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": items})
			return
		}
		page, listErr := s.store.ListDocumentTemplatesPage(r.Context(), projectID, query)
		if listErr != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书模板失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
	case http.MethodPost:
		var input model.DocumentTemplateInput
		if !s.decodeDocumentCenterRequest(w, r, &input) {
			return
		}
		item, err := s.store.CreateDocumentTemplate(r.Context(), projectID, user.ID, input)
		if errors.Is(err, documentstore.ErrInvalidDocumentCenter) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "模板字段无效")
			return
		}
		if err != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "创建文书模板失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": item})
	case http.MethodPut:
		var input model.DocumentTemplateInput
		if !s.decodeDocumentCenterRequest(w, r, &input) {
			return
		}
		item, err := s.store.UpdateDocumentTemplate(r.Context(), projectID, user.ID, input)
		s.writeDocumentCenterStoreError(w, err, "更新文书模板失败", item)
	}
}

// apiPublishDocumentTemplate 处理文档模板接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiPublishDocumentTemplate(w http.ResponseWriter, r *http.Request, projectID, templateID int64, user model.User) {
	if r.Method != http.MethodPost {
		documentCenterMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, 0, "PUBLISH") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	item, err := s.store.PublishDocumentTemplate(r.Context(), projectID, templateID, user.ID)
	s.writeDocumentCenterStoreError(w, err, "发布文书模板失败", item)
}

// apiDocumentTemplatePermissions 处理文档模板权限接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDocumentTemplatePermissions(w http.ResponseWriter, r *http.Request, projectID, templateID int64, user model.User) {
	if r.Method != http.MethodPut {
		documentCenterMethodNotAllowed(w, http.MethodPut)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, 0, "PERMISSIONS") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	var input model.DocumentTemplatePermissionInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	permissions, err := s.store.ReplaceDocumentTemplatePermissions(r.Context(), projectID, templateID, input.Permissions)
	if errors.Is(err, documentstore.ErrInvalidDocumentCenter) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "模板权限字段无效")
		return
	}
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书模板不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "保存文书模板权限失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": permissions})
}

// apiDocuments 处理文档接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDocuments(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	requiredBit := authz.PermQuery
	if r.Method == http.MethodPost {
		requiredBit = authz.PermCreate
	} else if r.Method != http.MethodGet {
		documentCenterMethodNotAllowed(w, "GET, POST")
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, requiredBit, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		query, err := documentQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.store.ListDocuments(r.Context(), projectID, query)
		if err != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
		return
	}
	var input model.DocumentInput
	if !s.decodeDocumentCenterRequest(w, r, &input) {
		return
	}
	item, err := s.store.CreateDocument(r.Context(), projectID, user.ID, user.RealName, input)
	if err == nil {
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": item})
		return
	}
	s.writeDocumentCenterStoreError(w, err, "创建文书失败", item)
}

// apiDocument 处理文档接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDocument(w http.ResponseWriter, r *http.Request, projectID, documentID int64, user model.User) {
	var requiredBit uint64
	switch r.Method {
	case http.MethodGet:
		requiredBit = authz.PermQuery
	case http.MethodPost:
		requiredBit = authz.PermCreate
	case http.MethodPut:
		requiredBit = authz.PermUpdate
	default:
		documentCenterMethodNotAllowed(w, "GET, POST, PUT")
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, requiredBit, "") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		item, err := s.store.GetDocument(r.Context(), projectID, documentID)
		s.writeDocumentCenterStoreError(w, err, "查询文书失败", item)
		return
	}
	var input model.DocumentInput
	if !s.decodeDocumentCenterRequest(w, r, &input) {
		return
	}
	item, err := s.store.UpdateDocument(r.Context(), projectID, documentID, user.ID, user.RealName, input)
	s.writeDocumentCenterStoreError(w, err, "更新文书失败", item)
}

// decodeDocumentCenterRequest 解码文档中心请求，并保持调用方约定的输入、输出和错误边界。
func (s *Server) decodeDocumentCenterRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, documentCenterMaxRequestBytes)
	if err := decodeStrictJSONReader(r.Body, target); err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			s.writeAPIError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "文书或模板内容超过 12 MB，请压缩图片后重试")
			return false
		}
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return false
	}
	return true
}

// apiRenderDocument 处理渲染文档接口请求：POST body 可空（全量
// 打印）；续打传 {mode:"continuation",sinceVersion,topBlankMm,
// pageRange}，只渲染 sinceVersion 之后新增/变更块、抑制页眉页脚、
// 页首预留 topBlankMm 空白。生效模板以文书创建快照为准；已签名
// 文书自动签名入印（正文自带签名占位时只注入参数不追加签名块）。
func (s *Server) apiRenderDocument(w http.ResponseWriter, r *http.Request, projectID, documentID int64, user model.User) {
	if r.Method != http.MethodPost {
		documentCenterMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.requireDocumentCenterPermission(w, user, projectID, 0, "RENDER") {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "文书中心数据存储不可用")
		return
	}
	var input model.DocumentRenderInput
	if r.ContentLength > 0 {
		if !s.decodeDocumentCenterRequest(w, r, &input) {
			return
		}
	}
	document, err := s.store.GetDocument(r.Context(), projectID, documentID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询待渲染文书失败")
		return
	}
	if err := input.Normalize(document.Version); err != nil {
		if errors.Is(err, model.ErrDocumentContinuationNoNewContent) {
			s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": http.StatusUnprocessableEntity, "errorCode": "CONTINUATION_NO_NEW_CONTENT",
				"message": "sinceVersion 已是当前版本，没有新增内容可续打",
				"data":    map[string]any{"documentId": documentID, "latestVersion": document.Version},
			})
			return
		}
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	template, err := s.store.GetDocumentTemplateForRender(r.Context(), projectID, document.TemplateID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusConflict, "TEMPLATE_NOT_FOUND", "文书模板不存在或不属于当前项目")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询文书模板失败")
		return
	}
	if document.TemplateSnapshot != nil {
		template = document.TemplateSnapshot.ApplyTo(template)
		document.TemplateVersion = template.Version
	}
	// 打印正文以 fieldValues 同步内嵌节点（签印一致）；节点对账
	// 失败（未知/重复）拒绝渲染，不把错位正文印到纸上。
	definitions, err := model.ParseDocumentFieldDefinitions(template.ProtectedFields)
	if err != nil {
		s.writeAPIError(w, http.StatusUnprocessableEntity, "TEMPLATE_FIELDS_INVALID", "模板字段定义无效："+err.Error())
		return
	}
	syncedBody, _, nodeInvalid := model.SyncDocumentFieldNodes(
		document.ContentHTML, definitions, document.FieldValues, document.FieldValues, false)
	if len(nodeInvalid) > 0 {
		s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": http.StatusUnprocessableEntity, "errorCode": "DOCUMENT_FIELDS_INCOMPLETE",
			"message": "内嵌字段节点与字段定义不一致，已阻止打印",
			"data":    map[string]any{"missing": []string{}, "invalid": nodeInvalid},
		})
		return
	}
	overrides := map[string]string{}
	if input.Mode == model.DocumentRenderModeContinuation {
		since, err := s.store.GetDocumentVersion(r.Context(), projectID, documentID, input.SinceVersion)
		if errors.Is(err, domainerr.ErrNotFound) {
			s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": http.StatusUnprocessableEntity, "errorCode": "CONTINUATION_BASE_NOT_FOUND",
				"message": "sinceVersion 对应的版本快照不存在，无法续打",
				"data":    map[string]any{"documentId": documentID, "sinceVersion": input.SinceVersion, "latestVersion": document.Version},
			})
			return
		}
		if err != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询续打基准版本失败")
			return
		}
		sinceBody, _, _ := model.SyncDocumentFieldNodes(
			since.ContentHTML, definitions, since.FieldValues, since.FieldValues, false)
		continuation, changed := model.BuildDocumentContinuationContent(
			syncedBody, sinceBody, input.SinceVersion, input.TopBlankMm)
		signatureBlock := ""
		if document.SignatureStatus == model.DocumentSignatureSigned &&
			!model.DocumentContentHasSignatureMark(continuation) {
			signatureBlock = model.DocumentSignatureBlockHTML(
				document.SignedByName, document.SignedAt, document.SignatureImage)
		}
		if !changed && signatureBlock == "" {
			s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": http.StatusUnprocessableEntity, "errorCode": "CONTINUATION_NO_NEW_CONTENT",
				"message": "sinceVersion 之后正文无新增/变更块，没有可续打内容",
				"data":    map[string]any{"documentId": documentID, "sinceVersion": input.SinceVersion, "latestVersion": document.Version},
			})
			return
		}
		// 续打打在已印纸张上：抑制页眉页脚防重印，模板正文不参与。
		overrides["bodyHtml"] = continuation + signatureBlock
		overrides["templateBodyHtml"] = ""
		overrides["headerHtml"] = ""
		overrides["footerHtml"] = ""
	} else {
		body := syncedBody
		if document.SignatureStatus == model.DocumentSignatureSigned &&
			!model.DocumentContentHasSignatureMark(body, template.HeaderHTML, template.FooterHTML) {
			body += model.DocumentSignatureBlockHTML(
				document.SignedByName, document.SignedAt, document.SignatureImage)
		}
		overrides["bodyHtml"] = body
	}
	job, failure, err := ExecuteRenderJobWithOptions(r.Context(), s.store, s.adapters, projectID, document, template, user, overrides, input)
	if err != nil {
		if job.ID == 0 {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "创建渲染任务失败")
		} else {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "保存渲染结果失败")
		}
		return
	}
	if failure == nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": job})
		return
	}
	s.writeJSON(w, failure.HTTPStatus, map[string]any{
		"code": failure.HTTPStatus, "message": failure.Message, "msg": failure.Message,
		"errorCode": failure.ErrorCode, "data": job,
	})
}

// documentPrintParameters 执行文档打印参数，并保持调用方约定的输入、输出和错误边界。
func documentPrintParameters(document model.Document, template model.DocumentTemplate, user model.User) map[string]string {
	margins, _ := json.Marshal(template.Margins)
	return map[string]string{
		"bodyHtml":         document.ContentHTML,
		"templateBodyHtml": template.BodyHTML,
		"headerHtml":       template.HeaderHTML,
		"footerHtml":       template.FooterHTML,
		"printCss":         template.PrintCSS,
		"paperSize":        template.PaperSize,
		"orientation":      template.Orientation,
		"margins":          string(margins),
		"title":            document.Title,
		"patientName":      document.PatientName,
		"visitNo":          document.VisitNo,
		"date":             document.UpdatedAt,
		"doctorName":       user.RealName,
		"hospitalName":     user.HospitalName,
		// 签名入印参数：模板/正文可用 {{signature.name}}、
		// {{signature.date}}、{{signature.image}}（及 signedByName/
		// signedAt/signatureImage 别名）占位；未签名时为空串。
		"signedByName":    document.SignedByName,
		"signedAt":        strings.Replace(document.SignedAt, "T", " ", 1),
		"signatureImage":  document.SignatureImage,
		"signatureStatus": document.SignatureStatus,
		"documentVersion": strconv.FormatInt(document.Version, 10),
		"templateVersion": strconv.FormatInt(template.Version, 10),
	}
}

// documentRenderFailure 执行文档渲染，并保持调用方约定的输入、输出和错误边界。
func documentRenderFailure(err error) (int, string, string) {
	if integration.PublicErrorCode(err) == string(integration.ErrorUnavailable) {
		return http.StatusNotImplemented, "NOT_CONFIGURED", "PDF 渲染依赖未配置；请配置 Go PrintService/Playwright PDF 渲染适配器"
	}
	return http.StatusBadGateway, "RENDER_FAILED", "文书 PDF 渲染失败"
}

// apiRenderJobs 处理渲染任务接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRenderJobs(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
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
	query, err := renderJobQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListRenderJobs(r.Context(), projectID, query)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询渲染任务失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiRenderJob 处理渲染任务接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRenderJob(w http.ResponseWriter, r *http.Request, projectID, jobID int64, user model.User) {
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
	job, err := s.store.GetRenderJob(r.Context(), projectID, jobID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "渲染任务不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询渲染任务失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": job})
}

// apiRenderJobFile 处理渲染任务文件接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRenderJobFile(w http.ResponseWriter, r *http.Request, projectID, jobID int64, user model.User) {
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
	job, content, err := s.store.ReadRenderJobOutput(r.Context(), projectID, jobID)
	if errors.Is(err, domainerr.ErrNotFound) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "渲染任务不存在")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "读取 PDF 产物失败")
		return
	}
	if job.Status != "COMPLETED" || len(content) == 0 {
		s.writeAPIError(w, http.StatusConflict, "OUTPUT_NOT_READY", "PDF 产物尚未生成")
		return
	}
	contentType := job.ContentType
	if contentType == "" {
		contentType = "application/pdf"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", job.FileName))
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// requireDocumentCenterPermission 校验并取得文档中心权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireDocumentCenterPermission(w http.ResponseWriter, user model.User, projectID int64, requiredBit uint64, customAction string) bool {
	if !documentCenterCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限")
		return false
	}
	allowed := false
	permission := ""
	if customAction != "" {
		allowed = authz.HasCustomBusinessPermission(user, projectID, documentCenterPermissionModule, customAction)
		permission = authz.BusinessCode(projectID, documentCenterPermissionModule, customAction)
	} else {
		allowed = authz.HasBusinessPermission(user, projectID, documentCenterPermissionModule, requiredBit)
		permission = authz.BusinessCode(projectID, documentCenterPermissionModule, authz.PermissionMaskCode(requiredBit))
	}
	if !allowed {
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "没有该文书中心操作权限", "errorCode": "PERMISSION_DENIED", "projectId": projectID, "permission": permission})
		return false
	}
	return true
}

// documentCenterCanAccessProject 执行文档中心，并保持调用方约定的输入、输出和错误边界。
func documentCenterCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectPermissions[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

// documentTemplateQuery 执行文档模板查询，并保持调用方约定的输入、输出和错误边界。
func documentTemplateQuery(r *http.Request) (model.DocumentTemplateQuery, bool, error) {
	values := r.URL.Query()
	queryKeys := []string{"keyword", "templateType", "type", "departmentId", "status", "enabled", "pageNum", "pageSize"}
	paginated := false
	for _, key := range queryKeys {
		if _, ok := values[key]; ok {
			paginated = true
			break
		}
	}
	query := model.DocumentTemplateQuery{
		Keyword:      strings.TrimSpace(values.Get("keyword")),
		TemplateType: strings.TrimSpace(values.Get("templateType")),
		PageNum:      1,
		PageSize:     20,
	}
	if query.TemplateType == "" {
		query.TemplateType = strings.TrimSpace(values.Get("type"))
	}
	if value := strings.TrimSpace(values.Get("departmentId")); value != "" {
		departmentID, err := strconv.ParseInt(value, 10, 64)
		if err != nil || departmentID <= 0 {
			return model.DocumentTemplateQuery{}, false, errors.New("departmentId 无效")
		}
		query.DepartmentID = departmentID
	}
	if value := strings.TrimSpace(values.Get("enabled")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return model.DocumentTemplateQuery{}, false, errors.New("enabled 无效")
		}
		query.Enabled = &enabled
	}
	if status := strings.ToUpper(strings.TrimSpace(values.Get("status"))); status != "" {
		switch status {
		case "DRAFT", "PUBLISHED", "ARCHIVED":
			query.Status = status
		case "ENABLED", "ACTIVE", "1", "DISABLED", "INACTIVE", "0":
			enabled := status == "ENABLED" || status == "ACTIVE" || status == "1"
			if query.Enabled != nil && *query.Enabled != enabled {
				return model.DocumentTemplateQuery{}, false, errors.New("status 与 enabled 冲突")
			}
			query.Enabled = &enabled
		default:
			return model.DocumentTemplateQuery{}, false, errors.New("status 无效")
		}
	}
	for key, target := range map[string]*int{"pageNum": &query.PageNum, "pageSize": &query.PageSize} {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed <= 0 || (key == "pageSize" && parsed > 100) {
				return model.DocumentTemplateQuery{}, false, fmt.Errorf("%s 无效", key)
			}
			*target = parsed
		}
	}
	return query, paginated, nil
}

// documentQuery 执行文档查询，并保持调用方约定的输入、输出和错误边界。
func documentQuery(r *http.Request) (model.DocumentQuery, error) {
	query := model.DocumentQuery{VisitNo: strings.TrimSpace(r.URL.Query().Get("visitNo")), Status: strings.TrimSpace(r.URL.Query().Get("status"))}
	for key, target := range map[string]*int64{"templateId": &query.TemplateID, "patientId": &query.PatientID} {
		if value := strings.TrimSpace(r.URL.Query().Get(key)); value != "" {
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil || parsed <= 0 {
				return model.DocumentQuery{}, fmt.Errorf("%s 无效", key)
			}
			*target = parsed
		}
	}
	for key, target := range map[string]*int{"pageNum": &query.PageNum, "pageSize": &query.PageSize} {
		if value := strings.TrimSpace(r.URL.Query().Get(key)); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed <= 0 || (key == "pageSize" && parsed > 100) {
				return model.DocumentQuery{}, fmt.Errorf("%s 无效", key)
			}
			*target = parsed
		}
	}
	return query, nil
}

// renderJobQuery 渲染任务查询，并保持调用方约定的输入、输出和错误边界。
func renderJobQuery(r *http.Request) (model.RenderJobQuery, error) {
	query := model.RenderJobQuery{}
	for key, target := range map[string]*int{"pageNum": &query.PageNum, "pageSize": &query.PageSize} {
		if value := strings.TrimSpace(r.URL.Query().Get(key)); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed <= 0 || (key == "pageSize" && parsed > 100) {
				return model.RenderJobQuery{}, fmt.Errorf("%s 无效", key)
			}
			*target = parsed
		}
	}
	return query, nil
}

// documentCenterMethodNotAllowed 执行文档中心，并保持调用方约定的输入、输出和错误边界。
func documentCenterMethodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusMethodNotAllowed)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": http.StatusMethodNotAllowed, "message": "请求方法不允许", "msg": "请求方法不允许", "errorCode": "METHOD_NOT_ALLOWED"})
}

// writeDocumentCenterStoreError 写入文档中心存储错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeDocumentCenterStoreError(w http.ResponseWriter, err error, fallback string, data any) {
	var fieldValuesErr *documentstore.ErrDocumentFieldValuesInvalid
	var conflictErr *documentstore.ErrDocumentConflict
	var signedErr *documentstore.ErrDocumentSignedConflict
	switch {
	case err == nil:
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
	case errors.As(err, &fieldValuesErr):
		s.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": http.StatusUnprocessableEntity, "errorCode": "DOCUMENT_FIELDS_INCOMPLETE",
			"message": fieldValuesErr.Error(),
			"data":    map[string]any{"missing": fieldValuesErr.Missing, "invalid": fieldValuesErr.Invalid},
		})
	case errors.As(err, &signedErr):
		s.writeJSON(w, http.StatusConflict, map[string]any{
			"code": http.StatusConflict, "errorCode": "DOCUMENT_SIGNED",
			"message": "文书已签名锁定，不能再编辑或重复签名",
			"data":    map[string]any{"documentId": signedErr.DocumentID, "latestVersion": signedErr.LatestVersion, "version": signedErr.LatestVersion},
		})
	case errors.Is(err, documentstore.ErrDocumentSigned):
		s.writeAPIError(w, http.StatusConflict, "DOCUMENT_SIGNED", "文书已签名锁定，不能再编辑或重复签名")
	case errors.Is(err, documentstore.ErrDocumentSuperseded):
		s.writeAPIError(w, http.StatusConflict, "DOCUMENT_SUPERSEDED", "文书已被修订件取代，请对最新修订件操作")
	case errors.Is(err, documentstore.ErrDocumentNotSigned):
		s.writeAPIError(w, http.StatusConflict, "DOCUMENT_NOT_SIGNED", "只有已签名文书可以发起修订")
	case errors.Is(err, documentstore.ErrInvalidDocumentCenter):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "文书中心字段无效")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "文书中心资源不存在")
	case errors.As(err, &conflictErr):
		s.writeJSON(w, http.StatusConflict, map[string]any{
			"code": http.StatusConflict, "errorCode": "CONCURRENT_MODIFICATION",
			"message": "文书已被其他用户修改，请刷新到最新版本后重试",
			"data":    map[string]any{"documentId": conflictErr.DocumentID, "latestVersion": conflictErr.LatestVersion, "version": conflictErr.LatestVersion},
		})
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "文书中心资源已被其他用户修改，请刷新后重试")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
