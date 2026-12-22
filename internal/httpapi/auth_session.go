// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：auth_session.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"crypto/subtle"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// authenticate 兼容多种用户名字段，校验凭据后创建按配置时长过期的访问令牌，并同时返回用户信息。
func (s *Server) authenticate(ctx context.Context, payload url.Values) (model.User, model.Token, error) {
	username := firstValue(payload, "username", "userName", "empid", "ygid")
	password := firstValue(payload, "password")
	if strings.TrimSpace(username) == "" || password == "" {
		return model.User{}, model.Token{}, errors.New("username and password are required")
	}
	user, err := s.store.Authenticate(ctx, username, password)
	if err != nil {
		return model.User{}, model.Token{}, err
	}
	ttl := time.Duration(s.config.Auth.TokenTTLHours) * time.Hour
	issued, err := s.tokenManager.Issue(user.ID, ttl)
	if err != nil {
		return model.User{}, model.Token{}, err
	}
	if err := s.store.CreateTokenSession(ctx, user.ID, issued.SessionID, issued.ExpiresAt); err != nil {
		return model.User{}, model.Token{}, err
	}
	return user, model.Token{Value: issued.Value, UserID: user.ID, ExpiresAt: issued.ExpiresAt}, nil
}

// currentUser 校验访问令牌并返回当前用户；认证成功后注入三期当前
// 院区上下文（X-Campus-ID 请求头优先，兼容 campusId/campus_id 参数，
// 按用户院区归属校验，无归属不限、未声明取默认/首个归属），原地写入
// r 的 context，供 handler/store 经 campusctx.FromContext 读取。本函数
// 同时作为认证回调传给各域 api，注入一处即覆盖全部调用方。
//
// 签名无 ResponseWriter，声明非法或越界（归属外院区）保持现有返回
// 形态安全拒绝：返回空用户与 false、不注入上下文、不回退默认院区，
// 调用方按未认证处理（现映射 401）。currentUserFromToken 不注入：
// introspection、sso/check 等按令牌校验的入口无当前院区语义。
func (s *Server) currentUser(r *http.Request) (model.User, bool) {
	user, ok := s.currentUserFromToken(r.Context(), apihelper.BearerToken(r))
	if !ok {
		return model.User{}, false
	}
	if _, err := campusctx.Attach(r, user.CampusIDs, user.DefaultCampusID); err != nil {
		return model.User{}, false
	}
	return user, true
}

// currentUserFromToken 执行当前用户令牌，并保持调用方约定的输入、输出和错误边界。
func (s *Server) currentUserFromToken(ctx context.Context, token string) (model.User, bool) {
	if token == "" {
		return model.User{}, false
	}
	if s.identityVerifier == nil {
		return model.User{}, false
	}
	principal, err := s.identityVerifier.Verify(ctx, token)
	if err != nil {
		return model.User{}, false
	}
	return model.UserFromPrincipal(principal), true
}

func (s *Server) revokeAccessToken(ctx context.Context, token string) error {
	if s.store == nil {
		return nil
	}
	return s.store.RevokeToken(ctx, s.tokenSessionID(token))
}

func (s *Server) tokenSessionID(token string) string {
	if s.tokenManager != nil {
		if claims, err := s.tokenManager.Parse(token); err == nil {
			return claims.ID
		}
	}
	return token
}

func (s *Server) apiJWKS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	s.writeJSON(w, http.StatusOK, s.tokenManager.JWKS())
}

func (s *Server) apiTokenIntrospection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	if !s.introspectionCallerAllowed(r) {
		s.writeAPIError(w, http.StatusUnauthorized, "INVALID_SERVICE_CREDENTIALS", "服务认证失败")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	value := strings.TrimSpace(r.Form.Get("token"))
	user, active := s.currentUserFromToken(r.Context(), value)
	if !active {
		s.writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	response := map[string]any{
		"active": true, "token_type": "Bearer", "sub": strconv.FormatInt(user.ID, 10),
		"identity": introspectionIdentity(user),
	}
	if claims, err := s.tokenManager.Parse(value); err == nil {
		response["iss"] = claims.Issuer
		response["aud"] = claims.Audience
		response["jti"] = claims.ID
		if claims.ExpiresAt != nil {
			response["exp"] = claims.ExpiresAt.Unix()
		}
	}
	s.writeJSON(w, http.StatusOK, response)
}

func (s *Server) introspectionCallerAllowed(r *http.Request) bool {
	// mTLS 客户端证书身份（SAN emis-<service>.internal）直接放行，
	// 过渡期与 service token 并行，任一通过即可。
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		for _, name := range r.TLS.PeerCertificates[0].DNSNames {
			if strings.HasPrefix(name, "emis-") && strings.HasSuffix(name, ".internal") {
				return true
			}
		}
	}
	expected := strings.TrimSpace(s.config.Auth.IntrospectionServiceToken)
	if expected == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		return err == nil && net.ParseIP(host).IsLoopback()
	}
	provided := strings.TrimSpace(r.Header.Get("X-EMIS-Service-Token"))
	return len(provided) == len(expected) && subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func introspectionIdentity(user model.User) map[string]any {
	return map[string]any{
		"userId": user.ID, "userName": user.Username, "employeeNo": user.EmployeeNo,
		"empName": user.RealName, "deptId": user.DeptID, "deptName": user.DeptName,
		"campusIds": campusIDsOrEmpty(user.CampusIDs), "defaultCampusId": user.DefaultCampusID,
		"roles": user.Roles, "permissions": user.Permissions,
		"projectRoles": user.ProjectRoles, "projectPermissions": user.ProjectPermissions,
		"projectAdmins": user.ProjectAdmins, "projectMenuGrants": user.ProjectMenuGrants,
		"projectRoleIds": user.ProjectRoleIDs, "projectDataScopes": user.ProjectDataScopes,
		"projectRoleGrants": user.ProjectRoleGrants,
	}
}

