package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const accessTokenKey = "access-token"

type platformAPI interface {
	Login(context.Context, string, string) (api.LoginData, error)
	Me(context.Context, string) (api.User, error)
	Projects(context.Context, string) ([]api.Project, error)
	CreateProject(context.Context, string, api.Project) (api.Project, error)
	UpdateProject(context.Context, string, api.Project) error
	DeleteProject(context.Context, string, int64) error
	PortalMenus(context.Context, string) ([]api.PortalMenuGroup, error)
	AdminResources(context.Context, string) ([]api.AdminResource, error)
	AdminRows(context.Context, string, string, int64) (api.AdminRows, error)
	UserAdminOptions(context.Context, string, int64) (api.UserAdminOptions, error)
	DepartmentAdminOptions(context.Context, string, int64) (api.DepartmentAdminOptions, error)
	RoleAdminOptions(context.Context, string, int64) (api.RoleAdminOptions, error)
	RolePolicy(context.Context, string, int64, int64) (api.RolePolicyDetail, error)
	ProjectMenuAdminOptions(context.Context, string, int64) (api.ProjectMenuAdminOptions, error)
	CreateProjectMenu(context.Context, string, int64, api.ProjectMenu) (api.ProjectMenu, error)
	UpdateProjectMenu(context.Context, string, int64, api.ProjectMenu) error
	DeleteProjectMenu(context.Context, string, int64, int64) error
	BusinessApplicationAdminOptions(context.Context, string, int64) (api.BusinessApplicationAdminOptions, error)
	CreateBusinessApplication(context.Context, string, int64, api.BusinessApplication) (api.BusinessApplication, error)
	UpdateBusinessApplication(context.Context, string, int64, api.BusinessApplication) (api.BusinessApplication, error)
	DeleteBusinessApplication(context.Context, string, int64, int64) error
	BusinessApplicationCatalog(context.Context, string, int64, string) ([]api.BusinessApplicationCatalogItem, error)
	CopyBusinessApplication(context.Context, string, int64, api.BusinessApplicationCopyInput) (api.BusinessApplication, error)
	ListBusinessApplicationMenus(context.Context, string, int64, int64) ([]api.BusinessApplicationMenu, error)
	CreateBusinessApplicationMenu(context.Context, string, int64, int64, api.BusinessApplicationMenu) (api.BusinessApplicationMenu, error)
	UpdateBusinessApplicationMenu(context.Context, string, int64, int64, api.BusinessApplicationMenu) (api.BusinessApplicationMenu, error)
	DeleteBusinessApplicationMenu(context.Context, string, int64, int64, int64) error
	ReorderBusinessApplicationMenus(context.Context, string, int64, int64, api.BusinessApplicationMenuReorderInput) error
	CreateAdminRow(context.Context, string, string, map[string]string) error
	UpdateAdminRow(context.Context, string, string, int64, map[string]string) error
	DeleteAdminRow(context.Context, string, string, int64, int64) error
	ListKnowledgeDictionary(context.Context, string, string, int64, api.KnowledgeDictionaryQuery) (api.KnowledgeDictionaryPage, error)
	CreateKnowledgeDictionaryEntry(context.Context, string, string, int64, api.KnowledgeDictionaryMutation) (api.KnowledgeDictionaryEntry, error)
	UpdateKnowledgeDictionaryEntry(context.Context, string, string, int64, int64, api.KnowledgeDictionaryMutation) (api.KnowledgeDictionaryEntry, error)
	DeleteKnowledgeDictionaryEntry(context.Context, string, string, int64, int64) error
	ImportKnowledgeDictionary(context.Context, string, string, int64, string, []byte) (api.KnowledgeDictionaryImportResult, error)
	ExportKnowledgeDictionary(context.Context, string, string, int64) (string, []byte, error)
	KnowledgeBaseWorkspace(context.Context, string, int64, int64) (api.KnowledgeBaseWorkspace, error)
	ListKnowledgeBaseLibraries(context.Context, string, int64) (api.KnowledgeBaseWorkspace, error)
	CreateKnowledgeBase(context.Context, string, int64, api.KnowledgeBase) (api.KnowledgeBase, error)
	UpdateKnowledgeBase(context.Context, string, int64, api.KnowledgeBase) (api.KnowledgeBase, error)
	DeleteKnowledgeBase(context.Context, string, int64, int64) error
	ListKnowledgeBaseNodes(context.Context, string, int64, int64) (api.KnowledgeBaseNodes, error)
	CreateKnowledgeBaseNode(context.Context, string, int64, int64, api.KnowledgeBaseNodeMutation) (api.KnowledgeBaseNode, error)
	UpdateKnowledgeBaseNode(context.Context, string, int64, int64, int64, api.KnowledgeBaseNodeMutation) (api.KnowledgeBaseNode, error)
	DeleteKnowledgeBaseNode(context.Context, string, int64, int64, int64) error
	KnowledgeBaseDepartmentGrants(context.Context, string, int64, int64) (api.KnowledgeBaseDepartmentGrants, error)
	SetKnowledgeBaseDepartmentGrants(context.Context, string, int64, int64, []int64) (api.KnowledgeBaseDepartmentGrants, error)
	ImportKnowledgeBase(context.Context, string, int64, int64, int64, string, []byte) (api.KnowledgeBaseImportResult, error)
	ExportKnowledgeBase(context.Context, string, int64, int64) (string, []byte, error)
	ExportKnowledgeBaseNodeOptions(context.Context, string, int64, int64, int64) (string, []byte, error)
	ListPlatformFiles(context.Context, string, int64, api.PlatformFileQuery) (api.PlatformFilePage, error)
	CreatePlatformFileIntent(context.Context, string, int64, api.PlatformFileIntentInput) (api.PlatformFileIntent, error)
	UploadPlatformFileContent(context.Context, string, string, int64, int64, io.Reader, int64) (api.PlatformFile, error)
	CompletePlatformFile(context.Context, string, string, int64, int64, string) (api.PlatformFile, error)
	DownloadPlatformFile(context.Context, string, int64, int64) (string, []byte, error)
	QuarantinePlatformFile(context.Context, string, int64, int64, int64) (api.PlatformFile, error)
	Notifications(context.Context, string, bool, string) (api.NotificationPage, error)
	SubscribeNotifications(context.Context, string, func(api.NotificationSummary)) error
	MarkNotificationRead(context.Context, string, int64) error
	MarkAllNotificationsRead(context.Context, string) error
	UpdateProfile(context.Context, string, string, string, string) (api.User, error)
	ChangePassword(context.Context, string, string, string) error
	ResolveURL(string) (string, error)
	Logout(context.Context, string) error
}

type secretStore interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
	Delete(string) error
}

type preferences interface {
	RememberedUsername() string
	SetRememberedUsername(string) error
	ThemeMode() string
	SetThemeMode(string) error
}

type externalOpener interface {
	OpenExternal(string) error
}

type screen uint8

const (
	screenRestoring screen = iota
	screenLogin
	screenWorkbench
	screenPlatformAdmin
)

