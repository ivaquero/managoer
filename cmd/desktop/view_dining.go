package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

// ===== M13 餐饮休闲 =====

func diningMealLabel(v string) string {
	switch v {
	case "breakfast":
		return "早餐"
	case "lunch":
		return "午餐"
	case "dinner":
		return "晚餐"
	default:
		return v
	}
}

func diningHygieneLabel(r dto.DiningHygieneDTO) string {
	if r.Result == "pass" {
		return "合格"
	}
	if r.Rectified {
		return "已整改"
	}
	return "待整改"
}

func diningReservationLabel(v string) string {
	switch v {
	case "booked":
		return "已预订"
	case "confirmed":
		return "已确认"
	case "served":
		return "已就餐"
	case "cancelled":
		return "已取消"
	default:
		return v
	}
}

func diningHygieneResultLabel(v string) string {
	if v == "pass" {
		return "合格"
	}
	return "不合格"
}

func diningPct(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *v*100)
}

func diningMoney(v float64) string { return fmt.Sprintf("%.2f 元", v) }

func (a *app) diningDishIDs() []string {
	ids := []string{""}
	for _, d := range a.diningDishes.Get() {
		ids = append(ids, strconv.FormatInt(d.ID, 10))
	}
	return ids
}

func (a *app) diningDishOptionName(id string) string {
	if id == "" {
		return "自定义菜名"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, d := range a.diningDishes.Get() {
		if d.ID == n {
			return d.Name
		}
	}
	return "菜品#" + id
}

func (a *app) diningPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("餐饮休闲").Style(textTitle)
				ui.Text("M13 · 菜单与成本、卫生检查、餐饮采购、预订（只留痕与汇总）").Style(textMuted)
			})

			// 汇总 KPI
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				kpiCard("菜品数", func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "—"
					}
					return strconv.Itoa(st.DishCount)
				}, func() string { return "在册菜品目录" }, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("平均成本率", func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "—"
					}
					return diningPct(st.AvgCostRate)
				}, func() string { return "成本合计 / 售价合计（仅计售价 > 0 的菜品）" }, func() s.Attr {
					if st := a.diningStats.Get(); st != nil && st.AvgCostRate != nil && *st.AvgCostRate > 0.6 {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Text)
				})

				kpiCard("卫生合格率", func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "—"
					}
					return diningPct(st.HygienePassRate)
				}, func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "合格 / 检查总数"
					}
					return fmt.Sprintf("合格 %d / 共 %d 次，待整改 %d 项", st.HygienePass, st.HygieneTotal, st.HygieneOpenIssues)
				}, func() s.Attr {
					if st := a.diningStats.Get(); st != nil && st.HygieneOpenIssues > 0 {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.Text)
				})

				kpiCard("本月采购金额", func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "—"
					}
					return fmt.Sprintf("%.2f", st.PurchaseAmountMonth)
				}, func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "元"
					}
					return fmt.Sprintf("本月 %d 笔（元）", st.PurchaseCountMonth)
				}, func() s.Attr { return s.TextColor(s.Palette.Text) })

				kpiCard("待履约预订", func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "—"
					}
					return strconv.Itoa(st.ReservationActive)
				}, func() string {
					st := a.diningStats.Get()
					if st == nil {
						return "已预订 + 已确认"
					}
					return fmt.Sprintf("今日及以后 %d 单 / %d 人", st.ReservationUpcoming, st.ReservationUpcomingPax)
				}, func() s.Attr { return s.TextColor(s.Palette.Text) })
			})

			// 菜品与成本
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("菜品与成本").Style(textH2)
					ui.Text("成本率 = 成本 / 售价，毛利 = 售价 - 成本").Style(textMuted)
				})
				ui.Show(func() bool { return a.can("dining:manage") }, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.ddName).Placeholder("如 酸辣土豆丝").Label("菜名").Style(s.Width(170))
						ui.Select(a.ddCategory, []string{"热菜", "凉菜", "主食", "汤", "点心", "饮品"}).Label("分类").Style(s.Width(96))
						ui.TextInput(a.ddPrice).Placeholder("如 18").Label("售价").Style(s.Width(90))
						ui.TextInput(a.ddCost).Placeholder("如 7.2").Label("成本").Style(s.Width(90))
						ui.PrimaryButton("新增菜品").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDiningDish)
					})
				})
				ui.Table(a.diningDishes, func(r dto.DiningDishDTO) int64 { return r.ID }, []ui.TableColumn{
					{Title: "菜品", MinWidth: 140},
					{Title: "分类", Width: 70},
					{Title: "售价（元）", Width: 92, Align: s.End},
					{Title: "成本（元）", Width: 92, Align: s.End},
					{Title: "毛利（元）", Width: 92, Align: s.End},
					{Title: "成本率", Width: 80, Align: s.End},
					{Title: "备注", Width: 140},
				}, func(r dto.DiningDishDTO, col int) {
					switch col {
					case 0:
						ui.Text(r.Name)
					case 1:
						ui.Text(r.Category)
					case 2:
						ui.Text(fmt.Sprintf("%.2f", r.Price))
					case 3:
						ui.Text(fmt.Sprintf("%.2f", r.Cost))
					case 4:
						ui.Text(fmt.Sprintf("%.2f", r.Margin))
					case 5:
						if r.CostRate == nil {
							ui.Text("—").Style(textMuted)
						} else {
							ui.Text(fmt.Sprintf("%.1f%%", *r.CostRate*100))
						}
					case 6:
						ui.Text(r.Note)
					}
				}).Style(s.Height(170))
			})

			// 每日菜单
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("每日菜单").Style(textH2)
					ui.Text(func() string {
						return fmt.Sprintf("%s · 共 %d 项", a.dmDate.Get(), len(a.diningMenu.Get()))
					}).Style(textMuted)
					ui.Spacer()
					ui.TextInput(a.dmDate).Placeholder("YYYY-MM-DD").Label("菜单日期").Style(s.Width(120))
					ui.Button("查询菜单").Disabled(func() bool { return a.busy.Get() }).OnClick(a.loadDiningMenu)
				})
				ui.Show(func() bool { return a.can("dining:manage") }, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.dmMeal, func() []string { return []string{"breakfast", "lunch", "dinner"} }, diningMealLabel).Label("餐次").Style(s.Width(100))
						ui.SelectNamed(a.dmDish, func() []string { return a.diningDishIDs() }, a.diningDishOptionName).Label("菜品").Style(s.Width(150))
						ui.TextInput(a.dmName).Placeholder("自定义菜名").Label("菜名").Style(s.Width(150))
						ui.TextInput(a.dmPrice).Placeholder("默认菜品售价").Label("售价").Style(s.Width(100))
						ui.PrimaryButton("排入菜单").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDiningMenu)
					})
				})
				ui.Table(a.diningMenu, func(r dto.DiningMenuEntryDTO) int64 { return r.ID }, []ui.TableColumn{
					{Title: "餐次", Width: 64},
					{Title: "菜品", MinWidth: 150},
					{Title: "售价（元）", Width: 92, Align: s.End},
					{Title: "成本（元）", Width: 92, Align: s.End},
					{Title: "备注", Width: 140},
					{Title: "操作", Width: 90},
				}, func(r dto.DiningMenuEntryDTO, col int) {
					switch col {
					case 0:
						ui.Text(diningMealLabel(r.Meal))
					case 1:
						ui.Text(r.DishName)
					case 2:
						ui.Text(fmt.Sprintf("%.2f", r.Price))
					case 3:
						ui.Text(fmt.Sprintf("%.2f", r.Cost))
					case 4:
						ui.Text(r.Note)
					case 5:
						ui.Show(func() bool { return a.can("dining:manage") }, func() {
							id := r.ID
							ui.Button("移除").OnClick(func() { a.removeDiningMenu(id) })
						})
					}
				}).Style(s.Height(170))
			})

			// 卫生检查
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("卫生检查").Style(textH2)
					ui.Text("不合格须登记问题说明，整改后登记销项").Style(textMuted)
				})
				ui.Show(func() bool { return a.can("dining:manage") }, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.dhArea).Placeholder("如 后厨 / 餐厅").Label("区域").Style(s.Width(130))
						ui.TextInput(a.dhDate).Placeholder("YYYY-MM-DD").Label("检查日期").Style(s.Width(120))
						ui.SelectNamed(a.dhResult, func() []string { return []string{"pass", "fail"} }, diningHygieneResultLabel).Label("结果").Style(s.Width(90))
						ui.TextInput(a.dhIssue).Placeholder("不合格时必填").Label("问题说明").Style(s.Grow(1))
						ui.PrimaryButton("登记检查").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDiningHygiene)
					})
				})
				ui.Table(a.diningHygiene, func(r dto.DiningHygieneDTO) int64 { return r.ID }, []ui.TableColumn{
					{Title: "检查日期", Width: 98},
					{Title: "区域", Width: 90},
					{Title: "结果", Width: 76},
					{Title: "问题说明", MinWidth: 160},
					{Title: "登记人", Width: 88},
					{Title: "操作", Width: 100},
				}, func(r dto.DiningHygieneDTO, col int) {
					switch col {
					case 0:
						ui.Text(r.CheckedOn)
					case 1:
						ui.Text(r.Area)
					case 2:
						if r.Result == "pass" {
							ui.Text("合格").Style(s.TextColor(s.Palette.Success))
						} else if r.Rectified {
							ui.Text("已整改").Style(s.TextColor(s.Palette.Warning))
						} else {
							ui.Text("待整改").Style(s.TextColor(s.Palette.Danger))
						}
					case 3:
						ui.Text(r.Issue)
					case 4:
						ui.Text(r.CreatedByName)
					case 5:
						ui.Show(func() bool {
							return a.can("dining:manage") && r.Result == "fail" && !r.Rectified
						}, func() {
							id := r.ID
							ui.Button("登记整改").OnClick(func() { a.rectifyDiningHygiene(id) })
						})
					}
				}).Style(s.Height(170))
			})

			// 餐饮采购
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("餐饮采购").Style(textH2)
					ui.Text("金额 = 数量 × 单价（两位小数）").Style(textMuted)
				})
				ui.Show(func() bool { return a.can("dining:manage") }, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.dpItem).Placeholder("如 食用油").Label("品名").Style(s.Width(140))
						ui.TextInput(a.dpQty).Placeholder("如 10").Label("数量").Style(s.Width(80))
						ui.TextInput(a.dpUnit).Placeholder("kg").Label("单位").Style(s.Width(70))
						ui.TextInput(a.dpPrice).Placeholder("如 12.5").Label("单价").Style(s.Width(90))
						ui.TextInput(a.dpSupplier).Placeholder("供应商").Label("供应商").Style(s.Width(120))
						ui.TextInput(a.dpDate).Placeholder("YYYY-MM-DD").Label("采购日期").Style(s.Width(115))
						ui.PrimaryButton("登记采购").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDiningPurchase)
					})
				})
				ui.Table(a.diningPurchases, func(r dto.DiningPurchaseDTO) int64 { return r.ID }, []ui.TableColumn{
					{Title: "采购日期", Width: 98},
					{Title: "品名", MinWidth: 130},
					{Title: "数量", Width: 70, Align: s.End},
					{Title: "单位", Width: 56},
					{Title: "单价", Width: 80, Align: s.End},
					{Title: "金额（元）", Width: 96, Align: s.End},
					{Title: "供应商", Width: 110},
					{Title: "备注", Width: 120},
				}, func(r dto.DiningPurchaseDTO, col int) {
					switch col {
					case 0:
						ui.Text(r.PurchasedOn)
					case 1:
						ui.Text(r.ItemName)
					case 2:
						ui.Text(strconv.FormatFloat(r.Qty, 'f', 2, 64))
					case 3:
						ui.Text(r.Unit)
					case 4:
						ui.Text(fmt.Sprintf("%.2f", r.UnitPrice))
					case 5:
						ui.Text(fmt.Sprintf("%.2f", r.Amount))
					case 6:
						ui.Text(r.Supplier)
					case 7:
						ui.Text(r.Note)
					}
				}).Style(s.Height(160))
			})

			// 预订
			card(s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("预订").Style(textH2)
					ui.Text("状态：已预订 → 已确认 → 已就餐；已预订/已确认可取消，就餐或取消后不可变更").Style(textMuted)
				})
				ui.Show(func() bool { return a.can("dining:manage") }, func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.drName).Placeholder("预订人").Label("预订人").Style(s.Width(110))
						ui.TextInput(a.drPhone).Placeholder("联系电话").Label("电话").Style(s.Width(110))
						ui.TextInput(a.drDate).Placeholder("YYYY-MM-DD").Label("日期").Style(s.Width(112))
						ui.TextInput(a.drTime).Placeholder("HH:MM").Label("时间").Style(s.Width(78))
						ui.TextInput(a.drParty).Placeholder("如 4").Label("人数").Style(s.Width(64))
						ui.TextInput(a.drTable).Placeholder("如 A3").Label("桌号").Style(s.Width(70))
						ui.TextInput(a.drDeposit).Placeholder("0").Label("订金").Style(s.Width(76))
						ui.PrimaryButton("新建预订").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitDiningReservation)
					})
				})
				ui.Table(a.diningReservations, func(r dto.DiningReservationDTO) int64 { return r.ID }, []ui.TableColumn{
					{Title: "日期", Width: 96},
					{Title: "时间", Width: 60},
					{Title: "预订人", MinWidth: 100},
					{Title: "人数", Width: 56, Align: s.End},
					{Title: "桌号", Width: 64},
					{Title: "状态", Width: 76},
					{Title: "订金（元）", Width: 88, Align: s.End},
					{Title: "操作", Width: 200},
				}, func(r dto.DiningReservationDTO, col int) {
					switch col {
					case 0:
						ui.Text(r.ResDate)
					case 1:
						if r.ResTime == "" {
							ui.Text("—").Style(textMuted)
						} else {
							ui.Text(r.ResTime)
						}
					case 2:
						ui.Text(r.CustomerName)
					case 3:
						ui.Text(strconv.Itoa(r.PartySize))
					case 4:
						ui.Text(r.TableNo)
					case 5:
						ui.Text(diningReservationLabel(r.Status))
					case 6:
						ui.Text(fmt.Sprintf("%.2f", r.Deposit))
					case 7:
						ui.Show(func() bool {
							if !a.can("dining:manage") {
								return false
							}
							return r.Status == "booked" || r.Status == "confirmed"
						}, func() {
							id := r.ID
							ui.Show(func() bool { return r.Status == "booked" }, func() {
								ui.Button("确认").OnClick(func() { a.setDiningReservationStatus(id, "confirmed") })
							})
							ui.Button("就餐").OnClick(func() { a.setDiningReservationStatus(id, "served") })
							ui.Button("取消").OnClick(func() { a.setDiningReservationStatus(id, "cancelled") })
						})
					}
				}).Style(s.Height(180))
			})
		})
	})
}

