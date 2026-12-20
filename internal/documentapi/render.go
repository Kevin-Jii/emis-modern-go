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
	CreateRenderJob(ctx context.Context, projectID, documentID, userID int64) (model.RenderJob, error)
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

// ExecuteRenderJob 创建渲染任务并同步执行 PDF 渲染：成功返回
// COMPLETED job；适配器未配置/渲染失败返回已落 FAILED 的 job 与
// *RenderFailure；创建 job 或保存产物失败返回普通 error（job 可能
// 仍为 QUEUED，沿用文书中心既有语义）。overrides 覆盖默认打印参数
// （如护理打印的 date=记录时间、doctorName=评估人），键与
// documentPrintParameters 一致。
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
	job, err := store.CreateRenderJob(ctx, projectID, document.ID, user.ID)
	if err != nil {
		return model.RenderJob{}, nil, err
	}
	var renderErr error
	if adapters.Print == nil {
		renderErr = &integration.Error{Kind: integration.ErrorUnavailable, System: "PRINT", Operation: "Render"}
	} else {
		params := documentPrintParameters(document, template, user)
		for key, value := range overrides {
			params[key] = value
		}
		rendered, err := adapters.Print.Render(ctx, integration.PrintRequest{
			ProjectID: projectID, TemplateCode: template.Code,
			DocumentID: strconv.FormatInt(document.ID, 10), Parameters: params,
		})
		renderErr = err
		if renderErr == nil && (len(rendered.Content) == 0 || !strings.EqualFold(rendered.ContentType, "application/pdf")) {
			renderErr = errors.New("render adapter returned no PDF output")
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
