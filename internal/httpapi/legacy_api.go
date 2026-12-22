// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：legacy_api.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/integration"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// code 生成编码，并保持调用方约定的输入、输出和错误边界。
func (s *Server) code(w http.ResponseWriter) {
	captcha := s.config.Auth.DevCaptcha
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><rect width="120" height="40" fill="#eef3f8"/><text x="60" y="27" text-anchor="middle" font-size="20" fill="#34495e">%s</text></svg>`, captcha)
	img := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "img": img, "uuid": "dev-code", "captchaEnabled": true})
}

// ruoyiLogin 执行登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) ruoyiLogin(w http.ResponseWriter, r *http.Request) {
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, 400, "请求参数格式错误")
		return
	}
	_, token, err := s.authenticate(r.Context(), payload)
	if err != nil {
		s.writeMessage(w, 500, "账号、工号或密码错误")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": map[string]any{"access_token": token.Value, "expires_in": int(time.Until(token.ExpiresAt).Seconds())}})
}

// refresh 校验当前令牌仍有效，并按兼容接口契约返回配置的令牌有效期秒数。
func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": int((time.Duration(s.config.Auth.TokenTTLHours) * time.Hour).Seconds())})
}

// logout 吊销请求携带的访问令牌；即使令牌缺失也返回兼容客户端期望的成功响应。
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token := apihelper.BearerToken(r); token != "" {
		_ = s.revokeAccessToken(r.Context(), token)
	}
	s.writeMessage(w, 200, "退出成功")
}

// ruoyiUserInfo 执行用户，并保持调用方约定的输入、输出和错误边界。
func (s *Server) ruoyiUserInfo(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "user": publicUser(user), "roles": user.Roles, "permissions": user.Permissions, "posts": []string{}})
}

// ruoyiRouters 执行路由，并保持调用方约定的输入、输出和错误边界。
func (s *Server) ruoyiRouters(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	project, err := s.store.ProjectBySystemID(r.Context(), "manager")
	if err != nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": []any{}})
		return
	}
	if !apihelper.UserCanAccessProject(user, project.ID) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "msg": "没有该项目菜单权限", "data": []any{}})
		return
	}
	currentCampusID, campusErr := resolveCurrentCampus(user, requestedCampusID(r))
	if campusErr != nil {
		s.writeCampusError(w, campusErr)
		return
	}
	if scopeErr := s.checkProjectCampusScope(r.Context(), project.ID, currentCampusID); scopeErr != nil {
		if errors.Is(scopeErr, errProjectNotCampus) {
			s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "msg": scopeErr.Error(), "data": []any{}})
		} else {
			s.writeMessage(w, 500, "查询项目院区绑定失败")
		}
		return
	}
	menus, err := s.store.ProjectMenus(r.Context(), project.ID)
	if err != nil {
		s.writeMessage(w, 500, "查询菜单失败")
		return
	}
	scopedUser := scopedUserForCampus(user, project.ID, currentCampusID, requestedCampusID(r))
	menus = filterMenusByCampus(scopedUser, authorizedProjectMenus(scopedUser, project.ID, menus), currentCampusID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "data": buildRuoYiRoutes(menus), "userId": user.ID, "campusId": currentCampusID, "campuses": s.campusesForUser(r.Context(), user)})
}

// legacyEMIS 执行旧版兼容急诊系统，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyEMIS(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/cdr")
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, ".json")
	path = strings.TrimPrefix(path, "emis/")
	path = strings.TrimPrefix(path, "firstaid/")
	path = strings.TrimPrefix(path, "auth/")
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, 400, "请求参数格式错误")
		return
	}
	switch path {
	case "sso/getToken", "sso/freeLogin", "emrbase/freeLogin", "auth2/login", "oauth/token":
		s.legacyLogin(r.Context(), w, payload, path)
	case "sso/check":
		_, ok := s.currentUserFromToken(r.Context(), payload.Get("access_token"))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "flag": ok})
	case "sso/exit":
		if token := firstValue(payload, "access_token", "token"); token != "" {
			_ = s.revokeAccessToken(r.Context(), token)
		}
		s.writeMessage(w, 200, "退出成功")
	case "sso/getSystemPermission", "sso/getSsoSystemByEmpidAndSystemidDtoWbXt":
		s.legacyMenus(r, w, payload)
	case "nrsconsent/getEmpType":
		s.legacyProjectUserRoles(w, r, payload)
	case "ca/sign/createAuth":
		authorization, adapterErr := s.adapters.CA.CreateAuthorization(r.Context(), integration.SignAuthorizationRequest{
			ProjectID:  int64Value(firstValue(payload, "projectId", "project_id")),
			UserID:     int64Value(firstValue(payload, "userId", "user_id")),
			EmployeeNo: firstValue(payload, "empid", "employeeNo"),
			Purpose:    firstValue(payload, "purpose", "businessType"),
		})
		if adapterErr != nil {
			apihelper.WriteExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": authorization})
	case "ca/sign/authVerify":
		authorization, adapterErr := s.adapters.CA.VerifyAuthorization(r.Context(), firstValue(payload, "authorizationId", "authCode"))
		if adapterErr != nil {
			apihelper.WriteExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": authorization})
	case "ca/sign/saveAuthResult":
		signature, adapterErr := s.adapters.CA.Sign(r.Context(), integration.SignRequest{
			AuthorizationID: firstValue(payload, "authorizationId", "authCode"),
			Digest:          firstValue(payload, "digest", "dataHash"),
			Algorithm:       firstValue(payload, "algorithm", "signAlgorithm"),
		})
		if adapterErr != nil {
			apihelper.WriteExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": signature})
	case "emg/getemplistbypage", "emg/getemplistbypageEmgDatAsc", "emg/getLqEmgListByPageAndConditons", "emg/pageLgLqPatient":
		s.patientAPI.LegacyPatientList(w, r, payload, path)
	case "emrbase/getHzxxByVstCad":
		patient, adapterErr := s.adapters.MPI.GetPatientByCard(r.Context(), firstValue(payload, "vstCad", "visitCard"))
		if adapterErr != nil {
			apihelper.WriteExternalError(w, adapterErr)
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": patient})
	default:
		s.writeMessage(w, 501, "该业务接口属于急诊子平台，尚未接入身份认证平台")
	}
}

// legacyLogin 执行旧版兼容登录，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyLogin(ctx context.Context, w http.ResponseWriter, payload url.Values, path string) {
	if strings.HasSuffix(path, "freeLogin") || path == "auth2/login" {
		s.writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "免密登录未接入正式身份提供方")
		return
	}
	user, token, err := s.authenticate(ctx, payload)
	if err != nil {
		s.writeMessage(w, 401, "账号、工号或密码错误")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "access_token": token.Value, "userName": user.Username, "empname": user.RealName, "deptid": user.DeptID, "deptName": user.DeptName, "hosrdn": user.HospitalRDN, "hospitalName": user.HospitalName, "hospitalCode": user.HospitalCode, "expires_in": int(time.Until(token.ExpiresAt).Seconds())})
}

// legacyRequestedCampusID 取旧版兼容接口声明的当前院区：X-Campus-ID
// 请求头优先（三期口径），未带请求头时兼容 payload 的 campusId/
// campus_id（parsePayload 已合并查询参数且请求体同名覆盖，故
// body > query 的旧优先级不变）。请求头非空即以它为准，非法也不
// 回退 payload，避免两处声明不一致时悄悄换院区。
func legacyRequestedCampusID(r *http.Request, payload url.Values) string {
	if value := strings.TrimSpace(r.Header.Get(campusctx.Header)); value != "" {
		return value
	}
	return firstValue(payload, "campusId", "campus_id")
}

// legacyMenus 执行旧版兼容菜单，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
// 当前院区声明认 X-Campus-ID 请求头（优先）与 payload campusId/campus_id，
// 校验归属后注入 r 的 context（三期），后续 store 调用随之带当前院区。
func (s *Server) legacyMenus(r *http.Request, w http.ResponseWriter, payload url.Values) {
	ctx := r.Context()
	token := firstValue(payload, "access_token", "token")
	user, ok := s.currentUserFromToken(ctx, token)
	if !ok {
		s.writeMessage(w, 401, "登录状态已过期")
		return
	}
	systemID := firstValue(payload, "systemid", "systemId")
	project, err := s.store.ProjectBySystemID(ctx, systemID)
	if err != nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{"menuDTO": map[string]any{"buttonList": []string{}, "menuList": []any{}}}})
		return
	}
	if !apihelper.UserCanAccessProject(user, project.ID) {
		s.writeMessage(w, http.StatusForbidden, "没有该项目菜单权限")
		return
	}
	requestedCampus := legacyRequestedCampusID(r, payload)
	currentCampusID, campusErr := resolveCurrentCampus(user, requestedCampus)
	if campusErr != nil {
		s.writeCampusError(w, campusErr)
		return
	}
	*r = *r.WithContext(campusctx.WithScope(r.Context(), campusctx.Scope{
		CampusID:         currentCampusID,
		Declared:         requestedCampus != "",
		SummaryRequested: campusctx.SummaryRequested(r),
	}))
	ctx = r.Context()
	if scopeErr := s.checkProjectCampusScope(ctx, project.ID, currentCampusID); scopeErr != nil {
		if errors.Is(scopeErr, errProjectNotCampus) {
			s.writeMessage(w, http.StatusForbidden, scopeErr.Error())
		} else {
			s.writeMessage(w, 500, "查询项目院区绑定失败")
		}
		return
	}
	menus, err := s.store.ProjectMenus(ctx, project.ID)
	if err != nil {
		s.writeMessage(w, 500, "查询项目菜单失败")
		return
	}
	scopedUser := scopedUserForCampus(user, project.ID, currentCampusID, requestedCampus)
	menus = filterMenusByCampus(scopedUser, authorizedProjectMenus(scopedUser, project.ID, menus), currentCampusID)
	buttons := projectPermissionCodes(scopedUser, project.ID, menus)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"projectId": project.ID, "campusId": currentCampusID, "campuses": s.campusesForUser(ctx, user),
		"menuDTO": map[string]any{"buttonList": buttons, "menuList": buildLegacyMenus(menus)},
	}})
}
