package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo/ui"
)

type fakeAPI struct {
	login                        api.LoginData
	me                           api.User
	projects                     []api.Project
	menus                        []api.PortalMenuGroup
	loginErr, meErr, projectsErr error
	profileErr, passwordErr      error
	notifications                api.NotificationPage
	summaries                    []api.NotificationSummary
	subscribeCalls               atomic.Int32
	profileCalls, passwordCalls  int
	readCalls, readAllCalls      int
	adminRows                    api.AdminRows
	adminRowsByResource          map[string]api.AdminRows
	adminRowsByProject           map[int64]api.AdminRows
	adminResources               []api.AdminResource
	userOptions                  api.UserAdminOptions
	userOptionsByProject         map[int64]api.UserAdminOptions
	departmentOptions            api.DepartmentAdminOptions
	departmentOptionsByProject   map[int64]api.DepartmentAdminOptions
	roleOptions                  api.RoleAdminOptions
	roleOptionsByProject         map[int64]api.RoleAdminOptions
	rolePolicies                 map[int64]api.RolePolicyDetail
	projectMenuOptions           map[int64]api.ProjectMenuAdminOptions
	applicationOptions           api.BusinessApplicationAdminOptions
	applicationCreateCalls       int
	applicationUpdateCalls       int
	applicationDeleteCalls       int
	applicationCopyCalls         int
	applicationMenuCreateCalls   int
	applicationMenuUpdateCalls   int
	applicationMenuDeleteCalls   int
	applicationMenuReorderCalls  int
	applicationCatalog           []api.BusinessApplicationCatalogItem
	lastApplication              api.BusinessApplication
	lastApplicationCopy          api.BusinessApplicationCopyInput
	lastApplicationMenu          api.BusinessApplicationMenu
	lastApplicationMenuReorder   api.BusinessApplicationMenuReorderInput
	lastAdminProjectID           int64
	adminCreateCalls             int
	adminUpdateCalls             int
	adminDeleteCalls             int
	lastAdminResource            string
	lastAdminID                  int64
	lastAdminValues              map[string]string
	projectCreateCalls           int
	projectUpdateCalls           int
	projectDeleteCalls           int
	projectMenuCreateCalls       int
	projectMenuUpdateCalls       int
	projectMenuDeleteCalls       int
	lastProjectMenu              api.ProjectMenu
	dictionaries                 map[string]map[int64]api.KnowledgeDictionaryPage
	lastDictionaryResource       string
	lastDictionaryQuery          api.KnowledgeDictionaryQuery
	lastDictionaryMutation       api.KnowledgeDictionaryMutation
	lastDictionaryImportName     string
	dictionaryCreateCalls        int
	dictionaryUpdateCalls        int
	dictionaryDeleteCalls        int
	dictionaryImportCalls        int
	dictionaryExportCalls        int
	exportedDictionary           []byte
	knowledgeWorkspaces          map[int64]api.KnowledgeBaseWorkspace
	knowledgeNodes               map[int64]map[int64]api.KnowledgeBaseNodes
	knowledgeGrants              map[int64]map[int64]api.KnowledgeBaseDepartmentGrants
	lastKnowledgeBase            api.KnowledgeBase
	lastKnowledgeNode            api.KnowledgeBaseNodeMutation
	lastKnowledgeImportName      string
	lastKnowledgeGrantIDs        []int64
	knowledgeCreateCalls         int
	knowledgeUpdateCalls         int
	knowledgeDeleteCalls         int
	knowledgeNodeCreateCalls     int
	knowledgeNodeUpdateCalls     int
	knowledgeNodeDeleteCalls     int
	knowledgeGrantCalls          int
	knowledgeImportCalls         int
	knowledgeExportCalls         int
	exportedKnowledge            []byte
	platformFilePages            map[int64]api.PlatformFilePage
	lastPlatformFileQuery        api.PlatformFileQuery
	lastPlatformFileIntent       api.PlatformFileIntentInput
	lastPlatformFileToken        string
	lastPlatformFileChecksum     string
	lastPlatformFileVersion      int64
	platformFileListCalls        int
	platformFileIntentCalls      int
	platformFileUploadCalls      int
	platformFileCompleteCalls    int
	platformFileDownloadCalls    int
	platformFileQuarantineCalls  int
	exportedPlatformFile         []byte
	logoutCalls                  int
}

func (f *fakeAPI) Login(context.Context, string, string) (api.LoginData, error) {
	return f.login, f.loginErr
}
func (f *fakeAPI) Me(context.Context, string) (api.User, error) { return f.me, f.meErr }
func (f *fakeAPI) Projects(context.Context, string) ([]api.Project, error) {
	return f.projects, f.projectsErr
}
func (f *fakeAPI) CreateProject(_ context.Context, _ string, project api.Project) (api.Project, error) {
	f.projectCreateCalls++
	project.ID = 99
	return project, nil
}
func (f *fakeAPI) UpdateProject(context.Context, string, api.Project) error {
	f.projectUpdateCalls++
	return nil
}
func (f *fakeAPI) DeleteProject(context.Context, string, int64) error {
	f.projectDeleteCalls++
	return nil
}
func (f *fakeAPI) PortalMenus(context.Context, string) ([]api.PortalMenuGroup, error) {
	return f.menus, nil
}
func (f *fakeAPI) AdminResources(context.Context, string) ([]api.AdminResource, error) {
	return f.adminResources, nil
}
func (f *fakeAPI) AdminRows(_ context.Context, _ string, resource string, projectID int64) (api.AdminRows, error) {
	f.lastAdminProjectID = projectID
	if rows, ok := f.adminRowsByProject[projectID]; ok && (resource == "users" || resource == "departments" || resource == "medications") {
		return rows, nil
	}
	if rows, ok := f.adminRowsByResource[resource]; ok {
		return rows, nil
	}
	return f.adminRows, nil
}
func (f *fakeAPI) UserAdminOptions(_ context.Context, _ string, projectID int64) (api.UserAdminOptions, error) {
	f.lastAdminProjectID = projectID
	if options, ok := f.userOptionsByProject[projectID]; ok {
		return options, nil
	}
	return f.userOptions, nil
}
func (f *fakeAPI) DepartmentAdminOptions(_ context.Context, _ string, projectID int64) (api.DepartmentAdminOptions, error) {
	f.lastAdminProjectID = projectID
	if options, ok := f.departmentOptionsByProject[projectID]; ok {
		return options, nil
	}
	return f.departmentOptions, nil
}
func (f *fakeAPI) RoleAdminOptions(_ context.Context, _ string, projectID int64) (api.RoleAdminOptions, error) {
	f.lastAdminProjectID = projectID
	if options, ok := f.roleOptionsByProject[projectID]; ok {
		return options, nil
	}
	return f.roleOptions, nil
}
func (f *fakeAPI) RolePolicy(_ context.Context, _ string, projectID, roleID int64) (api.RolePolicyDetail, error) {
	f.lastAdminProjectID, f.lastAdminID = projectID, roleID
	return f.rolePolicies[roleID], nil
}
func (f *fakeAPI) ProjectMenuAdminOptions(_ context.Context, _ string, projectID int64) (api.ProjectMenuAdminOptions, error) {
	if options, ok := f.projectMenuOptions[projectID]; ok {
		return options, nil
	}
	return api.ProjectMenuAdminOptions{}, nil
}
func (f *fakeAPI) CreateProjectMenu(_ context.Context, _ string, projectID int64, menu api.ProjectMenu) (api.ProjectMenu, error) {
	f.projectMenuCreateCalls++
	f.lastAdminProjectID, f.lastProjectMenu = projectID, menu
	menu.ID = 99
	return menu, nil
}
func (f *fakeAPI) UpdateProjectMenu(_ context.Context, _ string, projectID int64, menu api.ProjectMenu) error {
	f.projectMenuUpdateCalls++
	f.lastAdminProjectID, f.lastProjectMenu = projectID, menu
	return nil
}
func (f *fakeAPI) DeleteProjectMenu(_ context.Context, _ string, projectID, menuID int64) error {
	f.projectMenuDeleteCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, menuID
	return nil
}
func (f *fakeAPI) BusinessApplicationAdminOptions(context.Context, string, int64) (api.BusinessApplicationAdminOptions, error) {
	return f.applicationOptions, nil
}
func (f *fakeAPI) CreateBusinessApplication(_ context.Context, _ string, projectID int64, application api.BusinessApplication) (api.BusinessApplication, error) {
	f.applicationCreateCalls++
	f.lastAdminProjectID, f.lastApplication = projectID, application
	application.ID = 99
	return application, nil
}
func (f *fakeAPI) UpdateBusinessApplication(_ context.Context, _ string, projectID int64, application api.BusinessApplication) (api.BusinessApplication, error) {
	f.applicationUpdateCalls++
	f.lastAdminProjectID, f.lastApplication = projectID, application
	return application, nil
}
func (f *fakeAPI) DeleteBusinessApplication(_ context.Context, _ string, projectID, applicationID int64) error {
	f.applicationDeleteCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, applicationID
	return nil
}
func (f *fakeAPI) BusinessApplicationCatalog(context.Context, string, int64, string) ([]api.BusinessApplicationCatalogItem, error) {
	return f.applicationCatalog, nil
}
func (f *fakeAPI) CopyBusinessApplication(_ context.Context, _ string, projectID int64, input api.BusinessApplicationCopyInput) (api.BusinessApplication, error) {
	f.applicationCopyCalls++
	f.lastAdminProjectID, f.lastApplicationCopy = projectID, input
	return input.Application, nil
}
func (f *fakeAPI) ListBusinessApplicationMenus(_ context.Context, _ string, projectID, applicationID int64) ([]api.BusinessApplicationMenu, error) {
	f.lastAdminProjectID, f.lastAdminID = projectID, applicationID
	for _, application := range f.applicationOptions.Applications {
		if application.ID == applicationID {
			return application.Menus, nil
		}
	}
	return nil, nil
}
func (f *fakeAPI) CreateBusinessApplicationMenu(_ context.Context, _ string, projectID, applicationID int64, menu api.BusinessApplicationMenu) (api.BusinessApplicationMenu, error) {
	f.applicationMenuCreateCalls++
	f.lastAdminProjectID, f.lastAdminID, f.lastApplicationMenu = projectID, applicationID, menu
	menu.ID, menu.Version = 99, 1
	return menu, nil
}
func (f *fakeAPI) UpdateBusinessApplicationMenu(_ context.Context, _ string, projectID, applicationID int64, menu api.BusinessApplicationMenu) (api.BusinessApplicationMenu, error) {
	f.applicationMenuUpdateCalls++
	f.lastAdminProjectID, f.lastAdminID, f.lastApplicationMenu = projectID, applicationID, menu
	return menu, nil
}
func (f *fakeAPI) DeleteBusinessApplicationMenu(_ context.Context, _ string, projectID, applicationID, menuID int64) error {
	f.applicationMenuDeleteCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, applicationID
	f.lastApplicationMenu = api.BusinessApplicationMenu{ID: menuID}
	_ = menuID
	return nil
}
func (f *fakeAPI) ReorderBusinessApplicationMenus(_ context.Context, _ string, projectID, applicationID int64, input api.BusinessApplicationMenuReorderInput) error {
	f.applicationMenuReorderCalls++
	f.lastAdminProjectID, f.lastAdminID, f.lastApplicationMenuReorder = projectID, applicationID, input
	return nil
}
func (f *fakeAPI) CreateAdminRow(_ context.Context, _ string, resource string, values map[string]string) error {
	f.adminCreateCalls++
	f.lastAdminResource, f.lastAdminValues = resource, values
	return nil
}
func (f *fakeAPI) UpdateAdminRow(_ context.Context, _ string, resource string, id int64, values map[string]string) error {
	f.adminUpdateCalls++
	f.lastAdminResource, f.lastAdminID, f.lastAdminValues = resource, id, values
	return nil
}
func (f *fakeAPI) DeleteAdminRow(_ context.Context, _ string, resource string, id, projectID int64) error {
	f.adminDeleteCalls++
	f.lastAdminResource, f.lastAdminID, f.lastAdminProjectID = resource, id, projectID
	return nil
}
func (f *fakeAPI) ListKnowledgeDictionary(_ context.Context, _ string, resource string, projectID int64, query api.KnowledgeDictionaryQuery) (api.KnowledgeDictionaryPage, error) {
	f.lastDictionaryResource, f.lastDictionaryQuery, f.lastAdminProjectID = resource, query, projectID
	if byProject, ok := f.dictionaries[resource]; ok {
		if page, exists := byProject[projectID]; exists {
			return page, nil
		}
	}
	return api.KnowledgeDictionaryPage{}, nil
}
func (f *fakeAPI) CreateKnowledgeDictionaryEntry(_ context.Context, _ string, resource string, projectID int64, input api.KnowledgeDictionaryMutation) (api.KnowledgeDictionaryEntry, error) {
	f.dictionaryCreateCalls++
	f.lastDictionaryResource, f.lastAdminProjectID, f.lastDictionaryMutation = resource, projectID, input
	return api.KnowledgeDictionaryEntry{ID: 99, ProjectID: projectID, Code: input.Code, Name: input.Name, Version: 1}, nil
}
func (f *fakeAPI) UpdateKnowledgeDictionaryEntry(_ context.Context, _ string, resource string, projectID, entryID int64, input api.KnowledgeDictionaryMutation) (api.KnowledgeDictionaryEntry, error) {
	f.dictionaryUpdateCalls++
	f.lastDictionaryResource, f.lastAdminProjectID, f.lastAdminID, f.lastDictionaryMutation = resource, projectID, entryID, input
	return api.KnowledgeDictionaryEntry{ID: entryID, ProjectID: projectID, Code: input.Code, Name: input.Name, Version: input.Version + 1}, nil
}
func (f *fakeAPI) DeleteKnowledgeDictionaryEntry(_ context.Context, _ string, resource string, projectID, entryID int64) error {
	f.dictionaryDeleteCalls++
	f.lastDictionaryResource, f.lastAdminProjectID, f.lastAdminID = resource, projectID, entryID
	return nil
}
func (f *fakeAPI) ImportKnowledgeDictionary(_ context.Context, _ string, resource string, projectID int64, filename string, _ []byte) (api.KnowledgeDictionaryImportResult, error) {
	f.dictionaryImportCalls++
	f.lastDictionaryResource, f.lastAdminProjectID, f.lastDictionaryImportName = resource, projectID, filename
	return api.KnowledgeDictionaryImportResult{OptionCount: 2}, nil
}
func (f *fakeAPI) ExportKnowledgeDictionary(_ context.Context, _ string, resource string, projectID int64) (string, []byte, error) {
	f.dictionaryExportCalls++
	f.lastDictionaryResource, f.lastAdminProjectID = resource, projectID
	if len(f.exportedDictionary) > 0 {
		return resource + ".xlsx", f.exportedDictionary, nil
	}
	return resource + ".xlsx", []byte("xlsx"), nil
}

func (f *fakeAPI) KnowledgeBaseWorkspace(_ context.Context, _ string, projectID, departmentID int64) (api.KnowledgeBaseWorkspace, error) {
	f.lastAdminProjectID = projectID
	workspace := f.knowledgeWorkspaces[projectID]
	if departmentID > 0 && f.knowledgeGrants[projectID] != nil {
		if grants, ok := f.knowledgeGrants[projectID][departmentID]; ok {
			workspace.DepartmentID, workspace.KnowledgeBaseIDs = grants.DepartmentID, grants.KnowledgeBaseIDs
		}
	}
	return workspace, nil
}

func (f *fakeAPI) ListKnowledgeBaseLibraries(_ context.Context, _ string, projectID int64) (api.KnowledgeBaseWorkspace, error) {
	f.lastAdminProjectID = projectID
	return f.knowledgeWorkspaces[projectID], nil
}

func (f *fakeAPI) CreateKnowledgeBase(_ context.Context, _ string, projectID int64, input api.KnowledgeBase) (api.KnowledgeBase, error) {
	f.knowledgeCreateCalls++
	f.lastAdminProjectID = projectID
	f.lastKnowledgeBase = input
	input.ID = 11
	input.Version = 1
	return input, nil
}

func (f *fakeAPI) UpdateKnowledgeBase(_ context.Context, _ string, projectID int64, input api.KnowledgeBase) (api.KnowledgeBase, error) {
	f.knowledgeUpdateCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, input.ID
	f.lastKnowledgeBase = input
	input.Version++
	return input, nil
}

func (f *fakeAPI) DeleteKnowledgeBase(_ context.Context, _ string, projectID, knowledgeBaseID int64) error {
	f.knowledgeDeleteCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, knowledgeBaseID
	return nil
}