// publicUser 执行用户，并保持调用方约定的输入、输出和错误边界。
func publicUser(user model.User) map[string]any {
	return map[string]any{"userId": user.ID, "userName": user.Username, "employeeNo": user.EmployeeNo, "empName": user.RealName, "nickName": user.NickName, "deptId": user.DeptID, "deptName": user.DeptName, "phonenumber": user.Phone, "email": user.Email, "avatar": user.Avatar, "sex": user.Sex, "status": user.Status, "hospitalCode": user.HospitalCode, "hospitalRdn": user.HospitalRDN, "hospitalName": user.HospitalName, "campusIds": campusIDsOrEmpty(user.CampusIDs), "defaultCampusId": user.DefaultCampusID, "projectRoles": user.ProjectRoles, "projectDataScopes": user.ProjectDataScopes}
}

// buildLegacyMenus 构建旧版兼容菜单，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func buildLegacyMenus(menus []model.Menu) []map[string]any {
	byParent := make(map[int64][]model.Menu)
	for _, menu := range menus {
		byParent[menu.ParentID] = append(byParent[menu.ParentID], menu)
	}
	var build func(int64) []map[string]any
	build = func(parent int64) []map[string]any {
		result := make([]map[string]any, 0)
		for _, menu := range byParent[parent] {
			if strings.EqualFold(menu.MenuType, "F") {
				continue
			}
			layout, layoutOK := model.NormalizeMenuLayout(menu.Layout)
			if !layoutOK {
				layout = model.MenuLayoutStandard
			}
			item := map[string]any{"path": menu.Path, "name": menu.Name, "hidden": false, "alwaysShow": menu.MenuType == "M", "componentType": "Layout", "componentPath": menu.Component, "layout": layout, "meta": map[string]any{"title": menu.Name, "icon": menu.Icon, "role": menu.Permission, "affix": "0", "keepAlive": "0", "layout": layout}}
			if menu.Component != "Layout" {
				item["componentType"] = "Import"
			}
			if children := build(menu.ID); len(children) > 0 {
				item["children"] = children
			}
			result = append(result, item)
		}
		return result
	}
	return build(0)
}

// buildRuoYiRoutes 构建路由，并保持调用方约定的输入、输出和错误边界。
func buildRuoYiRoutes(menus []model.Menu) []map[string]any {
	legacy := buildLegacyMenus(menus)
	return legacy
}

// authorizedProjectMenus 执行菜单，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func authorizedProjectMenus(user model.User, projectID int64, menus []model.Menu) []model.Menu {
	return menusAssignableByUser(user, projectID, menus)
}

// projectPermissionCodes 执行权限编码，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func projectPermissionCodes(user model.User, projectID int64, menus []model.Menu) []string {
	administrator := apihelper.IsSuperAdmin(user) || user.ProjectAdmins[projectID]
	grants := user.ProjectMenuGrants[projectID]
	codes := make([]string, 0)
	for _, menu := range menus {
		if strings.EqualFold(menu.MenuType, "M") || strings.TrimSpace(menu.ModuleCode) == "" {
			continue
		}
		mask, selected := grants[menu.ID]
		if administrator {
			selected = true
			mask = authz.StandardPermissionMask
		}
		if !selected {
			continue
		}
		if strings.EqualFold(menu.MenuType, "F") {
			codes = append(codes, authz.BusinessCode(projectID, menu.ModuleCode, menu.CustomAction))
			continue
		}
		codes = append(codes, authz.BusinessCode(projectID, menu.ModuleCode, authz.PermissionMaskCode(mask)))
	}
	return codes
}
