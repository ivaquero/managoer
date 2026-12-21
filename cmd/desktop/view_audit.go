package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

// ===== 运营增强：审计日志 =====

const auditPageSize = 20

// auditDetailText 将审计详情 JSON 压缩为单行摘要，过长截断，空对象显示「—」。
func auditDetailText(raw json.RawMessage) string {
	txt := strings.TrimSpace(string(raw))
	if txt == "" || txt == "{}" {
		return "—"
	}
	r := []rune(txt)
	if len(r) > 96 {
		return string(r[:96]) + "…"
	}
	return txt
}

func auditRoleText(role string) string {
	if role == "" {
		return "—"
	}
	return roleName(role)
}

func (a *app) auditActionOptions() []string {
	out := []string{""}
	if f := a.auditFacets.Get(); f != nil {
		out = append(out, f.Actions...)
	}
	return out
}

func (a *app) auditActionLabel(v string) string {
	if v == "" {
		return "全部动作"
	}
	return v
}

func (a *app) auditEntityOptions() []string {
	out := []string{""}
	if f := a.auditFacets.Get(); f != nil {
		out = append(out, f.Entities...)
	}
	return out
}

func (a *app) auditEntityLabel(v string) string {
	if v == "" {
		return "全部实体"
	}
	return v
}

func (a *app) auditUserOptions() []string {
	out := []string{""}
	if f := a.auditFacets.Get(); f != nil {
		for _, u := range f.Users {
			out = append(out, strconv.FormatInt(u.ID, 10))
		}
		if f.HasSystem {
			out = append(out, "0")
		}
	}
	return out
}

func (a *app) auditUserLabel(v string) string {
	switch v {
	case "":
		return "全部操作人"
	case "0":
		return "系统"
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	if f := a.auditFacets.Get(); f != nil {
		for _, u := range f.Users {
			if u.ID == n {
				if u.Role != "" {
					return u.Name + "（" + roleName(u.Role) + "）"
				}
				return u.Name
			}
		}
	}
	return "用户#" + v
}

func (a *app) auditLogsPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("审计日志").Style(textTitle)
				ui.Text("运营增强 · 关键写操作留痕查询（只读；不记录密码明文）").Style(textMuted)
			})

			// 汇总 KPI
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				kpiCard("当前筛选日志数", func() string {
					return strconv.Itoa(a.auditTotal.Get())
				}, func() string {
					pages := a.auditPages.Get()
					if pages < 1 {
						pages = 1
					}
					return fmt.Sprintf("第 %d / %d 页 · 每页 %d 条", a.auditPage.Get(), pages, auditPageSize)
				}, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("操作用户", func() string {
					f := a.auditFacets.Get()
					if f == nil {
						return "—"
					}
					n := len(f.Users)
					if f.HasSystem {
						n++
					}
					return strconv.Itoa(n)
				}, func() string { return "有留痕的账号数（含系统写入）" }, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("动作种类", func() string {
					f := a.auditFacets.Get()
					if f == nil {
						return "—"
					}
					return strconv.Itoa(len(f.Actions))
				}, func() string { return "服务端动作去重" }, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("实体种类", func() string {
					f := a.auditFacets.Get()
					if f == nil {
						return "—"
					}
					return strconv.Itoa(len(f.Entities))
				}, func() string { return "服务端实体去重" }, func() s.Attr { return s.TextColor(s.Palette.Text) })
			})

			// 过滤与分页
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.SelectNamed(a.auditUser, func() []string { return a.auditUserOptions() }, func(v string) string { return a.auditUserLabel(v) }).Label("操作人").Style(s.Width(140))
					ui.SelectNamed(a.auditAction, func() []string { return a.auditActionOptions() }, func(v string) string { return a.auditActionLabel(v) }).Label("动作").Style(s.Width(200))
					ui.SelectNamed(a.auditEntity, func() []string { return a.auditEntityOptions() }, func(v string) string { return a.auditEntityLabel(v) }).Label("实体").Style(s.Width(160))
					ui.TextInput(a.auditFrom).Placeholder("YYYY-MM-DD").Label("起始日期").Style(s.Width(124))
					ui.TextInput(a.auditTo).Placeholder("YYYY-MM-DD").Label("结束日期").Style(s.Width(124))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(a.auditKeyword).Placeholder("动作 / 实体 / 实体ID / 详情").Label("关键词").Style(s.Width(260))
					ui.Button("查询").Disabled(func() bool { return a.busy.Get() }).OnClick(a.searchAuditLogs)
					ui.Button("重置").Disabled(func() bool { return a.busy.Get() }).OnClick(a.resetAuditFilters)
					ui.PrimaryButton("导出 CSV").Disabled(func() bool { return a.busy.Get() }).OnClick(a.exportAuditLogs)
					ui.Spacer()
					ui.Button("上一页").Disabled(func() bool { return a.busy.Get() || a.auditPage.Get() <= 1 }).OnClick(a.prevAuditPage)
					ui.Text(func() string {
						pages := a.auditPages.Get()
						if pages < 1 {
							pages = 1
						}
						return fmt.Sprintf("第 %d / %d 页", a.auditPage.Get(), pages)
					}).Style(textMuted)
					ui.Button("下一页").Disabled(func() bool { return a.busy.Get() || a.auditPage.Get() >= a.auditPages.Get() }).OnClick(a.nextAuditPage)
				})
			})

			// 操作流水
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("操作流水").Style(textH2)
					ui.Text("按时间倒序；详情为操作时写入的 JSON").Style(textMuted)
					ui.Spacer()
					ui.Show(func() bool { return a.auditExportPath.Get() != "" }, func() {
						ui.Text(func() string { return "最近导出：" + a.auditExportPath.Get() }).Style(textMuted)
					})
				})
				ui.Dynamic(func() {
					if len(a.auditLogs.Get()) == 0 {
						ui.Text("暂无符合条件的审计日志").Style(textMuted)
						return
					}
					ui.Table(a.auditLogs, func(r dto.AuditLogDTO) int64 { return r.ID }, []ui.TableColumn{
						{Title: "时间", Width: 150},
						{Title: "操作人", Width: 96},
						{Title: "角色", Width: 96},
						{Title: "动作", Width: 200},
						{Title: "实体", Width: 150},
						{Title: "实体ID", Width: 88, Align: s.End},
						{Title: "详情", MinWidth: 180},
					}, func(r dto.AuditLogDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.CreatedAt.Local().Format("2006-01-02 15:04:05"))
						case 1:
							if r.UserID == nil {
								ui.Text("系统").Style(textMuted)
							} else {
								ui.Text(r.UserName)
							}
						case 2:
							ui.Text(auditRoleText(r.UserRole)).Style(textMuted)
						case 3:
							ui.Text(r.Action)
						case 4:
							if r.Entity == "" {
								ui.Text("—").Style(textMuted)
							} else {
								ui.Text(r.Entity)
							}
						case 5:
							if r.EntityID == "" {
								ui.Text("—").Style(textMuted)
							} else {
								ui.Text(r.EntityID)
							}
						case 6:
							ui.Text(auditDetailText(r.Detail)).Style(textMuted)
						}
					}).Style(s.Height(380))
				})
			})
		})
	})
}

