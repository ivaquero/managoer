package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mancha/internal/platform"
	"mancha/pkg/dto"
)

func planWeekStatusText(st string) string {
	switch st {
	case "published":
		return "已发布"
	case "closed":
		return "已关闭"
	default:
		return "草稿"
	}
}

func hasPlanFlag(flags []string, flag string) bool {
	for _, f := range flags {
		if f == flag {
			return true
		}
	}
	return false
}

func countSupplyStatus(rows []dto.SupplyRow, status string) int {
	n := 0
	for _, r := range rows {
		if r.Status == status {
			n++
		}
	}
	return n
}

func supplyFlagSummary(r dto.SupplyRow) string {
	parts := make([]string, 0, 3)
	if hasPlanFlag(r.Flags, "unplanned") {
		parts = append(parts, "未排产")
	}
	if hasPlanFlag(r.Flags, "no_demand") {
		parts = append(parts, "无需求")
	}
	if hasPlanFlag(r.Flags, "drift") {
		parts = append(parts, fmt.Sprintf("需求变化 %+.1f", r.LiveDemandKg-r.DemandKg))
	}
	return strings.Join(parts, " / ")
}

// plansPage 是 M2 周滚动计划页面：状态与需求引用说明 + 品种供需对比 + 计划行明细 + 草稿态编辑表单 + 发布确认。
func (a *app) plansPage() {
	ui.Column().Style(pageColumn).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("周滚动计划").Style(textTitle)
			ui.Text(func() string {
				wp := a.planData.Get()
				if wp == nil {
					return a.week.Get()
				}
				return fmt.Sprintf("%s · %s · 断档 %d · 偏紧 %d", wp.Week, planWeekStatusText(wp.Status),
					countSupplyStatus(wp.Supply, "shortage"), countSupplyStatus(wp.Supply, "risk"))
			}).Style(textMuted)
			ui.Spacer()
			ui.Show(func() bool { return a.can("plan:manage") }, func() {
				ui.Show(func() bool { wp := a.planData.Get(); return wp != nil && wp.Status == "draft" }, func() {
					ui.PrimaryButton("发布计划").Disabled(func() bool { return a.busy.Get() }).OnClick(a.askPublish)
				})
				ui.Show(func() bool { wp := a.planData.Get(); return wp != nil && wp.Status == "published" }, func() {
					ui.Show(func() bool { wp := a.planData.Get(); return wp != nil && wp.DemandRef.HasDrift }, func() {
						ui.PrimaryButton("刷新需求快照").Disabled(func() bool { return a.busy.Get() }).OnClick(a.refreshPlanDemand)
					})
					ui.Button("周复盘").Disabled(func() bool { return a.busy.Get() }).OnClick(a.askReview)
					ui.Button("撤回发布").Disabled(func() bool { return a.busy.Get() }).OnClick(a.unpublishPlan)
				})
			})
		})

		// 需求引用与漂移说明
		card().Children(func() {
			ui.Show(func() bool { return a.planData.Get() == nil }, func() {
				ui.Text("正在加载周计划…").Style(textMuted)
			})
			ui.Show(func() bool { wp := a.planData.Get(); return wp != nil && wp.Status == "draft" }, func() {
				ui.Text("草稿态 · 需求实时引用 M1 汇总（切换页面/周或 M1 变更事件后自动刷新）；发布时冻结快照").Style(textMuted)
			})
			ui.Show(func() bool { wp := a.planData.Get(); return wp != nil && wp.Status != "draft" }, func() {
				ui.Text(func() string {
					wp := a.planData.Get()
					if wp == nil {
						return ""
					}
					cap := "—"
					if wp.DemandRef.CapturedAt != nil {
						cap = wp.DemandRef.CapturedAt.Local().Format("01-02 15:04")
					}
					return fmt.Sprintf("已发布 · 需求冻结于 %s（发布快照）· 计划行只读，如需调整请先撤回发布", cap)
				}).Style(textMuted)
				ui.Show(func() bool { wp := a.planData.Get(); return wp != nil && wp.DemandRef.HasDrift }, func() {
					ui.Text(func() string {
						wp := a.planData.Get()
						if wp == nil {
							return ""
						}
						parts := make([]string, 0, len(wp.DemandRef.Drift))
						for _, d := range wp.DemandRef.Drift {
							if d.DeltaKg != 0 {
								parts = append(parts, fmt.Sprintf("%s %+.1f kg", d.VarietyName, d.DeltaKg))
							} else {
								parts = append(parts, fmt.Sprintf("%s 安全库存 %+.1f kg", d.VarietyName, d.SafetyStockDeltaKg))
							}
						}
						return "M1 需求已变化：" + strings.Join(parts, "、") + "（仅提示，不自动改写快照）"
					}).Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
				}, func() {
					ui.Text("M1 需求与发布快照一致，未检测到漂移。").Style(s.FontSize(12), s.TextColor(s.Palette.Success))
				})
			})
		})

		// 发布确认（草稿态点击“发布计划”后出现）
		ui.Show(a.confirmPublish, func() {
			card(s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Text("发布确认").Style(textH2)
				ui.Text(func() string {
					wp := a.planData.Get()
					if wp == nil {
						return ""
					}
					short := make([]string, 0)
					for _, r := range wp.Supply {
						if r.Status == "shortage" {
							short = append(short, r.VarietyName)
						}
					}
					return fmt.Sprintf("发布将把 %d 个品种的 M1 需求冻结为快照（需求引用由「实时」切换为「快照」）；预计生成 %d 条采收任务（已生成任务按 source_key 幂等跳过）；当前断档品种 %d 个（%s）。",
						len(wp.Supply), a.estimateHarvestTasks(), len(short), strings.Join(short, "、"))
				}).Style(textSmall)
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton("确认发布").Disabled(func() bool { return a.busy.Get() }).OnClick(a.confirmDoPublish)
					ui.Button("取消").OnClick(func() { a.confirmPublish.Set(false) })
				})
			})
		})

		// 周复盘面板（已发布/已关闭态可查看，已发布态可提交）
		ui.Show(a.showReview, func() {
			card(s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Text("周复盘 · 汇总与采收确认").Style(textH2)
				ui.Show(func() bool { return a.reviewDraft.Get() == nil }, func() {
					ui.Text("正在加载复盘汇总…").Style(textMuted)
				})
				ui.Show(func() bool { return a.reviewDraft.Get() != nil }, func() {
					ui.Text(func() string {
						rd := a.reviewDraft.Get()
						if rd == nil {
							return ""
						}
						return fmt.Sprintf("%s · %s · 任务 %d/%d 完成（逾期 %d）· 整改 %d 项（逾期 %d）· 断档 %d · 偏紧 %d",
							rd.Week, planWeekStatusText(rd.WeekStatus), rd.TasksDone, rd.TasksTotal, rd.TasksOverdue,
							rd.RectTotal, rd.RectOverdue, countSupplyStatus(rd.Supply, "shortage"), countSupplyStatus(rd.Supply, "risk"))
					}).Style(textSmall)
					ui.Show(func() bool {
						rd := a.reviewDraft.Get()
						return rd != nil && len(rd.Warnings) > 0
					}, func() {
						ui.Text(func() string {
							rd := a.reviewDraft.Get()
							if rd == nil {
								return ""
							}
							return "预警：" + strings.Join(rd.Warnings, "；")
						}).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
					})
					ui.Text("实际采收确认（kg）：留空表示回退预计可采收量，确认值将回写 M2 供应计算").Style(textMuted)
					ui.Dynamic(func() {
						rd := a.reviewDraft.Get()
						if rd == nil {
							return
						}
						ui.Column().Style(s.Gap(4)).Children(func() {
							for _, h := range rd.Harvests {
								pid := h.PlanID
								label := fmt.Sprintf("%s %s（预计 %.1f）", h.PlotName, h.VarietyName, h.ExpectedKg)
								inp, ok := a.rfKgInputs[pid]
								if !ok {
									inp = ui.NewSignal(fmt.Sprintf("%.1f", h.SuggestedKg))
									a.rfKgInputs[pid] = inp
								}
								ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.Text(label).Style(s.Width(220), s.FontSize(12))
									ui.TextInput(inp).Placeholder("kg").Style(s.Width(100))
								})
							}
						})
					})
					ui.TextInput(a.rfDecisions).Placeholder("复盘结论与下周改进项（可选，如：断档品种下周补种）").Label("复盘结论").Style(s.Width(s.Fill))
					ui.Show(func() bool {
						rd := a.reviewDraft.Get()
						return rd != nil && rd.Reviewed
					}, func() {
						ui.Text(func() string {
							rd := a.reviewDraft.Get()
							if rd == nil || rd.ReviewedAt == nil {
								return "该周已复盘关闭"
							}
							return fmt.Sprintf("该周已于 %s 复盘关闭，计划行已锁定", rd.ReviewedAt.Local().Format("01-02 15:04"))
						}).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Show(func() bool {
							rd := a.reviewDraft.Get()
							return rd != nil && rd.WeekStatus == "published" && a.can("plan:manage")
						}, func() {
							ui.PrimaryButton("提交复盘并关闭周").Disabled(func() bool { return a.busy.Get() }).OnClick(a.confirmSubmitReview)
						})
						ui.Show(func() bool {
							rd := a.reviewDraft.Get()
							return rd != nil && rd.WeekStatus == "closed" && a.can("plan:manage")
						}, func() {
							ui.Button("撤回复盘").Disabled(func() bool { return a.busy.Get() }).OnClick(a.reopenReview)
						})
						ui.Button("收起").OnClick(func() { a.showReview.Set(false) })
					})
				})
			})
		})

		// 品种供需对比
		card(s.Grow(1), s.MinHeight(190)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("品种供需对比（周 × 品种）").Style(textH2)
				ui.Text(func() string {
					wp := a.planData.Get()
					if wp == nil {
						return ""
					}
					if wp.DemandRef.Mode == "live" {
						return "需求来源：M1 实时汇总 · 可供应量 = 计划可采收 + 安全库存"
					}
					return "需求来源：发布快照 · 可供应量 = 计划可采收 + 安全库存"
				}).Style(textMuted)
			})
			ui.Table(a.planSupply, func(r dto.SupplyRow) int64 { return r.VarietyID }, []ui.TableColumn{
				{Title: "品种", Width: 70},
				{Title: "类别", Width: 52},
				{Title: "梯队", Width: 78},
				{Title: "周需求kg", Width: 78, Align: s.End},
				{Title: "销售", Width: 56, Align: s.End},
				{Title: "加工", Width: 56, Align: s.End},
				{Title: "餐饮", Width: 56, Align: s.End},
				{Title: "其他", Width: 56, Align: s.End},
				{Title: "安全库存", Width: 82, Align: s.End},
				{Title: "计划可采收", Width: 90, Align: s.End},
				{Title: "可供应量", Width: 80, Align: s.End},
				{Title: "缺口kg", Width: 66, Align: s.End},
				{Title: "状态", Width: 52},
				{Title: "标记", MinWidth: 100},
			}, func(r dto.SupplyRow, col int) {
				switch col {
				case 0:
					ui.Text(r.VarietyName)
				case 1:
					ui.Text(r.Category)
				case 2:
					if r.Tier == "" {
						ui.Text("—").Style(textMuted)
					} else {
						ui.Text(r.Tier)
					}
				case 3:
					if r.DemandKg == 0 && r.LiveDemandKg == 0 {
						ui.Text("—").Style(textMuted)
					} else {
						ui.Text(kgText(r.DemandKg)).Style(s.FontWeight(s.Bold))
					}
				case 4:
					ui.Text(dashZero(r.SalesKg))
				case 5:
					ui.Text(dashZero(r.ProcessingKg))
				case 6:
					ui.Text(dashZero(r.DiningKg))
				case 7:
					ui.Text(dashZero(r.OtherKg))
				case 8:
					ui.Text(kgText(r.SafetyStockKg))
				case 9:
					if r.PlannedHarvestKg == 0 {
						ui.Text("0").Style(textMuted)
					} else {
						ui.Text(kgText(r.PlannedHarvestKg))
					}
				case 10:
					ui.Text(kgText(r.SupplyKg))
				case 11:
					if r.ShortageKg > 0 {
						ui.Text(kgText(r.ShortageKg)).Style(s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
					} else {
						ui.Text("0").Style(textMuted)
					}
				case 12:
					col := s.Palette.Success
					if r.Status == "shortage" {
						col = s.Palette.Danger
					} else if r.Status == "risk" {
						col = s.Palette.Warning
					}
					ui.Text(planStatusText(r.Status)).Style(s.TextColor(col), s.FontWeight(s.Bold))
				case 13:
					txt := supplyFlagSummary(r)
					if txt == "" {
						ui.Text("—").Style(textMuted)
					} else {
						col := s.Palette.TextMuted
						if hasPlanFlag(r.Flags, "unplanned") {
							col = s.Palette.Danger
						} else if hasPlanFlag(r.Flags, "drift") {
							col = s.Palette.Warning
						}
						ui.Text(txt).Style(s.TextColor(col), s.FontWeight(s.Bold))
					}
				}
			}).Label("品种供需对比表").Style(s.Grow(1), s.MinHeight(0))
			ui.Text("判定口径：可供应量 = 计划可采收 + 安全库存；可供应量 < 周需求 为断档，< 周需求 + 安全库存 为偏紧；有需求但未排产按断档计且缺口 = 周需求；无需求品种标「无需求」不计入达成率。").Style(textMuted)
		})

		// 计划行明细
		card(s.Grow(1), s.MinHeight(160)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("计划行明细").Style(textH2)
				ui.Text(func() string {
					return fmt.Sprintf("共 %d 行 · 可采收合计 %s kg", len(a.plans.Get()), kgText(a.totalPlannedHarvest()))
				}).Style(textMuted)
				ui.Spacer()
				ui.Text(func() string {
					if !a.can("plan:manage") {
						return "只读：需要生产主管或场长权限编辑计划行"
					}
					if a.isDraft() {
						return "草稿态可增/改/删计划行"
					}
					return "已发布，如需调整请先撤回发布"
				}).Style(textMuted)
			})
			ui.Table(a.plans, func(r dto.PlanRow) int64 { return r.ID }, []ui.TableColumn{
				{Title: "品种", Width: 85},
				{Title: "地块", Width: 130},
				{Title: "面积（亩）", Width: 92, Align: s.End},
				{Title: "采收窗口", Width: 118},
				{Title: "责任人", Width: 86},
				{Title: "预计可采收kg", Width: 118, Align: s.End},
				{Title: "去向", MinWidth: 100},
				{Title: "操作", Width: 115},
			}, func(r dto.PlanRow, col int) {
				switch col {
				case 0:
					ui.Text(r.VarietyName)
				case 1:
					ui.Text(r.PlotName)
				case 2:
					ui.Text(kgText(r.AreaMu))
				case 3:
					ui.Text(r.HarvestWindow)
				case 4:
					ui.Text(r.OwnerName)
				case 5:
					ui.Text(kgText(r.ExpectedHarvestKg))
				case 6:
					ui.Text(r.Destination)
				case 7:
					if a.can("plan:manage") && a.isDraft() {
						row := r
						ui.Row().Style(s.Gap(6)).Children(func() {
							ui.Button("编辑").OnClick(func() { a.editPlanRow(row) })
							ui.Button("删除").OnClick(func() { a.deletePlanRow(row.ID) })
						})
					} else {
						ui.Text("—").Style(textMuted)
					}
				}
			}).Label("计划行明细表").Style(s.Grow(1), s.MinHeight(0))
			ui.Show(func() bool { return len(a.plans.Get()) == 0 }, func() {
				ui.Text("该周暂无计划行。").Style(textMuted)
			})
		})

		// 新增/编辑计划行表单（草稿态 + plan:manage）
		ui.Show(func() bool { return a.can("plan:manage") && a.isDraft() }, func() {
			card().Children(func() {
				ui.Text(func() string {
					if id := a.pfEditing.Get(); id != "" {
						return "编辑计划行 #" + id
					}
					return "新增计划行"
				}).Style(textH2)
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					field("地块 *", func() {
						ui.SelectNamed(a.pfPlot, func() []string { return plotIDs(a.plots.Get()) }, a.plotOptionName).
							Label("地块").Style(s.Width(160))
					})
					field("品种 *", func() {
						ui.SelectNamed(a.pfVariety, func() []string { return a.varietyIDs() }, a.varietyOptionName).
							Label("计划品种").Style(s.Width(190))
					})
					field("面积（亩）*", func() {
						ui.TextInput(a.pfArea).Placeholder("如 1.0").Label("面积").Style(s.Width(95))
					})
					field("预计可采收（kg）*", func() {
						ui.TextInput(a.pfExpected).Placeholder("如 45").Label("预计可采收").Style(s.Width(120))
					})
					field("去向", func() {
						ui.TextInput(a.pfDest).Placeholder("如 销售/配送").Label("去向").Style(s.Grow(1))
					})
				})
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					field("播种日期 *", func() {
						ui.TextInput(a.pfSow).Placeholder("YYYY-MM-DD").Label("播种日期").Style(s.Width(115))
					})
					field("定植日期 *", func() {
						ui.TextInput(a.pfTransplant).Placeholder("YYYY-MM-DD").Label("定植日期").Style(s.Width(115))
					})
					field("采收开始 *", func() {
						ui.TextInput(a.pfHS).Placeholder("YYYY-MM-DD").Label("采收开始").Style(s.Width(115))
					})
					field("采收结束 *", func() {
						ui.TextInput(a.pfHE).Placeholder("YYYY-MM-DD").Label("采收结束").Style(s.Width(115))
					})
					field("责任人 *", func() {
						ui.SelectNamed(a.pfOwner, func() []string { return a.userIDs() }, a.userOptionName).
							Label("责任人").Style(s.Width(150))
					})
					ui.PrimaryButton("保存计划行").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitPlanRow)
					ui.Show(func() bool { return a.pfEditing.Get() != "" }, func() {
						ui.Button("取消编辑").OnClick(func() { a.resetPlanForm() })
					})
				})
				ui.Text(func() string { return a.planFormHint() }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			card().Children(func() {
				ui.Text("计划行调整").Style(textH2)
				ui.Show(func() bool { return !a.can("plan:manage") }, func() {
					ui.Text("当前角色仅可查看周计划与供需对比；编辑计划行、发布/撤回/刷新需求快照需生产主管或场长权限。").Style(textMuted)
				})
				ui.Show(func() bool { return a.can("plan:manage") && !a.isDraft() }, func() {
					ui.Text("该周计划已发布，计划行只读；如需调整请先撤回发布（已生成的采收任务会保留）。").Style(textMuted)
				})
			})
		})
	})
}

