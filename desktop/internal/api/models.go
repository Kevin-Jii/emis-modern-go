package api

// LoginData 是登录成功响应；Token 仅应交给安全凭据存储，不得写入日志或 URL。
type LoginData struct {
	AccessToken string `json:"accessToken"`
	TokenType   string `json:"tokenType"`
	ExpiresIn   int    `json:"expiresIn"`
	User        User   `json:"user"`
}

// User 是桌面身份区需要的公开用户字段。
type User struct {
	ID           int64    `json:"userId"`
	Username     string   `json:"userName"`
	EmployeeNo   string   `json:"employeeNo"`
	RealName     string   `json:"empName"`
	NickName     string   `json:"nickName"`
	DepartmentID int64    `json:"deptId"`
	Department   string   `json:"deptName"`
	Phone        string   `json:"phonenumber"`
	Email        string   `json:"email"`
	Avatar       string   `json:"avatar"`
	Status       string   `json:"status"`
	HospitalCode string   `json:"hospitalCode"`
	HospitalName string   `json:"hospitalName"`
	Roles        []string `json:"roles,omitempty"`
	Permissions  []string `json:"permissions,omitempty"`
}

// PortalMenuGroup 是服务端按当前用户权限过滤后的平台管理菜单分组。
type PortalMenuGroup struct {
	Key   string       `json:"groupKey"`
	Name  string       `json:"groupName"`
	Items []PortalMenu `json:"items"`
}

type PortalMenu struct {
	ID         int64  `json:"menuId"`
	GroupKey   string `json:"groupKey"`
	GroupName  string `json:"groupName"`
	Name       string `json:"menuName"`
	Path       string `json:"path"`
	Permission string `json:"perms"`
	Icon       string `json:"icon"`
	OrderNum   int    `json:"orderNum"`
}

type Notification struct {
	ID         int64  `json:"notificationId"`
	Category   string `json:"category"`
	Severity   string `json:"severity"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	TargetURL  string `json:"targetUrl"`
	OccurredAt string `json:"occurredAt"`
	Read       bool   `json:"read"`
}

type NotificationSummary struct {
	UnreadTotal    int            `json:"unreadTotal"`
	CriticalUnread int            `json:"criticalUnread"`
	CategoryCounts map[string]int `json:"categoryCounts"`
}

type NotificationPage struct {
	Rows           []Notification `json:"rows"`
	Total          int            `json:"total"`
	PageNum        int            `json:"pageNum"`
	PageSize       int            `json:"pageSize"`
	UnreadTotal    int            `json:"unreadTotal"`
	CriticalUnread int            `json:"criticalUnread"`
}

type AdminPermissions struct {
	Read   bool `json:"read"`
	Create bool `json:"create"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
}

type AdminResource struct {
	Key         string           `json:"key"`
	Label       string           `json:"label"`
	ReadOnly    bool             `json:"readOnly"`
	Permissions AdminPermissions `json:"permissions"`
}

type AdminRows struct {
	Rows  []map[string]any
	Total int
}

// UserAdminOptions 是服务端按当前操作者项目权限过滤后的用户表单选项。
type UserAdminOptions struct {
	Departments []DepartmentOption `json:"departments"`
	Roles       []RoleOption       `json:"roles"`
	Permissions AdminPermissions   `json:"permissions"`
}

// DepartmentAdminOptions 是部门树展示选项与当前项目写权限。
type DepartmentAdminOptions struct {
	Departments []DepartmentOption `json:"departments"`
	Permissions AdminPermissions   `json:"permissions"`
}

type DepartmentOption struct {
	ID        int64  `json:"deptId"`
	ProjectID int64  `json:"projectId"`
	ParentID  int64  `json:"parentId"`
	Name      string `json:"deptName"`
	Order     int    `json:"orderNum"`
	Status    string `json:"status"`
}

type RoleOption struct {
	ID     int64  `json:"roleId"`
	Name   string `json:"roleName"`
	Key    string `json:"roleKey"`
	Status string `json:"status"`
}

// ProjectMenuAdminOptions 是项目菜单管理页所需的完整菜单和服务端能力。
type ProjectMenuAdminOptions struct {
	Menus                  []ProjectMenu              `json:"menus"`
	Permissions            AdminPermissions           `json:"permissions"`
	StandardPermissionBits []ProjectMenuPermissionBit `json:"standardPermissionBits"`
	StandardPermissionMask uint64                     `json:"standardPermissionMask"`
}

type ProjectMenu struct {
	ID           int64  `json:"menuId"`
	ProjectID    int64  `json:"projectId"`
	ParentID     int64  `json:"parentId"`
	Name         string `json:"menuName"`
	Path         string `json:"path"`
	Component    string `json:"component"`
	MenuType     string `json:"menuType"`
	ModuleCode   string `json:"moduleCode"`
	CustomAction string `json:"customAction"`
	Permission   string `json:"perms"`
	Icon         string `json:"icon"`
	Order        int    `json:"orderNum"`
	Visible      string `json:"visible"`
	Status       string `json:"status"`
}

type ProjectMenuPermissionBit struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Mask  uint64 `json:"mask"`
}

// RoleAdminOptions 是服务端按委托链过滤后的角色策略选项。
type RoleAdminOptions struct {
	ManageableRoles   []RolePolicyRole       `json:"manageableRoles"`
	ParentRoles       []RolePolicyRole       `json:"parentRoles"`
	MenuTree          []RoleMenuOption       `json:"menuTree"`
	Departments       []RoleDepartmentOption `json:"departments"`
	AllowedDataScopes []string               `json:"allowedDataScopes"`
	Permissions       AdminPermissions       `json:"permissions"`
}

