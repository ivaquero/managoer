package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

func diningFixture(perms ...string) *app {
	a := fixtureApp()
	a.perms.Set(append(a.perms.Peek(), perms...))
	rate := 0.4
	passRate := 0.5
	a.diningStats.Set(&dto.DiningStats{
		DishCount: 2, AvgCostRate: &rate, HygieneTotal: 2, HygienePass: 1, HygienePassRate: &passRate,
		HygieneOpenIssues: 1, PurchaseCountMonth: 1, PurchaseAmountMonth: 156.25,
		ReservationTotal: 2, ReservationActive: 1, ReservationUpcoming: 1, ReservationUpcomingPax: 4,
	})
	a.diningDishes.Set([]dto.DiningDishDTO{
		{ID: 1, Name: "酸辣土豆丝", Category: "热菜", Price: 18, Cost: 7.2, Margin: 10.8, CostRate: &rate, CreatedByName: "陈场长"},
		{ID: 2, Name: "玉米排骨汤", Category: "汤", Price: 28, Cost: 14, Margin: 14, CostRate: &rate, CreatedByName: "陈场长"},
	})
	a.dmDish.Set("1")
	a.dmDate.Set("2026-12-21")
	a.diningMenu.Set([]dto.DiningMenuEntryDTO{
		{ID: 1, MenuDate: "2026-12-21", Meal: "lunch", DishID: ptrInt64Local(1), DishName: "酸辣土豆丝", Price: 18, Cost: 7.2},
		{ID: 2, MenuDate: "2026-12-21", Meal: "dinner", DishName: "时蔬例汤", Price: 6, Cost: 0},
	})
	a.diningHygiene.Set([]dto.DiningHygieneDTO{
		{ID: 1, Area: "后厨", CheckedOn: "2026-12-21", Result: "fail", Issue: "操作台油污未清理", Rectified: false, CreatedByName: "陈场长"},
		{ID: 2, Area: "餐厅", CheckedOn: "2026-12-20", Result: "pass", CreatedByName: "陈场长"},
	})
	a.diningPurchases.Set([]dto.DiningPurchaseDTO{
		{ID: 1, ItemName: "食用油", Qty: 12.5, Unit: "L", UnitPrice: 12.5, Amount: 156.25, Supplier: "本地粮油", PurchasedOn: "2026-12-21", CreatedByName: "陈场长"},
	})
	a.diningReservations.Set([]dto.DiningReservationDTO{
		{ID: 1, CustomerName: "王先生", Phone: "7000-1234", PartySize: 4, ResDate: "2026-12-22", ResTime: "18:30", TableNo: "A3", Status: "booked", Deposit: 50, CreatedByName: "陈场长", CreatedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)},
		{ID: 2, CustomerName: "李女士", PartySize: 2, ResDate: "2026-12-21", ResTime: "12:00", TableNo: "B1", Status: "served", Deposit: 20, CreatedByName: "陈场长", CreatedAt: time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)},
	})
	return a
}

func TestDiningPageView(t *testing.T) {
	a := diningFixture("dining:view", "dining:manage")
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("餐饮休闲"); err != nil {
		t.Fatalf("click 餐饮休闲: %v", err)
	}
	for _, want := range []string{
		"餐饮休闲", "M13 · 菜单与成本、卫生检查、餐饮采购、预订（只留痕与汇总）",
		"菜品数", "平均成本率", "40.0%", "卫生合格率", "50.0%", "待整改 1 项", "本月采购金额", "156.25", "待履约预订",
		"菜品与成本", "酸辣土豆丝", "18.00", "10.80",
		"每日菜单", "2026-12-21 · 共 2 项", "午餐", "晚餐", "时蔬例汤", "查询菜单", "排入菜单",
	} {
		if !tt.HasText(want) {
			t.Fatalf("餐饮休闲页缺少文本 %q", want)
		}
	}
	tt.Scroll(ui.Point{X: 1020, Y: 300}, 0, 850)
	tt.Frame()
	for _, want := range []string{
		"卫生检查", "后厨", "操作台油污未清理", "待整改", "登记整改",
		"餐饮采购", "食用油", "本地粮油", "156.25",
		"预订", "王先生", "18:30", "A3", "已预订", "李女士", "已就餐", "新建预订",
	} {
		if !tt.HasText(want) {
			t.Fatalf("滚动后餐饮休闲页缺少文本 %q", want)
		}
	}
}

func TestDiningPageViewReadOnly(t *testing.T) {
	a := diningFixture("dining:view")
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("餐饮休闲"); err != nil {
		t.Fatalf("click 餐饮休闲: %v", err)
	}
	for _, want := range []string{"菜品与成本", "酸辣土豆丝", "每日菜单", "卫生检查", "餐饮采购", "预订"} {
		if !tt.HasText(want) {
			t.Fatalf("只读用户应可查看 %q", want)
		}
	}
	for _, hidden := range []string{"新增菜品", "排入菜单", "登记检查", "登记采购", "新建预订", "登记整改"} {
		if tt.HasText(hidden) {
			t.Fatalf("无 dining:manage 不应渲染 %q", hidden)
		}
	}
}
