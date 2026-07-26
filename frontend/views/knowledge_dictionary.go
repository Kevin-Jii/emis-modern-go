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

func knowledgeDictionaryListURL(data KnowledgeDictionaryPageData) string {
	return knowledgeDictionaryURL(data, data.Page, "", 0)
}

func knowledgeDictionaryClearURL(data KnowledgeDictionaryPageData) string {
	data.Query = ""
	data.Page = 1
	return knowledgeDictionaryURL(data, 1, "", 0)
}

func knowledgeDictionaryPageURL(data KnowledgeDictionaryPageData, page int) string {
	return knowledgeDictionaryURL(data, page, "", 0)
}

func knowledgeDictionaryFormURL(data KnowledgeDictionaryPageData, mode string, entryID int64) string {
	return knowledgeDictionaryURL(data, data.Page, mode, entryID)
}

func knowledgeDictionaryFormAction(data KnowledgeDictionaryPageData) string {
	if data.FormMode == "edit" && data.FormEntry.ID > 0 {
		return data.Path + "/" + strconv.FormatInt(data.FormEntry.ID, 10) + "/update"
	}
	return data.Path + "/create"
}

func knowledgeDictionaryDeleteAction(data KnowledgeDictionaryPageData, entryID int64) string {
	return data.Path + "/" + strconv.FormatInt(entryID, 10) + "/delete"
}

func knowledgeDictionaryExportURL(data KnowledgeDictionaryPageData) string {
	return data.Path + "/export?project_id=" + strconv.FormatInt(data.ProjectID, 10)
}

func knowledgeDictionaryResultSummary(data KnowledgeDictionaryPageData) string {
	if data.Total == 0 {
		return "0 条记录"
	}
	start := int64((data.Page-1)*data.PageSize + 1)
	end := start + int64(len(data.Entries)) - 1
	return fmt.Sprintf("第 %s-%s 条，共 %s 条", formatKnowledgeDictionaryCount(start), formatKnowledgeDictionaryCount(end), formatKnowledgeDictionaryCount(data.Total))
}

func formatKnowledgeDictionaryCount(value int64) string {
	text := strconv.FormatInt(value, 10)
	for index := len(text) - 3; index > 0; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	return text
}

func knowledgeDictionaryDisplay(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

func knowledgeDictionaryFormHeading(data KnowledgeDictionaryPageData) string {
	if data.FormMode == "edit" {
		return "编辑" + data.Title + "条目"
	}
	return "新增" + data.Title + "条目"
}

func knowledgeDictionaryPageSizeSelected(current, value int) bool {
	return current == value
}
