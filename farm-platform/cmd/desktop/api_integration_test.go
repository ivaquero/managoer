package main

import (
	"context"
	"os"
	"testing"
	"time"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/sse"
)

func findSupply(wp dto.WeeklyPlans, vid int64) dto.SupplyRow {
	for _, r := range wp.Supply {
		if r.VarietyID == vid {
			return r
		}
	}
	return dto.SupplyRow{}
}

// TestAPIClientAgainstRunningServer 验证桌面端 apiClient 与真实后端的契约。
// 需要先启动 cmd/server；未启动时跳过。
func TestAPIClientAgainstRunningServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	cl := newAPIClient(base)
	login, err := cl.Login("supervisor", "farm123456")
	if err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	if login.Token == "" || login.User.Role != "supervisor" {
		t.Fatalf("登录返回异常：%+v", login.User)
	}
	cl = cl.withToken(login.Token)

	plots, err := cl.Plots()
	if err != nil || len(plots) == 0 {
		t.Fatalf("plots: %v len=%d", err, len(plots))
	}
	varieties, err := cl.Varieties()
	if err != nil || len(varieties) == 0 {
		t.Fatalf("varieties: %v len=%d", err, len(varieties))
	}
	users, err := cl.Users()
	if err != nil || len(users) == 0 {
		t.Fatalf("users: %v len=%d", err, len(users))
	}
	week := isoWeek(time.Now())
	plans, err := cl.Plans(week)
	if err != nil || plans.Week != week || len(plans.Rows) == 0 {
		t.Fatalf("plans: %v week=%s len=%d", err, plans.Week, len(plans.Rows))
	}

	// SSE：连接后应在短时间内收到 hello 并处于已连接状态
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	gotStatus := make(chan bool, 4)
	gotEvent := make(chan sse.Event, 4)
	go cl.streamEvents(ctx, "warning,task,rectification",
		func(ok bool) {
			select {
			case gotStatus <- ok:
			default:
			}
		},
		func(ev sse.Event) {
			select {
			case gotEvent <- ev:
			default:
			}
		})

	select {
	case ok := <-gotStatus:
		if !ok {
			t.Fatalf("SSE 未建立连接")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("SSE 连接超时")
	}

	// 幂等创建任务：相同 Idempotency-Key 重放返回同一任务
	due := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	req := dto.CreateTaskRequest{Title: "契约测试任务（客户端）", TaskType: "田管", AssigneeID: users[0].ID, DueDate: due}
	key := "api-it-" + time.Now().Format("150405.000")
	first, err := cl.CreateTask(req, key)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	second, err := cl.CreateTask(req, key)
	if err != nil {
		t.Fatalf("replay task: %v", err)
	}
	if first.ID == 0 || first.ID != second.ID {
		t.Fatalf("幂等失效：first=%d second=%d", first.ID, second.ID)
	}

	select {
	case ev := <-gotEvent:
		if ev.Topic != "task" || ev.Type != "task.created" {
			t.Fatalf("收到意外事件：%+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("未收到 task.created SSE 事件")
	}

	sum, err := cl.Summary(week)
	if err != nil || sum.Week != week {
		t.Fatalf("summary: %v week=%s", err, sum.Week)
	}
	if sum.TasksTotal == 0 || sum.LeafItems == 0 {
		t.Fatalf("看板汇总为空：%+v", sum)
	}
	tasks, err := cl.Tasks(week)
	if err != nil || len(tasks) == 0 {
		t.Fatalf("tasks(week): %v len=%d", err, len(tasks))
	}

	// M1 需求：创建 → 汇总增加 → 删除 → 汇总还原；不直接改写周计划
	sum0, err := cl.DemandSummary(week)
	if err != nil {
		t.Fatalf("demand summary: %v", err)
	}
	vid := varieties[0].ID
	if len(sum0.Items) > 0 {
		vid = sum0.Items[0].VarietyID
	}
	entries0, err := cl.Demands(week)
	if err != nil {
		t.Fatalf("demands: %v", err)
	}
	createdDemand, err := cl.CreateDemand(dto.CreateDemandRequest{
		Week: week, Source: "sales", VarietyID: vid, QuantityKg: 12.5, Note: "契约测试需求",
	})
	if err != nil {
		t.Fatalf("create demand: %v", err)
	}
	if createdDemand.ID == 0 || createdDemand.SourceLabel != "销售" || createdDemand.QuantityKg != 12.5 {
		t.Fatalf("创建需求返回异常：%+v", createdDemand)
	}
	sum1, err := cl.DemandSummary(week)
	if err != nil {
		t.Fatalf("demand summary after create: %v", err)
	}
	if sum1.TotalKg != sum0.TotalKg+12.5 || sum1.EntryCount != len(entries0)+1 {
		t.Fatalf("汇总未随录入更新：before=%v/%d after=%v/%d", sum0.TotalKg, len(entries0), sum1.TotalKg, sum1.EntryCount)
	}
	// 周计划：已发布周读快照不变，M1 写入体现为需求漂移提示；M1 不直接改写计划行
	plansAfter, err := cl.Plans(week)
	if err != nil {
		t.Fatalf("plans after demand: %v", err)
	}
	if len(plansAfter.Rows) != len(plans.Rows) {
		t.Fatalf("计划行数被需求录入改变")
	}
	var beforeSup, afterSup dto.SupplyRow
	for i := range plans.Rows {
		if plansAfter.Rows[i].ID != plans.Rows[i].ID {
			t.Fatalf("需求录入不应改写周计划行：#%d -> #%d", plans.Rows[i].ID, plansAfter.Rows[i].ID)
		}
	}
	beforeSup = findSupply(plans, vid)
	afterSup = findSupply(plansAfter, vid)
	if plans.Status == "published" {
		if afterSup.DemandKg != beforeSup.DemandKg {
			t.Fatalf("发布快照不应被 M1 改写：demand %v -> %v", beforeSup.DemandKg, afterSup.DemandKg)
		}
		if !plansAfter.DemandRef.HasDrift || afterSup.LiveDemandKg != beforeSup.LiveDemandKg+12.5 {
			t.Fatalf("漂移检测异常：has_drift=%v live %v -> %v", plansAfter.DemandRef.HasDrift, beforeSup.LiveDemandKg, afterSup.LiveDemandKg)
		}
	} else if afterSup.DemandKg != beforeSup.DemandKg+12.5 {
		t.Fatalf("草稿周需求应实时跟随 M1：demand %v -> %v", beforeSup.DemandKg, afterSup.DemandKg)
	}
	if err := cl.DeleteDemand(createdDemand.ID); err != nil {
		t.Fatalf("delete demand: %v", err)
	}
	sum2, err := cl.DemandSummary(week)
	if err != nil {
		t.Fatalf("demand summary after delete: %v", err)
	}
	if sum2.TotalKg != sum0.TotalKg || sum2.EntryCount != len(entries0) {
		t.Fatalf("软删除后汇总未还原：%v/%d -> %v/%d", sum0.TotalKg, len(entries0), sum2.TotalKg, sum2.EntryCount)
	}
	plansFinal, err := cl.Plans(week)
	if err != nil {
		t.Fatalf("plans after demand delete: %v", err)
	}
	if plans.Status == "published" {
		finalSup := findSupply(plansFinal, vid)
		if finalSup.LiveDemandKg != beforeSup.LiveDemandKg || plansFinal.DemandRef.HasDrift != plans.DemandRef.HasDrift {
			t.Fatalf("删除需求后漂移未还原：live %v -> %v has_drift %v -> %v",
				beforeSup.LiveDemandKg, finalSup.LiveDemandKg, plans.DemandRef.HasDrift, plansFinal.DemandRef.HasDrift)
		}
	}

	// 只读角色（worker）不能录入需求
	workerLogin, err := newAPIClient(base).Login("worker", "farm123456")
	if err != nil {
		t.Fatalf("worker login: %v", err)
	}
	_, err = newAPIClient(base).withToken(workerLogin.Token).CreateDemand(dto.CreateDemandRequest{
		Week: week, Source: "sales", VarietyID: vid, QuantityKg: 5,
	})
	if err == nil {
		t.Fatalf("worker 不应有需求录入权限")
	}
	_, err = newAPIClient(base).withToken(workerLogin.Token).PublishPlanWeek(week, 1, "")
	if err == nil {
		t.Fatalf("worker 不应有周计划发布权限")
	}
}

// TestM2PlanLifecycleAgainstServer 验证桌面端 M2 客户端契约：计划行 CRUD、供需聚合、发布/撤回、幂等任务与 409。
func TestM2PlanLifecycleAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	cl := newAPIClient(base)
	login, err := cl.Login("supervisor", "farm123456")
	if err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	cl = cl.withToken(login.Token)

	plots, err := cl.Plots()
	if err != nil || len(plots) == 0 {
		t.Fatalf("plots: %v len=%d", err, len(plots))
	}
	varieties, err := cl.Varieties()
	if err != nil || len(varieties) == 0 {
		t.Fatalf("varieties: %v len=%d", err, len(varieties))
	}
	users, err := cl.Users()
	if err != nil || len(users) == 0 {
		t.Fatalf("users: %v len=%d", err, len(users))
	}
	ownerID := users[0].ID
	for _, u := range users {
		if u.Role == "worker" {
			ownerID = u.ID
			break
		}
	}

	week := isoWeek(time.Now().AddDate(0, 0, 21))
	mon, _, err := platform.WeekRange(week)
	if err != nil {
		t.Fatalf("week range: %v", err)
	}
	wp, err := cl.Plans(week)
	if err != nil {
		t.Fatalf("plans week: %v", err)
	}
	// 清理上次可能残留的状态：已发布先撤回，草稿则删除既有行。
	if wp.Status == "published" {
		res, err := cl.UnpublishPlanWeek(week, wp.Version)
		if err != nil {
			t.Fatalf("cleanup unpublish: %v", err)
		}
		wp.Status, wp.Version = "draft", res.Version
	}
	for _, r := range wp.Rows {
		if err := cl.DeletePlanRow(r.ID); err != nil {
			t.Fatalf("cleanup delete row: %v", err)
		}
	}
	wp, err = cl.Plans(week)
	if err != nil {
		t.Fatalf("plans reload: %v", err)
	}

	req := dto.PlanRowRequest{
		Week: week, PlotID: plots[0].ID, VarietyID: varieties[0].ID, AreaMu: 1.0,
		SowDate:        mon.AddDate(0, 0, -20).Format("2006-01-02"),
		TransplantDate: mon.AddDate(0, 0, -10).Format("2006-01-02"),
		HarvestStart:   mon.AddDate(0, 0, 1).Format("2006-01-02"),
		HarvestEnd:     mon.AddDate(0, 0, 2).Format("2006-01-02"),
		OwnerUserID:    &ownerID, ExpectedHarvestKg: 40, Destination: "销售/配送",
	}
	row, err := cl.CreatePlanRow(req)
	if err != nil {
		t.Fatalf("create plan row: %v", err)
	}
	got, err := cl.Plans(week)
	if err != nil {
		t.Fatalf("plans after create: %v", err)
	}
	if got.Status != "draft" || got.DemandRef.Mode != "live" {
		t.Fatalf("草稿周引用方式异常：status=%s mode=%s", got.Status, got.DemandRef.Mode)
	}
	sup := findSupply(got, varieties[0].ID)
	if sup.PlannedHarvestKg < 40 {
		t.Fatalf("供需对比未聚合计划可采收：%v", sup.PlannedHarvestKg)
	}

	newExpected := 45.0
	updated, err := cl.UpdatePlanRow(row.ID, dto.UpdatePlanRowRequest{ExpectedHarvestKg: &newExpected})
	if err != nil || updated.ExpectedHarvestKg != 45 {
		t.Fatalf("update row: %v %+v", err, updated)
	}

	key := "plan-it-" + time.Now().Format("150405.000")
	pub, err := cl.PublishPlanWeek(week, got.Version, key)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if pub.Status != "published" || pub.Version <= got.Version || len(pub.GeneratedTaskIDs) == 0 {
		t.Fatalf("发布返回异常：%+v", pub)
	}
	if _, err := cl.CreatePlanRow(req); err == nil {
		t.Fatalf("已发布周不应允许新增计划行")
	}
	if _, err := cl.PublishPlanWeek(week, pub.Version, key+"-again"); err == nil {
		t.Fatalf("重复发布应返回冲突")
	}
	unpub, err := cl.UnpublishPlanWeek(week, pub.Version)
	if err != nil || unpub.Status != "draft" {
		t.Fatalf("unpublish: %v %+v", err, unpub)
	}
	pub2, err := cl.PublishPlanWeek(week, unpub.Version, key+"-2")
	if err != nil {
		t.Fatalf("republish: %v", err)
	}
	if len(pub2.GeneratedTaskIDs) != 0 || pub2.SkippedTasks != len(pub.GeneratedTaskIDs) {
		t.Fatalf("再次发布应幂等跳过已生成任务：generated=%v skipped=%d", pub2.GeneratedTaskIDs, pub2.SkippedTasks)
	}
	if _, err := cl.UnpublishPlanWeek(week, pub2.Version); err != nil {
		t.Fatalf("unpublish2: %v", err)
	}
	wpEnd, err := cl.Plans(week)
	if err != nil {
		t.Fatalf("plans end: %v", err)
	}
	for _, r := range wpEnd.Rows {
		if err := cl.DeletePlanRow(r.ID); err != nil {
			t.Fatalf("delete row: %v", err)
		}
	}
}
