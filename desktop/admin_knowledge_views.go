package main

import (
	"fmt"
	"strconv"
	"strings"

	"emis-desktop/internal/api"
	"emis-desktop/internal/overlay"
	"github.com/egoist/mygo/ui"
)

func (a *app) knowledgeBaseAdminView(c *ui.Context) {
	permission := a.knowledgeBasePermissions
	if a.knowledgeBaseView == "" {
		a.knowledgeBaseView = "content"
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Text(c, "所属项目").FontSize(11).TextColor(portalMuted)
		ui.Select(c.Key("knowledge-project"), &a.knowledgeBaseProjectSelection, labels).Width(220)
		for _, project := range a.projects {
			if a.knowledgeBaseProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.knowledgeBaseProjectID {
				a.selectKnowledgeBaseProject(project.ID)
			}
		}
		if ui.Button(c, "内容维护").Disabled(a.knowledgeBaseView == "content").Clicked() {
			a.knowledgeBaseView = "content"
			a.syncKnowledgeBaseEditorAfterLoad()
		}
		if ui.Button(c, "部门权限").Disabled(a.knowledgeBaseView == "permissions").Clicked() {
			a.knowledgeBaseView = "permissions"
		}
		ui.Spacer(c)
		if a.knowledgeBaseView == "content" && permission.Update && a.knowledgeBaseProjectID > 0 && ui.Button(c, "导入 Excel").Disabled(a.adminLoading).Clicked() {
			a.importKnowledgeBase()
		}
		if a.knowledgeBaseView == "content" && permission.Read && a.knowledgeBaseLibraryID > 0 && ui.Button(c, "导出知识库").Disabled(a.adminLoading).Clicked() {
			a.exportKnowledgeBase()
		}
		if node, ok := a.selectedKnowledgeBaseNode(); a.knowledgeBaseView == "content" && ok && permission.Read && knowledgeBaseNodeSupportsOptions(node.ValueType) && ui.Button(c, "导出选项").Disabled(a.adminLoading).Clicked() {
			a.exportKnowledgeBaseNodeOptions()
		}
	})
	a.deleteConfirmDialog(c)
	a.knowledgeBaseLibraryDialog(c)
	a.knowledgeBaseNodeDialog(c)
	a.knowledgeBaseOptionsDrawer(c)
	if a.adminLoading && !a.knowledgeBaseFormOpen && !a.knowledgeBaseLibraryFormOpen {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "正在加载知识库…").TextColor(portalMuted) })
		return
	}
	if a.adminError != "" && !a.knowledgeBaseFormOpen && !a.knowledgeBaseLibraryFormOpen && !a.knowledgeBaseOptionsOpen {
		ui.Text(c, a.adminError).TextColor(ui.Hex("#f87171"))
	}
	if a.knowledgeBaseView == "permissions" {
		a.knowledgeBasePermissionsView(c, permission)
		return
	}
	a.knowledgeBaseTreePanel(c, permission)
}

