package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

var (
	textMuted  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	textSmall  = s.Of(s.FontSize(12))
	textTitle  = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	textH2     = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	textKPI    = s.Of(s.FontSize(28), s.FontWeight(s.Bold))
	cardBase   = s.Of(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Padding(14), s.Gap(10))
	pageColumn = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18), s.Gap(14))
	fieldCol   = s.Of(s.Gap(4), s.MinWidth(0))
)

func card(extra ...s.Attr) ui.Element {
	return ui.Column().Style(append([]s.Attr{cardBase}, extra...)...)
}

func field(label string, control func(), extra ...s.Attr) {
	ui.Column().Style(append([]s.Attr{fieldCol}, extra...)...).Children(func() {
		ui.Text(label).Style(textMuted)
		control()
	})
}

func pctText(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }
func kgText(v float64) string  { return strconv.FormatFloat(v, 'f', 1, 64) }
func planStatusText(sv string) string {
	switch sv {
	case "shortage":
		return "断档"
	case "risk":
		return "偏紧"
	default:
		return "充足"
	}
}
func taskStatusText(t dto.TaskDTO) string {
	switch t.Status {
	case "done":
		return "已完成"
	case "in_progress":
		return "进行中"
	default:
		return "待办"
	}
}

// root 是窗口唯一视图：未登录显示登录页，已登录显示主壳。
func (a *app) root() {
	ui.Watch(func() string {
		if a.token.Get() == "" {
			return ""
		}
		return a.page.Get() + "|" + a.week.Get()
	}, func(key, prev string) {
		if key == "" {
			return
		}
		a.reloadAsync()
	})
	ui.Show(func() bool { return a.token.Get() != "" }, a.shell, a.loginView)
}

func (a *app) loginView() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Background))).Children(func() {
		ui.Column().Style(s.Of(s.Width(440), s.Padding(28), s.Gap(14), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(14))).Children(func() {
			ui.Text("萨尔瓦多农场管理平台").Style(textTitle)
			ui.Text("面向在萨中国人的农场生产与经营管理平台 · P0 原型 Gate").Style(textMuted)
			ui.Divider()
			field("用户名", func() {
				ui.TextInput(a.loginUser).Placeholder("boss / supervisor / worker / inspector").Label("用户名").Style(s.Width(s.Fill))
			})
			field("密码", func() {
				ui.TextInput(a.loginPass).Password(true).Placeholder("初始密码 mancha123").
					OnSubmit(a.doLogin).Label("密码").Style(s.Width(s.Fill))
			})
			ui.Show(func() bool { return a.loginError.Get() != "" }, func() {
				ui.Text(func() string { return a.loginError.Get() }).Style(s.TextColor(s.Palette.Danger), s.FontSize(13))
			})
			ui.PrimaryButton("登录").Disabled(func() bool { return a.busy.Get() }).OnClick(a.doLogin).Style(s.Width(s.Fill))
			ui.Text("演示账号：boss 场长 / supervisor 生产主管 / worker 分区责任人 / inspector 检查员 / employee 普通员工").Style(textMuted)
			ui.Text("后端地址：" + a.baseURL).Style(textMuted)
		})
	})
}

