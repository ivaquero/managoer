package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

// ===== M12 报表驾驶舱 =====

// reportPct 格式化报表比率；分母为 0 时显示「—」。
func reportPct(v float64, hasDenom bool) string {
	if !hasDenom {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", v*100)
}

func miniStat(label, value string) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(label).Style(textMuted)
		ui.Text(value).Style(s.FontSize(15), s.FontWeight(s.Bold))
	})
}

// reportBody 渲染周报/月报正文：核心指标、业务量指标与报告要点/风险提示。
func reportBody(sig *ui.Signal[*dto.ReportDTO]) {
	ui.Dynamic(func() {
		r := sig.Get()
		if r == nil {
			ui.Text("正在加载报表…").Style(textMuted)
			return
		}
		k := r.KPI
		ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
			miniStat("叶菜供应达成率", reportPct(k.LeafSupplyRate, k.LeafItems > 0))
			miniStat("断档次数", strconv.Itoa(k.ShortageCount))
			miniStat("任务按时完成率", reportPct(k.TaskOnTimeRate, k.TasksDone > 0))
			miniStat("逾期未完成任务", strconv.Itoa(k.TasksOverdue))
			miniStat("整改按期销项率", reportPct(k.RectOnTimeRate, k.RectClosed > 0))
			miniStat("销售金额", fmt.Sprintf("%.1f 元", r.SalesAmount))
		})
		for _, m := range r.Metrics() {
			m := m
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(m.Category).Style(textMuted, s.Width(90))
				ui.Text(m.Name).Style(s.Grow(1), s.FontSize(13))
				ui.Text(m.Value).Style(s.FontSize(13))
			})
		}
		if len(r.Highlights) > 0 {
			ui.Text("报告要点").Style(textH2)
			for _, h := range r.Highlights {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Success))
					ui.Text(h).Style(s.FontSize(13))
				})
			}
		}
		if len(r.Risks) > 0 {
			ui.Text("风险提示").Style(textH2)
			for _, risk := range r.Risks {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Danger))
					ui.Text(risk).Style(s.FontSize(13))
				})
			}
		}
	})
}

