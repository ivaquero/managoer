package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

// ===== M6 库存与采购 =====

func (a *app) inventoryPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("库存与采购").Style(textTitle)
				ui.Text("采收/销售/加工统一出入库，损耗计入绩效").Style(textMuted)
			})

			ui.Show(func() bool { return a.can("inventory:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("新建库存批次").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.ibCode).Placeholder("如 B-260101-01").Label("批次号").Style(s.Width(160))
						ui.Select(a.ibKind, []string{"produce", "input"}).Label("类型").Style(s.Width(110))
						ui.SelectNamed(a.ibVariety, func() []string { return a.varietyIDs() }, a.varietyOptionName).Label("品种").Style(s.Width(150))
						ui.TextInput(a.ibName).Placeholder("农资名称（农资批次填写）").Label("名称").Style(s.Grow(1))
						ui.PrimaryButton("新建批次").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitInventoryBatch)
					})
					ui.Text("出入库登记（先选批次）").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.imBatch, func() []string { return a.inventoryBatchIDs() }, a.inventoryBatchName).Label("批次").Style(s.Width(220))
						ui.Select(a.imType, []string{"in", "out", "loss", "adjust"}).Label("类型").Style(s.Width(100))
						ui.TextInput(a.imQty).Placeholder("如 25.5").Label("数量 kg").Style(s.Width(110))
						ui.TextInput(a.imDate).Placeholder("YYYY-MM-DD").Label("日期").Style(s.Width(130))
						ui.PrimaryButton("登记流水").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitInventoryMovement)
					})
				})
			})

			card(s.Grow(1), s.MinHeight(160)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("库存批次").Style(textH2)
					ui.Text(func() string {
						list := a.invBatches.Get()
						return fmt.Sprintf("共 %d 批", len(list))
					}).Style(textMuted)
				})
				ui.Table(a.invBatches, func(r dto.InventoryBatchDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "批次号"}, {Title: "类型"}, {Title: "品种/名称"}, {Title: "来源"}, {Title: "入库"}, {Title: "出库"}, {Title: "损耗"}, {Title: "结存"}},
					func(r dto.InventoryBatchDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.BatchCode)
						case 1:
							ui.Text(r.Kind)
						case 2:
							ui.Text(func() string {
								if r.VarietyName != "" {
									return r.VarietyName
								}
								return r.Name
							})
						case 3:
							ui.Text(r.Source)
						case 4:
							ui.Text(kgText(r.InKg))
						case 5:
							ui.Text(kgText(r.OutKg))
						case 6:
							ui.Text(kgText(r.LossKg))
						case 7:
							ui.Text(kgText(r.BalanceKg))
						}
					}).Style(s.Height(180))
			})

			card(s.Grow(1), s.MinHeight(140)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("出入库流水").Style(textH2)
					ui.Text("选中批次后显示").Style(textMuted)
				})
				ui.Table(a.invMovements, func(r dto.InventoryMovementDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "日期"}, {Title: "类型"}, {Title: "数量"}, {Title: "来源"}, {Title: "备注"}},
					func(r dto.InventoryMovementDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.HappenedAt.Format("01-02"))
						case 1:
							ui.Text(r.MovementType)
						case 2:
							ui.Text(kgText(r.Quantity))
						case 3:
							ui.Text(r.RefType)
						case 4:
							ui.Text(r.Note)
						}
					}).Style(s.Height(140))
			})
		})
	})
}

func (a *app) inventoryBatchIDs() []string {
	ids := []string{""}
	for _, b := range a.invBatches.Get() {
		ids = append(ids, strconv.FormatInt(b.ID, 10))
	}
	return ids
}

