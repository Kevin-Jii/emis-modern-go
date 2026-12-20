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
}

// DataScopeGrant 是角色的数据范围授权（与 model.DataScopeGrant 同形，边界转换）。
type DataScopeGrant struct {
	RoleID        int64   `json:"roleId"`
	Scope         string  `json:"scope"`
	DepartmentIDs []int64 `json:"departmentIds"`
}