func (f *fakeAPI) ListKnowledgeBaseNodes(_ context.Context, _ string, projectID, knowledgeBaseID int64) (api.KnowledgeBaseNodes, error) {
	f.lastAdminProjectID, f.lastAdminID = projectID, knowledgeBaseID
	if f.knowledgeNodes[projectID] == nil {
		return api.KnowledgeBaseNodes{}, nil
	}
	return f.knowledgeNodes[projectID][knowledgeBaseID], nil
}

func (f *fakeAPI) CreateKnowledgeBaseNode(_ context.Context, _ string, projectID, knowledgeBaseID int64, input api.KnowledgeBaseNodeMutation) (api.KnowledgeBaseNode, error) {
	f.knowledgeNodeCreateCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, knowledgeBaseID
	f.lastKnowledgeNode = input
	return api.KnowledgeBaseNode{ID: 23, KnowledgeBaseID: knowledgeBaseID, Code: input.Code, Name: input.Name, ValueType: input.ValueType, Version: 1, Options: input.Options}, nil
}

func (f *fakeAPI) UpdateKnowledgeBaseNode(_ context.Context, _ string, projectID, knowledgeBaseID, nodeID int64, input api.KnowledgeBaseNodeMutation) (api.KnowledgeBaseNode, error) {
	f.knowledgeNodeUpdateCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, nodeID
	f.lastKnowledgeNode = input
	return api.KnowledgeBaseNode{ID: nodeID, KnowledgeBaseID: knowledgeBaseID, Code: input.Code, Name: input.Name, ValueType: input.ValueType, Version: input.Version + 1, Options: input.Options}, nil
}

func (f *fakeAPI) DeleteKnowledgeBaseNode(_ context.Context, _ string, projectID, _, nodeID int64) error {
	f.knowledgeNodeDeleteCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, nodeID
	return nil
}

func (f *fakeAPI) KnowledgeBaseDepartmentGrants(_ context.Context, _ string, projectID, departmentID int64) (api.KnowledgeBaseDepartmentGrants, error) {
	f.lastAdminProjectID = projectID
	if f.knowledgeGrants[projectID] == nil {
		return api.KnowledgeBaseDepartmentGrants{DepartmentID: departmentID}, nil
	}
	return f.knowledgeGrants[projectID][departmentID], nil
}

func (f *fakeAPI) SetKnowledgeBaseDepartmentGrants(_ context.Context, _ string, projectID, departmentID int64, knowledgeBaseIDs []int64) (api.KnowledgeBaseDepartmentGrants, error) {
	f.knowledgeGrantCalls++
	f.lastAdminProjectID = projectID
	f.lastKnowledgeGrantIDs = append([]int64(nil), knowledgeBaseIDs...)
	return api.KnowledgeBaseDepartmentGrants{DepartmentID: departmentID, KnowledgeBaseIDs: knowledgeBaseIDs}, nil
}

func (f *fakeAPI) ImportKnowledgeBase(_ context.Context, _ string, projectID, _, _ int64, filename string, _ []byte) (api.KnowledgeBaseImportResult, error) {
	f.knowledgeImportCalls++
	f.lastAdminProjectID = projectID
	f.lastKnowledgeImportName = filename
	return api.KnowledgeBaseImportResult{KnowledgeBaseID: 9, NodeID: 22, OptionCount: 2}, nil
}

func (f *fakeAPI) ExportKnowledgeBase(_ context.Context, _ string, projectID, knowledgeBaseID int64) (string, []byte, error) {
	f.knowledgeExportCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, knowledgeBaseID
	if f.exportedKnowledge == nil {
		return "知识库.xlsx", []byte("kb-bytes"), nil
	}
	return "知识库.xlsx", f.exportedKnowledge, nil
}

func (f *fakeAPI) ExportKnowledgeBaseNodeOptions(_ context.Context, _ string, projectID, _, nodeID int64) (string, []byte, error) {
	f.knowledgeExportCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, nodeID
	if f.exportedKnowledge == nil {
		return "选项.xlsx", []byte("option-bytes"), nil
	}
	return "选项.xlsx", f.exportedKnowledge, nil
}

func (f *fakeAPI) ListPlatformFiles(_ context.Context, _ string, projectID int64, query api.PlatformFileQuery) (api.PlatformFilePage, error) {
	f.platformFileListCalls++
	f.lastAdminProjectID = projectID
	f.lastPlatformFileQuery = query
	return f.platformFilePages[projectID], nil
}

func (f *fakeAPI) CreatePlatformFileIntent(_ context.Context, _ string, projectID int64, input api.PlatformFileIntentInput) (api.PlatformFileIntent, error) {
	f.platformFileIntentCalls++
	f.lastAdminProjectID = projectID
	f.lastPlatformFileIntent = input
	return api.PlatformFileIntent{File: api.PlatformFile{ID: 21, ProjectID: projectID, OriginalName: input.FileName, Purpose: input.Purpose, Version: 1}, UploadToken: "upload-secret", UploadURL: "/content", CompleteURL: "/complete"}, nil
}

func (f *fakeAPI) UploadPlatformFileContent(_ context.Context, _, uploadToken string, projectID, fileID int64, _ io.Reader, _ int64) (api.PlatformFile, error) {
	f.platformFileUploadCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, fileID
	f.lastPlatformFileToken = uploadToken
	return api.PlatformFile{ID: fileID, ProjectID: projectID, Status: "UPLOAD_PENDING", Version: 1}, nil
}

func (f *fakeAPI) CompletePlatformFile(_ context.Context, _, uploadToken string, projectID, fileID int64, checksum string) (api.PlatformFile, error) {
	f.platformFileCompleteCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, fileID
	f.lastPlatformFileToken = uploadToken
	f.lastPlatformFileChecksum = checksum
	return api.PlatformFile{ID: fileID, ProjectID: projectID, Status: "AVAILABLE", Version: 2, SHA256: checksum}, nil
}

func (f *fakeAPI) DownloadPlatformFile(_ context.Context, _ string, projectID, fileID int64) (string, []byte, error) {
	f.platformFileDownloadCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, fileID
	if f.exportedPlatformFile == nil {
		return "file.bin", []byte("file-bytes"), nil
	}
	return "file.bin", f.exportedPlatformFile, nil
}

func (f *fakeAPI) QuarantinePlatformFile(_ context.Context, _ string, projectID, fileID, version int64) (api.PlatformFile, error) {
	f.platformFileQuarantineCalls++
	f.lastAdminProjectID, f.lastAdminID = projectID, fileID
	f.lastPlatformFileVersion = version
	return api.PlatformFile{ID: fileID, ProjectID: projectID, Status: "QUARANTINED", Version: version + 1}, nil
}

func (f *fakeAPI) Notifications(context.Context, string, bool, string) (api.NotificationPage, error) {
	return f.notifications, nil
}
func (f *fakeAPI) SubscribeNotifications(ctx context.Context, _ string, callback func(api.NotificationSummary)) error {
	f.subscribeCalls.Add(1)
	for _, summary := range f.summaries {
		callback(summary)
	}
	<-ctx.Done()
	return ctx.Err()
}
func (f *fakeAPI) MarkNotificationRead(context.Context, string, int64) error {
	f.readCalls++
	return nil
}
func (f *fakeAPI) MarkAllNotificationsRead(context.Context, string) error {
	f.readAllCalls++
	return nil
}
func (f *fakeAPI) UpdateProfile(_ context.Context, _ string, name, phone, email string) (api.User, error) {
	f.profileCalls++
	return api.User{RealName: name, Phone: phone, Email: email}, f.profileErr
}
func (f *fakeAPI) ChangePassword(context.Context, string, string, string) error {
	f.passwordCalls++
	return f.passwordErr
}
func (f *fakeAPI) ResolveURL(path string) (string, error) {
	return "https://platform.example" + path, nil
}
func (f *fakeAPI) Logout(context.Context, string) error { f.logoutCalls++; return nil }

type memorySecrets struct {
	mu    sync.Mutex
	value []byte
	err   error
}

func (s *memorySecrets) Get(string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.value...), s.err
}
func (s *memorySecrets) Set(_ string, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = append([]byte(nil), v...)
	return s.err
}
func (s *memorySecrets) Delete(string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = nil
	return nil
}

type memoryPrefs struct {
	username string
	theme    string
}

func (p *memoryPrefs) RememberedUsername() string           { return p.username }
func (p *memoryPrefs) SetRememberedUsername(v string) error { p.username = v; return nil }
func (p *memoryPrefs) ThemeMode() string                    { return p.theme }
func (p *memoryPrefs) SetThemeMode(v string) error          { p.theme = v; return nil }

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !condition() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !condition() {
		t.Fatal("等待异步状态更新超时")
	}
}

func TestLoginViewValidationAndPasswordVisibility(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{username: "admin"})
	a.async = func(fn func()) { fn() }
	a.showLogin("")
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("登录认证平台") || !tt.HasText("一处身份，") || !tt.HasText("记住账号") {
		t.Fatalf("登录关键文本缺失: %q", tt.Texts())
	}
	if err := tt.Click("登录平台"); err != nil {
		t.Fatal(err)
	}
	if a.errorMessage != "请输入工号和密码" {
		t.Fatalf("校验错误: %q", a.errorMessage)
	}
	if err := tt.Click("密码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret")
	if err := tt.Click("显示密码"); err != nil {
		t.Fatal(err)
	}
	if !a.showPassword {
		t.Fatal("密码显隐未切换")
	}
}

func TestGlobalLoadingOverlayShowsOnLoginAndRestore(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.pending = true
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("正在恢复安全登录状态…") {
		t.Fatalf("恢复登录时应显示加载提示: %q", tt.Texts())
	}

	a.showLogin("")
	a.pending = true
	tt = ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("正在登录…") || !tt.HasText("登录认证平台") {
		t.Fatalf("登录等待时应显示全局加载遮罩: %q", tt.Texts())
	}
	if err := tt.Click("登录平台"); err == nil {
		t.Fatal("登录加载遮罩应挡住底层登录按钮")
	}
	a.pending = false
	tt.Frame()
	if tt.HasText("正在登录…") {
		t.Fatalf("结束后应关闭全局加载遮罩: %q", tt.Texts())
	}
}

func TestLoginSuccessPersistsTokenAndShowsWorkbench(t *testing.T) {
	service := &fakeAPI{
		login:    api.LoginData{AccessToken: "token", User: api.User{ID: 1, RealName: "管理员", EmployeeNo: "A001"}},
		projects: []api.Project{{ID: 2, Name: "急诊系统", Enabled: true}},
	}
	secrets, prefs := &memorySecrets{}, &memoryPrefs{}
	a := newApp(service, secrets, prefs)
	a.async = func(fn func()) { fn() }
	a.showLogin("")
	a.username, a.password, a.remember, a.verified = "A001", "secret", true, true
	a.submitLogin()
	eventually(t, func() bool { return a.screen == screenWorkbench })
	if string(secrets.value) != "token" || prefs.username != "A001" || a.password != "" {
		t.Fatalf("登录持久化状态错误: token=%q prefs=%q password=%q", secrets.value, prefs.username, a.password)
	}
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("急诊系统") || !tt.HasText("认证服务在线") || !tt.HasText("管理员") {
		t.Fatalf("工作台关键文本缺失: %q", tt.Texts())
	}
}

func TestNotificationStreamStartsUpdatesAndStops(t *testing.T) {
	service := &fakeAPI{summaries: []api.NotificationSummary{{UnreadTotal: 4, CriticalUnread: 1}}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	updates := make(chan func(), 8)
	a.update = func(fn func()) { updates <- fn }
	a.watch = func(fn func()) { go fn() }
	a.showWorkbench("token", api.User{RealName: "管理员"}, nil, nil)
	deadline := time.After(time.Second)
	for a.notificationPage.UnreadTotal != 4 {
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatal("实时摘要更新超时")
		}
	}
	if a.notificationStatus != "实时通知已连接" || service.subscribeCalls.Load() != 1 {
		t.Fatalf("实时状态错误: %q calls=%d", a.notificationStatus, service.subscribeCalls.Load())
	}
	a.showLogin("")
	if a.notificationCancel != nil || a.notificationStatus != "" {
		t.Fatalf("通知订阅未停止: cancel=%v status=%q", a.notificationCancel != nil, a.notificationStatus)
	}
}