func (a *app) inventoryBatchName(id string) string {
	if id == "" {
		return "请选择批次"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, b := range a.invBatches.Get() {
		if b.ID == n {
			return b.BatchCode
		}
	}
	return id
}

func (a *app) submitInventoryBatch() {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	req := dto.CreateInventoryBatchRequest{
		BatchCode: a.ibCode.Peek(), Kind: a.ibKind.Peek(), Source: "purchase",
		Name: a.ibName.Peek(),
	}
	if v := a.ibVariety.Peek(); v != "" {
		id, _ := strconv.ParseInt(v, 10, 64)
		if id > 0 {
			req.VarietyID = &id
		}
	}
	if _, err := a.client.CreateInventoryBatch(req, fmt.Sprintf("inv-batch-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建库存批次失败："+err.Error(), true)
		return
	}
	a.ibCode.Set("")
	a.ibName.Set("")
	a.setNotice("库存批次已创建", false)
	a.reloadAsync()
}

func (a *app) submitInventoryMovement() {
	if a.busy.Peek() {
		return
	}
	id, _ := strconv.ParseInt(a.imBatch.Peek(), 10, 64)
	if id <= 0 {
		a.setNotice("请先选择库存批次", true)
		return
	}
	qty, err := strconv.ParseFloat(a.imQty.Peek(), 64)
	if err != nil || qty <= 0 {
		a.setNotice("数量需为正数", true)
		return
	}
	req := dto.CreateInventoryMovementRequest{
		BatchID: id, MovementType: a.imType.Peek(), Quantity: qty,
		HappenedAt: a.imDate.Peek(), RefType: "manual",
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateInventoryMovement(req, fmt.Sprintf("inv-move-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("登记流水失败："+err.Error(), true)
		return
	}
	a.imQty.Set("")
	a.setNotice("出入库流水已登记", false)
	a.reloadAsync()
}

// ===== M8 加工管理 =====

func (a *app) processingPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("加工管理").Style(textTitle)
				ui.Text("领用库存、批次追溯、质检与成本").Style(textMuted)
			})
			ui.Show(func() bool { return a.can("processing:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("新建加工批次").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.pbCode).Placeholder("如 P-260101-01").Label("批次号").Style(s.Width(160))
						ui.TextInput(a.pbTitle).Placeholder("如 小白菜净菜加工").Label("名称").Style(s.Grow(1))
						ui.TextInput(a.pbInput).Placeholder("kg").Label("投入").Style(s.Width(90))
						ui.TextInput(a.pbOutput).Placeholder("kg").Label("产出").Style(s.Width(90))
						ui.PrimaryButton("新建").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitProcessingBatch)
					})
				})
			})
			ui.Show(func() bool { return a.can("processing:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("领用库存").Style(textH2)
					ui.Text("领用自动生成出库流水，投入量以领用累计为准").Style(textMuted)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SelectNamed(a.piBatch, func() []string { return a.processingBatchIDs() }, a.processingBatchOptionName).Label("加工批次").Style(s.Width(180))
						ui.SelectNamed(a.piSource, func() []string { return a.produceBatchIDs() }, a.inventoryBatchName).Label("来源批次").Style(s.Width(180))
						ui.TextInput(a.piQty).Placeholder("kg").Label("领用量").Style(s.Width(100))
						ui.PrimaryButton("领用").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitProcessingIssue)
					})
				})
			})
			card(s.Grow(1), s.MinHeight(220)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("加工批次").Style(textH2)
					ui.Text("质检合格批次计入质量合格率").Style(textMuted)
				})
				ui.Table(a.procBatches, func(r dto.ProcessingBatchDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "批次号"}, {Title: "名称"}, {Title: "投入"}, {Title: "已领用"}, {Title: "产出"}, {Title: "产出率"}, {Title: "质检"}, {Title: "成本"}, {Title: "操作"}},
					func(r dto.ProcessingBatchDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.BatchCode)
						case 1:
							ui.Text(r.Title)
						case 2:
							ui.Text(kgText(r.InputKg))
						case 3:
							ui.Text(kgText(r.IssuedKg))
						case 4:
							ui.Text(kgText(r.OutputKg))
						case 5:
							ui.Text(pctText(r.YieldRate))
						case 6:
							ui.Text(r.CheckResult)
						case 7:
							ui.Text(kgText(r.Cost))
						case 8:
							ui.Show(func() bool { return a.can("processing:manage") && r.CheckResult == "pending" }, func() {
								ui.Button("质检合格").OnClick(func() { a.decideProcessing(r.ID, "passed") })
								ui.Button("不合格").OnClick(func() { a.decideProcessing(r.ID, "failed") })
							})
						}
					}).Style(s.Height(260))
			})
			card(s.Grow(1), s.MinHeight(150)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("领用记录").Style(textH2)
					ui.Text("movement_id 指向自动生成的库存出库流水").Style(textMuted)
				})
				ui.Table(a.procIssues, func(r dto.ProcessingIssueDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "加工批次"}, {Title: "来源批次"}, {Title: "领用量"}, {Title: "日期"}, {Title: "流水ID"}, {Title: "备注"}},
					func(r dto.ProcessingIssueDTO, col int) {
						switch col {
						case 0:
							ui.Text(strconv.FormatInt(r.BatchID, 10))
						case 1:
							ui.Text(r.BatchCode)
						case 2:
							ui.Text(kgText(r.QuantityKg))
						case 3:
							ui.Text(r.HappenedAt.Format("2006-01-02"))
						case 4:
							if r.MovementID != nil {
								ui.Text(strconv.FormatInt(*r.MovementID, 10))
							} else {
								ui.Text("—")
							}
						case 5:
							ui.Text(r.Note)
						}
					}).Style(s.Height(180))
			})
		})
	})
}

