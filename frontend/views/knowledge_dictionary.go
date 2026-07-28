// Package views（业务模块）提供的能力包括：服务端页面数据准备与视图辅助能力。
//
// 文件名称：knowledge_dictionary.go
// 功能说明：实现知识库字典相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package views

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"emis-unified-go/internal/model"
)

type KnowledgeDictionaryPageData struct {
	User          model.User
	UserInitial   string
	Resource      string
	Path          string
	Title         string
	Description   string
	MenuGroups    []MenuGroup
	Projects      []model.Project
	ProjectID     int64
	Permissions   ResourcePermissions
	Library       model.KnowledgeBase
	Node          model.KnowledgeBaseNode
	Entries       []model.KnowledgeDictionaryEntry
	Query         string
	Status        string
	Page          int
	PageSize      int
	Total         int64
	TotalPages    int
	ActiveCount   int64
	InactiveCount int64
	FormMode      string
	FormEntry     model.KnowledgeDictionaryEntry
	Notice        string
	Error         string
}

// knowledgeDictionaryURL 生成知识库字典地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryURL(data KnowledgeDictionaryPageData, page int, form string, entryID int64) string {
	values := url.Values{}
	if data.ProjectID > 0 {
		values.Set("project_id", strconv.FormatInt(data.ProjectID, 10))
	}
	if strings.TrimSpace(data.Query) != "" {
		values.Set("q", strings.TrimSpace(data.Query))
	}
	if data.Status == "0" || data.Status == "1" {
		values.Set("status", data.Status)
	}
	if data.PageSize > 0 && data.PageSize != 50 {
		values.Set("page_size", strconv.Itoa(data.PageSize))
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if form != "" {
		values.Set("form", form)
	}
	if entryID > 0 {
		values.Set("entry_id", strconv.FormatInt(entryID, 10))
	}
	if encoded := values.Encode(); encoded != "" {
		return data.Path + "?" + encoded
	}
	return data.Path
}

// knowledgeDictionaryListURL 生成知识库字典列表地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryListURL(data KnowledgeDictionaryPageData) string {
	return knowledgeDictionaryURL(data, data.Page, "", 0)
}

// knowledgeDictionaryClearURL 生成知识库字典地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryClearURL(data KnowledgeDictionaryPageData) string {
	data.Query = ""
	data.Page = 1
	return knowledgeDictionaryURL(data, 1, "", 0)
}

// knowledgeDictionaryPageURL 生成知识库字典页面地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryPageURL(data KnowledgeDictionaryPageData, page int) string {
	return knowledgeDictionaryURL(data, page, "", 0)
}

// knowledgeDictionaryFormURL 生成知识库字典表单地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryFormURL(data KnowledgeDictionaryPageData, mode string, entryID int64) string {
	return knowledgeDictionaryURL(data, data.Page, mode, entryID)
}

// knowledgeDictionaryFormAction 执行知识库字典表单操作，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryFormAction(data KnowledgeDictionaryPageData) string {
	if data.FormMode == "edit" && data.FormEntry.ID > 0 {
		return data.Path + "/" + strconv.FormatInt(data.FormEntry.ID, 10) + "/update"
	}
	return data.Path + "/create"
}

// knowledgeDictionaryDeleteAction 执行知识库字典操作，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryDeleteAction(data KnowledgeDictionaryPageData, entryID int64) string {
	return data.Path + "/" + strconv.FormatInt(entryID, 10) + "/delete"
}

// knowledgeDictionaryExportURL 生成知识库字典导出地址，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryExportURL(data KnowledgeDictionaryPageData) string {
	return data.Path + "/export?project_id=" + strconv.FormatInt(data.ProjectID, 10)
}

// knowledgeDictionaryResultSummary 生成知识库字典汇总，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryResultSummary(data KnowledgeDictionaryPageData) string {
	if data.Total == 0 {
		return "0 条记录"
	}
	start := int64((data.Page-1)*data.PageSize + 1)
	end := start + int64(len(data.Entries)) - 1
	return fmt.Sprintf("第 %s-%s 条，共 %s 条", formatKnowledgeDictionaryCount(start), formatKnowledgeDictionaryCount(end), formatKnowledgeDictionaryCount(data.Total))
}

// formatKnowledgeDictionaryCount 格式化知识库字典数量，并保持调用方约定的输入、输出和错误边界。
func formatKnowledgeDictionaryCount(value int64) string {
	text := strconv.FormatInt(value, 10)
	for index := len(text) - 3; index > 0; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	return text
}

// knowledgeDictionaryDisplay 执行知识库字典，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryDisplay(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

// knowledgeDictionaryFormHeading 生成知识库字典表单，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryFormHeading(data KnowledgeDictionaryPageData) string {
	if data.FormMode == "edit" {
		return "编辑" + data.Title + "条目"
	}
	return "新增" + data.Title + "条目"
}

// knowledgeDictionaryPageSizeSelected 判断知识库字典页面，并保持调用方约定的输入、输出和错误边界。
func knowledgeDictionaryPageSizeSelected(current, value int) bool {
	return current == value
}