type RolePolicyRole struct {
	ID           int64  `json:"roleId"`
	ProjectID    int64  `json:"projectId"`
	ParentRoleID int64  `json:"parentRoleId"`
	Name         string `json:"roleName"`
	Key          string `json:"roleKey"`
	IsAdmin      bool   `json:"isAdmin"`
	RoleLevel    int    `json:"roleLevel"`
	CanDelegate  bool   `json:"canDelegate"`
	DataScope    string `json:"dataScope"`
	ValidFrom    string `json:"validFrom"`
	ValidUntil   string `json:"validUntil"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
}

type RoleMenu struct {
	ID       int64  `json:"menuId"`
	ParentID int64  `json:"parentId"`
	Name     string `json:"menuName"`
	MenuType string `json:"menuType"`
	Order    int    `json:"orderNum"`
}

type RoleMenuOption struct {
	Menu          RoleMenu         `json:"menu"`
	Grantable     bool             `json:"grantable"`
	AvailableMask uint64           `json:"availableMask"`
	Children      []RoleMenuOption `json:"children"`
}

type RoleDepartmentOption struct {
	Department DepartmentOption       `json:"department"`
	Available  bool                   `json:"available"`
	Children   []RoleDepartmentOption `json:"children"`
}

type RoleMenuGrant struct {
	MenuID         int64  `json:"menuId"`
	PermissionMask uint64 `json:"permissionMask"`
}

type RolePolicyDetail struct {
	Role          RolePolicyRole  `json:"role"`
	MenuGrants    []RoleMenuGrant `json:"menuGrants"`
	DepartmentIDs []int64         `json:"departmentIds"`
}

type BusinessApplicationAdminOptions struct {
	Applications []BusinessApplication `json:"applications"`
	Permissions  AdminPermissions      `json:"permissions"`
}

type BusinessApplication struct {
	ID          int64                     `json:"applicationId"`
	ProjectID   int64                     `json:"projectId"`
	Key         string                    `json:"applicationKey"`
	Name        string                    `json:"name"`
	ShortName   string                    `json:"shortName"`
	Description string                    `json:"description"`
	IconKey     string                    `json:"iconKey"`
	Color       string                    `json:"color"`
	SoftColor   string                    `json:"softColor"`
	Order       int                       `json:"orderNum"`
	Enabled     bool                      `json:"enabled"`
	DefaultPath string                    `json:"defaultPath"`
	Version     int64                     `json:"version"`
	Menus       []BusinessApplicationMenu `json:"menus"`
}

type BusinessApplicationMenu struct {
	ID                     int64                                     `json:"menuId"`
	ProjectID              int64                                     `json:"projectId"`
	ApplicationID          int64                                     `json:"applicationId"`
	ParentMenuID           *int64                                    `json:"parentMenuId"`
	NodeType               string                                    `json:"nodeType"`
	Key                    string                                    `json:"menuKey"`
	Title                  string                                    `json:"title"`
	Path                   string                                    `json:"path"`
	ComponentKey           string                                    `json:"componentKey"`
	IconKey                string                                    `json:"iconKey"`
	GroupName              string                                    `json:"groupName"`
	PermissionModule       string                                    `json:"permissionModule"`
	PermissionMask         uint64                                    `json:"permissionMask"`
	ButtonPermissions      []BusinessApplicationMenuButtonPermission `json:"buttonPermissions"`
	Order                  int                                       `json:"orderNum"`
	Enabled                bool                                      `json:"enabled"`
	NavigationVisible      bool                                      `json:"navigationVisible"`
	PatientContextRequired bool                                      `json:"patientContextRequired"`
	Version                int64                                     `json:"version"`
}

type BusinessApplicationMenuButtonPermission struct {
	ID   int64  `json:"buttonId"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type BusinessApplicationMenuReorderItem struct {
	MenuID       int64  `json:"menuId"`
	ParentMenuID *int64 `json:"parentMenuId"`
	Order        int    `json:"orderNum"`
	Version      int64  `json:"version"`
}

type BusinessApplicationMenuReorderInput struct {
	Menus []BusinessApplicationMenuReorderItem `json:"menus"`
}

type BusinessApplicationCatalogItem struct {
	SourceProjectID       int64               `json:"sourceProjectId"`
	SourceProjectCode     string              `json:"sourceProjectCode"`
	SourceProjectName     string              `json:"sourceProjectName"`
	SourceCampusID        int64               `json:"sourceCampusId"`
	SourceCampusCode      string              `json:"sourceCampusCode"`
	SourceCampusName      string              `json:"sourceCampusName"`
	Application           BusinessApplication `json:"application"`
	MenuCount             int                 `json:"menuCount"`
	ButtonPermissionCount int                 `json:"buttonPermissionCount"`
	AlreadyAdded          bool                `json:"alreadyAdded"`
}

type BusinessApplicationCopyInput struct {
	SourceProjectID     int64               `json:"sourceProjectId"`
	SourceApplicationID int64               `json:"sourceApplicationId"`
	SourceVersion       int64               `json:"sourceVersion"`
	CopyMenus           bool                `json:"copyMenus"`
	Application         BusinessApplication `json:"application"`
}

// Project 是服务端授权后的工作台项目入口。
type Project struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BaseURL     string `json:"baseUrl"`
	Enabled     bool   `json:"enabled"`
	SystemID    string `json:"systemId"`
}
