package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

func ptrInt64Local(v int64) *int64     { return &v }
func ptrFloatLocal(v float64) *float64 { return &v }

// TestSnapshots 用 ui.NewTester 的无窗口渲染能力导出各页面截图，作为原型 Gate 的视觉留档。
// 运行：go test ./cmd/desktop -run TestSnapshots
func TestSnapshots(t *testing.T) {
	outDir := filepath.Join("..", "..", "docs", "snapshots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tt *ui.Tester) {
		tt.Frame()
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 登录页
	a := newApp("http://127.0.0.1:8080", true)
	tt := ui.NewTester(a.root, 1360, 860)
	save("01-login", tt)
	tt.Close()

	// 已登录各页
	b := fixtureApp()
	tb := ui.NewTester(b.root, 1360, 860)
	save("02-demands", tb)
	if err := tb.Click("地块与品种"); err != nil {
		t.Fatal(err)
	}
	save("03-plots", tb)
	if err := tb.Click("周滚动计划"); err != nil {
		t.Fatal(err)
	}
	save("04-plans", tb)
	if err := tb.Click("任务与执行"); err != nil {
		t.Fatal(err)
	}
	// 选中任务与执行记录，展示 M3 执行填报与操作区
	b.efTask.Set(3)
	b.efSelExec.Set(2)
	save("05-tasks", tb)
	if err := tb.Click("绩效看板"); err != nil {
		t.Fatal(err)
	}
	save("06-dashboard", tb)
	tb.Close()

	// M4 检查整改页：检查单列表 + 异常检查项关联的整改单
	d := fixtureApp()
	d.inspections.Set([]dto.InspectionDTO{
		{ID: 1, CheckDate: "2026-12-20", CheckType: "daily", Title: "A1 叶菜区日常检查",
			PlotName: "A1 叶菜一区", TargetUserName: "阿明", InspectorName: "小周",
			Status: "open", Note: "发现蚜虫虫害需限期防治", ItemCount: 5, FailCount: 1,
			RectTotal: 1, RectClosed: 0, RectOverdue: 0,
			Items: []dto.InspectionItemDTO{
				{ID: 1, Seq: 1, Name: "田间卫生与杂草", Result: "pass"},
				{ID: 2, Seq: 2, Name: "灌溉与排水", Result: "pass"},
				{ID: 3, Seq: 3, Name: "病虫害情况", Result: "fail", Remark: "空心菜叶片发现蚜虫", RectificationID: ptrInt64Local(1), RectificationStatus: "pending"},
				{ID: 4, Seq: 4, Name: "农事操作规范", Result: "pass"},
			}},
		{ID: 2, CheckDate: "2026-12-18", CheckType: "weekly", Title: "叶菜区周检（计划与记录）",
			PlotName: "A1 叶菜一区", InspectorName: "小周", Status: "closed",
			ItemCount: 5, FailCount: 1, RectTotal: 1, RectClosed: 1, RectOverdue: 0},
	})
	d.rectifications.Set([]dto.RectificationDTO{
		{ID: 1, InspectionID: 1, InspectionTitle: "A1 叶菜区日常检查", CheckType: "daily",
			CheckDate: "2026-12-20", ItemName: "病虫害情况", Title: "A1 空心菜蚜虫防治",
			Issue: "叶片有蚜虫，部分叶面发黄", Requirement: "3 日内完成生物药剂防治",
			Photos: []string{}, AssigneeID: 3, AssigneeName: "阿明", ReviewerID: 4,
			ReviewerName: "小周", DueDate: "2026-12-23", Status: "pending"},
	})
	td := ui.NewTester(d.root, 1360, 860)
	if err := td.Click("检查整改"); err != nil {
		t.Fatal(err)
	}
	save("08-inspection", td)
	td.Close()

	// 已发布且存在需求漂移的周计划页
	c := publishedFixtureApp()
	tc := ui.NewTester(c.root, 1360, 860)
	if err := tc.Click("周滚动计划"); err != nil {
		t.Fatal(err)
	}
	save("07-plan-published", tc)
	tc.Close()

	// 周复盘面板：已发布周的复盘草案 + 采收确认输入
	e := publishedFixtureApp()
	e.reviewDraft.Set(&dto.WeekReviewDraft{
		Week: "2026-W52", WeekStatus: "published", Version: 3,
		Supply: []dto.SupplyRow{
			{VarietyID: 1, VarietyName: "空心菜", DemandKg: 160, PlannedHarvestKg: 150, SupplyKg: 190, Status: "risk"},
			{VarietyID: 3, VarietyName: "上海青", DemandKg: 110, PlannedHarvestKg: 45, SupplyKg: 80, ShortageKg: 30, Status: "shortage"},
		},
		Harvests: []dto.ReviewHarvest{
			{PlanID: 1, PlotName: "A1 叶菜一区", VarietyName: "空心菜", ExpectedKg: 150, SuggestedKg: 150},
			{PlanID: 2, PlotName: "A2 叶菜二区", VarietyName: "上海青", ExpectedKg: 45, SuggestedKg: 45},
		},
		TasksTotal: 14, TasksDone: 8, TasksOverdue: 2, TaskOnTimeRate: 0.75, ExecRecordRate: 0.875,
		RectTotal: 2, RectClosed: 1, RectOverdue: 0, RectOnTimeRate: 1,
		Warnings: []string{"断档预警：上海青 缺口 30.0 kg"},
	})
	te := ui.NewTester(e.root, 1360, 860)
	if err := te.Click("周滚动计划"); err != nil {
		t.Fatal(err)
	}
	if err := te.Click("周复盘"); err != nil {
		t.Fatal(err)
	}
	save("09-week-review", te)
	te.Close()

	// P1 模块页面：M6 库存 / M8 加工 / M11 试种。
	f := fixtureApp()
	f.perms.Set(append(f.perms.Peek(), "inventory:view", "inventory:manage", "processing:view", "processing:manage", "trial:view", "trial:manage"))
	f.invBatches.Set([]dto.InventoryBatchDTO{
		{ID: 1, BatchCode: "B-260101-01", Kind: "produce", VarietyName: "小白菜", Source: "harvest", Unit: "kg", InKg: 100, OutKg: 20, LossKg: 8, BalanceKg: 72},
		{ID: 2, BatchCode: "B-251228-03", Kind: "input", Name: "生物农药", Source: "purchase", Unit: "kg", InKg: 50, BalanceKg: 50},
	})
	f.invMovements.Set([]dto.InventoryMovementDTO{
		{ID: 1, BatchID: 1, MovementType: "in", Quantity: 100, HappenedAt: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), RefType: "harvest", Note: "采收入库"},
		{ID: 2, BatchID: 1, MovementType: "loss", Quantity: 8, HappenedAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), RefType: "manual", Note: "运输损耗"},
		{ID: 3, BatchID: 1, MovementType: "out", Quantity: 20, HappenedAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), RefType: "sale", Note: "销售出库"},
	})
	f.procBatches.Set([]dto.ProcessingBatchDTO{
		{ID: 1, BatchCode: "P-260101-01", Title: "小白菜净菜加工", VarietyName: "小白菜", InputKg: 80, IssuedKg: 80, OutputKg: 60, YieldRate: 0.75, CheckResult: "passed", Cost: 120, ProducedOn: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)},
		{ID: 2, BatchCode: "P-251230-02", Title: "小白菜腌菜试制", VarietyName: "小白菜", InputKg: 12, IssuedKg: 12, OutputKg: 8, YieldRate: 0.6667, CheckResult: "failed", Cost: 45, ProducedOn: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)},
	})
	mid := int64(22)
	f.procIssues.Set([]dto.ProcessingIssueDTO{
		{ID: 1, BatchID: 1, SourceBatchID: 1, BatchCode: "B-260101-01", QuantityKg: 80, HappenedAt: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), MovementID: &mid, Note: "净菜加工领用"},
		{ID: 2, BatchID: 2, SourceBatchID: 1, BatchCode: "B-260101-01", QuantityKg: 12, HappenedAt: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), MovementID: nil, Note: "腌菜试制领用"},
	})
	f.trialBatches.Set([]dto.TrialBatchDTO{
		{ID: 1, TrialCode: "T-260101-01", Title: "韭菜试种", VarietyName: "韭菜", YieldKg: 320, Cost: 180, PestScore: 1, MarketScore: 4, ReplantValue: 4, Result: "success"},
		{ID: 2, TrialCode: "T-251215-02", Title: "葱香菜试种", VarietyName: "葱", YieldKg: 210, Cost: 150, PestScore: 2, MarketScore: 3, ReplantValue: 5, Result: "success"},
		{ID: 3, TrialCode: "T-251201-03", Title: "大田作物试种", VarietyName: "大田作物", YieldKg: 90, Cost: 200, PestScore: 5, MarketScore: 2, ReplantValue: 1, Result: "failed"},
		{ID: 4, TrialCode: "T-260120-04", Title: "柠檬盆栽试种", VarietyName: "柠檬", Cost: 60, Result: "pending"},
	})
	tf := ui.NewTester(f.root, 1360, 860)
	for _, tc := range []struct{ label, name string }{
		{"库存与采购", "10-inventory"}, {"加工管理", "11-processing"}, {"试种评估", "12-trial"},
	} {
		if err := tf.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		save(tc.name, tf)
	}
	tf.Close()

	// M7 销售与配送：客户、四种订单状态、配送记录与自动出库流水。
	g := fixtureApp()
	g.perms.Set(append(g.perms.Peek(), "sales:view", "sales:manage", "inventory:view"))
	g.salesCustomers.Set([]dto.SalesCustomerDTO{
		{ID: 1, CustomerCode: "C-001", Name: "市区白领客户", Contact: "陈女士", Channel: "retail"},
		{ID: 2, CustomerCode: "C-002", Name: "中心餐厅", Contact: "王经理", Channel: "restaurant"},
	})
	g.salesOrders.Set([]dto.SalesOrderDTO{
		{ID: 1, OrderNo: "SO-DEMO-001", CustomerID: 1, CustomerName: "市区白领客户", VarietyID: 1, VarietyName: "小白菜", BatchCode: "B-HARVEST-001", QuantityKg: 15, UnitPrice: 8, Amount: 120, OrderDate: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), Status: "confirmed", DemandID: ptrInt64Local(21)},
		{ID: 2, OrderNo: "SO-DEMO-002", CustomerID: 2, CustomerName: "中心餐厅", VarietyID: 1, VarietyName: "小白菜", QuantityKg: 8, UnitPrice: 6, Amount: 48, OrderDate: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), Status: "draft"},
		{ID: 3, OrderNo: "SO-DEMO-003", CustomerID: 1, CustomerName: "市区白领客户", VarietyID: 1, VarietyName: "小白菜", QuantityKg: 12, UnitPrice: 7, Amount: 84, OrderDate: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), Status: "delivered", DeliveredAt: ptrTimeLocal(time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC))},
		{ID: 4, OrderNo: "SO-DEMO-004", CustomerID: 2, CustomerName: "中心餐厅", VarietyID: 3, VarietyName: "上海青", QuantityKg: 5, UnitPrice: 5, Amount: 25, OrderDate: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), Status: "cancelled"},
	})
	g.salesDeliveries.Set([]dto.SalesDeliveryDTO{
		{ID: 1, OrderID: 3, OrderNo: "SO-DEMO-003", QuantityKg: 12, DeliveredAt: time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC), Driver: "小陈", MovementID: ptrInt64Local(9), Note: "市区配送"},
	})
	tg := ui.NewTester(g.root, 1360, 860)
	if err := tg.Click("销售与配送"); err != nil {
		t.Fatal(err)
	}
	save("13-sales", tg)
	tg.Close()

	// M9 知识与培训：SOP 发布状态、培训场次汇总、签到考试记录。
	h := fixtureApp()
	h.perms.Set(append(h.perms.Peek(), "training:view", "training:manage"))
	h.sopDocs.Set([]dto.SOPDocumentDTO{
		{ID: 1, DocCode: "SOP-001", Title: "叶菜采收与分级规范", Category: "采收作业", DocVersion: "v2", Status: "published", EffectiveOn: ptrTimeLocal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))},
		{ID: 2, DocCode: "SOP-002", Title: "加工间卫生操作卡", Category: "加工卫生", DocVersion: "v1", Status: "draft"},
	})
	h.trainSessions.Set([]dto.TrainingSessionDTO{
		{ID: 1, Title: "叶菜采收规范培训", SOPTitle: "叶菜采收与分级规范", TrainerName: "林主管", TrainedOn: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), DurationMin: 45, Attendees: 3, Present: 3, Passed: 2, AvgScore: ptrFloatLocal(77.3)},
		{ID: 2, Title: "加工卫生操作培训", SOPTitle: "加工间卫生操作卡", TrainerName: "何师傅", TrainedOn: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), DurationMin: 30, Attendees: 2, Present: 1, Passed: 1, AvgScore: ptrFloatLocal(85)},
	})
	h.trainAtts.Set([]dto.TrainingAttendanceDTO{
		{ID: 1, SessionID: 1, SessionTitle: "叶菜采收规范培训", UserID: 1, UserName: "阿明", Status: "present", Score: ptrFloatLocal(85), Note: "考核合格"},
		{ID: 2, SessionID: 1, SessionTitle: "叶菜采收规范培训", UserID: 2, UserName: "小周", Status: "present", Score: ptrFloatLocal(92), Note: "优秀"},
		{ID: 3, SessionID: 2, SessionTitle: "加工卫生操作培训", UserID: 1, UserName: "阿明", Status: "present", Score: ptrFloatLocal(55), Note: "需补训"},
		{ID: 4, SessionID: 2, SessionTitle: "加工卫生操作培训", UserID: 2, UserName: "小周", Status: "absent", Note: "请假"},
	})
	pr, pa := 0.8, 0.6667
	h.trainStats.Set(&dto.TrainingStats{SOPCount: 2, PublishedSOP: 1, SessionCount: 2, Attendees: 5, PresentRate: &pr, PassRate: &pa})
	th := ui.NewTester(h.root, 1360, 860)
	if err := th.Click("知识与培训"); err != nil {
		t.Fatal(err)
	}
	save("14-training", th)
	th.Close()
}

func ptrTimeLocal(t time.Time) *time.Time { return &t }