func plotIDs(ps []dto.Plot) []string {
	ids := make([]string, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, strconv.FormatInt(p.ID, 10))
	}
	return ids
}

func (a *app) plotOptionName(v string) string {
	for _, p := range a.plots.Peek() {
		if strconv.FormatInt(p.ID, 10) == v {
			return p.Name + "（" + p.Zone + "）"
		}
	}
	return "地块 #" + v
}

func (a *app) userIDs() []string {
	us := a.users.Get()
	ids := make([]string, 0, len(us))
	for _, u := range us {
		ids = append(ids, strconv.FormatInt(u.ID, 10))
	}
	return ids
}

func (a *app) isDraft() bool {
	wp := a.planData.Peek()
	return wp != nil && wp.Status == "draft"
}

func (a *app) totalPlannedHarvest() float64 {
	total := 0.0
	for _, r := range a.plans.Get() {
		total += r.ExpectedHarvestKg
	}
	return total
}

// estimateHarvestTasks 估算发布时将生成的采收任务数（采收窗口与业务周相交的计划行）。
func (a *app) estimateHarvestTasks() int {
	rows := a.plans.Get()
	start, end, err := platform.WeekRange(a.week.Get())
	if err != nil {
		return len(rows)
	}
	n := 0
	for _, r := range rows {
		hs, err1 := time.ParseInLocation("2006-01-02", r.HarvestStart, time.Local)
		he, err2 := time.ParseInLocation("2006-01-02", r.HarvestEnd, time.Local)
		if err1 != nil || err2 != nil {
			continue
		}
		if hs.Before(end) && !he.Before(start) {
			n++
		}
	}
	return n
}

