package identity

// Principal 是认证契约的身份主体，不依赖平台 model.User。
// 字段覆盖 introspection 下发与各域实际使用的授权信息。
type Principal struct {
	ID                 int64
	Username           string
	EmployeeNo         string
	RealName           string
	DeptID             int64
	DeptName           string
	CampusIDs          []int64
	DefaultCampusID    int64
	Roles              []string
	Permissions        []string
	ProjectRoles       map[int64][]string
	ProjectPermissions map[int64][]string
	ProjectAdmins      map[int64]bool
	ProjectMenuGrants  map[int64]map[int64]uint64
	ProjectRoleIDs     map[int64][]int64
	ProjectDataScopes  map[int64][]DataScopeGrant
	// ProjectRoleGrants 是逐角色授权明细（二期院区维度），introspection
	// 透传角色院区限定，业务服务据此按当前院区收窄角色生效范围。
	ProjectRoleGrants map[int64][]RoleGrant
}

// DataScopeGrant 是角色的数据范围授权（与 model.DataScopeGrant 同形，边界转换）。
// CampusIDs 为角色院区限定（二期），空集合 = 通用，全部院区生效。
type DataScopeGrant struct {
	RoleID        int64   `json:"roleId"`
	Scope         string  `json:"scope"`
	DepartmentIDs []int64 `json:"departmentIds"`
	CampusIDs     []int64 `json:"campusIds,omitempty"`
}

// RoleGrant 是单个角色的授权明细（与 model.ProjectRoleGrant 同形，边界转换）。
// CampusIDs 为角色院区限定（二期），空集合 = 通用角色。
type RoleGrant struct {
	RoleID      int64            `json:"roleId"`
	Key         string           `json:"roleKey"`
	IsAdmin     bool             `json:"isAdmin,omitempty"`
	CanDelegate bool             `json:"canDelegate,omitempty"`
	CampusIDs   []int64          `json:"campusIds,omitempty"`
	MenuGrants  map[int64]uint64 `json:"menuGrants,omitempty"`
	Permissions []string         `json:"permissions,omitempty"`
}