type app struct {
	api     platformAPI
	secrets secretStore
	prefs   preferences
	opener  externalOpener
	update  func(func())
	async   func(func())
	now     func() time.Time
	watch   func(func())

	screen       screen
	themeMode    string
	pending      bool
	username     string
	password     string
	showPassword bool
	remember     bool
	slider       ui.Point
	verified     bool
	errorMessage string

	token                               string
	user                                api.User
	projects                            []api.Project
	menuGroups                          []api.PortalMenuGroup
	projectPage                         int
	activeMenu                          api.PortalMenu
	adminResources                      map[string]api.AdminResource
	adminRows                           []map[string]any
	adminTotal                          int
	adminSearch                         string
	adminLoading                        bool
	adminLoadID                         uint64
	adminError                          string
	adminFormOpen                       bool
	adminEditingID                      int64
	adminPage                           int
	adminPageSize                       int
	deleteConfirmOpen                   bool
	deleteVersion                       int64
	deleteResource                      string
	deleteID                            int64
	deleteLabel                         string
	configName                          string
	configKey                           string
	configValue                         string
	configType                          string
	configRemark                        string
	projectFormOpen                     bool
	projectEditingID                    int64
	projectName                         string
	projectDescription                  string
	projectBaseURL                      string
	projectEnabled                      bool
	applicationCenterOpen               bool
	applicationProjectID                int64
	applicationOptions                  api.BusinessApplicationAdminOptions
	applicationGeneration               uint64
	applicationLoading                  bool
	applicationError                    string
	applicationFormOpen                 bool
	applicationEditingID                int64
	applicationKey                      string
	applicationName                     string
	applicationShortName                string
	applicationDescription              string
	applicationIcon                     string
	applicationColor                    string
	applicationSoftColor                string
	applicationOrder                    string
	applicationEnabled                  bool
	applicationDefaultPath              string
	applicationVersion                  int64
	applicationDeleteOpen               bool
	applicationDeleteID                 int64
	applicationDeleteLabel              string
	applicationCatalogOpen              bool
	applicationCatalogQuery             string
	applicationCatalog                  []api.BusinessApplicationCatalogItem
	applicationCatalogLoading           bool
	applicationCatalogError             string
	applicationCatalogSelected          int
	applicationCopyMenus                bool
	applicationMenuOpen                 bool
	applicationMenuAppID                int64
	applicationMenuAppName              string
	applicationMenuFormOpen             bool
	applicationMenuDeleteOpen           bool
	applicationMenuDeleteID             int64
	applicationMenuDeleteLabel          string
	applicationMenuEditingID            int64
	applicationMenuVersion              int64
	applicationMenuNodeType             string
	applicationMenuParent               string
	applicationMenuKey                  string
	applicationMenuTitle                string
	applicationMenuPath                 string
	applicationMenuComponent            string
	applicationMenuIcon                 string
	applicationMenuGroup                string
	applicationMenuModule               string
	applicationMenuOrder                string
	applicationMenuEnabled              bool
	applicationMenuVisible              bool
	applicationMenuPatientContext       bool
	applicationMenuPermissionChecks     []bool
	applicationMenuButtons              []api.BusinessApplicationMenuButtonPermission
	applicationMenuButtonCode           string
	applicationMenuButtonName           string
	campusFormOpen                      bool
	campusName                          string
	campusDescription                   string
	campusEnabled                       bool
	campusProjectIDs                    map[int64]bool
	campusProjectChecks                 []bool
	dictionaryResource                  string
	dictionarySelectedType              string
	dictionaryFormOpen                  bool
	dictionaryName                      string
	dictionaryType                      string
	dictionaryStatus                    string
	dictionaryRemark                    string
	dictionarySort                      string
	dictionaryLabel                     string
	dictionaryValue                     string
	userProjectID                       int64
	userProjectSelection                string
	userOptions                         api.UserAdminOptions
	userFormOpen                        bool
	userEmployeeNo                      string
	userRealName                        string
	userDepartment                      string
	userRoleChecks                      []bool
	userPhone                           string
	userEmail                           string
	userStatus                          string
	userPassword                        string
	medicationProjectID                 int64
	medicationProjectSelection          string
	medicationFormOpen                  bool
	medicationCode                      string
	medicationName                      string
	medicationGenericName               string
	medicationPinyin                    string
	medicationSpecification             string
	medicationDosageForm                string
	medicationUnit                      string
	medicationManufacturer              string
	medicationApprovalNumber            string
	medicationCategory                  string
	medicationStatus                    string
	medicationRemark                    string
	knowledgeDictionaryProjectID        int64
	knowledgeDictionaryProjectSelection string
	knowledgeDictionaryEntries          []api.KnowledgeDictionaryEntry
	knowledgeDictionaryTotal            int64
	knowledgeDictionaryActive           int64
	knowledgeDictionaryInactive         int64
	knowledgeDictionaryPage             int
	knowledgeDictionaryPageSize         int
	knowledgeDictionaryTotalPages       int
	knowledgeDictionaryKeyword          string
	knowledgeDictionaryStatus           string
	knowledgeDictionaryStatusLabel      string
	knowledgeDictionaryPageSizeLabel    string
	knowledgeDictionaryPermissions      api.AdminPermissions
	knowledgeDictionaryFormOpen         bool
	knowledgeDictionaryCode             string
	knowledgeDictionaryName             string
	knowledgeDictionaryPinyin           string
	knowledgeDictionaryWubi             string
	knowledgeDictionaryComment          string
	knowledgeDictionaryOrder            string
	knowledgeDictionaryStatusForm       string
	knowledgeDictionaryVersion          int64
	knowledgeBaseProjectID              int64
	knowledgeBaseProjectSelection       string
	knowledgeBaseWorkspace              api.KnowledgeBaseWorkspace
	knowledgeBaseNodes                  []api.KnowledgeBaseNode
	knowledgeBasePermissions            api.AdminPermissions
	knowledgeBaseLibraryID              int64
	knowledgeBaseLibrarySelection       string
	knowledgeBaseCollapsed              map[int64]bool
	knowledgeBaseNodeID                 int64
	knowledgeBaseDepartmentID           int64
	knowledgeBaseDepartmentSelection    string
	knowledgeBaseGrantedIDs             []int64
	knowledgeBaseGrantChecks            map[int64]bool
	knowledgeBaseView                   string
	knowledgeBaseFormOpen               bool
	knowledgeBaseLibraryFormOpen        bool
	knowledgeBaseOptionsOpen            bool
	knowledgeBaseFormKind               string
	knowledgeBaseCode                   string
	knowledgeBaseName                   string
	knowledgeBaseDescription            string
	knowledgeBaseIdentifier             string
	knowledgeBaseBusinessDomain         string
	knowledgeBaseDictionaryType         string
	knowledgeBaseValueTypeLabel         string
	knowledgeBaseParentLabel            string
	knowledgeBaseMaxLength              string
	knowledgeBaseOrder                  string
	knowledgeBaseStatusForm             string
	knowledgeBaseVersion                int64
	knowledgeBaseOptions                []api.KnowledgeBaseNodeOption
	knowledgeBaseOptionsTruncated       bool
	platformFileProjectID               int64
	platformFileProjectSelection        string
	platformFiles                       []api.PlatformFile
	platformFileTotal                   int64
	platformFilePage                    int
	platformFilePageSize                int
	platformFileTotalPages              int
	platformFileKeyword                 string
	platformFileStatus                  string
	platformFileStatusLabel             string
	platformFilePurpose                 string
	platformFilePageSizeLabel           string
	platformFileFormOpen                bool
	platformFileUploadPath              string
	platformFileUploadName              string
	platformFileUploadPurpose           string
	platformFileUploadBusinessType      string
	platformFileUploadBusinessID        string
	files                               fileDialog
	departmentProjectID                 int64
	departmentProjectSelection          string
	departmentOptions                   api.DepartmentAdminOptions
	departmentFormOpen                  bool
	departmentName                      string
	departmentParent                    string
	departmentOrder                     string
	departmentStatus                    string
	roleProjectID                       int64
	roleProjectSelection                string
	roleOptions                         api.RoleAdminOptions
	roleFormOpen                        bool
	roleName                            string
	roleKey                             string
	roleParent                          string
	roleCanDelegate                     bool
	roleDataScope                       string
	roleValidFrom                       string
	roleValidUntil                      string
	roleStatus                          string
	roleRemark                          string
	roleMenuSelected                    []bool
	roleMenuChecks                      [][]bool
	roleDepartmentChecks                []bool
	menuProjectID                       int64
	menuProjectSelection                string
	menuOptions                         api.ProjectMenuAdminOptions
	menuFormOpen                        bool
	menuEditingID                       int64
	menuName                            string
	menuParent                          string
	menuType                            string
	menuModule                          string
	menuAction                          string
	menuPath                            string
	menuComponent                       string
	menuIcon                            string
	menuOrder                           string
	menuVisible                         string
	menuStatus                          string
	menuDeleteOpen                      bool
	menuDeleteID                        int64
	menuDeleteLabel                     string
	menuLoading                         bool
	menuError                           string
	menuGeneration                      uint64
	menuCollapsed                       map[int64]bool

	accountMenuOpen bool
	profileOpen     bool
	passwordOpen    bool
	profileName     string
	profilePhone    string
	profileEmail    string
	currentPassword string
	newPassword     string
	confirmPassword string
	accountMessage  string

	notificationOpen     bool
	notificationUnread   bool
	notificationCategory string
	notificationLoading  bool
	notificationPage     api.NotificationPage
	notificationError    string
	notificationStatus   string
	notificationCancel   context.CancelFunc
	notificationRetry    time.Duration
}

func newApp(client platformAPI, secrets secretStore, prefs preferences) *app {
	a := &app{api: client, secrets: secrets, prefs: prefs, opener: mygoShellOpener{}, files: mygoFileDialog{}, screen: screenRestoring}
	a.update = func(fn func()) { fn() }
	a.async = func(fn func()) { go fn() }
	a.now = time.Now
	a.notificationRetry = 60 * time.Second
	a.adminPageSize = 10
	a.knowledgeDictionaryPage, a.knowledgeDictionaryPageSize = 1, 50
	a.knowledgeDictionaryStatusLabel, a.knowledgeDictionaryPageSizeLabel = "全部", "50"
	if prefs != nil {
		a.username = prefs.RememberedUsername()
		a.remember = a.username != ""
		a.themeMode = normalizeTheme(prefs.ThemeMode())
	} else {
		a.themeMode = themeDark
	}
	applyPalette(a.currentTheme())
	return a
}

func (a *app) post(fn func()) { a.update(fn) }

func (a *app) restoreSession() {
	a.pending = true
	a.async(func() {
		raw, err := a.secrets.Get(accessTokenKey)
		if err != nil || len(raw) == 0 {
			a.post(func() { a.showLogin("") })
			return
		}
		token := string(raw)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		user, err := a.api.Me(ctx, token)
		if err != nil {
			_ = a.secrets.Delete(accessTokenKey)
			a.post(func() { a.showLogin(sessionError(err)) })
			return
		}
		projects, err := a.api.Projects(ctx, token)
		if err != nil {
			if errors.Is(err, api.ErrUnauthorized) {
				_ = a.secrets.Delete(accessTokenKey)
				a.post(func() { a.showLogin("登录已失效，请重新登录") })
				return
			}
			a.post(func() { a.showLogin(err.Error()) })
			return
		}
		menus, err := a.api.PortalMenus(ctx, token)
		if err != nil {
			if errors.Is(err, api.ErrUnauthorized) {
				_ = a.secrets.Delete(accessTokenKey)
				a.post(func() { a.showLogin("登录已失效，请重新登录") })
				return
			}
			a.post(func() { a.showLogin(err.Error()) })
			return
		}
		a.post(func() { a.showWorkbench(token, user, projects, menus) })
	})
}

func (a *app) submitLogin() {
	if a.pending {
		return
	}
	if strings.TrimSpace(a.username) == "" || a.password == "" {
		a.errorMessage = "请输入工号和密码"
		return
	}
	if !a.verified {
		a.errorMessage = "请先完成滑动验证"
		return
	}
	a.pending = true
	a.errorMessage = ""
	username, password, remember := a.username, a.password, a.remember
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		login, err := a.api.Login(ctx, username, password)
		if err == nil {
			err = a.secrets.Set(accessTokenKey, []byte(login.AccessToken))
		}
		var projects []api.Project
		var menus []api.PortalMenuGroup
		if err == nil {
			projects, err = a.api.Projects(ctx, login.AccessToken)
		}
		if err == nil {
			menus, err = a.api.PortalMenus(ctx, login.AccessToken)
		}
		if err != nil {
			if login.AccessToken != "" {
				_ = a.secrets.Delete(accessTokenKey)
			}
			a.post(func() {
				a.pending = false
				a.password = ""
				a.resetSlider()
				a.errorMessage = loginError(err)
			})
			return
		}
		if a.prefs != nil {
			if remember {
				_ = a.prefs.SetRememberedUsername(strings.TrimSpace(username))
			} else {
				_ = a.prefs.SetRememberedUsername("")
			}
		}
		a.post(func() { a.showWorkbench(login.AccessToken, login.User, projects, menus) })
	})
}

func (a *app) startNotificationStream() {
	a.stopNotificationStream()
	if a.watch == nil || a.token == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.notificationCancel = cancel
	token, retry := a.token, a.notificationRetry
	a.watch(func() {
		for {
			a.post(func() { a.notificationStatus = "正在连接实时通知" })
			err := a.api.SubscribeNotifications(ctx, token, func(summary api.NotificationSummary) {
				a.post(func() {
					a.notificationPage.UnreadTotal = summary.UnreadTotal
					a.notificationPage.CriticalUnread = summary.CriticalUnread
					a.notificationStatus = "实时通知已连接"
					if a.notificationOpen {
						a.refreshNotifications()
					}
				})
			})
			if ctx.Err() != nil {
				return
			}
			a.post(func() {
				a.notificationStatus = "实时连接重试中 · 已降级为定时同步"
				a.refreshNotifications()
			})
			timer := time.NewTimer(retry)
			select {
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return
			case <-timer.C:
			}
			_ = err
		}
	})
}

func (a *app) stopNotificationStream() {
	if a.notificationCancel != nil {
		a.notificationCancel()
		a.notificationCancel = nil
	}
	a.notificationStatus = ""
}

func (a *app) toggleNotifications() {
	a.notificationOpen = !a.notificationOpen
	if a.notificationOpen {
		a.refreshNotifications()
	}
}

func (a *app) refreshNotifications() {
	if a.notificationLoading {
		return
	}
	a.notificationLoading, a.notificationError = true, ""
	token, unreadOnly, category := a.token, a.notificationUnread, notificationCategoryCode(a.notificationCategory)
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		page, err := a.api.Notifications(ctx, token, unreadOnly, category)
		a.post(func() {
			a.notificationLoading = false
			if err != nil {
				a.notificationError = "通知服务暂不可用"
				return
			}
			a.notificationPage, a.notificationError = page, ""
		})
	})
}

func (a *app) openNotification(notification api.Notification) {
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var err error
		if !notification.Read {
			err = a.api.MarkNotificationRead(ctx, a.token, notification.ID)
		}
		a.post(func() {
			if err != nil {
				a.notificationError = "通知状态同步失败"
				return
			}
			if notification.TargetURL != "" {
				a.launchPlatformPath(notification.TargetURL, "通知目标地址无效", "无法打开通知目标：")
			}
			a.refreshNotifications()
		})
	})
}