func (a *app) shell() {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Align(s.Start))).Children(func() {
		ui.Sidebar(a.page, func() {
			ui.SidebarSection("管理闭环", nil, func() {
				ui.SidebarItem("demands", nil, "需求与汇总")
				ui.SidebarItem("plots", nil, "地块与品种")
				ui.SidebarItem("plans", nil, "周滚动计划")
				ui.SidebarItem("tasks", nil, "任务与执行")
				ui.SidebarItem("inspect", nil, "检查整改")
				ui.SidebarItem("dashboard", nil, "绩效看板")
			})
			ui.SidebarSection("P1 扩展", nil, func() {
				ui.SidebarItem("inventory", nil, "库存与采购")
				ui.SidebarItem("sales", nil, "销售与配送")
				ui.SidebarItem("processing", nil, "加工管理")
				ui.SidebarItem("training", nil, "知识与培训")
				ui.SidebarItem("people", nil, "人员与纪律")
				ui.SidebarItem("trial", nil, "试种评估")
			})
			ui.SidebarSection("P2 决策支持", nil, func() {
				ui.SidebarItem("report", nil, "报表驾驶舱")
				ui.SidebarItem("dining", nil, "餐饮休闲")
			})
			ui.SidebarSection("运营增强", nil, func() {
				ui.SidebarItem("users", nil, "账号管理")
				ui.SidebarItem("audit", nil, "审计日志")
			})
		}).Label("功能导航").Style(s.Of(s.Width(200), s.Height(s.Fill), s.Shrink(0),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)))

		ui.Column().Style(s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0))).Children(func() {
			a.topbar()
			a.noticeBar()
			ui.Box().Style(s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Children(func() {
				ui.DynamicOn(a.page.Get, func(p string) {
					switch p {
					case "demands":
						a.demandsPage()
					case "plans":
						a.plansPage()
					case "tasks":
						a.tasksPage()
					case "inspect":
						a.inspectPage()
					case "dashboard":
						a.dashboardPage()
					case "inventory":
						a.inventoryPage()
					case "sales":
						a.salesPage()
					case "processing":
						a.processingPage()
					case "training":
						a.trainingPage()
					case "people":
						a.peoplePage()
					case "trial":
						a.trialPage()
					case "report":
						a.reportPage()
					case "dining":
						a.diningPage()
					case "users":
						a.usersPage()
					case "audit":
						a.auditLogsPage()
					default:
						a.plotsPage()
					}
				})
			})
		})
	})
}

func (a *app) topbar() {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(12), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.Shrink(0))).Children(func() {
		ui.Text("萨尔瓦多农场管理平台").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Spacer()
		ui.Text("业务周").Style(textMuted)
		ui.Select(a.week, func() []string { return a.weeks.Get() }).Label("业务周").Style(s.Width(130))
		ui.Show(a.sseConnected, func() {
			ui.Text("● 实时预警已连接").Style(s.FontSize(12), s.TextColor(s.Palette.Success))
		}, func() {
			ui.Text("○ 实时预警未连接").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(func() string { return a.userName.Get() + "（" + roleName(a.userRole.Get()) + "）" }).Style(textSmall)
		ui.Button("退出登录").OnClick(a.logout)
	})
}

func (a *app) noticeBar() {
	ui.Show(func() bool { return a.notice.Get() != "" || a.lastEvent.Get() != "" }, func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(12), s.Shrink(0),
			s.Background(s.Palette.SurfaceHover), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).Children(func() {
			ui.Show(func() bool { return a.notice.Get() != "" }, func() {
				ui.Text(func() string { return a.notice.Get() }).Style(s.FontSize(13), s.Dynamic(func() s.Attr {
					if a.noticeIsErr.Get() {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Success)
				}))
			})
			ui.Spacer()
			ui.Show(func() bool { return a.lastEvent.Get() != "" }, func() {
				ui.Textf("实时事件：%s", a.lastEvent).Style(textMuted)
			})
			ui.Show(func() bool { return a.notice.Get() != "" }, func() {
				ui.Button("关闭提示").OnClick(func() { a.notice.Set("") })
			})
		})
	})
}

// ---------- 地块与品种 ----------

