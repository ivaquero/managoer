package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

// ===== M7 销售与配送 =====

func salesStatusText(status string) string {
	switch status {
	case "confirmed":
		return "已确认"
	case "delivered":
		return "已配送"
	case "cancelled":
		return "已取消"
	default:
		return "草稿"
	}
}

func (a *app) salesPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("销售与配送").Style(textTitle)
				ui.Text("订单确认回写 M1 需求，配送自动生成销售出库流水").Style(textMuted)
			})

			ui.Show(func() bool { return a.can("sales:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("新建客户").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.scCode).Placeholder("如 C-003").Label("客户编码").Style(s.Width(150))
						ui.TextInput(a.scName).Placeholder("客户名称").Label("名称").Style(s.Grow(1))
						ui.Select(a.scChannel, []string{"retail", "restaurant", "processing", "other"}).Label("渠道").Style(s.Width(130))
						ui.PrimaryButton("新建客户").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitSalesCustomer)
					})
					ui.Text("新建销售订单（草稿）").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.soCustomer, a.salesCustomerIDs, a.salesCustomerName).Label("客户").Style(s.Width(170))
						ui.SelectNamed(a.soVariety, a.varietyIDs, a.varietyOptionName).Label("品种").Style(s.Width(150))
						ui.SelectNamed(a.soBatch, a.salesProduceBatchIDs, a.salesBatchName).Label("出库批次").Style(s.Width(180))
						ui.TextInput(a.soQty).Placeholder("如 20").Label("数量 kg").Style(s.Width(100))
						ui.TextInput(a.soPrice).Placeholder("如 8").Label("单价").Style(s.Width(90))
						ui.TextInput(a.soDate).Placeholder("YYYY-MM-DD").Label("订单日期").Style(s.Width(130))
						ui.PrimaryButton("新建订单").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitSalesOrder)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(220)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("销售订单").Style(textH2)
					ui.Text(func() string {
						return fmt.Sprintf("共 %d 单；确认后回写需求，配送后自动出库", len(a.salesOrders.Get()))
					}).Style(textMuted)
				})
				ui.Table(a.salesOrders, func(r dto.SalesOrderDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "订单号"}, {Title: "客户"}, {Title: "品种"}, {Title: "批次"}, {Title: "数量"}, {Title: "金额"}, {Title: "日期"}, {Title: "状态"}, {Title: "需求"}, {Title: "操作"}},
					func(r dto.SalesOrderDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.OrderNo)
						case 1:
							ui.Text(r.CustomerName)
						case 2:
							ui.Text(r.VarietyName)
						case 3:
							ui.Text(r.BatchCode)
						case 4:
							ui.Text(kgText(r.QuantityKg))
						case 5:
							ui.Text(kgText(r.Amount))
						case 6:
							ui.Text(r.OrderDate.Format("01-02"))
						case 7:
							ui.Text(salesStatusText(r.Status))
						case 8:
							ui.Text(func() string {
								if r.DemandID == nil {
									return "—"
								}
								return strconv.FormatInt(*r.DemandID, 10)
							})
						case 9:
							ui.Show(func() bool { return a.can("sales:manage") }, func() {
								if r.Status == "draft" {
									ui.Button("确认").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.salesOrderAction(r.ID, "confirm") })
									ui.Button("取消").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.salesOrderAction(r.ID, "cancel") })
								}
								if r.Status == "confirmed" {
									ui.Button("选择配送").OnClick(func() { a.selectSalesForDelivery(r.ID) })
									ui.Button("取消").Disabled(func() bool { return a.busy.Get() }).OnClick(func() { a.salesOrderAction(r.ID, "cancel") })
								}
								if r.Status == "delivered" {
									ui.Button("配送详情").OnClick(func() { a.selectSalesForDelivery(r.ID) })
								}
							})
						}
					}).Style(s.Height(260))
			})

			ui.Show(func() bool { return a.can("sales:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("配送登记（选择已确认订单，提交后自动出库）").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(func() string {
							id := a.salesSelected.Get()
							if id == 0 {
								return "未选择订单"
							}
							for _, o := range a.salesOrders.Get() {
								if o.ID == id {
									return "已选：" + o.OrderNo + "（" + salesStatusText(o.Status) + "）"
								}
							}
							return "订单不存在"
						}).Style(textSmall)
						ui.TextInput(a.sdQty).Placeholder("留空按订单数量").Label("配送 kg").Style(s.Width(120))
						ui.TextInput(a.sdDate).Placeholder("YYYY-MM-DD").Label("配送日期").Style(s.Width(130))
						ui.TextInput(a.sdDriver).Placeholder("配送人").Label("配送人").Style(s.Width(120))
						ui.PrimaryButton("确认配送").Disabled(func() bool { return a.busy.Get() || a.salesSelected.Get() == 0 }).OnClick(a.submitSalesDelivery)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(150)).Children(func() {
				ui.Text("配送记录").Style(textH2)
				ui.Table(a.salesDeliveries, func(r dto.SalesDeliveryDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "订单号"}, {Title: "数量"}, {Title: "时间"}, {Title: "配送人"}, {Title: "出库流水"}, {Title: "备注"}},
					func(r dto.SalesDeliveryDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.OrderNo)
						case 1:
							ui.Text(kgText(r.QuantityKg))
						case 2:
							ui.Text(r.DeliveredAt.Format("01-02 15:04"))
						case 3:
							ui.Text(r.Driver)
						case 4:
							ui.Text(func() string {
								if r.MovementID == nil {
									return "—"
								}
								return strconv.FormatInt(*r.MovementID, 10)
							})
						case 5:
							ui.Text(r.Note)
						}
					}).Style(s.Height(150))
			})
		})
	})
}