func (a *app) markAllNotificationsRead() {
	if a.notificationLoading {
		return
	}
	a.notificationLoading = true
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := a.api.MarkAllNotificationsRead(ctx, a.token)
		a.post(func() {
			a.notificationLoading = false
			if err != nil {
				a.notificationError = "全部已读操作失败"
				return
			}
			a.refreshNotifications()
		})
	})
}

func (a *app) openPlatformMenu(menu api.PortalMenu) {
	if a.applicationCenterOpen {
		a.closeApplicationCenter()
	}
	a.activeMenu = menu
	a.screen = screenPlatformAdmin
	a.adminLoadID++
	a.adminLoading = false
	a.errorMessage, a.adminSearch, a.adminError, a.adminPage = "", "", "", 0
	if menu.Path == "/dictionaries" {
		a.dictionaryResource, a.dictionarySelectedType = "dictionaries", ""
	}
	if menu.Path == "/projects" {
		a.loadProjectsAdmin()
		return
	}
	if menu.Path == "/users" {
		a.loadUsersAdmin()
		return
	}
	if menu.Path == "/departments" {
		a.loadDepartmentsAdmin()
		return
	}
	if menu.Path == "/roles" {
		a.loadRolesAdmin()
		return
	}
	if menu.Path == "/project-menus" {
		a.loadProjectMenusAdmin()
		return
	}
	if menu.Path == "/medications" {
		a.loadMedicationsAdmin()
		return
	}
	if knowledgeDictionaryResource(menu.Path) != "" {
		a.knowledgeDictionaryFormOpen, a.deleteConfirmOpen = false, false
		a.knowledgeDictionaryKeyword, a.knowledgeDictionaryStatus, a.knowledgeDictionaryStatusLabel = "", "", "全部"
		a.knowledgeDictionaryPage, a.knowledgeDictionaryPageSize, a.knowledgeDictionaryPageSizeLabel = 1, 50, "50"
		a.loadKnowledgeDictionaryAdmin()
		return
	}
	if menu.Path == "/knowledge-base" {
		a.knowledgeBaseFormOpen, a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseOptionsOpen, a.deleteConfirmOpen = false, false, false, false
		a.knowledgeBaseView = "content"
		a.knowledgeBaseCollapsed = map[int64]bool{}
		a.loadKnowledgeBaseAdmin()
		return
	}
	if menu.Path == "/files" {
		a.platformFileFormOpen, a.deleteConfirmOpen = false, false
		a.platformFileKeyword, a.platformFileStatus, a.platformFileStatusLabel, a.platformFilePurpose = "", "", "全部", ""
		a.platformFilePage, a.platformFilePageSize, a.platformFilePageSizeLabel = 1, 50, "50"
		a.loadPlatformFilesAdmin()
		return
	}
	if resource := adminResourceForPath(menu.Path); resource != "" {
		a.loadAdminResource(resource)
	}
}

func adminResourceForPath(path string) string {
	switch path {
	case "/configs":
		return "configs"
	case "/logs":
		return "logs"
	case "/campuses":
		return "campuses"
	case "/users":
		return "users"
	case "/roles":
		return "roles"
	case "/departments":
		return "departments"
	case "/dictionaries":
		return "dictionaries"
	case "/medications":
		return "medications"
	default:
		return ""
	}
}

func (a *app) loadProjectMenusAdmin() {
	a.menuGeneration++
	generation := a.menuGeneration
	a.menuLoading, a.menuError = true, ""
	projectID := a.menuProjectID
	if projectID <= 0 && len(a.projects) > 0 {
		projectID = a.projects[0].ID
		a.menuProjectID = projectID
		a.menuProjectSelection = strconv.FormatInt(projectID, 10) + "  " + a.projects[0].Name
	}
	if projectID <= 0 {
		a.menuLoading = false
		a.menuError = "暂无可管理项目"
		return
	}
	token, path := a.token, a.activeMenu.Path
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		options, err := a.api.ProjectMenuAdminOptions(ctx, token, projectID)
		a.post(func() {
			if generation != a.menuGeneration || path != a.activeMenu.Path || projectID != a.menuProjectID {
				return
			}
			a.menuLoading = false
			if err != nil {
				a.menuError = err.Error()
				return
			}
			a.menuOptions = options
		})
	})
}

func (a *app) selectMenuProject(value string) {
	idValue := strings.TrimSpace(strings.SplitN(value, "  ", 2)[0])
	id, err := strconv.ParseInt(idValue, 10, 64)
	if err != nil || id <= 0 || id == a.menuProjectID {
		return
	}
	a.menuProjectID, a.menuProjectSelection = id, value
	a.menuOptions = api.ProjectMenuAdminOptions{}
	a.menuFormOpen, a.menuDeleteOpen = false, false
	a.menuDeleteID = 0
	a.menuCollapsed = map[int64]bool{}
	a.loadProjectMenusAdmin()
}

func (a *app) toggleProjectMenuCollapsed(id int64) {
	if a.menuCollapsed == nil {
		a.menuCollapsed = map[int64]bool{}
	}
	a.menuCollapsed[id] = !a.menuCollapsed[id]
}

func menuFormParentLabel(menu api.ProjectMenu) string {
	return fmt.Sprintf("%s（#%d）", menu.Name, menu.ID)
}

func (a *app) openProjectMenuForm(menu *api.ProjectMenu) {
	a.menuGeneration++
	a.menuFormOpen, a.menuEditingID = true, 0
	a.menuName, a.menuParent, a.menuType = "", "无（根节点）", "C"
	a.menuModule, a.menuAction, a.menuPath, a.menuComponent, a.menuIcon = "", "", "", "", ""
	a.menuOrder, a.menuVisible, a.menuStatus, a.menuError = "0", "显示", "正常", ""
	if menu == nil {
		return
	}
	a.menuEditingID = menu.ID
	a.menuName, a.menuType, a.menuModule, a.menuAction = menu.Name, menu.MenuType, menu.ModuleCode, menu.CustomAction
	a.menuPath, a.menuComponent, a.menuIcon, a.menuOrder = menu.Path, menu.Component, menu.Icon, strconv.Itoa(menu.Order)
	if menu.Visible == "1" {
		a.menuVisible = "隐藏"
	}
	if menu.Status == "1" {
		a.menuStatus = "停用"
	}
	for _, node := range projectMenuTree(a.menuOptions.Menus) {
		if node.Menu.ID == menu.ParentID {
			a.menuParent = strings.Repeat("　", node.Depth) + menuFormParentLabel(node.Menu)
		}
	}
}

func (a *app) submitProjectMenu() {
	name, module := strings.TrimSpace(a.menuName), strings.TrimSpace(a.menuModule)
	order, err := strconv.Atoi(strings.TrimSpace(a.menuOrder))
	if name == "" || module == "" {
		a.menuError = "菜单名称和模块编码不能为空"
		return
	}
	if err != nil || order < 0 {
		a.menuError = "排序必须是非负整数"
		return
	}
	if a.menuType == "F" && strings.TrimSpace(a.menuAction) == "" {
		a.menuError = "按钮菜单必须填写自定义动作编码"
		return
	}
	parentID := int64(0)
	for _, parent := range a.menuOptions.Menus {
		if strings.HasSuffix(a.menuParent, menuFormParentLabel(parent)) {
			parentID = parent.ID
		}
	}
	action := ""
	if a.menuType == "F" {
		action = strings.TrimSpace(a.menuAction)
	}
	menu := api.ProjectMenu{ID: a.menuEditingID, ProjectID: a.menuProjectID, ParentID: parentID, Name: name, MenuType: a.menuType, ModuleCode: module, CustomAction: action, Path: strings.TrimSpace(a.menuPath), Component: strings.TrimSpace(a.menuComponent), Icon: strings.TrimSpace(a.menuIcon), Order: order, Visible: "0", Status: "0"}
	if a.menuVisible == "隐藏" {
		menu.Visible = "1"
	}
	if a.menuStatus == "停用" {
		menu.Status = "1"
	}
	a.menuGeneration++
	generation, token, projectID, path := a.menuGeneration, a.token, a.menuProjectID, a.activeMenu.Path
	a.menuLoading, a.menuError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if menu.ID > 0 {
			err = a.api.UpdateProjectMenu(ctx, token, projectID, menu)
		} else {
			_, err = a.api.CreateProjectMenu(ctx, token, projectID, menu)
		}
		a.post(func() {
			if generation != a.menuGeneration || projectID != a.menuProjectID || path != a.activeMenu.Path {
				return
			}
			a.menuLoading = false
			if err != nil {
				a.menuError = err.Error()
				return
			}
			a.menuFormOpen = false
			a.loadProjectMenusAdmin()
		})
	})
}

func (a *app) requestProjectMenuDelete(menu api.ProjectMenu) {
	a.menuDeleteOpen, a.menuDeleteID, a.menuDeleteLabel = true, menu.ID, menu.Name
}

func (a *app) confirmProjectMenuDelete() {
	if a.menuDeleteID <= 0 || a.menuLoading {
		return
	}
	a.menuGeneration++
	generation, token, projectID, menuID, path := a.menuGeneration, a.token, a.menuProjectID, a.menuDeleteID, a.activeMenu.Path
	a.menuLoading, a.menuError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.DeleteProjectMenu(ctx, token, projectID, menuID)
		a.post(func() {
			if generation != a.menuGeneration || projectID != a.menuProjectID || path != a.activeMenu.Path {
				return
			}
			a.menuLoading = false
			if err != nil {
				a.menuError = err.Error()
				return
			}
			a.menuDeleteOpen, a.menuDeleteID = false, 0
			a.loadProjectMenusAdmin()
		})
	})
}

func (a *app) loadAdminResource(resource string) {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token := a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var rows api.AdminRows
		var projects []api.Project
		if err == nil {
			rows, err = a.api.AdminRows(ctx, token, resource, 0)
		}
		if err == nil && resource == "campuses" {
			projects, err = a.api.Projects(ctx, token)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != pathForAdminResource(resource) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.adminRows, a.adminTotal = rows.Rows, rows.Total
			if resource == "campuses" {
				a.projects = projects
			}
		})
	})
}

func pathForAdminResource(resource string) string {
	if resource == "dictionary-items" {
		return "/dictionaries"
	}
	return "/" + resource
}

func (a *app) loadUsersAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, selectedID := a.token, a.userProjectID
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		if selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var rows api.AdminRows
		var options api.UserAdminOptions
		if err == nil && selectedID > 0 {
			rows, err = a.api.AdminRows(ctx, token, "users", selectedID)
		}
		if err == nil && selectedID > 0 {
			options, err = a.api.UserAdminOptions(ctx, token, selectedID)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/users" || (a.userProjectID > 0 && selectedID != a.userProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.userProjectID, a.userOptions = projects, selectedID, options
			a.userProjectSelection = a.userProjectLabel(selectedID)
			a.adminRows, a.adminTotal = rows.Rows, rows.Total
		})
	})
}

func (a *app) userProjectLabel(id int64) string {
	for _, project := range a.projects {
		if project.ID == id {
			return project.Name + "（" + project.Code + "）"
		}
	}
	return ""
}

