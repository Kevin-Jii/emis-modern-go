package main

import (
	"fmt"
	"strings"
	"time"

	"emis-desktop/internal/api"
	"emis-desktop/internal/loading"
	"emis-desktop/internal/visual"

	"github.com/egoist/mygo/ui"
)

var (
	loginNavy    = ui.Hex("#153a5b")
	loginInk     = ui.Hex("#263746")
	loginMuted   = ui.Hex("#71808d")
	loginLine    = ui.Hex("#cbd5dc")
	loginSoft    = ui.Hex("#f3f7f9")
	loginPrimary = ui.Hex("#1976a3")
	loginAccent  = ui.Hex("#e6a34a")
	loginDanger  = ui.Hex("#c0392b")
	portalBG     = ui.Hex("#0c1b32")
	portalInk    = ui.Hex("#e8f5ff")
	portalMuted  = ui.Hex("#a1b7d0")
	portalCyan   = ui.Hex("#55d7f0")
)

func (a *app) view(c *ui.Context) {
	a.applyAppearance(c)
	switch a.screen {
	case screenRestoring:
		a.restoringView(c)
	case screenWorkbench:
		a.workbenchView(c)
	case screenPlatformAdmin:
		a.platformAdminView(c)
	default:
		a.loginView(c)
	}
	a.globalLoading(c)
}

func (a *app) globalLoading(c *ui.Context) {
	if !a.pending {
		return
	}
	message := "正在登录…"
	if a.screen == screenRestoring {
		message = "正在恢复安全登录状态…"
	}
	loading.Overlay(c, true, message)
}

func (a *app) restoringView(c *ui.Context) {
	ui.Column(c).Fill().Center().Gap(12).Background(portalBG).TextColor(portalInk).Children(func() {
		brandMark(c, 64)
		ui.Text(c, "EMIS").FontSize(28).Bold().TextColor(portalCyan)
		loading.Status(c, "正在恢复安全登录状态…")
	})
}

func (a *app) loginView(c *ui.Context) {
	width, _ := c.Size()
	if width < 860 {
		ui.Column(c).Fill().Background(ui.Hex("#ffffff")).Padding(30, 24).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(0, 0, 56, 0).Children(func() {
				brandMark(c, 34)
				ui.Text(c, "EMIS").Bold().FontSize(17).TextColor(loginNavy)
				ui.Text(c, "主身份认证平台").TextColor(loginMuted)
			})
			a.loginForm(c)
		})
		return
	}
	ui.Row(c).Fill().Children(func() {
		a.loginIntro(c)
		ui.Column(c).Grow(1.1).Basis(440).MinWidth(440).FillHeight().Center().Padding(48).Background(ui.Hex("#ffffff")).Children(func() {
			a.loginForm(c)
		})
	})
}

func (a *app) loginIntro(c *ui.Context) {
	ui.Column(c).Grow(.9).Basis(420).MinWidth(420).FillHeight().Padding(42, 56).Background(loginNavy).TextColor(ui.Hex("#ffffff")).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			brandMark(c, 32)
			ui.Text(c, "EMIS / IDENTITY").FontSize(11).Bold()
		})
		ui.Spacer(c)
		ui.Column(c).MaxWidth(470).Gap(10).Children(func() {
			ui.Text(c, "UNIFIED ACCESS CONTROL").FontSize(10).Bold().TextColor(ui.Hex("#b9dbe8"))
			ui.Text(c, "一处身份，").FontSize(48).Bold().Height(64)
			ui.Text(c, "连接所有项目。").FontSize(48).Bold().Height(64).TextColor(loginAccent)
			ui.Text(c, "统一管理用户、项目入口与权限边界，").FontSize(14).Height(24).Margin(9, 0, 0, 0).TextColor(ui.Hex("#d3e6ed"))
			ui.Text(c, "让每一次访问都有清晰的归属。").FontSize(14).Height(24).TextColor(ui.Hex("#d3e6ed"))
		})
		ui.Spacer(c)
		ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "Kevin的DEMO").FontSize(11).TextColor(ui.Hex("#b2c8d1"))
			ui.Text(c, "v0.1.0").FontSize(11).TextColor(ui.Hex("#b2c8d1"))
		})
	})
}