func TestNotificationCenterLoadsAndMarksRead(t *testing.T) {
	service := &fakeAPI{notifications: api.NotificationPage{Rows: []api.Notification{{ID: 8, Category: "BED", Title: "新床位可用", Content: "急诊留观区", OccurredAt: "2026-11-13 18:40"}}, UnreadTotal: 1}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, nil)
	tt := ui.NewTester(a.view, 1024, 768)
	if err := tt.Click("消息中心"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.notificationOpen || !tt.HasText("新床位可用") || !tt.HasText("全部标为已读") {
		t.Fatalf("通知中心内容缺失: %q", tt.Texts())
	}
	if err := tt.Click("床位提醒：新床位可用"); err != nil {
		t.Fatal(err)
	}
	if service.readCalls != 1 {
		t.Fatalf("单条已读调用次数: %d", service.readCalls)
	}
	if err := tt.Click("全部标为已读"); err != nil {
		t.Fatal(err)
	}
	if service.readAllCalls != 1 {
		t.Fatalf("全部已读调用次数: %d", service.readAllCalls)
	}
}

func TestNativeAdminLogsAndConfigForm(t *testing.T) {
	service := &fakeAPI{
		adminResources: []api.AdminResource{{Key: "configs", Label: "配置管理", Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}}, {Key: "logs", Label: "系统日志", ReadOnly: true, Permissions: api.AdminPermissions{Read: true}}},
		adminRows:      api.AdminRows{Rows: []map[string]any{{"config_id": float64(1), "config_name": "平台主题", "config_key": "theme", "config_value": "dark", "config_type": "Y"}}, Total: 1},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 1, GroupName: "系统设置", Name: "配置管理", Path: "/configs"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("平台主题") || !tt.HasText("新增配置") || !tt.HasText("共 1 条") {
		t.Fatalf("配置原生列表缺失: %q", tt.Texts())
	}
	if err := tt.Click("新增配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("保存配置") || !a.adminFormOpen {
		t.Fatalf("配置表单未打开: %q", tt.Texts())
	}
	a.configName, a.configKey, a.configValue = "新配置", "new.key", "value"
	a.submitConfig()
	if service.adminCreateCalls != 1 || a.adminFormOpen {
		t.Fatalf("配置创建失败: calls=%d open=%v", service.adminCreateCalls, a.adminFormOpen)
	}
	a.requestDelete("configs", 1, "平台主题")
	tt.Frame()
	if !tt.HasText("删除后无法恢复。确定删除“平台主题”吗？") {
		t.Fatalf("配置删除确认缺失: %q", tt.Texts())
	}
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || a.deleteConfirmOpen {
		t.Fatalf("配置删除失败: calls=%d open=%v", service.adminDeleteCalls, a.deleteConfirmOpen)
	}

	service.adminRows = api.AdminRows{Rows: []map[string]any{{"username": "admin", "module": "configs", "action": "update", "path": "/api/v1/admin/configs/1", "create_time": "2026-11-16 18:00"}}, Total: 1}
	a.openPlatformMenu(api.PortalMenu{ID: 2, GroupName: "系统设置", Name: "系统日志", Path: "/logs"})
	tt.Frame()
	if !tt.HasText("admin") || !tt.HasText("请求路径") || tt.HasText("新增配置") {
		t.Fatalf("日志只读列表错误: %q", tt.Texts())
	}
}

func TestNativeProjectManagementAndDeleteConfirmation(t *testing.T) {
	service := &fakeAPI{
		projects:       []api.Project{{ID: 7, Code: "PRJ-7", Name: "急诊系统", Description: "急诊业务", BaseURL: "https://er.example.com", Enabled: true}},
		adminResources: []api.AdminResource{{Key: "projects", Label: "项目管理", Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}}},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 9, GroupName: "项目资产", Name: "项目管理", Path: "/projects"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("急诊系统") || !tt.HasText("PRJ-7") || !tt.HasText("新增项目") || !tt.HasText("业务中心") {
		t.Fatalf("项目原生列表缺失: %q", tt.Texts())
	}
	if err := tt.Click("业务中心"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.applicationCenterOpen || !tt.HasText("业务中心配置 · 急诊系统") || !tt.HasText("当前项目暂无业务应用") {
		t.Fatalf("业务中心原生子页未打开: open=%v texts=%q", a.applicationCenterOpen, tt.Texts())
	}
	if err := tt.Click("返回项目列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新增项目"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("项目名称") || !tt.HasText("项目说明") || !tt.HasText("访问地址") || !tt.HasText("启用项目") || !tt.HasText("项目编码和系统标识由系统自动生成，无需填写。") {
		t.Fatalf("新增项目表单标签缺失: %q", tt.Texts())
	}
	a.projectName, a.projectBaseURL = "病历系统", "https://emr.example.com"
	a.submitProject()
	if service.projectCreateCalls != 1 || a.projectFormOpen {
		t.Fatalf("项目创建失败: calls=%d open=%v", service.projectCreateCalls, a.projectFormOpen)
	}
	a.requestDelete("projects", 7, "急诊系统")
	tt.Frame()
	if !tt.HasText("删除后无法恢复。确定删除“急诊系统”吗？") {
		t.Fatalf("删除确认缺失: %q", tt.Texts())
	}
	a.confirmDelete()
	if service.projectDeleteCalls != 1 || a.deleteConfirmOpen {
		t.Fatalf("项目删除失败: calls=%d open=%v", service.projectDeleteCalls, a.deleteConfirmOpen)
	}
}

func TestNativeCampusManagementAndProjectBinding(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 11, Name: "急诊系统"}, {ID: 22, Name: "病历系统"}},
		adminResources: []api.AdminResource{{
			Key: "campuses", Label: "院区配置",
			Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true},
		}},
		adminRows: api.AdminRows{Rows: []map[string]any{{
			"campus_id": float64(3), "code": "12345678", "name": "东院区", "description": "东区",
			"project_ids": "11", "project_count": float64(1), "project_names": "急诊系统", "enabled": true,
		}}, Total: 1},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 10, GroupName: "项目资产", Name: "院区配置", Path: "/campuses"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("东院区") || !tt.HasText("12345678") || !tt.HasText("新增院区") || !tt.HasText("急诊系统") {
		t.Fatalf("院区原生列表缺失: %q", tt.Texts())
	}
	a.openCampusForm(service.adminRows.Rows[0])
	tt.Frame()
	if !tt.HasText("绑定项目") || !tt.HasText("病历系统") || len(a.campusProjectChecks) != 2 || !a.campusProjectChecks[0] || a.campusProjectChecks[1] {
		t.Fatalf("院区项目绑定初始化错误: checks=%v texts=%q", a.campusProjectChecks, tt.Texts())
	}
	a.campusProjectChecks[1] = true
	a.submitCampus()
	if service.adminUpdateCalls != 1 || service.lastAdminResource != "campuses" || service.lastAdminID != 3 || service.lastAdminValues["projectIds"] != "11,22" || a.campusFormOpen {
		t.Fatalf("院区更新错误: calls=%d resource=%q id=%d values=%v open=%v", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID, service.lastAdminValues, a.campusFormOpen)
	}
	a.openCampusForm(nil)
	a.campusName = "西院区"
	a.submitCampus()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "campuses" {
		t.Fatalf("院区创建错误: calls=%d resource=%q", service.adminCreateCalls, service.lastAdminResource)
	}
	a.requestDelete("campuses", 3, "东院区")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "campuses" || service.lastAdminID != 3 {
		t.Fatalf("院区删除错误: calls=%d resource=%q id=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminID)
	}
}

func TestNativeUserManagementProjectScopeAndPasswordSemantics(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	userRow := map[string]any{
		"user_id": float64(31), "employee_no": "N001", "real_name": "张护士", "dept_id": float64(6),
		"dept_name": "急诊科", "role_ids": "9", "phonenumber": "13800138000", "email": "nurse@example.com", "status": "0",
	}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "users", Label: "用户与工号", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"users": {Rows: []map[string]any{userRow}, Total: 1},
		},
		userOptions: api.UserAdminOptions{
			Departments: []api.DepartmentOption{{ID: 6, Name: "急诊科", Status: "0"}, {ID: 7, Name: "停用科室", Status: "1"}},
			Roles:       []api.RoleOption{{ID: 9, Name: "护士", Key: "nurse", Status: "0"}, {ID: 10, Name: "医生", Key: "doctor", Status: "0"}},
			Permissions: permissions,
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 12, GroupName: "权限治理", Name: "用户与工号", Path: "/users"})
	if a.userProjectID != 2 || service.lastAdminProjectID != 2 {
		t.Fatalf("用户列表未按默认项目加载: selected=%d request=%d", a.userProjectID, service.lastAdminProjectID)
	}
	tt := ui.NewTester(a.view, 1280, 900)
	if !tt.HasText("急诊系统（ER）") || !tt.HasText("张护士") || !tt.HasText("急诊科") || !tt.HasText("新增用户") {
		t.Fatalf("用户原生列表缺失: %q", tt.Texts())
	}

	a.openUserForm(nil)
	a.userEmployeeNo, a.userRealName, a.userDepartment = "N002", "李护士", "急诊科（#6）"
	a.submitUser()
	if service.adminCreateCalls != 0 || a.adminError != "新增用户必须设置初始密码" {
		t.Fatalf("新增密码校验错误: calls=%d error=%q", service.adminCreateCalls, a.adminError)
	}
	a.userPassword = "initial-secret"
	a.userRoleChecks[0] = true
	a.userPhone, a.userEmail = "13900139000", "new@example.com"
	a.submitUser()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "users" || a.userFormOpen {
		t.Fatalf("用户创建失败: calls=%d resource=%q open=%v", service.adminCreateCalls, service.lastAdminResource, a.userFormOpen)
	}
	values := service.lastAdminValues
	if values["projectId"] != "2" || values["deptId"] != "6" || values["roleIds"] != "9" || values["password"] != "initial-secret" || values["employeeNo"] != "N002" {
		t.Fatalf("用户创建参数错误: %v", values)
	}

	a.openUserForm(userRow)
	if a.adminEditingID != 31 || a.userDepartment != "急诊科（#6）" || len(a.userRoleChecks) != 2 || !a.userRoleChecks[0] || a.userRoleChecks[1] {
		t.Fatalf("用户编辑初始化错误: id=%d department=%q roles=%v", a.adminEditingID, a.userDepartment, a.userRoleChecks)
	}
	a.userRoleChecks[1] = true
	a.userPassword = ""
	a.submitUser()
	if service.adminUpdateCalls != 1 || service.lastAdminValues["roleIds"] != "9,10" || service.lastAdminValues["password"] != "" {
		t.Fatalf("用户更新或空密码语义错误: calls=%d values=%v", service.adminUpdateCalls, service.lastAdminValues)
	}

	a.selectUserProject(3)
	if a.userProjectID != 3 || service.lastAdminProjectID != 3 || a.adminPage != 0 {
		t.Fatalf("用户项目切换错误: selected=%d request=%d page=%d", a.userProjectID, service.lastAdminProjectID, a.adminPage)
	}
	a.requestDelete("users", 31, "张护士（N001）")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "users" || service.lastAdminID != 31 || service.lastAdminProjectID != 3 {
		t.Fatalf("用户 scoped 删除错误: calls=%d resource=%q id=%d project=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminID, service.lastAdminProjectID)
	}
}

func TestNativeRolePolicyCRUDAndScopedPayload(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	role := api.RolePolicyRole{ID: 8, ProjectID: 2, ParentRoleID: 7, Name: "急诊护士", Key: "nurse", CanDelegate: true, DataScope: "DEPARTMENT", ValidFrom: "2026-01-01T08:00", ValidUntil: "2026-12-31T18:00", Status: "0"}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "roles", Label: "角色权限", Permissions: permissions}},
		roleOptions: api.RoleAdminOptions{
			ManageableRoles:   []api.RolePolicyRole{role},
			ParentRoles:       []api.RolePolicyRole{{ID: 7, Name: "护理主管", Key: "manager"}},
			MenuTree:          []api.RoleMenuOption{{Menu: api.RoleMenu{ID: 1, Name: "急诊工作台", MenuType: "M"}, Grantable: true, AvailableMask: 3, Children: []api.RoleMenuOption{{Menu: api.RoleMenu{ID: 2, ParentID: 1, Name: "患者列表", MenuType: "C"}, Grantable: true, AvailableMask: 5}}}},
			Departments:       []api.RoleDepartmentOption{{Department: api.DepartmentOption{ID: 1, Name: "全院"}, Available: false, Children: []api.RoleDepartmentOption{{Department: api.DepartmentOption{ID: 6, ParentID: 1, Name: "急诊科"}, Available: true}}}},
			AllowedDataScopes: []string{"ALL", "DEPARTMENT_TREE", "DEPARTMENT", "CUSTOM", "SELF"},
			Permissions:       permissions,
		},
		rolePolicies: map[int64]api.RolePolicyDetail{8: {Role: role, MenuGrants: []api.RoleMenuGrant{{MenuID: 1, PermissionMask: 0}, {MenuID: 2, PermissionMask: 5}}, DepartmentIDs: []int64{6}}},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{GroupName: "权限治理", Name: "角色权限", Path: "/roles"})
	if a.roleProjectID != 2 || service.lastAdminProjectID != 2 {
		t.Fatalf("角色列表未按默认项目加载: project=%d request=%d", a.roleProjectID, service.lastAdminProjectID)
	}
	tt := ui.NewTester(a.view, 1400, 1000)
	if !tt.HasText("急诊护士") || !tt.HasText("本部门") || !tt.HasText("新增角色") {
		t.Fatalf("角色原生列表缺失: %q", tt.Texts())
	}
	a.openRoleForm(8)
	if a.adminEditingID != 8 || a.roleParent != "护理主管（manager / #7）" || !a.roleCanDelegate || !a.roleMenuSelected[0] || a.roleMenuChecks[0][0] || !a.roleMenuSelected[1] || !a.roleMenuChecks[1][0] || !a.roleMenuChecks[1][2] || !a.roleDepartmentChecks[1] {
		t.Fatalf("角色策略初始化错误: edit=%d parent=%q menu=%v departments=%v", a.adminEditingID, a.roleParent, a.roleMenuChecks, a.roleDepartmentChecks)
	}
	a.roleName, a.roleRemark = "急诊护理", "夜班权限"
	a.submitRole()
	if service.adminUpdateCalls != 1 || service.lastAdminResource != "roles" || service.lastAdminID != 8 {
		t.Fatalf("角色更新错误: calls=%d resource=%q id=%d", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID)
	}
	values := service.lastAdminValues
	if values["projectId"] != "2" || values["parentRoleId"] != "7" || values["dataScope"] != "DEPARTMENT" || values["menuGrants"] != "1|0,2|5" || values["departmentIds"] != "6" || values["validUntil"] != "2026-12-31T18:00" {
		t.Fatalf("角色策略 payload 错误: %v", values)
	}
	a.openRoleForm(0)
	a.roleName, a.roleParent = "留观护士", "护理主管（manager / #7）"
	a.roleMenuSelected[0] = true
	a.roleDataScope = "自定义部门"
	a.roleDepartmentChecks[1] = true
	customForm := ui.NewTester(a.view, 1400, 1000)
	if !customForm.HasText("部门范围") || !customForm.HasText("急诊科") {
		t.Fatalf("自定义部门范围未显示部门选择器: %q", customForm.Texts())
	}
	a.submitRole()
	if service.adminCreateCalls != 1 || service.lastAdminValues["dataScope"] != "CUSTOM" || service.lastAdminValues["departmentIds"] != "6" {
		t.Fatalf("角色创建或自定义部门范围语义错误: calls=%d values=%v", service.adminCreateCalls, service.lastAdminValues)
	}
	a.requestDelete("roles", 8, "急诊护士")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "roles" || service.lastAdminProjectID != 2 {
		t.Fatalf("角色 scoped 删除错误: calls=%d resource=%q project=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminProjectID)
	}
}

func TestRoleDataScopeRoundTripsWithoutDowngrade(t *testing.T) {
	for value, label := range map[string]string{"ALL": "全部数据", "DEPARTMENT_TREE": "部门及下级", "DEPARTMENT": "本部门", "CUSTOM": "自定义部门", "SELF": "仅本人"} {
		if got := roleDataScopeLabel(value); got != label {
			t.Fatalf("数据范围 %s 标签错误: %s", value, got)
		}
		if got := roleDataScopeValue(label); got != value {
			t.Fatalf("数据范围 %s 被降级为 %s", value, got)
		}
	}
}

func TestRoleProjectSwitchDiscardsStalePolicy(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "roles", Permissions: permissions}},
		roleOptionsByProject: map[int64]api.RoleAdminOptions{
			2: {ManageableRoles: []api.RolePolicyRole{{ID: 8, Name: "急诊护士"}}, Permissions: permissions},
			3: {ManageableRoles: []api.RolePolicyRole{{ID: 9, Name: "病案员"}}, Permissions: permissions},
		},
		rolePolicies: map[int64]api.RolePolicyDetail{8: {Role: api.RolePolicyRole{ID: 8, Name: "旧策略"}}},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "角色权限", Path: "/roles"})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openRoleForm(8)
	a.selectRoleProject(3)
	queued[1]()
	queued[0]()
	if a.roleProjectID != 3 || a.roleFormOpen || a.adminEditingID != 0 || len(a.roleOptions.ManageableRoles) != 1 || a.roleOptions.ManageableRoles[0].Name != "病案员" {
		t.Fatalf("旧角色策略污染新项目: project=%d form=%v edit=%d options=%#v", a.roleProjectID, a.roleFormOpen, a.adminEditingID, a.roleOptions)
	}
}

func TestOpeningNewRoleFormDiscardsStaleEditPolicy(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}},
		adminResources: []api.AdminResource{{Key: "roles", Permissions: permissions}},
		roleOptions:    api.RoleAdminOptions{ManageableRoles: []api.RolePolicyRole{{ID: 8, Name: "急诊护士"}}, Permissions: permissions},
		rolePolicies:   map[int64]api.RolePolicyDetail{8: {Role: api.RolePolicyRole{ID: 8, Name: "旧编辑策略"}}},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "角色权限", Path: "/roles"})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openRoleForm(8)
	a.openRoleForm(0)
	a.roleName = "新建角色"
	queued[0]()
	if !a.roleFormOpen || a.adminEditingID != 0 || a.roleName != "新建角色" {
		t.Fatalf("旧编辑策略污染新建表单: open=%v edit=%d name=%q", a.roleFormOpen, a.adminEditingID, a.roleName)
	}
}

func TestRoleProjectSwitchDiscardsStaleMutationAndClosesDeleteConfirm(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "roles", Permissions: permissions}},
		roleOptionsByProject: map[int64]api.RoleAdminOptions{
			2: {ManageableRoles: []api.RolePolicyRole{{ID: 8, Name: "急诊护士"}}, Permissions: permissions},
			3: {ManageableRoles: []api.RolePolicyRole{{ID: 9, Name: "病案员"}}, Permissions: permissions},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "角色权限", Path: "/roles"})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }

	a.requestDelete("roles", 8, "急诊护士")
	a.selectRoleProject(3)
	if a.deleteConfirmOpen {
		t.Fatal("角色项目切换后仍显示旧项目删除确认")
	}
	queued[0]()
	queued = queued[:0]

	a.openRoleForm(0)
	a.roleName = "病案审核员"
	a.submitRole()
	a.selectRoleProject(2)
	if len(queued) != 2 {
		t.Fatalf("异步任务数量错误: %d", len(queued))
	}
	queued[1]()
	a.openRoleForm(0)
	a.roleName = "新项目表单"
	queued[0]()
	if a.roleProjectID != 2 || !a.roleFormOpen || a.roleName != "新项目表单" || a.adminError != "" || len(a.roleOptions.ManageableRoles) != 1 || a.roleOptions.ManageableRoles[0].Name != "急诊护士" {
		t.Fatalf("旧角色 mutation 回调污染新项目: project=%d form=%v name=%q error=%q options=%#v", a.roleProjectID, a.roleFormOpen, a.roleName, a.adminError, a.roleOptions)
	}
}