func (a *app) submitProcessingBatch() {
	if a.busy.Peek() {
		return
	}
	input, e1 := strconv.ParseFloat(a.pbInput.Peek(), 64)
	output, e2 := strconv.ParseFloat(a.pbOutput.Peek(), 64)
	if e1 != nil || e2 != nil || input < 0 || output < 0 {
		a.setNotice("投入/产出需为非负数字", true)
		return
	}
	req := dto.CreateProcessingBatchRequest{
		BatchCode: a.pbCode.Peek(), Title: a.pbTitle.Peek(), InputKg: input, OutputKg: output,
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateProcessingBatch(req, fmt.Sprintf("proc-batch-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建加工批次失败："+err.Error(), true)
		return
	}
	a.pbCode.Set("")
	a.pbTitle.Set("")
	a.setNotice("加工批次已创建", false)
	a.reloadAsync()
}

func (a *app) processingBatchIDs() []string {
	ids := []string{""}
	for _, b := range a.procBatches.Get() {
		ids = append(ids, strconv.FormatInt(b.ID, 10))
	}
	return ids
}

func (a *app) processingBatchOptionName(id string) string {
	if id == "" {
		return "请选择加工批次"
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, b := range a.procBatches.Get() {
		if b.ID == n {
			return b.BatchCode
		}
	}
	return id
}

func (a *app) produceBatchIDs() []string {
	ids := []string{""}
	for _, b := range a.invBatches.Get() {
		if b.Kind == "produce" {
			ids = append(ids, strconv.FormatInt(b.ID, 10))
		}
	}
	return ids
}

func (a *app) submitProcessingIssue() {
	if a.busy.Peek() {
		return
	}
	batchID, _ := strconv.ParseInt(a.piBatch.Peek(), 10, 64)
	sourceID, _ := strconv.ParseInt(a.piSource.Peek(), 10, 64)
	if batchID <= 0 || sourceID <= 0 {
		a.setNotice("请选择加工批次与来源批次", true)
		return
	}
	qty, err := strconv.ParseFloat(a.piQty.Peek(), 64)
	if err != nil || qty <= 0 {
		a.setNotice("领用量需为正数", true)
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	_, err = a.client.IssueProcessingBatch(batchID, dto.CreateProcessingIssueRequest{
		SourceBatchID: sourceID, QuantityKg: qty, Note: "桌面端领用",
	}, fmt.Sprintf("proc-issue-%d", time.Now().UnixNano()))
	if err != nil {
		a.setNotice("加工领用失败："+err.Error(), true)
		return
	}
	a.piQty.Set("")
	a.setNotice("领用成功，已自动登记出库流水", false)
	a.reloadAsync()
}

func (a *app) decideProcessing(id int64, result string) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CheckProcessingBatch(id, dto.ProcessingCheckRequest{Result: result}); err != nil {
		a.setNotice("质检登记失败："+err.Error(), true)
		return
	}
	a.setNotice("质检结论已登记", false)
	a.reloadAsync()
}

// ===== M11 试种评估 =====

func (a *app) trialPage() {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("试种评估").Style(textTitle)
				ui.Text("结论进入推广决策，不自动替换第一梯队").Style(textMuted)
			})
			ui.Show(func() bool { return a.can("trial:manage") }, func() {
				card(s.Grow(1)).Children(func() {
					ui.Text("新建试种批次").Style(textH2)
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.tbCode).Placeholder("如 T-260101-01").Label("批次号").Style(s.Width(160))
						ui.TextInput(a.tbTitle).Placeholder("如 韭菜试种").Label("名称").Style(s.Grow(1))
						ui.SelectNamed(a.tbVariety, func() []string { return a.varietyIDs() }, a.varietyOptionName).Label("品种").Style(s.Width(150))
						ui.PrimaryButton("新建").Disabled(func() bool { return a.busy.Get() }).OnClick(a.submitTrialBatch)
					})
				})
			})
			card(s.Grow(1), s.MinHeight(260)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("试种批次").Style(textH2)
					ui.Text("成功/失败结论计入试种成功率").Style(textMuted)
				})
				ui.Table(a.trialBatches, func(r dto.TrialBatchDTO) int64 { return r.ID },
					[]ui.TableColumn{{Title: "批次号"}, {Title: "名称"}, {Title: "品种"}, {Title: "产量"}, {Title: "成本"}, {Title: "病虫害"}, {Title: "市场"}, {Title: "复种"}, {Title: "结论"}, {Title: "操作"}},
					func(r dto.TrialBatchDTO, col int) {
						switch col {
						case 0:
							ui.Text(r.TrialCode)
						case 1:
							ui.Text(r.Title)
						case 2:
							ui.Text(r.VarietyName)
						case 3:
							ui.Text(kgText(r.YieldKg))
						case 4:
							ui.Text(kgText(r.Cost))
						case 5:
							ui.Text(strconv.Itoa(r.PestScore))
						case 6:
							ui.Text(strconv.Itoa(r.MarketScore))
						case 7:
							ui.Text(strconv.Itoa(r.ReplantValue))
						case 8:
							ui.Text(trialResultLabel(r.Result))
						case 9:
							ui.Show(func() bool { return a.can("trial:manage") && r.Result == "pending" }, func() {
								ui.Button("成功").OnClick(func() { a.decideTrial(r.ID, "success") })
								ui.Button("失败").OnClick(func() { a.decideTrial(r.ID, "failed") })
							})
						}
					}).Style(s.Height(300))
			})
		})
	})
}

