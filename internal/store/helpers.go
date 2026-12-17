// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"strconv"
	"strings"
)

// intValue 把去除空白后的十进制文本转换为 int64，格式无效时按零值处理。
func intValue(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// defaultValue 在输入为空白时返回默认值，否则保留原始输入。
func defaultValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// boolValue 兼容表单常见的 1、true、on 和 yes 表示法，其余输入均视为 false。
func boolValue(value string) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	return value == "1" || value == "true" || value == "on" || value == "yes"
}

// boolInt 把布尔值转换为数据库使用的 1 或 0。
func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func projectDepartmentID(ctx context.Context, executor sqlExecutor, projectID, departmentID int64) (int64, error) {
	_ = ctx
	_ = executor
	if projectID <= 0 || departmentID <= 0 {
		return 0, nil
	}
	// Department IDs come from the authenticated platform identity and are stored as external identifiers.
	return departmentID, nil
}