// ensurePlanDefaults 在基础数据加载后补齐计划行表单的默认选项与默认日期。
func (a *app) ensurePlanDefaults(force bool) {
	plots := a.plots.Peek()
	vars := a.varieties.Peek()
	users := a.users.Peek()
	if len(plots) == 0 || len(vars) == 0 || len(users) == 0 {
		return
	}
	if force || a.pfPlot.Peek() == "" {
		a.pfPlot.Set(strconv.FormatInt(plots[0].ID, 10))
	}
	if force || a.pfVariety.Peek() == "" {
		a.pfVariety.Set(strconv.FormatInt(vars[0].ID, 10))
	}
	if force || a.pfOwner.Peek() == "" {
		pick := ""
		for _, u := range users {
			if u.Role == "worker" {
				pick = strconv.FormatInt(u.ID, 10)
				break
			}
		}
		if pick == "" {
			pick = strconv.FormatInt(users[0].ID, 10)
		}
		a.pfOwner.Set(pick)
	}
	if force || a.pfSow.Peek() == "" {
		mon, _, err := platform.WeekRange(a.week.Peek())
		if err != nil {
			mon = time.Now()
		}
		a.pfSow.Set(mon.AddDate(0, 0, -17).Format("2006-01-02"))
		a.pfTransplant.Set(mon.AddDate(0, 0, -10).Format("2006-01-02"))
		a.pfHS.Set(mon.AddDate(0, 0, 1).Format("2006-01-02"))
		a.pfHE.Set(mon.AddDate(0, 0, 2).Format("2006-01-02"))
	}
}

