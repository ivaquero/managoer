package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

var demandSourceLabels = map[string]string{
	"sales": "销售", "processing": "加工", "dining": "餐饮", "other": "其他",
}

func demandSourceLabel(src string) string {
	if v, ok := demandSourceLabels[src]; ok {
		return v
	}
	return src
}

// demandsPage 是 M1 需求与订单页面：需求录入表单 + 周需求汇总 + 明细列表。
func (a *app) demandsPage() {
	ui.Column().Style(pageColumn).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("需求与汇总").Style(textTitle)
			ui.Text("M1 需求与订单 · 只输出需求，不直接改写周计划").Style(textMuted)
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Show(func() bool { return a.can("demand:manage") }, func() {
				card(s.Width(400), s.Shrink(0)).Children(func() {
					ui.Text("录入需求").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
						field("来源", func() {
							ui.SelectNamed(a.dfSource, []string{"sales", "processing", "dining", "other"}, demandSourceLabel).
								Label("需求来源").Style(s.Width(96))
						})
						field("品种 *", func() {
							ui.SelectNamed(a.dfVariety, func() []string { return a.varietyIDs() }, a.varietyOptionName).
								Label("需求品种").Style(s.Grow(1))
						})
					})
					ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
						field("数量（kg）*", func() {
							ui.TextInput(a.dfQty).Placeholder("如 50").Label("需求数量").Style(s.Width(110))
						})
						field("备注", func() {
							ui.TextInput(a.dfNote).Placeholder("可选，如：周末备货").Label("需求备注").Style(s.Grow(1))
						})
					})
					ui.PrimaryButton("添加需求").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDemand).Style(s.Width(s.Fill))
					ui.Text("需求按业务周归集，供 M2 周滚动计划排产引用。").Style(textMuted)
				})
			}, func() {
				card(s.Width(400), s.Shrink(0)).Children(func() {
					ui.Text("录入需求").Style(textH2)
					ui.Text("当前角色仅可查看需求与汇总，无录入/删除权限（需 sales 销售、processor 加工/餐饮、supervisor 生产主管或 boss 场长）。").Style(textMuted)
				})
			})

			card(s.Grow(1), s.MinHeight(170)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text("周需求汇总（按品种）").Style(textH2)
					ui.Text(func() string {
						d := a.demandSummary.Get()
						if d == nil {
							return ""
						}
						return fmt.Sprintf("合计 %s kg · %d 条需求", kgText(d.TotalKg), d.EntryCount)
					}).Style(textMuted)
				})
				ui.Table(a.demandSummaryItems, func(r dto.DemandSummaryItem) int64 { return r.VarietyID }, []ui.TableColumn{
					{Title: "品种", Width: 85},
					{Title: "类别", Width: 65},
					{Title: "梯队", Width: 90},
					{Title: "销售kg", Width: 80, Align: s.End},
					{Title: "加工kg", Width: 80, Align: s.End},
					{Title: "餐饮kg", Width: 80, Align: s.End},
					{Title: "其他kg", Width: 80, Align: s.End},
					{Title: "合计kg", MinWidth: 85, Align: s.End},
				}, func(r dto.DemandSummaryItem, col int) {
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
						ui.Text(dashZero(r.SalesKg))
					case 4:
						ui.Text(dashZero(r.ProcessingKg))
					case 5:
						ui.Text(dashZero(r.DiningKg))
					case 6:
						ui.Text(dashZero(r.OtherKg))
					case 7:
						ui.Text(kgText(r.DemandKg)).Style(s.FontWeight(s.Bold))
					}
				}).Label("周需求汇总表").Style(s.Grow(1), s.MinHeight(0))
			})
		})

		card(s.Grow(1), s.MinHeight(180)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("需求明细（%d）", len(a.demands.Get())) }).Style(textH2)
			ui.Table(a.demands, func(d dto.DemandEntryDTO) int64 { return d.ID }, []ui.TableColumn{
				{Title: "ID", Width: 50, Align: s.End},
				{Title: "来源", Width: 70},
				{Title: "品种", Width: 90},
				{Title: "类别", Width: 70},
				{Title: "数量kg", Width: 85, Align: s.End},
				{Title: "备注", MinWidth: 180},
				{Title: "录入人", Width: 90},
				{Title: "操作", Width: 80},
			}, func(d dto.DemandEntryDTO, col int) {
				switch col {
				case 0:
					ui.Text(strconv.FormatInt(d.ID, 10))
				case 1:
					ui.Text(d.SourceLabel)
				case 2:
					ui.Text(d.VarietyName)
				case 3:
					ui.Text(d.Category)
				case 4:
					ui.Text(kgText(d.QuantityKg))
				case 5:
					if d.Note == "" {
						ui.Text("—").Style(textMuted)
					} else {
						ui.Text(d.Note)
					}
				case 6:
					ui.Text(d.CreatedByName)
				case 7:
					if a.can("demand:manage") {
						id := d.ID
						ui.Button("删除").OnClick(func() { a.deleteDemand(id) })
					} else {
						ui.Text("—").Style(textMuted)
					}
				}
			}).Label("需求明细表").Style(s.Grow(1), s.MinHeight(0))
			ui.Show(func() bool { return len(a.demands.Get()) == 0 }, func() {
				ui.Text("该周暂无需求记录，可在上方录入销售/加工/餐饮需求。").Style(textMuted)
			})
			ui.Text("汇总口径：同一业务周内按品种合计数量，并按来源拆分；删除为软删除并写入审计日志。").Style(textMuted)
		})
	})
}