func (a *app) plotsPage() {
	ui.Column().Style(pageColumn).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("地块与品种").Style(textTitle)
			ui.Text("M0 平台基础 · 主数据").Style(textMuted)
		})

		card(s.Grow(1), s.MinHeight(150)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("地块（%d）", len(a.plots.Get())) }).Style(textH2)
			ui.Table(a.plots, func(p dto.Plot) int64 { return p.ID }, []ui.TableColumn{
				{Title: "名称", MinWidth: 140},
				{Title: "分区", Width: 90},
				{Title: "面积（亩）", Width: 100, Align: s.End},
				{Title: "责任人", Width: 120},
			}, func(p dto.Plot, col int) {
				switch col {
				case 0:
					ui.Text(p.Name)
				case 1:
					ui.Text(p.Zone)
				case 2:
					ui.Text(kgText(p.AreaMu))
				case 3:
					ui.Text(p.OwnerName)
				}
			}).Label("地块列表").Style(s.Grow(1), s.MinHeight(0))
		})

		card(s.Grow(1), s.MinHeight(170)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("品种（%d）", len(a.varieties.Get())) }).Style(textH2)
			ui.Table(a.varieties, func(v dto.Variety) int64 { return v.ID }, []ui.TableColumn{
				{Title: "品种", MinWidth: 130},
				{Title: "类别", Width: 90},
				{Title: "梯队", Width: 120},
				{Title: "安全库存（kg）", Width: 130, Align: s.End},
				{Title: "单位", Width: 70},
			}, func(v dto.Variety, col int) {
				switch col {
				case 0:
					ui.Text(v.Name)
				case 1:
					ui.Text(v.Category)
				case 2:
					if v.Tier == "" {
						ui.Text("—").Style(textMuted)
					} else {
						ui.Text(v.Tier)
					}
				case 3:
					ui.Text(kgText(v.SafetyStockKg))
				case 4:
					ui.Text(v.Unit)
				}
			}).Label("品种列表").Style(s.Grow(1), s.MinHeight(0))
		})
	})
}

func (a *app) userOptionName(v string) string {
	for _, u := range a.users.Peek() {
		if strconv.FormatInt(u.ID, 10) == v {
			return u.DisplayName + "（" + roleName(u.Role) + "）"
		}
	}
	return "用户 #" + v
}

func countOverdue(tasks []dto.TaskDTO) int {
	n := 0
	for _, t := range tasks {
		if t.Overdue && t.Status != "done" {
			n++
		}
	}
	return n
}

// ---------- 绩效看板 ----------

