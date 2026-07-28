// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：application_center.go
// 功能说明：定义应用中心相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const ApplicationCenterConfigModule = "APPLICATION_CENTER_CONFIG"

const (
	BusinessApplicationMenuNodeDirectory = "DIRECTORY"
	BusinessApplicationMenuNodePage      = "PAGE"
)

// BusinessApplication 定义业务应用使用的数据结构。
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
	OrderNum    int                       `json:"orderNum"`
	Enabled     bool                      `json:"enabled"`
	DefaultPath string                    `json:"defaultPath"`
	Version     int64                     `json:"version"`
	CreatedAt   string                    `json:"createdAt"`
	UpdatedAt   string                    `json:"updatedAt"`
	Menus       []BusinessApplicationMenu `json:"menus"`
}

// BusinessApplicationMenu 定义业务应用菜单使用的数据结构。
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
	OrderNum               int                                       `json:"orderNum"`
	Enabled                bool                                      `json:"enabled"`
	NavigationVisible      bool                                      `json:"navigationVisible"`
	PatientContextRequired bool                                      `json:"patientContextRequired"`
	Version                int64                                     `json:"version"`
	CreatedAt              string                                    `json:"createdAt"`
	UpdatedAt              string                                    `json:"updatedAt"`
}

// BusinessApplicationMenuButtonPermission 定义业务应用菜单权限使用的数据结构。
type BusinessApplicationMenuButtonPermission struct {
	ID        int64  `json:"buttonId"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

// BusinessApplicationMenuReorderItem 定义业务应用菜单使用的数据结构。
type BusinessApplicationMenuReorderItem struct {
	MenuID       int64  `json:"menuId"`
	ParentMenuID *int64 `json:"parentMenuId"`
	OrderNum     int    `json:"orderNum"`
	Version      int64  `json:"version"`
}

type BusinessApplicationMenuReorderInput struct {
	Menus []BusinessApplicationMenuReorderItem `json:"menus"`
}
