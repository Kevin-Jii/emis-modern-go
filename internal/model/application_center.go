package model

const ApplicationCenterConfigModule = "APPLICATION_CENTER_CONFIG"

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
	ID                     int64  `json:"menuId"`
	ProjectID              int64  `json:"projectId"`
	ApplicationID          int64  `json:"applicationId"`
	Key                    string `json:"menuKey"`
	Title                  string `json:"title"`
	Path                   string `json:"path"`
	ComponentKey           string `json:"componentKey"`
	IconKey                string `json:"iconKey"`
	GroupName              string `json:"groupName"`
	PermissionModule       string `json:"permissionModule"`
	OrderNum               int    `json:"orderNum"`
	Enabled                bool   `json:"enabled"`
	NavigationVisible      bool   `json:"navigationVisible"`
	PatientContextRequired bool   `json:"patientContextRequired"`
	Version                int64  `json:"version"`
	CreatedAt              string `json:"createdAt"`
	UpdatedAt              string `json:"updatedAt"`
}