func (a *app) dashboardPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("绩效看板").Style(textTitle)
				ui.Text(func() string { return a.week.Get() + " · 只读业务数据实时汇总" }).Style(textMuted)
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				kpiCard("叶菜周供应达成率", func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "—"
					}
					return pctText(d.LeafSupplyRate)
				}, func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "第一梯队有需求品种，供应达标 / 总项数"
					}
					return fmt.Sprintf("第一梯队 %d 项，达标 %d 项（无需求不计入）", d.LeafItems, d.LeafMet)
				}, func() s.Attr { return s.TextColor(a.dashColor(a.leafRate())) })

				kpiCard("断档次数", func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "—"
					}
					return strconv.Itoa(d.ShortageCount)
				}, func() string { return "周内出现供应缺口的品种数（含未排产）" }, func() s.Attr {
					if a.dashboard.Peek() != nil && a.dashboard.Peek().ShortageCount > 0 {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Text)
				})

				kpiCard("任务按时完成率", func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "—"
					}
					return pctText(d.TaskOnTimeRate)
				}, func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "按时完成 / 已完成"
					}
					return fmt.Sprintf("已完成 %d 项，共 %d 项", d.TasksDone, d.TasksTotal)
				}, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("逾期未完成任务", func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "—"
					}
					return strconv.Itoa(d.TasksOverdue)
				}, func() string { return "截止日已过且未完成" }, func() s.Attr {
					if a.dashboard.Peek() != nil && a.dashboard.Peek().TasksOverdue > 0 {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Text)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				kpiCard("执行记录完成率", func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "—"
					}
					return pctText(d.ExecRecordRate)
				}, func() string { return "已完成任务中带执行记录的比例" }, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("整改按期销项率", func() string {
					d := a.dashboard.Get()
					if d == nil || d.RectClosed == 0 {
						return "—"
					}
					return pctText(d.RectOnTimeRate)
				}, func() string {
					d := a.dashboard.Get()
					if d == nil {
						return "已销项且复查日期 ≤ 期限 / 已销项"
					}
					return fmt.Sprintf("已销项 %d 项，未销项 %d 项，逾期 %d 项", d.RectClosed, d.RectOpen, d.RectOverdue)
				}, func() s.Attr {
					if d := a.dashboard.Peek(); d != nil && d.RectOverdue > 0 {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Text)
				})

				kpiCard("损耗率", func() string {
					d := a.dashboard.Get()
					if d == nil || d.LossRate == nil {
						return "—"
					}
					return pctText(*d.LossRate)
				}, func() string { return "农产品损耗 / 采收入库（M6 库存流水）" }, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("质量合格率", func() string {
					d := a.dashboard.Get()
					if d == nil || d.QualityPassRate == nil {
						return "—"
					}
					return pctText(*d.QualityPassRate)
				}, func() string { return "质检合格批次 / 已质检加工批次（M8）" }, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("试种成功率", func() string {
					d := a.dashboard.Get()
					if d == nil || d.TrialSuccessRate == nil {
						return "—"
					}
					return pctText(*d.TrialSuccessRate)
				}, func() string { return "结论成功 / 已结论试种批次（M11）" }, func() s.Attr { return s.TextColor(s.Palette.Text) })
			})

			// M5 绩效明细：按人/地块/品种下钻，只读业务数据。
			card(s.Grow(1), s.MinHeight(140)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("绩效明细 · 按责任人").Style(textH2)
					ui.Text("任务/执行/整改口径与看板一致").Style(textMuted)
				})
				perfTable(a.perfByUser, false)
			})
			card(s.Grow(1), s.MinHeight(140)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("绩效明细 · 按地块").Style(textH2)
					ui.Text("仅统计归属到计划行的任务").Style(textMuted)
				})
				perfTable(a.perfByPlot, false)
			})
			card(s.Grow(1), s.MinHeight(140)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("绩效明细 · 按品种").Style(textH2)
					ui.Text("含本周供需口径；无需求不计入达成率").Style(textMuted)
				})
				perfTable(a.perfByVariety, true)
			})

			card(s.Grow(1), s.MinHeight(140)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("预警与待办").Style(textH2)
					ui.Textf("更新于 %s", a.updatedAt).Style(textMuted)
				})
				ui.Dynamic(func() {
					d := a.dashboard.Get()
					if d == nil {
						ui.Text("正在加载看板数据…").Style(textMuted)
						return
					}
					if len(d.Warnings) == 0 {
						ui.Text("暂无预警").Style(textMuted)
						return
					}
					for _, w := range d.Warnings {
						text := w
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							col := s.Palette.Warning
							if strings.HasPrefix(text, "断档") || strings.HasPrefix(text, "逾期") {
								col = s.Palette.Danger
							}
							ui.Text("●").Style(s.FontSize(10), s.TextColor(col))
							ui.Text(text).Style(s.FontSize(13))
						})
					}
				})
				ui.Text("口径说明：绩效不手工填数。供应达成率 = 可供应量（计划可采收 + 安全库存）≥ 周需求的第一梯队有需求品种数 / 同口径品种总数（无需求品种不计入分母）；断档按品种计数；已发布周读发布快照，草稿周读 M1 实时汇总；计划可采收按实际采收优先——已回写实际采收量的计划行取实际值合计，未回写的取预计可采收量；任务指标统计当前全部任务（含跨周任务），执行记录完成率 = 已完成任务中带执行记录的比例，按时完成率 = 完成日期不晚于截止日期的已完成任务占比；整改指标统计全部未删除整改单，按期销项率 = 已销项且复查日期不晚于整改期限的整改单 / 已销项整改单（待整改、待复查不计入分母），逾期未销项 = 未销项且期限已过。按责任人/地块/品种明细中，地块与品种维度仅统计归属到计划行的任务；品种维度附带本周供需口径，损耗率/质量合格率/试种成功率依赖 M6/M8/M11（P1 接入）。").Style(textMuted)
			})
		})
	})
}