func (a *app) loginForm(c *ui.Context) {
	ui.Column(c).FillWidth().MaxWidth(390).Gap(9).TextColor(loginInk).Children(func() {
		ui.Text(c, "WELCOME BACK").FontSize(10).Bold().TextColor(loginPrimary)
		ui.Text(c, "登录认证平台").FontSize(28).Bold().Margin(6, 0, 0, 0)
		ui.Text(c, "使用工号继续").FontSize(13).TextColor(loginMuted).Margin(0, 0, 14, 0)

		loginField(ui.TextInput(c.Key("username"), &a.username).Label("工号").Placeholder("请输入工号").Disabled(a.pending))
		password := loginField(ui.TextInput(c.Key("password"), &a.password).Label("密码").Placeholder("请输入密码").Disabled(a.pending).OnSubmit(a.submitLogin))
		if !a.showPassword {
			password.Password()
		}
		ui.Checkbox(c, &a.showPassword, "显示密码").Disabled(a.pending).TextColor(loginInk)
		a.sliderView(c)
		ui.Checkbox(c, &a.remember, "记住账号").Disabled(a.pending).TextColor(loginInk)
		if a.errorMessage != "" {
			ui.Text(c, a.errorMessage).Label("登录错误").FontSize(12).TextColor(loginDanger)
		}
		label := "登录平台    →"
		if a.pending {
			label = "正在登录"
		}
		if ui.PrimaryButton(c, label).Label("登录平台").FillWidth().Height(44).Margin(8, 0, 0, 0).Disabled(a.pending).Clicked() {
			a.submitLogin()
		}
		ui.Text(c, "统一身份认证 · 安全访问受控项目").FontSize(11).TextColor(loginMuted).TextAlign(ui.Center).FillWidth().Margin(20, 0, 0, 0)
	})
}

func loginField(input ui.Element) ui.Element {
	return input.FillWidth().Height(44).Radius(6).Background(loginSoft).Border(1, loginLine).TextColor(loginInk)
}

func (a *app) sliderView(c *ui.Context) {
	const trackWidth, trackHeight, thumbSize = float32(visual.LoginFormWidth), float32(visual.ControlHeight), float32(visual.ControlHeight)
	maxX := trackWidth - thumbSize
	ui.Text(c, "安全验证").FontSize(12).Bold().Margin(5, 0, 0, 0)

	progress := a.slider.X + thumbSize
	if progress < thumbSize {
		progress = thumbSize
	}
	if progress > trackWidth {
		progress = trackWidth
	}
	trackColor, progressColor, thumbColor := loginSoft, ui.Hex("#d7e6fb"), ui.Hex("#3068e8")
	label, labelColor, icon := "按住滑块，向右拖动", loginMuted, iconSliderChevrons
	if a.verified {
		trackColor, progressColor, thumbColor = ui.Hex("#e8f6ee"), ui.Hex("#d4efdf"), ui.Hex("#2f9e64")
		label, labelColor, icon = "验证通过", ui.Hex("#1f7a4d"), iconSliderCheck
		a.slider.X = maxX
		progress = trackWidth
	}

	ui.Box(c).Label("安全验证").Width(trackWidth).MaxWidth(trackWidth).Height(trackHeight).Radius(visual.ControlRadius).Border(1, loginLine).Background(trackColor).Children(func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(progress).Height(trackHeight).Background(progressColor)
		ui.Text(c, label).Fill().Center().FontSize(12).TextColor(labelColor).Padding(0, 10, 0, thumbSize+8)
		thumb := ui.Box(c.Key("slider-thumb")).Label("安全验证滑块").Absolute().Left(0).Top(0).Size(thumbSize, trackHeight).Radius(visual.ControlRadius).Background(thumbColor)
		thumb.Children(func() {
			ui.Row(c).Fill().Center().Children(func() {
				ui.Icon(c, icon).Size(18, 18).TextColor(ui.Hex("#ffffff"))
			})
		})
		if !a.verified && !a.pending {
			thumb = thumb.Draggable(&a.slider, ui.DraggableOptions{Axis: ui.Horizontal, Bounds: &ui.Rect{W: maxX}, Rigid: true})
		}
		if _, _, ended := thumb.DragEnded(); ended {
			if a.slider.X >= maxX-2 {
				a.slider.X, a.verified, a.errorMessage = maxX, true, ""
			} else {
				a.resetSlider()
			}
		}
	})
}