func (a *app) loadDepartmentsAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, selectedID := a.token, a.departmentProjectID
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		if selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var rows api.AdminRows
		var options api.DepartmentAdminOptions
		if err == nil && selectedID > 0 {
			rows, err = a.api.AdminRows(ctx, token, "departments", selectedID)
		}
		if err == nil && selectedID > 0 {
			options, err = a.api.DepartmentAdminOptions(ctx, token, selectedID)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/departments" || (a.departmentProjectID > 0 && selectedID != a.departmentProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.departmentProjectID, a.departmentOptions = projects, selectedID, options
			a.departmentProjectSelection = a.userProjectLabel(selectedID)
			a.adminRows, a.adminTotal = rows.Rows, rows.Total
		})
	})
}

func (a *app) selectDepartmentProject(id int64) {
	if id <= 0 || id == a.departmentProjectID {
		return
	}
	a.departmentProjectID, a.departmentProjectSelection, a.adminPage = id, a.userProjectLabel(id), 0
	a.departmentFormOpen, a.deleteConfirmOpen, a.adminEditingID = false, false, 0
	a.departmentName, a.departmentParent, a.departmentOrder, a.departmentStatus = "", "", "", ""
	a.loadDepartmentsAdmin()
}

func userDepartmentLabel(department api.DepartmentOption) string {
	return fmt.Sprintf("%s（#%d）", department.Name, department.ID)
}

func (a *app) selectUserProject(id int64) {
	if id <= 0 || id == a.userProjectID {
		return
	}
	a.userProjectID, a.userProjectSelection, a.adminPage = id, a.userProjectLabel(id), 0
	a.loadUsersAdmin()
}

func (a *app) loadRolesAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, selectedID := a.token, a.roleProjectID
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		if selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var options api.RoleAdminOptions
		if err == nil && selectedID > 0 {
			options, err = a.api.RoleAdminOptions(ctx, token, selectedID)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/roles" || (a.roleProjectID > 0 && selectedID != a.roleProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.roleProjectID, a.roleOptions = projects, selectedID, options
			a.roleProjectSelection = a.userProjectLabel(selectedID)
			a.adminTotal = len(options.ManageableRoles)
		})
	})
}

func (a *app) selectRoleProject(id int64) {
	if id <= 0 || id == a.roleProjectID {
		return
	}
	a.roleProjectID, a.roleProjectSelection, a.adminPage = id, a.userProjectLabel(id), 0
	a.roleFormOpen, a.deleteConfirmOpen, a.adminEditingID = false, false, 0
	a.loadRolesAdmin()
}

func flattenRoleMenus(nodes []api.RoleMenuOption, depth int, result *[]roleMenuNode) {
	for _, node := range nodes {
		*result = append(*result, roleMenuNode{Option: node, Depth: depth})
		flattenRoleMenus(node.Children, depth+1, result)
	}
}

func flattenRoleDepartments(nodes []api.RoleDepartmentOption, depth int, result *[]roleDepartmentNode) {
	for _, node := range nodes {
		*result = append(*result, roleDepartmentNode{Option: node, Depth: depth})
		flattenRoleDepartments(node.Children, depth+1, result)
	}
}

func roleParentLabel(role api.RolePolicyRole) string {
	return fmt.Sprintf("%s（%s / #%d）", role.Name, role.Key, role.ID)
}

func (a *app) resetRoleForm() {
	a.adminEditingID = 0
	a.roleName, a.roleKey, a.roleParent = "", "", ""
	a.roleCanDelegate, a.roleDataScope = false, "本部门"
	a.roleValidFrom, a.roleValidUntil, a.roleStatus, a.roleRemark = "", "", "正常", ""
	menus := []roleMenuNode{}
	flattenRoleMenus(a.roleOptions.MenuTree, 0, &menus)
	a.roleMenuSelected = make([]bool, len(menus))
	a.roleMenuChecks = make([][]bool, len(menus))
	for index := range menus {
		a.roleMenuChecks[index] = make([]bool, 7)
	}
	departments := []roleDepartmentNode{}
	flattenRoleDepartments(a.roleOptions.Departments, 0, &departments)
	a.roleDepartmentChecks = make([]bool, len(departments))
}

func (a *app) openRoleForm(roleID int64) {
	a.adminLoadID++
	a.resetRoleForm()
	a.roleFormOpen = true
	if roleID <= 0 {
		return
	}
	loadID, token, projectID, path := a.adminLoadID, a.token, a.roleProjectID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		policy, err := a.api.RolePolicy(ctx, token, projectID, roleID)
		a.post(func() {
			if loadID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.roleProjectID || !a.roleFormOpen {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminEditingID = policy.Role.ID
			a.roleName, a.roleKey = policy.Role.Name, policy.Role.Key
			a.roleCanDelegate, a.roleDataScope = policy.Role.CanDelegate, roleDataScopeLabel(policy.Role.DataScope)
			a.roleValidFrom, a.roleValidUntil = policy.Role.ValidFrom, policy.Role.ValidUntil
			a.roleStatus, a.roleRemark = dictionaryStatusLabel(policy.Role.Status), policy.Role.Remark
			for _, parent := range a.roleOptions.ParentRoles {
				if parent.ID == policy.Role.ParentRoleID {
					a.roleParent = roleParentLabel(parent)
				}
			}
			grants := map[int64]uint64{}
			for _, grant := range policy.MenuGrants {
				grants[grant.MenuID] = grant.PermissionMask
			}
			menus := []roleMenuNode{}
			flattenRoleMenus(a.roleOptions.MenuTree, 0, &menus)
			for index, node := range menus {
				mask, selected := grants[node.Option.Menu.ID]
				a.roleMenuSelected[index] = selected
				for bit := range 7 {
					a.roleMenuChecks[index][bit] = mask&(1<<bit) != 0
				}
			}
			selectedDepartments := map[int64]bool{}
			for _, id := range policy.DepartmentIDs {
				selectedDepartments[id] = true
			}
			departments := []roleDepartmentNode{}
			flattenRoleDepartments(a.roleOptions.Departments, 0, &departments)
			for index, node := range departments {
				a.roleDepartmentChecks[index] = selectedDepartments[node.Option.Department.ID]
			}
		})
	})
}

func roleDataScopeLabel(scope string) string {
	switch scope {
	case "SELF":
		return "仅本人"
	case "ALL":
		return "全部数据"
	case "DEPARTMENT_TREE":
		return "部门及下级"
	case "CUSTOM":
		return "自定义部门"
	default:
		return "本部门"
	}
}

func roleDataScopeValue(label string) string {
	switch label {
	case "仅本人":
		return "SELF"
	case "全部数据":
		return "ALL"
	case "部门及下级":
		return "DEPARTMENT_TREE"
	case "自定义部门":
		return "CUSTOM"
	default:
		return "DEPARTMENT"
	}
}

func (a *app) submitRole() {
	if a.adminLoading {
		return
	}
	name := strings.TrimSpace(a.roleName)
	if a.roleProjectID <= 0 || name == "" {
		a.adminError = "项目和角色名称不能为空"
		return
	}
	parentID := int64(0)
	for _, parent := range a.roleOptions.ParentRoles {
		if roleParentLabel(parent) == a.roleParent {
			parentID = parent.ID
		}
	}
	menus := []roleMenuNode{}
	flattenRoleMenus(a.roleOptions.MenuTree, 0, &menus)
	menuGrants := make([]string, 0)
	for index, node := range menus {
		mask := uint64(0)
		for bit := range 7 {
			if index < len(a.roleMenuChecks) && bit < len(a.roleMenuChecks[index]) && a.roleMenuChecks[index][bit] {
				mask |= 1 << bit
			}
		}
		if index < len(a.roleMenuSelected) && a.roleMenuSelected[index] {
			menuGrants = append(menuGrants, fmt.Sprintf("%d|%d", node.Option.Menu.ID, mask))
		}
	}
	departments := []roleDepartmentNode{}
	flattenRoleDepartments(a.roleOptions.Departments, 0, &departments)
	departmentIDs := make([]string, 0)
	for index, node := range departments {
		if index < len(a.roleDepartmentChecks) && a.roleDepartmentChecks[index] && node.Option.Available {
			departmentIDs = append(departmentIDs, strconv.FormatInt(node.Option.Department.ID, 10))
		}
	}
	dataScope := roleDataScopeValue(a.roleDataScope)
	status := "0"
	if a.roleStatus == "停用" {
		status = "1"
	}
	values := map[string]string{"projectId": strconv.FormatInt(a.roleProjectID, 10), "roleName": name, "roleKey": strings.TrimSpace(a.roleKey), "parentRoleId": strconv.FormatInt(parentID, 10), "canDelegate": strconv.FormatBool(a.roleCanDelegate), "dataScope": dataScope, "validFrom": strings.TrimSpace(a.roleValidFrom), "validUntil": strings.TrimSpace(a.roleValidUntil), "status": status, "remark": strings.TrimSpace(a.roleRemark), "menuGrants": strings.Join(menuGrants, ","), "departmentIds": strings.Join(departmentIDs, ",")}
	id, token, projectID := a.adminEditingID, a.token, a.roleProjectID
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "roles", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "roles", values)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.roleProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.roleFormOpen = false
			a.loadRolesAdmin()
		})
	})
}

func (a *app) loadProjectsAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token := a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/projects" {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.adminTotal = projects, len(projects)
		})
	})
}

func (a *app) openApplicationCenter(project api.Project) {
	a.applicationCenterOpen, a.applicationProjectID = true, project.ID
	a.applicationOptions, a.applicationError = api.BusinessApplicationAdminOptions{}, ""
	a.applicationFormOpen, a.applicationDeleteOpen, a.applicationCatalogOpen = false, false, false
	a.applicationMenuOpen, a.applicationMenuFormOpen, a.applicationMenuDeleteOpen = false, false, false
	a.applicationDeleteID, a.applicationMenuAppID, a.applicationMenuDeleteID = 0, 0, 0
	a.loadBusinessApplications()
}

func (a *app) closeApplicationCenter() {
	a.applicationGeneration++
	a.applicationCenterOpen, a.applicationFormOpen, a.applicationDeleteOpen, a.applicationCatalogOpen = false, false, false, false
	a.applicationMenuOpen, a.applicationMenuFormOpen, a.applicationMenuDeleteOpen = false, false, false
	a.applicationLoading, a.applicationCatalogLoading = false, false
	a.applicationProjectID, a.applicationDeleteID, a.applicationMenuAppID, a.applicationMenuDeleteID = 0, 0, 0, 0
}

func (a *app) closeBusinessApplicationCatalog() {
	a.applicationGeneration++
	a.applicationCatalogOpen, a.applicationCatalogLoading = false, false
	a.applicationCatalogSelected = -1
}

