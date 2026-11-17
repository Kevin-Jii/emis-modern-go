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

type knowledgeBaseTreeNode struct {
	Node  api.KnowledgeBaseNode
	Depth int
}

const knowledgeBaseInlineOptionLimit = 200

func knowledgeBaseOptionsExceedLimit(node api.KnowledgeBaseNode) bool {
	count := node.OptionCount
	if count < len(node.Options) {
		count = len(node.Options)
	}
	return node.OptionsTruncated || count > knowledgeBaseInlineOptionLimit
}

func knowledgeBaseNodeSupportsOptions(valueType string) bool {
	switch strings.TrimSpace(valueType) {
	case "list", "single", "multiple":
		return true
	default:
		return false
	}
}

func knowledgeBaseValueTypeLabel(valueType string) string {
	switch strings.TrimSpace(valueType) {
	case "text":
		return "文本"
	case "date":
		return "日期"
	case "time":
		return "时间"
	case "number":
		return "数值"
	case "list":
		return "列表"
	case "single":
		return "单选框"
	case "multiple":
		return "复选框"
	case "system_dictionary":
		return "系统字典"
	default:
		return valueType
	}
}

func knowledgeBaseValueTypeValue(label string) string {
	switch label {
	case "文本":
		return "text"
	case "日期":
		return "date"
	case "时间":
		return "time"
	case "数值":
		return "number"
	case "列表":
		return "list"
	case "单选框":
		return "single"
	case "复选框":
		return "multiple"
	case "系统字典":
		return "system_dictionary"
	default:
		return "text"
	}
}

func knowledgeBaseValueTypeLabels() []string {
	return []string{"文本", "日期", "时间", "数值", "列表", "单选框", "复选框", "系统字典"}
}

func knowledgeBaseNodeTree(nodes []api.KnowledgeBaseNode) []knowledgeBaseTreeNode {
	byParent := make(map[int64][]api.KnowledgeBaseNode)
	known := make(map[int64]bool, len(nodes))
	for _, node := range nodes {
		known[node.ID] = true
	}
	for _, node := range nodes {
		parentID := node.ParentID
		if parentID == node.ID || (parentID > 0 && !known[parentID]) {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], node)
	}
	var walk func(int64, int)
	out := make([]knowledgeBaseTreeNode, 0, len(nodes))
	walk = func(parentID int64, depth int) {
		children := byParent[parentID]
		for i := 0; i < len(children); i++ {
			for j := i + 1; j < len(children); j++ {
				if children[j].OrderNum < children[i].OrderNum || (children[j].OrderNum == children[i].OrderNum && children[j].ID < children[i].ID) {
					children[i], children[j] = children[j], children[i]
				}
			}
		}
		for _, node := range children {
			out = append(out, knowledgeBaseTreeNode{Node: node, Depth: depth})
			walk(node.ID, depth+1)
		}
	}
	walk(0, 0)
	return out
}

func knowledgeBaseNodeHasChildren(nodes []api.KnowledgeBaseNode) map[int64]bool {
	known := make(map[int64]bool, len(nodes))
	for _, node := range nodes {
		known[node.ID] = true
	}
	has := make(map[int64]bool)
	for _, node := range nodes {
		parentID := node.ParentID
		if parentID == node.ID || (parentID > 0 && !known[parentID]) {
			continue
		}
		if parentID > 0 {
			has[parentID] = true
		}
	}
	return has
}

func knowledgeBaseVisibleTree(nodes []api.KnowledgeBaseNode, collapsed map[int64]bool) []knowledgeBaseTreeNode {
	byParent := make(map[int64][]api.KnowledgeBaseNode)
	known := make(map[int64]bool, len(nodes))
	for _, node := range nodes {
		known[node.ID] = true
	}
	for _, node := range nodes {
		parentID := node.ParentID
		if parentID == node.ID || (parentID > 0 && !known[parentID]) {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], node)
	}
	var walk func(int64, int)
	out := make([]knowledgeBaseTreeNode, 0, len(nodes))
	walk = func(parentID int64, depth int) {
		children := byParent[parentID]
		for i := 0; i < len(children); i++ {
			for j := i + 1; j < len(children); j++ {
				if children[j].OrderNum < children[i].OrderNum || (children[j].OrderNum == children[i].OrderNum && children[j].ID < children[i].ID) {
					children[i], children[j] = children[j], children[i]
				}
			}
		}
		for _, node := range children {
			out = append(out, knowledgeBaseTreeNode{Node: node, Depth: depth})
			if collapsed[node.ID] {
				continue
			}
			walk(node.ID, depth+1)
		}
	}
	walk(0, 0)
	return out
}

func (a *app) loadKnowledgeBaseAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, path := a.token, a.activeMenu.Path
	projectID := a.knowledgeBaseProjectID
	departmentID := a.knowledgeBaseDepartmentID
	libraryID := a.knowledgeBaseLibraryID
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		projects, err := a.api.Projects(ctx, token)
		selectedID := projectID
		if err == nil && selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var workspace api.KnowledgeBaseWorkspace
		if err == nil && selectedID > 0 {
			workspace, err = a.api.KnowledgeBaseWorkspace(ctx, token, selectedID, departmentID)
		}
		selectedLibraryID := libraryID
		if err == nil && selectedID > 0 && selectedLibraryID <= 0 && len(workspace.Libraries) > 0 {
			selectedLibraryID = workspace.Libraries[0].ID
		}
		var nodes api.KnowledgeBaseNodes
		if err == nil && selectedID > 0 && selectedLibraryID > 0 {
			nodes, err = a.api.ListKnowledgeBaseNodes(ctx, token, selectedID, selectedLibraryID)
		}
		var grants api.KnowledgeBaseDepartmentGrants
		if err == nil && selectedID > 0 && departmentID > 0 {
			grants, err = a.api.KnowledgeBaseDepartmentGrants(ctx, token, selectedID, departmentID)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != path || (a.knowledgeBaseProjectID > 0 && selectedID != a.knowledgeBaseProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.projects = projects
			a.knowledgeBaseProjectID = selectedID
			a.knowledgeBaseProjectSelection = a.knowledgeBaseProjectLabel(selectedID)
			a.knowledgeBaseWorkspace = workspace
			a.knowledgeBasePermissions = workspace.Permissions
			if a.knowledgeBaseDepartmentID <= 0 && len(workspace.Departments) > 0 {
				a.knowledgeBaseDepartmentID = workspace.Departments[0].ID
				a.knowledgeBaseDepartmentSelection = workspace.Departments[0].Name
			}
			if grants.DepartmentID > 0 {
				a.knowledgeBaseGrantedIDs = append([]int64(nil), grants.KnowledgeBaseIDs...)
				a.syncKnowledgeBaseGrantChecks()
			} else if a.knowledgeBaseDepartmentID > 0 && departmentID == 0 {
				a.loadKnowledgeBaseAdmin()
				return
			}
			a.knowledgeBaseLibraryID = selectedLibraryID
			a.knowledgeBaseLibrarySelection = a.knowledgeBaseLibraryLabel(selectedLibraryID)
			a.knowledgeBaseNodes = nodes.Nodes
			if a.knowledgeBaseNodeID > 0 {
				found := false
				for _, node := range nodes.Nodes {
					if node.ID == a.knowledgeBaseNodeID {
						found = true
						break
					}
				}
				if !found {
					a.knowledgeBaseNodeID = 0
				}
			}
			if a.knowledgeBaseNodeID == 0 && len(nodes.Nodes) > 0 {
				a.knowledgeBaseNodeID = nodes.Nodes[0].ID
			}
			a.syncKnowledgeBaseEditorAfterLoad()
		})
	})
}

func (a *app) knowledgeBaseProjectLabel(id int64) string {
	for _, project := range a.projects {
		if project.ID == id {
			return project.Name + "（" + project.Code + "）"
		}
	}
	return ""
}

