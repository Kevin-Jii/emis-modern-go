// Package authz（权限控制）提供的能力包括：项目级权限计算与数据访问边界控制能力。
//
// 文件名称：business_permissions.go
// 功能说明：实现业务权限相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package authz

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	appmodel "emis-unified-go/internal/model"
)

const MenuOnlyMask = "0000"

const (
	PermQuery uint64 = 1 << iota
	PermCreate
	PermUpdate
	PermDelete
	PermExport
	PermImport
	PermApprove
)

const StandardPermissionMask = PermQuery | PermCreate | PermUpdate | PermDelete | PermExport | PermImport | PermApprove

var businessCodeSeparator = regexp.MustCompile(`[^A-Z0-9_]+`)

// BusinessCode 生成“项目:模块:动作”三段式业务权限编码，模块和动作会先归一化。
func BusinessCode(projectID int64, moduleCode, actionCode string) string {
	return fmt.Sprintf("%d:%s:%s", projectID, NormalizeBusinessCode(moduleCode), NormalizeBusinessCode(actionCode))
}

// NormalizeBusinessCode 将业务编码转为大写下划线格式，并移除首尾分隔符。
func NormalizeBusinessCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = businessCodeSeparator.ReplaceAllString(value, "_")
	return strings.Trim(value, "_")
}

// IsCRUDMask 判断字符串是否为恰好四位的增删改查权限位掩码。
func IsCRUDMask(value string) bool {
	return len(value) == 4 && IsPermissionMaskCode(value)
}

// IsPermissionMaskCode 校验权限位掩码长度为 4 至 64 位且只包含二进制字符。
func IsPermissionMaskCode(value string) bool {
	if len(value) < 4 || len(value) > 64 {
		return false
	}
	for _, bit := range value {
		if bit != '0' && bit != '1' {
			return false
		}
	}
	return true
}

// CRUDMask 按查询、新增、修改、删除的固定顺序把布尔授权转换为四位权限掩码。
func CRUDMask(read, create, update, delete bool) string {
	var mask uint64
	for bit, allowed := range []bool{read, create, update, delete} {
		if allowed {
			mask |= uint64(1) << bit
		}
	}
	return PermissionMaskCode(mask)
}

// PermissionMaskCode 将整数权限位转为至少四位的二进制字符串，高位扩展时不会截断。
func PermissionMaskCode(mask uint64) string {
	width := 4
	for value := mask; value >= 16; value >>= 1 {
		width++
	}
	return fmt.Sprintf("%0*b", width, mask)
}

// HasBusinessPermission 仅合并平台级与指定项目权限，并通过位运算判断模块是否包含所需标准操作。
func HasBusinessPermission(user appmodel.User, projectID int64, moduleCode string, requiredBit uint64) bool {
	if projectID <= 0 || requiredBit == 0 {
		return false
	}
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	moduleCode = NormalizeBusinessCode(moduleCode)
	permissions := append([]string{}, user.ProjectPermissions[0]...)
	permissions = append(permissions, user.ProjectPermissions[projectID]...)
	permissions = append(permissions, user.Permissions...)
	for _, permission := range permissions {
		if permission == "*:*:*" {
			return true
		}
		parts := strings.Split(permission, ":")
		if len(parts) != 3 || !businessProjectMatches(parts[0], projectID) {
			continue
		}
		if NormalizeBusinessCode(parts[1]) != moduleCode {
			continue
		}
		if parts[2] == "*" {
			return true
		}
		if !IsPermissionMaskCode(parts[2]) {
			continue
		}
		mask, err := strconv.ParseUint(parts[2], 2, 64)
		if err == nil && mask&requiredBit != 0 {
			return true
		}
	}
	return false
}

// HasCustomBusinessPermission 检查指定项目、模块和自定义动作的完整权限编码，不把自定义动作解释为位掩码。
func HasCustomBusinessPermission(user appmodel.User, projectID int64, moduleCode, actionCode string) bool {
	if projectID <= 0 || NormalizeBusinessCode(actionCode) == "" {
		return false
	}
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	wanted := BusinessCode(projectID, moduleCode, actionCode)
	permissions := append([]string{}, user.ProjectPermissions[0]...)
	permissions = append(permissions, user.ProjectPermissions[projectID]...)
	permissions = append(permissions, user.Permissions...)
	for _, permission := range permissions {
		if permission == "*:*:*" || permission == wanted {
			return true
		}
	}
	return false
}

// HasAnyBusinessPermission 判断指定项目的任一业务模块是否包含所需标准操作，供共享引用数据接口使用。
func HasAnyBusinessPermission(user appmodel.User, projectID int64, requiredBit uint64) bool {
	if projectID <= 0 || requiredBit == 0 {
		return false
	}
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	permissions := append([]string{}, user.ProjectPermissions[0]...)
	permissions = append(permissions, user.ProjectPermissions[projectID]...)
	permissions = append(permissions, user.Permissions...)
	for _, permission := range permissions {
		if permission == "*:*:*" {
			return true
		}
		parts := strings.Split(permission, ":")
		if len(parts) != 3 || !businessProjectMatches(parts[0], projectID) {
			continue
		}
		if parts[2] == "*" {
			return true
		}
		if !IsPermissionMaskCode(parts[2]) {
			continue
		}
		mask, err := strconv.ParseUint(parts[2], 2, 64)
		if err == nil && mask&requiredBit != 0 {
			return true
		}
	}
	return false
}

// businessProjectMatches 只接受全局通配符或与当前项目标识完全相等的权限域。
func businessProjectMatches(scope string, projectID int64) bool {
	if scope == "*" {
		return true
	}
	parsed, err := strconv.ParseInt(scope, 10, 64)
	return err == nil && parsed == projectID
}
