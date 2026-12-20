// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui_forms.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/frontend/views"
	"fmt"
	"net/url"
	"strings"
)

// resourceFormMode 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormMode(action string) string {
	if action == "create" {
		return "create"
	}
	return "edit"
}

// resourceActionLabel 生成资源操作标签，并保持调用方约定的输入、输出和错误边界。
func resourceActionLabel(action string) string { return actionLabel(action, "资源") }

// actionLabel 按动作生成维护类标签，未知动作回退维护。
func actionLabel(action, noun string) string {
	verb := map[string]string{"create": "创建", "update": "更新", "delete": "删除"}[action]
	if verb == "" {
		verb = "维护"
	}
	return verb + noun
}

// filterSlice 按谓词过滤切片，保留原顺序，空结果返回空切片。
func filterSlice[T any](items []T, keep func(T) bool) []T {
	filtered := make([]T, 0, len(items))
	for _, item := range items {
		if keep(item) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// formValuesFromPayload 把多值参数以逗号连接为存储层单值映射：JSON 数组
// （如 campusIds: [1,2]、roleIds: [..]）与逗号串形态统一，显式空数组
// 保留空串存在标记（清空语义），未携带字段不出现（保持现有配置）。
func formValuesFromPayload(values url.Values) map[string]string {
	result := make(map[string]string, len(values))
	for key, items := range values {
		result[key] = strings.Join(items, ",")
	}
	return result
}

// stringValuesToURLValues 执行地址，并保持调用方约定的输入、输出和错误边界。
func stringValuesToURLValues(values map[string]string) url.Values {
	result := make(url.Values, len(values))
	for key, value := range values {
		result.Set(key, value)
	}
	return result
}

// resourceFormDefaults 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormDefaults(fields []views.ResourceField) map[string]string {
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		if len(field.Options) > 0 {
			values[field.Key] = field.Options[0].Value
		}
	}
	return values
}

// resourceFormValues 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormValues(row map[string]any, fields []views.ResourceField) map[string]string {
	values := resourceFormDefaults(fields)
	for _, field := range fields {
		key := field.RowKey
		if key == "" {
			key = snakeCase(field.Key)
		}
		if value, exists := row[key]; exists {
			values[field.Key] = fmt.Sprint(value)
		}
	}
	return values
}

// filterResourceRows 构建筛选资源，并保持调用方约定的输入、输出和错误边界。
func filterResourceRows(resource string, rows []map[string]any, query string) []map[string]any {
	if strings.TrimSpace(query) == "" {
		return rows
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if resource == "departments" {
		return filterDepartmentRows(rows, needle)
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if resourceRowMatches(row, needle) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// filterDepartmentRows 构建筛选部门，并保持调用方约定的输入、输出和错误边界。
func filterDepartmentRows(rows []map[string]any, needle string) []map[string]any {
	byID := make(map[int64]map[string]any, len(rows))
	selected := make(map[int64]bool, len(rows))
	for _, row := range rows {
		if id := int64Value(fmt.Sprint(row["dept_id"])); id > 0 {
			byID[id] = row
		}
	}
	for _, row := range rows {
		if !resourceRowMatches(row, needle) {
			continue
		}
		id := int64Value(fmt.Sprint(row["dept_id"]))
		for id > 0 && !selected[id] {
			selected[id] = true
			parent, exists := byID[id]
			if !exists {
				break
			}
			id = int64Value(fmt.Sprint(parent["parent_id"]))
		}
	}
	filtered := make([]map[string]any, 0, len(selected))
	for _, row := range rows {
		if selected[int64Value(fmt.Sprint(row["dept_id"]))] {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// resourceRowMatches 执行资源，并保持调用方约定的输入、输出和错误边界。
func resourceRowMatches(row map[string]any, needle string) bool {
	for key, value := range row {
		if strings.HasPrefix(key, "_") {
			continue
		}
		if strings.Contains(strings.ToLower(fmt.Sprint(value)), needle) {
			return true
		}
	}
	return false
}

// redirectWithNotice 在保留原查询参数的情况下追加 URL 编码后的页面提示信息。
func redirectWithNotice(path, notice string) string {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "notice=" + url.QueryEscape(notice)
}

// mutationSuccessMessage 执行变更消息，并保持调用方约定的输入、输出和错误边界。
func mutationSuccessMessage(action string) string {
	if action == "delete" {
		return "删除成功"
	}
	return "保存成功"
}

// mutationFailureMessage 执行变更消息，并保持调用方约定的输入、输出和错误边界。
func mutationFailureMessage(action string, err error) string {
	prefix := "保存失败："
	if action == "delete" {
		prefix = "删除失败："
	}
	return prefix + mutationFailureReason(err)
}

// mutationFailureReason 执行变更，并保持调用方约定的输入、输出和错误边界。
func mutationFailureReason(err error) string {
	if err == nil {
		return "未知错误"
	}
	raw := strings.TrimSpace(err.Error())
	lower := strings.ToLower(raw)
	translations := map[string]string{
		"record not found":                           "记录不存在或已被删除",
		"module code is required":                    "业务模块编码不能为空",
		"custom action is required for button menus": "按钮菜单必须填写自定义按钮编码",
		"project administrator roles can only be changed by the platform administrator": "项目管理员角色只能由平台超级管理员修改",
		"role cannot delegate to itself":                                                "上级角色不能选择当前角色",
		"role delegation cannot contain a cycle":                                        "角色委托关系不能形成循环",
		"role still has delegated child roles":                                          "当前角色仍有下级委托角色，请先调整下级角色",
		"valid until must be after valid from":                                          "失效时间必须晚于生效时间",
		"invalid data scope":                                                            "数据范围设置无效",
		"invalid time policy":                                                           "角色生效时间设置无效",
		"resource is read-only or unsupported":                                          "该资源不支持当前操作",
		"password is required":                                                          "密码不能为空",
		"project is required":                                                           "必须选择所属项目",
		"project, drug code and drug name are required":                                 "必须选择项目并填写药品编码和药品名称",
	}
	if translated, exists := translations[lower]; exists {
		return translated
	}
	if strings.Contains(lower, "duplicate entry") || strings.Contains(lower, "error 1062") {
		return "存在重复数据，请检查名称、账号、工号或唯一编码"
	}
	if strings.Contains(lower, "foreign key constraint") || strings.Contains(lower, "error 1451") || strings.Contains(lower, "error 1452") {
		return "关联数据不存在，或当前记录仍被其他数据引用"
	}
	if strings.Contains(lower, "data too long") {
		return "输入内容超过允许长度"
	}
	if strings.Contains(lower, "cannot be null") {
		return "必填内容不能为空"
	}
	if strings.Contains(lower, "sql:") || strings.Contains(lower, "driver:") || strings.Contains(lower, "connection") || strings.HasPrefix(lower, "error ") {
		return "数据不符合约束或服务暂时不可用"
	}
	return raw
}

// snakeCase 把驼峰字段名转换为小写下划线形式，供表单字段与数据库列名统一匹配。
func snakeCase(value string) string {
	var result strings.Builder
	for _, char := range value {
		if char >= 'A' && char <= 'Z' {
			result.WriteByte('_')
			result.WriteByte(byte(char + ('a' - 'A')))
		} else {
			result.WriteRune(char)
		}
	}
	return strings.TrimPrefix(result.String(), "_")
}