func (a *app) selectKnowledgeBaseProject(id int64) {
	if id <= 0 || id == a.knowledgeBaseProjectID {
		return
	}
	a.knowledgeBaseProjectID = id
	a.knowledgeBaseLibraryID, a.knowledgeBaseNodeID, a.knowledgeBaseDepartmentID = 0, 0, 0
	a.knowledgeBaseFormOpen, a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseOptionsOpen, a.deleteConfirmOpen = false, false, false, false
	a.knowledgeBaseCollapsed = map[int64]bool{}
	a.knowledgeBaseLibrarySelection = ""
	a.knowledgeBaseWorkspace = api.KnowledgeBaseWorkspace{}
	a.knowledgeBaseNodes = nil
	a.knowledgeBaseGrantedIDs = nil
	a.adminError = ""
	a.loadKnowledgeBaseAdmin()
}

func (a *app) knowledgeBaseLibraryLabel(id int64) string {
	for _, library := range a.knowledgeBaseWorkspace.Libraries {
		if library.ID == id {
			return library.Name + "（" + library.Code + "）"
		}
	}
	return ""
}

func (a *app) selectKnowledgeBaseLibrary(id int64) {
	if id <= 0 || id == a.knowledgeBaseLibraryID {
		return
	}
	a.knowledgeBaseLibraryID, a.knowledgeBaseNodeID = id, 0
	a.knowledgeBaseFormOpen, a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseOptionsOpen, a.deleteConfirmOpen = false, false, false, false
	a.knowledgeBaseCollapsed = map[int64]bool{}
	a.knowledgeBaseLibrarySelection = a.knowledgeBaseLibraryLabel(id)
	a.loadKnowledgeBaseAdmin()
}

func (a *app) selectKnowledgeBaseNode(id int64) {
	if id <= 0 {
		return
	}
	if a.knowledgeBaseFormOpen && a.knowledgeBaseFormKind == "node" && a.adminEditingID == id {
		a.knowledgeBaseNodeID = id
		return
	}
	for _, node := range a.knowledgeBaseNodes {
		if node.ID == id {
			item := node
			a.knowledgeBaseNodeID = id
			a.openKnowledgeBaseNodeForm(&item, item.ParentID)
			return
		}
	}
}

func (a *app) closeKnowledgeBaseNodeForm() {
	a.knowledgeBaseFormOpen = false
	a.knowledgeBaseOptionsOpen = false
}

func (a *app) toggleKnowledgeBaseNodeCollapsed(id int64) {
	if id <= 0 {
		return
	}
	if a.knowledgeBaseCollapsed == nil {
		a.knowledgeBaseCollapsed = map[int64]bool{}
	}
	a.knowledgeBaseCollapsed[id] = !a.knowledgeBaseCollapsed[id]
}

func (a *app) cancelKnowledgeBaseForm() {
	a.adminError = ""
	a.closeKnowledgeBaseNodeForm()
}

func (a *app) cancelKnowledgeBaseLibraryForm() {
	a.adminError = ""
	a.knowledgeBaseLibraryFormOpen = false
}

func (a *app) syncKnowledgeBaseEditorAfterLoad() {
	if a.knowledgeBaseView == "permissions" {
		a.closeKnowledgeBaseNodeForm()
		a.knowledgeBaseLibraryFormOpen = false
		return
	}
	if a.knowledgeBaseFormOpen && a.knowledgeBaseFormKind == "node" && a.adminEditingID > 0 {
		if _, ok := a.selectedKnowledgeBaseNode(); !ok {
			a.closeKnowledgeBaseNodeForm()
		}
	}
}

func (a *app) selectKnowledgeBaseDepartment(id int64) {
	if id <= 0 || id == a.knowledgeBaseDepartmentID {
		return
	}
	a.knowledgeBaseDepartmentID = id
	for _, department := range a.knowledgeBaseWorkspace.Departments {
		if department.ID == id {
			a.knowledgeBaseDepartmentSelection = department.Name
		}
	}
	a.loadKnowledgeBaseAdmin()
}