// perfTable 渲染一份 M5 绩效明细表；withSupply=true 时附带品种供需列。
func perfTable(sig *ui.Signal[[]dto.PerformanceDetail], withSupply bool) {
	cols := []ui.TableColumn{
		{Title: "名称", MinWidth: 96},
		{Title: "任务", Width: 52, Align: s.End},
		{Title: "完成", Width: 52, Align: s.End},
		{Title: "逾期", Width: 52, Align: s.End},
		{Title: "按时率", Width: 60, Align: s.End},
		{Title: "有记录率", Width: 72, Align: s.End},
		{Title: "执行kg", Width: 68, Align: s.End},
		{Title: "整改", Width: 52, Align: s.End},
		{Title: "销项", Width: 52, Align: s.End},
		{Title: "按期销项", Width: 72, Align: s.End},
	}
	if withSupply {
		cols = append(cols,
			ui.TableColumn{Title: "需求kg", Width: 66, Align: s.End},
			ui.TableColumn{Title: "可供应kg", Width: 76, Align: s.End},
			ui.TableColumn{Title: "缺口kg", Width: 66, Align: s.End},
			ui.TableColumn{Title: "状态", Width: 52},
		)
	}
	ui.Table(sig, func(r dto.PerformanceDetail) int64 { return r.DimID }, cols, func(r dto.PerformanceDetail, col int) {
		switch col {
		case 0:
			ui.Text(r.DimName)
		case 1:
			ui.Text(strconv.Itoa(r.TasksTotal))
		case 2:
			ui.Text(strconv.Itoa(r.TasksDone))
		case 3:
			if r.TasksOverdue > 0 {
				ui.Text(strconv.Itoa(r.TasksOverdue)).Style(s.TextColor(s.Palette.Danger))
			} else {
				ui.Text("0").Style(textMuted)
			}
		case 4:
			ui.Text(pctText(r.TaskOnTimeRate))
		case 5:
			ui.Text(pctText(r.ExecRecordRate))
		case 6:
			ui.Text(kgText(r.ExecKg))
		case 7:
			ui.Text(strconv.Itoa(r.RectTotal))
		case 8:
			ui.Text(strconv.Itoa(r.RectClosed))
		case 9:
			if r.RectClosed == 0 {
				ui.Text("—").Style(textMuted)
			} else {
				ui.Text(pctText(r.RectOnTimeRate))
			}
		case 10, 11, 12:
			v := 0.0
			if col == 10 && r.DemandKg != nil {
				v = *r.DemandKg
			} else if col == 11 && r.SupplyKg != nil {
				v = *r.SupplyKg
			} else if col == 12 && r.ShortageKg != nil {
				v = *r.ShortageKg
			}
			if col == 12 && v <= 0 {
				ui.Text("0").Style(textMuted)
			} else {
				ui.Text(kgText(v))
			}
		case 13:
			col := s.Palette.Success
			if r.SupplyStatus == "shortage" {
				col = s.Palette.Danger
			} else if r.SupplyStatus == "risk" {
				col = s.Palette.Warning
			}
			ui.Text(planStatusText(r.SupplyStatus)).Style(s.TextColor(col))
		}
	}).Style(s.Height(196))
}

func (a *app) leafRate() float64 {
	if d := a.dashboard.Peek(); d != nil {
		return d.LeafSupplyRate
	}
	return 0
}

func (a *app) dashColor(rate float64) s.Color {
	if rate >= 0.99 {
		return s.Palette.Success
	}
	if rate >= 0.75 {
		return s.Palette.Warning
	}
	return s.Palette.Danger
}

func kpiCard(label string, value func() string, hint func() string, valueStyle func() s.Attr) {
	ui.Column().Style(s.Of(cardBase, s.Grow(1), s.MinWidth(0))).Children(func() {
		ui.Text(label).Style(textMuted)
		ui.Text(value).Style(textKPI, s.Dynamic(valueStyle))
		ui.Text(hint).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}