func (a *app) knowledgeBaseTreePanel(c *ui.Context, permission api.AdminPermissions) {
	ui.Column(c).Grow(1).Gap(10).FillWidth().FillHeight().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			labels := make([]string, 0, len(a.knowledgeBaseWorkspace.Libraries))
			for _, library := range a.knowledgeBaseWorkspace.Libraries {
				labels = append(labels, a.knowledgeBaseLibraryLabel(library.ID))
			}
			ui.Select(c.Key("knowledge-library"), &a.knowledgeBaseLibrarySelection, labels).Grow(1)
			for _, library := range a.knowledgeBaseWorkspace.Libraries {
				if a.knowledgeBaseLibrarySelection == a.knowledgeBaseLibraryLabel(library.ID) && library.ID != a.knowledgeBaseLibraryID {
					a.selectKnowledgeBaseLibrary(library.ID)
				}
			}
			if permission.Create && a.knowledgeBaseProjectID > 0 && ui.PrimaryButton(c, "新增知识库").Clicked() {
				a.openKnowledgeBaseLibraryForm(nil)
			}
		})
		if library, ok := a.selectedKnowledgeBaseLibrary(); ok {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, library.Code).FontSize(11).TextColor(portalCyan)
				ui.Text(c, dictionaryStatusLabel(library.Status)).FontSize(11).TextColor(portalMuted)
				ui.Spacer(c)
				if permission.Update && ui.Button(c, "编辑知识库").Clicked() {
					item := library
					a.openKnowledgeBaseLibraryForm(&item)
				}
				if permission.Delete && ui.Button(c, "删除知识库").Clicked() {
					a.requestDelete("knowledge-base-library", library.ID, library.Name+"（"+library.Code+"）")
				}
			})
		} else if len(a.knowledgeBaseWorkspace.Libraries) == 0 {
			ui.Text(c, "暂无知识库，请先新增一个目录").TextColor(portalMuted)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 个节点", len(a.knowledgeBaseNodes))).FontSize(11).TextColor(portalMuted)
			ui.Spacer(c)
			if permission.Create && a.knowledgeBaseLibraryID > 0 && ui.Button(c, "新增根节点").Clicked() {
				a.openKnowledgeBaseNodeForm(nil, 0)
			}
			if node, ok := a.selectedKnowledgeBaseNode(); ok {
				if permission.Update && ui.Button(c, "编辑选中节点").Clicked() {
					item := node
					a.openKnowledgeBaseNodeForm(&item, item.ParentID)
				}
				if permission.Create && ui.Button(c, "新增子节点").Clicked() {
					a.openKnowledgeBaseNodeForm(nil, node.ID)
				}
				if permission.Delete && ui.Button(c, "删除节点").Clicked() {
					a.requestDelete("knowledge-base-node", node.ID, node.Name+"（"+node.Code+"）")
				}
			}
		})
		if a.knowledgeBaseLibraryID <= 0 {
			ui.Text(c, "请先选择知识库").TextColor(portalMuted)
			return
		}
		if len(a.knowledgeBaseNodes) == 0 {
			ui.Text(c, "该知识库还没有节点").TextColor(portalMuted)
			return
		}
		hasChildren := knowledgeBaseNodeHasChildren(a.knowledgeBaseNodes)
		adminTable(c, "knowledge-nodes-table", func() {
			ui.Row(c).FillWidth().Padding(8, 10).Gap(8).Background(portalBG).Sticky().Top(0).Children(func() {
				ui.Text(c, "节点名称").Grow(1).SingleLine().Bold().TextColor(portalCyan)
				ui.Text(c, "编码").Width(90).SingleLine().Bold().TextColor(portalCyan)
				ui.Text(c, "类型").Width(70).SingleLine().Bold().TextColor(portalCyan)
				ui.Text(c, "状态").Width(50).SingleLine().Bold().TextColor(portalCyan)
			})
			for _, item := range knowledgeBaseVisibleTree(a.knowledgeBaseNodes, a.knowledgeBaseCollapsed) {
				node := item.Node
				background := portalBG
				if node.ID == a.knowledgeBaseNodeID {
					background = ui.Hex("#16324f")
				}
				ui.Row(c).FillWidth().Padding(7, 10).Gap(8).AlignItems(ui.Center).Background(background).Children(func() {
					ui.Row(c).Grow(1).Gap(4).AlignItems(ui.Center).Children(func() {
						if hasChildren[node.ID] {
							fold := "▼"
							if a.knowledgeBaseCollapsed[node.ID] {
								fold = "▶"
							}
							if ui.Button(c.Key(fmt.Sprintf("knowledge-fold-%d", node.ID)), fold).Clicked() {
								a.toggleKnowledgeBaseNodeCollapsed(node.ID)
							}
						} else {
							ui.Text(c, "").Width(22)
						}
						label := node.Name
						if item.Depth > 0 {
							label = "└ " + label
						}
						if node.Status == "1" {
							label += " · 停用"
						}
						hit := ui.Box(c.Key(fmt.Sprintf("knowledge-node-%d", node.ID))).Grow(1).Children(func() {
							ui.Text(c, label).SingleLine()
						})
						if hit.Clicked() {
							a.selectKnowledgeBaseNode(node.ID)
						}
					})
					ui.Text(c, node.Code).Width(90).SingleLine()
					ui.Text(c, knowledgeBaseValueTypeLabel(node.ValueType)).Width(70).SingleLine()
					ui.Text(c, dictionaryStatusLabel(node.Status)).Width(50)
				})
			}
		})
	})
}