func (a *app) salesCustomerIDs() []string {
	ids := []string{""}
	for _, c := range a.salesCustomers.Get() {
		ids = append(ids, strconv.FormatInt(c.ID, 10))
	}
	return ids
}

func (a *app) salesCustomerName(id string) string {
	if id == "" {
		return "请选择客户"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, c := range a.salesCustomers.Get() {
		if c.ID == n {
			return c.Name
		}
	}
	return id
}

func (a *app) salesProduceBatchIDs() []string {
	ids := []string{""}
	for _, b := range a.invBatches.Get() {
		if b.Kind == "produce" {
			ids = append(ids, strconv.FormatInt(b.ID, 10))
		}
	}
	return ids
}

func (a *app) salesBatchName(id string) string {
	if id == "" {
		return "请选择农产品批次"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, b := range a.invBatches.Get() {
		if b.ID == n {
			return b.BatchCode + "（" + kgText(b.BalanceKg) + "kg）"
		}
	}
	return id
}

func (a *app) submitSalesCustomer() {
	if a.busy.Peek() {
		return
	}
	code, name := a.scCode.Peek(), a.scName.Peek()
	if code == "" || name == "" {
		a.setNotice("请填写客户编码与名称", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	_, err := a.client.CreateSalesCustomer(dto.CreateSalesCustomerRequest{
		CustomerCode: code, Name: name, Channel: a.scChannel.Peek(),
	}, fmt.Sprintf("sales-customer-%d", time.Now().UnixNano()))
	if err != nil {
		a.setNotice("新建客户失败："+err.Error(), true)
		return
	}
	a.scCode.Set("")
	a.scName.Set("")
	a.setNotice("客户已创建", false)
	a.reloadAsync()
}

func (a *app) submitSalesOrder() {
	if a.busy.Peek() {
		return
	}
	customerID, _ := strconv.ParseInt(a.soCustomer.Peek(), 10, 64)
	varietyID, _ := strconv.ParseInt(a.soVariety.Peek(), 10, 64)
	qty, e1 := strconv.ParseFloat(a.soQty.Peek(), 64)
	price, e2 := strconv.ParseFloat(a.soPrice.Peek(), 64)
	if customerID <= 0 || varietyID <= 0 || e1 != nil || qty <= 0 || e2 != nil || price < 0 {
		a.setNotice("请选择客户与品种，并填写有效数量、单价", true)
		return
	}
	req := dto.CreateSalesOrderRequest{
		CustomerID: customerID, VarietyID: varietyID, QuantityKg: qty, UnitPrice: price,
		OrderDate: a.soDate.Peek(),
	}
	if b, _ := strconv.ParseInt(a.soBatch.Peek(), 10, 64); b > 0 {
		req.InventoryBatchID = &b
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateSalesOrder(req, fmt.Sprintf("sales-order-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建销售订单失败："+err.Error(), true)
		return
	}
	a.soQty.Set("")
	a.soPrice.Set("")
	a.setNotice("销售订单已创建（草稿）", false)
	a.reloadAsync()
}

func (a *app) salesOrderAction(id int64, action string) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	out, err := a.client.SalesOrderAction(id, action)
	if err != nil {
		a.setNotice("订单操作失败："+err.Error(), true)
		return
	}
	a.setNotice("订单 "+out.OrderNo+" 已"+salesStatusText(out.Status), false)
	a.reloadAsync()
}

func (a *app) selectSalesForDelivery(id int64) {
	a.salesSelected.Set(id)
	for _, o := range a.salesOrders.Get() {
		if o.ID == id {
			a.sdQty.Set(kgText(o.QuantityKg))
			return
		}
	}
}

func (a *app) submitSalesDelivery() {
	if a.busy.Peek() {
		return
	}
	id := a.salesSelected.Peek()
	if id <= 0 {
		a.setNotice("请先选择配送订单", true)
		return
	}
	qty, err := strconv.ParseFloat(a.sdQty.Peek(), 64)
	if a.sdQty.Peek() != "" && (err != nil || qty <= 0) {
		a.setNotice("配送数量需为正数", true)
		return
	}
	req := dto.SalesDeliverRequest{QuantityKg: qty, DeliveredAt: a.sdDate.Peek(), Driver: a.sdDriver.Peek()}
	a.busy.Set(true)
	defer a.busy.Set(false)
	out, err := a.client.DeliverSalesOrder(id, req)
	if err != nil {
		a.setNotice("配送失败："+err.Error(), true)
		return
	}
	a.setNotice("订单 "+out.OrderNo+" 已配送，库存自动出库", false)
	a.salesSelected.Set(0)
	a.sdQty.Set("")
	a.reloadAsync()
}