func (a *app) resetPlanForm() {
	a.pfEditing.Set("")
	a.pfArea.Set("1.0")
	a.pfExpected.Set("40")
	a.pfDest.Set("销售/配送")
	a.pfPlot.Set("")
	a.pfVariety.Set("")
	a.pfOwner.Set("")
	a.ensurePlanDefaults(true)
}

func (a *app) editPlanRow(r dto.PlanRow) {
	a.pfEditing.Set(strconv.FormatInt(r.ID, 10))
	a.pfPlot.Set(strconv.FormatInt(r.PlotID, 10))
	a.pfVariety.Set(strconv.FormatInt(r.VarietyID, 10))
	a.pfArea.Set(fmt.Sprintf("%.1f", r.AreaMu))
	a.pfSow.Set(r.SowDate)
	a.pfTransplant.Set(r.TransplantDate)
	a.pfHS.Set(r.HarvestStart)
	a.pfHE.Set(r.HarvestEnd)
	if r.OwnerUserID != nil {
		a.pfOwner.Set(strconv.FormatInt(*r.OwnerUserID, 10))
	}
	a.pfExpected.Set(fmt.Sprintf("%.1f", r.ExpectedHarvestKg))
	a.pfDest.Set(r.Destination)
	a.confirmPublish.Set(false)
}