func TestNativeDepartmentTreeCRUDAndProjectScope(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	rows := []map[string]any{
		{"dept_id": float64(2), "parent_id": float64(1), "dept_name": "急诊中心", "order_num": float64(2), "status": "0"},
		{"dept_id": float64(3), "parent_id": float64(2), "dept_name": "急诊科", "order_num": float64(1), "status": "0"},
	}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "departments", Label: "部门管理", Permissions: permissions}},
		adminRows:      api.AdminRows{Rows: rows, Total: 2},
		departmentOptions: api.DepartmentAdminOptions{
			Departments: []api.DepartmentOption{
				{ID: 3, ProjectID: 2, ParentID: 2, Name: "急诊科", Order: 1, Status: "0"},
				{ID: 1, ProjectID: 2, Name: "全院", Order: 1, Status: "0"},
				{ID: 2, ProjectID: 2, ParentID: 1, Name: "急诊中心", Order: 2, Status: "0"},
			},
			Permissions: permissions,
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{GroupName: "权限治理", Name: "部门管理", Path: "/departments"})
	if a.departmentProjectID != 2 || service.lastAdminProjectID != 2 {
		t.Fatalf("部门列表未按默认项目加载: selected=%d request=%d", a.departmentProjectID, service.lastAdminProjectID)
	}
	nodes := buildDepartmentTree(a.departmentOptions.Departments, a.adminRows, "急诊科")
	if len(nodes) != 3 || nodes[0].Department.Name != "全院" || nodes[0].Manageable || nodes[1].Depth != 1 || !nodes[2].Manageable || nodes[2].Depth != 2 {
		t.Fatalf("乱序部门未生成三级树或搜索未保留祖先: %#v", nodes)
	}
	tt := ui.NewTester(a.view, 1280, 900)
	if !tt.HasText("全院") || !tt.HasText("└ 急诊中心") || !tt.HasText("　　└ 急诊科") || !tt.HasText("仅路径可见") || !tt.HasText("新增部门") {
		t.Fatalf("部门原生树缺失: %q", tt.Texts())
	}

	a.openDepartmentForm(nil)
	a.departmentName, a.departmentParent, a.departmentOrder = "留观区", "　急诊中心（#2）", "4"
	a.submitDepartment()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "departments" || service.lastAdminValues["projectId"] != "2" || service.lastAdminValues["parentId"] != "2" || service.lastAdminValues["orderNum"] != "4" {
		t.Fatalf("部门创建参数错误: calls=%d resource=%q values=%v", service.adminCreateCalls, service.lastAdminResource, service.lastAdminValues)
	}
	a.openDepartmentForm(rows[1])
	a.departmentName = "急诊诊区"
	a.submitDepartment()
	if service.adminUpdateCalls != 1 || service.lastAdminID != 3 || service.lastAdminValues["deptName"] != "急诊诊区" || service.lastAdminValues["parentId"] != "2" {
		t.Fatalf("部门更新错误: calls=%d id=%d values=%v", service.adminUpdateCalls, service.lastAdminID, service.lastAdminValues)
	}
	a.selectDepartmentProject(3)
	a.requestDelete("departments", 3, "急诊科")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "departments" || service.lastAdminProjectID != 3 {
		t.Fatalf("部门 scoped 删除错误: calls=%d resource=%q project=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminProjectID)
	}
}

func TestDepartmentProjectAsyncResultsKeepLatestSelection(t *testing.T) {
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "departments", Permissions: api.AdminPermissions{Read: true}}},
		adminRowsByProject: map[int64]api.AdminRows{
			2: {Rows: []map[string]any{{"dept_id": float64(2), "dept_name": "急诊科"}}, Total: 1},
			3: {Rows: []map[string]any{{"dept_id": float64(3), "dept_name": "病案科"}}, Total: 1},
		},
		departmentOptionsByProject: map[int64]api.DepartmentAdminOptions{
			2: {Departments: []api.DepartmentOption{{ID: 2, ProjectID: 2, Name: "急诊科"}}},
			3: {Departments: []api.DepartmentOption{{ID: 3, ProjectID: 3, Name: "病案科"}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "部门管理", Path: "/departments"})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.selectDepartmentProject(3)
	a.selectDepartmentProject(2)
	queued[1]()
	queued[0]()
	if a.departmentProjectID != 2 || len(a.adminRows) != 1 || a.adminRows[0]["dept_name"] != "急诊科" || a.departmentOptions.Departments[0].Name != "急诊科" {
		t.Fatalf("旧部门项目结果覆盖最新选择: project=%d rows=%#v options=%#v", a.departmentProjectID, a.adminRows, a.departmentOptions)
	}
}

func TestDepartmentMutationCallbackDoesNotPolluteNewProject(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	service := &fakeAPI{
		projects:           []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources:     []api.AdminResource{{Key: "departments", Permissions: permissions}},
		adminRowsByProject: map[int64]api.AdminRows{3: {Rows: []map[string]any{{"dept_id": float64(30), "dept_name": "病案科"}}, Total: 1}},
		departmentOptionsByProject: map[int64]api.DepartmentAdminOptions{
			2: {Departments: []api.DepartmentOption{{ID: 2, ProjectID: 2, Name: "急诊科"}}, Permissions: permissions},
			3: {Departments: []api.DepartmentOption{{ID: 30, ProjectID: 3, Name: "病案科"}}, Permissions: permissions},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "部门管理", Path: "/departments"})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openDepartmentForm(nil)
	a.departmentName, a.departmentParent, a.departmentOrder = "留观区", "急诊科（#2）", "1"
	a.submitDepartment()
	a.selectDepartmentProject(3)
	if len(queued) != 2 {
		t.Fatalf("预期部门提交和项目加载两个任务，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.departmentProjectID != 3 || len(a.adminRows) != 1 || a.adminRows[0]["dept_name"] != "病案科" || a.departmentFormOpen || a.adminEditingID != 0 || a.adminError != "" {
		t.Fatalf("旧部门提交回调污染新项目或旧表单未关闭: project=%d rows=%#v form=%v edit=%d error=%q", a.departmentProjectID, a.adminRows, a.departmentFormOpen, a.adminEditingID, a.adminError)
	}
}

func TestAdminAsyncResultsDoNotOverwriteNewerMenu(t *testing.T) {
	service := &fakeAPI{
		adminResources: []api.AdminResource{
			{Key: "users", Permissions: api.AdminPermissions{Read: true}},
			{Key: "configs", Permissions: api.AdminPermissions{Read: true}},
		},
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}},
		adminRowsByResource: map[string]api.AdminRows{
			"users":   {Rows: []map[string]any{{"user_id": float64(31), "real_name": "旧用户结果"}}, Total: 1},
			"configs": {Rows: []map[string]any{{"config_id": float64(8), "config_name": "新配置结果"}}, Total: 1},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})
	a.openPlatformMenu(api.PortalMenu{Name: "配置管理", Path: "/configs"})
	if len(queued) != 2 {
		t.Fatalf("预期两个待执行加载，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.activeMenu.Path != "/configs" || len(a.adminRows) != 1 || a.adminRows[0]["config_name"] != "新配置结果" || a.adminRows[0]["real_name"] != nil {
		t.Fatalf("旧菜单异步结果覆盖了当前页面: menu=%q rows=%#v", a.activeMenu.Path, a.adminRows)
	}
}

func TestAdminMutationCallbacksDoNotPolluteNewerPage(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}},
		adminResources: []api.AdminResource{{Key: "users", Permissions: permissions}, {Key: "configs", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"configs": {Rows: []map[string]any{{"config_id": float64(8), "config_name": "当前配置"}}, Total: 1},
		},
		userOptions: api.UserAdminOptions{
			Departments: []api.DepartmentOption{{ID: 6, Name: "急诊科"}},
			Roles:       []api.RoleOption{{ID: 9, Name: "护士"}},
			Permissions: permissions,
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})

	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openUserForm(nil)
	a.userEmployeeNo, a.userRealName, a.userDepartment, a.userPassword = "N002", "李护士", "急诊科（#6）", "initial-secret"
	a.userRoleChecks[0] = true
	a.submitUser()
	a.openPlatformMenu(api.PortalMenu{Name: "配置管理", Path: "/configs"})
	if len(queued) != 2 {
		t.Fatalf("预期用户提交和配置加载各一个异步任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.activeMenu.Path != "/configs" || !a.userFormOpen || a.adminError != "" {
		t.Fatalf("旧用户提交回调污染了新页面: menu=%q form=%v error=%q", a.activeMenu.Path, a.userFormOpen, a.adminError)
	}
	queued[1]()
	if len(a.adminRows) != 1 || a.adminRows[0]["config_name"] != "当前配置" {
		t.Fatalf("新页面未保持配置结果: %#v", a.adminRows)
	}

	queued = nil
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})
	queued[0]()
	queued = nil
	a.requestDelete("users", 31, "张护士")
	a.confirmDelete()
	a.selectUserProject(2) // 同项目不触发加载；改用切页使旧删除回调失效。
	a.openPlatformMenu(api.PortalMenu{Name: "配置管理", Path: "/configs"})
	if len(queued) != 2 {
		t.Fatalf("预期用户删除和配置加载各一个异步任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.activeMenu.Path != "/configs" || !a.deleteConfirmOpen || a.adminError != "" {
		t.Fatalf("旧删除回调污染了新页面: menu=%q confirm=%v error=%q", a.activeMenu.Path, a.deleteConfirmOpen, a.adminError)
	}
}

