package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

// ===== 运营增强：账号管理 =====

// assignableUserRoles 与后端 RBAC 角色集合一致，供新建/调整角色的下拉使用。
var assignableUserRoles = []string{"boss", "supervisor", "worker", "inspector", "warehouse", "processor", "sales", "employee"}

func accountRoleLabel(v string) string {
	if v == "" {
		return "请选择角色"
	}
	return roleName(v)
}

func activeUserCount(users []dto.User) int {
	n := 0
	for _, u := range users {
		if u.Active {
			n++
		}
	}
	return n
}

// ensureUserDefaults 在账号列表首次加载后为「账号维护」预选一个非当前登录账号。
func (a *app) ensureUserDefaults(users []dto.User) {
	if a.auUser.Peek() != "" {
		return
	}
	self := a.userID.Peek()
	pick := ""
	for _, u := range users {
		if u.ID != self {
			pick = strconv.FormatInt(u.ID, 10)
			break
		}
	}
	if pick == "" && len(users) > 0 {
		pick = strconv.FormatInt(users[0].ID, 10)
	}
	if pick != "" {
		a.auUser.Set(pick)
	}
}

func (a *app) accountUserOptions() []string {
	out := []string{""}
	for _, u := range a.accounts.Peek() {
		out = append(out, strconv.FormatInt(u.ID, 10))
	}
	return out
}

func (a *app) accountUserLabel(v string) string {
	if v == "" {
		return "请选择账号"
	}
	for _, u := range a.accounts.Peek() {
		if strconv.FormatInt(u.ID, 10) == v {
			label := u.DisplayName + "（" + roleName(u.Role) + "）"
			if !u.Active {
				label += " · 已停用"
			}
			return label
		}
	}
	return "账号 #" + v
}

func (a *app) usersPage() {
	ui.Column().Style(pageColumn).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("账号管理").Style(textTitle)
			ui.Text("运营增强 · 账号启停、角色调整与密码维护（仅场长/老板可管理账号）").Style(textMuted)
		})

		// KPI 行
		card(s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(36), s.Align(s.Center)).Children(func() {
				miniStat("账号总数", strconv.Itoa(len(a.accounts.Peek())))
				miniStat("启用账号", strconv.Itoa(activeUserCount(a.accounts.Peek())))
				miniStat("我的账号", a.userName.Peek()+"（"+roleName(a.userRole.Peek())+"）")
				miniStat("角色数量", strconv.Itoa(len(assignableUserRoles)))
			})
		})

		// 所有角色可用的自助改密
		card(s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("修改我的密码").Style(textH2)
				ui.Text("所有角色可用；需校验原密码，新密码至少 8 位").Style(textMuted)
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				field("原密码", func() {
					ui.TextInput(a.cpOld).Password(true).Placeholder("当前密码").Style(s.Width(180))
				})
				field("新密码", func() {
					ui.TextInput(a.cpNew).Password(true).Placeholder("至少 8 位").Style(s.Width(180))
				})
				field("确认新密码", func() {
					ui.TextInput(a.cpConfirm).Password(true).Placeholder("再次输入新密码").Style(s.Width(180))
				})
				ui.PrimaryButton("更新密码").Disabled(func() bool { return a.busy.Get() }).OnClick(a.changeMyPassword)
			})
		})

		// 无管理权限时的说明
		ui.Show(func() bool { return !a.can("user:manage") }, func() {
			card(s.MinWidth(0)).Children(func() {
				ui.Text("账号管理需要 user:manage 权限；当前账号仅可修改自己的密码。").Style(textMuted)
			})
		})

		// 管理区（user:manage）
		ui.Show(func() bool { return a.can("user:manage") }, func() {
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("新建账号").Style(textH2)
					ui.Text("用户名创建后不可修改；初始密码至少 8 位").Style(textMuted)
				})
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					field("用户名", func() {
						ui.TextInput(a.nuUsername).Placeholder("如 lin_01").Style(s.Width(150))
					})
					field("姓名", func() {
						ui.TextInput(a.nuDisplay).Placeholder("显示姓名").Style(s.Width(140))
					})
					field("角色", func() {
						ui.SelectNamed(a.nuRole, func() []string { return assignableUserRoles }, accountRoleLabel).Style(s.Width(150))
					})
					field("初始密码", func() {
						ui.TextInput(a.nuPassword).Password(true).Placeholder("至少 8 位").Style(s.Width(180))
					})
					ui.PrimaryButton("创建账号").Disabled(func() bool { return a.busy.Get() }).OnClick(a.createUserAccount)
				})
			})

			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("账号维护").Style(textH2)
					ui.Text("调整角色立即生效；重置密码不展示明文").Style(textMuted)
				})
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					field("目标账号", func() {
						ui.SelectNamed(a.auUser, func() []string { return a.accountUserOptions() }, a.accountUserLabel).Style(s.Width(240))
					})
					field("新角色", func() {
						ui.SelectNamed(a.auRole, func() []string { return assignableUserRoles }, accountRoleLabel).Style(s.Width(150))
					})
					ui.Button("调整角色").Disabled(func() bool { return a.busy.Get() }).OnClick(a.applyUserRole)
				})
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					field("重置密码", func() {
						ui.TextInput(a.auPassword).Password(true).Placeholder("新密码至少 8 位").Style(s.Width(240))
					})
					ui.Button("重置密码").Disabled(func() bool { return a.busy.Get() }).OnClick(a.resetSelectedUserPassword)
				})
			})

			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("账号列表").Style(textH2)
					ui.Text("停用后该账号令牌立即失效；角色变更立即生效").Style(textMuted)
				})
				ui.Table(a.accounts, func(r dto.User) int64 { return r.ID }, []ui.TableColumn{
					{Title: "用户名", Width: 150},
					{Title: "姓名", Width: 140},
					{Title: "角色", Width: 130},
					{Title: "状态", Width: 80},
					{Title: "创建时间", Width: 150},
					{Title: "操作", MinWidth: 120},
				}, func(r dto.User, col int) {
					switch col {
					case 0:
						ui.Text(r.Username)
					case 1:
						ui.Text(r.DisplayName)
					case 2:
						ui.Text(roleName(r.Role))
					case 3:
						if r.Active {
							ui.Text("启用")
						} else {
							ui.Text("停用").Style(textMuted)
						}
					case 4:
						if r.CreatedAt.IsZero() {
							ui.Text("—").Style(textMuted)
						} else {
							ui.Text(r.CreatedAt.Local().Format("2006-01-02 15:04"))
						}
					case 5:
						if r.ID == a.userID.Peek() {
							ui.Text("当前登录").Style(textMuted)
						} else {
							label := "停用"
							if !r.Active {
								label = "启用"
							}
							row := r
							ui.Button(label).Disabled(func() bool { return a.busy.Get() }).OnClick(func() {
								a.toggleUserActive(row)
							})
						}
					}
				}).Style(s.Height(260))
			})
		})
	})
}