func (a *app) knowledgeBasePermissionsView(c *ui.Context, permission api.AdminPermissions) {
	if len(a.knowledgeBaseWorkspace.Departments) == 0 {
		ui.Text(c, "暂无可授权的部门").TextColor(portalMuted)
		return
	}
	labels := make([]string, 0, len(a.knowledgeBaseWorkspace.Departments))
	for _, department := range a.knowledgeBaseWorkspace.Departments {
		labels = append(labels, department.Name)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "部门").FontSize(11).TextColor(portalMuted)
		ui.Select(c.Key("knowledge-department"), &a.knowledgeBaseDepartmentSelection, labels).Width(220)
	})
	for _, department := range a.knowledgeBaseWorkspace.Departments {
		if department.Name == a.knowledgeBaseDepartmentSelection && department.ID != a.knowledgeBaseDepartmentID {
			a.selectKnowledgeBaseDepartment(department.ID)
		}
	}
	if a.knowledgeBaseGrantChecks == nil {
		a.syncKnowledgeBaseGrantChecks()
	}
	ui.Scroll(c.Key("knowledge-grants")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Gap(8).FillWidth().Children(func() {
			for _, library := range a.knowledgeBaseWorkspace.Libraries {
				item := library
				checked := a.knowledgeBaseGrantChecks[item.ID]
				label := item.Name + "（" + item.Code + "）"
				if item.Status == "1" {
					label += " · 停用"
				}
				ui.Checkbox(c.Key(fmt.Sprintf("knowledge-grant-%d", item.ID)), &checked, label)
				a.knowledgeBaseGrantChecks[item.ID] = checked
			}
		})
	})
	if permission.Update && a.knowledgeBaseDepartmentID > 0 && ui.PrimaryButton(c, "保存部门权限").Disabled(a.adminLoading).Clicked() {
		a.saveKnowledgeBaseDepartmentGrants()
	}
}

func (a *app) knowledgeBaseLibraryDialog(c *ui.Context) {
	overlay.DialogWith(c, &a.knowledgeBaseLibraryFormOpen, overlay.Options{Width: 620}, func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			title := "新增知识库"
			if a.adminEditingID > 0 {
				title = "编辑知识库"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "所属项目："+a.knowledgeBaseProjectLabel(a.knowledgeBaseProjectID)).FontSize(11).TextColor(portalCyan)
			ui.Form(c, func() {
				ui.Field(c, "编码", func() {
					editing := a.adminEditingID > 0
					ui.TextInput(c.Key("knowledge-library-code"), &a.knowledgeBaseCode).Placeholder("例如：VITAL").ReadOnly(editing).FillWidth()
					if editing {
						ui.Text(c, "编码创建后不可修改").FontSize(11).TextColor(portalMuted)
					}
				})
				ui.Field(c, "名称", func() {
					ui.TextInput(c.Key("knowledge-library-name"), &a.knowledgeBaseName).Placeholder("例如：生命体征").FillWidth()
				})
				ui.Field(c, "说明", func() {
					ui.TextInput(c.Key("knowledge-library-description"), &a.knowledgeBaseDescription).Placeholder("简要说明用途，可选").FillWidth()
				})
				ui.Field(c, "排序", func() {
					ui.TextInput(c.Key("knowledge-library-order"), &a.knowledgeBaseOrder).FillWidth()
				})
				ui.Field(c, "状态", func() {
					ui.Select(c.Key("knowledge-library-status"), &a.knowledgeBaseStatusForm, []string{"正常", "停用"}).FillWidth()
				})
			})
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(ui.Hex("#f87171"))
			}
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.cancelKnowledgeBaseLibraryForm()
				}
				if ui.PrimaryButton(c, "保存").Disabled(a.adminLoading).Clicked() {
					a.submitKnowledgeBase()
				}
			})
		})
	})
}

