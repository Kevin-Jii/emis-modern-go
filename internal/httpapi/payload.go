// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：payload.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/internal/model"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// parsePayload 合并 URL 查询参数与最多 4 MiB 的 JSON 或表单请求体，并把数组值保留为多值参数。
func parsePayload(r *http.Request) (url.Values, error) {
	values := r.URL.Query()
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return values, nil
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		for key, value := range payload {
			if items, ok := value.([]any); ok {
				values.Del(key)
				if len(items) == 0 {
					// 空数组保留存在标记，区分「未携带」与「显式清空」
					//（如 campusIds: [] 清除院区配置）。
					values.Add(key, "")
				}
				for _, item := range items {
					values.Add(key, fmt.Sprint(item))
				}
				continue
			}
			values.Set(key, fmt.Sprint(value))
		}
		return values, nil
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, err
	}
	for key, value := range form {
		values[key] = value
	}
	return values, nil
}

// firstValue 按候选键顺序返回首个去除空白后仍非空的参数值。
func firstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

// projectFromPayload 从兼容字段名构建项目输入，并忽略应由服务端生成的项目编码和系统标识。
func projectFromPayload(payload url.Values) model.Project {
	enabled, err := strconv.ParseBool(firstValue(payload, "enabled"))
	if err != nil {
		enabled = true
	}
	payload.Del("code")
	payload.Del("systemId")
	payload.Del("system_id")
	return model.Project{Code: firstValue(payload, "code"), Name: firstValue(payload, "name"), Description: firstValue(payload, "description"), BaseURL: firstValue(payload, "baseUrl", "base_url"), SystemID: firstValue(payload, "systemId", "system_id"), Enabled: enabled}
}

// menuFromPayload 构建菜单，并保持调用方约定的输入、输出和错误边界。
func menuFromPayload(payload url.Values) model.Menu {
	return model.Menu{
		ParentID:     int64Value(firstValue(payload, "parentId", "parent_id")),
		Name:         firstValue(payload, "menuName", "menu_name"),
		Path:         firstValue(payload, "path"),
		Component:    firstValue(payload, "component"),
		MenuType:     defaultString(firstValue(payload, "menuType", "menu_type"), "C"),
		ModuleCode:   firstValue(payload, "moduleCode", "module_code"),
		CustomAction: firstValue(payload, "customAction", "custom_action"),
		Icon:         firstValue(payload, "icon"),
		OrderNum:     int(int64Value(firstValue(payload, "orderNum", "order_num"))),
		Visible:      defaultString(firstValue(payload, "visible"), "0"),
		Status:       defaultString(firstValue(payload, "status"), "0"),
		Layout:       firstValue(payload, "layout"),
		CampusIDs:    campusIDsFromPayload(payload),
	}
}

// campusIDsFromPayload 解析菜单适用院区：未携带 campusIds 返回 nil
// （保持现有配置）；携带（含空数组/空串）返回集合，空集合 = 全部院区适用。
func campusIDsFromPayload(payload url.Values) []int64 {
	values, present := payload["campusIds"]
	if !present {
		values, present = payload["campus_ids"]
	}
	if !present {
		return nil
	}
	ids := make([]int64, 0, len(values))
	seen := make(map[int64]bool, len(values))
	for _, value := range values {
		for item := range strings.SplitSeq(value, ",") {
			id := int64Value(item)
			if id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// campusIDsOrEmpty 保证 JSON 输出为 [] 而非 null。
func campusIDsOrEmpty(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// int64Value 把去除空白后的十进制文本转换为 int64，格式无效时按零值处理。
func int64Value(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// defaultString 在输入为空白时返回默认值，否则保留原始输入。
func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// payloadValues 解析查询串、表单或 JSON 请求体，并把同名多值以逗号连接为存储层使用的单值映射。
func payloadValues(r *http.Request) (map[string]string, error) {
	payload, err := parsePayload(r)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(payload))
	for key, items := range payload {
		values[key] = strings.Join(items, ",")
	}
	return values, nil
}

// resourceTable 执行资源表格，并保持调用方约定的输入、输出和错误边界。
// resourceTables 资源到物理表与主键字段的统一登记表。
var resourceTables = map[string]struct{ table, idField string }{
	"campuses": {"campuses", "campus_id"}, "projects": {"projects", "project_id"},
	"users": {"users", "user_id"}, "roles": {"roles", "role_id"},
	"departments": {"departments", "dept_id"}, "dictionaries": {"dict_types", "dict_id"},
	"dictionary-items": {"dict_data", "dict_code"}, "medications": {"medications", "medication_id"},
	"files": {"files", "file_id"}, "configs": {"configs", "config_id"}, "logs": {"audit_logs", "log_id"},
}

func resourceTable(resource string) string { return resourceTables[resource].table }

func resourceIDField(resource string) string { return resourceTables[resource].idField }