func (a *app) loadBusinessApplications() {
	a.applicationGeneration++
	generation, projectID, token, path := a.applicationGeneration, a.applicationProjectID, a.token, a.activeMenu.Path
	if projectID <= 0 {
		return
	}
	a.applicationLoading, a.applicationError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		options, err := a.api.BusinessApplicationAdminOptions(ctx, token, projectID)
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCenterOpen || projectID != a.applicationProjectID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationError = err.Error()
				return
			}
			a.applicationOptions = options
			if a.applicationMenuOpen {
				found := false
				for _, item := range options.Applications {
					if item.ID == a.applicationMenuAppID {
						found = true
						a.applicationMenuAppName = item.Name
						break
					}
				}
				if !found {
					a.applicationMenuOpen, a.applicationMenuFormOpen, a.applicationMenuDeleteOpen = false, false, false
					a.applicationMenuAppID, a.applicationMenuDeleteID = 0, 0
				}
			}
		})
	})
}

func (a *app) openBusinessApplicationForm(application *api.BusinessApplication) {
	if a.applicationLoading {
		return
	}
	a.applicationGeneration++
	a.applicationFormOpen, a.applicationEditingID = true, 0
	a.applicationKey, a.applicationName, a.applicationShortName, a.applicationDescription = "", "", "", ""
	a.applicationIcon, a.applicationColor, a.applicationSoftColor = "panels-top-left", "#2878D0", "#EAF3FC"
	a.applicationOrder, a.applicationEnabled, a.applicationDefaultPath, a.applicationVersion = "0", true, "", 0
	a.applicationError = ""
	if application == nil {
		return
	}
	a.applicationEditingID, a.applicationKey, a.applicationName = application.ID, application.Key, application.Name
	a.applicationShortName, a.applicationDescription, a.applicationIcon = application.ShortName, application.Description, application.IconKey
	a.applicationColor, a.applicationSoftColor, a.applicationOrder = application.Color, application.SoftColor, strconv.Itoa(application.Order)
	a.applicationEnabled, a.applicationDefaultPath, a.applicationVersion = application.Enabled, application.DefaultPath, application.Version
}

func (a *app) submitBusinessApplication() {
	key, name, icon := strings.TrimSpace(a.applicationKey), strings.TrimSpace(a.applicationName), strings.TrimSpace(a.applicationIcon)
	order, err := strconv.Atoi(strings.TrimSpace(a.applicationOrder))
	if key == "" || name == "" || icon == "" {
		a.applicationError = "应用标识、名称和图标不能为空"
		return
	}
	if err != nil || order < 0 || order > 9999 {
		a.applicationError = "排序必须在 0 至 9999 之间"
		return
	}
	application := api.BusinessApplication{ID: a.applicationEditingID, ProjectID: a.applicationProjectID, Key: key, Name: name, ShortName: strings.TrimSpace(a.applicationShortName), Description: strings.TrimSpace(a.applicationDescription), IconKey: icon, Color: strings.ToUpper(strings.TrimSpace(a.applicationColor)), SoftColor: strings.ToUpper(strings.TrimSpace(a.applicationSoftColor)), Order: order, Enabled: a.applicationEnabled, DefaultPath: strings.TrimSpace(a.applicationDefaultPath), Version: a.applicationVersion}
	a.applicationGeneration++
	generation, projectID, token, path := a.applicationGeneration, a.applicationProjectID, a.token, a.activeMenu.Path
	a.applicationLoading, a.applicationError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if application.ID > 0 {
			_, err = a.api.UpdateBusinessApplication(ctx, token, projectID, application)
		} else {
			_, err = a.api.CreateBusinessApplication(ctx, token, projectID, application)
		}
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCenterOpen || projectID != a.applicationProjectID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationError = err.Error()
				return
			}
			a.applicationFormOpen = false
			a.loadBusinessApplications()
		})
	})
}

func (a *app) requestBusinessApplicationDelete(application api.BusinessApplication) {
	a.applicationDeleteOpen, a.applicationDeleteID, a.applicationDeleteLabel = true, application.ID, application.Name
	a.applicationError = ""
}

func (a *app) confirmBusinessApplicationDelete() {
	if a.applicationDeleteID <= 0 || a.applicationLoading {
		return
	}
	a.applicationGeneration++
	generation, projectID, applicationID, token, path := a.applicationGeneration, a.applicationProjectID, a.applicationDeleteID, a.token, a.activeMenu.Path
	a.applicationLoading, a.applicationError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.DeleteBusinessApplication(ctx, token, projectID, applicationID)
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCenterOpen || projectID != a.applicationProjectID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationError = err.Error()
				return
			}
			a.applicationDeleteOpen, a.applicationDeleteID = false, 0
			a.loadBusinessApplications()
		})
	})
}

func (a *app) openBusinessApplicationCatalog() {
	if a.applicationLoading {
		return
	}
	a.applicationCatalogOpen, a.applicationCatalogQuery, a.applicationCatalogError = true, "", ""
	a.applicationCatalog, a.applicationCatalogSelected, a.applicationCopyMenus = nil, -1, true
	a.searchBusinessApplicationCatalog()
}

func (a *app) searchBusinessApplicationCatalog() {
	if !a.applicationCatalogOpen || a.applicationCatalogLoading {
		return
	}
	a.applicationGeneration++
	generation, projectID, token, path, query := a.applicationGeneration, a.applicationProjectID, a.token, a.activeMenu.Path, strings.TrimSpace(a.applicationCatalogQuery)
	a.applicationCatalogLoading, a.applicationCatalogError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		catalog, err := a.api.BusinessApplicationCatalog(ctx, token, projectID, query)
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCatalogOpen || projectID != a.applicationProjectID || path != a.activeMenu.Path {
				return
			}
			a.applicationCatalogLoading = false
			if err != nil {
				a.applicationCatalogError = err.Error()
				return
			}
			a.applicationCatalog, a.applicationCatalogSelected = catalog, -1
		})
	})
}

func (a *app) selectBusinessApplicationCatalog(index int) {
	if index < 0 || index >= len(a.applicationCatalog) || a.applicationCatalog[index].AlreadyAdded {
		return
	}
	a.applicationCatalogSelected = index
	application := a.applicationCatalog[index].Application
	a.applicationKey, a.applicationName, a.applicationShortName, a.applicationDescription = application.Key, application.Name, application.ShortName, application.Description
	a.applicationIcon, a.applicationColor, a.applicationSoftColor = application.IconKey, application.Color, application.SoftColor
	a.applicationOrder, a.applicationEnabled, a.applicationDefaultPath = strconv.Itoa(application.Order), application.Enabled, application.DefaultPath
}

func (a *app) copyBusinessApplication() {
	if a.applicationCatalogSelected < 0 || a.applicationCatalogSelected >= len(a.applicationCatalog) || a.applicationLoading {
		return
	}
	item := a.applicationCatalog[a.applicationCatalogSelected]
	order, err := strconv.Atoi(strings.TrimSpace(a.applicationOrder))
	if err != nil || order < 0 || order > 9999 {
		a.applicationCatalogError = "排序必须在 0 至 9999 之间"
		return
	}
	application := api.BusinessApplication{Key: strings.TrimSpace(a.applicationKey), Name: strings.TrimSpace(a.applicationName), ShortName: strings.TrimSpace(a.applicationShortName), Description: strings.TrimSpace(a.applicationDescription), IconKey: strings.TrimSpace(a.applicationIcon), Color: strings.ToUpper(strings.TrimSpace(a.applicationColor)), SoftColor: strings.ToUpper(strings.TrimSpace(a.applicationSoftColor)), Order: order, Enabled: a.applicationEnabled, DefaultPath: strings.TrimSpace(a.applicationDefaultPath)}
	if application.Key == "" || application.Name == "" || application.IconKey == "" {
		a.applicationCatalogError = "应用标识、名称和图标不能为空"
		return
	}
	input := api.BusinessApplicationCopyInput{SourceProjectID: item.SourceProjectID, SourceApplicationID: item.Application.ID, SourceVersion: item.Application.Version, CopyMenus: a.applicationCopyMenus, Application: application}
	a.applicationGeneration++
	generation, projectID, token, path := a.applicationGeneration, a.applicationProjectID, a.token, a.activeMenu.Path
	a.applicationLoading, a.applicationCatalogError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := a.api.CopyBusinessApplication(ctx, token, projectID, input)
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCatalogOpen || projectID != a.applicationProjectID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationCatalogError = err.Error()
				return
			}
			a.applicationCatalogOpen = false
			a.loadBusinessApplications()
		})
	})
}

var applicationMenuKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)
var applicationMenuCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

func (a *app) currentApplicationMenus() []api.BusinessApplicationMenu {
	for _, application := range a.applicationOptions.Applications {
		if application.ID == a.applicationMenuAppID {
			if application.Menus == nil {
				return nil
			}
			return application.Menus
		}
	}
	return nil
}

func (a *app) openBusinessApplicationMenus(application api.BusinessApplication) {
	a.applicationMenuOpen, a.applicationMenuAppID, a.applicationMenuAppName = true, application.ID, application.Name
	a.applicationMenuFormOpen, a.applicationMenuDeleteOpen = false, false
	a.applicationFormOpen, a.applicationDeleteOpen, a.applicationCatalogOpen = false, false, false
	a.applicationMenuDeleteID = 0
	a.loadBusinessApplications()
}

func (a *app) closeBusinessApplicationMenus() {
	a.applicationGeneration++
	a.applicationMenuOpen, a.applicationMenuFormOpen, a.applicationMenuDeleteOpen = false, false, false
	a.applicationMenuAppID, a.applicationMenuDeleteID = 0, 0
}

func (a *app) openBusinessApplicationMenuForm(menu *api.BusinessApplicationMenu) {
	if a.applicationLoading {
		return
	}
	a.applicationGeneration++
	a.applicationMenuFormOpen, a.applicationMenuEditingID, a.applicationMenuVersion = true, 0, 0
	a.applicationMenuNodeType, a.applicationMenuParent = "页面", "无（根节点）"
	a.applicationMenuKey, a.applicationMenuTitle, a.applicationMenuPath, a.applicationMenuComponent = "", "", "", ""
	a.applicationMenuIcon, a.applicationMenuGroup, a.applicationMenuModule, a.applicationMenuOrder = "file-text", "", "", "0"
	a.applicationMenuEnabled, a.applicationMenuVisible, a.applicationMenuPatientContext = true, true, false
	a.applicationMenuPermissionChecks = []bool{true, false, false, false, false, false}
	a.applicationMenuButtons, a.applicationMenuButtonCode, a.applicationMenuButtonName = nil, "", ""
	a.applicationError = ""
	if menu == nil {
		return
	}
	a.applicationMenuEditingID, a.applicationMenuVersion = menu.ID, menu.Version
	a.applicationMenuNodeType = businessApplicationMenuNodeLabel(menu.NodeType)
	a.applicationMenuParent = "无（根节点）"
	if menu.ParentMenuID != nil {
		for _, item := range a.currentApplicationMenus() {
			if item.ID == *menu.ParentMenuID {
				a.applicationMenuParent = businessApplicationMenuParentLabel(item)
				break
			}
		}
	}
	a.applicationMenuKey, a.applicationMenuTitle = menu.Key, menu.Title
	a.applicationMenuPath, a.applicationMenuComponent = menu.Path, menu.ComponentKey
	a.applicationMenuIcon, a.applicationMenuGroup, a.applicationMenuModule = menu.IconKey, menu.GroupName, menu.PermissionModule
	a.applicationMenuOrder = strconv.Itoa(menu.Order)
	a.applicationMenuEnabled, a.applicationMenuVisible, a.applicationMenuPatientContext = menu.Enabled, menu.NavigationVisible, menu.PatientContextRequired
	a.applicationMenuPermissionChecks = permissionChecksFromMask(menu.PermissionMask)
	a.applicationMenuButtons = append([]api.BusinessApplicationMenuButtonPermission(nil), menu.ButtonPermissions...)
}