func (a *app) knowledgeBaseNodeDialog(c *ui.Context) {
	overlay.DialogWith(c, &a.knowledgeBaseFormOpen, overlay.Options{Width: 640, MaxHeight: 720}, func() {
		if a.knowledgeBaseFormKind != "node" {
			return
		}
		permission := a.knowledgeBasePermissions
		title := "新增节点"
		if a.adminEditingID > 0 {
			title = "编辑节点"
		}
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, title).FontSize(18).Bold()
					ui.Text(c, "所属项目："+a.knowledgeBaseProjectLabel(a.knowledgeBaseProjectID)).FontSize(11).TextColor(portalCyan)
				})
				ui.Row(c).Gap(8).Children(func() {
					if a.adminEditingID > 0 && permission.Create && ui.Button(c, "新增子节点").Clicked() {
						a.openKnowledgeBaseNodeForm(nil, a.adminEditingID)
					}
					if a.adminEditingID > 0 && permission.Delete && ui.Button(c, "删除节点").Clicked() {
						if node, ok := a.selectedKnowledgeBaseNode(); ok {
							a.requestDelete("knowledge-base-node", node.ID, node.Name+"（"+node.Code+"）")
						}
					}
				})
			})
			ui.Scroll(c.Key("knowledge-node-form")).MaxHeight(560).FillWidth().Children(func() {
				ui.Form(c, func() {
					ui.Field(c, "编码", func() {
						ui.TextInput(c.Key("knowledge-code"), &a.knowledgeBaseCode).Placeholder("例如：VITAL").FillWidth()
					})
					ui.Field(c, "名称", func() {
						ui.TextInput(c.Key("knowledge-name"), &a.knowledgeBaseName).Placeholder("例如：生命体征").FillWidth()
					})
					parents := []string{"无上级节点"}
					for _, node := range knowledgeBaseNodeTree(a.knowledgeBaseNodes) {
						if node.Node.ID != a.adminEditingID {
							parents = append(parents, strings.Repeat("　", node.Depth)+node.Node.Name+"（"+node.Node.Code+"）")
						}
					}
					ui.Field(c, "标识", func() {
						ui.TextInput(c.Key("knowledge-identifier"), &a.knowledgeBaseIdentifier).Placeholder("可选业务标识").FillWidth()
					})
					ui.Field(c, "类型", func() {
						typeSelect := ui.Select(c.Key("knowledge-value-type"), &a.knowledgeBaseValueTypeLabel, knowledgeBaseValueTypeLabels()).FillWidth()
						if typeSelect.Changed() && knowledgeBaseNodeSupportsOptions(knowledgeBaseValueTypeValue(a.knowledgeBaseValueTypeLabel)) {
							a.knowledgeBaseOptionsOpen = true
						}
					})
					ui.Field(c, "上级节点", func() {
						ui.Select(c.Key("knowledge-parent"), &a.knowledgeBaseParentLabel, parents).FillWidth()
					})
					ui.Field(c, "长度", func() {
						ui.TextInput(c.Key("knowledge-max-length"), &a.knowledgeBaseMaxLength).Placeholder("0 表示不限制").FillWidth()
					})
					ui.Field(c, "业务域", func() {
						ui.TextInput(c.Key("knowledge-business"), &a.knowledgeBaseBusinessDomain).Placeholder("可选").FillWidth()
					})
					if a.knowledgeBaseValueTypeLabel == "系统字典" {
						types := a.knowledgeBaseDictionaryTypeLabels()
						ui.Field(c, "系统字典", func() {
							if len(types) > 0 {
								ui.Select(c.Key("knowledge-dictionary-type"), &a.knowledgeBaseDictionaryType, types).FillWidth()
							} else {
								ui.TextInput(c.Key("knowledge-dictionary-type"), &a.knowledgeBaseDictionaryType).Placeholder("例如：gender").FillWidth()
							}
						})
					}
					ui.Field(c, "排序", func() {
						ui.TextInput(c.Key("knowledge-order"), &a.knowledgeBaseOrder).FillWidth()
					})
					ui.Field(c, "状态", func() {
						ui.Select(c.Key("knowledge-status"), &a.knowledgeBaseStatusForm, []string{"正常", "停用"}).FillWidth()
					})
				})
			})
			if knowledgeBaseNodeSupportsOptions(knowledgeBaseValueTypeValue(a.knowledgeBaseValueTypeLabel)) {
				ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "节点选项在右侧抽屉中维护").FontSize(11).TextColor(portalMuted)
					if ui.Button(c, "维护选项").Clicked() {
						a.knowledgeBaseOptionsOpen = true
					}
				})
				if a.knowledgeBaseOptionsTruncated {
					ui.Text(c, a.knowledgeBaseOptionsLimitHint()).TextColor(portalMuted)
				}
			}
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(ui.Hex("#f87171"))
			}
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.cancelKnowledgeBaseForm()
				}
				if ui.PrimaryButton(c, "保存").Disabled(a.adminLoading).Clicked() {
					a.submitKnowledgeBase()
				}
			})
		})
	})
}

func (a *app) knowledgeBaseOptionsLimitHint() string {
	count := 0
	if node, ok := a.selectedKnowledgeBaseNode(); ok {
		count = node.OptionCount
		if count < len(node.Options) {
			count = len(node.Options)
		}
	}
	return fmt.Sprintf("该节点有 %d 条选项，超过页面编辑上限 %d 条，请使用导入或导出 Excel 维护选项。", count, knowledgeBaseInlineOptionLimit)
}

