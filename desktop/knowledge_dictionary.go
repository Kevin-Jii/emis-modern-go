package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"emis-desktop/internal/api"
)

func knowledgeDictionaryResource(path string) string {
	switch strings.TrimSpace(path) {
	case "/surgery-dictionary":
		return "surgery-dictionary"
	case "/disease-dictionary":
		return "disease-dictionary"
	default:
		return ""
	}
}

func knowledgeDictionaryTitle(path string) string {
	if knowledgeDictionaryResource(path) == "disease-dictionary" {
		return "疾病字典"
	}
	return "手术字典"
}

func (a *app) loadKnowledgeDictionaryAdmin() {
	resource := knowledgeDictionaryResource(a.activeMenu.Path)
	if resource == "" {
		return
	}
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, path := a.token, a.activeMenu.Path
	projectID := a.knowledgeDictionaryProjectID
	keyword, status := a.knowledgeDictionaryKeyword, a.knowledgeDictionaryStatus
	page, pageSize := a.knowledgeDictionaryPage, a.knowledgeDictionaryPageSize
	if page < 1 {
		page = 1
	}
	if pageSize != 20 && pageSize != 50 && pageSize != 100 {
		pageSize = 50
	}
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		projects, err := a.api.Projects(ctx, token)
		selectedID := projectID
		if err == nil && selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var pageData api.KnowledgeDictionaryPage
		if err == nil && selectedID > 0 {
			pageData, err = a.api.ListKnowledgeDictionary(ctx, token, resource, selectedID, api.KnowledgeDictionaryQuery{
				Keyword: keyword, Status: status, Page: page, PageSize: pageSize,
			})
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != path || (a.knowledgeDictionaryProjectID > 0 && selectedID != a.knowledgeDictionaryProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.projects = projects
			a.knowledgeDictionaryProjectID = selectedID
			a.knowledgeDictionaryProjectSelection = a.knowledgeDictionaryProjectLabel(selectedID)
			a.knowledgeDictionaryEntries = pageData.Entries
			a.knowledgeDictionaryTotal = pageData.Total
			a.knowledgeDictionaryActive = pageData.ActiveCount
			a.knowledgeDictionaryInactive = pageData.InactiveCount
			a.knowledgeDictionaryPage = pageData.Page
			if a.knowledgeDictionaryPage < 1 {
				a.knowledgeDictionaryPage = 1
			}
			a.knowledgeDictionaryPageSize = pageData.PageSize
			if a.knowledgeDictionaryPageSize != 20 && a.knowledgeDictionaryPageSize != 50 && a.knowledgeDictionaryPageSize != 100 {
				a.knowledgeDictionaryPageSize = pageSize
			}
			a.knowledgeDictionaryTotalPages = pageData.TotalPages
			a.knowledgeDictionaryPermissions = pageData.Permissions
			a.knowledgeDictionaryPageSizeLabel = strconv.Itoa(a.knowledgeDictionaryPageSize)
		})
	})
}

func (a *app) knowledgeDictionaryProjectLabel(id int64) string {
	for _, project := range a.projects {
		if project.ID == id {
			return project.Name + "（" + project.Code + "）"
		}
	}
	return ""
}

func (a *app) selectKnowledgeDictionaryProject(id int64) {
	if id <= 0 || id == a.knowledgeDictionaryProjectID {
		return
	}
	a.knowledgeDictionaryProjectID = id
	a.knowledgeDictionaryFormOpen, a.deleteConfirmOpen = false, false
	a.knowledgeDictionaryPage, a.knowledgeDictionaryKeyword, a.knowledgeDictionaryStatus = 1, "", ""
	a.knowledgeDictionaryStatusLabel, a.adminError = "全部", ""
	a.loadKnowledgeDictionaryAdmin()
}

func (a *app) openKnowledgeDictionaryForm(entry *api.KnowledgeDictionaryEntry) {
	a.knowledgeDictionaryFormOpen, a.adminEditingID, a.knowledgeDictionaryVersion = true, 0, 0
	a.knowledgeDictionaryCode, a.knowledgeDictionaryName, a.knowledgeDictionaryPinyin = "", "", ""
	a.knowledgeDictionaryWubi, a.knowledgeDictionaryComment, a.knowledgeDictionaryOrder = "", "", "0"
	a.knowledgeDictionaryStatusForm, a.adminError = "正常", ""
	if entry == nil {
		return
	}
	a.adminEditingID = entry.ID
	a.knowledgeDictionaryVersion = entry.Version
	a.knowledgeDictionaryCode, a.knowledgeDictionaryName = entry.Code, entry.Name
	a.knowledgeDictionaryPinyin, a.knowledgeDictionaryWubi = entry.PinyinCode, entry.WubiCode
	a.knowledgeDictionaryComment = entry.Comment
	a.knowledgeDictionaryOrder = strconv.Itoa(entry.OrderNum)
	a.knowledgeDictionaryStatusForm = dictionaryStatusLabel(entry.Status)
}