func (a *app) addBusinessApplicationMenuButton() {
	code := strings.ToUpper(strings.TrimSpace(a.applicationMenuButtonCode))
	name := strings.TrimSpace(a.applicationMenuButtonName)
	if !applicationMenuCodePattern.MatchString(code) {
		a.applicationError = "按钮权限编码必须由大写字母、数字和下划线组成"
		return
	}
	if name == "" || len([]rune(name)) > 80 {
		a.applicationError = "按钮权限名称为必填项且不能超过 80 个字符"
		return
	}
	for _, button := range a.applicationMenuButtons {
		if button.Code == code {
			a.applicationError = "按钮权限编码不能重复"
			return
		}
	}
	if len(a.applicationMenuButtons) >= 50 {
		a.applicationError = "按钮权限不能超过 50 项"
		return
	}
	a.applicationMenuButtons = append(a.applicationMenuButtons, api.BusinessApplicationMenuButtonPermission{Code: code, Name: name})
	a.applicationMenuButtonCode, a.applicationMenuButtonName, a.applicationError = "", "", ""
}

func (a *app) removeBusinessApplicationMenuButton(index int) {
	if index < 0 || index >= len(a.applicationMenuButtons) || a.applicationMenuButtons[index].ID > 0 {
		return
	}
	a.applicationMenuButtons = append(a.applicationMenuButtons[:index], a.applicationMenuButtons[index+1:]...)
}

func (a *app) submitBusinessApplicationMenu() {
	if a.applicationLoading {
		return
	}
	title, key, icon := strings.TrimSpace(a.applicationMenuTitle), strings.TrimSpace(a.applicationMenuKey), strings.TrimSpace(a.applicationMenuIcon)
	order, err := strconv.Atoi(strings.TrimSpace(a.applicationMenuOrder))
	if title == "" || len([]rune(title)) > 80 {
		a.applicationError = "菜单名称为必填项且不能超过 80 个字符"
		return
	}
	if a.applicationMenuEditingID == 0 && !applicationMenuKeyPattern.MatchString(key) {
		a.applicationError = "菜单标识必须由小写字母、数字和连字符组成"
		return
	}
	if !applicationMenuKeyPattern.MatchString(icon) {
		a.applicationError = "图标编码无效"
		return
	}
	if err != nil || order < 0 || order > 9999 {
		a.applicationError = "排序必须在 0 至 9999 之间"
		return
	}
	menu := api.BusinessApplicationMenu{
		ID: a.applicationMenuEditingID, ProjectID: a.applicationProjectID, ApplicationID: a.applicationMenuAppID,
		Key: key, Title: title, IconKey: icon, Order: order, Enabled: a.applicationMenuEnabled,
		NavigationVisible: a.applicationMenuVisible, Version: a.applicationMenuVersion,
	}
	if a.applicationMenuNodeType == "目录" {
		menu.NodeType = "DIRECTORY"
	} else {
		menu.NodeType = "PAGE"
		menu.Path = strings.TrimSpace(a.applicationMenuPath)
		menu.ComponentKey = strings.TrimSpace(a.applicationMenuComponent)
		menu.GroupName = strings.TrimSpace(a.applicationMenuGroup)
		menu.PermissionModule = strings.ToUpper(strings.TrimSpace(a.applicationMenuModule))
		menu.PermissionMask = permissionMaskFromChecks(a.applicationMenuPermissionChecks)
		menu.PatientContextRequired = a.applicationMenuPatientContext
		menu.ButtonPermissions = append([]api.BusinessApplicationMenuButtonPermission(nil), a.applicationMenuButtons...)
		menu.ParentMenuID = a.selectedApplicationMenuParentID()
		if err := validateApplicationMenuPath(menu.Path); err != nil {
			a.applicationError = err.Error()
			return
		}
		if !applicationMenuKeyPattern.MatchString(menu.ComponentKey) {
			a.applicationError = "页面组件编码无效"
			return
		}
		if len([]rune(menu.GroupName)) > 60 {
			a.applicationError = "分组名称不能超过 60 个字符"
			return
		}
		if menu.PermissionModule != "" && !applicationMenuCodePattern.MatchString(menu.PermissionModule) {
			a.applicationError = "权限模块编码无效"
			return
		}
	}
	a.applicationGeneration++
	generation, projectID, applicationID, token, path := a.applicationGeneration, a.applicationProjectID, a.applicationMenuAppID, a.token, a.activeMenu.Path
	a.applicationLoading, a.applicationError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if menu.ID > 0 {
			_, err = a.api.UpdateBusinessApplicationMenu(ctx, token, projectID, applicationID, menu)
		} else {
			_, err = a.api.CreateBusinessApplicationMenu(ctx, token, projectID, applicationID, menu)
		}
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCenterOpen || !a.applicationMenuOpen || projectID != a.applicationProjectID || applicationID != a.applicationMenuAppID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationError = err.Error()
				return
			}
			a.applicationMenuFormOpen = false
			a.loadBusinessApplications()
		})
	})
}

func (a *app) selectedApplicationMenuParentID() *int64 {
	if a.applicationMenuParent == "" || a.applicationMenuParent == "无（根节点）" {
		return nil
	}
	for _, node := range businessApplicationMenuDirectories(a.currentApplicationMenus()) {
		if businessApplicationMenuParentLabel(node.Menu) == a.applicationMenuParent {
			id := node.Menu.ID
			return &id
		}
	}
	return nil
}

func (a *app) requestBusinessApplicationMenuDelete(menu api.BusinessApplicationMenu) {
	a.applicationMenuDeleteOpen, a.applicationMenuDeleteID = true, menu.ID
	a.applicationMenuDeleteLabel = menu.Title + "（" + menu.Key + "）"
	a.applicationError = ""
}

func (a *app) confirmBusinessApplicationMenuDelete() {
	if a.applicationLoading || a.applicationMenuDeleteID <= 0 {
		return
	}
	a.applicationGeneration++
	generation, projectID, applicationID, menuID, token, path := a.applicationGeneration, a.applicationProjectID, a.applicationMenuAppID, a.applicationMenuDeleteID, a.token, a.activeMenu.Path
	a.applicationLoading, a.applicationError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.DeleteBusinessApplicationMenu(ctx, token, projectID, applicationID, menuID)
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCenterOpen || !a.applicationMenuOpen || projectID != a.applicationProjectID || applicationID != a.applicationMenuAppID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationError = err.Error()
				return
			}
			a.applicationMenuDeleteOpen = false
			a.loadBusinessApplications()
		})
	})
}

func (a *app) moveBusinessApplicationMenu(menuID int64, delta int) {
	if a.applicationLoading || menuID <= 0 || delta == 0 {
		return
	}
	siblings := businessApplicationMenuSiblings(a.currentApplicationMenus(), menuID)
	index := -1
	for i, menu := range siblings {
		if menu.ID == menuID {
			index = i
			break
		}
	}
	next := index + delta
	if index < 0 || next < 0 || next >= len(siblings) {
		return
	}
	siblings[index], siblings[next] = siblings[next], siblings[index]
	items := make([]api.BusinessApplicationMenuReorderItem, 0, len(siblings))
	for i, menu := range siblings {
		items = append(items, api.BusinessApplicationMenuReorderItem{MenuID: menu.ID, ParentMenuID: menu.ParentMenuID, Order: (i + 1) * 10, Version: menu.Version})
	}
	a.applicationGeneration++
	generation, projectID, applicationID, token, path := a.applicationGeneration, a.applicationProjectID, a.applicationMenuAppID, a.token, a.activeMenu.Path
	a.applicationLoading, a.applicationError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.ReorderBusinessApplicationMenus(ctx, token, projectID, applicationID, api.BusinessApplicationMenuReorderInput{Menus: items})
		a.post(func() {
			if generation != a.applicationGeneration || !a.applicationCenterOpen || !a.applicationMenuOpen || projectID != a.applicationProjectID || applicationID != a.applicationMenuAppID || path != a.activeMenu.Path {
				return
			}
			a.applicationLoading = false
			if err != nil {
				a.applicationError = err.Error()
				return
			}
			a.loadBusinessApplications()
		})
	})
}

func (a *app) openProjectForm(project *api.Project) {
	a.projectFormOpen, a.projectEditingID = true, 0
	a.projectName, a.projectDescription, a.projectBaseURL, a.projectEnabled = "", "", "", true
	if project == nil {
		return
	}
	a.projectEditingID, a.projectName, a.projectDescription, a.projectBaseURL, a.projectEnabled = project.ID, project.Name, project.Description, project.BaseURL, project.Enabled
}

func (a *app) submitProject() {
	if a.adminLoading {
		return
	}
	if strings.TrimSpace(a.projectName) == "" {
		a.adminError = "项目名称不能为空"
		return
	}
	address := strings.TrimSpace(a.projectBaseURL)
	if address != "" {
		parsed, err := url.ParseRequestURI(address)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			a.adminError = "访问地址必须是有效的 HTTP(S) URL"
			return
		}
	}
	project := api.Project{ID: a.projectEditingID, Name: a.projectName, Description: a.projectDescription, BaseURL: address, Enabled: a.projectEnabled}
	token := a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if project.ID > 0 {
			err = a.api.UpdateProject(ctx, token, project)
		} else {
			_, err = a.api.CreateProject(ctx, token, project)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.projectFormOpen = false
			a.loadProjectsAdmin()
		})
	})
}

func (a *app) requestDelete(resource string, id int64, label string) {
	a.requestDeleteVersion(resource, id, 0, label)
}

func (a *app) requestDeleteVersion(resource string, id, version int64, label string) {
	a.deleteResource, a.deleteID, a.deleteVersion, a.deleteLabel, a.deleteConfirmOpen = resource, id, version, label, true
}