// planFormHint 实时提示：M1 周需求 / 该品种已排产 / 本行可采收 → 发布后缺口。
// 注意：此函数在 Text 渲染闭包内调用，使用 Get 以订阅信号变化、实时重算提示。
func (a *app) planFormHint() string {
	wp := a.planData.Get()
	if wp == nil {
		return ""
	}
	vid, _ := strconv.ParseInt(a.pfVariety.Get(), 10, 64)
	if vid <= 0 {
		return "选择品种后显示：周需求 / 已排产 / 本行可采收 → 发布后缺口"
	}
	var sr *dto.SupplyRow
	for i := range wp.Supply {
		if wp.Supply[i].VarietyID == vid {
			sr = &wp.Supply[i]
			break
		}
	}
	if sr == nil {
		return ""
	}
	rows := a.plans.Get()
	base := sr.PlannedHarvestKg
	if idStr := a.pfEditing.Get(); idStr != "" {
		if eid, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			for _, r := range rows {
				if r.ID == eid && r.VarietyID == vid {
					base -= r.ExpectedHarvestKg
					if base < 0 {
						base = 0
					}
					break
				}
			}
		}
	}
	e, err := strconv.ParseFloat(strings.TrimSpace(a.pfExpected.Get()), 64)
	if err != nil || e < 0 {
		e = 0
	}
	gap := sr.DemandKg - (base + e + sr.SafetyStockKg)
	if base+e == 0 && sr.DemandKg > 0 {
		gap = sr.DemandKg // 该品种未排产时按断档计，缺口等于周需求
	}
	if gap < 0 {
		gap = 0
	}
	return fmt.Sprintf("M1 周需求 %.1f kg；该品种已排产 %.1f kg；本行 +%.1f kg → 发布后缺口 %.1f kg（安全库存 %.1f kg 可抵减）",
		sr.DemandKg, base, e, gap, sr.SafetyStockKg)
}

