package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
)

// 三级模型一期（docs/campus-model-plan.md 5/6）：当前院区是会话上下文，
// 请求以 ?campusId= 声明，服务端校验用户归属后生效。无归属用户不收窄；
// 未声明时用默认院区（无默认取第一个归属；无归属为 0=不限）。
// 三期起声明升级为 X-Campus-ID 请求头优先、campusId/campus_id 参数兼容，
// 解析与校验统一走 internal/campusctx，本文件保留 httpapi 侧口径与过滤。

var (
	errInvalidCampusID  = campusctx.ErrInvalidCampusID
	errCampusForbidden  = campusctx.ErrCampusForbidden
	errProjectNotCampus = errors.New("项目未绑定当前院区")
)

// resolveCurrentCampus 解析并校验当前院区：requested 为空取默认/首个归属；
// 有归属用户声明归属外院区返回 errCampusForbidden；无归属用户不限。
func resolveCurrentCampus(user model.User, requested string) (int64, error) {
	return campusctx.Resolve(user.CampusIDs, user.DefaultCampusID, requested)
}

// requestedCampusID 取声明的当前院区：X-Campus-ID 请求头优先，
// 兼容 campusId/campus_id 参数（三期）。
func requestedCampusID(r *http.Request) string {
	return campusctx.Requested(r)
}

// attachCampusContext 把当前院区校验后注入 r 的 context（三期），
// 供认证入口在 currentUser 成功后调用，handler/store 后续经
// campusctx.FromContext / authz.CampusFilter 读取；声明非法或越界
// 写 403 并返回 false。未接入的旧入口无上下文、不收窄，保持旧行为。
func (s *Server) attachCampusContext(w http.ResponseWriter, r *http.Request, user model.User) bool {
	return apihelper.AttachCampusContext(w, r, user)
}