func (a *app) confirmDelete() {
	if a.adminLoading || a.deleteID <= 0 {
		return
	}
	resource, id, token := a.deleteResource, a.deleteID, a.token
	projectID := int64(0)
	if resource == "users" {
		projectID = a.userProjectID
	} else if resource == "departments" {
		projectID = a.departmentProjectID
	} else if resource == "roles" {
		projectID = a.roleProjectID
	} else if resource == "medications" {
		projectID = a.medicationProjectID
	} else if resource == "surgery-dictionary" || resource == "disease-dictionary" {
		projectID = a.knowledgeDictionaryProjectID
	} else if resource == "knowledge-base-library" || resource == "knowledge-base-node" {
		projectID = a.knowledgeBaseProjectID
	} else if resource == "files" {
		projectID = a.platformFileProjectID
	}
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if resource == "projects" {
			err = a.api.DeleteProject(ctx, token, id)
		} else if resource == "surgery-dictionary" || resource == "disease-dictionary" {
			err = a.api.DeleteKnowledgeDictionaryEntry(ctx, token, resource, projectID, id)
		} else if resource == "knowledge-base-library" {
			err = a.api.DeleteKnowledgeBase(ctx, token, projectID, id)
		} else if resource == "knowledge-base-node" {
			err = a.api.DeleteKnowledgeBaseNode(ctx, token, projectID, a.knowledgeBaseLibraryID, id)
		} else if resource == "files" {
			_, err = a.api.QuarantinePlatformFile(ctx, token, projectID, id, a.deleteVersion)
		} else {
			err = a.api.DeleteAdminRow(ctx, token, resource, id, projectID)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || (resource == "users" && projectID != a.userProjectID) || (resource == "departments" && projectID != a.departmentProjectID) || (resource == "roles" && projectID != a.roleProjectID) || (resource == "medications" && projectID != a.medicationProjectID) || ((resource == "surgery-dictionary" || resource == "disease-dictionary") && projectID != a.knowledgeDictionaryProjectID) || ((resource == "knowledge-base-library" || resource == "knowledge-base-node") && projectID != a.knowledgeBaseProjectID) || (resource == "files" && projectID != a.platformFileProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.deleteConfirmOpen = false
			if resource == "projects" {
				a.loadProjectsAdmin()
			} else if resource == "users" {
				a.loadUsersAdmin()
			} else if resource == "departments" {
				a.loadDepartmentsAdmin()
			} else if resource == "roles" {
				a.loadRolesAdmin()
			} else if resource == "medications" {
				a.loadMedicationsAdmin()
			} else if resource == "surgery-dictionary" || resource == "disease-dictionary" {
				a.loadKnowledgeDictionaryAdmin()
			} else if resource == "knowledge-base-library" || resource == "knowledge-base-node" {
				if resource == "knowledge-base-library" {
					a.knowledgeBaseLibraryID, a.knowledgeBaseNodeID = 0, 0
				}
				a.loadKnowledgeBaseAdmin()
			} else if resource == "files" {
				a.loadPlatformFilesAdmin()
			} else {
				a.loadAdminResource(resource)
			}
		})
	})
}

func (a *app) loadMedicationsAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token := a.token
	projectID := a.medicationProjectID
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		var rows api.AdminRows
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		selectedID := projectID
		if err == nil && selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		if err == nil && selectedID > 0 {
			rows, err = a.api.AdminRows(ctx, token, "medications", selectedID)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/medications" || (a.medicationProjectID > 0 && selectedID != a.medicationProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.medicationProjectID, a.adminRows, a.adminTotal = projects, selectedID, rows.Rows, rows.Total
			a.medicationProjectSelection = a.medicationProjectLabel(selectedID)
		})
	})
}

func (a *app) medicationProjectLabel(id int64) string {
	for _, project := range a.projects {
		if project.ID == id {
			return project.Name + "（" + project.Code + "）"
		}
	}
	return ""
}

func (a *app) selectMedicationProject(id int64) {
	if id <= 0 || id == a.medicationProjectID {
		return
	}
	a.medicationProjectID = id
	a.medicationFormOpen, a.deleteConfirmOpen = false, false
	a.adminPage, a.adminSearch, a.adminError = 0, "", ""
	a.loadMedicationsAdmin()
}

func (a *app) openMedicationForm(row map[string]any) {
	a.medicationFormOpen, a.adminEditingID = true, 0
	a.medicationCode, a.medicationName, a.medicationGenericName, a.medicationPinyin = "", "", "", ""
	a.medicationSpecification, a.medicationDosageForm, a.medicationUnit = "", "", ""
	a.medicationManufacturer, a.medicationApprovalNumber, a.medicationCategory = "", "", ""
	a.medicationStatus, a.medicationRemark, a.adminError = "正常", "", ""
	if row == nil {
		return
	}
	a.adminEditingID = adminInt64(row["medication_id"])
	a.medicationCode, a.medicationName = adminString(row["drug_code"]), adminString(row["drug_name"])
	a.medicationGenericName, a.medicationPinyin = adminString(row["generic_name"]), adminString(row["pinyin_code"])
	a.medicationSpecification, a.medicationDosageForm = adminString(row["specification"]), adminString(row["dosage_form"])
	a.medicationUnit, a.medicationManufacturer = adminString(row["unit"]), adminString(row["manufacturer"])
	a.medicationApprovalNumber, a.medicationCategory = adminString(row["approval_number"]), adminString(row["category"])
	a.medicationStatus = dictionaryStatusLabel(row["status"])
	a.medicationRemark = adminString(row["remark"])
}

func (a *app) submitMedication() {
	if a.adminLoading {
		return
	}
	code, name := strings.TrimSpace(a.medicationCode), strings.TrimSpace(a.medicationName)
	if a.medicationProjectID <= 0 || code == "" || name == "" {
		a.adminError = "项目、药品编码和药品名称不能为空"
		return
	}
	status := "0"
	if a.medicationStatus == "停用" {
		status = "1"
	}
	values := map[string]string{
		"projectId":      strconv.FormatInt(a.medicationProjectID, 10),
		"drugCode":       code,
		"drugName":       name,
		"genericName":    strings.TrimSpace(a.medicationGenericName),
		"pinyinCode":     strings.TrimSpace(a.medicationPinyin),
		"specification":  strings.TrimSpace(a.medicationSpecification),
		"dosageForm":     strings.TrimSpace(a.medicationDosageForm),
		"unit":           strings.TrimSpace(a.medicationUnit),
		"manufacturer":   strings.TrimSpace(a.medicationManufacturer),
		"approvalNumber": strings.TrimSpace(a.medicationApprovalNumber),
		"category":       strings.TrimSpace(a.medicationCategory),
		"status":         status,
		"remark":         strings.TrimSpace(a.medicationRemark),
	}
	id, token, projectID := a.adminEditingID, a.token, a.medicationProjectID
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "medications", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "medications", values)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.medicationProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.medicationFormOpen = false
			a.loadMedicationsAdmin()
		})
	})
}

func (a *app) openUserForm(row map[string]any) {
	a.userFormOpen, a.adminEditingID = true, 0
	a.userEmployeeNo, a.userRealName, a.userDepartment = "", "", ""
	a.userPhone, a.userEmail, a.userStatus, a.userPassword = "", "", "正常", ""
	a.userRoleChecks = make([]bool, len(a.userOptions.Roles))
	if row == nil {
		return
	}
	a.adminEditingID = adminInt64(row["user_id"])
	a.userEmployeeNo, a.userRealName = adminString(row["employee_no"]), adminString(row["real_name"])
	a.userPhone, a.userEmail = adminString(row["phonenumber"]), adminString(row["email"])
	a.userStatus = dictionaryStatusLabel(row["status"])
	deptID := adminInt64(row["dept_id"])
	for _, department := range a.userOptions.Departments {
		if department.ID == deptID {
			a.userDepartment = userDepartmentLabel(department)
		}
	}
	selected := map[int64]bool{}
	for _, value := range strings.Split(adminString(row["role_ids"]), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
			selected[id] = true
		}
	}
	for index, role := range a.userOptions.Roles {
		a.userRoleChecks[index] = selected[role.ID]
	}
}

func (a *app) submitUser() {
	if a.adminLoading {
		return
	}
	employeeNo, realName := strings.TrimSpace(a.userEmployeeNo), strings.TrimSpace(a.userRealName)
	if a.userProjectID <= 0 || employeeNo == "" || realName == "" || a.userDepartment == "" {
		a.adminError = "项目、工号、姓名和部门不能为空"
		return
	}
	if a.adminEditingID == 0 && a.userPassword == "" {
		a.adminError = "新增用户必须设置初始密码"
		return
	}
	deptID := int64(0)
	for _, department := range a.userOptions.Departments {
		if userDepartmentLabel(department) == a.userDepartment {
			deptID = department.ID
		}
	}
	roleIDs := make([]string, 0)
	for index, role := range a.userOptions.Roles {
		if index < len(a.userRoleChecks) && a.userRoleChecks[index] {
			roleIDs = append(roleIDs, strconv.FormatInt(role.ID, 10))
		}
	}
	status := "0"
	if a.userStatus == "停用" {
		status = "1"
	}
	values := map[string]string{"projectId": strconv.FormatInt(a.userProjectID, 10), "employeeNo": employeeNo, "realName": realName, "deptId": strconv.FormatInt(deptID, 10), "roleIds": strings.Join(roleIDs, ","), "phonenumber": strings.TrimSpace(a.userPhone), "email": strings.TrimSpace(a.userEmail), "status": status, "password": a.userPassword}
	id, token, projectID := a.adminEditingID, a.token, a.userProjectID
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "users", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "users", values)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.userProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.userPassword, a.userFormOpen = "", false
			a.loadUsersAdmin()
		})
	})
}

func departmentOptionLabel(department api.DepartmentOption, depth int) string {
	return strings.Repeat("　", depth) + department.Name + fmt.Sprintf("（#%d）", department.ID)
}

func (a *app) departmentDepth(id int64) int {
	byID := make(map[int64]api.DepartmentOption, len(a.departmentOptions.Departments))
	for _, department := range a.departmentOptions.Departments {
		byID[department.ID] = department
	}
	depth, seen := 0, map[int64]bool{}
	for current := byID[id]; current.ParentID > 0 && !seen[current.ParentID] && depth < 2; {
		seen[current.ParentID] = true
		parent, ok := byID[current.ParentID]
		if !ok {
			break
		}
		depth++
		current = parent
	}
	return depth
}

func (a *app) openDepartmentForm(row map[string]any) {
	a.departmentFormOpen, a.adminEditingID = true, 0
	a.departmentName, a.departmentParent, a.departmentOrder, a.departmentStatus = "", "无（一级部门）", "0", "正常"
	if row == nil {
		return
	}
	a.adminEditingID = adminInt64(row["dept_id"])
	a.departmentName, a.departmentOrder = adminString(row["dept_name"]), adminString(row["order_num"])
	a.departmentStatus = dictionaryStatusLabel(row["status"])
	parentID := adminInt64(row["parent_id"])
	for _, department := range a.departmentOptions.Departments {
		if department.ID == parentID {
			a.departmentParent = departmentOptionLabel(department, a.departmentDepth(department.ID))
		}
	}
}

func (a *app) submitDepartment() {
	if a.adminLoading {
		return
	}
	name := strings.TrimSpace(a.departmentName)
	order, err := strconv.Atoi(strings.TrimSpace(a.departmentOrder))
	if a.departmentProjectID <= 0 || name == "" || err != nil || order < 0 {
		a.adminError = "项目、部门名称和非负排序值不能为空"
		return
	}
	parentID := int64(0)
	for _, department := range a.departmentOptions.Departments {
		if departmentOptionLabel(department, a.departmentDepth(department.ID)) == a.departmentParent {
			parentID = department.ID
		}
	}
	status := "0"
	if a.departmentStatus == "停用" {
		status = "1"
	}
	values := map[string]string{"projectId": strconv.FormatInt(a.departmentProjectID, 10), "deptName": name, "parentId": strconv.FormatInt(parentID, 10), "orderNum": strconv.Itoa(order), "status": status}
	id, token, projectID := a.adminEditingID, a.token, a.departmentProjectID
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var mutationErr error
		if id > 0 {
			mutationErr = a.api.UpdateAdminRow(ctx, token, "departments", id, values)
		} else {
			mutationErr = a.api.CreateAdminRow(ctx, token, "departments", values)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.departmentProjectID {
				return
			}
			a.adminLoading = false
			if mutationErr != nil {
				a.adminError = mutationErr.Error()
				return
			}
			a.departmentFormOpen = false
			a.loadDepartmentsAdmin()
		})
	})
}