func (a *app) submitPlanRow() {
	if a.busy.Peek() {
		return
	}
	if !a.isDraft() {
		a.setNotice("该周计划已发布或关闭，请先撤回发布后再调整计划行", true)
		return
	}
	plotID, _ := strconv.ParseInt(a.pfPlot.Peek(), 10, 64)
	varietyID, _ := strconv.ParseInt(a.pfVariety.Peek(), 10, 64)
	if plotID <= 0 {
		a.setNotice("请选择地块", true)
		return
	}
	if varietyID <= 0 {
		a.setNotice("请选择品种", true)
		return
	}
	area, err := strconv.ParseFloat(strings.TrimSpace(a.pfArea.Peek()), 64)
	if err != nil || area <= 0 {
		a.setNotice("面积（亩）需为大于 0 的数字", true)
		return
	}
	expected, err := strconv.ParseFloat(strings.TrimSpace(a.pfExpected.Peek()), 64)
	if err != nil || expected <= 0 {
		a.setNotice("预计可采收量需为大于 0 的数字（kg）", true)
		return
	}
	sow := strings.TrimSpace(a.pfSow.Peek())
	transplant := strings.TrimSpace(a.pfTransplant.Peek())
	hs := strings.TrimSpace(a.pfHS.Peek())
	he := strings.TrimSpace(a.pfHE.Peek())
	for _, f := range []struct{ name, val string }{
		{"播种日期", sow}, {"定植日期", transplant}, {"采收开始日期", hs}, {"采收结束日期", he},
	} {
		if _, err := time.Parse("2006-01-02", f.val); err != nil {
			a.setNotice(f.name+"格式应为 YYYY-MM-DD", true)
			return
		}
	}
	if sow > transplant || transplant >= hs || hs > he {
		a.setNotice("日期顺序应为 播种 ≤ 定植 < 采收开始 ≤ 采收结束", true)
		return
	}
	ownerID, _ := strconv.ParseInt(a.pfOwner.Peek(), 10, 64)
	var owner *int64
	if ownerID > 0 {
		owner = &ownerID
	}
	dest := strings.TrimSpace(a.pfDest.Peek())
	if len([]rune(dest)) > 50 {
		a.setNotice("去向不能超过 50 字", true)
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	editing := strings.TrimSpace(a.pfEditing.Peek())
	week := a.week.Peek()
	editID, _ := strconv.ParseInt(editing, 10, 64)
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		var (
			row dto.PlanRow
			err error
		)
		if editing != "" && editID > 0 {
			row, err = cl.UpdatePlanRow(editID, dto.UpdatePlanRowRequest{
				PlotID: &plotID, VarietyID: &varietyID, AreaMu: &area,
				SowDate: &sow, TransplantDate: &transplant, HarvestStart: &hs, HarvestEnd: &he,
				OwnerUserID: owner, ExpectedHarvestKg: &expected, Destination: &dest,
			})
		} else {
			row, err = cl.CreatePlanRow(dto.PlanRowRequest{
				Week: week, PlotID: plotID, VarietyID: varietyID, AreaMu: area,
				SowDate: sow, TransplantDate: transplant, HarvestStart: hs, HarvestEnd: he,
				OwnerUserID: owner, ExpectedHarvestKg: expected, Destination: dest,
			})
		}
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("保存计划行失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			a.setNotice(fmt.Sprintf("计划行已保存：#%d %s · %s（预计可采收 %s kg）", row.ID, row.VarietyName, row.PlotName, kgText(row.ExpectedHarvestKg)), false)
			a.resetPlanForm()
			a.reloadAsync()
		})
	}()
}