// ===== 操作 =====

func (a *app) submitDiningDish() {
	if a.busy.Peek() {
		return
	}
	name := strings.TrimSpace(a.ddName.Peek())
	if name == "" {
		a.setNotice("请填写菜名", true)
		return
	}
	price, perr := parseOptionalFloat(a.ddPrice.Peek())
	cost, cerr := parseOptionalFloat(a.ddCost.Peek())
	if perr != nil || cerr != nil || price < 0 || cost < 0 {
		a.setNotice("售价与成本需为非负数字", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	req := dto.CreateDiningDishRequest{Name: name, Category: a.ddCategory.Peek(), Price: price, Cost: cost}
	if _, err := a.client.CreateDiningDish(req, fmt.Sprintf("dining-dish-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新增菜品失败："+err.Error(), true)
		return
	}
	a.ddName.Set("")
	a.ddPrice.Set("")
	a.ddCost.Set("")
	a.setNotice("菜品已新增", false)
	a.reloadAsync()
}

// loadDiningMenu 按输入的菜单日期重新加载菜单。
func (a *app) loadDiningMenu() {
	if a.busy.Peek() {
		return
	}
	date := strings.TrimSpace(a.dmDate.Peek())
	if date == "" {
		date = time.Now().Format("2006-01-02")
		a.dmDate.Set(date)
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	list, err := a.client.DiningMenu(date)
	if err != nil {
		a.setNotice("加载菜单失败："+err.Error(), true)
		return
	}
	a.diningMenu.Set(list)
	a.setNotice(fmt.Sprintf("%s 菜单已加载（%d 项）", date, len(list)), false)
}

func (a *app) submitDiningMenu() {
	if a.busy.Peek() {
		return
	}
	date := strings.TrimSpace(a.dmDate.Peek())
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	req := dto.CreateDiningMenuRequest{MenuDate: date, Meal: a.dmMeal.Peek(), DishName: strings.TrimSpace(a.dmName.Peek())}
	if v := a.dmDish.Peek(); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			req.DishID = &id
		}
	}
	if t := strings.TrimSpace(a.dmPrice.Peek()); t != "" {
		price, err := strconv.ParseFloat(t, 64)
		if err != nil || price < 0 {
			a.setNotice("售价需为非负数字", true)
			return
		}
		req.Price = price
	}
	if req.DishID == nil && req.DishName == "" {
		a.setNotice("请选择菜品或填写自定义菜名", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.AddDiningMenu(req, fmt.Sprintf("dining-menu-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("排入菜单失败："+err.Error(), true)
		return
	}
	a.dmName.Set("")
	a.dmPrice.Set("")
	a.setNotice("已排入菜单", false)
	list, err := a.client.DiningMenu(date)
	if err == nil {
		a.diningMenu.Set(list)
	}
	a.reloadAsync()
}

func (a *app) removeDiningMenu(id int64) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	list, err := a.client.RemoveDiningMenu(id)
	if err != nil {
		a.setNotice("移除菜单项失败："+err.Error(), true)
		return
	}
	a.diningMenu.Set(list)
	a.setNotice("菜单项已移除", false)
	a.reloadAsync()
}

func (a *app) submitDiningHygiene() {
	if a.busy.Peek() {
		return
	}
	area := strings.TrimSpace(a.dhArea.Peek())
	result := a.dhResult.Peek()
	issue := strings.TrimSpace(a.dhIssue.Peek())
	if area == "" {
		a.setNotice("请填写检查区域", true)
		return
	}
	if result == "fail" && issue == "" {
		a.setNotice("不合格检查需填写问题说明", true)
		return
	}
	req := dto.CreateDiningHygieneRequest{Area: area, CheckedOn: strings.TrimSpace(a.dhDate.Peek()), Result: result, Issue: issue}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateDiningHygiene(req, fmt.Sprintf("dining-hygiene-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("登记卫生检查失败："+err.Error(), true)
		return
	}
	a.dhIssue.Set("")
	a.setNotice("卫生检查已登记", false)
	a.reloadAsync()
}

func (a *app) rectifyDiningHygiene(id int64) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.RectifyDiningHygiene(id); err != nil {
		a.setNotice("登记整改失败："+err.Error(), true)
		return
	}
	a.setNotice("已登记整改", false)
	a.reloadAsync()
}

func (a *app) submitDiningPurchase() {
	if a.busy.Peek() {
		return
	}
	item := strings.TrimSpace(a.dpItem.Peek())
	if item == "" {
		a.setNotice("请填写采购品名", true)
		return
	}
	qty, err := strconv.ParseFloat(strings.TrimSpace(a.dpQty.Peek()), 64)
	if err != nil || qty <= 0 {
		a.setNotice("数量需为正数", true)
		return
	}
	unitPrice, perr := parseOptionalFloat(a.dpPrice.Peek())
	if perr != nil || unitPrice < 0 {
		a.setNotice("单价需为非负数字", true)
		return
	}
	req := dto.CreateDiningPurchaseRequest{
		ItemName: item, Qty: qty, Unit: strings.TrimSpace(a.dpUnit.Peek()), UnitPrice: unitPrice,
		Supplier: strings.TrimSpace(a.dpSupplier.Peek()), PurchasedOn: strings.TrimSpace(a.dpDate.Peek()),
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateDiningPurchase(req, fmt.Sprintf("dining-purchase-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("登记采购失败："+err.Error(), true)
		return
	}
	a.dpItem.Set("")
	a.dpQty.Set("")
	a.dpPrice.Set("")
	a.setNotice("采购已登记", false)
	a.reloadAsync()
}

func (a *app) submitDiningReservation() {
	if a.busy.Peek() {
		return
	}
	name := strings.TrimSpace(a.drName.Peek())
	if name == "" {
		a.setNotice("请填写预订人", true)
		return
	}
	party, err := strconv.Atoi(strings.TrimSpace(a.drParty.Peek()))
	if err != nil || party <= 0 {
		a.setNotice("人数需为正整数", true)
		return
	}
	deposit, derr := parseOptionalFloat(a.drDeposit.Peek())
	if derr != nil || deposit < 0 {
		a.setNotice("订金需为非负数字", true)
		return
	}
	req := dto.CreateDiningReservationRequest{
		CustomerName: name, Phone: strings.TrimSpace(a.drPhone.Peek()),
		PartySize: party, ResDate: strings.TrimSpace(a.drDate.Peek()), ResTime: strings.TrimSpace(a.drTime.Peek()),
		TableNo: strings.TrimSpace(a.drTable.Peek()), Deposit: deposit,
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateDiningReservation(req, fmt.Sprintf("dining-res-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建预订失败："+err.Error(), true)
		return
	}
	a.drName.Set("")
	a.drPhone.Set("")
	a.drTime.Set("")
	a.drTable.Set("")
	a.drDeposit.Set("")
	a.setNotice("预订已创建", false)
	a.reloadAsync()
}

func (a *app) setDiningReservationStatus(id int64, status string) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.SetDiningReservationStatus(id, status); err != nil {
		a.setNotice("变更预订状态失败："+err.Error(), true)
		return
	}
	a.setNotice("预订状态已变更为「"+diningReservationLabel(status)+"」", false)
	a.reloadAsync()
}

// parseOptionalFloat 解析可留空的非负小数输入，空串视为 0。
func parseOptionalFloat(v string) (float64, error) {
	t := strings.TrimSpace(v)
	if t == "" {
		return 0, nil
	}
	return strconv.ParseFloat(t, 64)
}