func (a *app) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *app) workbenchView(c *ui.Context) {
	ui.Column(c).Fill().Background(portalBG).TextColor(portalInk).Children(func() {
		ui.Row(c).FillWidth().Height(visual.PortalHeaderHeight).Padding(0, 42).AlignItems(ui.Center).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(portalLine).Background(portalHeader).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				brandMark(c, 34)
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "EMIS").FontSize(15).Bold().TextColor(portalCyan)
					ui.Text(c, "主身份认证平台").FontSize(10).TextColor(portalMuted)
				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(18).Children(func() {
				ui.Text(c, a.clock().Format("2006-01-02 15:04")).FontSize(11).TextColor(portalMuted)
				ui.Text(c, "● 认证服务在线").FontSize(11).TextColor(portalCyan)
				a.themeToggle(c)
				a.notificationCenter(c)
				account := ui.Button(c.Key("account-button"), "").Label("账户菜单").Children(func() {
					ui.Text(c, accountInitial(a.user)).FontSize(11).Bold().TextColor(portalBG).Size(26, 26).Center().Radius(13).Background(portalCyan)
					ui.Text(c, a.user.RealName+"  ▾").FontSize(12)
				})
				if account.Clicked() {
					a.accountMenuOpen = !a.accountMenuOpen
				}
				ui.Popover(c, account, &a.accountMenuOpen, func() { a.accountMenu(c) })
			})
		})
		ui.Column(c).Grow(1).Center().Gap(12).Padding(18, 42).Children(func() {
			if len(a.projects) == 0 {
				ui.Text(c, "暂无可访问项目").FontSize(20).Bold()
				ui.Text(c, "项目需要先绑定院区，并为当前用户分配项目权限。").TextColor(portalMuted)
				return
			}
			ui.Text(c, "已授权项目入口").FontSize(10).TextColor(portalMuted)
			a.projectGrid(c)
			if pages := projectPageCount(len(a.projects)); pages > 1 {
				a.projectPagination(c, pages)
			}
			if a.errorMessage != "" {
				ui.Text(c, a.errorMessage).FontSize(11).TextColor(loginDanger)
			}
		})
		if len(a.menuGroups) > 0 {
			a.portalMenuBar(c)
		}
		ui.Row(c).FillWidth().Padding(10, 42).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "EMIS IDENTITY FABRIC").FontSize(9).TextColor(portalMuted)
			ui.Text(c, "当前用户："+a.user.EmployeeNo+" · 权限范围已加载").FontSize(9).TextColor(portalMuted)
		})
		if a.accountMessage != "" {
			ui.Text(c, a.accountMessage).FontSize(11).TextColor(portalCyan).Absolute().Right(42).Bottom(34)
		}
	})
	a.accountDialogs(c)
}