// loadAuditLogs 按当前筛选条件加载指定页并刷新汇总信号。
func (a *app) loadAuditLogs(page int) {
	if a.busy.Peek() {
		return
	}
	if page < 1 {
		page = 1
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	res, err := a.client.AuditLogs(
		a.auditAction.Peek(), a.auditEntity.Peek(), a.auditUser.Peek(),
		a.auditFrom.Peek(), a.auditTo.Peek(), strings.TrimSpace(a.auditKeyword.Peek()),
		page, auditPageSize,
	)
	if err != nil {
		a.setNotice("加载审计日志失败："+err.Error(), true)
		return
	}
	a.auditLogs.Set(res.Items)
	a.auditTotal.Set(int(res.Total))
	a.auditPages.Set(res.Pages)
	a.auditPage.Set(res.Page)
	a.setNotice(fmt.Sprintf("已加载审计日志 %d 条（共 %d 条）", len(res.Items), res.Total), false)
}

func (a *app) searchAuditLogs() { a.loadAuditLogs(1) }

func (a *app) resetAuditFilters() {
	a.auditAction.Set("")
	a.auditEntity.Set("")
	a.auditUser.Set("")
	a.auditFrom.Set("")
	a.auditTo.Set("")
	a.auditKeyword.Set("")
	a.loadAuditLogs(1)
}

func (a *app) prevAuditPage() {
	if p := a.auditPage.Peek(); p > 1 {
		a.loadAuditLogs(p - 1)
	}
}

func (a *app) nextAuditPage() {
	if p := a.auditPage.Peek(); p < a.auditPages.Peek() {
		a.loadAuditLogs(p + 1)
	}
}

// exportAuditLogs 按当前筛选条件导出 CSV 到工作目录 exports/ 下。
func (a *app) exportAuditLogs() {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	name, data, err := a.client.AuditExport(
		a.auditAction.Peek(), a.auditEntity.Peek(), a.auditUser.Peek(),
		a.auditFrom.Peek(), a.auditTo.Peek(), strings.TrimSpace(a.auditKeyword.Peek()),
	)
	if err != nil {
		a.setNotice("导出审计日志失败："+err.Error(), true)
		return
	}
	path, err := saveExportFile(name, data)
	if err != nil {
		a.setNotice("写入导出文件失败："+err.Error(), true)
		return
	}
	a.auditExportPath.Set(path)
	a.setNotice("审计日志已导出："+path, false)
}