func (a *app) deletePlanRow(id int64) {
	if a.busy.Peek() {
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		err := cl.DeletePlanRow(id)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("删除计划行失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			a.setNotice(fmt.Sprintf("已删除计划行 #%d", id), false)
			if a.pfEditing.Peek() == strconv.FormatInt(id, 10) {
				a.resetPlanForm()
			}
			a.reloadAsync()
		})
	}()
}

// askReview 打开周复盘面板，清空表单输入（输入框值由 reload 的草案预填）。
func (a *app) askReview() {
	wp := a.planData.Peek()
	if wp == nil || (wp.Status != "published" && wp.Status != "closed") {
		a.setNotice("仅已发布或已关闭的周计划可查看复盘", true)
		return
	}
	a.rfDecisions.Set("")
	a.rfKgInputs = map[int64]*ui.Signal[string]{}
	a.showReview.Set(true)
}

// confirmSubmitReview 提交周复盘：解析确认的采收量，调用后端关闭周并回写 M2。
func (a *app) confirmSubmitReview() {
	if a.busy.Peek() {
		return
	}
	rd := a.reviewDraft.Peek()
	if rd == nil || rd.WeekStatus != "published" || rd.Reviewed {
		a.setNotice("该周不可重复提交复盘", true)
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	req := dto.WeekReviewSubmitRequest{Version: rd.Version, Decisions: a.rfDecisions.Peek(), HarvestConfirms: []dto.HarvestConfirm{}}
	for pid, inp := range a.rfKgInputs {
		raw := strings.TrimSpace(inp.Peek())
		if raw == "" {
			continue
		}
		kg, err := strconv.ParseFloat(raw, 64)
		if err != nil || kg < 0 {
			a.setNotice("采收确认数量须为非负数字（kg）", true)
			return
		}
		req.HarvestConfirms = append(req.HarvestConfirms, dto.HarvestConfirm{PlanID: pid, Kg: kg})
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	week := rd.Week
	key := fmt.Sprintf("review-%s-%d", week, time.Now().UnixNano())
	go func() {
		res, err := cl.SubmitReview(week, req, key)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("提交周复盘失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			msg := fmt.Sprintf("周计划 %s 已复盘关闭（v%d），确认采收 %d 行", res.Week, res.Version, res.ConfirmedRows)
			if len(res.Warnings) > 0 {
				msg += "；预警：" + strings.Join(res.Warnings, "；")
			}
			a.setNotice(msg, false)
			a.reloadAsync()
		})
	}()
}

// reopenReview 撤回复盘：closed → published，允许重新确认采收量并提交。
func (a *app) reopenReview() {
	if a.busy.Peek() {
		return
	}
	rd := a.reviewDraft.Peek()
	if rd == nil || rd.WeekStatus != "closed" {
		a.setNotice("仅已关闭的周可撤回复盘", true)
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	week := rd.Week
	go func() {
		res, err := cl.ReopenWeek(week, rd.Version)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("撤回复盘失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			a.rfDecisions.Set("")
			a.rfKgInputs = map[int64]*ui.Signal[string]{}
			a.setNotice(fmt.Sprintf("周计划 %s 已撤回复盘，回到已发布态（v%d）", res.Week, res.Version), false)
			a.reloadAsync()
		})
	}()
}

func (a *app) askPublish() {
	wp := a.planData.Peek()
	if wp == nil || wp.Status != "draft" || len(wp.Rows) == 0 {
		a.setNotice("该周暂无计划行，无法发布", true)
		return
	}
	a.confirmPublish.Set(true)
}

func (a *app) confirmDoPublish() {
	if a.busy.Peek() {
		return
	}
	wp := a.planData.Peek()
	if wp == nil || wp.Status != "draft" {
		a.confirmPublish.Set(false)
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	week, version := wp.Week, wp.Version
	key := fmt.Sprintf("publish-%s-%d", week, time.Now().UnixNano())
	go func() {
		res, err := cl.PublishPlanWeek(week, version, key)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("发布计划失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			msg := fmt.Sprintf("周计划 %s 已发布（v%d）：生成采收任务 %d 条，幂等跳过 %d 条",
				res.Week, res.Version, len(res.GeneratedTaskIDs), res.SkippedTasks)
			if len(res.Warnings) > 0 {
				msg += "；预警：" + strings.Join(res.Warnings, "；")
			}
			a.confirmPublish.Set(false)
			a.resetPlanForm()
			a.setNotice(msg, false)
			a.reloadAsync()
		})
	}()
}