func (a *app) notificationCenter(c *ui.Context) {
	label := "消息中心"
	if a.notificationPage.UnreadTotal > 0 {
		label = fmt.Sprintf("消息中心，%d 条未读", a.notificationPage.UnreadTotal)
	}
	bell := ui.Button(c.Key("notification-button"), "🔔").Label(label).Size(36, 36)
	if bell.Clicked() {
		a.toggleNotifications()
	}
	ui.Popover(c, bell, &a.notificationOpen, func() {
		ui.Column(c).Width(390).Gap(12).Padding(6).Children(func() {
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "消息中心").FontSize(16).Bold()
					summary := "消息已全部处理"
					if a.notificationPage.UnreadTotal > 0 {
						summary = fmt.Sprintf("%d 条未读，其中 %d 条紧急", a.notificationPage.UnreadTotal, a.notificationPage.CriticalUnread)
					}
					ui.Text(c, summary).FontSize(11).TextColor(portalMuted)
				})
				if ui.Button(c, "刷新").Disabled(a.notificationLoading).Clicked() {
					a.refreshNotifications()
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, "未读").Disabled(a.notificationUnread).Clicked() {
					a.notificationUnread = true
					a.refreshNotifications()
				}
				if ui.Button(c, "全部").Disabled(!a.notificationUnread).Clicked() {
					a.notificationUnread = false
					a.refreshNotifications()
				}
				before := a.notificationCategory
				ui.Select(c, &a.notificationCategory, []string{"全部类型", "危急值提醒", "会诊提醒", "床位提醒", "检查完成", "待审核"}).Label("消息分类")
				if before != a.notificationCategory {
					a.refreshNotifications()
				}
			})
			if a.notificationLoading {
				ui.Text(c, "正在同步消息").TextColor(portalMuted)
			} else if a.notificationError != "" {
				ui.Text(c, a.notificationError).TextColor(loginDanger)
			} else if len(a.notificationPage.Rows) == 0 {
				message := "当前没有未读消息"
				if !a.notificationUnread {
					message = "当前没有消息"
				}
				ui.Column(c).Height(120).Center().Gap(6).Children(func() {
					ui.Text(c, "🔕").FontSize(24)
					ui.Text(c, message).Bold()
					ui.Text(c, "新消息会在这里集中显示").FontSize(11).TextColor(portalMuted)
				})
			} else {
				ui.Column(c).MaxHeight(360).Gap(6).Children(func() {
					for _, row := range a.notificationPage.Rows {
						notification := row
						a.notificationRow(c, notification)
					}
				})
			}
			ui.Divider(c)
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				status := a.notificationStatus
				if status == "" {
					status = "通知服务已连接"
				}
				ui.Text(c, "● "+status).FontSize(10).TextColor(portalCyan)
				if ui.Button(c, "全部标为已读").Disabled(a.notificationLoading || a.notificationPage.UnreadTotal == 0).Clicked() {
					a.markAllNotificationsRead()
				}
			})
		})
	})
}

func (a *app) notificationRow(c *ui.Context, notification api.Notification) {
	label := notificationCategoryLabel(notification.Category)
	button := ui.Button(c.Key(fmt.Sprintf("notification-%d", notification.ID)), "").Label(label + "：" + notification.Title).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, label).FontSize(10).TextColor(portalCyan)
				ui.Text(c, notification.OccurredAt).FontSize(10).TextColor(portalMuted)
			})
			ui.Text(c, notification.Title).Bold()
			if notification.Content != "" {
				ui.Text(c, notification.Content).FontSize(11).TextColor(portalMuted)
			}
		})
	})
	if button.Clicked() {
		a.openNotification(notification)
	}
}

func notificationCategoryCode(label string) string {
	switch label {
	case "危急值提醒":
		return "CRITICAL_VALUE"
	case "会诊提醒":
		return "CONSULTATION"
	case "床位提醒":
		return "BED"
	case "检查完成":
		return "EXAM_COMPLETED"
	case "待审核":
		return "PENDING_REVIEW"
	default:
		return ""
	}
}

func notificationCategoryLabel(category string) string {
	switch category {
	case "CRITICAL_VALUE":
		return "危急值提醒"
	case "CONSULTATION":
		return "会诊提醒"
	case "BED":
		return "床位提醒"
	case "EXAM_COMPLETED":
		return "检查完成"
	case "PENDING_REVIEW":
		return "待审核"
	default:
		return "系统通知"
	}
}

func accountInitial(user api.User) string {
	value := strings.TrimSpace(user.RealName)
	if value == "" {
		value = strings.TrimSpace(user.EmployeeNo)
	}
	chars := []rune(value)
	if len(chars) == 0 {
		return "?"
	}
	return string(chars[len(chars)-1])
}

