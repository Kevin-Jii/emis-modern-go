package model

const ApplicationCenterConfigModule = "APPLICATION_CENTER_CONFIG"

const (
	BusinessApplicationMenuNodeDirectory = "DIRECTORY"
	BusinessApplicationMenuNodePage      = "PAGE"
)

// BusinessApplication is a project-owned application-center entry. Executable
// Vue components are resolved by the frontend from the menu ComponentKey.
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

// BusinessApplicationMenu is metadata for one menu inside a business
// application. PermissionModule is optional; an empty value makes the menu
// available to every member of the project.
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

// BusinessApplicationMenuButtonPermission is an append-only custom action
// code. Standard CRUD/import/export actions are represented by PermissionMask.
type BusinessApplicationMenuButtonPermission struct {
	ID        int64  `json:"buttonId"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

// BusinessApplicationMenuReorderItem moves one menu within the application
// tree. Version keeps a drag operation from overwriting a concurrent edit.
type BusinessApplicationMenuReorderItem struct {
	MenuID       int64  `json:"menuId"`
	ParentMenuID *int64 `json:"parentMenuId"`
	OrderNum     int    `json:"orderNum"`
	Version      int64  `json:"version"`
}

type BusinessApplicationMenuReorderInput struct {
	Menus []BusinessApplicationMenuReorderItem `json:"menus"`
}
