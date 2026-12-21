package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"farm-platform/pkg/dto"
)

func int64Ptr(v int64) *int64 { return &v }

func fixtureSupply() []dto.SupplyRow {
	return []dto.SupplyRow{
		{VarietyID: 1, VarietyName: "空心菜", Category: "叶菜", Tier: "第一梯队",
			DemandKg: 160, SalesKg: 130, ProcessingKg: 30, SafetyStockKg: 40,
			PlannedHarvestKg: 150, SupplyKg: 190, ShortageKg: 0, Status: "risk", Flags: []string{}, LiveDemandKg: 160},
		{VarietyID: 3, VarietyName: "上海青", Category: "叶菜", Tier: "第一梯队",
			DemandKg: 110, SalesKg: 90, DiningKg: 20, SafetyStockKg: 35,
			PlannedHarvestKg: 45, SupplyKg: 80, ShortageKg: 30, Status: "shortage", Flags: []string{}, LiveDemandKg: 110},
		{VarietyID: 6, VarietyName: "茄子", Category: "茄果", Tier: "",
			DemandKg: 0, SafetyStockKg: 30, PlannedHarvestKg: 30, SupplyKg: 60, ShortageKg: 0,
			Status: "ok", Flags: []string{"no_demand"}, LiveDemandKg: 0},
	}
}

func fixturePlanRows() []dto.PlanRow {
	return []dto.PlanRow{
		{ID: 1, Week: "2026-W52", PlotID: 1, PlotName: "A1 叶菜一区", VarietyID: 1, VarietyName: "空心菜",
			Category: "叶菜", Tier: "第一梯队", AreaMu: 1.2, SowDate: "2026-12-01", TransplantDate: "2026-12-11",
			HarvestStart: "2026-12-20", HarvestEnd: "2026-12-26", HarvestWindow: "12-20 ~ 12-26",
			OwnerUserID: int64Ptr(3), OwnerName: "阿明", ExpectedHarvestKg: 150, Destination: "加工/餐饮", Version: 1},
		{ID: 3, Week: "2026-W52", PlotID: 2, PlotName: "A2 叶菜二区", VarietyID: 3, VarietyName: "上海青",
			Category: "叶菜", Tier: "第一梯队", AreaMu: 1.0, SowDate: "2026-12-01", TransplantDate: "2026-12-11",
			HarvestStart: "2026-12-20", HarvestEnd: "2026-12-26", HarvestWindow: "12-20 ~ 12-26",
			OwnerUserID: int64Ptr(3), OwnerName: "阿明", ExpectedHarvestKg: 45, Destination: "销售/配送", Version: 1},
	}
}