func (a *app) openCampusForm(row map[string]any) {
	a.adminEditingID, a.campusFormOpen = 0, true
	a.campusName, a.campusDescription, a.campusEnabled = "", "", true
	a.campusProjectIDs = map[int64]bool{}
	if row != nil {
		a.adminEditingID = adminInt64(row["campus_id"])
		a.campusName, a.campusDescription = adminString(row["name"]), adminString(row["description"])
		a.campusEnabled = adminBool(row["enabled"])
		for _, item := range strings.Split(adminString(row["project_ids"]), ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64); err == nil {
				a.campusProjectIDs[id] = true
			}
		}
	}
	a.campusProjectChecks = make([]bool, len(a.projects))
	for index, project := range a.projects {
		a.campusProjectChecks[index] = a.campusProjectIDs[project.ID]
	}
}

func (a *app) submitCampus() {
	if a.adminLoading {
		return
	}
	if strings.TrimSpace(a.campusName) == "" {
		a.adminError = "院区名称不能为空"
		return
	}
	ids := make([]string, 0)
	for index, project := range a.projects {
		if index < len(a.campusProjectChecks) && a.campusProjectChecks[index] {
			ids = append(ids, strconv.FormatInt(project.ID, 10))
		}
	}
	values := map[string]string{"name": a.campusName, "description": a.campusDescription, "enabled": strconv.FormatBool(a.campusEnabled), "projectIds": strings.Join(ids, ",")}
	id, token := a.adminEditingID, a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "campuses", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "campuses", values)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.campusFormOpen = false
			a.loadAdminResource("campuses")
		})
	})
}

func (a *app) openDictionaryItems(dictType string) {
	a.dictionaryResource, a.dictionarySelectedType = "dictionary-items", dictType
	a.adminSearch, a.adminPage = "", 0
	a.loadAdminResource("dictionary-items")
}

func (a *app) closeDictionaryItems() {
	a.dictionaryResource, a.dictionarySelectedType = "dictionaries", ""
	a.adminSearch, a.adminPage = "", 0
	a.loadAdminResource("dictionaries")
}

func (a *app) openDictionaryForm(resource string, row map[string]any) {
	a.dictionaryResource, a.dictionaryFormOpen, a.adminEditingID = resource, true, 0
	a.dictionaryName, a.dictionaryType, a.dictionaryStatus = "", "", "正常"
	a.dictionaryRemark, a.dictionarySort, a.dictionaryLabel, a.dictionaryValue = "", "0", "", ""
	if resource == "dictionary-items" {
		a.dictionaryType = a.dictionarySelectedType
	}
	if row == nil {
		return
	}
	if resource == "dictionaries" {
		a.adminEditingID, a.dictionaryName, a.dictionaryType = adminInt64(row["dict_id"]), adminString(row["dict_name"]), adminString(row["dict_type"])
	} else {
		a.adminEditingID = adminInt64(row["dict_code"])
		a.dictionarySort, a.dictionaryLabel = adminString(row["dict_sort"]), adminString(row["dict_label"])
		a.dictionaryValue, a.dictionaryType = adminString(row["dict_value"]), adminString(row["dict_type"])
	}
	a.dictionaryStatus = dictionaryStatusLabel(row["status"])
	a.dictionaryRemark = adminString(row["remark"])
}

func (a *app) submitDictionary() {
	resource := a.dictionaryResource
	if a.adminLoading {
		return
	}
	status := "0"
	if a.dictionaryStatus == "停用" {
		status = "1"
	}
	values := map[string]string{"dictType": strings.TrimSpace(a.dictionaryType), "status": status, "remark": a.dictionaryRemark}
	if resource == "dictionaries" {
		if strings.TrimSpace(a.dictionaryName) == "" || values["dictType"] == "" {
			a.adminError = "字典名称和字典类型不能为空"
			return
		}
		values["dictName"] = a.dictionaryName
	} else {
		if strings.TrimSpace(a.dictionaryLabel) == "" || strings.TrimSpace(a.dictionaryValue) == "" || values["dictType"] == "" {
			a.adminError = "标签、值和字典类型不能为空"
			return
		}
		values["dictSort"], values["dictLabel"], values["dictValue"] = a.dictionarySort, a.dictionaryLabel, a.dictionaryValue
	}
	id, token := a.adminEditingID, a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, resource, id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, resource, values)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.dictionaryFormOpen = false
			a.loadAdminResource(resource)
		})
	})
}

func adminBool(value any) bool {
	text := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(fmt.Sprint(value), ".0")))
	return text == "1" || text == "true"
}

func dictionaryStatusLabel(value any) string {
	if strings.TrimSpace(strings.TrimSuffix(fmt.Sprint(value), ".0")) == "1" {
		return "停用"
	}
	return "正常"
}

func (a *app) openConfigForm(row map[string]any) {
	a.adminFormOpen, a.adminEditingID = true, 0
	a.configName, a.configKey, a.configValue, a.configType, a.configRemark = "", "", "", "Y", ""
	if row == nil {
		return
	}
	a.adminEditingID = adminInt64(row["config_id"])
	a.configName, a.configKey, a.configValue = adminString(row["config_name"]), adminString(row["config_key"]), adminString(row["config_value"])
	a.configType, a.configRemark = adminString(row["config_type"]), adminString(row["remark"])
}

func (a *app) submitConfig() {
	if a.adminLoading {
		return
	}
	if strings.TrimSpace(a.configName) == "" || strings.TrimSpace(a.configKey) == "" {
		a.adminError = "配置名称和参数键不能为空"
		return
	}
	values := map[string]string{"configName": a.configName, "configKey": a.configKey, "configValue": a.configValue, "configType": a.configType, "remark": a.configRemark}
	id, token := a.adminEditingID, a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "configs", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "configs", values)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminFormOpen = false
			a.loadAdminResource("configs")
		})
	})
}

func adminString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
func adminInt64(value any) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSuffix(fmt.Sprint(value), ".0"), 10, 64)
	return parsed
}

func (a *app) closePlatformMenu() {
	if a.applicationCenterOpen {
		a.closeApplicationCenter()
	}
	a.activeMenu = api.PortalMenu{}
	a.screen = screenWorkbench
}

func (a *app) openProfile() {
	a.accountMenuOpen, a.profileOpen, a.passwordOpen = false, true, false
	a.profileName, a.profilePhone, a.profileEmail = a.user.RealName, a.user.Phone, a.user.Email
	a.accountMessage = ""
}

func (a *app) openPassword() {
	a.accountMenuOpen, a.passwordOpen, a.profileOpen = false, true, false
	a.currentPassword, a.newPassword, a.confirmPassword, a.accountMessage = "", "", "", ""
}

func (a *app) submitProfile() {
	if a.pending {
		return
	}
	if strings.TrimSpace(a.profileName) == "" {
		a.accountMessage = "姓名不能为空"
		return
	}
	a.pending, a.accountMessage = true, ""
	name, phone, email, token := a.profileName, a.profilePhone, a.profileEmail, a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := a.api.UpdateProfile(ctx, token, name, phone, email)
		a.post(func() {
			a.pending = false
			if err != nil {
				a.accountMessage = err.Error()
				return
			}
			a.user.RealName, a.user.Phone, a.user.Email = updated.RealName, updated.Phone, updated.Email
			a.profileOpen, a.accountMessage = false, "个人信息已更新"
		})
	})
}

func (a *app) submitPassword() {
	if a.pending {
		return
	}
	if a.currentPassword == "" {
		a.accountMessage = "请输入原密码"
		return
	}
	if a.newPassword != a.confirmPassword {
		a.accountMessage = "两次输入的新密码不一致"
		return
	}
	if len([]rune(a.newPassword)) < 8 {
		a.accountMessage = "新密码至少需要8个字符"
		return
	}
	a.pending, a.accountMessage = true, ""
	current, next, token := a.currentPassword, a.newPassword, a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.ChangePassword(ctx, token, current, next)
		a.post(func() {
			a.pending = false
			a.currentPassword, a.newPassword, a.confirmPassword = "", "", ""
			if err != nil {
				a.accountMessage = err.Error()
				return
			}
			a.passwordOpen, a.accountMessage = false, "密码已修改，其他登录会话已退出"
		})
	})
}

func (a *app) logout() {
	if a.pending {
		return
	}
	a.pending = true
	a.stopNotificationStream()
	token := a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = a.api.Logout(ctx, token)
		_ = a.secrets.Delete(accessTokenKey)
		a.post(func() { a.showLogin("") })
	})
}

func (a *app) showLogin(message string) {
	a.stopNotificationStream()
	a.screen, a.pending = screenLogin, false
	a.token, a.password = "", ""
	a.user, a.projects, a.menuGroups, a.activeMenu = api.User{}, nil, nil, api.PortalMenu{}
	a.accountMenuOpen, a.profileOpen, a.passwordOpen, a.notificationOpen = false, false, false, false
	a.currentPassword, a.newPassword, a.confirmPassword = "", "", ""
	a.errorMessage, a.accountMessage = message, ""
	a.resetSlider()
}

func (a *app) showWorkbench(token string, user api.User, projects []api.Project, menus []api.PortalMenuGroup) {
	a.screen, a.pending = screenWorkbench, false
	a.token, a.user, a.projects, a.menuGroups, a.activeMenu = token, user, projects, menus, api.PortalMenu{}
	a.projectPage, a.notificationUnread = 0, true
	a.notificationCategory = "全部类型"
	a.notificationPage, a.notificationError = api.NotificationPage{}, ""
	a.password, a.errorMessage, a.accountMessage = "", "", ""
	a.resetSlider()
	a.startNotificationStream()
}

func (a *app) resetSlider() { a.slider, a.verified = ui.Point{}, false }

func loginError(err error) string {
	switch {
	case errors.Is(err, api.ErrUnauthorized):
		return "工号或密码错误"
	case errors.Is(err, api.ErrForbidden):
		return "当前账号没有访问权限"
	case errors.Is(err, errors.ErrUnsupported):
		return "系统安全凭据存储不可用，无法安全保存登录状态"
	case err == nil:
		return ""
	default:
		return err.Error()
	}
}

func sessionError(err error) string {
	if errors.Is(err, api.ErrUnauthorized) {
		return "登录已失效，请重新登录"
	}
	return loginError(err)
}

// mygoSecretStore 让令牌只进入操作系统凭据存储。
type mygoShellOpener struct{}

func (mygoShellOpener) OpenExternal(target string) error { return mygo.Shell.OpenExternal(target) }

type mygoSecretStore struct{}

func (mygoSecretStore) Get(key string) ([]byte, error)     { return mygo.Secrets.Get(key) }
func (mygoSecretStore) Set(key string, value []byte) error { return mygo.Secrets.Set(key, value) }
func (mygoSecretStore) Delete(key string) error            { return mygo.Secrets.Delete(key) }
