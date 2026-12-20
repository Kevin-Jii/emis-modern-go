// Package model 定义健康教育目录维护的请求与响应结构。
package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// HealthEducationCatalogRootParentNo 是患者宣教目录树使用的虚拟根节点编号。
	HealthEducationCatalogRootParentNo = "00100"
	HealthEducationEnableStateDisabled = 0
	HealthEducationEnableStateEnabled  = 1
	HealthEducationEnableStateOther    = 3
)

// HealthEducationCatalogItem 是 patient_health_education_items 的维护读模型。
type HealthEducationCatalogItem struct {
	ItemID       int64  `json:"itemId"`
	ProjectID    int64  `json:"projectId"`
	ItemNo       string `json:"itemNo"`
	ParentNo     string `json:"parentNo"`
	ItemName     string `json:"itemName"`
	SpellCode    string `json:"spellCode"`
	EnableState  int    `json:"enableState"`
	ShowOrder    int    `json:"showOrder"`
	Content      string `json:"content"`
	Remark       string `json:"remark"`
	DepartmentID int64  `json:"departmentId"`
	OwnerUserID  int64  `json:"ownerUserId"`
	Version      int64  `json:"version"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// HealthEducationCatalogItemInput 是目录条目新增或更新输入。
type HealthEducationCatalogItemInput struct {
	ItemNo      string `json:"itemNo"`
	ParentNo    string `json:"parentNo"`
	ItemName    string `json:"itemName"`
	SpellCode   string `json:"spellCode"`
	EnableState *int   `json:"enableState"`
	ShowOrder   int    `json:"showOrder"`
	Content     string `json:"content"`
	Remark      string `json:"remark"`
	Version     int64  `json:"version"`
}

// HealthEducationCatalogItemQuery 是目录维护列表筛选条件。
type HealthEducationCatalogItemQuery struct {
	Keyword     string
	ParentNo    string
	EnableState *int
}

// HealthEducationCatalogPermissions 返回当前用户对目录维护接口的操作位。
type HealthEducationCatalogPermissions struct {
	Read   bool `json:"read"`
	Create bool `json:"create"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
}

// HealthEducationCatalogItemPage 是目录维护列表响应。
type HealthEducationCatalogItemPage struct {
	Items       []HealthEducationCatalogItem      `json:"items"`
	Permissions HealthEducationCatalogPermissions `json:"permissions"`
}

// NormalizeHealthEducationCatalogItemInput 整理目录维护输入并补齐已验证默认值。
func NormalizeHealthEducationCatalogItemInput(input HealthEducationCatalogItemInput, creating bool) HealthEducationCatalogItemInput {
	input.ItemNo = strings.TrimSpace(input.ItemNo)
	input.ParentNo = strings.TrimSpace(input.ParentNo)
	input.ItemName = strings.TrimSpace(input.ItemName)
	input.SpellCode = strings.TrimSpace(input.SpellCode)
	input.Content = strings.TrimSpace(input.Content)
	input.Remark = strings.TrimSpace(input.Remark)
	if input.ParentNo == "" {
		input.ParentNo = HealthEducationCatalogRootParentNo
	}
	if creating && input.EnableState == nil {
		enabled := HealthEducationEnableStateEnabled
		input.EnableState = &enabled
	}
	return input
}

// ValidateHealthEducationCatalogItemInput 校验目录维护输入，不接受表结构以外的状态值。
func ValidateHealthEducationCatalogItemInput(input HealthEducationCatalogItemInput, creating bool) error {
	input = NormalizeHealthEducationCatalogItemInput(input, creating)
	if creating {
		if input.ItemNo == "" {
			return errors.New("itemNo 不能为空")
		}
		if utf8.RuneCountInString(input.ItemNo) > 64 {
			return errors.New("itemNo 长度超过限制")
		}
	}
	if input.ItemName == "" {
		return errors.New("itemName 不能为空")
	}
	if utf8.RuneCountInString(input.ItemName) > 255 {
		return errors.New("itemName 长度超过限制")
	}
	if input.ParentNo == "" {
		return errors.New("parentNo 不能为空")
	}
	if utf8.RuneCountInString(input.ParentNo) > 64 {
		return errors.New("parentNo 长度超过限制")
	}
	if creating && input.ItemNo == input.ParentNo {
		return errors.New("parentNo 不能与 itemNo 相同")
	}
	if utf8.RuneCountInString(input.SpellCode) > 100 {
		return errors.New("spellCode 长度超过限制")
	}
	if utf8.RuneCountInString(input.Content) > 4000 {
		return errors.New("content 长度超过限制")
	}
	if utf8.RuneCountInString(input.Remark) > 2000 {
		return errors.New("remark 长度超过限制")
	}
	if input.EnableState == nil {
		return errors.New("enableState 不能为空")
	}
	if !ValidHealthEducationEnableState(*input.EnableState) {
		return fmt.Errorf("enableState 仅支持 %d、%d 或 %d", HealthEducationEnableStateDisabled, HealthEducationEnableStateEnabled, HealthEducationEnableStateOther)
	}
	if !creating {
		if err := ValidatePatientVersion(input.Version); err != nil {
			return err
		}
	}
	return nil
}

// ValidHealthEducationEnableState 判断启用状态是否落在表约束允许的取值内。
func ValidHealthEducationEnableState(state int) bool {
	return state == HealthEducationEnableStateDisabled || state == HealthEducationEnableStateEnabled || state == HealthEducationEnableStateOther
}
