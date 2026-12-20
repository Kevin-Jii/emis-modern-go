// Package campusctx 是三期「当前院区」请求上下文的核心（docs/campus-model-plan.md
// 三期）：客户端以 X-Campus-ID 请求头声明当前院区（优先），兼容
// ?campusId= / ?campus_id= 参数；服务端按用户院区归属（Principal/User
// 的 CampusIDs）校验后把当前院区放入 context，供各域 store 读取过滤。
//
// 口径与一期一致：无归属用户不限（声明任意院区均可，未声明为 0=不限）；
// 有归属用户声明归属外院区拒绝；未声明取默认院区（无默认取第一个归属）。
// 本包不依赖 model/identity/authz，避免循环引用；汇总权限判定在 authz。
package campusctx

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Header 是声明当前院区的请求头（Go 头名大小写不敏感，X-Campus-Id 同效）。
const Header = "X-Campus-ID"

var (
	// ErrInvalidCampusID 声明的院区 ID 不是正整数。
	ErrInvalidCampusID = errors.New("院区 ID 无效")
	// ErrCampusForbidden 声明的院区不在用户归属内。
	ErrCampusForbidden = errors.New("没有该院区的访问权限")
)

// Scope 是一次请求的当前院区上下文。
type Scope struct {
	// CampusID 当前院区；0 = 不限（无归属且未声明）。
	CampusID int64
	// Declared 请求是否显式声明了当前院区（请求头或参数），
	// 区别于未声明时取默认/首个归属。
	Declared bool
	// SummaryRequested 请求是否显式声明跨院区汇总
	// （?summary=1 / ?allCampus=1 / ?all_campus=1）。是否放行由
	// authz.CampusFilter 结合汇总权限判定，本包只记录声明。
	SummaryRequested bool
	// SummaryAuthorized 汇总声明已经过 campus:summary:read 权限校验
	// （认证层按当前项目判定后注入，见 apihelper）。store 无 user 时
	// 凭此放行跨院区汇总；仅有 SummaryRequested 声明不放行。
	SummaryAuthorized bool
	// ProjectID 当前项目（认证层按路由/参数注入，0=未声明），供
	// 平台数据隔离在无显式 project 参数的写入路径做项目校验。
	ProjectID int64
}

type scopeContextKey struct{}

// Requested 取请求声明的当前院区原文：X-Campus-ID 请求头优先，
// 其次 campusId、campus_id 参数。请求头非空即以它为准（非法也不
// 回退参数，避免两处声明不一致时悄悄换院区）。未声明返回空串。
func Requested(r *http.Request) string {
	if r == nil {
		return ""
	}
	if value := strings.TrimSpace(r.Header.Get(Header)); value != "" {
		return value
	}
	query := r.URL.Query()
	if value := strings.TrimSpace(query.Get("campusId")); value != "" {
		return value
	}
	return strings.TrimSpace(query.Get("campus_id"))
}

// SummaryRequested 判断请求是否显式声明跨院区汇总：summary /
// allCampus / all_campus 参数为真值（1/true/yes/on，大小写不敏感）。
func SummaryRequested(r *http.Request) bool {
	if r == nil {
		return false
	}
	query := r.URL.Query()
	for _, key := range []string{"summary", "allCampus", "all_campus"} {
		switch strings.ToLower(strings.TrimSpace(query.Get(key))) {
		case "1", "true", "yes", "on":
			return true
		}
	}
	return false
}

// Resolve 解析并校验当前院区：requested 为空取默认/首个归属
// （无归属为 0=不限）；声明值非正整数返回 ErrInvalidCampusID；
// 有归属用户声明归属外院区返回 ErrCampusForbidden；无归属不限。
func Resolve(campusIDs []int64, defaultCampusID int64, requested string) (int64, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		if defaultCampusID > 0 {
			return defaultCampusID, nil
		}
		if len(campusIDs) > 0 {
			return campusIDs[0], nil
		}
		return 0, nil
	}
	campusID, err := strconv.ParseInt(requested, 10, 64)
	if err != nil || campusID <= 0 {
		return 0, ErrInvalidCampusID
	}
	if len(campusIDs) > 0 && !slices.Contains(campusIDs, campusID) {
		return 0, ErrCampusForbidden
	}
	return campusID, nil
}

// FromRequest 按请求声明与用户归属解析当前院区 Scope。
func FromRequest(r *http.Request, campusIDs []int64, defaultCampusID int64) (Scope, error) {
	requested := Requested(r)
	campusID, err := Resolve(campusIDs, defaultCampusID, requested)
	if err != nil {
		return Scope{}, err
	}
	return Scope{
		CampusID:         campusID,
		Declared:         requested != "",
		SummaryRequested: SummaryRequested(r),
	}, nil
}

// WithScope 把当前院区 Scope 放入 context（ctx 为 nil 时以 Background 为底）。
func WithScope(ctx context.Context, scope Scope) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, scopeContextKey{}, scope)
}

// WithCampusID 便捷放入仅含院区 ID 的 Scope（Declared 按 campusID>0 计），
// 供测试与非 HTTP 入口构造上下文。
func WithCampusID(ctx context.Context, campusID int64) context.Context {
	return WithScope(ctx, Scope{CampusID: campusID, Declared: campusID > 0})
}

// FromContext 读取当前院区 Scope；无上下文（未走认证入口注入）
// 返回 ok=false，调用方据此不收窄，保持旧行为。
func FromContext(ctx context.Context) (Scope, bool) {
	if ctx == nil {
		return Scope{}, false
	}
	scope, ok := ctx.Value(scopeContextKey{}).(Scope)
	return scope, ok
}

// CampusID 读取当前院区 ID；无上下文或不限时为 0。
func CampusID(ctx context.Context) int64 {
	scope, _ := FromContext(ctx)
	return scope.CampusID
}

// Attach 校验请求声明的当前院区并原地写入 r 的 context：替换 *r 为
// 带 Scope 的浅拷贝，调用方后续 r.Context() 即含当前院区。
//
// 采用原地替换是因为各域认证入口签名固定为
// func(*http.Request) (model.User, bool)，无法把新 *http.Request
// 回传 handler；同一指针的原地替换是唯一能让 handler 后续
// r.Context() 带上院区的路径。校验失败不修改 r 并返回错误，
// 由调用方写 403 响应。
func Attach(r *http.Request, campusIDs []int64, defaultCampusID int64) (Scope, error) {
	scope, err := FromRequest(r, campusIDs, defaultCampusID)
	if err != nil {
		return Scope{}, err
	}
	*r = *r.WithContext(WithScope(r.Context(), scope))
	return scope, nil
}