func (a *app) accountMenu(c *ui.Context) {
	ui.Column(c).Width(240).Gap(10).Padding(6).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, accountInitial(a.user)).Bold().TextColor(portalBG).Size(34, 34).Center().Radius(17).Background(portalCyan)
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, a.user.RealName).Bold()
				ui.Text(c, a.user.EmployeeNo).FontSize(11).TextColor(portalMuted)
			})
		})
		ui.Divider(c)
		if ui.Button(c, "修改个人信息").FillWidth().Clicked() {
			a.openProfile()
		}
		if ui.Button(c, "修改密码").FillWidth().Clicked() {
			a.openPassword()
		}
		if ui.Button(c, "退出登录").FillWidth().Disabled(a.pending).Clicked() {
			a.accountMenuOpen = false
			a.logout()
		}
	})
}

func (a *app) accountDialogs(c *ui.Context) {
	ui.Modal(c, &a.profileOpen, func() {
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, "修改个人信息").FontSize(20).Bold()
			ui.Text(c, "更新身份平台中的基础联系信息。工号与所属部门不可在此修改。").FontSize(12).TextColor(portalMuted)
			ui.TextInput(c.Key("profile-name"), &a.profileName).Label("姓名").Placeholder("请输入姓名").FillWidth().Disabled(a.pending)
			ui.TextInput(c.Key("profile-phone"), &a.profilePhone).Label("手机号").Placeholder("请输入手机号").FillWidth().Disabled(a.pending)
			ui.TextInput(c.Key("profile-email"), &a.profileEmail).Label("邮箱").Placeholder("name@example.com").FillWidth().Disabled(a.pending)
			a.accountDialogMessage(c)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Disabled(a.pending).Clicked() {
					a.profileOpen = false
				}
				if ui.PrimaryButton(c, "保存信息").Disabled(a.pending).Clicked() {
					a.submitProfile()
				}
			})
		})
	})
	ui.Modal(c, &a.passwordOpen, func() {
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, "修改密码").FontSize(20).Bold()
			ui.Text(c, "修改成功后，除当前设备外的其他登录会话将自动退出。").FontSize(12).TextColor(portalMuted)
			ui.TextInput(c.Key("current-password"), &a.currentPassword).Label("原密码").Placeholder("请输入原密码").FillWidth().Password().Disabled(a.pending)
			ui.TextInput(c.Key("new-password"), &a.newPassword).Label("新密码").Placeholder("至少8个字符，最长72个字节").FillWidth().Password().Disabled(a.pending)
			ui.TextInput(c.Key("confirm-password"), &a.confirmPassword).Label("确认新密码").Placeholder("请再次输入新密码").FillWidth().Password().Disabled(a.pending)
			a.accountDialogMessage(c)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Disabled(a.pending).Clicked() {
					a.passwordOpen = false
				}
				if ui.PrimaryButton(c, "确认修改").Disabled(a.pending).Clicked() {
					a.submitPassword()
				}
			})
		})
	})
}

func (a *app) accountDialogMessage(c *ui.Context) {
	if a.accountMessage != "" {
		ui.Text(c, a.accountMessage).FontSize(12).TextColor(loginDanger)
	}
}

