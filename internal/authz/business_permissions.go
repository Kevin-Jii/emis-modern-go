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

// BusinessCode builds the permission identifier consumed by EMIS business
// systems. The project ID is the project authorization boundary and never comes from the UI.
func BusinessCode(projectID int64, moduleCode, actionCode string) string {
	return fmt.Sprintf("%d:%s:%s", projectID, NormalizeBusinessCode(moduleCode), NormalizeBusinessCode(actionCode))
}

func NormalizeBusinessCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = businessCodeSeparator.ReplaceAllString(value, "_")
	return strings.Trim(value, "_")
}

func IsCRUDMask(value string) bool {
	return len(value) == 4 && IsPermissionMaskCode(value)
}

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

func CRUDMask(read, create, update, delete bool) string {
	var mask uint64
	for bit, allowed := range []bool{read, create, update, delete} {
		if allowed {
			mask |= uint64(1) << bit
		}
	}
	return PermissionMaskCode(mask)
}

func PermissionMaskCode(mask uint64) string {
	width := 4
	for value := mask; value >= 16; value >>= 1 {
		width++
	}
	return fmt.Sprintf("%0*b", width, mask)
}

// HasBusinessPermission checks a generated project-scoped permission code.
// The query action is a bit in the permission mask, so a role granted more
// operations also satisfies a narrower read check.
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

// HasCustomBusinessPermission checks a project-scoped F-menu permission.
// Custom actions are strings rather than CRUD bit masks.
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

// HasAnyBusinessPermission checks whether the user has the required operation
// bit in any business module for the project. It is intended for non-sensitive
// shared reference data required by otherwise authorized business pages.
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

func businessProjectMatches(scope string, projectID int64) bool {
	if scope == "*" {
		return true
	}
	parsed, err := strconv.ParseInt(scope, 10, 64)
	return err == nil && parsed == projectID
}