// writeCampusError 把当前院区校验错误映射为统一响应。
func (s *Server) writeCampusError(w http.ResponseWriter, err error) {
	if errors.Is(err, errInvalidCampusID) {
		s.writeMessage(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeMessage(w, http.StatusForbidden, err.Error())
}

// filterMenusByCampus 按适用院区过滤菜单：campusID=0 不过滤；菜单适用院区
// 为空 = 全部院区适用；父级目录因下级可见而保留（补齐祖先链）。
func filterMenusByCampus(user model.User, menus []model.Menu, campusID int64) []model.Menu {
	if campusID <= 0 || apihelper.IsSuperAdmin(user) {
		return menus
	}
	byID := make(map[int64]model.Menu, len(menus))
	for _, menu := range menus {
		byID[menu.ID] = menu
	}
	selected := make(map[int64]bool, len(menus))
	for _, menu := range menus {
		if len(menu.CampusIDs) > 0 && !slices.Contains(menu.CampusIDs, campusID) {
			continue
		}
		for current := menu; ; {
			if selected[current.ID] {
				break
			}
			selected[current.ID] = true
			parent, exists := byID[current.ParentID]
			if current.ParentID <= 0 || !exists {
				break
			}
			current = parent
		}
	}
	filtered := make([]model.Menu, 0, len(selected))
	for _, menu := range menus {
		if selected[menu.ID] {
			filtered = append(filtered, menu)
		}
	}
	return filtered
}

// boundCampusScope 计算 bound 项目列表的院区收窄集合：
// 声明了 campusId 只返回该院区；未声明且有归属只返回归属院区；
// 无归属返回 nil 表示不收窄（全部已绑定项目）。同时返回当前院区。
func boundCampusScope(user model.User, requested string) (allowed []int64, current int64, err error) {
	current, err = resolveCurrentCampus(user, requested)
	if err != nil {
		return nil, 0, err
	}
	if strings.TrimSpace(requested) != "" {
		return []int64{current}, current, nil
	}
	if len(user.CampusIDs) > 0 {
		return user.CampusIDs, current, nil
	}
	return nil, current, nil
}

// filterProjectsByCampuses 按院区绑定关系过滤项目；allowed 为空不收窄。
func filterProjectsByCampuses(projects []model.Project, bindings map[int64][]int64, allowed []int64) []model.Project {
	if len(allowed) == 0 {
		return projects
	}
	filtered := make([]model.Project, 0, len(projects))
	for _, project := range projects {
		for _, campusID := range bindings[project.ID] {
			if slices.Contains(allowed, campusID) {
				filtered = append(filtered, project)
				break
			}
		}
	}
	return filtered
}

// projectBoundToCampus 判断项目是否绑定指定启用院区；campusID=0 不限。
func projectBoundToCampus(bindings map[int64][]int64, projectID, campusID int64) bool {
	if campusID <= 0 {
		return true
	}
	return slices.Contains(bindings[projectID], campusID)
}

// campusesForUser 返回用户可见院区列表：有归属只返回其启用院区；
// 无归属返回全部启用院区（供切换器选择）。目录查询失败降级为空列表，
// 不阻断 session/portal。
func (s *Server) campusesForUser(ctx context.Context, user model.User) []model.Campus {
	campuses, err := s.store.ListCampuses(ctx)
	if err != nil {
		return []model.Campus{}
	}
	visible := make([]model.Campus, 0, len(campuses))
	for _, campus := range campuses {
		if !campus.Enabled {
			continue
		}
		if len(user.CampusIDs) > 0 && !slices.Contains(user.CampusIDs, campus.ID) {
			continue
		}
		visible = append(visible, campus)
	}
	return visible
}

// apiCampuses 院区目录：桌面端选择器/配置界面用。默认返回启用院区；
// 平台管理员额外可见停用院区（配置场景）。
func (s *Server) apiCampuses(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	if r.Method != http.MethodGet {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	campuses, err := s.store.ListCampuses(r.Context())
	if err != nil {
		s.writeMessage(w, 500, "查询院区失败")
		return
	}
	if !apihelper.IsSuperAdmin(user) {
		enabled := make([]model.Campus, 0, len(campuses))
		for _, campus := range campuses {
			if campus.Enabled {
				enabled = append(enabled, campus)
			}
		}
		campuses = enabled
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": campuses})
}

// checkProjectCampusScope 校验当前院区下项目绑定该院区（campusID=0 不限）。
func (s *Server) checkProjectCampusScope(ctx context.Context, projectID, campusID int64) error {
	if campusID <= 0 {
		return nil
	}
	bindings, err := s.store.ProjectCampusBindings(ctx)
	if err != nil {
		return err
	}
	if !projectBoundToCampus(bindings, projectID, campusID) {
		return errProjectNotCampus
	}
	return nil
}

// attachUserCampusRows 给用户管理列表/详情行补 campusIds 与 defaultCampusId。
func (s *Server) attachUserCampusRows(ctx context.Context, rows []map[string]any) {
	assignments := s.store.UserCampusAssignments(ctx)
	for _, row := range rows {
		assignment := assignments[int64Value(fmt.Sprint(row["user_id"]))]
		row["campusIds"] = campusIDsOrEmpty(assignment.CampusIDs)
		row["defaultCampusId"] = assignment.DefaultCampusID
	}
}

// ---- 二期：角色/部门院区维度 ----

// campusNarrowingApplies 判断本次请求是否按当前院区收窄角色生效范围：
// 有当前院区且（用户有院区归属或请求显式声明了 campusId）才收窄；
// 无当前院区、无归属且未声明时不收窄，兼容存量与平台管理员全量视角。
func campusNarrowingApplies(user model.User, campusID int64, requested string) bool {
	return campusID > 0 && (len(user.CampusIDs) > 0 || strings.TrimSpace(requested) != "")
}

// roleAppliesToCampus 与 authz.RoleAppliesToCampus 同口径：空集合 = 通用。
func roleAppliesToCampus(campusIDs []int64, campusID int64) bool {
	return campusID <= 0 || len(campusIDs) == 0 || slices.Contains(campusIDs, campusID)
}

// scopedUserForCampus 返回按当前院区收窄角色生效范围的用户副本（二期）：
// 当前院区下只生效本院区+通用角色，菜单授权、角色列表、管理员标记、
// 数据范围与权限码随之重算。平台级（projectID=0）与目标项目一并收窄。
// 无逐角色明细（旧 Principal）时原样返回，兼容降级不收窄。
func scopedUserForCampus(user model.User, projectID, campusID int64, requested string) model.User {
	// 超级管理员全量旁路：不按院区收窄角色/菜单/权限。
	if apihelper.IsSuperAdmin(user) {
		return user
	}
	if !campusNarrowingApplies(user, campusID, requested) || len(user.ProjectRoleGrants) == 0 {
		return user
	}
	scoped := user
	scoped.ProjectRoles = cloneInt64StringSliceMap(user.ProjectRoles)
	scoped.ProjectPermissions = cloneInt64StringSliceMap(user.ProjectPermissions)
	scoped.ProjectAdmins = make(map[int64]bool, len(user.ProjectAdmins))
	for id, admin := range user.ProjectAdmins {
		scoped.ProjectAdmins[id] = admin
	}
	scoped.ProjectMenuGrants = make(map[int64]map[int64]uint64, len(user.ProjectMenuGrants))
	for id, grants := range user.ProjectMenuGrants {
		copied := make(map[int64]uint64, len(grants))
		for menuID, mask := range grants {
			copied[menuID] = mask
		}
		scoped.ProjectMenuGrants[id] = copied
	}
	scoped.ProjectRoleIDs = make(map[int64][]int64, len(user.ProjectRoleIDs))
	for id, roleIDs := range user.ProjectRoleIDs {
		scoped.ProjectRoleIDs[id] = append([]int64(nil), roleIDs...)
	}
	scoped.ProjectDataScopes = make(map[int64][]model.DataScopeGrant, len(user.ProjectDataScopes))
	for id, grants := range user.ProjectDataScopes {
		scoped.ProjectDataScopes[id] = append([]model.DataScopeGrant(nil), grants...)
	}
	for _, scopeProjectID := range []int64{0, projectID} {
		grants, exists := user.ProjectRoleGrants[scopeProjectID]
		if !exists {
			continue
		}
		applicable := make([]model.ProjectRoleGrant, 0, len(grants))
		for _, grant := range grants {
			if roleAppliesToCampus(grant.CampusIDs, campusID) {
				applicable = append(applicable, grant)
			}
		}
		rebuildScopedProjectGrants(&scoped, scopeProjectID, applicable)
	}
	return scoped
}

// rebuildScopedProjectGrants 用当前院区生效的角色明细重算某项目的合并
// 授权字段（角色/菜单授权/管理员/数据范围/非业务权限码）。业务权限码
// 由调用方按过滤后菜单经 projectPermissionCodes 重算，不在此保留旧值。
func rebuildScopedProjectGrants(user *model.User, projectID int64, applicable []model.ProjectRoleGrant) {
	roles := make([]string, 0, len(applicable))
	roleIDs := make([]int64, 0, len(applicable))
	menuGrants := make(map[int64]uint64)
	permissions := make([]string, 0)
	administrator := false
	for _, grant := range applicable {
		if !slices.Contains(roles, grant.Key) {
			roles = append(roles, grant.Key)
		}
		roleIDs = append(roleIDs, grant.RoleID)
		for menuID, mask := range grant.MenuGrants {
			menuGrants[menuID] |= mask
		}
		if grant.IsAdmin {
			administrator = true
		}
		if grant.CanDelegate && !slices.Contains(permissions, "project:roles:*") {
			permissions = append(permissions, "project:roles:*")
		}
		for _, permission := range grant.Permissions {
			if projectID == 0 && !slices.Contains(permissions, permission) {
				permissions = append(permissions, permission)
			}
		}
	}
	if administrator {
		if projectID == 0 {
			permissions = []string{"*:*:*"}
		} else if !slices.Contains(permissions, "project:*:*") {
			permissions = append(permissions, "project:*:*")
		}
	}
	user.ProjectRoles[projectID] = roles
	user.ProjectRoleIDs[projectID] = roleIDs
	user.ProjectMenuGrants[projectID] = menuGrants
	user.ProjectPermissions[projectID] = permissions
	user.ProjectAdmins[projectID] = administrator
	if projectID == 0 {
		user.Roles = roles
		user.Permissions = permissions
	}
	// 数据范围只保留生效角色的授权；管理员 ALL 合成授权（RoleID=0）
	// 仅在当前院区仍有生效管理员角色时保留。
	applicableRoleIDs := make(map[int64]bool, len(applicable))
	for _, grant := range applicable {
		applicableRoleIDs[grant.RoleID] = true
	}
	scopes := make([]model.DataScopeGrant, 0, len(user.ProjectDataScopes[projectID]))
	for _, scope := range user.ProjectDataScopes[projectID] {
		if scope.RoleID == 0 {
			if administrator {
				scopes = append(scopes, scope)
			}
			continue
		}
		if applicableRoleIDs[scope.RoleID] {
			scopes = append(scopes, scope)
		}
	}
	user.ProjectDataScopes[projectID] = scopes
}

func cloneInt64StringSliceMap(source map[int64][]string) map[int64][]string {
	cloned := make(map[int64][]string, len(source))
	for id, values := range source {
		cloned[id] = append([]string(nil), values...)
	}
	return cloned
}

// attachRoleCampusRows 给角色管理列表/详情行补 campusIds（空数组 = 通用）。
func (s *Server) attachRoleCampusRows(ctx context.Context, rows []map[string]any) {
	assignments := s.store.RoleCampusAssignments(ctx)
	for _, row := range rows {
		row["campusIds"] = campusIDsOrEmpty(assignments[int64Value(fmt.Sprint(row["role_id"]))])
	}
}

// attachDepartmentCampusRows 给部门管理列表/详情行补 campusIds
// （空数组 = 通用），并返回部门院区限定映射供数据范围院区校验复用。
func (s *Server) attachDepartmentCampusRows(ctx context.Context, rows []map[string]any) map[int64][]int64 {
	assignments := s.store.DepartmentCampusAssignments(ctx)
	for _, row := range rows {
		row["campusIds"] = campusIDsOrEmpty(assignments[int64Value(fmt.Sprint(row["dept_id"]))])
	}
	return assignments
}

// explicitCampusScope 解析管理端显式声明的当前院区：未声明不收窄
// （管理视角需看全部院区并分组），声明则校验归属后按该院区收窄
// 部门/用户行的数据范围（CanAccessRowInCampus）。
func explicitCampusScope(user model.User, r *http.Request) (campusID int64, narrowing bool, err error) {
	requested := requestedCampusID(r)
	if requested == "" {
		return 0, false, nil
	}
	campusID, err = resolveCurrentCampus(user, requested)
	if err != nil {
		return 0, false, err
	}
	return campusID, true, nil
}

// platformScopedAdminResource 是三期平台隔离的管理资源：数据字典、
// 配置管理、文件管理、药品管理按当前项目+当前院区单独数据（迁移 090）。
// 知识库/手术·疾病字典走项目路由，在 knowledgeBaseReadContext 注入。
func platformScopedAdminResource(resource string) bool {
	switch resource {
	case "dictionaries", "dictionary-items", "configs", "files", "medications":
		return true
	}
	return false
}
