package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"mancha/pkg/dto"
)

// TestM13DiningAgainstServer 验证 M13 餐饮休闲端到端契约：
// 菜品与成本率、每日菜单（引用菜品/自定义菜名/移除）、卫生检查与整改、采购金额、预订状态流转、汇总与 RBAC。
func TestM13DiningAgainstServer(t *testing.T) {
	base := os.Getenv("MANCHA_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "mancha123"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	proc, _ := mustLogin(t, base, "processor")
	worker, _ := mustLogin(t, base, "worker")
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	today := time.Now().Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	before, err := boss.DiningStats()
	if err != nil {
		t.Fatalf("读取餐饮汇总：%v", err)
	}

	// 菜品：毛利 = 售价 - 成本，成本率 = 成本 / 售价。
	dish, err := boss.CreateDiningDish(dto.CreateDiningDishRequest{
		Name: "测试菜品-" + suffix, Category: "热菜", Price: 20, Cost: 8,
	}, "ct-dining-dish-"+suffix)
	if err != nil {
		t.Fatalf("新增菜品：%v", err)
	}
	if dish.ID <= 0 || dish.Name != "测试菜品-"+suffix || dish.Category != "热菜" {
		t.Fatalf("菜品字段异常：%+v", dish)
	}
	if dish.Margin != 12 || dish.CostRate == nil || *dish.CostRate < 0.3999 || *dish.CostRate > 0.4001 {
		t.Fatalf("毛利/成本率异常：margin=%v cost_rate=%v", dish.Margin, dish.CostRate)
	}
	if dish.CreatedByName == "" {
		t.Fatal("菜品应记录创建人")
	}
	if _, err := boss.CreateDiningDish(dto.CreateDiningDishRequest{Name: "  ", Price: 10}, "ct-dining-dish-bad-"+suffix); err == nil {
		t.Fatal("空菜名应被拒绝")
	}
	if _, err := boss.CreateDiningDish(dto.CreateDiningDishRequest{Name: "负价菜", Price: -1}, "ct-dining-dish-neg-"+suffix); err == nil {
		t.Fatal("负售价应被拒绝")
	}
	if _, err := boss.CreateDiningDish(dto.CreateDiningDishRequest{Name: "默认分类菜", Price: 9, Cost: 3}, "ct-dining-dish-default-"+suffix); err != nil {
		t.Fatalf("新建默认分类菜失败：%v", err)
	}

	// 每日菜单：引用菜品默认沿用售价/成本，可覆盖售价；自定义菜名成本记 0；可移除。
	m1, err := boss.AddDiningMenu(dto.CreateDiningMenuRequest{MenuDate: today, Meal: "lunch", DishID: &dish.ID}, "ct-dining-menu-"+suffix+"-1")
	if err != nil {
		t.Fatalf("排入菜单（引用菜品）：%v", err)
	}
	if m1.DishID == nil || *m1.DishID != dish.ID || m1.DishName != dish.Name || m1.Price != 20 || m1.Cost != 8 || m1.Meal != "lunch" {
		t.Fatalf("菜单项字段异常：%+v", m1)
	}
	m2, err := boss.AddDiningMenu(dto.CreateDiningMenuRequest{MenuDate: today, Meal: "dinner", DishName: "时蔬例汤-" + suffix, Price: 5}, "ct-dining-menu-"+suffix+"-2")
	if err != nil {
		t.Fatalf("排入菜单（自定义菜名）：%v", err)
	}
	if m2.DishID != nil || m2.Price != 5 || m2.Cost != 0 || m2.DishName != "时蔬例汤-"+suffix {
		t.Fatalf("自定义菜单项异常：%+v", m2)
	}
	menu, err := boss.DiningMenu(today)
	if err != nil {
		t.Fatalf("查询当日菜单：%v", err)
	}
	hit1, hit2 := false, false
	for _, e := range menu {
		if e.ID == m1.ID {
			hit1 = true
		}
		if e.ID == m2.ID {
			hit2 = true
		}
	}
	if !hit1 || !hit2 {
		t.Fatalf("当日菜单缺少新排入项：dish=%v custom=%v", hit1, hit2)
	}
	// 午餐排在晚餐之前。
	if idxOfMenu(menu, m1.ID) > idxOfMenu(menu, m2.ID) {
		t.Fatal("菜单应按早/午/晚餐次排序")
	}
	if _, err := boss.AddDiningMenu(dto.CreateDiningMenuRequest{MenuDate: "2026-13-01", Meal: "lunch", DishName: "x"}, "ct-dining-menu-bad-"+suffix); err == nil {
		t.Fatal("非法菜单日期应被拒绝")
	}
	if _, err := boss.AddDiningMenu(dto.CreateDiningMenuRequest{Meal: "supper", DishName: "x"}, "ct-dining-menu-bad2-"+suffix); err == nil {
		t.Fatal("非法餐次应被拒绝")
	}
	if _, err := boss.AddDiningMenu(dto.CreateDiningMenuRequest{Meal: "lunch"}, "ct-dining-menu-bad3-"+suffix); err == nil {
		t.Fatal("既无菜品也无菜名应被拒绝")
	}
	afterRemove, err := boss.RemoveDiningMenu(m2.ID)
	if err != nil {
		t.Fatalf("移除菜单项：%v", err)
	}
	for _, e := range afterRemove {
		if e.ID == m2.ID {
			t.Fatal("移除后菜单仍包含该项")
		}
	}
	if _, err := boss.RemoveDiningMenu(m2.ID); err == nil {
		t.Fatal("重复移除应返回错误")
	}

	// 卫生检查：不合格必须写问题说明；整改后状态更新，重复整改 / 合格单整改被拒绝。
	if _, err := boss.CreateDiningHygiene(dto.CreateDiningHygieneRequest{Area: "后厨", Result: "fail"}, "ct-dining-hy-"+suffix+"-bad"); err == nil {
		t.Fatal("不合格但未写问题说明应被拒绝")
	}
	if _, err := boss.CreateDiningHygiene(dto.CreateDiningHygieneRequest{Area: "", Result: "pass"}, "ct-dining-hy-"+suffix+"-bad2"); err == nil {
		t.Fatal("空检查区域应被拒绝")
	}
	hy, err := boss.CreateDiningHygiene(dto.CreateDiningHygieneRequest{
		Area: "后厨", CheckedOn: today, Result: "fail", Issue: "地面油污未清理-" + suffix,
	}, "ct-dining-hy-"+suffix)
	if err != nil {
		t.Fatalf("登记不合格检查：%v", err)
	}
	if hy.Result != "fail" || hy.Rectified || hy.CheckedOn != today {
		t.Fatalf("卫生检查字段异常：%+v", hy)
	}
	mid, err := boss.DiningStats()
	if err != nil {
		t.Fatalf("登记后读取汇总：%v", err)
	}
	if mid.HygieneOpenIssues != before.HygieneOpenIssues+1 {
		t.Fatalf("未整改问题应 +1：%d -> %d", before.HygieneOpenIssues, mid.HygieneOpenIssues)
	}
	rectified, err := boss.RectifyDiningHygiene(hy.ID)
	if err != nil {
		t.Fatalf("登记整改：%v", err)
	}
	if !rectified.Rectified || rectified.RectifiedAt == nil {
		t.Fatalf("整改后状态异常：%+v", rectified)
	}
	if _, err := boss.RectifyDiningHygiene(hy.ID); err == nil {
		t.Fatal("重复整改应被拒绝")
	}
	passHy, err := boss.CreateDiningHygiene(dto.CreateDiningHygieneRequest{Area: "餐厅", Result: "pass"}, "ct-dining-hy-pass-"+suffix)
	if err != nil {
		t.Fatalf("登记合格检查：%v", err)
	}
	if _, err := boss.RectifyDiningHygiene(passHy.ID); err == nil {
		t.Fatal("合格检查不应允许整改")
	}

	// 采购：金额 = 数量 × 单价（两位小数）。
	pu, err := boss.CreateDiningPurchase(dto.CreateDiningPurchaseRequest{
		ItemName: "食用油-" + suffix, Qty: 2.5, Unit: "L", UnitPrice: 12.33, Supplier: "本地粮油", PurchasedOn: today,
	}, "ct-dining-pu-"+suffix)
	if err != nil {
		t.Fatalf("登记采购：%v", err)
	}
	if pu.Amount != 30.83 || pu.Unit != "L" || pu.PurchasedOn != today {
		t.Fatalf("采购字段异常：%+v", pu)
	}
	if _, err := boss.CreateDiningPurchase(dto.CreateDiningPurchaseRequest{ItemName: "x", Qty: 0, UnitPrice: 1}, "ct-dining-pu-bad-"+suffix); err == nil {
		t.Fatal("数量为 0 应被拒绝")
	}
	if _, err := boss.CreateDiningPurchase(dto.CreateDiningPurchaseRequest{ItemName: "x", Qty: 1, UnitPrice: -2}, "ct-dining-pu-bad2-"+suffix); err == nil {
		t.Fatal("负单价应被拒绝")
	}

	// 预订：状态 booked → confirmed → served；终态不可变更；预订可过滤。
	if _, err := boss.CreateDiningReservation(dto.CreateDiningReservationRequest{CustomerName: "测试客人", PartySize: 4, ResDate: tomorrow, ResTime: "25:00"}, "ct-dining-res-bad-"+suffix); err == nil {
		t.Fatal("非法时间格式应被拒绝")
	}
	if _, err := boss.CreateDiningReservation(dto.CreateDiningReservationRequest{CustomerName: "测试客人", PartySize: 0, ResDate: tomorrow}, "ct-dining-res-bad2-"+suffix); err == nil {
		t.Fatal("人数为 0 应被拒绝")
	}
	res, err := boss.CreateDiningReservation(dto.CreateDiningReservationRequest{
		CustomerName: "测试客人-" + suffix, Phone: "7000-0000", PartySize: 4,
		ResDate: tomorrow, ResTime: "18:30", TableNo: "A3", Deposit: 50,
	}, "ct-dining-res-"+suffix)
	if err != nil {
		t.Fatalf("新建预订：%v", err)
	}
	if res.Status != "booked" || res.PartySize != 4 || res.ResDate != tomorrow || res.ResTime != "18:30" {
		t.Fatalf("预订字段异常：%+v", res)
	}
	afterCreate, err := boss.DiningStats()
	if err != nil {
		t.Fatalf("新建预订后读取汇总：%v", err)
	}
	if afterCreate.ReservationActive != before.ReservationActive+1 {
		t.Fatalf("待履约预订应 +1：%d -> %d", before.ReservationActive, afterCreate.ReservationActive)
	}
	if _, err := boss.SetDiningReservationStatus(res.ID, "done"); err == nil {
		t.Fatal("非法预订状态应被拒绝")
	}
	conf, err := boss.SetDiningReservationStatus(res.ID, "confirmed")
	if err != nil || conf.Status != "confirmed" {
		t.Fatalf("确认预订失败：%v %+v", err, conf)
	}
	if _, err := boss.SetDiningReservationStatus(res.ID, "confirmed"); err == nil {
		t.Fatal("重复确认应被拒绝")
	}
	if _, err := boss.SetDiningReservationStatus(res.ID, "booked"); err == nil {
		t.Fatal("已确认预订不能退回已预订")
	}
	served, err := boss.SetDiningReservationStatus(res.ID, "served")
	if err != nil || served.Status != "served" {
		t.Fatalf("预订就餐失败：%v %+v", err, served)
	}
	if _, err := boss.SetDiningReservationStatus(res.ID, "cancelled"); err == nil {
		t.Fatal("已就餐预订不应允许取消")
	}
	res2, err := boss.CreateDiningReservation(dto.CreateDiningReservationRequest{CustomerName: "取消客人-" + suffix, PartySize: 2, ResDate: tomorrow}, "ct-dining-res2-"+suffix)
	if err != nil {
		t.Fatalf("新建第二笔预订：%v", err)
	}
	cancelled, err := boss.SetDiningReservationStatus(res2.ID, "cancelled")
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("取消预订失败：%v %+v", err, cancelled)
	}
	if _, err := boss.SetDiningReservationStatus(res2.ID, "confirmed"); err == nil {
		t.Fatal("已取消预订不应允许确认")
	}
	list, err := boss.DiningReservations(tomorrow, "cancelled")
	if err != nil {
		t.Fatalf("按日期+状态过滤预订：%v", err)
	}
	found := false
	for _, r := range list {
		if r.ID == res2.ID && r.Status == "cancelled" && r.ResDate == tomorrow {
			found = true
		}
	}
	if !found {
		t.Fatal("过滤结果缺少已取消预订")
	}
	if _, err := boss.DiningReservations("2026-13-01", ""); err == nil {
		t.Fatal("非法日期过滤应被拒绝")
	}

	// 汇总：采购金额增加、菜品数增加。
	after, err := boss.DiningStats()
	if err != nil {
		t.Fatalf("读取最终汇总：%v", err)
	}
	if after.DishCount < before.DishCount+2 {
		t.Fatalf("菜品数应至少 +2：%d -> %d", before.DishCount, after.DishCount)
	}
	if after.AvgCostRate == nil {
		t.Fatal("存在菜品时平均成本率不应为空")
	}
	if after.PurchaseAmountMonth < before.PurchaseAmountMonth+30.83-0.001 {
		t.Fatalf("本月采购金额应至少增加 30.83：%.2f -> %.2f", before.PurchaseAmountMonth, after.PurchaseAmountMonth)
	}

	// 角色：加工/餐饮可管理；分区责任人无 dining 权限。
	if _, err := proc.DiningStats(); err != nil {
		t.Fatalf("processor 应有 dining:view：%v", err)
	}
	if _, err := proc.DiningDishes(); err != nil {
		t.Fatalf("processor 应可查看菜品：%v", err)
	}
	if _, err := worker.DiningDishes(); err == nil {
		t.Fatal("worker 无 dining:view，应被拒绝")
	}
	if _, err := worker.DiningStats(); err == nil {
		t.Fatal("worker 无 dining:view，汇总应被拒绝")
	}
	if _, err := worker.CreateDiningDish(dto.CreateDiningDishRequest{Name: "越权菜", Price: 1}, "ct-dining-worker-"+suffix); err == nil {
		t.Fatal("worker 无 dining:manage，新建菜品应被拒绝")
	}
	if _, err := worker.CreateDiningReservation(dto.CreateDiningReservationRequest{CustomerName: "越权", PartySize: 1}, "ct-dining-worker-res-"+suffix); err == nil {
		t.Fatal("worker 无 dining:manage，新建预订应被拒绝")
	}
}

func idxOfMenu(list []dto.DiningMenuEntryDTO, id int64) int {
	for i, e := range list {
		if e.ID == id {
			return i
		}
	}
	return -1
}