func (a *app) reportPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("报表驾驶舱").Style(textTitle)
				ui.Text(func() string {
					if d := a.reportCockpit.Get(); d != nil {
						return fmt.Sprintf("M12 · %s（%s ~ %s）· 只读业务数据实时聚合", d.Week, d.StartDate, d.EndDate)
					}
					return "M12 · 周报 / 月报 / 导出 · 只读业务数据实时聚合"
				}).Style(textMuted)
			})

			// 驾驶舱 KPI
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				kpiCard("叶菜周供应达成率", func() string {
					d := a.reportCockpit.Get()
					if d == nil {
						return "—"
					}
					return reportPct(d.KPI.LeafSupplyRate, d.KPI.LeafItems > 0)
				}, func() string {
					d := a.reportCockpit.Get()
					if d == nil {
						return "第一梯队有需求品种，供应达标 / 总项数"
					}
					return fmt.Sprintf("第一梯队 %d 项，达标 %d 项，断档 %d 项", d.KPI.LeafItems, d.KPI.LeafMet, d.KPI.ShortageCount)
				}, func() s.Attr {
					if d := a.reportCockpit.Get(); d != nil {
						return s.TextColor(a.dashColor(d.KPI.LeafSupplyRate))
					}
					return s.TextColor(s.Palette.Text)
				})

				kpiCard("任务按时完成率", func() string {
					d := a.reportCockpit.Get()
					if d == nil {
						return "—"
					}
					return reportPct(d.KPI.TaskOnTimeRate, d.KPI.TasksDone > 0)
				}, func() string {
					d := a.reportCockpit.Get()
					if d == nil {
						return "按时完成 / 已完成"
					}
					return fmt.Sprintf("已完成 %d 项 / 共 %d 项，逾期 %d 项", d.KPI.TasksDone, d.KPI.TasksTotal, d.KPI.TasksOverdue)
				}, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("整改按期销项率", func() string {
					d := a.reportCockpit.Get()
					if d == nil || d.KPI.RectClosed == 0 {
						return "—"
					}
					return reportPct(d.KPI.RectOnTimeRate, d.KPI.RectClosed > 0)
				}, func() string {
					d := a.reportCockpit.Get()
					if d == nil {
						return "已销项且复查日期 ≤ 期限 / 已销项"
					}
					return fmt.Sprintf("已销项 %d 项，未销项 %d 项，逾期 %d 项", d.KPI.RectClosed, d.KPI.RectOpen, d.KPI.RectOverdue)
				}, func() s.Attr {
					if d := a.reportCockpit.Get(); d != nil && d.KPI.RectOverdue > 0 {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Text)
				})

				kpiCard("期间销售金额", func() string {
					d := a.reportCockpit.Get()
					if d == nil {
						return "—"
					}
					return fmt.Sprintf("%.1f", d.SalesAmount)
				}, func() string { return "非取消订单金额合计（元）" }, func() s.Attr { return s.TextColor(s.Palette.Text) })
			})

			// 近 6 周趋势
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("近 6 周趋势").Style(textH2)
					ui.Text("以所选周为终点的 ISO 周；损耗率/质量/试种为累计口径").Style(textMuted)
				})
				ui.Table(a.reportTrend, func(p dto.ReportTrendPoint) string { return p.Week }, []ui.TableColumn{
					{Title: "周", Width: 92},
					{Title: "供应达成率", Width: 100, Align: s.End},
					{Title: "断档", Width: 60, Align: s.End},
					{Title: "任务按时率", Width: 100, Align: s.End},
					{Title: "逾期任务", Width: 80, Align: s.End},
					{Title: "整改按期率", Width: 100, Align: s.End},
					{Title: "销售金额（元）", Width: 120, Align: s.End},
				}, func(p dto.ReportTrendPoint, col int) {
					switch col {
					case 0:
						ui.Text(p.Week)
					case 1:
						ui.Text(reportPct(p.LeafSupplyRate, p.LeafItems > 0))
					case 2:
						if p.ShortageCount > 0 {
							ui.Text(strconv.Itoa(p.ShortageCount)).Style(s.TextColor(s.Palette.Danger))
						} else {
							ui.Text("0").Style(textMuted)
						}
					case 3:
						ui.Text(reportPct(p.TaskOnTimeRate, p.TasksDone > 0))
					case 4:
						if p.TasksOverdue > 0 {
							ui.Text(strconv.Itoa(p.TasksOverdue)).Style(s.TextColor(s.Palette.Danger))
						} else {
							ui.Text("0").Style(textMuted)
						}
					case 5:
						ui.Text(reportPct(p.RectOnTimeRate, p.RectClosed > 0))
					case 6:
						ui.Text(fmt.Sprintf("%.1f", p.SalesAmount))
					}
				}).Style(s.Height(230))
			})

			// 本期业务量与风险提示
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
				card(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("本期业务量").Style(textH2)
					ui.Dynamic(func() {
						cp := a.reportCockpit.Get()
						if cp == nil {
							ui.Text("正在加载驾驶舱数据…").Style(textMuted)
							return
						}
						if len(cp.Metrics) == 0 {
							ui.Text("暂无业务数据").Style(textMuted)
							return
						}
						for _, m := range cp.Metrics {
							m := m
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(m.Category).Style(textMuted, s.Width(90))
								ui.Text(m.Name).Style(s.Grow(1), s.FontSize(13))
								ui.Text(m.Value).Style(s.FontSize(13))
							})
						}
					})
				})
				card(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text("风险提示").Style(textH2)
						ui.Text("仅提示，不自动决策").Style(textMuted)
					})
					ui.Dynamic(func() {
						cp := a.reportCockpit.Get()
						if cp == nil {
							ui.Text("—").Style(textMuted)
							return
						}
						if len(cp.Risks) == 0 {
							ui.Text("本周暂无风险提示").Style(textMuted)
							return
						}
						for _, r := range cp.Risks {
							r := r
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Danger))
								ui.Text(r).Style(s.FontSize(13))
							})
						}
					})
				})
			})

			// 周报
			card().Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("周报").Style(textH2)
					ui.Text(func() string {
						if r := a.reportWeekly.Get(); r != nil {
							return r.Title + " · " + r.PeriodLabel()
						}
						return "未加载"
					}).Style(textMuted)
					ui.Spacer()
					ui.TextInput(a.reportWeek).Placeholder("YYYY-Www").Label("周").Style(s.Width(120))
					ui.Button("查询周报").Disabled(func() bool { return a.busy.Get() }).OnClick(a.loadWeeklyReport)
					ui.Show(func() bool { return a.can("report:manage") }, func() {
						ui.PrimaryButton("生成周报快照").Disabled(func() bool { return a.busy.Get() }).
							OnClick(func() { a.generateReportSnapshot("weekly", "") })
					})
					ui.Button("导出周报 CSV").Disabled(func() bool { return a.busy.Get() }).
						OnClick(func() { a.exportReport("weekly", a.reportWeek.Peek()) })
				})
				reportBody(a.reportWeekly)
			})

			// 月报
			card().Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("月报").Style(textH2)
					ui.Text(func() string {
						if r := a.reportMonthly.Get(); r != nil {
							return r.Title + " · " + r.PeriodLabel()
						}
						return "未加载"
					}).Style(textMuted)
					ui.Spacer()
					ui.TextInput(a.reportMonth).Placeholder("YYYY-MM").Label("月份").Style(s.Width(120))
					ui.Button("查询月报").Disabled(func() bool { return a.busy.Get() }).OnClick(a.loadMonthlyReport)
					ui.Show(func() bool { return a.can("report:manage") }, func() {
						ui.PrimaryButton("生成月报快照").Disabled(func() bool { return a.busy.Get() }).
							OnClick(func() { a.generateReportSnapshot("monthly", "") })
					})
					ui.Button("导出月报 CSV").Disabled(func() bool { return a.busy.Get() }).
						OnClick(func() { a.exportReport("monthly", a.reportMonth.Peek()) })
				})
				reportBody(a.reportMonthly)
			})

			// 报表快照
			card().Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("报表快照").Style(textH2)
					ui.Text("重复生成同一周期将刷新内容并递增版本").Style(textMuted)
					ui.Spacer()
					ui.Show(func() bool { return a.reportExportPath.Get() != "" }, func() {
						ui.Text(func() string { return "最近导出：" + a.reportExportPath.Get() }).Style(textMuted)
					})
				})
				ui.Table(a.reportSnapshots, func(r dto.ReportSnapshotDTO) int64 { return r.ID }, []ui.TableColumn{
					{Title: "类型", Width: 70},
					{Title: "周期", Width: 100},
					{Title: "标题", MinWidth: 160},
					{Title: "版本", Width: 60, Align: s.End},
					{Title: "生成人", Width: 100},
					{Title: "生成时间", Width: 160},
				}, func(r dto.ReportSnapshotDTO, col int) {
					switch col {
					case 0:
						ui.Text(dto.KindLabel(r.Kind))
					case 1:
						ui.Text(r.Period)
					case 2:
						ui.Text(r.Title)
					case 3:
						ui.Text(fmt.Sprintf("v%d", r.Version))
					case 4:
						if r.GeneratorName == "" {
							ui.Text("系统").Style(textMuted)
						} else {
							ui.Text(r.GeneratorName)
						}
					case 5:
						ui.Text(r.GeneratedAt.Local().Format("2006-01-02 15:04"))
					}
				}).Style(s.Height(160))
			})
		})
	})
}

