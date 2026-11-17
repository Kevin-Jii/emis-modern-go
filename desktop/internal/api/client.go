// Package api 提供 EMIS 桌面端访问统一身份平台所需的最小 HTTP 契约。
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	ErrUnauthorized = errors.New("登录已失效")
	ErrForbidden    = errors.New("没有执行该操作的权限")
)

const (
	maxResponseBytes = 4 << 20
	maxDownloadBytes = 32 << 20
)

// Client 仅访问平台 HTTP API；它不连接数据库，也不复制服务端权限算法。
type Client struct {
	baseURL *url.URL
	http    *http.Client
}

// NewClient 创建 API 客户端。baseURL 应指向统一身份平台，例如 http://127.0.0.1:8921。
func NewClient(baseURL string, transport *http.Client) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("平台地址无效")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("平台地址只支持 HTTP 或 HTTPS")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/"
	if transport == nil {
		transport = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{baseURL: u, http: transport}, nil
}

// Login 使用工号或账号和密码换取访问令牌。
func (c *Client) Login(ctx context.Context, username, password string) (LoginData, error) {
	var result envelope[LoginData]
	err := c.request(ctx, http.MethodPost, "api/v1/auth/login", "", map[string]string{
		"username": strings.TrimSpace(username), "password": password,
	}, &result)
	return result.Data, err
}

// Me 恢复当前令牌对应的用户身份。
func (c *Client) Me(ctx context.Context, token string) (User, error) {
	var result envelope[User]
	err := c.request(ctx, http.MethodGet, "api/v1/auth/me", token, nil, &result)
	return result.Data, err
}

// Projects 获取服务端已经为当前用户授权的项目，不在客户端推导权限。
func (c *Client) Projects(ctx context.Context, token string) ([]Project, error) {
	var result envelope[[]Project]
	err := c.request(ctx, http.MethodGet, "api/v1/projects", token, nil, &result)
	return result.Data, err
}

func (c *Client) CreateProject(ctx context.Context, token string, project Project) (Project, error) {
	var result envelope[Project]
	err := c.request(ctx, http.MethodPost, "api/v1/projects", token, map[string]any{"name": strings.TrimSpace(project.Name), "description": strings.TrimSpace(project.Description), "baseUrl": strings.TrimSpace(project.BaseURL), "enabled": project.Enabled}, &result)
	return result.Data, err
}

func (c *Client) UpdateProject(ctx context.Context, token string, project Project) error {
	if project.ID <= 0 {
		return fmt.Errorf("项目 ID 无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d", project.ID), token, map[string]any{"name": strings.TrimSpace(project.Name), "description": strings.TrimSpace(project.Description), "baseUrl": strings.TrimSpace(project.BaseURL), "enabled": project.Enabled}, &result)
}

func (c *Client) DeleteProject(ctx context.Context, token string, id int64) error {
	if id <= 0 {
		return fmt.Errorf("项目 ID 无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d", id), token, nil, &result)
}

// PortalMenus 获取服务端按当前用户权限过滤后的平台管理菜单。
func (c *Client) PortalMenus(ctx context.Context, token string) ([]PortalMenuGroup, error) {
	var result envelope[[]PortalMenuGroup]
	err := c.request(ctx, http.MethodGet, "api/v1/portal/menus", token, nil, &result)
	return result.Data, err
}

func (c *Client) AdminResources(ctx context.Context, token string) ([]AdminResource, error) {
	var result envelope[[]AdminResource]
	err := c.request(ctx, http.MethodGet, "api/v1/admin/resources", token, nil, &result)
	return result.Data, err
}

func (c *Client) AdminRows(ctx context.Context, token, resource string, projectID int64) (AdminRows, error) {
	if !validAdminResource(resource) {
		return AdminRows{}, fmt.Errorf("管理资源无效")
	}
	query := url.Values{}
	if projectID > 0 {
		query.Set("project_id", fmt.Sprint(projectID))
	}
	path := "api/v1/admin/" + resource
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var result adminRowsEnvelope
	err := c.request(ctx, http.MethodGet, path, token, nil, &result)
	return AdminRows{Rows: result.Data, Total: result.Total}, err
}