func dashZero(v float64) string {
	if v == 0 {
		return "—"
	}
	return kgText(v)
}

func (a *app) varietyIDs() []string {
	vs := a.varieties.Get()
	ids := make([]string, 0, len(vs))
	for _, v := range vs {
		ids = append(ids, strconv.FormatInt(v.ID, 10))
	}
	return ids
}

func (a *app) varietyOptionName(v string) string {
	for _, it := range a.varieties.Peek() {
		if strconv.FormatInt(it.ID, 10) == v {
			if it.Tier != "" {
				return it.Name + "（" + it.Category + "·" + it.Tier + "）"
			}
			return it.Name + "（" + it.Category + "）"
		}
	}
	return "品种 #" + v
}

// submitDemand 校验需求表单并调用创建接口（后台线程 + 回主线程更新）。
func (a *app) submitDemand() {
	if a.busy.Peek() {
		return
	}
	vid, err := strconv.ParseInt(a.dfVariety.Peek(), 10, 64)
	if err != nil || vid <= 0 {
		a.setNotice("请选择需求品种", true)
		return
	}
	qty, err := strconv.ParseFloat(strings.TrimSpace(a.dfQty.Peek()), 64)
	if err != nil || qty <= 0 {
		a.setNotice("需求数量需为大于 0 的数字（kg）", true)
		return
	}
	req := dto.CreateDemandRequest{
		Week: a.week.Peek(), Source: a.dfSource.Peek(), VarietyID: vid,
		QuantityKg: qty, Note: strings.TrimSpace(a.dfNote.Peek()),
	}
	if a.offline {
		a.setNotice("离线模式：未发送请求", true)
		return
	}
	a.busy.Set(true)
	c := ui.Current()
	cl := a.client
	go func() {
		created, err := cl.CreateDemand(req)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("录入需求失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("已录入需求：%s · %s %s kg", created.SourceLabel, created.VarietyName, kgText(created.QuantityKg)), false)
			a.dfQty.Set("")
			a.dfNote.Set("")
			a.reloadAsync()
		})
	}()
}

// deleteDemand 软删除一条需求记录。
func (a *app) deleteDemand(id int64) {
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
		err := cl.DeleteDemand(id)
		c.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.setNotice("删除需求失败："+err.Error(), true)
				return
			}
			a.setNotice(fmt.Sprintf("已删除需求记录 #%d", id), false)
			a.reloadAsync()
		})
	}()
}