func (a *app) syncKnowledgeBaseGrantChecks() {
	granted := map[int64]bool{}
	for _, id := range a.knowledgeBaseGrantedIDs {
		granted[id] = true
	}
	a.knowledgeBaseGrantChecks = make(map[int64]bool, len(a.knowledgeBaseWorkspace.Libraries))
	for _, library := range a.knowledgeBaseWorkspace.Libraries {
		a.knowledgeBaseGrantChecks[library.ID] = granted[library.ID]
	}
}

func (a *app) openKnowledgeBaseLibraryForm(library *api.KnowledgeBase) {
	a.closeKnowledgeBaseNodeForm()
	a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseFormKind, a.adminEditingID, a.knowledgeBaseVersion = true, "library", 0, 0
	a.knowledgeBaseCode, a.knowledgeBaseName, a.knowledgeBaseDescription = "", "", ""
	a.knowledgeBaseOrder, a.knowledgeBaseStatusForm, a.adminError = "0", "正常", ""
	a.knowledgeBaseOptions, a.knowledgeBaseOptionsTruncated = nil, false
	if library == nil {
		return
	}
	a.adminEditingID = library.ID
	a.knowledgeBaseVersion = library.Version
	a.knowledgeBaseCode, a.knowledgeBaseName, a.knowledgeBaseDescription = library.Code, library.Name, library.Description
	a.knowledgeBaseOrder = strconv.Itoa(library.OrderNum)
	a.knowledgeBaseStatusForm = dictionaryStatusLabel(library.Status)
}

func (a *app) openKnowledgeBaseNodeForm(node *api.KnowledgeBaseNode, parentID int64) {
	a.knowledgeBaseFormOpen, a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseFormKind, a.adminEditingID, a.knowledgeBaseVersion = true, false, "node", 0, 0
	a.knowledgeBaseOptionsOpen = false
	a.knowledgeBaseCode, a.knowledgeBaseName, a.knowledgeBaseIdentifier = "", "", ""
	a.knowledgeBaseBusinessDomain, a.knowledgeBaseDictionaryType = "", ""
	a.knowledgeBaseMaxLength, a.knowledgeBaseOrder = "0", "0"
	a.knowledgeBaseValueTypeLabel, a.knowledgeBaseStatusForm = "文本", "正常"
	a.knowledgeBaseParentLabel, a.knowledgeBaseOptions, a.knowledgeBaseOptionsTruncated, a.adminError = "无上级节点", nil, false, ""
	if parentID > 0 {
		a.knowledgeBaseParentLabel = knowledgeBaseParentLabel(a.knowledgeBaseNodes, parentID)
	}
	if node == nil {
		return
	}
	a.adminEditingID = node.ID
	a.knowledgeBaseNodeID = node.ID
	a.knowledgeBaseVersion = node.Version
	a.knowledgeBaseCode, a.knowledgeBaseName = node.Code, node.Name
	a.knowledgeBaseIdentifier, a.knowledgeBaseBusinessDomain = node.Identifier, node.BusinessDomain
	a.knowledgeBaseDictionaryType = node.DictionaryType
	a.knowledgeBaseMaxLength = strconv.Itoa(node.MaxLength)
	a.knowledgeBaseOrder = strconv.Itoa(node.OrderNum)
	a.knowledgeBaseValueTypeLabel = knowledgeBaseValueTypeLabel(node.ValueType)
	a.knowledgeBaseStatusForm = dictionaryStatusLabel(node.Status)
	a.knowledgeBaseParentLabel = knowledgeBaseParentLabel(a.knowledgeBaseNodes, node.ParentID)
	a.knowledgeBaseOptionsTruncated = knowledgeBaseOptionsExceedLimit(*node)
	if a.knowledgeBaseOptionsTruncated {
		a.knowledgeBaseOptions = nil
	} else {
		a.knowledgeBaseOptions = append([]api.KnowledgeBaseNodeOption(nil), node.Options...)
	}
	a.knowledgeBaseOptionsOpen = knowledgeBaseNodeSupportsOptions(node.ValueType)
}

func (a *app) selectedKnowledgeBaseLibrary() (api.KnowledgeBase, bool) {
	for _, library := range a.knowledgeBaseWorkspace.Libraries {
		if library.ID == a.knowledgeBaseLibraryID {
			return library, true
		}
	}
	return api.KnowledgeBase{}, false
}