func (a *app) unpublishPlan() {
	if a.busy.Peek() {
		return
	}
	wp := a.planData.Peek()
	if wp == nil || wp.Status != "published" {
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	week, version := wp.Week, wp.Version
	go func() {
		res, err := cl.UnpublishPlanWeek(week, version)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("撤回发布失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			a.confirmPublish.Set(false)
			a.setNotice(fmt.Sprintf("周计划 %s 已撤回发布，回到草稿态（v%d）；已生成的采收任务保留", res.Week, res.Version), false)
			a.reloadAsync()
		})
	}()
}

func (a *app) refreshPlanDemand() {
	if a.busy.Peek() {
		return
	}
	wp := a.planData.Peek()
	if wp == nil || wp.Status != "published" {
		return
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	week, version := wp.Week, wp.Version
	go func() {
		res, err := cl.RefreshPlanDemand(week, version)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("刷新需求快照失败："+err.Error(), true)
				a.reloadAsync()
				return
			}
			msg := fmt.Sprintf("周计划 %s 需求快照已刷新（v%d）", res.Week, res.Version)
			if len(res.Warnings) > 0 {
				msg += "；当前预警：" + strings.Join(res.Warnings, "；")
			}
			a.setNotice(msg, false)
			a.reloadAsync()
		})
	}()
}