// loadWeeklyReport 按输入周重新加载周报正文。
func (a *app) loadWeeklyReport() {
	if a.busy.Peek() {
		return
	}
	wk := strings.TrimSpace(a.reportWeek.Peek())
	if wk == "" {
		wk = a.week.Peek()
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	rep, err := a.client.ReportWeekly(wk)
	if err != nil {
		a.setNotice("加载周报失败："+err.Error(), true)
		return
	}
	a.reportWeek.Set(rep.Period)
	a.reportWeekly.Set(&rep)
	a.setNotice("已加载 "+rep.Title, false)
}

// loadMonthlyReport 按输入月份重新加载月报正文。
func (a *app) loadMonthlyReport() {
	if a.busy.Peek() {
		return
	}
	m := strings.TrimSpace(a.reportMonth.Peek())
	if m == "" {
		m = time.Now().Format("2006-01")
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	rep, err := a.client.ReportMonthly(m)
	if err != nil {
		a.setNotice("加载月报失败："+err.Error(), true)
		return
	}
	a.reportMonth.Set(rep.Period)
	a.reportMonthly.Set(&rep)
	a.setNotice("已加载 "+rep.Title, false)
}

// generateReportSnapshot 生成或刷新指定周期的快照（重复生成递增版本）。
func (a *app) generateReportSnapshot(kind, period string) {
	if a.busy.Peek() {
		return
	}
	if period == "" {
		if kind == "monthly" {
			period = strings.TrimSpace(a.reportMonth.Peek())
		} else {
			period = strings.TrimSpace(a.reportWeek.Peek())
		}
	}
	if period == "" {
		a.setNotice("请先填写报表周期", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	key := fmt.Sprintf("report-snap-%s-%s-%d", kind, period, time.Now().UnixNano())
	snap, err := a.client.GenerateReportSnapshot(kind, period, key)
	if err != nil {
		a.setNotice("生成报表快照失败："+err.Error(), true)
		return
	}
	a.setNotice(fmt.Sprintf("%s已生成（%s · v%d）", dto.KindLabel(snap.Kind), snap.Period, snap.Version), false)
	a.reloadAsync()
}

// exportReport 下载报表 CSV 并保存到当前工作目录的 exports/ 下。
func (a *app) exportReport(kind, period string) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	name, data, err := a.client.ReportExport(kind, period)
	if err != nil {
		a.setNotice("导出报表失败："+err.Error(), true)
		return
	}
	path, err := saveExportFile(name, data)
	if err != nil {
		a.setNotice("写入导出文件失败："+err.Error(), true)
		return
	}
	a.reportExportPath.Set(path)
	a.setNotice("报表已导出："+path, false)
}

// saveExportFile 将导出内容写入当前工作目录的 exports/ 下并返回绝对路径。
func saveExportFile(name string, data []byte) (string, error) {
	dir := "exports"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}