func (a *app) selectedKnowledgeBaseNode() (api.KnowledgeBaseNode, bool) {
	for _, node := range a.knowledgeBaseNodes {
		if node.ID == a.knowledgeBaseNodeID {
			return node, true
		}
	}
	return api.KnowledgeBaseNode{}, false
}

func (a *app) knowledgeBaseDictionaryTypeLabels() []string {
	labels := append([]string(nil), a.knowledgeBaseWorkspace.DictionaryTypes...)
	current := strings.TrimSpace(a.knowledgeBaseDictionaryType)
	if current != "" {
		found := false
		for _, item := range labels {
			if item == current {
				found = true
				break
			}
		}
		if !found {
			labels = append([]string{current}, labels...)
		}
	}
	return labels
}

func knowledgeBaseParentLabel(nodes []api.KnowledgeBaseNode, parentID int64) string {
	if parentID <= 0 {
		return "无上级节点"
	}
	for _, node := range knowledgeBaseNodeTree(nodes) {
		if node.Node.ID == parentID {
			return strings.Repeat("　", node.Depth) + node.Node.Name + "（" + node.Node.Code + "）"
		}
	}
	return "无上级节点"
}

func (a *app) knowledgeBaseParentID() int64 {
	if a.knowledgeBaseParentLabel == "无上级节点" {
		return 0
	}
	for _, node := range a.knowledgeBaseNodes {
		if strings.HasSuffix(a.knowledgeBaseParentLabel, node.Name+"（"+node.Code+"）") && node.ID != a.adminEditingID {
			return node.ID
		}
	}
	return 0
}

func (a *app) submitKnowledgeBase() {
	if a.knowledgeBaseFormKind == "node" {
		a.submitKnowledgeBaseNode()
		return
	}
	if a.adminLoading {
		return
	}
	code, name := strings.TrimSpace(a.knowledgeBaseCode), strings.TrimSpace(a.knowledgeBaseName)
	if a.knowledgeBaseProjectID <= 0 || code == "" || name == "" {
		a.adminError = "知识库的编码和名称不能为空"
		return
	}
	orderNum := 0
	if strings.TrimSpace(a.knowledgeBaseOrder) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(a.knowledgeBaseOrder))
		if err != nil || parsed < 0 {
			a.adminError = "排序必须是大于等于 0 的整数"
			return
		}
		orderNum = parsed
	}
	status := "0"
	if a.knowledgeBaseStatusForm == "停用" {
		status = "1"
	}
	input := api.KnowledgeBase{
		ID: a.adminEditingID, Code: code, Name: name, Description: strings.TrimSpace(a.knowledgeBaseDescription),
		OrderNum: orderNum, Status: status, Version: a.knowledgeBaseVersion,
	}
	if input.ID > 0 && input.Version <= 0 {
		a.adminError = "更新必须携带有效 version"
		return
	}
	id, token, projectID, path := a.adminEditingID, a.token, a.knowledgeBaseProjectID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		var saved api.KnowledgeBase
		if id > 0 {
			saved, err = a.api.UpdateKnowledgeBase(ctx, token, projectID, input)
		} else {
			saved, err = a.api.CreateKnowledgeBase(ctx, token, projectID, input)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.knowledgeBaseProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.knowledgeBaseFormOpen, a.knowledgeBaseLibraryFormOpen, a.knowledgeBaseOptionsOpen = false, false, false
			if saved.ID > 0 {
				a.knowledgeBaseLibraryID = saved.ID
			}
			a.loadKnowledgeBaseAdmin()
		})
	})
}