func (a *app) submitKnowledgeDictionary() {
	if a.adminLoading {
		return
	}
	resource := knowledgeDictionaryResource(a.activeMenu.Path)
	code, name := strings.TrimSpace(a.knowledgeDictionaryCode), strings.TrimSpace(a.knowledgeDictionaryName)
	if resource == "" || a.knowledgeDictionaryProjectID <= 0 || code == "" || name == "" {
		a.adminError = knowledgeDictionaryTitle(a.activeMenu.Path) + "的编码和名称不能为空"
		return
	}
	orderNum := 0
	if strings.TrimSpace(a.knowledgeDictionaryOrder) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(a.knowledgeDictionaryOrder))
		if err != nil || parsed < 0 {
			a.adminError = "排序必须是大于等于 0 的整数"
			return
		}
		orderNum = parsed
	}
	status := "0"
	if a.knowledgeDictionaryStatusForm == "停用" {
		status = "1"
	}
	input := api.KnowledgeDictionaryMutation{
		Code: code, Name: name, PinyinCode: strings.TrimSpace(a.knowledgeDictionaryPinyin),
		WubiCode: strings.TrimSpace(a.knowledgeDictionaryWubi), Comment: strings.TrimSpace(a.knowledgeDictionaryComment),
		OrderNum: orderNum, Status: status, Version: a.knowledgeDictionaryVersion,
	}
	if a.adminEditingID > 0 && input.Version <= 0 {
		a.adminError = "更新必须携带有效 version"
		return
	}
	id, token, projectID, path := a.adminEditingID, a.token, a.knowledgeDictionaryProjectID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			_, err = a.api.UpdateKnowledgeDictionaryEntry(ctx, token, resource, projectID, id, input)
		} else {
			_, err = a.api.CreateKnowledgeDictionaryEntry(ctx, token, resource, projectID, input)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.knowledgeDictionaryProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.knowledgeDictionaryFormOpen = false
			a.loadKnowledgeDictionaryAdmin()
		})
	})
}

func (a *app) importKnowledgeDictionary() {
	if a.adminLoading || a.files == nil {
		return
	}
	title := knowledgeDictionaryTitle(a.activeMenu.Path)
	path, err := a.files.OpenExcel("导入" + title)
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.importKnowledgeDictionaryFromPath(path)
}

func (a *app) importKnowledgeDictionaryFromPath(path string) {
	if a.adminLoading {
		return
	}
	resource := knowledgeDictionaryResource(a.activeMenu.Path)
	if resource == "" || a.knowledgeDictionaryProjectID <= 0 {
		a.adminError = "请先选择项目"
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.adminError = "读取导入文件失败"
		return
	}
	token, projectID, menuPath := a.token, a.knowledgeDictionaryProjectID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := a.api.ImportKnowledgeDictionary(ctx, token, resource, projectID, filepath.Base(path), data)
		a.post(func() {
			if mutationID != a.adminLoadID || menuPath != a.activeMenu.Path || projectID != a.knowledgeDictionaryProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminError = ""
			_ = result
			a.knowledgeDictionaryPage = 1
			a.loadKnowledgeDictionaryAdmin()
		})
	})
}

func (a *app) exportKnowledgeDictionary() {
	if a.adminLoading || a.files == nil {
		return
	}
	title := knowledgeDictionaryTitle(a.activeMenu.Path)
	path, err := a.files.SaveExcel("导出"+title, title+"-数据.xlsx")
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.exportKnowledgeDictionaryToPath(path)
}

func (a *app) exportKnowledgeDictionaryToPath(path string) {
	if a.adminLoading {
		return
	}
	resource := knowledgeDictionaryResource(a.activeMenu.Path)
	if resource == "" || a.knowledgeDictionaryProjectID <= 0 {
		a.adminError = "请先选择项目"
		return
	}
	token, projectID, menuPath := a.token, a.knowledgeDictionaryProjectID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, data, err := a.api.ExportKnowledgeDictionary(ctx, token, resource, projectID)
		if err == nil {
			if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
				path += ".xlsx"
			}
			err = os.WriteFile(path, data, 0o644)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || menuPath != a.activeMenu.Path || projectID != a.knowledgeDictionaryProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
			}
		})
	})
}

func knowledgeDictionaryStatusValue(label string) string {
	switch label {
	case "正常":
		return "0"
	case "停用":
		return "1"
	default:
		return ""
	}
}