func fixtureApp() *app {
	a := newApp("http://127.0.0.1:8080", true)
	a.token.Set("test-token")
	a.userID.Set(1)
	a.userName.Set("陈场长")
	a.userRole.Set("boss")
	a.perms.Set([]string{"platform:read", "demand:view", "demand:manage", "plan:view", "plan:manage", "task:view", "task:create", "task:execute", "exec:view", "exec:create", "exec:manage", "inspect:view", "inspect:manage", "rect:view", "rect:manage", "rect:rectify", "rect:review", "rect:escalate", "dashboard:view", "audit:view"})
	a.demands.Set([]dto.DemandEntryDTO{
		{ID: 1, Week: "2026-W52", Source: "sales", SourceLabel: "销售", VarietyID: 1, VarietyName: "空心菜", Category: "叶菜", Tier: "第一梯队", QuantityKg: 130, Note: "市区叶菜周供", CreatedByName: "苏小莉"},
		{ID: 2, Week: "2026-W52", Source: "dining", SourceLabel: "餐饮", VarietyID: 3, VarietyName: "上海青", Category: "叶菜", Tier: "第一梯队", QuantityKg: 20, Note: "", CreatedByName: "陈场长"},
	})
	a.demandSummary.Set(&dto.DemandSummary{
		Week: "2026-W52", EntryCount: 2, TotalKg: 150,
		Items: []dto.DemandSummaryItem{
			{VarietyID: 1, VarietyName: "空心菜", Category: "叶菜", Tier: "第一梯队", SalesKg: 130, DemandKg: 130},
			{VarietyID: 3, VarietyName: "上海青", Category: "叶菜", Tier: "第一梯队", DiningKg: 20, DemandKg: 20},
		},
	})
	a.demandSummaryItems.Set([]dto.DemandSummaryItem{
		{VarietyID: 1, VarietyName: "空心菜", Category: "叶菜", Tier: "第一梯队", SalesKg: 130, DemandKg: 130},
		{VarietyID: 3, VarietyName: "上海青", Category: "叶菜", Tier: "第一梯队", DiningKg: 20, DemandKg: 20},
	})
	a.dfVariety.Set("1")
	a.plots.Set([]dto.Plot{
		{ID: 1, Name: "A1 叶菜一区", Zone: "A区", AreaMu: 2.5, OwnerName: "阿明"},
		{ID: 2, Name: "A2 叶菜二区", Zone: "A区", AreaMu: 2.0, OwnerName: "阿明"},
	})
	a.users.Set([]dto.User{
		{ID: 1, Username: "boss", DisplayName: "陈场长", Role: "boss"},
		{ID: 2, Username: "supervisor", DisplayName: "林主管", Role: "supervisor"},
		{ID: 3, Username: "worker", DisplayName: "阿明", Role: "worker"},
		{ID: 4, Username: "inspector", DisplayName: "小周", Role: "inspector"},
	})
	a.tfAssignee.Set("3")
	a.updatedAt.Set("16:58:00")
	a.varieties.Set([]dto.Variety{
		{ID: 1, Name: "空心菜", Category: "叶菜", Tier: "第一梯队", SafetyStockKg: 40, Unit: "kg"},
		{ID: 3, Name: "上海青", Category: "叶菜", Tier: "第一梯队", SafetyStockKg: 35, Unit: "kg"},
	})
	rows := fixturePlanRows()
	supply := fixtureSupply()
	a.plans.Set(rows)
	a.planSupply.Set(supply)
	a.planData.Set(&dto.WeeklyPlans{
		Week: "2026-W52", Status: "draft", Version: 2,
		DemandRef: dto.DemandRef{Mode: "live", HasDrift: false, Drift: []dto.DemandDrift{}},
		Supply:    supply, Rows: rows,
	})
	a.pfPlot.Set("1")
	a.pfVariety.Set("1")
	a.pfOwner.Set("3")
	a.pfArea.Set("1.0")
	a.pfExpected.Set("40")
	a.pfDest.Set("销售/配送")
	a.pfSow.Set("2026-12-01")
	a.pfTransplant.Set("2026-12-11")
	a.pfHS.Set("2026-12-21")
	a.pfHE.Set("2026-12-22")
	a.tasks.Set([]dto.TaskDTO{
		{ID: 1, Title: "采收空心菜（A1 地块）", TaskType: "采收", AssigneeID: 3, AssigneeName: "阿明", CheckerName: "林主管",
			DueDate: "2026-12-19", Status: "done", ExecutionCount: 1, LastExecutionDate: "2026-12-19", ExecutedKg: 150},
		{ID: 3, Title: "追肥上海青（A2 地块）", TaskType: "田管", AssigneeID: 3, AssigneeName: "阿明", CheckerName: "林主管",
			DueDate: "2026-12-20", Status: "pending", Overdue: true, Note: "断档风险品种", ExecutionCount: 1, LastExecutionDate: "2026-12-20"},
	})
	a.executions.Set([]dto.ExecutionRecordDTO{
		{ID: 1, TaskID: 1, TaskTitle: "采收空心菜（A1 地块）", TaskType: "采收", TaskStatus: "done",
			BatchCode: "SC-KXC-20261219-01", InputItems: "无", Photos: []string{}, WorkDate: "2026-12-19",
			QuantityKg: 150, RecordedBy: 3, RecordedByName: "阿明"},
		{ID: 2, TaskID: 3, TaskTitle: "追肥上海青（A2 地块）", TaskType: "田管", TaskStatus: "pending",
			BatchCode: "SC-20261220-3-01", InputItems: "复合肥 2kg", Photos: []string{"/uploads/demo.jpg"},
			WorkDate: "2026-12-20", QuantityKg: 0, RecordedBy: 3, RecordedByName: "阿明"},
	})
	a.inspections.Set([]dto.InspectionDTO{
		{ID: 1, CheckDate: "2026-12-20", CheckType: "daily", Title: "A1 叶菜区日常检查",
			PlotID: int64Ptr(1), PlotName: "A1 叶菜一区", TargetUserID: int64Ptr(3), TargetUserName: "阿明",
			InspectorID: 4, InspectorName: "小周", Status: "open", Note: "田间卫生整体良好，发现蚜虫虫害需限期防治",
			Photos: []string{"/uploads/demo.jpg"}, ItemCount: 5, FailCount: 1, RectTotal: 1, RectClosed: 0,
			Items: []dto.InspectionItemDTO{
				{ID: 1, Seq: 1, Name: "田间卫生与杂草", Result: "pass"},
				{ID: 2, Seq: 2, Name: "灌溉与排水", Result: "pass"},
				{ID: 3, Seq: 3, Name: "病虫害情况", Result: "fail", Remark: "空心菜叶片发现蚜虫，部分叶面发黄",
					RectificationID: int64Ptr(1), RectificationStatus: "pending"},
				{ID: 4, Seq: 4, Name: "农事操作规范", Result: "pass"},
				{ID: 5, Seq: 5, Name: "安全防护与工具", Result: "pass"},
			}},
		{ID: 2, CheckDate: "2026-12-19", CheckType: "weekly", Title: "叶菜区周检（计划与记录）",
			PlotID: int64Ptr(1), PlotName: "A1 叶菜一区", TargetUserID: int64Ptr(3), TargetUserName: "阿明",
			InspectorID: 4, InspectorName: "小周", Status: "closed", Note: "周计划执行正常，追肥投入品记录已补齐",
			Photos: []string{}, ItemCount: 5, FailCount: 1, RectTotal: 1, RectClosed: 1,
			Items: []dto.InspectionItemDTO{
				{ID: 6, Seq: 1, Name: "计划执行进度", Result: "pass"},
				{ID: 7, Seq: 2, Name: "分区责任落实", Result: "pass"},
				{ID: 8, Seq: 3, Name: "投入品与批次记录", Result: "fail", Remark: "追肥记录未填写投入品用量",
					RectificationID: int64Ptr(2), RectificationStatus: "closed"},
				{ID: 9, Seq: 4, Name: "执行记录完整性", Result: "pass"},
				{ID: 10, Seq: 5, Name: "整改落实复核", Result: "pass"},
			}},
		{ID: 3, CheckDate: "2026-12-21", CheckType: "daily", Title: "C1 茄子地块日检",
			PlotID: int64Ptr(2), PlotName: "A2 叶菜二区", TargetUserID: int64Ptr(3), TargetUserName: "阿明",
			InspectorID: 4, InspectorName: "小周", Status: "open", Note: "发现少量虫害，待下发整改",
			Photos: []string{}, ItemCount: 5, FailCount: 1, RectTotal: 0, RectClosed: 0,
			Items: []dto.InspectionItemDTO{
				{ID: 11, Seq: 1, Name: "田间卫生与杂草", Result: "pass"},
				{ID: 12, Seq: 2, Name: "灌溉与排水", Result: "pass"},
				{ID: 13, Seq: 3, Name: "病虫害情况", Result: "fail", Remark: "茄子叶片有红蜘蛛"},
				{ID: 14, Seq: 4, Name: "农事操作规范", Result: "pass"},
				{ID: 15, Seq: 5, Name: "安全防护与工具", Result: "pass"},
			}},
	})
	a.rectifications.Set([]dto.RectificationDTO{
		{ID: 1, InspectionID: 1, InspectionTitle: "A1 叶菜区日常检查", CheckType: "daily", CheckDate: "2026-12-20",
			ItemID: int64Ptr(3), ItemName: "病虫害情况", Title: "A1 空心菜蚜虫防治",
			Issue: "检查发现空心菜叶片有蚜虫，部分叶面发黄，存在扩散风险", Requirement: "3 日内完成生物药剂防治并复查虫口密度",
			Photos: []string{"/uploads/demo.jpg"}, AssigneeID: 3, AssigneeName: "阿明",
			ReviewerID: 4, ReviewerName: "小周", DueDate: "2026-12-23", Status: "pending",
			CreatedBy: int64Ptr(4), CreatedByName: "小周"},
		{ID: 2, InspectionID: 2, InspectionTitle: "叶菜区周检（计划与记录）", CheckType: "weekly", CheckDate: "2026-12-19",
			ItemID: int64Ptr(8), ItemName: "投入品与批次记录", Title: "补齐上海青追肥投入品记录",
			Issue: "周检发现追肥记录未填写投入品用量", Requirement: "补录复合肥用量并规范后续填报",
			Photos: []string{}, AssigneeID: 3, AssigneeName: "阿明",
			ReviewerID: 4, ReviewerName: "小周", DueDate: "2026-12-20", Status: "closed",
			RectifyNote: "已补录复合肥 2kg 并拍照留存", RectifyPhotos: []string{},
			RectifiedBy: int64Ptr(3), RectifiedByName: "阿明", ReviewedBy: int64Ptr(4), ReviewedByName: "小周",
			ReviewNote: "记录完整，同意销项", CreatedBy: int64Ptr(4), CreatedByName: "小周"},
		{ID: 3, InspectionID: 1, InspectionTitle: "A1 叶菜区日常检查", CheckType: "daily", CheckDate: "2026-12-20",
			ItemName: "", Title: "A1 灌溉沟清理", Issue: "排水沟堵塞", Requirement: "2 日内清理",
			Photos: []string{}, AssigneeID: 3, AssigneeName: "阿明",
			ReviewerID: 4, ReviewerName: "小周", DueDate: "2026-12-22", Status: "submitted",
			RectifyNote: "已清理排水沟", RectifyPhotos: []string{},
			RectifiedBy: int64Ptr(3), RectifiedByName: "阿明", CreatedBy: int64Ptr(4), CreatedByName: "小周"},
	})
	a.ifRectAssignee.Set("3")
	a.ifRectReviewer.Set("4")
	a.ifRectDue.Set("2026-12-23")
	a.dashboard.Set(&dto.DashboardSummary{
		Week: "2026-W52", LeafSupplyRate: 0.75, LeafItems: 4, LeafMet: 3, ShortageCount: 1,
		TaskOnTimeRate: 0.5, TasksTotal: 7, TasksDone: 2, TasksOverdue: 2, ExecRecordRate: 1,
		RectOnTimeRate: 1, RectTotal: 3, RectClosed: 1, RectOpen: 2, RectSubmitted: 1, RectOverdue: 0,
		LossRate: ptrFloatLocal(0.08), QualityPassRate: ptrFloatLocal(0.5), TrialSuccessRate: ptrFloatLocal(0.667),
		Warnings: []string{
			"断档预警：上海青 缺口 30.0 kg",
			"供应偏紧：空心菜 安全库存将被消耗",
			"待复查整改 1 项",
		},
	})
	a.breakdown.Set(&dto.PerformanceBreakdown{
		Week: "2026-W52",
		ByUser: []dto.PerformanceDetail{
			{DimID: 3, DimName: "阿明", TasksTotal: 5, TasksDone: 2, TasksOverdue: 1, TaskOnTimeRate: 0.5, ExecRecordRate: 1, ExecKg: 180, RectTotal: 2, RectClosed: 1, RectOnTimeRate: 1},
			{DimID: 2, DimName: "林主管", TasksTotal: 2, TasksDone: 0, TaskOnTimeRate: 0, ExecRecordRate: 0},
		},
		ByPlot: []dto.PerformanceDetail{
			{DimID: 1, DimName: "A1 叶菜一区", TasksTotal: 2, TasksDone: 1, TaskOnTimeRate: 1, ExecRecordRate: 1, ExecKg: 150},
			{DimID: 3, DimName: "B1 瓜果区", TasksTotal: 1, TasksDone: 0, TaskOnTimeRate: 0},
		},
		ByVariety: []dto.PerformanceDetail{
			{DimID: 1, DimName: "空心菜", TasksTotal: 2, TasksDone: 1, ExecKg: 150, DemandKg: ptrF(130), SupplyKg: ptrF(150), ShortageKg: ptrF(0), SupplyStatus: "risk"},
			{DimID: 3, DimName: "上海青", TasksTotal: 1, TasksDone: 0, DemandKg: ptrF(50), SupplyKg: ptrF(20), ShortageKg: ptrF(30), SupplyStatus: "shortage"},
		},
	})
	a.perfByUser.Set(a.breakdown.Peek().ByUser)
	a.perfByPlot.Set(a.breakdown.Peek().ByPlot)
	a.perfByVariety.Set(a.breakdown.Peek().ByVariety)
	return a
}

