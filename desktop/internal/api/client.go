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
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrUnauthorized = errors.New("登录已失效")
	ErrForbidden    = errors.New("没有执行该操作的权限")
)

const maxResponseBytes = 4 << 20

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