func (c *Client) UserAdminOptions(ctx context.Context, token string, projectID int64) (UserAdminOptions, error) {
	if projectID <= 0 {
		return UserAdminOptions{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[UserAdminOptions]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/admin/users/options?project_id=%d", projectID), token, nil, &result)
	return result.Data, err
}

func (c *Client) DepartmentAdminOptions(ctx context.Context, token string, projectID int64) (DepartmentAdminOptions, error) {
	if projectID <= 0 {
		return DepartmentAdminOptions{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[DepartmentAdminOptions]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/admin/departments/options?project_id=%d", projectID), token, nil, &result)
	return result.Data, err
}

func (c *Client) ProjectMenuAdminOptions(ctx context.Context, token string, projectID int64) (ProjectMenuAdminOptions, error) {
	if projectID <= 0 {
		return ProjectMenuAdminOptions{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[ProjectMenuAdminOptions]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/menus/options", projectID), token, nil, &result)
	return result.Data, err
}

func (c *Client) CreateProjectMenu(ctx context.Context, token string, projectID int64, menu ProjectMenu) (ProjectMenu, error) {
	if projectID <= 0 {
		return ProjectMenu{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[ProjectMenu]
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/menus", projectID), token, menu, &result)
	return result.Data, err
}

func (c *Client) UpdateProjectMenu(ctx context.Context, token string, projectID int64, menu ProjectMenu) error {
	if projectID <= 0 || menu.ID <= 0 {
		return fmt.Errorf("项目或菜单 ID 无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/menus/%d", projectID, menu.ID), token, menu, &result)
}

func (c *Client) DeleteProjectMenu(ctx context.Context, token string, projectID, menuID int64) error {
	if projectID <= 0 || menuID <= 0 {
		return fmt.Errorf("项目或菜单 ID 无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/menus/%d", projectID, menuID), token, nil, &result)
}

func (c *Client) BusinessApplicationAdminOptions(ctx context.Context, token string, projectID int64) (BusinessApplicationAdminOptions, error) {
	if projectID <= 0 {
		return BusinessApplicationAdminOptions{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[BusinessApplicationAdminOptions]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/application-center/applications/options", projectID), token, nil, &result)
	return result.Data, err
}

func (c *Client) CreateBusinessApplication(ctx context.Context, token string, projectID int64, application BusinessApplication) (BusinessApplication, error) {
	if projectID <= 0 {
		return BusinessApplication{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[BusinessApplication]
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/application-center/applications", projectID), token, application, &result)
	return result.Data, err
}

func (c *Client) UpdateBusinessApplication(ctx context.Context, token string, projectID int64, application BusinessApplication) (BusinessApplication, error) {
	if projectID <= 0 || application.ID <= 0 {
		return BusinessApplication{}, fmt.Errorf("项目或应用 ID 无效")
	}
	var result envelope[BusinessApplication]
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d", projectID, application.ID), token, application, &result)
	return result.Data, err
}

func (c *Client) DeleteBusinessApplication(ctx context.Context, token string, projectID, applicationID int64) error {
	if projectID <= 0 || applicationID <= 0 {
		return fmt.Errorf("项目或应用 ID 无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d", projectID, applicationID), token, nil, &result)
}

func (c *Client) BusinessApplicationCatalog(ctx context.Context, token string, projectID int64, query string) ([]BusinessApplicationCatalogItem, error) {
	if projectID <= 0 {
		return nil, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[[]BusinessApplicationCatalogItem]
	path := fmt.Sprintf("api/v1/projects/%d/application-center/application-catalog?query=%s", projectID, url.QueryEscape(strings.TrimSpace(query)))
	err := c.request(ctx, http.MethodGet, path, token, nil, &result)
	return result.Data, err
}

func (c *Client) CopyBusinessApplication(ctx context.Context, token string, projectID int64, input BusinessApplicationCopyInput) (BusinessApplication, error) {
	if projectID <= 0 {
		return BusinessApplication{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[BusinessApplication]
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/application-center/application-copies", projectID), token, input, &result)
	return result.Data, err
}

func (c *Client) ListBusinessApplicationMenus(ctx context.Context, token string, projectID, applicationID int64) ([]BusinessApplicationMenu, error) {
	if projectID <= 0 || applicationID <= 0 {
		return nil, fmt.Errorf("项目或应用 ID 无效")
	}
	var result envelope[[]BusinessApplicationMenu]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d/menus", projectID, applicationID), token, nil, &result)
	return result.Data, err
}

func (c *Client) CreateBusinessApplicationMenu(ctx context.Context, token string, projectID, applicationID int64, menu BusinessApplicationMenu) (BusinessApplicationMenu, error) {
	if projectID <= 0 || applicationID <= 0 {
		return BusinessApplicationMenu{}, fmt.Errorf("项目或应用 ID 无效")
	}
	var result envelope[BusinessApplicationMenu]
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d/menus", projectID, applicationID), token, menu, &result)
	return result.Data, err
}

func (c *Client) UpdateBusinessApplicationMenu(ctx context.Context, token string, projectID, applicationID int64, menu BusinessApplicationMenu) (BusinessApplicationMenu, error) {
	if projectID <= 0 || applicationID <= 0 || menu.ID <= 0 {
		return BusinessApplicationMenu{}, fmt.Errorf("项目、应用或菜单 ID 无效")
	}
	var result envelope[BusinessApplicationMenu]
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d/menus/%d", projectID, applicationID, menu.ID), token, menu, &result)
	return result.Data, err
}

func (c *Client) DeleteBusinessApplicationMenu(ctx context.Context, token string, projectID, applicationID, menuID int64) error {
	if projectID <= 0 || applicationID <= 0 || menuID <= 0 {
		return fmt.Errorf("项目、应用或菜单 ID 无效")
	}
	var result envelope[map[string]any]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d/menus/%d", projectID, applicationID, menuID), token, nil, &result)
}

func (c *Client) ReorderBusinessApplicationMenus(ctx context.Context, token string, projectID, applicationID int64, input BusinessApplicationMenuReorderInput) error {
	if projectID <= 0 || applicationID <= 0 {
		return fmt.Errorf("项目或应用 ID 无效")
	}
	var result envelope[map[string]any]
	return c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/application-center/applications/%d/menus/reorder", projectID, applicationID), token, input, &result)
}

func (c *Client) RoleAdminOptions(ctx context.Context, token string, projectID int64) (RoleAdminOptions, error) {
	if projectID <= 0 {
		return RoleAdminOptions{}, fmt.Errorf("项目 ID 无效")
	}
	var result envelope[RoleAdminOptions]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/admin/roles/options?project_id=%d", projectID), token, nil, &result)
	return result.Data, err
}

func (c *Client) RolePolicy(ctx context.Context, token string, projectID, roleID int64) (RolePolicyDetail, error) {
	if projectID <= 0 || roleID <= 0 {
		return RolePolicyDetail{}, fmt.Errorf("项目或角色 ID 无效")
	}
	var result envelope[RolePolicyDetail]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/admin/roles/%d/policy?project_id=%d", roleID, projectID), token, nil, &result)
	return result.Data, err
}

func (c *Client) CreateAdminRow(ctx context.Context, token, resource string, values map[string]string) error {
	if !validAdminResource(resource) {
		return fmt.Errorf("管理资源无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPost, "api/v1/admin/"+resource, token, values, &result)
}

func (c *Client) UpdateAdminRow(ctx context.Context, token, resource string, id int64, values map[string]string) error {
	if !validAdminResource(resource) || id <= 0 {
		return fmt.Errorf("管理资源无效")
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/admin/%s/%d", resource, id), token, values, &result)
}

func (c *Client) DeleteAdminRow(ctx context.Context, token, resource string, id, projectID int64) error {
	if !validAdminResource(resource) || id <= 0 {
		return fmt.Errorf("管理资源无效")
	}
	path := fmt.Sprintf("api/v1/admin/%s/%d", resource, id)
	if projectID > 0 {
		path += "?project_id=" + strconv.FormatInt(projectID, 10)
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, path, token, nil, &result)
}

func validAdminResource(resource string) bool {
	switch resource {
	case "campuses", "users", "roles", "departments", "dictionaries", "dictionary-items", "medications", "files", "configs", "logs":
		return true
	default:
		return false
	}
}

// Notifications 获取当前用户的通知摘要和列表。
func (c *Client) Notifications(ctx context.Context, token string, unreadOnly bool, category string) (NotificationPage, error) {
	status := "all"
	if unreadOnly {
		status = "unread"
	}
	query := url.Values{"status": {status}, "pageNum": {"1"}, "pageSize": {"30"}}
	if category != "" {
		query.Set("category", category)
	}
	var result envelope[NotificationPage]
	err := c.request(ctx, http.MethodGet, "api/v1/notifications?"+query.Encode(), token, nil, &result)
	return result.Data, err
}

// SubscribeNotifications 消费用户级 SSE 摘要流，直到上下文取消或连接断开。
func (c *Client) SubscribeNotifications(ctx context.Context, token string, onSummary func(NotificationSummary)) error {
	u := c.baseURL.ResolveReference(&url.URL{Path: "api/v1/notifications/stream"})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("创建通知订阅失败: %w", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	streamClient := *c.http
	streamClient.Timeout = 0
	resp, err := streamClient.Do(req)
	if err != nil {
		return fmt.Errorf("通知实时连接失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("通知实时连接失败（%d）", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return fmt.Errorf("通知实时连接返回了无效数据")
	}
	// SSE 是无限流；只限制单行/单事件大小，不能用总响应体上限截断长连接。
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 4096), 256<<10)
	event, data := "", ""
	dispatch := func() error {
		if event != "notification-summary" || data == "" {
			event, data = "", ""
			return nil
		}
		var summary NotificationSummary
		if err := json.Unmarshal([]byte(data), &summary); err != nil {
			return fmt.Errorf("通知实时连接返回了无效数据")
		}
		onSummary(summary)
		event, data = "", ""
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if err := dispatch(); err != nil {
				return err
			}
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data += strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("通知实时连接中断: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("通知实时连接已断开")
}

func (c *Client) MarkNotificationRead(ctx context.Context, token string, id int64) error {
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/notifications/%d/read", id), token, nil, &result)
}

func (c *Client) MarkAllNotificationsRead(ctx context.Context, token string) error {
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPut, "api/v1/notifications/read-all", token, nil, &result)
}

// UpdateProfile 更新当前账户资料并返回服务端规范化后的用户字段。
func (c *Client) UpdateProfile(ctx context.Context, token, realName, phone, email string) (User, error) {
	var result envelope[User]
	err := c.request(ctx, http.MethodPut, "api/v1/auth/profile", token, map[string]string{
		"realName": strings.TrimSpace(realName), "phonenumber": strings.TrimSpace(phone), "email": strings.TrimSpace(email),
	}, &result)
	return result.Data, err
}

// ChangePassword 修改当前账户密码；密码只存在于请求生命周期中。
func (c *Client) ChangePassword(ctx context.Context, token, currentPassword, newPassword string) error {
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPut, "api/v1/auth/password", token, map[string]string{
		"currentPassword": currentPassword, "newPassword": newPassword,
	}, &result)
}

// ResolveURL 将平台内相对路径解析为绝对 URL。
func (c *Client) ResolveURL(path string) (string, error) {
	reference, err := url.Parse(strings.TrimSpace(path))
	if err != nil {
		return "", fmt.Errorf("平台菜单地址无效")
	}
	resolved := c.baseURL.ResolveReference(reference)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return "", fmt.Errorf("平台菜单地址无效")
	}
	return resolved.String(), nil
}

// Logout 吊销当前访问令牌。
func (c *Client) Logout(ctx context.Context, token string) error {
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodPost, "api/v1/auth/logout", token, nil, &result)
}

// ListKnowledgeDictionary 分页查询手术或疾病字典，查询参数使用 q、status、page 和 pageSize。
func (c *Client) ListKnowledgeDictionary(ctx context.Context, token, resource string, projectID int64, query KnowledgeDictionaryQuery) (KnowledgeDictionaryPage, error) {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return KnowledgeDictionaryPage{}, err
	}
	values := url.Values{}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		values.Set("q", keyword)
	}
	if status := strings.TrimSpace(query.Status); status != "" {
		values.Set("status", status)
	}
	if query.Page > 0 {
		values.Set("page", strconv.Itoa(query.Page))
	}
	if query.PageSize > 0 {
		values.Set("pageSize", strconv.Itoa(query.PageSize))
	}
	path := fmt.Sprintf("api/v1/projects/%d/%s", projectID, resource)
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var result envelope[KnowledgeDictionaryPage]
	err = c.request(ctx, http.MethodGet, path, token, nil, &result)
	return result.Data, err
}

// CreateKnowledgeDictionaryEntry 新增手术或疾病字典条目。
func (c *Client) CreateKnowledgeDictionaryEntry(ctx context.Context, token, resource string, projectID int64, input KnowledgeDictionaryMutation) (KnowledgeDictionaryEntry, error) {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return KnowledgeDictionaryEntry{}, err
	}
	var result envelope[KnowledgeDictionaryEntry]
	err = c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/%s", projectID, resource), token, input, &result)
	return result.Data, err
}

// GetKnowledgeDictionaryEntry 按条目 ID 查询手术或疾病字典条目。
func (c *Client) GetKnowledgeDictionaryEntry(ctx context.Context, token, resource string, projectID, entryID int64) (KnowledgeDictionaryEntry, error) {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return KnowledgeDictionaryEntry{}, err
	}
	var result envelope[KnowledgeDictionaryEntry]
	err = c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/%s/%d", projectID, resource, entryID), token, nil, &result)
	return result.Data, err
}

// UpdateKnowledgeDictionaryEntry 更新手术或疾病字典条目，必须携带有效 version。
func (c *Client) UpdateKnowledgeDictionaryEntry(ctx context.Context, token, resource string, projectID, entryID int64, input KnowledgeDictionaryMutation) (KnowledgeDictionaryEntry, error) {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return KnowledgeDictionaryEntry{}, err
	}
	var result envelope[KnowledgeDictionaryEntry]
	err = c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/%s/%d", projectID, resource, entryID), token, input, &result)
	return result.Data, err
}

// DeleteKnowledgeDictionaryEntry 删除手术或疾病字典条目。
func (c *Client) DeleteKnowledgeDictionaryEntry(ctx context.Context, token, resource string, projectID, entryID int64) error {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return err
	}
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/%s/%d", projectID, resource, entryID), token, nil, &result)
}

// ImportKnowledgeDictionary 上传一个 XLSX 文件导入字典条目，表单字段名为 file。
func (c *Client) ImportKnowledgeDictionary(ctx context.Context, token, resource string, projectID int64, filename string, data []byte) (KnowledgeDictionaryImportResult, error) {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return KnowledgeDictionaryImportResult{}, err
	}
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, strings.ReplaceAll(filepath.Base(filename), `"`, "")))
	header.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	part, err := writer.CreatePart(header)
	if err != nil {
		return KnowledgeDictionaryImportResult{}, fmt.Errorf("编码导入文件失败: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return KnowledgeDictionaryImportResult{}, fmt.Errorf("编码导入文件失败: %w", err)
	}
	if err := writer.Close(); err != nil {
		return KnowledgeDictionaryImportResult{}, fmt.Errorf("编码导入文件失败: %w", err)
	}
	var result envelope[KnowledgeDictionaryImportResult]
	err = c.requestMultipart(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/%s/import", projectID, resource), token, writer.FormDataContentType(), body, &result)
	return result.Data, err
}

// ExportKnowledgeDictionary 下载手术或疾病字典 Excel。
func (c *Client) ExportKnowledgeDictionary(ctx context.Context, token, resource string, projectID int64) (string, []byte, error) {
	resource, err := knowledgeDictionaryAPIResource(resource)
	if err != nil {
		return "", nil, err
	}
	return c.requestDownload(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/%s/export", projectID, resource), token)
}

func knowledgeDictionaryAPIResource(resource string) (string, error) {
	switch strings.Trim(strings.TrimSpace(resource), "/") {
	case "surgery-dictionary", "disease-dictionary":
		return strings.Trim(strings.TrimSpace(resource), "/"), nil
	default:
		return "", fmt.Errorf("字典类型无效")
	}
}

// KnowledgeBaseWorkspace 加载知识库管理页的目录、部门、字典类型和权限。
func (c *Client) KnowledgeBaseWorkspace(ctx context.Context, token string, projectID, departmentID int64) (KnowledgeBaseWorkspace, error) {
	path := fmt.Sprintf("api/v1/projects/%d/knowledge-base/management", projectID)
	if departmentID > 0 {
		path += "?departmentId=" + strconv.FormatInt(departmentID, 10)
	}
	var result envelope[KnowledgeBaseWorkspace]
	err := c.request(ctx, http.MethodGet, path, token, nil, &result)
	return result.Data, err
}

// ListKnowledgeBaseLibraries 列出项目下全部知识库目录，含停用项。
func (c *Client) ListKnowledgeBaseLibraries(ctx context.Context, token string, projectID int64) (KnowledgeBaseWorkspace, error) {
	var result envelope[KnowledgeBaseWorkspace]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries", projectID), token, nil, &result)
	return result.Data, err
}

// CreateKnowledgeBase 创建知识库目录。
func (c *Client) CreateKnowledgeBase(ctx context.Context, token string, projectID int64, input KnowledgeBase) (KnowledgeBase, error) {
	var result envelope[KnowledgeBase]
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries", projectID), token, input, &result)
	return result.Data, err
}

// GetKnowledgeBase 按 ID 查询知识库目录。
func (c *Client) GetKnowledgeBase(ctx context.Context, token string, projectID, knowledgeBaseID int64) (KnowledgeBase, error) {
	var result envelope[KnowledgeBase]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d", projectID, knowledgeBaseID), token, nil, &result)
	return result.Data, err
}

// UpdateKnowledgeBase 更新知识库目录，必须携带有效 version。
func (c *Client) UpdateKnowledgeBase(ctx context.Context, token string, projectID int64, input KnowledgeBase) (KnowledgeBase, error) {
	var result envelope[KnowledgeBase]
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d", projectID, input.ID), token, input, &result)
	return result.Data, err
}

// DeleteKnowledgeBase 删除知识库目录。
func (c *Client) DeleteKnowledgeBase(ctx context.Context, token string, projectID, knowledgeBaseID int64) error {
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d", projectID, knowledgeBaseID), token, nil, &result)
}

// ListKnowledgeBaseNodes 列出指定知识库的全部节点，含停用项和选项。
func (c *Client) ListKnowledgeBaseNodes(ctx context.Context, token string, projectID, knowledgeBaseID int64) (KnowledgeBaseNodes, error) {
	var result envelope[KnowledgeBaseNodes]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/nodes", projectID, knowledgeBaseID), token, nil, &result)
	return result.Data, err
}

// CreateKnowledgeBaseNode 创建知识库节点。
func (c *Client) CreateKnowledgeBaseNode(ctx context.Context, token string, projectID, knowledgeBaseID int64, input KnowledgeBaseNodeMutation) (KnowledgeBaseNode, error) {
	var result envelope[KnowledgeBaseNode]
	err := c.request(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/nodes", projectID, knowledgeBaseID), token, input, &result)
	return result.Data, err
}

// GetKnowledgeBaseNode 按 ID 查询知识库节点；选项超过页面编辑上限时可能被省略。
func (c *Client) GetKnowledgeBaseNode(ctx context.Context, token string, projectID, knowledgeBaseID, nodeID int64) (KnowledgeBaseNode, error) {
	var result envelope[KnowledgeBaseNode]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/nodes/%d", projectID, knowledgeBaseID, nodeID), token, nil, &result)
	return result.Data, err
}

// UpdateKnowledgeBaseNode 更新知识库节点，必须携带有效 version。选项随 Options 字段提交。
func (c *Client) UpdateKnowledgeBaseNode(ctx context.Context, token string, projectID, knowledgeBaseID, nodeID int64, input KnowledgeBaseNodeMutation) (KnowledgeBaseNode, error) {
	var result envelope[KnowledgeBaseNode]
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/nodes/%d", projectID, knowledgeBaseID, nodeID), token, input, &result)
	return result.Data, err
}

// DeleteKnowledgeBaseNode 删除知识库节点。
func (c *Client) DeleteKnowledgeBaseNode(ctx context.Context, token string, projectID, knowledgeBaseID, nodeID int64) error {
	var result envelope[json.RawMessage]
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/nodes/%d", projectID, knowledgeBaseID, nodeID), token, nil, &result)
}

// KnowledgeBaseDepartmentGrants 读取某部门已授权的知识库 ID。
func (c *Client) KnowledgeBaseDepartmentGrants(ctx context.Context, token string, projectID, departmentID int64) (KnowledgeBaseDepartmentGrants, error) {
	var result envelope[KnowledgeBaseDepartmentGrants]
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/departments/%d/permissions", projectID, departmentID), token, nil, &result)
	return result.Data, err
}

// SetKnowledgeBaseDepartmentGrants 保存某部门可使用的知识库。
func (c *Client) SetKnowledgeBaseDepartmentGrants(ctx context.Context, token string, projectID, departmentID int64, knowledgeBaseIDs []int64) (KnowledgeBaseDepartmentGrants, error) {
	var result envelope[KnowledgeBaseDepartmentGrants]
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/departments/%d/permissions", projectID, departmentID), token, map[string]any{"knowledgeBaseIds": knowledgeBaseIDs}, &result)
	return result.Data, err
}

// ImportKnowledgeBase 上传一个或多个 XLSX 文件导入知识库或节点选项，表单字段名为 file。
func (c *Client) ImportKnowledgeBase(ctx context.Context, token string, projectID, knowledgeBaseID, nodeID int64, filename string, data []byte) (KnowledgeBaseImportResult, error) {
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	if knowledgeBaseID > 0 {
		_ = writer.WriteField("knowledgeBaseId", strconv.FormatInt(knowledgeBaseID, 10))
	}
	if nodeID > 0 {
		_ = writer.WriteField("nodeId", strconv.FormatInt(nodeID, 10))
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, strings.ReplaceAll(filepath.Base(filename), `"`, "")))
	header.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	part, err := writer.CreatePart(header)
	if err != nil {
		return KnowledgeBaseImportResult{}, fmt.Errorf("编码导入文件失败: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return KnowledgeBaseImportResult{}, fmt.Errorf("编码导入文件失败: %w", err)
	}
	if err := writer.Close(); err != nil {
		return KnowledgeBaseImportResult{}, fmt.Errorf("编码导入文件失败: %w", err)
	}
	var result envelope[KnowledgeBaseImportResult]
	err = c.requestMultipart(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/import", projectID), token, writer.FormDataContentType(), body, &result)
	return result.Data, err
}

// ExportKnowledgeBase 导出知识库目录 Excel。
func (c *Client) ExportKnowledgeBase(ctx context.Context, token string, projectID, knowledgeBaseID int64) (string, []byte, error) {
	return c.requestDownload(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/export", projectID, knowledgeBaseID), token)
}

// ExportKnowledgeBaseNodeOptions 导出知识库节点选项 Excel。
func (c *Client) ExportKnowledgeBaseNodeOptions(ctx context.Context, token string, projectID, knowledgeBaseID, nodeID int64) (string, []byte, error) {
	return c.requestDownload(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/knowledge-base/management/libraries/%d/nodes/%d/options/export", projectID, knowledgeBaseID, nodeID), token)
}

// ListPlatformFiles 分页查询项目文件，支持文件名关键词、状态和用途筛选。
func (c *Client) ListPlatformFiles(ctx context.Context, token string, projectID int64, query PlatformFileQuery) (PlatformFilePage, error) {
	values := url.Values{}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		values.Set("q", keyword)
	}
	if status := strings.TrimSpace(query.Status); status != "" {
		values.Set("status", status)
	}
	if purpose := strings.TrimSpace(query.Purpose); purpose != "" {
		values.Set("purpose", purpose)
	}
	if query.Page > 0 {
		values.Set("page", strconv.Itoa(query.Page))
	}
	if query.PageSize > 0 {
		values.Set("pageSize", strconv.Itoa(query.PageSize))
	}
	path := fmt.Sprintf("api/v1/projects/%d/files", projectID)
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var result envelope[PlatformFilePage]
	err := c.request(ctx, http.MethodGet, path, token, nil, &result)
	return result.Data, err
}

// CreatePlatformFileIntent 创建文件上传意图。响应中的 uploadToken 只应在上传流程内部使用。
func (c *Client) CreatePlatformFileIntent(ctx context.Context, token string, projectID int64, input PlatformFileIntentInput) (PlatformFileIntent, error) {
	var result platformFileDataEnvelope[PlatformFileIntent]
	err := c.requestPlatformFile(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/files/upload-intents", projectID), token, input, nil, &result)
	return result.Data, err
}

// UploadPlatformFileContent 使用上传令牌写入文件内容。token 通过请求头传递，不得写入日志。
func (c *Client) UploadPlatformFileContent(ctx context.Context, token, uploadToken string, projectID, fileID int64, body io.Reader, size int64) (PlatformFile, error) {
	var result platformFileDataEnvelope[PlatformFile]
	err := c.requestPlatformFileBody(ctx, http.MethodPut, fmt.Sprintf("api/v1/projects/%d/files/%d/content", projectID, fileID), token, uploadToken, "application/octet-stream", body, size, nil, &result)
	return result.Data, err
}

// CompletePlatformFile 完成文件上传。
func (c *Client) CompletePlatformFile(ctx context.Context, token, uploadToken string, projectID, fileID int64, checksum string) (PlatformFile, error) {
	var result platformFileDataEnvelope[PlatformFile]
	err := c.requestPlatformFile(ctx, http.MethodPost, fmt.Sprintf("api/v1/projects/%d/files/%d/complete", projectID, fileID), token, map[string]string{"sha256": checksum}, map[string]string{"X-Upload-Token": uploadToken}, &result)
	return result.Data, err
}

// DownloadPlatformFile 下载已完成的平台文件。
func (c *Client) DownloadPlatformFile(ctx context.Context, token string, projectID, fileID int64) (string, []byte, error) {
	return c.requestBinary(ctx, http.MethodGet, fmt.Sprintf("api/v1/projects/%d/files/%d/download", projectID, fileID), token)
}

// QuarantinePlatformFile 隔离文件，必须通过 If-Match 提交当前 version。
func (c *Client) QuarantinePlatformFile(ctx context.Context, token string, projectID, fileID, version int64) (PlatformFile, error) {
	var result platformFileDataEnvelope[PlatformFile]
	err := c.requestPlatformFile(ctx, http.MethodDelete, fmt.Sprintf("api/v1/projects/%d/files/%d", projectID, fileID), token, nil, map[string]string{"If-Match": strconv.FormatInt(version, 10)}, &result)
	return result.Data, err
}

type platformFileDataEnvelope[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (e *platformFileDataEnvelope[T]) responseCode() int {
	if e.Error != nil && strings.TrimSpace(e.Error.Code) != "" && e.Code == 0 {
		return 0
	}
	if e.Code != 0 {
		return e.Code
	}
	return http.StatusOK
}

func (e *platformFileDataEnvelope[T]) responseMessage() string {
	if e.Error != nil && strings.TrimSpace(e.Error.Message) != "" {
		return e.Error.Message
	}
	return e.Message
}

func (c *Client) requestPlatformFile(ctx context.Context, method, path, token string, body any, headers map[string]string, target responseEnvelope) error {
	var source io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("编码请求失败: %w", err)
		}
		source = bytes.NewReader(encoded)
	}
	uploadToken := ""
	if headers != nil {
		uploadToken = headers["X-Upload-Token"]
	}
	return c.requestPlatformFileBody(ctx, method, path, token, uploadToken, "application/json", source, 0, headers, target)
}

func (c *Client) requestPlatformFileBody(ctx context.Context, method, path, token, uploadToken, contentType string, body io.Reader, size int64, headers map[string]string, target responseEnvelope) error {
	reference, err := url.Parse(path)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL.ResolveReference(reference).String(), body)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" && body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if uploadToken = strings.TrimSpace(uploadToken); uploadToken != "" {
		req.Header.Set("X-Upload-Token", uploadToken)
	}
	for key, value := range headers {
		if key == "" || strings.TrimSpace(value) == "" {
			continue
		}
		req.Header.Set(key, value)
	}
	if size > 0 {
		req.ContentLength = size
	}
	return c.doJSON(req, target, maxResponseBytes)
}

func (c *Client) requestBinary(ctx context.Context, method, path, token string) (string, []byte, error) {
	reference, err := url.Parse(path)
	if err != nil {
		return "", nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL.ResolveReference(reference).String(), nil)
	if err != nil {
		return "", nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/octet-stream, application/json, */*")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("无法连接身份认证平台: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("读取平台响应失败: %w", err)
	}
	if len(data) > maxDownloadBytes {
		return "", nil, fmt.Errorf("平台响应超过大小限制")
	}
	contentType := resp.Header.Get("Content-Type")
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || strings.Contains(contentType, "application/json") {
		var result envelope[json.RawMessage]
		if err := json.Unmarshal(data, &result); err != nil {
			var fileError platformFileDataEnvelope[json.RawMessage]
			if json.Unmarshal(data, &fileError) == nil {
				if resp.StatusCode < 200 || resp.StatusCode >= 300 {
					message := strings.TrimSpace(fileError.responseMessage())
					if message == "" {
						message = fmt.Sprintf("平台请求失败（%d）", resp.StatusCode)
					}
					return "", nil, &Error{Status: resp.StatusCode, Message: message}
				}
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return "", nil, fmt.Errorf("平台请求失败（%d）", resp.StatusCode)
			}
			return "", nil, fmt.Errorf("平台返回了无效数据")
		}
		if err := interpretResponse(resp.StatusCode, &result); err != nil {
			return "", nil, err
		}
		if strings.Contains(contentType, "application/json") && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
			return "", nil, interpretResponse(resp.StatusCode, &result)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", nil, interpretResponse(resp.StatusCode, &result)
		}
		if strings.Contains(contentType, "application/json") && result.Code != 0 && result.Code != http.StatusOK {
			return "", nil, interpretResponse(resp.StatusCode, &result)
		}
		if strings.Contains(contentType, "application/json") && (result.Code == http.StatusOK || result.Code == 0) && len(result.Data) == 0 {
			return filenameFromDisposition(resp.Header.Get("Content-Disposition")), data, nil
		}
	}
	return filenameFromDisposition(resp.Header.Get("Content-Disposition")), data, nil
}

func (c *Client) request(ctx context.Context, method, path, token string, body any, target responseEnvelope) error {
	var source io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("编码请求失败: %w", err)
		}
		source = bytes.NewReader(encoded)
	}
	reference, err := url.Parse(path)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	u := c.baseURL.ResolveReference(reference)
	req, err := http.NewRequestWithContext(ctx, method, u.String(), source)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接身份认证平台: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("读取平台响应失败: %w", err)
	}
	if len(data) > maxResponseBytes {
		return fmt.Errorf("平台响应超过大小限制")
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("平台返回了无效数据")
	}
	if resp.StatusCode == http.StatusUnauthorized || target.responseCode() == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode == http.StatusForbidden || target.responseCode() == http.StatusForbidden {
		return ErrForbidden
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || target.responseCode() != http.StatusOK {
		message := strings.TrimSpace(target.responseMessage())
		if message == "" || strings.EqualFold(message, "success") {
			message = fmt.Sprintf("平台请求失败（%d）", resp.StatusCode)
		}
		return &Error{Status: resp.StatusCode, Code: target.responseCode(), Message: message}
	}
	return nil
}

type adminRowsEnvelope struct {
	Code    int              `json:"code"`
	Message string           `json:"message"`
	Data    []map[string]any `json:"data"`
	Total   int              `json:"total"`
}

func (e *adminRowsEnvelope) responseCode() int       { return e.Code }
func (e *adminRowsEnvelope) responseMessage() string { return e.Message }

type responseEnvelope interface {
	responseCode() int
	responseMessage() string
}

type envelope[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

func (e *envelope[T]) responseCode() int       { return e.Code }
func (e *envelope[T]) responseMessage() string { return e.Message }

// Error 是服务端返回且可直接展示给用户的业务错误。
type Error struct {
	Status  int
	Code    int
	Message string
}

func (e *Error) Error() string { return e.Message }

func (c *Client) requestMultipart(ctx context.Context, method, path, token, contentType string, body io.Reader, target responseEnvelope) error {
	reference, err := url.Parse(path)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL.ResolveReference(reference).String(), body)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.doJSON(req, target, maxResponseBytes)
}

func (c *Client) requestDownload(ctx context.Context, method, path, token string) (string, []byte, error) {
	reference, err := url.Parse(path)
	if err != nil {
		return "", nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL.ResolveReference(reference).String(), nil)
	if err != nil {
		return "", nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet, application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("无法连接身份认证平台: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("读取平台响应失败: %w", err)
	}
	if len(data) > maxDownloadBytes {
		return "", nil, fmt.Errorf("平台响应超过大小限制")
	}
	contentType := resp.Header.Get("Content-Type")
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || strings.Contains(contentType, "application/json") {
		var result envelope[json.RawMessage]
		if err := json.Unmarshal(data, &result); err != nil {
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return "", nil, fmt.Errorf("平台请求失败（%d）", resp.StatusCode)
			}
			return "", nil, fmt.Errorf("平台返回了无效数据")
		}
		if err := interpretResponse(resp.StatusCode, &result); err != nil {
			return "", nil, err
		}
	}
	return filenameFromDisposition(resp.Header.Get("Content-Disposition")), data, nil
}

func (c *Client) doJSON(req *http.Request, target responseEnvelope, limit int) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接身份认证平台: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return fmt.Errorf("读取平台响应失败: %w", err)
	}
	if len(data) > limit {
		return fmt.Errorf("平台响应超过大小限制")
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("平台返回了无效数据")
	}
	return interpretResponse(resp.StatusCode, target)
}

func interpretResponse(status int, target responseEnvelope) error {
	if status == http.StatusUnauthorized || target.responseCode() == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if status == http.StatusForbidden || target.responseCode() == http.StatusForbidden {
		return ErrForbidden
	}
	if status < 200 || status >= 300 || target.responseCode() != http.StatusOK {
		message := strings.TrimSpace(target.responseMessage())
		if message == "" || strings.EqualFold(message, "success") {
			message = fmt.Sprintf("平台请求失败（%d）", status)
		}
		return &Error{Status: status, Code: target.responseCode(), Message: message}
	}
	return nil
}

func filenameFromDisposition(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType("attachment; " + strings.TrimPrefix(strings.TrimSpace(header), "attachment;"))
	if err != nil {
		_, params, err = mime.ParseMediaType(header)
	}
	if err == nil {
		if name := strings.TrimSpace(params["filename*"]); name != "" {
			return name
		}
		if name := strings.TrimSpace(params["filename"]); name != "" {
			return name
		}
	}
	return ""
}