func ptrF(v float64) *float64 { return &v }

func TestLoginViewValidation(t *testing.T) {
	a := newApp("http://127.0.0.1:8080", true)
	tt := ui.NewTester(a.root, 1360, 860)
	if !tt.HasText("萨尔瓦多农场管理平台") {
		t.Fatalf("登录页缺少标题，texts=%v", tt.Texts())
	}
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click 登录: %v", err)
	}
	if !tt.HasText("请输入用户名和密码") {
		t.Fatalf("空表单未提示校验错误，texts=%v", tt.Texts())
	}
}

func TestPagesRenderAndNavigate(t *testing.T) {
	a := fixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)

	// 默认页：需求与汇总（M1）
	for _, want := range []string{"需求与汇总", "录入需求", "周需求汇总（按品种）", "合计 150.0 kg · 2 条需求", "130.0", "苏小莉"} {
		if !tt.HasText(want) {
			t.Fatalf("需求页缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}

	// 地块与品种
	if err := tt.Click("地块与品种"); err != nil {
		t.Fatalf("click 地块与品种: %v", err)
	}
	if !tt.HasText("A1 叶菜一区") || !tt.HasText("第一梯队") {
		t.Fatalf("地块/品种页未渲染数据，texts=%v", tt.Texts())
	}

	// 周计划（草稿态：实时引用 M1、供需对比、计划行可编辑）
	if err := tt.Click("周滚动计划"); err != nil {
		t.Fatalf("click 周滚动计划: %v", err)
	}
	for _, want := range []string{
		"2026-W52 · 草稿 · 断档 1 · 偏紧 1",
		"草稿态 · 需求实时引用 M1 汇总",
		"品种供需对比（周 × 品种）",
		"需求来源：M1 实时汇总",
		"上海青", "断档", "30.0", "无需求",
		"计划行明细", "新增计划行", "保存计划行", "发布计划",
		"M1 周需求 160.0 kg",
	} {
		if !tt.HasText(want) {
			t.Fatalf("周计划页缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
	// 草稿态点击“发布计划”出现发布确认
	if err := tt.Click("发布计划"); err != nil {
		t.Fatalf("click 发布计划: %v", err)
	}
	if !tt.HasText("发布确认") || !tt.HasText("确认发布") {
		t.Fatalf("未出现发布确认，texts=%v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}

	// 任务与执行
	if err := tt.Click("任务与执行"); err != nil {
		t.Fatalf("click 任务与执行: %v", err)
	}
	if !tt.HasText("新建任务单") || !tt.HasText("追肥上海青（A2 地块）") || !tt.HasText("逾期") {
		t.Fatalf("任务页内容缺失，texts=%v", tt.Texts())
	}
	// 表单校验：标题为空时点创建
	if err := tt.Click("创建任务"); err != nil {
		t.Fatalf("click 创建任务: %v", err)
	}
	if !tt.HasText("请填写任务标题") {
		t.Fatalf("任务表单未做必填校验，texts=%v", tt.Texts())
	}

	// 绩效看板
	if err := tt.Click("绩效看板"); err != nil {
		t.Fatalf("click 绩效看板: %v", err)
	}
	for _, want := range []string{"叶菜周供应达成率", "75%", "断档次数", "断档预警：上海青 缺口 30.0 kg", "损耗率", "P1 接入", "无需求品种不计入分母"} {
		if !tt.HasText(want) {
			t.Fatalf("看板缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}

	// 退出登录回到登录页
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("click 退出登录: %v", err)
	}
	if !tt.HasText("演示账号：boss 场长 / supervisor 生产主管 / worker 分区责任人 / inspector 检查员") {
		t.Fatalf("退出登录后未回到登录页，texts=%v", tt.Texts())
	}
}

func TestDemandFormValidation(t *testing.T) {
	a := fixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()

	// 品种已选，数量为空 → 提示数字校验
	if err := tt.Click("添加需求"); err != nil {
		t.Fatalf("click 添加需求: %v", err)
	}
	if !tt.HasText("需求数量需为大于 0 的数字（kg）") {
		t.Fatalf("数量为空未校验，texts=%v", tt.Texts())
	}

	// 非数字数量
	a.dfQty.Set("abc")
	if err := tt.Click("添加需求"); err != nil {
		t.Fatalf("click 添加需求: %v", err)
	}
	if !tt.HasText("需求数量需为大于 0 的数字（kg）") {
		t.Fatalf("非法数量未校验，texts=%v", tt.Texts())
	}

	// 合法数量但离线模式 → 离线提示
	a.dfQty.Set("25")
	if err := tt.Click("添加需求"); err != nil {
		t.Fatalf("click 添加需求: %v", err)
	}
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("离线交互未给出提示，texts=%v", tt.Texts())
	}

	// 未选品种
	a.dfVariety.Set("")
	if err := tt.Click("添加需求"); err != nil {
		t.Fatalf("click 添加需求: %v", err)
	}
	if !tt.HasText("请选择需求品种") {
		t.Fatalf("未选品种未校验，texts=%v", tt.Texts())
	}
}

func TestDemandReadOnlyRole(t *testing.T) {
	a := fixtureApp()
	a.perms.Set([]string{"platform:read", "demand:view", "task:view", "dashboard:view"})
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if !tt.HasText("当前角色仅可查看需求与汇总，无录入/删除权限") {
		t.Fatalf("只读角色应看到无权限说明，texts=%v", tt.Texts())
	}
	// 表格操作列不应出现删除按钮
	foundDelete := false
	for _, txt := range tt.Texts() {
		if txt == "删除" {
			foundDelete = true
		}
	}
	if foundDelete {
		t.Fatalf("只读角色不应看到删除按钮")
	}
	if err := tt.Click("任务与执行"); err != nil {
		t.Fatalf("click 任务与执行: %v", err)
	}
	if !tt.HasText("当前角色无创建任务权限，仅可查看任务列表") {
		t.Fatalf("只读角色任务页应隐藏创建表单，texts=%v", tt.Texts())
	}
}

// publishedFixtureApp 构造一个已发布且存在需求漂移的周计划视图夹具。
func publishedFixtureApp() *app {
	a := fixtureApp()
	supply := fixtureSupply()
	supply[0].Flags = []string{"drift"}
	supply[0].LiveDemandKg = 185
	captured := time.Date(2026, 12, 21, 17, 30, 0, 0, time.Local)
	wp := dto.WeeklyPlans{
		Week: "2026-W52", Status: "published", Version: 3,
		DemandRef: dto.DemandRef{
			Mode: "snapshot", CapturedAt: &captured, HasDrift: true,
			Drift: []dto.DemandDrift{
				{VarietyID: 1, VarietyName: "空心菜", SnapshotKg: 160, LiveKg: 185, DeltaKg: 25},
			},
		},
		Supply: supply, Rows: fixturePlanRows(),
	}
	a.planData.Set(&wp)
	a.planSupply.Set(supply)
	return a
}

func TestPlanPublishedDriftView(t *testing.T) {
	a := publishedFixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("周滚动计划"); err != nil {
		t.Fatalf("click 周滚动计划: %v", err)
	}
	for _, want := range []string{
		"2026-W52 · 已发布 · 断档 1 · 偏紧 1",
		"已发布 · 需求冻结于 12-21 17:30",
		"M1 需求已变化：空心菜 +25.0 kg（仅提示，不自动改写快照）",
		"需求来源：发布快照",
		"需求变化 +25.0",
		"刷新需求快照", "撤回发布",
		"该周计划已发布，计划行只读",
		"160.0",
	} {
		if !tt.HasText(want) {
			t.Fatalf("已发布周计划页缺少文本 %q，texts=%v", want, tt.Texts())
		}
	}
	for _, txt := range tt.Texts() {
		if txt == "新增计划行" || txt == "保存计划行" || txt == "发布计划" {
			t.Fatalf("已发布周不应出现 %q", txt)
		}
	}
}

func TestPlanFormValidationAndEditHint(t *testing.T) {
	a := fixtureApp()
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("周滚动计划"); err != nil {
		t.Fatalf("click 周滚动计划: %v", err)
	}
	a.pfExpected.Set("abc")
	if err := tt.Click("保存计划行"); err != nil {
		t.Fatalf("click 保存计划行: %v", err)
	}
	if !tt.HasText("预计可采收量需为大于 0 的数字（kg）") {
		t.Fatalf("非法预计可采收量未校验，texts=%v", tt.Texts())
	}
	a.pfExpected.Set("45")
	if err := tt.Click("保存计划行"); err != nil {
		t.Fatalf("click 保存计划行: %v", err)
	}
	if !tt.HasText("离线模式：未发送请求") {
		t.Fatalf("离线提交未提示，texts=%v", tt.Texts())
	}
	// 日期顺序校验
	a.pfHS.Set("2026-12-25")
	a.pfHE.Set("2026-12-20")
	if err := tt.Click("保存计划行"); err != nil {
		t.Fatalf("click 保存计划行: %v", err)
	}
	if !tt.HasText("日期顺序应为 播种 ≤ 定植 < 采收开始 ≤ 采收结束") {
		t.Fatalf("日期顺序未校验，texts=%v", tt.Texts())
	}
	// 编辑态：已排产应扣除本行原值，缺口实时重算
	rows := fixturePlanRows()
	a.pfHS.Set("2026-12-21")
	a.pfHE.Set("2026-12-22")
	a.editPlanRow(rows[0])
	if !tt.HasText("编辑计划行 #1") {
		t.Fatalf("未进入编辑态，texts=%v", tt.Texts())
	}
	if !tt.HasText("M1 周需求 160.0 kg；该品种已排产 0.0 kg；本行 +150.0 kg → 发布后缺口 0.0 kg") {
		t.Fatalf("编辑态缺口提示不正确，texts=%v", tt.Texts())
	}
	// 修改预计可采收量后缺口实时重算（160 - (0 + 100 + 40) = 20）
	a.pfExpected.Set("100")
	if !tt.HasText("M1 周需求 160.0 kg；该品种已排产 0.0 kg；本行 +100.0 kg → 发布后缺口 20.0 kg") {
		t.Fatalf("编辑态修改可采收量后缺口未实时重算，texts=%v", tt.Texts())
	}
}

func TestPlanReadOnlyRole(t *testing.T) {
	a := fixtureApp()
	a.perms.Set([]string{"platform:read", "demand:view", "plan:view", "task:view", "dashboard:view"})
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("周滚动计划"); err != nil {
		t.Fatalf("click 周滚动计划: %v", err)
	}
	if !tt.HasText("当前角色仅可查看周计划与供需对比") {
		t.Fatalf("只读角色应看到周计划只读说明，texts=%v", tt.Texts())
	}
	for _, txt := range tt.Texts() {
		if txt == "保存计划行" || txt == "发布计划" || txt == "新增计划行" {
			t.Fatalf("只读角色不应看到 %q", txt)
		}
	}
}
