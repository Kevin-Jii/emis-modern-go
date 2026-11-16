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

type DepartmentOption struct {
	ID       int64  `json:"deptId"`
	ParentID int64  `json:"parentId"`
	Name     string `json:"deptName"`
	Status   string `json:"status"`
}

type RoleOption struct {
	ID     int64  `json:"roleId"`
	Name   string `json:"roleName"`
	Key    string `json:"roleKey"`
	Status string `json:"status"`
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
