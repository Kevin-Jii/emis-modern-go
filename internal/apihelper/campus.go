package apihelper

import (
	"errors"
	"net/http"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
)

// AttachCampusContext 是各域认证入口的当前院区注入（三期）：按
// X-Campus-ID 请求头（优先）或 campusId/campus_id 参数解析当前院区，
// 按 user.CampusIDs 校验归属（无归属不限、未声明取默认/首个归属），
// 成功后原地写入 r 的 context 供 handler/store 读取
// （campusctx.FromContext / authz.CampusFilter）。
// 声明非法或越界写 403 统一信封并返回 false，调用方直接 return。
func AttachCampusContext(w http.ResponseWriter, r *http.Request, user model.User) bool {
	return AttachCampusContextForProject(w, r, user, 0)
}

// AttachCampusContextForProject 同 AttachCampusContext，并按当前项目判定
// 跨院区汇总放行：请求显式声明 summary/allCampus 且持有
// campus:summary:read（authz.HasCampusSummaryPermission）时注入
// SummaryAuthorized，store 无 user 时凭此不收窄；无权限的汇总声明
// 仍按当前院区过滤，不报错、不放宽。
func AttachCampusContextForProject(w http.ResponseWriter, r *http.Request, user model.User, projectID int64) bool {
	scope, err := campusctx.Attach(r, user.CampusIDs, user.DefaultCampusID)
	if err != nil {
		WriteCampusError(w, err)
		return false
	}
	scope.ProjectID = projectID
	if scope.SummaryRequested && authz.HasCampusSummaryPermission(user, projectID) {
		scope.SummaryAuthorized = true
	}
	*r = *r.WithContext(campusctx.WithScope(r.Context(), scope))
	return true
}

// WriteCampusError 把当前院区校验错误写为 403 统一信封
// （声明非法与越界同为 403，errorCode 区分）。
func WriteCampusError(w http.ResponseWriter, err error) {
	code := "CAMPUS_ACCESS_DENIED"
	if errors.Is(err, campusctx.ErrInvalidCampusID) {
		code = "INVALID_CAMPUS_ID"
	}
	httpresponse.WriteAPIError(w, http.StatusForbidden, code, err.Error())
}