func (a *app) submitKnowledgeBaseNode() {
	if a.adminLoading {
		return
	}
	code, name := strings.TrimSpace(a.knowledgeBaseCode), strings.TrimSpace(a.knowledgeBaseName)
	if a.knowledgeBaseProjectID <= 0 || a.knowledgeBaseLibraryID <= 0 || code == "" || name == "" {
		a.adminError = "节点的编码和名称不能为空"
		return
	}
	orderNum, maxLength := 0, 0
	if strings.TrimSpace(a.knowledgeBaseOrder) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(a.knowledgeBaseOrder))
		if err != nil || parsed < 0 {
			a.adminError = "排序必须是大于等于 0 的整数"
			return
		}
		orderNum = parsed
	}
	if strings.TrimSpace(a.knowledgeBaseMaxLength) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(a.knowledgeBaseMaxLength))
		if err != nil || parsed < 0 {
			a.adminError = "长度必须是大于等于 0 的整数"
			return
		}
		maxLength = parsed
	}
	status := "0"
	if a.knowledgeBaseStatusForm == "停用" {
		status = "1"
	}
	valueType := knowledgeBaseValueTypeValue(a.knowledgeBaseValueTypeLabel)
	input := api.KnowledgeBaseNodeMutation{
		ParentID: a.knowledgeBaseParentID(), Identifier: strings.TrimSpace(a.knowledgeBaseIdentifier),
		Code: code, Name: name, BusinessDomain: strings.TrimSpace(a.knowledgeBaseBusinessDomain),
		MaxLength: maxLength, ValueType: valueType, DictionaryType: strings.TrimSpace(a.knowledgeBaseDictionaryType),
		OrderNum: orderNum, Status: status, Version: a.knowledgeBaseVersion,
	}
	if knowledgeBaseNodeSupportsOptions(valueType) && !a.knowledgeBaseOptionsTruncated {
		input.OptionsProvided, input.Options = true, append([]api.KnowledgeBaseNodeOption(nil), a.knowledgeBaseOptions...)
	}
	if a.adminEditingID > 0 && input.Version <= 0 {
		a.adminError = "更新必须携带有效 version"
		return
	}
	id, token, projectID, libraryID, path := a.adminEditingID, a.token, a.knowledgeBaseProjectID, a.knowledgeBaseLibraryID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		var saved api.KnowledgeBaseNode
		if id > 0 {
			saved, err = a.api.UpdateKnowledgeBaseNode(ctx, token, projectID, libraryID, id, input)
		} else {
			saved, err = a.api.CreateKnowledgeBaseNode(ctx, token, projectID, libraryID, input)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.knowledgeBaseProjectID || libraryID != a.knowledgeBaseLibraryID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.knowledgeBaseFormOpen, a.knowledgeBaseOptionsOpen = false, false
			if saved.ID > 0 {
				a.knowledgeBaseNodeID = saved.ID
			}
			a.loadKnowledgeBaseAdmin()
		})
	})
}

func (a *app) addKnowledgeBaseOption() {
	a.knowledgeBaseOptions = append(a.knowledgeBaseOptions, api.KnowledgeBaseNodeOption{OrderNum: len(a.knowledgeBaseOptions) + 1, Status: "0"})
}

func (a *app) removeKnowledgeBaseOption(index int) {
	if index < 0 || index >= len(a.knowledgeBaseOptions) {
		return
	}
	a.knowledgeBaseOptions = append(a.knowledgeBaseOptions[:index], a.knowledgeBaseOptions[index+1:]...)
}

func (a *app) saveKnowledgeBaseDepartmentGrants() {
	if a.adminLoading || a.knowledgeBaseProjectID <= 0 || a.knowledgeBaseDepartmentID <= 0 {
		return
	}
	ids := make([]int64, 0)
	for _, library := range a.knowledgeBaseWorkspace.Libraries {
		if a.knowledgeBaseGrantChecks[library.ID] {
			ids = append(ids, library.ID)
		}
	}
	token, projectID, departmentID, path := a.token, a.knowledgeBaseProjectID, a.knowledgeBaseDepartmentID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := a.api.SetKnowledgeBaseDepartmentGrants(ctx, token, projectID, departmentID, ids)
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.knowledgeBaseProjectID || departmentID != a.knowledgeBaseDepartmentID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.knowledgeBaseGrantedIDs = ids
			a.loadKnowledgeBaseAdmin()
		})
	})
}