func (a *app) knowledgeBaseOptionsDrawer(c *ui.Context) {
	if !a.knowledgeBaseFormOpen || a.knowledgeBaseFormKind != "node" {
		return
	}
	if !knowledgeBaseNodeSupportsOptions(knowledgeBaseValueTypeValue(a.knowledgeBaseValueTypeLabel)) && !a.knowledgeBaseOptionsOpen {
		return
	}
	overlay.DrawerWith(c, &a.knowledgeBaseOptionsOpen, overlay.Options{Width: 720}, func() {
		ui.Column(c).FillWidth().FillHeight().Gap(12).Children(func() {
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "节点选项").FontSize(18).Bold()
				if ui.Button(c, "关闭").Clicked() {
					a.knowledgeBaseOptionsOpen = false
				}
			})
			if a.knowledgeBaseOptionsTruncated {
				ui.Text(c, a.knowledgeBaseOptionsLimitHint()).TextColor(portalMuted)
				return
			}
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("共 %d 条", len(a.knowledgeBaseOptions))).FontSize(11).TextColor(portalMuted)
				if ui.Button(c, "新增选项").Clicked() {
					a.addKnowledgeBaseOption()
				}
			})
			ui.Scroll(c.Key("knowledge-options")).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Row(c).Gap(8).Children(func() {
						ui.Text(c, "排序").Width(70).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "文本").Grow(1).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "值").Grow(1).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "拼音码").Width(90).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "五笔码").Width(90).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "备注").Grow(1).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "状态").Width(90).FontSize(11).TextColor(portalMuted)
						ui.Text(c, "").Width(56)
					})
					for index := range a.knowledgeBaseOptions {
						optionIndex := index
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							order := strconv.Itoa(a.knowledgeBaseOptions[optionIndex].OrderNum)
							ui.TextInput(c.Key(fmt.Sprintf("knowledge-option-order-%d", optionIndex)), &order).Width(70)
							if parsed, err := strconv.Atoi(strings.TrimSpace(order)); err == nil {
								a.knowledgeBaseOptions[optionIndex].OrderNum = parsed
							}
							ui.TextInput(c.Key(fmt.Sprintf("knowledge-option-text-%d", optionIndex)), &a.knowledgeBaseOptions[optionIndex].Text).Placeholder("选项文本").Grow(1)
							ui.TextInput(c.Key(fmt.Sprintf("knowledge-option-value-%d", optionIndex)), &a.knowledgeBaseOptions[optionIndex].Value).Placeholder("选项值").Grow(1)
							ui.TextInput(c.Key(fmt.Sprintf("knowledge-option-pinyin-%d", optionIndex)), &a.knowledgeBaseOptions[optionIndex].PinyinCode).Placeholder("拼音码").Width(90)
							ui.TextInput(c.Key(fmt.Sprintf("knowledge-option-wubi-%d", optionIndex)), &a.knowledgeBaseOptions[optionIndex].WubiCode).Placeholder("五笔码").Width(90)
							ui.TextInput(c.Key(fmt.Sprintf("knowledge-option-comment-%d", optionIndex)), &a.knowledgeBaseOptions[optionIndex].Comment).Placeholder("备注").Grow(1)
							status := dictionaryStatusLabel(a.knowledgeBaseOptions[optionIndex].Status)
							ui.Select(c.Key(fmt.Sprintf("knowledge-option-status-%d", optionIndex)), &status, []string{"正常", "停用"}).Width(90)
							if status == "停用" {
								a.knowledgeBaseOptions[optionIndex].Status = "1"
							} else {
								a.knowledgeBaseOptions[optionIndex].Status = "0"
							}
							if ui.Button(c, "删除").Clicked() {
								a.removeKnowledgeBaseOption(optionIndex)
							}
						})
					}
				})
			})
		})
	})
}