func TestUserProjectAsyncResultsKeepLatestSelection(t *testing.T) {
	service := &fakeAPI{
		adminResources: []api.AdminResource{{Key: "users", Permissions: api.AdminPermissions{Read: true}}},
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminRowsByProject: map[int64]api.AdminRows{
			2: {Rows: []map[string]any{{"user_id": float64(2), "real_name": "急诊用户"}}, Total: 1},
			3: {Rows: []map[string]any{{"user_id": float64(3), "real_name": "病历用户"}}, Total: 1},
		},
		userOptionsByProject: map[int64]api.UserAdminOptions{
			2: {Departments: []api.DepartmentOption{{ID: 2, Name: "急诊科"}}},
			3: {Departments: []api.DepartmentOption{{ID: 3, Name: "病案科"}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})

	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.selectUserProject(3)
	a.selectUserProject(2)
	if len(queued) != 2 {
		t.Fatalf("预期两个项目加载，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.userProjectID != 2 || len(a.adminRows) != 1 || a.adminRows[0]["real_name"] != "急诊用户" || a.userOptions.Departments[0].Name != "急诊科" {
		t.Fatalf("旧项目异步结果覆盖了最新选择: project=%d rows=%#v options=%#v", a.userProjectID, a.adminRows, a.userOptions)
	}
}

func TestNativeDictionaryAndItemsCRUD(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	dictionaryRow := map[string]any{"dict_id": float64(5), "dict_name": "患者性别", "dict_type": "PATIENT_SEX", "status": "0", "remark": "通用"}
	itemRow := map[string]any{"dict_code": float64(8), "dict_sort": float64(1), "dict_label": "男", "dict_value": "M", "dict_type": "PATIENT_SEX", "status": "0"}
	service := &fakeAPI{
		adminResources: []api.AdminResource{{Key: "dictionaries", Label: "数据字典", Permissions: permissions}, {Key: "dictionary-items", Label: "字典数据", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"dictionaries":     {Rows: []map[string]any{dictionaryRow}, Total: 1},
			"dictionary-items": {Rows: []map[string]any{itemRow, {"dict_code": float64(9), "dict_label": "启用", "dict_value": "1", "dict_type": "STATUS", "status": "0"}}, Total: 2},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 11, GroupName: "系统设置", Name: "数据字典", Path: "/dictionaries"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("患者性别") || !tt.HasText("维护字典数据") || !tt.HasText("新增字典") {
		t.Fatalf("字典类型列表缺失: %q", tt.Texts())
	}

	a.openDictionaryForm("dictionaries", nil)
	a.dictionaryName, a.dictionaryType = "就诊状态", "VISIT_STATUS"
	a.submitDictionary()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "dictionaries" || service.lastAdminValues["dictName"] != "就诊状态" {
		t.Fatalf("字典创建错误: calls=%d resource=%q values=%v", service.adminCreateCalls, service.lastAdminResource, service.lastAdminValues)
	}
	a.openDictionaryForm("dictionaries", dictionaryRow)
	a.dictionaryName = "患者性别选项"
	a.submitDictionary()
	if service.adminUpdateCalls != 1 || service.lastAdminResource != "dictionaries" || service.lastAdminID != 5 {
		t.Fatalf("字典更新错误: calls=%d resource=%q id=%d", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID)
	}
	a.requestDelete("dictionaries", 5, "患者性别")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "dictionaries" {
		t.Fatalf("字典删除错误: calls=%d resource=%q", service.adminDeleteCalls, service.lastAdminResource)
	}

	a.openDictionaryItems("PATIENT_SEX")
	tt.Frame()
	if !tt.HasText("字典类型：PATIENT_SEX") || !tt.HasText("男") || tt.HasText("启用") || !tt.HasText("新增字典数据") || !tt.HasText("返回字典类型") {
		t.Fatalf("字典数据筛选列表错误: %q", tt.Texts())
	}
	a.openDictionaryForm("dictionary-items", nil)
	if a.dictionaryType != "PATIENT_SEX" {
		t.Fatalf("新增字典数据未继承类型: %q", a.dictionaryType)
	}
	a.dictionaryLabel, a.dictionaryValue, a.dictionarySort = "女", "F", "2"
	a.submitDictionary()
	if service.adminCreateCalls != 2 || service.lastAdminResource != "dictionary-items" || service.lastAdminValues["dictType"] != "PATIENT_SEX" {
		t.Fatalf("字典数据创建错误: calls=%d resource=%q values=%v", service.adminCreateCalls, service.lastAdminResource, service.lastAdminValues)
	}
	a.openDictionaryForm("dictionary-items", itemRow)
	a.dictionaryLabel = "男性"
	a.submitDictionary()
	if service.adminUpdateCalls != 2 || service.lastAdminResource != "dictionary-items" || service.lastAdminID != 8 {
		t.Fatalf("字典数据更新错误: calls=%d resource=%q id=%d", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID)
	}
	a.requestDelete("dictionary-items", 8, "男")
	a.confirmDelete()
	if service.adminDeleteCalls != 2 || service.lastAdminResource != "dictionary-items" || service.lastAdminID != 8 {
		t.Fatalf("字典数据删除错误: calls=%d resource=%q id=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminID)
	}
}

func TestAdminPagination(t *testing.T) {
	rows := make([]int, 23)
	for index := range rows {
		rows[index] = index + 1
	}
	page, pages := paginateAdminRows(rows, 1, 10)
	if pages != 3 || len(page) != 10 || page[0] != 11 || page[9] != 20 {
		t.Fatalf("分页错误: page=%v pages=%d", page, pages)
	}
	page, pages = paginateAdminRows(rows, 99, 10)
	if pages != 3 || len(page) != 3 || page[0] != 21 {
		t.Fatalf("尾页分页错误: page=%v pages=%d", page, pages)
	}
}

func TestBusinessApplicationCreateAndUpdatePayload(t *testing.T) {
	service := &fakeAPI{}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.activeMenu = api.PortalMenu{Path: "/projects"}
	a.applicationCenterOpen, a.applicationProjectID = true, 7
	a.openBusinessApplicationForm(nil)
	a.applicationKey, a.applicationName, a.applicationIcon = "nurse-workstation", "护士工作站", "user-filled"
	a.applicationColor, a.applicationSoftColor, a.applicationOrder, a.applicationDefaultPath = "#16856f", "#e8f6f2", "20", "/nurse/orders"
	a.submitBusinessApplication()
	eventually(t, func() bool { return service.applicationCreateCalls == 1 })
	if service.lastAdminProjectID != 7 || service.lastApplication.Color != "#16856F" || service.lastApplication.Order != 20 || !service.lastApplication.Enabled {
		t.Fatalf("应用创建 payload 错误: project=%d app=%#v", service.lastAdminProjectID, service.lastApplication)
	}

	application := api.BusinessApplication{ID: 8, ProjectID: 7, Key: "doctor", Name: "医生站", IconKey: "first-aid-kit", Color: "#2878D0", SoftColor: "#EAF3FC", Version: 3, Enabled: true}
	a.openBusinessApplicationForm(&application)
	a.applicationName = "医生工作站"
	a.submitBusinessApplication()
	eventually(t, func() bool { return service.applicationUpdateCalls == 1 })
	if service.lastApplication.ID != 8 || service.lastApplication.Key != "doctor" || service.lastApplication.Version != 3 || service.lastApplication.Name != "医生工作站" {
		t.Fatalf("应用更新 payload 错误: %#v", service.lastApplication)
	}
}

func TestBusinessApplicationDeleteAndCrossCampusCopy(t *testing.T) {
	catalog := []api.BusinessApplicationCatalogItem{
		{SourceProjectID: 9, SourceProjectName: "护理项目", SourceCampusName: "东院", Application: api.BusinessApplication{ID: 8, Key: "nursing", Name: "护理工作站", IconKey: "user-filled", Color: "#16856F", SoftColor: "#E8F6F2", Order: 20, Enabled: true, Version: 6}, MenuCount: 3},
		{SourceProjectID: 10, Application: api.BusinessApplication{ID: 10, Key: "existing", Name: "已存在"}, AlreadyAdded: true},
	}
	service := &fakeAPI{applicationCatalog: catalog}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.activeMenu = api.PortalMenu{Path: "/projects"}
	a.applicationCenterOpen, a.applicationProjectID = true, 7
	a.requestBusinessApplicationDelete(api.BusinessApplication{ID: 4, Name: "旧应用"})
	a.confirmBusinessApplicationDelete()
	eventually(t, func() bool { return service.applicationDeleteCalls == 1 })
	if service.lastAdminProjectID != 7 || service.lastAdminID != 4 || a.applicationDeleteOpen {
		t.Fatalf("应用删除错误: project=%d id=%d open=%v", service.lastAdminProjectID, service.lastAdminID, a.applicationDeleteOpen)
	}

	a.openBusinessApplicationCatalog()
	if len(a.applicationCatalog) != 2 {
		t.Fatalf("跨院区目录未加载: %#v", a.applicationCatalog)
	}
	a.selectBusinessApplicationCatalog(1)
	if a.applicationCatalogSelected != -1 {
		t.Fatal("已添加模板不得选择")
	}
	a.selectBusinessApplicationCatalog(0)
	if a.applicationKey != "nursing" || a.applicationName != "护理工作站" {
		t.Fatalf("模板未填入表单: key=%q name=%q", a.applicationKey, a.applicationName)
	}
	a.applicationKey, a.applicationName = "nursing-copy", "护理工作站副本"
	a.copyBusinessApplication()
	eventually(t, func() bool { return service.applicationCopyCalls == 1 })
	input := service.lastApplicationCopy
	if service.lastAdminProjectID != 7 || input.SourceProjectID != 9 || input.SourceApplicationID != 8 || input.SourceVersion != 6 || !input.CopyMenus || input.Application.Key != "nursing-copy" || input.Application.ID != 0 || input.Application.Version != 0 {
		t.Fatalf("跨院区复制 payload 错误: project=%d input=%#v", service.lastAdminProjectID, input)
	}
}

func TestBusinessApplicationCatalogOldLoadIsDiscardedAfterClose(t *testing.T) {
	service := &fakeAPI{applicationCatalog: []api.BusinessApplicationCatalogItem{{SourceProjectID: 9, Application: api.BusinessApplication{ID: 8, Name: "旧目录"}}}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.activeMenu = api.PortalMenu{Path: "/projects"}
	a.applicationCenterOpen, a.applicationProjectID = true, 7
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openBusinessApplicationCatalog()
	a.applicationCatalogOpen = false
	a.applicationGeneration++
	queued[0]()
	if len(a.applicationCatalog) != 0 {
		t.Fatalf("关闭后的旧目录结果不应回写: %#v", a.applicationCatalog)
	}
}

func TestBusinessApplicationOldLoadDoesNotReopenClosedCenter(t *testing.T) {
	service := &fakeAPI{applicationOptions: api.BusinessApplicationAdminOptions{Applications: []api.BusinessApplication{{ID: 1, Name: "旧结果"}}}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.activeMenu = api.PortalMenu{Path: "/projects"}
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openApplicationCenter(api.Project{ID: 7, Name: "急诊"})
	a.closeApplicationCenter()
	if len(queued) != 1 {
		t.Fatalf("预期一个加载任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.applicationCenterOpen || len(a.applicationOptions.Applications) != 0 {
		t.Fatalf("关闭后的旧加载结果不应回写: open=%v options=%#v", a.applicationCenterOpen, a.applicationOptions)
	}
}

func TestBusinessApplicationFormValidation(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.applicationCenterOpen, a.applicationProjectID = true, 7
	a.openBusinessApplicationForm(nil)
	a.applicationName, a.applicationKey, a.applicationIcon, a.applicationOrder = "应用", "demo", "icon", "10000"
	a.submitBusinessApplication()
	if !strings.Contains(a.applicationError, "9999") {
		t.Fatalf("非法排序应被拒绝: %q", a.applicationError)
	}
}

func TestProjectMenuCreateUpdateAndDeleteState(t *testing.T) {
	service := &fakeAPI{}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.activeMenu = api.PortalMenu{Path: "/project-menus"}
	a.menuProjectID = 7
	a.menuOptions = api.ProjectMenuAdminOptions{Menus: []api.ProjectMenu{{ID: 3, Name: "父菜单", MenuType: "M"}}}
	a.openProjectMenuForm(nil)
	a.menuName, a.menuModule, a.menuType, a.menuParent = "导出", "patient", "F", "父菜单（#3）"
	a.menuAction, a.menuOrder, a.menuVisible, a.menuStatus = "export", "2", "隐藏", "停用"
	a.submitProjectMenu()
	eventually(t, func() bool { return service.projectMenuCreateCalls == 1 })
	if service.lastAdminProjectID != 7 || service.lastProjectMenu.ParentID != 3 || service.lastProjectMenu.CustomAction != "export" || service.lastProjectMenu.Visible != "1" || service.lastProjectMenu.Status != "1" {
		t.Fatalf("项目菜单创建 payload 错误: project=%d menu=%#v", service.lastAdminProjectID, service.lastProjectMenu)
	}
	menu := api.ProjectMenu{ID: 8, ProjectID: 7, Name: "患者", MenuType: "C", ModuleCode: "PATIENT", Order: 1, Visible: "0", Status: "0"}
	a.openProjectMenuForm(&menu)
	a.menuName = "患者列表"
	a.submitProjectMenu()
	eventually(t, func() bool { return service.projectMenuUpdateCalls == 1 })
	if service.lastProjectMenu.ID != 8 || service.lastProjectMenu.Name != "患者列表" {
		t.Fatalf("项目菜单更新错误: %#v", service.lastProjectMenu)
	}
	a.requestProjectMenuDelete(menu)
	a.confirmProjectMenuDelete()
	eventually(t, func() bool { return service.projectMenuDeleteCalls == 1 })
	if service.lastAdminID != 8 {
		t.Fatalf("项目菜单删除 ID 错误: %d", service.lastAdminID)
	}
}

func TestProjectMenuFormValidation(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.menuProjectID = 7
	a.openProjectMenuForm(nil)
	a.menuName, a.menuModule, a.menuType, a.menuOrder = "按钮", "PATIENT", "F", "-1"
	a.submitProjectMenu()
	if a.menuError == "" {
		t.Fatal("负排序必须在客户端被拒绝")
	}
	a.menuOrder, a.menuAction = "0", ""
	a.submitProjectMenu()
	if !strings.Contains(a.menuError, "动作") {
		t.Fatalf("按钮动作应必填: %q", a.menuError)
	}
}

func TestProjectMenuProjectSwitchDiscardsOldLoadAndMutation(t *testing.T) {
	service := &fakeAPI{projectMenuOptions: map[int64]api.ProjectMenuAdminOptions{
		2: {Menus: []api.ProjectMenu{{ID: 2, Name: "旧项目菜单"}}},
		3: {Menus: []api.ProjectMenu{{ID: 3, Name: "新项目菜单"}}},
	}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.activeMenu = api.PortalMenu{Path: "/project-menus"}
	a.projects = []api.Project{{ID: 2, Name: "急诊"}, {ID: 3, Name: "病历"}}
	a.menuProjectID, a.menuProjectSelection = 2, "2  急诊"
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.loadProjectMenusAdmin()
	a.selectMenuProject("3  病历")
	if len(queued) != 2 {
		t.Fatalf("预期两个菜单加载任务，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.menuProjectID != 3 || len(a.menuOptions.Menus) != 1 || a.menuOptions.Menus[0].Name != "新项目菜单" {
		t.Fatalf("旧项目加载污染当前状态: project=%d options=%#v", a.menuProjectID, a.menuOptions)
	}

	queued = nil
	a.openProjectMenuForm(nil)
	a.menuName, a.menuModule, a.menuType, a.menuOrder = "新菜单", "NEW", "C", "0"
	a.submitProjectMenu()
	a.selectMenuProject("2  急诊")
	if len(queued) != 2 {
		t.Fatalf("预期菜单提交和切换加载任务，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.menuProjectID != 2 || a.menuFormOpen || len(a.menuOptions.Menus) != 1 || a.menuOptions.Menus[0].Name != "旧项目菜单" || a.menuError != "" {
		t.Fatalf("旧 mutation 回调污染新项目: project=%d form=%v options=%#v error=%q", a.menuProjectID, a.menuFormOpen, a.menuOptions, a.menuError)
	}
}

func TestProjectMenuTreeBuildsDepthFirstHierarchy(t *testing.T) {
	menus := []api.ProjectMenu{
		{ID: 3, ParentID: 10, Order: 2}, {ID: 2, ParentID: 0, Order: 2},
		{ID: 10, ParentID: 0, Order: 1}, {ID: 4, ParentID: 10, Order: 1}, {ID: 5, ParentID: 4, Order: 1},
	}
	got := projectMenuTree(menus)
	wantIDs, wantDepths := []int64{10, 4, 5, 3, 2}, []int{0, 1, 2, 1, 0}
	for i, id := range wantIDs {
		if got[i].Menu.ID != id || got[i].Depth != wantDepths[i] {
			t.Fatalf("菜单 DFS 层级错误: got=%v", got)
		}
	}
	if descendants := projectMenuDescendants(menus, 10); !descendants[10] || !descendants[4] || !descendants[5] || !descendants[3] || descendants[2] {
		t.Fatalf("后代集合错误: %v", descendants)
	}
	if got := projectMenuParentCandidates(menus, 0); len(got) != len(menus) {
		t.Fatalf("新增菜单应允许选择所有非按钮父级: %#v", got)
	}
	if got := projectMenuParentCandidates(menus, 10); len(got) != 1 || got[0].Menu.ID != 2 {
		t.Fatalf("编辑菜单必须排除自身及全部后代: %#v", got)
	}
}

func TestProjectMenuTreeDefendsAgainstOrphansAndCycles(t *testing.T) {
	got := projectMenuTree([]api.ProjectMenu{{ID: 1, ParentID: 2}, {ID: 2, ParentID: 1}, {ID: 3, ParentID: 99}})
	if len(got) != 3 {
		t.Fatalf("孤儿或循环节点不应消失: %#v", got)
	}
}

func TestProjectMenuVisibleTreeHidesCollapsedDescendants(t *testing.T) {
	menus := []api.ProjectMenu{
		{ID: 10, ParentID: 0, Order: 1, Name: "门诊"},
		{ID: 4, ParentID: 10, Order: 1, Name: "分诊"},
		{ID: 5, ParentID: 4, Order: 1, Name: "登记"},
		{ID: 3, ParentID: 10, Order: 2, Name: "就诊"},
		{ID: 2, ParentID: 0, Order: 2, Name: "系统"},
	}
	has := projectMenuHasChildren(menus)
	if !has[10] || !has[4] || has[5] || has[3] || has[2] {
		t.Fatalf("子节点标记错误: %v", has)
	}
	got := projectMenuVisibleTree(menus, map[int64]bool{10: true})
	if len(got) != 2 || got[0].Menu.ID != 10 || got[1].Menu.ID != 2 {
		t.Fatalf("折叠根节点后仍应只显示根级: %#v", got)
	}
	got = projectMenuVisibleTree(menus, map[int64]bool{4: true})
	ids := make([]int64, len(got))
	for i, node := range got {
		ids[i] = node.Menu.ID
	}
	if len(ids) != 4 || ids[0] != 10 || ids[1] != 4 || ids[2] != 3 || ids[3] != 2 {
		t.Fatalf("折叠中间节点应只隐藏其后代: %v", ids)
	}
}

func TestProjectMenuTypeLabelsRoundTrip(t *testing.T) {
	if projectMenuTypeCode(projectMenuTypeLabel("M")) != "M" || projectMenuTypeName("F") != "按钮" || projectMenuTypeCode("C") != "C" {
		t.Fatalf("菜单类型提示映射错误")
	}
}

func TestProjectMenuProjectSwitchClearsCollapsedState(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.menuProjectID = 1
	a.menuCollapsed = map[int64]bool{10: true}
	a.selectMenuProject("2  急救")
	if a.menuProjectID != 2 {
		t.Fatalf("未切换项目: %d", a.menuProjectID)
	}
	if len(a.menuCollapsed) != 0 {
		t.Fatalf("切换项目后应清空折叠状态: %v", a.menuCollapsed)
	}
}

func TestPlatformMenuNavigatesNativelyWithoutBrowser(t *testing.T) {
	opener := &fakeOpener{}
	menu := api.PortalMenu{ID: 9, GroupKey: "assets", GroupName: "项目资产", Name: "项目管理", Path: "/projects"}
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.opener = opener
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, []api.PortalMenuGroup{{Key: "assets", Name: "项目资产", Items: []api.PortalMenu{menu}}})
	tt := ui.NewTester(a.view, 1024, 768)
	if err := tt.Click("项目管理"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.screen != screenPlatformAdmin || a.activeMenu.Path != "/projects" {
		t.Fatalf("未进入原生页面: screen=%d menu=%#v", a.screen, a.activeMenu)
	}
	if opener.target != "" {
		t.Fatalf("平台菜单不得打开浏览器: %q", opener.target)
	}
	if !tt.HasText("原生平台管理") || !tt.HasText("返回工作台") {
		t.Fatalf("原生管理壳缺失: %q", tt.Texts())
	}
	if err := tt.Click("返回工作台"); err != nil {
		t.Fatal(err)
	}
	if a.screen != screenWorkbench {
		t.Fatalf("未返回工作台: %d", a.screen)
	}
}

func TestAccountMenuOpensProfileAndPasswordDialogs(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, nil)
	tt := ui.NewTester(a.view, 1024, 768)
	if err := tt.Click("账户菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("修改个人信息") || !tt.HasText("修改密码") || !tt.HasText("退出登录") {
		t.Fatalf("账户菜单内容缺失: %q", tt.Texts())
	}
	if err := tt.Click("修改个人信息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.profileOpen || !tt.HasText("保存信息") || !tt.HasText("手机号") || !tt.HasText("邮箱") {
		t.Fatalf("个人资料弹窗缺失: %q", tt.Texts())
	}
	a.profileOpen = false
	a.openPassword()
	tt.Frame()
	if !tt.HasText("原密码") || !tt.HasText("确认新密码") || !tt.HasText("确认修改") {
		t.Fatalf("密码弹窗内容缺失: %q", tt.Texts())
	}
}

func TestAccountProfileAndPasswordFlows(t *testing.T) {
	service := &fakeAPI{}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{RealName: "原姓名", EmployeeNo: "A001"}, nil, nil)

	a.openProfile()
	if !a.profileOpen || a.profileName != "原姓名" {
		t.Fatalf("资料弹窗初始化错误: %#v", a)
	}
	a.profileName, a.profilePhone, a.profileEmail = "新姓名", "13800138000", "new@example.com"
	a.submitProfile()
	if a.profileOpen || a.user.RealName != "新姓名" || service.profileCalls != 1 {
		t.Fatalf("资料更新错误: user=%#v calls=%d", a.user, service.profileCalls)
	}

	a.openPassword()
	a.currentPassword, a.newPassword, a.confirmPassword = "old-password", "new-password", "different"
	a.submitPassword()
	if a.accountMessage != "两次输入的新密码不一致" || service.passwordCalls != 0 {
		t.Fatalf("密码确认校验错误: %q", a.accountMessage)
	}
	a.confirmPassword = "new-password"
	a.submitPassword()
	if a.passwordOpen || service.passwordCalls != 1 || a.currentPassword != "" || a.accountMessage != "密码已修改，其他登录会话已退出" {
		t.Fatalf("密码更新错误: calls=%d message=%q", service.passwordCalls, a.accountMessage)
	}
}

func TestRestoreSessionAndLogout(t *testing.T) {
	service := &fakeAPI{
		me:       api.User{ID: 1, RealName: "管理员", EmployeeNo: "A001"},
		projects: []api.Project{{ID: 2, Name: "急诊系统"}},
	}
	secrets := &memorySecrets{value: []byte("saved-token")}
	a := newApp(service, secrets, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.restoreSession()
	if a.screen != screenWorkbench || a.token != "saved-token" || len(a.projects) != 1 {
		t.Fatalf("会话恢复错误: screen=%d token=%q projects=%d", a.screen, a.token, len(a.projects))
	}
	a.logout()
	if a.screen != screenLogin || len(secrets.value) != 0 || service.logoutCalls != 1 {
		t.Fatalf("退出错误: screen=%d token=%q calls=%d", a.screen, secrets.value, service.logoutCalls)
	}
}

func TestRestoreInvalidSessionClearsToken(t *testing.T) {
	service := &fakeAPI{meErr: api.ErrUnauthorized}
	secrets := &memorySecrets{value: []byte("expired")}
	a := newApp(service, secrets, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.restoreSession()
	eventually(t, func() bool { return a.screen == screenLogin })
	if len(secrets.value) != 0 || a.errorMessage != "登录已失效，请重新登录" {
		t.Fatalf("失效会话处理错误: token=%q error=%q", secrets.value, a.errorMessage)
	}
}

func TestLoginRejectsUnavailableCredentialStore(t *testing.T) {
	a := newApp(&fakeAPI{login: api.LoginData{AccessToken: "token"}}, &memorySecrets{err: errors.ErrUnsupported}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showLogin("")
	a.username, a.password, a.verified = "A001", "secret", true
	a.submitLogin()
	eventually(t, func() bool { return !a.pending })
	if a.errorMessage != "系统安全凭据存储不可用，无法安全保存登录状态" {
		t.Fatalf("安全存储错误不正确: %q", a.errorMessage)
	}
}

func TestMedicationAdminCRUDAndProjectSwitch(t *testing.T) {
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		adminResources: []api.AdminResource{{Key: "medications", Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}}},
		adminRowsByProject: map[int64]api.AdminRows{
			2: {Rows: []map[string]any{{"medication_id": 5, "drug_code": "A001", "drug_name": "阿莫西林", "generic_name": "阿莫西林", "specification": "0.25g", "dosage_form": "胶囊", "manufacturer": "示例药厂", "status": "0"}}, Total: 1},
			3: {Rows: []map[string]any{{"medication_id": 8, "drug_code": "B002", "drug_name": "头孢克肟", "status": "0"}}, Total: 1},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/medications", Name: "药品管理"})
	if a.medicationProjectID != 2 || service.lastAdminProjectID != 2 || a.adminTotal != 1 {
		t.Fatalf("药品列表未按默认项目加载: selected=%d request=%d total=%d", a.medicationProjectID, service.lastAdminProjectID, a.adminTotal)
	}
	a.openMedicationForm(nil)
	a.medicationCode, a.medicationName, a.medicationGenericName, a.medicationSpecification = "C003", "布洛芬", "布洛芬", "0.2g"
	a.medicationDosageForm, a.medicationUnit, a.medicationManufacturer, a.medicationCategory = "片剂", "片", "示例药厂", "解热镇痛"
	a.submitMedication()
	eventually(t, func() bool { return service.adminCreateCalls == 1 })
	if service.lastAdminResource != "medications" || service.lastAdminValues["projectId"] != "2" || service.lastAdminValues["drugCode"] != "C003" || service.lastAdminValues["drugName"] != "布洛芬" || service.lastAdminValues["status"] != "0" || a.medicationFormOpen {
		t.Fatalf("药品创建错误: resource=%q values=%v open=%v", service.lastAdminResource, service.lastAdminValues, a.medicationFormOpen)
	}
	a.openMedicationForm(map[string]any{"medication_id": 5, "drug_code": "A001", "drug_name": "阿莫西林", "status": "0", "remark": "旧说明"})
	a.medicationName, a.medicationStatus, a.medicationRemark = "阿莫西林胶囊", "停用", "已停用"
	a.submitMedication()
	eventually(t, func() bool { return service.adminUpdateCalls == 1 })
	if service.lastAdminID != 5 || service.lastAdminValues["drugName"] != "阿莫西林胶囊" || service.lastAdminValues["status"] != "1" || service.lastAdminValues["projectId"] != "2" {
		t.Fatalf("药品更新错误: id=%d values=%v", service.lastAdminID, service.lastAdminValues)
	}
	a.openMedicationForm(map[string]any{"medication_id": 5, "drug_code": "A001", "drug_name": "阿莫西林"})
	a.selectMedicationProject(3)
	if a.medicationProjectID != 3 || service.lastAdminProjectID != 3 || a.medicationFormOpen || a.adminPage != 0 || a.adminTotal != 1 {
		t.Fatalf("药品项目切换错误: selected=%d request=%d open=%v page=%d total=%d", a.medicationProjectID, service.lastAdminProjectID, a.medicationFormOpen, a.adminPage, a.adminTotal)
	}
	a.requestDelete("medications", 8, "头孢克肟（B002）")
	a.confirmDelete()
	eventually(t, func() bool { return service.adminDeleteCalls == 1 })
	if service.lastAdminResource != "medications" || service.lastAdminID != 8 || service.lastAdminProjectID != 3 {
		t.Fatalf("药品 scoped 删除错误: resource=%q id=%d project=%d", service.lastAdminResource, service.lastAdminID, service.lastAdminProjectID)
	}
}

func TestMedicationFormValidationAndStaleLoad(t *testing.T) {
	a := newApp(&fakeAPI{projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}}}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/medications", Name: "药品管理"})
	a.openMedicationForm(nil)
	a.submitMedication()
	if !strings.Contains(a.adminError, "药品编码") {
		t.Fatalf("空编码应被拒绝: %q", a.adminError)
	}

	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		adminResources: []api.AdminResource{{Key: "medications", Permissions: api.AdminPermissions{Read: true}}},
		adminRowsByProject: map[int64]api.AdminRows{
			2: {Rows: []map[string]any{{"medication_id": 5, "drug_name": "旧项目药品"}}, Total: 1},
			3: {Rows: []map[string]any{{"medication_id": 8, "drug_name": "新项目药品"}}, Total: 1},
		},
	}
	a = newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openPlatformMenu(api.PortalMenu{Path: "/medications", Name: "药品管理"})
	if len(queued) != 1 {
		t.Fatalf("预期一个加载任务，实际 %d", len(queued))
	}
	a.selectMedicationProject(3)
	if len(queued) != 2 {
		t.Fatalf("项目切换后应追加加载任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.medicationProjectID != 3 || a.adminTotal != 0 {
		t.Fatalf("过期加载结果不应回写: project=%d total=%d rows=%v", a.medicationProjectID, a.adminTotal, a.adminRows)
	}
	queued[1]()
	if a.medicationProjectID != 3 || a.adminTotal != 1 || adminString(a.adminRows[0]["drug_name"]) != "新项目药品" {
		t.Fatalf("最新项目结果未写入: project=%d total=%d rows=%v", a.medicationProjectID, a.adminTotal, a.adminRows)
	}
}

func TestBusinessApplicationMenuTreeBuildsHierarchyAndDefendsCycles(t *testing.T) {
	parent := int64(1)
	unknown := int64(90)
	self := int64(8)
	menus := []api.BusinessApplicationMenu{
		{ID: 2, Key: "triage", Title: "分诊", NodeType: "PAGE", ParentMenuID: &parent, Order: 20},
		{ID: 1, Key: "outpatient", Title: "门诊", NodeType: "DIRECTORY", Order: 10},
		{ID: 3, Key: "board", Title: "看板", NodeType: "PAGE", ParentMenuID: &parent, Order: 10},
		{ID: 8, Key: "loop", Title: "循环", NodeType: "PAGE", ParentMenuID: &self, Order: 1},
		{ID: 9, Key: "orphan", Title: "孤儿", NodeType: "PAGE", ParentMenuID: &unknown, Order: 1},
	}
	got := businessApplicationMenuTree(menus)
	if len(got) != 5 || got[0].Menu.Key != "loop" || got[0].Depth != 0 || got[1].Menu.Key != "orphan" || got[1].Depth != 0 || got[2].Menu.Key != "outpatient" || got[2].Depth != 0 || got[3].Menu.Key != "board" || got[3].Depth != 1 || got[4].Menu.Key != "triage" || got[4].Depth != 1 {
		t.Fatalf("菜单树层级错误: %#v", got)
	}
	keys := map[string]bool{}
	for _, node := range got {
		keys[node.Menu.Key] = true
	}
	if !keys["loop"] || !keys["orphan"] {
		t.Fatalf("循环和孤儿节点应仍被展示: %#v", got)
	}
}

func TestBusinessApplicationMenuCRUDValidationAndReorder(t *testing.T) {
	parentID := int64(1)
	service := &fakeAPI{
		applicationOptions: api.BusinessApplicationAdminOptions{
			Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true},
			Applications: []api.BusinessApplication{{
				ID: 6, Name: "护理工作站", Key: "nursing",
				Menus: []api.BusinessApplicationMenu{
					{ID: 1, Key: "outpatient", Title: "门诊", NodeType: "DIRECTORY", Order: 10, Version: 3, Enabled: true, NavigationVisible: true, IconKey: "list-tree"},
					{ID: 2, Key: "board", Title: "看板", NodeType: "PAGE", ParentMenuID: &parentID, Path: "/board", ComponentKey: "nurse-board", PermissionModule: "NURSE_BOARD", PermissionMask: 1, Order: 10, Version: 4, Enabled: true, NavigationVisible: true, IconKey: "file-text", ButtonPermissions: []api.BusinessApplicationMenuButtonPermission{{ID: 11, Code: "PRINT", Name: "打印"}}},
					{ID: 3, Key: "triage", Title: "分诊", NodeType: "PAGE", ParentMenuID: &parentID, Path: "/triage", ComponentKey: "triage-page", Order: 20, Version: 5, Enabled: true, NavigationVisible: true, IconKey: "file-text"},
				},
			}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.activeMenu = api.PortalMenu{Path: "/projects"}
	a.applicationCenterOpen, a.applicationProjectID = true, 7
	a.applicationOptions = service.applicationOptions
	a.openBusinessApplicationMenus(service.applicationOptions.Applications[0])
	if !a.applicationMenuOpen || a.applicationMenuAppID != 6 {
		t.Fatalf("未打开应用菜单页: open=%v id=%d", a.applicationMenuOpen, a.applicationMenuAppID)
	}
	a.openBusinessApplicationMenuForm(nil)
	a.submitBusinessApplicationMenu()
	if !strings.Contains(a.applicationError, "菜单名称") {
		t.Fatalf("空名称应被拒绝: %q", a.applicationError)
	}
	a.applicationMenuTitle, a.applicationMenuKey, a.applicationMenuPath, a.applicationMenuComponent = "入院评估", "admission-eval", "/admission", "admission-page"
	a.applicationMenuModule = "ADMISSION"
	a.applicationMenuParent = "门诊（outpatient）"
	a.applicationMenuPermissionChecks = []bool{true, true, false, false, false, false}
	a.applicationMenuButtonCode, a.applicationMenuButtonName = "print_sheet", "打印单"
	a.addBusinessApplicationMenuButton()
	if len(a.applicationMenuButtons) != 1 || a.applicationMenuButtons[0].Code != "PRINT_SHEET" {
		t.Fatalf("新增按钮未规范化: %#v", a.applicationMenuButtons)
	}
	a.submitBusinessApplicationMenu()
	eventually(t, func() bool { return service.applicationMenuCreateCalls == 1 })
	created := service.lastApplicationMenu
	if service.lastAdminProjectID != 7 || service.lastAdminID != 6 || created.Key != "admission-eval" || created.NodeType != "PAGE" || created.Path != "/admission" || created.PermissionModule != "ADMISSION" || created.PermissionMask != 3 || created.ParentMenuID == nil || *created.ParentMenuID != 1 || len(created.ButtonPermissions) != 1 || created.ButtonPermissions[0].Code != "PRINT_SHEET" || a.applicationMenuFormOpen {
		t.Fatalf("创建应用菜单错误: %#v open=%v", created, a.applicationMenuFormOpen)
	}

	a.openBusinessApplicationMenuForm(&service.applicationOptions.Applications[0].Menus[1])
	if a.applicationMenuParent != "门诊（outpatient）" || a.applicationMenuButtons[0].ID != 11 {
		t.Fatalf("编辑回填错误: parent=%q buttons=%#v", a.applicationMenuParent, a.applicationMenuButtons)
	}
	a.applicationMenuTitle, a.applicationMenuPermissionChecks[2] = "护理看板", true
	a.applicationMenuButtonCode, a.applicationMenuButtonName = "EXPORT", "导出"
	a.addBusinessApplicationMenuButton()
	a.submitBusinessApplicationMenu()
	eventually(t, func() bool { return service.applicationMenuUpdateCalls == 1 })
	updated := service.lastApplicationMenu
	if updated.ID != 2 || updated.Title != "护理看板" || updated.Version != 4 || updated.PermissionMask != 5 || updated.Key != "board" || len(updated.ButtonPermissions) != 2 {
		t.Fatalf("更新应用菜单错误: %#v", updated)
	}

	a.openBusinessApplicationMenuForm(nil)
	a.applicationMenuNodeType, a.applicationMenuTitle, a.applicationMenuKey, a.applicationMenuIcon = "目录", "住院", "inpatient", "list-tree"
	a.submitBusinessApplicationMenu()
	eventually(t, func() bool { return service.applicationMenuCreateCalls == 2 })
	if service.lastApplicationMenu.NodeType != "DIRECTORY" || service.lastApplicationMenu.Path != "" || service.lastApplicationMenu.ParentMenuID != nil || len(service.lastApplicationMenu.ButtonPermissions) != 0 {
		t.Fatalf("目录菜单不得带路径或权限: %#v", service.lastApplicationMenu)
	}

	a.moveBusinessApplicationMenu(3, -1)
	eventually(t, func() bool { return service.applicationMenuReorderCalls == 1 })
	items := service.lastApplicationMenuReorder.Menus
	if len(items) != 2 || items[0].MenuID != 3 || items[0].Order != 10 || items[0].Version != 5 || items[1].MenuID != 2 || items[1].Order != 20 || items[1].Version != 4 {
		t.Fatalf("同级重排错误: %#v", items)
	}

	a.requestBusinessApplicationMenuDelete(api.BusinessApplicationMenu{ID: 3, Key: "triage", Title: "分诊"})
	a.confirmBusinessApplicationMenuDelete()
	eventually(t, func() bool { return service.applicationMenuDeleteCalls == 1 })
	if service.lastApplicationMenu.ID != 3 || service.lastAdminID != 6 || service.lastAdminProjectID != 7 {
		t.Fatalf("删除应用菜单错误: %#v project=%d app=%d", service.lastApplicationMenu, service.lastAdminProjectID, service.lastAdminID)
	}
}

func TestBusinessApplicationMenuStaleMutationIsIgnored(t *testing.T) {
	service := &fakeAPI{
		applicationOptions: api.BusinessApplicationAdminOptions{
			Permissions:  api.AdminPermissions{Create: true, Update: true, Delete: true},
			Applications: []api.BusinessApplication{{ID: 6, Name: "护理工作站", Menus: []api.BusinessApplicationMenu{{ID: 2, Key: "board", Title: "看板", NodeType: "PAGE", Path: "/board", ComponentKey: "nurse-board", IconKey: "file-text", Version: 4}}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.activeMenu = api.PortalMenu{Path: "/projects"}
	a.applicationCenterOpen, a.applicationProjectID = true, 7
	a.applicationOptions = service.applicationOptions
	a.openBusinessApplicationMenus(service.applicationOptions.Applications[0])
	if len(queued) != 1 {
		t.Fatalf("打开菜单页应触发一次加载，实际 %d", len(queued))
	}
	queued[0]()
	queued = nil
	a.openBusinessApplicationMenuForm(&service.applicationOptions.Applications[0].Menus[0])
	a.applicationMenuTitle = "新看板"
	a.submitBusinessApplicationMenu()
	if len(queued) != 1 {
		t.Fatalf("预期一个保存任务，实际 %d", len(queued))
	}
	a.closeBusinessApplicationMenus()
	queued[0]()
	if service.applicationMenuUpdateCalls != 1 {
		t.Fatalf("过期回调前请求仍应发出: calls=%d", service.applicationMenuUpdateCalls)
	}
	if a.applicationMenuOpen || a.applicationMenuFormOpen || !a.applicationCenterOpen {
		t.Fatalf("关闭菜单页后的旧保存结果不应回写: open=%v form=%v center=%v", a.applicationMenuOpen, a.applicationMenuFormOpen, a.applicationCenterOpen)
	}
}

type stubFileDialog struct {
	openPath, savePath string
	openErr, saveErr   error
	openCalls          int
	saveCalls          int
}

func (s *stubFileDialog) OpenExcel(string) (string, error) {
	s.openCalls++
	return s.openPath, s.openErr
}

func (s *stubFileDialog) SaveExcel(string, string) (string, error) {
	s.saveCalls++
	return s.savePath, s.saveErr
}

func (s *stubFileDialog) OpenFile(string) (string, error) {
	return s.OpenExcel("")
}

func (s *stubFileDialog) SaveFile(string, string) (string, error) {
	return s.SaveExcel("", "")
}

func TestKnowledgeDictionaryAdminCRUDAndProjectSwitch(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		dictionaries: map[string]map[int64]api.KnowledgeDictionaryPage{
			"surgery-dictionary": {
				2: {Entries: []api.KnowledgeDictionaryEntry{{ID: 5, Code: "47.01", Name: "阑尾切除术", Status: "0", Version: 1}}, Total: 1, Page: 1, PageSize: 50, TotalPages: 1, Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}},
				3: {Entries: []api.KnowledgeDictionaryEntry{{ID: 8, Code: "54.21", Name: "腹腔镜检查", Status: "0", Version: 2}}, Total: 1, Page: 1, PageSize: 50, TotalPages: 1, Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}},
			},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/surgery-dictionary", Name: "手术字典"})
	if a.knowledgeDictionaryProjectID != 2 || service.lastAdminProjectID != 2 || service.lastDictionaryResource != "surgery-dictionary" || a.knowledgeDictionaryTotal != 1 {
		t.Fatalf("手术字典未按默认项目加载: selected=%d request=%d resource=%q total=%d", a.knowledgeDictionaryProjectID, service.lastAdminProjectID, service.lastDictionaryResource, a.knowledgeDictionaryTotal)
	}
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("新增手术字典") || !tt.HasText("导入 Excel") || !tt.HasText("导出 Excel") || !tt.HasText("查询") || !tt.HasText("共 1 条") || !tt.HasText("每页") || !tt.HasText("上一页") || !tt.HasText("下一页") || !tt.HasText("1 / 1") {
		t.Fatalf("手术字典工具栏或底部分页缺失: %q", tt.Texts())
	}
	a.knowledgeDictionaryKeyword, a.knowledgeDictionaryStatus, a.knowledgeDictionaryPage, a.knowledgeDictionaryPageSize = "阑尾", "0", 2, 20
	a.loadKnowledgeDictionaryAdmin()
	if service.lastDictionaryQuery.Keyword != "阑尾" || service.lastDictionaryQuery.Status != "0" || service.lastDictionaryQuery.Page != 2 || service.lastDictionaryQuery.PageSize != 20 {
		t.Fatalf("筛选分页查询错误: %#v", service.lastDictionaryQuery)
	}
	a.openKnowledgeDictionaryForm(nil)
	a.knowledgeDictionaryCode, a.knowledgeDictionaryName, a.knowledgeDictionaryPinyin, a.knowledgeDictionaryOrder = "33.22", "纤维支气管镜检查", "XWZQJJC", "4"
	a.submitKnowledgeDictionary()
	eventually(t, func() bool { return service.dictionaryCreateCalls == 1 })
	if service.lastDictionaryResource != "surgery-dictionary" || service.lastDictionaryMutation.Code != "33.22" || service.lastDictionaryMutation.Name != "纤维支气管镜检查" || service.lastDictionaryMutation.Status != "0" || a.knowledgeDictionaryFormOpen {
		t.Fatalf("手术字典创建错误: resource=%q mutation=%#v open=%v", service.lastDictionaryResource, service.lastDictionaryMutation, a.knowledgeDictionaryFormOpen)
	}
	entry := api.KnowledgeDictionaryEntry{ID: 5, Code: "47.01", Name: "阑尾切除术", Status: "0", Version: 1, Comment: "旧说明"}
	a.openKnowledgeDictionaryForm(&entry)
	a.knowledgeDictionaryName, a.knowledgeDictionaryStatusForm, a.knowledgeDictionaryComment = "阑尾切除术（修订）", "停用", "已停用"
	a.submitKnowledgeDictionary()
	eventually(t, func() bool { return service.dictionaryUpdateCalls == 1 })
	if service.lastAdminID != 5 || service.lastDictionaryMutation.Name != "阑尾切除术（修订）" || service.lastDictionaryMutation.Status != "1" || service.lastDictionaryMutation.Version != 1 || service.lastAdminProjectID != 2 {
		t.Fatalf("手术字典更新错误: id=%d mutation=%#v project=%d", service.lastAdminID, service.lastDictionaryMutation, service.lastAdminProjectID)
	}
	a.openKnowledgeDictionaryForm(&entry)
	a.selectKnowledgeDictionaryProject(3)
	if a.knowledgeDictionaryProjectID != 3 || service.lastAdminProjectID != 3 || a.knowledgeDictionaryFormOpen || a.deleteConfirmOpen || a.knowledgeDictionaryPage != 1 || a.knowledgeDictionaryTotal != 1 || a.knowledgeDictionaryEntries[0].Code != "54.21" {
		t.Fatalf("手术字典项目切换错误: selected=%d request=%d open=%v page=%d total=%d entries=%v", a.knowledgeDictionaryProjectID, service.lastAdminProjectID, a.knowledgeDictionaryFormOpen, a.knowledgeDictionaryPage, a.knowledgeDictionaryTotal, a.knowledgeDictionaryEntries)
	}
	a.requestDelete("surgery-dictionary", 8, "腹腔镜检查（54.21）")
	a.confirmDelete()
	eventually(t, func() bool { return service.dictionaryDeleteCalls == 1 })
	if service.lastDictionaryResource != "surgery-dictionary" || service.lastAdminID != 8 || service.lastAdminProjectID != 3 {
		t.Fatalf("手术字典删除错误: resource=%q id=%d project=%d", service.lastDictionaryResource, service.lastAdminID, service.lastAdminProjectID)
	}
}

func TestKnowledgeDictionaryFormValidationAndStaleMutation(t *testing.T) {
	a := newApp(&fakeAPI{projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}}}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/disease-dictionary", Name: "疾病字典"})
	a.openKnowledgeDictionaryForm(nil)
	a.submitKnowledgeDictionary()
	if !strings.Contains(a.adminError, "编码和名称不能为空") {
		t.Fatalf("空编码应被拒绝: %q", a.adminError)
	}

	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		dictionaries: map[string]map[int64]api.KnowledgeDictionaryPage{
			"disease-dictionary": {
				2: {Entries: []api.KnowledgeDictionaryEntry{{ID: 5, Code: "A00.001", Name: "旧项目疾病"}}, Total: 1, Page: 1, PageSize: 50, Permissions: api.AdminPermissions{Read: true, Update: true}},
				3: {Entries: []api.KnowledgeDictionaryEntry{{ID: 8, Code: "J18.900", Name: "新项目疾病"}}, Total: 1, Page: 1, PageSize: 50, Permissions: api.AdminPermissions{Read: true, Update: true}},
			},
		},
	}
	a = newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openPlatformMenu(api.PortalMenu{Path: "/disease-dictionary", Name: "疾病字典"})
	if len(queued) != 1 {
		t.Fatalf("预期一个加载任务，实际 %d", len(queued))
	}
	a.selectKnowledgeDictionaryProject(3)
	if len(queued) != 2 {
		t.Fatalf("项目切换后应追加加载任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.knowledgeDictionaryProjectID != 3 || a.knowledgeDictionaryTotal != 0 {
		t.Fatalf("过期加载结果不应回写: project=%d total=%d entries=%v", a.knowledgeDictionaryProjectID, a.knowledgeDictionaryTotal, a.knowledgeDictionaryEntries)
	}
	queued[1]()
	if a.knowledgeDictionaryProjectID != 3 || a.knowledgeDictionaryTotal != 1 || a.knowledgeDictionaryEntries[0].Name != "新项目疾病" {
		t.Fatalf("最新项目结果未写入: project=%d total=%d entries=%v", a.knowledgeDictionaryProjectID, a.knowledgeDictionaryTotal, a.knowledgeDictionaryEntries)
	}

	a.openKnowledgeDictionaryForm(&api.KnowledgeDictionaryEntry{ID: 8, Code: "J18.900", Name: "新项目疾病", Version: 2})
	a.requestDelete("disease-dictionary", 8, "新项目疾病")
	a.selectKnowledgeDictionaryProject(2)
	if a.knowledgeDictionaryFormOpen || a.deleteConfirmOpen {
		t.Fatal("项目切换后应关闭表单和删除确认")
	}
	queued[2]()
	a.openKnowledgeDictionaryForm(&api.KnowledgeDictionaryEntry{ID: 8, Code: "J18.900", Name: "新项目疾病", Version: 2})
	a.knowledgeDictionaryCode, a.knowledgeDictionaryName = "J18.900", "肺炎"
	start := len(queued)
	a.submitKnowledgeDictionary()
	if len(queued) != start+1 {
		t.Fatalf("预期追加更新任务，实际 %d", len(queued))
	}
	a.selectKnowledgeDictionaryProject(3)
	queued[start]()
	if service.dictionaryUpdateCalls != 1 {
		t.Fatalf("过期更新仍会发出请求，但回调必须被忽略, calls=%d", service.dictionaryUpdateCalls)
	}
	if a.knowledgeDictionaryProjectID != 3 || a.knowledgeDictionaryFormOpen {
		t.Fatalf("过期更新不应回写新项目状态: project=%d open=%v", a.knowledgeDictionaryProjectID, a.knowledgeDictionaryFormOpen)
	}
}

func TestKnowledgeDictionaryImportExportUsesNativeFiles(t *testing.T) {
	dir := t.TempDir()
	importPath := filepath.Join(dir, "surgery.xlsx")
	exportPath := filepath.Join(dir, "export.xlsx")
	if err := os.WriteFile(importPath, []byte("import-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	dialog := &stubFileDialog{openPath: importPath, savePath: exportPath}
	service := &fakeAPI{
		projects:           []api.Project{{ID: 2, Code: "ER", Name: "急诊"}},
		exportedDictionary: []byte("exported-xlsx"),
		dictionaries: map[string]map[int64]api.KnowledgeDictionaryPage{
			"surgery-dictionary": {
				2: {Entries: []api.KnowledgeDictionaryEntry{{ID: 1, Code: "47.01", Name: "阑尾切除术"}}, Total: 1, Permissions: api.AdminPermissions{Read: true, Update: true}},
			},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.files = dialog
	a.openPlatformMenu(api.PortalMenu{Path: "/surgery-dictionary", Name: "手术字典"})
	a.importKnowledgeDictionary()
	if dialog.openCalls != 1 || service.dictionaryImportCalls != 1 || service.lastDictionaryImportName != "surgery.xlsx" || service.lastDictionaryResource != "surgery-dictionary" {
		t.Fatalf("导入未走原生文件选择: open=%d calls=%d name=%q resource=%q", dialog.openCalls, service.dictionaryImportCalls, service.lastDictionaryImportName, service.lastDictionaryResource)
	}
	a.exportKnowledgeDictionary()
	if dialog.saveCalls != 1 || service.dictionaryExportCalls != 1 {
		t.Fatalf("导出未走原生保存对话框: save=%d calls=%d", dialog.saveCalls, service.dictionaryExportCalls)
	}
	data, err := os.ReadFile(exportPath)
	if err != nil || string(data) != "exported-xlsx" {
		t.Fatalf("导出文件内容错误: %q %v", data, err)
	}
}

func TestAdminResourceForPathDoesNotTreatClinicalDictionariesAsGenericAdmin(t *testing.T) {
	if resource := adminResourceForPath("/surgery-dictionary"); resource != "" {
		t.Fatalf("手术字典不得进入通用 admin JSON: %q", resource)
	}
	if resource := adminResourceForPath("/disease-dictionary"); resource != "" {
		t.Fatalf("疾病字典不得进入通用 admin JSON: %q", resource)
	}
}

func TestKnowledgeBaseVisibleTreeFoldsChildren(t *testing.T) {
	nodes := []api.KnowledgeBaseNode{
		{ID: 1, Code: "ROOT", Name: "根节点", OrderNum: 1},
		{ID: 2, ParentID: 1, Code: "CHILD", Name: "子节点", OrderNum: 1},
	}
	visible := knowledgeBaseVisibleTree(nodes, nil)
	if len(visible) != 2 || visible[0].Node.ID != 1 || visible[1].Node.ID != 2 || visible[1].Depth != 1 {
		t.Fatalf("完整树错误: %+v", visible)
	}
	folded := knowledgeBaseVisibleTree(nodes, map[int64]bool{1: true})
	if len(folded) != 1 || folded[0].Node.ID != 1 {
		t.Fatalf("折叠后仍看到子节点: %+v", folded)
	}
}

func TestKnowledgeBaseAdminCRUDAndProjectSwitch(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		knowledgeWorkspaces: map[int64]api.KnowledgeBaseWorkspace{
			2: {Libraries: []api.KnowledgeBase{{ID: 9, Code: "VITAL", Name: "生命体征", Status: "0", Version: 2}}, Departments: []api.DepartmentOption{{ID: 4, Name: "急诊科"}}, Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}},
			3: {Libraries: []api.KnowledgeBase{{ID: 15, Code: "EXAM", Name: "体格检查", Status: "0", Version: 1}}, Departments: []api.DepartmentOption{{ID: 8, Name: "抢救室"}}, Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}},
		},
		knowledgeNodes: map[int64]map[int64]api.KnowledgeBaseNodes{
			2: {9: {Nodes: []api.KnowledgeBaseNode{{ID: 21, Code: "TEMP", Name: "体温", ValueType: "list", Version: 1, OptionCount: 1, Options: []api.KnowledgeBaseNodeOption{{Text: "正常", Value: "normal", PinyinCode: "ZC", WubiCode: "WX", Comment: "基线"}}}}}},
			3: {15: {Nodes: []api.KnowledgeBaseNode{{ID: 31, Code: "BP", Name: "血压", ValueType: "text", Version: 1}}}},
		},
		knowledgeGrants: map[int64]map[int64]api.KnowledgeBaseDepartmentGrants{
			2: {4: {DepartmentID: 4, KnowledgeBaseIDs: []int64{9}}},
			3: {8: {DepartmentID: 8, KnowledgeBaseIDs: []int64{15}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/knowledge-base", Name: "知识库"})
	tt := ui.NewTesterWith(a.view, 1400, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if a.knowledgeBaseProjectID != 2 || a.knowledgeBaseLibraryID != 9 || a.knowledgeBaseNodeID != 21 || len(a.knowledgeBaseWorkspace.Libraries) != 1 || len(a.knowledgeBaseNodes) != 1 {
		t.Fatalf("知识库未按默认项目加载: project=%d library=%d node=%d libraries=%d nodes=%d", a.knowledgeBaseProjectID, a.knowledgeBaseLibraryID, a.knowledgeBaseNodeID, len(a.knowledgeBaseWorkspace.Libraries), len(a.knowledgeBaseNodes))
	}
	if a.knowledgeBaseFormOpen || a.knowledgeBaseLibraryFormOpen {
		t.Fatalf("打开知识库后不应自动弹出编辑框: open=%v library=%v kind=%q id=%d", a.knowledgeBaseFormOpen, a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseFormKind, a.adminEditingID)
	}
	if !tt.HasText("所属项目") || !tt.HasText("生命体征") || !tt.HasText("体温") || !tt.HasText("节点名称") || tt.HasText("标识") || tt.HasText("拼音码") {
		t.Fatalf("知识库页面应展示节点表格且不打开编辑弹窗: %q", tt.Texts())
	}
	a.openKnowledgeBaseLibraryForm(nil)
	tt.Frame()
	if !a.knowledgeBaseLibraryFormOpen || !tt.HasText("新增知识库") || !tt.HasText("编码") || !tt.HasText("名称") || !tt.HasText("说明") {
		t.Fatalf("新增知识库应使用弹窗: open=%v texts=%q", a.knowledgeBaseLibraryFormOpen, tt.Texts())
	}
	library := api.KnowledgeBase{ID: 9, Code: "VITAL", Name: "生命体征", Version: 2}
	a.openKnowledgeBaseLibraryForm(&library)
	tt.Frame()
	if !tt.HasText("编辑知识库") || !tt.HasText("编码创建后不可修改") || a.knowledgeBaseCode != "VITAL" {
		t.Fatalf("编辑知识库时应禁止修改编码: code=%q texts=%q", a.knowledgeBaseCode, tt.Texts())
	}
	a.cancelKnowledgeBaseLibraryForm()
	tt.Frame()
	a.openKnowledgeBaseLibraryForm(nil)
	a.knowledgeBaseCode, a.knowledgeBaseName, a.knowledgeBaseOrder = "LAB", "检验", "3"
	a.submitKnowledgeBase()
	eventually(t, func() bool { return service.knowledgeCreateCalls == 1 })
	if service.lastKnowledgeBase.Code != "LAB" || service.lastKnowledgeBase.Name != "检验" {
		t.Fatalf("创建知识库错误: %#v", service.lastKnowledgeBase)
	}
	a.openKnowledgeBaseLibraryForm(&library)
	a.knowledgeBaseName, a.knowledgeBaseStatusForm = "生命体征（修订）", "停用"
	a.submitKnowledgeBase()
	eventually(t, func() bool { return service.knowledgeUpdateCalls == 1 })
	if service.lastKnowledgeBase.Name != "生命体征（修订）" || service.lastKnowledgeBase.Status != "1" || service.lastKnowledgeBase.Version != 2 {
		t.Fatalf("更新知识库错误: %#v", service.lastKnowledgeBase)
	}
	a.openKnowledgeBaseNodeForm(&api.KnowledgeBaseNode{ID: 21, Code: "TEMP", Name: "体温", ValueType: "list", Version: 1, Options: []api.KnowledgeBaseNodeOption{{Text: "正常", Value: "normal", PinyinCode: "ZC", WubiCode: "WX", Comment: "基线"}}}, 0)
	tt.Frame()
	if !a.knowledgeBaseFormOpen || !a.knowledgeBaseOptionsOpen || !tt.HasText("编辑节点") || !tt.HasText("维护选项") || !tt.HasText("拼音码") || !tt.HasText("五笔码") || !tt.HasText("备注") {
		t.Fatalf("编辑节点应使用对话框，选项应在抽屉中: form=%v drawer=%v texts=%q", a.knowledgeBaseFormOpen, a.knowledgeBaseOptionsOpen, tt.Texts())
	}
	a.cancelKnowledgeBaseForm()
	tt.Frame()
	a.openKnowledgeBaseNodeForm(nil, 0)
	a.knowledgeBaseCode, a.knowledgeBaseName, a.knowledgeBaseValueTypeLabel = "CONSCIOUS", "意识", "复选框"
	a.knowledgeBaseOptions = []api.KnowledgeBaseNodeOption{{Text: "清醒", Value: "awake", PinyinCode: "QX", Status: "0"}}
	a.submitKnowledgeBase()
	eventually(t, func() bool { return service.knowledgeNodeCreateCalls == 1 })
	if service.lastKnowledgeNode.Code != "CONSCIOUS" || !service.lastKnowledgeNode.OptionsProvided || len(service.lastKnowledgeNode.Options) != 1 || service.lastKnowledgeNode.Options[0].PinyinCode != "QX" {
		t.Fatalf("创建节点错误: %#v", service.lastKnowledgeNode)
	}
	a.knowledgeBaseGrantChecks = map[int64]bool{9: true, 10: true}
	a.knowledgeBaseWorkspace.Libraries = []api.KnowledgeBase{{ID: 9}, {ID: 10}}
	a.knowledgeBaseDepartmentID = 4
	a.saveKnowledgeBaseDepartmentGrants()
	eventually(t, func() bool { return service.knowledgeGrantCalls == 1 })
	if len(service.lastKnowledgeGrantIDs) != 2 || service.lastKnowledgeGrantIDs[1] != 10 {
		t.Fatalf("部门授权错误: %v", service.lastKnowledgeGrantIDs)
	}
	a.openKnowledgeBaseLibraryForm(&library)
	a.selectKnowledgeBaseProject(3)
	if a.knowledgeBaseProjectID != 3 || a.deleteConfirmOpen || a.knowledgeBaseLibraryID != 15 || a.knowledgeBaseNodes[0].Code != "BP" {
		t.Fatalf("项目切换错误: project=%d library=%d nodes=%v", a.knowledgeBaseProjectID, a.knowledgeBaseLibraryID, a.knowledgeBaseNodes)
	}
	a.requestDelete("knowledge-base-library", 15, "体格检查")
	a.confirmDelete()
	eventually(t, func() bool { return service.knowledgeDeleteCalls == 1 })
	if service.lastAdminID != 15 || service.lastAdminProjectID != 3 {
		t.Fatalf("删除知识库错误: id=%d project=%d", service.lastAdminID, service.lastAdminProjectID)
	}
}

func TestKnowledgeBaseFormValidationAndStaleMutation(t *testing.T) {
	a := newApp(&fakeAPI{projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}}}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/knowledge-base", Name: "知识库"})
	a.openKnowledgeBaseLibraryForm(nil)
	a.submitKnowledgeBase()
	if !strings.Contains(a.adminError, "编码和名称不能为空") {
		t.Fatalf("空编码应被拒绝: %q", a.adminError)
	}

	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		knowledgeWorkspaces: map[int64]api.KnowledgeBaseWorkspace{
			2: {Libraries: []api.KnowledgeBase{{ID: 9, Code: "OLD", Name: "旧库"}}, Permissions: api.AdminPermissions{Read: true, Update: true}},
			3: {Libraries: []api.KnowledgeBase{{ID: 15, Code: "NEW", Name: "新库"}}, Permissions: api.AdminPermissions{Read: true, Update: true}},
		},
	}
	a = newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openPlatformMenu(api.PortalMenu{Path: "/knowledge-base", Name: "知识库"})
	if len(queued) != 1 {
		t.Fatalf("预期一个加载任务，实际 %d", len(queued))
	}
	a.selectKnowledgeBaseProject(3)
	if len(queued) != 2 {
		t.Fatalf("项目切换后应追加加载任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.knowledgeBaseProjectID != 3 || len(a.knowledgeBaseWorkspace.Libraries) != 0 {
		t.Fatalf("过期加载结果不应回写: project=%d libraries=%v", a.knowledgeBaseProjectID, a.knowledgeBaseWorkspace.Libraries)
	}
	queued[1]()
	if a.knowledgeBaseProjectID != 3 || a.knowledgeBaseWorkspace.Libraries[0].Code != "NEW" {
		t.Fatalf("最新项目结果未写入: project=%d libraries=%v", a.knowledgeBaseProjectID, a.knowledgeBaseWorkspace.Libraries)
	}
	a.openKnowledgeBaseLibraryForm(&api.KnowledgeBase{ID: 15, Code: "NEW", Name: "新库", Version: 2})
	a.requestDelete("knowledge-base-library", 15, "新库")
	a.selectKnowledgeBaseProject(2)
	if a.knowledgeBaseFormOpen || a.deleteConfirmOpen {
		t.Fatal("项目切换后应关闭表单和删除确认")
	}
	queued[2]()
	a.openKnowledgeBaseLibraryForm(&api.KnowledgeBase{ID: 15, Code: "NEW", Name: "新库", Version: 2})
	a.knowledgeBaseCode, a.knowledgeBaseName = "NEW", "修订库"
	start := len(queued)
	a.submitKnowledgeBase()
	if len(queued) != start+1 {
		t.Fatalf("预期追加更新任务，实际 %d", len(queued))
	}
	a.selectKnowledgeBaseProject(3)
	queued[start]()
	if service.knowledgeUpdateCalls != 1 {
		t.Fatalf("过期更新仍会发出请求，但回调必须被忽略, calls=%d", service.knowledgeUpdateCalls)
	}
	if a.knowledgeBaseProjectID != 3 || a.knowledgeBaseFormOpen {
		t.Fatalf("过期更新不应回写新项目状态: project=%d open=%v", a.knowledgeBaseProjectID, a.knowledgeBaseFormOpen)
	}
}

func TestKnowledgeBaseTruncatedOptionsDoNotSubmitPartialList(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}},
		knowledgeWorkspaces: map[int64]api.KnowledgeBaseWorkspace{
			2: {Libraries: []api.KnowledgeBase{{ID: 9, Code: "VITAL", Name: "生命体征", Version: 2}}, Permissions: api.AdminPermissions{Read: true, Update: true}},
		},
		knowledgeNodes: map[int64]map[int64]api.KnowledgeBaseNodes{
			2: {9: {Nodes: []api.KnowledgeBaseNode{{ID: 21, Code: "TEMP", Name: "体温", ValueType: "list", Version: 3, OptionCount: 201, OptionsTruncated: true}}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/knowledge-base", Name: "知识库"})
	node := service.knowledgeNodes[2][9].Nodes[0]
	a.openKnowledgeBaseNodeForm(&node, 0)
	if !a.knowledgeBaseOptionsTruncated || len(a.knowledgeBaseOptions) != 0 {
		t.Fatalf("超限选项不应进入表单编辑: truncated=%v options=%d", a.knowledgeBaseOptionsTruncated, len(a.knowledgeBaseOptions))
	}
	tt := ui.NewTesterWith(a.view, 1400, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if !a.knowledgeBaseFormOpen || !a.knowledgeBaseOptionsOpen || !tt.HasText("超过页面编辑上限") {
		t.Fatalf("超限提示缺失: form=%v drawer=%v texts=%q", a.knowledgeBaseFormOpen, a.knowledgeBaseOptionsOpen, tt.Texts())
	}
	a.knowledgeBaseCode, a.knowledgeBaseName, a.knowledgeBaseValueTypeLabel = "TEMP", "体温", "列表"
	a.submitKnowledgeBase()
	eventually(t, func() bool { return service.knowledgeNodeUpdateCalls == 1 })
	if service.lastKnowledgeNode.OptionsProvided || len(service.lastKnowledgeNode.Options) != 0 {
		t.Fatalf("超限节点保存不应提交残缺选项: %#v", service.lastKnowledgeNode)
	}
}

func TestKnowledgeBaseTreeSelectionOpensDialogAndFolds(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}},
		knowledgeWorkspaces: map[int64]api.KnowledgeBaseWorkspace{
			2: {Libraries: []api.KnowledgeBase{{ID: 9, Code: "VITAL", Name: "生命体征", Version: 2}}, Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}},
		},
		knowledgeNodes: map[int64]map[int64]api.KnowledgeBaseNodes{
			2: {9: {Nodes: []api.KnowledgeBaseNode{
				{ID: 20, Code: "ROOT", Name: "基础项", ValueType: "text", Version: 1, OrderNum: 1},
				{ID: 21, ParentID: 20, Code: "TEMP", Name: "体温", ValueType: "number", Version: 1, OrderNum: 1},
			}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/knowledge-base", Name: "知识库"})
	tt := ui.NewTesterWith(a.view, 1400, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if !tt.HasText("节点名称") || !tt.HasText("编码") || !tt.HasText("类型") || !tt.HasText("状态") || !tt.HasText("基础项") || !tt.HasText("└ 体温") || a.knowledgeBaseNodeID != 20 || a.knowledgeBaseFormOpen || tt.HasText("标识") {
		t.Fatalf("节点二级表格不应自动打开编辑弹窗: node=%d open=%v texts=%q", a.knowledgeBaseNodeID, a.knowledgeBaseFormOpen, tt.Texts())
	}
	a.selectKnowledgeBaseNode(21)
	tt.Frame()
	if a.adminEditingID != 21 || a.knowledgeBaseCode != "TEMP" || !a.knowledgeBaseFormOpen || !tt.HasText("编辑节点") || !tt.HasText("新增子节点") || !tt.HasText("标识") {
		t.Fatalf("点击节点未打开编辑对话框: id=%d code=%q open=%v texts=%q", a.adminEditingID, a.knowledgeBaseCode, a.knowledgeBaseFormOpen, tt.Texts())
	}
	a.toggleKnowledgeBaseNodeCollapsed(20)
	tt.Frame()
	if tt.HasText("└ 体温") {
		t.Fatalf("折叠后仍显示子节点: %q", tt.Texts())
	}
	if !tt.HasText("基础项") {
		t.Fatalf("折叠后根节点应仍可见: %q", tt.Texts())
	}
}

func TestPlatformFilesAdminUploadDownloadAndProjectSwitch(t *testing.T) {
	dir := t.TempDir()
	uploadPath := filepath.Join(dir, "consent.pdf")
	downloadPath := filepath.Join(dir, "saved.pdf")
	if err := os.WriteFile(uploadPath, []byte("pdf-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		platformFilePages: map[int64]api.PlatformFilePage{
			2: {Files: []api.PlatformFile{{ID: 21, OriginalName: "consent.pdf", Status: "AVAILABLE", Purpose: "SIGNATURE", Version: 3, SizeBytes: 8}}, Total: 1, Page: 1, PageSize: 50, TotalPages: 1},
			3: {Files: []api.PlatformFile{{ID: 33, OriginalName: "lab.png", Status: "UPLOAD_PENDING", Purpose: "PLATFORM", Version: 1}}, Total: 1, Page: 1, PageSize: 50, TotalPages: 1},
		},
		exportedPlatformFile: []byte("downloaded"),
	}
	files := &stubFileDialog{openPath: uploadPath, savePath: downloadPath}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.files = files
	a.async = func(fn func()) { fn() }
	a.openPlatformMenu(api.PortalMenu{Path: "/files", Name: "文件管理"})
	if a.platformFileProjectID != 2 || service.lastAdminProjectID != 2 || a.platformFileTotal != 1 {
		t.Fatalf("文件管理未按默认项目加载: selected=%d request=%d total=%d", a.platformFileProjectID, service.lastAdminProjectID, a.platformFileTotal)
	}
	a.platformFileKeyword, a.platformFileStatus, a.platformFilePurpose, a.platformFilePage, a.platformFilePageSize = "consent", "AVAILABLE", "SIGNATURE", 2, 20
	a.loadPlatformFilesAdmin()
	if service.lastPlatformFileQuery.Keyword != "consent" || service.lastPlatformFileQuery.Status != "AVAILABLE" || service.lastPlatformFileQuery.Purpose != "SIGNATURE" || service.lastPlatformFileQuery.Page != 2 {
		t.Fatalf("筛选分页查询错误: %#v", service.lastPlatformFileQuery)
	}
	a.openPlatformFileUploadForm()
	a.platformFileUploadPath, a.platformFileUploadPurpose = uploadPath, "SIGNATURE"
	a.uploadPlatformFile()
	eventually(t, func() bool { return service.platformFileCompleteCalls == 1 })
	if service.platformFileIntentCalls != 1 || service.platformFileUploadCalls != 1 || service.lastPlatformFileIntent.Purpose != "SIGNATURE" || service.lastPlatformFileIntent.SHA256 == "" || service.lastPlatformFileToken != "upload-secret" || a.platformFileFormOpen {
		t.Fatalf("上传流程错误: intent=%#v token=%q complete=%d open=%v", service.lastPlatformFileIntent, service.lastPlatformFileToken, service.platformFileCompleteCalls, a.platformFileFormOpen)
	}
	a.downloadPlatformFileToPath(api.PlatformFile{ID: 21, OriginalName: "consent.pdf"}, downloadPath)
	eventually(t, func() bool { return service.platformFileDownloadCalls == 1 })
	content, err := os.ReadFile(downloadPath)
	if err != nil || string(content) != "downloaded" {
		t.Fatalf("下载文件错误: %s %v", content, err)
	}
	a.platformFileFormOpen = true
	a.selectPlatformFileProject(3)
	if a.platformFileProjectID != 3 || a.platformFileFormOpen || a.deleteConfirmOpen || a.platformFilePage != 1 || a.platformFiles[0].OriginalName != "lab.png" {
		t.Fatalf("文件项目切换错误: project=%d open=%v page=%d files=%v", a.platformFileProjectID, a.platformFileFormOpen, a.platformFilePage, a.platformFiles)
	}
	a.requestDeleteVersion("files", 33, 1, "lab.png")
	a.confirmDelete()
	eventually(t, func() bool { return service.platformFileQuarantineCalls == 1 })
	if service.lastAdminID != 33 || service.lastPlatformFileVersion != 1 || service.lastAdminProjectID != 3 {
		t.Fatalf("隔离文件错误: id=%d version=%d project=%d", service.lastAdminID, service.lastPlatformFileVersion, service.lastAdminProjectID)
	}
}

func TestPlatformFilesStaleMutationIsDiscarded(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊"}, {ID: 3, Code: "FA", Name: "急救"}},
		platformFilePages: map[int64]api.PlatformFilePage{
			2: {Files: []api.PlatformFile{{ID: 21, OriginalName: "old.pdf"}}, Total: 1, Page: 1, PageSize: 50},
			3: {Files: []api.PlatformFile{{ID: 33, OriginalName: "new.png"}}, Total: 1, Page: 1, PageSize: 50},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openPlatformMenu(api.PortalMenu{Path: "/files", Name: "文件管理"})
	a.selectPlatformFileProject(3)
	queued[0]()
	if a.platformFileProjectID != 3 || len(a.platformFiles) != 0 {
		t.Fatalf("过期加载结果不应回写: project=%d files=%v", a.platformFileProjectID, a.platformFiles)
	}
	queued[1]()
	if a.platformFiles[0].OriginalName != "new.png" {
		t.Fatalf("最新项目结果未写入: %v", a.platformFiles)
	}
}