func trialResultLabel(v string) string {
	switch v {
	case "success":
		return "成功"
	case "failed":
		return "失败"
	default:
		return "待评估"
	}
}

func (a *app) submitTrialBatch() {
	if a.busy.Peek() {
		return
	}
	req := dto.CreateTrialBatchRequest{TrialCode: a.tbCode.Peek(), Title: a.tbTitle.Peek()}
	if v := a.tbVariety.Peek(); v != "" {
		id, _ := strconv.ParseInt(v, 10, 64)
		if id > 0 {
			req.VarietyID = &id
		}
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.CreateTrialBatch(req, fmt.Sprintf("trial-batch-%d", time.Now().UnixNano())); err != nil {
		a.setNotice("新建试种批次失败："+err.Error(), true)
		return
	}
	a.tbCode.Set("")
	a.tbTitle.Set("")
	a.setNotice("试种批次已创建", false)
	a.reloadAsync()
}

func (a *app) decideTrial(id int64, result string) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	defer a.busy.Set(false)
	if _, err := a.client.DecideTrialBatch(id, dto.TrialDecisionRequest{Result: result, Conclusion: "桌面端登记"}); err != nil {
		a.setNotice("试种评估失败："+err.Error(), true)
		return
	}
	a.setNotice("试种结论已登记", false)
	a.reloadAsync()
}