func (a *app) importKnowledgeBase() {
	if a.adminLoading || a.files == nil {
		return
	}
	path, err := a.files.OpenExcel("导入知识库")
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.importKnowledgeBaseFromPath(path)
}

func (a *app) importKnowledgeBaseFromPath(path string) {
	if a.adminLoading {
		return
	}
	if a.knowledgeBaseProjectID <= 0 {
		a.adminError = "请先选择项目"
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.adminError = "读取导入文件失败"
		return
	}
	token, projectID, libraryID, nodeID, menuPath := a.token, a.knowledgeBaseProjectID, a.knowledgeBaseLibraryID, a.knowledgeBaseNodeID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := a.api.ImportKnowledgeBase(ctx, token, projectID, libraryID, nodeID, filepath.Base(path), data)
		a.post(func() {
			if mutationID != a.adminLoadID || menuPath != a.activeMenu.Path || projectID != a.knowledgeBaseProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			if result.KnowledgeBaseID > 0 {
				a.knowledgeBaseLibraryID = result.KnowledgeBaseID
			}
			if result.NodeID > 0 {
				a.knowledgeBaseNodeID = result.NodeID
			}
			a.loadKnowledgeBaseAdmin()
		})
	})
}

func (a *app) exportKnowledgeBase() {
	if a.adminLoading || a.files == nil {
		return
	}
	if a.knowledgeBaseLibraryID <= 0 {
		a.adminError = "请先选择知识库目录"
		return
	}
	name := "知识库-数据.xlsx"
	for _, library := range a.knowledgeBaseWorkspace.Libraries {
		if library.ID == a.knowledgeBaseLibraryID {
			name = library.Name + "-知识库.xlsx"
		}
	}
	path, err := a.files.SaveExcel("导出知识库", name)
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.exportKnowledgeBaseToPath(path, false)
}

func (a *app) exportKnowledgeBaseNodeOptions() {
	if a.adminLoading || a.files == nil {
		return
	}
	if a.knowledgeBaseLibraryID <= 0 || a.knowledgeBaseNodeID <= 0 {
		a.adminError = "请先选择要导出选项的节点"
		return
	}
	name := "节点-选项.xlsx"
	for _, node := range a.knowledgeBaseNodes {
		if node.ID == a.knowledgeBaseNodeID {
			if !knowledgeBaseNodeSupportsOptions(node.ValueType) {
				a.adminError = "当前节点不支持选项导出"
				return
			}
			name = node.Name + "-选项.xlsx"
		}
	}
	path, err := a.files.SaveExcel("导出节点选项", name)
	if err != nil {
		a.adminError = err.Error()
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	a.exportKnowledgeBaseToPath(path, true)
}

func (a *app) exportKnowledgeBaseToPath(path string, optionsOnly bool) {
	if a.adminLoading {
		return
	}
	if a.knowledgeBaseProjectID <= 0 || a.knowledgeBaseLibraryID <= 0 {
		a.adminError = "请先选择项目和知识库"
		return
	}
	token, projectID, libraryID, nodeID, menuPath := a.token, a.knowledgeBaseProjectID, a.knowledgeBaseLibraryID, a.knowledgeBaseNodeID, a.activeMenu.Path
	a.adminLoadID++
	mutationID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var err error
		var data []byte
		if optionsOnly {
			_, data, err = a.api.ExportKnowledgeBaseNodeOptions(ctx, token, projectID, libraryID, nodeID)
		} else {
			_, data, err = a.api.ExportKnowledgeBase(ctx, token, projectID, libraryID)
		}
		if err == nil {
			if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
				path += ".xlsx"
			}
			err = os.WriteFile(path, data, 0o644)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || menuPath != a.activeMenu.Path || projectID != a.knowledgeBaseProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
			}
		})
	})
}

func selectedKnowledgeBase(libraries []api.KnowledgeBase, id int64) *api.KnowledgeBase {
	for i := range libraries {
		if libraries[i].ID == id {
			return &libraries[i]
		}
	}
	return nil
}

func selectedKnowledgeBaseNode(nodes []api.KnowledgeBaseNode, id int64) *api.KnowledgeBaseNode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
	}
	return nil
}