func (a *app) platformFilesAdminView(c *ui.Context) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Select(c.Key("files-project"), &a.platformFileProjectSelection, labels).Label("所属项目").Width(250)
		for _, project := range a.projects {
			if a.platformFileProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.platformFileProjectID {
				a.selectPlatformFileProject(project.ID)
			}
		}
		ui.TextInput(c.Key("files-search"), &a.platformFileKeyword).Placeholder("搜索文件名").Width(220)
		ui.Select(c.Key("files-status"), &a.platformFileStatusLabel, []string{"全部", "上传中", "完成", "已隔离"}).Label("状态").Width(120)
		if mapped := platformFileStatusValue(a.platformFileStatusLabel); mapped != a.platformFileStatus {
			a.platformFileStatus = mapped
			a.platformFilePage = 1
			a.loadPlatformFilesAdmin()
		}
		ui.TextInput(c.Key("files-purpose"), &a.platformFilePurpose).Placeholder("用途").Width(160)
		ui.Select(c.Key("files-page-size"), &a.platformFilePageSizeLabel, []string{"20", "50", "100"}).Label("每页").Width(100)
		if size, err := strconv.Atoi(a.platformFilePageSizeLabel); err == nil && size != a.platformFilePageSize && (size == 20 || size == 50 || size == 100) {
			a.platformFilePageSize = size
			a.platformFilePage = 1
			a.loadPlatformFilesAdmin()
		}
		if ui.Button(c, "查询").Disabled(a.adminLoading).Clicked() {
			a.platformFilePage = 1
			a.loadPlatformFilesAdmin()
		}
		if a.platformFileProjectID > 0 && ui.PrimaryButton(c, "上传文件").Clicked() {
			a.openPlatformFileUploadForm()
		}
	})
	a.platformFileDialog(c)
	if a.adminLoading && !a.platformFileFormOpen {
		ui.Text(c, "正在加载文件…").TextColor(portalMuted)
		return
	}
	if a.adminError != "" && !a.platformFileFormOpen {
		ui.Text(c, a.adminError).TextColor(ui.Hex("#f87171"))
	}
	ui.Text(c, fmt.Sprintf("共 %d 个文件", a.platformFileTotal)).FontSize(11).TextColor(portalMuted)
	if len(a.platformFiles) == 0 {
		ui.Text(c, "暂无文件").TextColor(portalMuted)
	} else {
		for _, file := range a.platformFiles {
			item := file
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, item.OriginalName).Width(240).SingleLine()
				ui.Text(c, platformFileStatusLabel(item.Status)).Width(80)
				ui.Text(c, item.Purpose).Width(140).SingleLine()
				ui.Text(c, fmt.Sprintf("%d B", item.SizeBytes)).Width(90)
				if item.Status == "AVAILABLE" && ui.Button(c, "下载").Clicked() {
					a.downloadPlatformFile(item)
				}
				if item.Status != "QUARANTINED" && ui.Button(c, "隔离").Clicked() {
					a.requestDeleteVersion("files", item.ID, item.Version, item.OriginalName)
				}
			})
		}
	}
	pages := a.platformFileTotalPages
	if pages > 1 {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "上一页").Disabled(a.adminLoading || a.platformFilePage <= 1).Clicked() {
				a.platformFilePage--
				a.loadPlatformFilesAdmin()
			}
			ui.Text(c, fmt.Sprintf("%d / %d", a.platformFilePage, pages)).TextColor(portalMuted)
			if ui.Button(c, "下一页").Disabled(a.adminLoading || a.platformFilePage >= pages).Clicked() {
				a.platformFilePage++
				a.loadPlatformFilesAdmin()
			}
		})
	}
}

func (a *app) platformFileDialog(c *ui.Context) {
	ui.Modal(c, &a.platformFileFormOpen, func() {
		ui.Column(c).Width(480).Gap(12).Children(func() {
			ui.Text(c, "上传文件").FontSize(18).Bold()
			ui.Text(c, "所属项目："+a.knowledgeBaseProjectLabel(a.platformFileProjectID)).FontSize(11).TextColor(portalCyan)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				name := a.platformFileUploadName
				if name == "" {
					name = "尚未选择文件"
				}
				ui.Text(c, name).Grow(1).SingleLine()
				if ui.Button(c, "选择文件").Clicked() {
					a.choosePlatformFileUpload()
				}
			})
			ui.TextInput(c.Key("files-upload-purpose"), &a.platformFileUploadPurpose).Label("用途").Placeholder("例如 PLATFORM 或 SIGNATURE")
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("files-upload-business-type"), &a.platformFileUploadBusinessType).Label("业务类型").Grow(1)
				ui.TextInput(c.Key("files-upload-business-id"), &a.platformFileUploadBusinessID).Label("业务编号").Grow(1)
			})
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(ui.Hex("#f87171"))
			}
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.platformFileFormOpen = false
				}
				if ui.PrimaryButton(c, "开始上传").Disabled(a.adminLoading).Clicked() {
					a.uploadPlatformFile()
				}
			})
		})
	})
}