// refreshUsers 重新拉取账号列表并同步下拉默认选中项。
func (a *app) refreshUsers() bool {
	accounts, err := a.client.UsersAll()
	if err != nil {
		a.setNotice("刷新账号列表失败："+err.Error(), true)
		return false
	}
	a.accounts.Set(accounts)
	a.ensureUserDefaults(accounts)
	return true
}

func (a *app) createUserAccount() {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	created, err := a.client.CreateUser(dto.CreateUserRequest{
		Username:    strings.TrimSpace(a.nuUsername.Peek()),
		DisplayName: strings.TrimSpace(a.nuDisplay.Peek()),
		Role:        a.nuRole.Peek(),
		Password:    a.nuPassword.Peek(),
	})
	if err != nil {
		a.setNotice("创建账号失败："+err.Error(), true)
		return
	}
	a.nuUsername.Set("")
	a.nuDisplay.Set("")
	a.nuPassword.Set("")
	if a.refreshUsers() {
		a.setNotice(fmt.Sprintf("账号已创建：%s（%s）", created.Username, roleName(created.Role)), false)
	}
}

func (a *app) toggleUserActive(u dto.User) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	next := !u.Active
	updated, err := a.client.UpdateUser(u.ID, dto.UpdateUserRequest{Active: &next})
	if err != nil {
		a.setNotice("更新账号状态失败："+err.Error(), true)
		return
	}
	if a.refreshUsers() {
		if updated.Active {
			a.setNotice("已启用账号："+updated.Username, false)
		} else {
			a.setNotice("已停用账号："+updated.Username+"（令牌立即失效）", false)
		}
	}
}

func (a *app) parseTargetUserID(raw string) (int64, bool) {
	if raw == "" {
		a.setNotice("请先选择目标账号", true)
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		a.setNotice("目标账号不合法", true)
		return 0, false
	}
	return id, true
}

func (a *app) applyUserRole() {
	if a.busy.Peek() {
		return
	}
	id, ok := a.parseTargetUserID(a.auUser.Peek())
	if !ok {
		return
	}
	role := a.auRole.Peek()
	a.busy.Set(true)
	defer a.busy.Set(false)
	updated, err := a.client.UpdateUser(id, dto.UpdateUserRequest{Role: &role})
	if err != nil {
		a.setNotice("调整角色失败："+err.Error(), true)
		return
	}
	if a.refreshUsers() {
		a.setNotice(fmt.Sprintf("已调整 %s 的角色为 %s", updated.DisplayName, roleName(updated.Role)), false)
	}
}

func (a *app) resetSelectedUserPassword() {
	if a.busy.Peek() {
		return
	}
	id, ok := a.parseTargetUserID(a.auUser.Peek())
	if !ok {
		return
	}
	pw := a.auPassword.Peek()
	if pw == "" {
		a.setNotice("请输入新密码", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if err := a.client.ResetUserPassword(id, pw); err != nil {
		a.setNotice("重置密码失败："+err.Error(), true)
		return
	}
	a.auPassword.Set("")
	a.setNotice("密码已重置（不展示明文），请通知用户使用新密码登录", false)
}

func (a *app) changeMyPassword() {
	if a.busy.Peek() {
		return
	}
	oldPw, newPw, confirm := a.cpOld.Peek(), a.cpNew.Peek(), a.cpConfirm.Peek()
	if oldPw == "" {
		a.setNotice("请输入原密码", true)
		return
	}
	if newPw != confirm {
		a.setNotice("两次输入的新密码不一致", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if err := a.client.ChangePassword(oldPw, newPw); err != nil {
		a.setNotice("修改密码失败："+err.Error(), true)
		return
	}
	a.cpOld.Set("")
	a.cpNew.Set("")
	a.cpConfirm.Set("")
	a.setNotice("密码已更新，下次登录请使用新密码", false)
}