func (a *app) portalMenuBar(c *ui.Context) {
	ui.Row(c).FillWidth().Padding(14, 42).Gap(54).Justify(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(portalLine).Children(func() {
		for groupIndex, group := range a.menuGroups {
			groupValue := group
			accent := projectAccents[groupIndex%len(projectAccents)]
			ui.Column(c.Key("menu-group-" + group.Key)).Gap(8).Children(func() {
				ui.Text(c, "—  "+groupValue.Name).FontSize(10).TextColor(portalMuted)
				ui.Row(c).Gap(8).Children(func() {
					for _, menu := range groupValue.Items {
						menuValue := menu
						ui.Button(c.Key(fmt.Sprintf("menu-%d", menu.ID)), menu.Name).Label(menu.Name).Height(38).Border(1, portalLine).TextColor(accent).OnClick(func() { a.openPlatformMenu(menuValue) })
					}
				})
			})
		}
	})
}

const projectsPerPage = 8

var projectAccents = []ui.Color{
	ui.Hex("#38d9e8"), ui.Hex("#a78bfa"), ui.Hex("#f1b866"), ui.Hex("#63e6a3"),
	ui.Hex("#f08baa"), ui.Hex("#72a7ff"), ui.Hex("#50c7a8"), ui.Hex("#e58a5c"),
}

func projectPageCount(count int) int {
	if count <= 0 {
		return 1
	}
	return (count + projectsPerPage - 1) / projectsPerPage
}

func projectSlots(projects []api.Project, page int) []*api.Project {
	slots := make([]*api.Project, projectsPerPage)
	start := page * projectsPerPage
	if start >= len(projects) {
		return slots
	}
	end := min(start+projectsPerPage, len(projects))
	priority := [...]int{1, 6, 5, 2, 0, 7, 4, 3}
	for index := start; index < end; index++ {
		project := projects[index]
		slots[priority[index-start]] = &project
	}
	return slots
}

func (a *app) projectGrid(c *ui.Context) {
	slots := projectSlots(a.projects, a.projectPage)
	ui.Column(c).Gap(0).Children(func() {
		ui.Row(c).Gap(visual.HexGap).Margin(0, 0, -visual.HexRowOverlap, (visual.HexWidth+visual.HexGap)/2).Children(func() {
			for i := 0; i < 4; i++ {
				a.projectHex(c, slots[i], i)
			}
		})
		ui.Row(c).Gap(visual.HexGap).Children(func() {
			for i := 4; i < 8; i++ {
				a.projectHex(c, slots[i], i)
			}
		})
	})
}

func hexagonPath(r ui.Rect) *ui.Path {
	return (&ui.Path{}).MoveTo(r.X+r.W/2, r.Y).LineTo(r.X+r.W, r.Y+r.H/4).
		LineTo(r.X+r.W, r.Y+r.H*3/4).LineTo(r.X+r.W/2, r.Y+r.H).
		LineTo(r.X, r.Y+r.H*3/4).LineTo(r.X, r.Y+r.H/4).Close()
}

func (a *app) projectHex(c *ui.Context, project *api.Project, slot int) {
	accent := projectAccents[slot%len(projectAccents)]
	key := fmt.Sprintf("placeholder-%d", slot)
	label := ""
	if project != nil {
		key, label = fmt.Sprintf("project-%d", project.ID), project.Name
	}
	button := ui.ButtonBase(c.Key(key)).Label(label).Size(visual.HexWidth, visual.HexHeight).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillPath(hexagonPath(r), accent)
			inner := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
			p.FillPath(hexagonPath(inner), portalHexInner)
		}).
		HitTest(func(x, y float32, r ui.Rect) bool { return hexagonPath(r).Contains(x, y) })
	if project == nil {
		button.Disabled(true)
		return
	}
	projectValue := *project
	button.OnClick(func() { a.launchProject(projectValue) }).Children(func() {
		ui.Column(c).Fill().Center().Gap(10).Children(func() {
			ui.Text(c, "◇").FontSize(32).TextColor(accent)
			ui.Text(c, projectValue.Name).MaxWidth(112).FontSize(13).Bold().TextAlign(ui.Center)
		})
	})
}

func (a *app) projectPagination(c *ui.Context, pages int) {
	ui.Row(c).Height(34).AlignItems(ui.Center).Gap(12).Children(func() {
		if ui.Button(c, "‹").Label("上一页").Width(34).Disabled(a.projectPage == 0).Clicked() {
			a.projectPage--
		}
		ui.Textf(c, "%d  /  %d", a.projectPage+1, pages).Width(56).TextAlign(ui.Center).FontSize(10).TextColor(portalMuted)
		if ui.Button(c, "›").Label("下一页").Width(34).Disabled(a.projectPage == pages-1).Clicked() {
			a.projectPage++
		}
	})
}
