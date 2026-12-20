package documentapi

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// RenderStore 是统一渲染管线需要的持久化面，由 documentstore 实现；
// 文书中心渲染与护理文书打印共用同一条管线，避免两套 job 语义。
type RenderStore interface {
	CreateRenderJob(ctx context.Context, projectID int64, document model.Document, userID int64, input model.DocumentRenderInput, contentHash string) (model.RenderJob, error)
	CompleteRenderJob(ctx context.Context, projectID, jobID int64, rendered integration.RenderedDocument) error
	FailRenderJob(ctx context.Context, projectID, jobID int64, errorCode, message string) error
	GetRenderJob(ctx context.Context, projectID, jobID int64) (model.RenderJob, error)
}

// RenderFailure 描述渲染适配器层失败（依赖未配置/渲染失败），job 已
// 落 FAILED；HTTPStatus/ErrorCode/Message 与文书中心既有口径一致。
type RenderFailure struct {
	HTTPStatus int
	ErrorCode  string
	Message    string
}

// ExecuteRenderJob 全量渲染（护理打印等既有调用方）。
func ExecuteRenderJob(
	ctx context.Context,
	store RenderStore,
	adapters integration.Adapters,
	projectID int64,
	document model.Document,
	template model.DocumentTemplate,
	user model.User,
	overrides map[string]string,
) (model.RenderJob, *RenderFailure, error) {
	return ExecuteRenderJobWithOptions(ctx, store, adapters, projectID, document, template, user,
		overrides, model.DocumentRenderInput{Mode: model.DocumentRenderModeFull})
}

// ExecuteRenderJobWithOptions 创建渲染任务并同步执行 PDF 渲染。
// job 落 documentVersion/templateVersion/contentHash/续打参数/
// requestedBy，完成后回填 pageCount；pageRange 非空时只保留选定
// 页（抽页失败明确报 RENDER_FAILED，不静默输出全量）。
// overrides 覆盖默认打印参数（如护理打印的 date/doctorName、续打
// 的 bodyHtml 与抑制页眉页脚），键与 documentPrintParameters 一致。
func ExecuteRenderJobWithOptions(
	ctx context.Context,
	store RenderStore,
	adapters integration.Adapters,
	projectID int64,
	document model.Document,
	template model.DocumentTemplate,
	user model.User,
	overrides map[string]string,
	input model.DocumentRenderInput,
) (model.RenderJob, *RenderFailure, error) {
	if input.Mode == "" {
		input.Mode = model.DocumentRenderModeFull
	}
	params := documentPrintParameters(document, template, user)
	for key, value := range overrides {
		params[key] = value
	}
	params["renderMode"] = input.Mode
	params["sinceVersion"] = strconv.FormatInt(input.SinceVersion, 10)
	params["topBlankMm"] = strconv.FormatFloat(input.TopBlankMm, 'f', -1, 64)
	params["pageRange"] = input.PageRange
	contentHash := model.DocumentRenderContentHash(params["bodyHtml"], params["printCss"], input)

	job, err := store.CreateRenderJob(ctx, projectID, document, user.ID, input, contentHash)
	if err != nil {
		return model.RenderJob{}, nil, err
	}
	var renderErr error
	if adapters.Print == nil {
		renderErr = &integration.Error{Kind: integration.ErrorUnavailable, System: "PRINT", Operation: "Render"}
	} else {
		rendered, err := adapters.Print.Render(ctx, integration.PrintRequest{
			ProjectID: projectID, TemplateCode: template.Code,
			DocumentID: strconv.FormatInt(document.ID, 10), Parameters: params,
		})
		renderErr = err
		if renderErr == nil && (len(rendered.Content) == 0 || !strings.EqualFold(rendered.ContentType, "application/pdf")) {
			renderErr = errors.New("render adapter returned no PDF output")
		}
		if renderErr == nil && input.PageRange != "" {
			pages, parseErr := model.ParseDocumentPageRange(input.PageRange)
			if parseErr != nil {
				renderErr = parseErr
			} else if extracted, extractErr := model.ExtractPDFPages(rendered.Content, pages); extractErr != nil {
				renderErr = extractErr
			} else {
				rendered.Content = extracted
			}
		}
		if renderErr == nil {
			if completeErr := store.CompleteRenderJob(ctx, projectID, job.ID, rendered); completeErr != nil {
				return job, nil, completeErr
			}
			completed, _ := store.GetRenderJob(ctx, projectID, job.ID)
			if completed.ID != 0 {
				job = completed
			} else {
				job.Status = "COMPLETED"
				job.HasOutput = true
				job.OutputSize = int64(len(rendered.Content))
				job.ContentType = rendered.ContentType
				job.FileName = rendered.FileName
				job.PageCount = model.CountPDFPages(rendered.Content)
			}
			return job, nil, nil
		}
	}
	status, errorCode, message := documentRenderFailure(renderErr)
	_ = store.FailRenderJob(ctx, projectID, job.ID, errorCode, message)
	failed, _ := store.GetRenderJob(ctx, projectID, job.ID)
	if failed.ID != 0 {
		job = failed
	} else {
		job.Status = "FAILED"
		job.ErrorCode = errorCode
		job.ErrorMessage = message
	}
	return job, &RenderFailure{HTTPStatus: status, ErrorCode: errorCode, Message: message}, nil
}
