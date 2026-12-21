package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
)

// TestWeekReviewLifecycleAgainstServer 验证 P0 闭环最后一环：周复盘回写 M2。
// 使用独立周（+35 天）避免污染当前周契约测试数据。
// 覆盖：草案汇总、确认采收量回写供应、周状态 closed、重复提交/计划行编辑锁定、权限守卫。
func TestWeekReviewLifecycleAgainstServer(t *testing.T) {
	base := os.Getenv("FARM_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "farm123456"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	worker, _ := mustLogin(t, base, "worker")
	emp, _ := mustLogin(t, base, "employee")

	week := isoWeek(time.Now().AddDate(0, 0, 42))
	mon, sun, err := platform.WeekRange(week)
	if err != nil {
		t.Fatalf("周范围：%v", err)
	}
	// 清理历史残留（若上次异常退出留下草稿/已发布周）。清理在测试开头完成，避免影响其他测试。
	cleanupReviewWeek(t, boss, week)

	row, err := boss.CreatePlanRow(dto.PlanRowRequest{
		Week: week, PlotID: 1, VarietyID: 3, AreaMu: 1.0,
		SowDate: mon.Format("2006-01-02"), TransplantDate: mon.AddDate(0, 0, 3).Format("2006-01-02"),
		HarvestStart: mon.AddDate(0, 0, 5).Format("2006-01-02"), HarvestEnd: sun.AddDate(0, 0, -1).Format("2006-01-02"),
		OwnerUserID: ptrInt64Local(int64(3)), ExpectedHarvestKg: 40, Destination: "销售/配送",
	})
	if err != nil {
		t.Fatalf("创建计划行：%v", err)
	}
	plans, err := boss.Plans(week)
	if err != nil {
		t.Fatalf("读取计划：%v", err)
	}
	pub, err := boss.PublishPlanWeek(week, plans.Version, fmt.Sprintf("review-test-pub-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatalf("发布计划：%v", err)
	}
	if pub.Status != "published" {
		t.Fatalf("发布后状态异常：%s", pub.Status)
	}

	// 草案：汇总当周数据，含刚创建的计划行。
	draft, err := boss.ReviewDraft(week)
	if err != nil {
		t.Fatalf("复盘草案：%v", err)
	}
	if draft.Week != week || draft.WeekStatus != "published" || draft.Reviewed || draft.Version != pub.Version {
		t.Fatalf("草案状态异常：%+v", draft)
	}
	found := false
	for _, h := range draft.Harvests {
		if h.PlanID == row.ID {
			found = true
			if h.SuggestedKg != 40 {
				t.Fatalf("草案建议值应为预计 40kg，实际 %.1f", h.SuggestedKg)
			}
		}
	}
	if !found {
		t.Fatalf("草案未包含计划行 %d", row.ID)
	}
	// 权限：普通员工无 plan:view，草案应 403。
	if _, err := emp.ReviewDraft(week); err == nil {
		t.Fatal("普通员工不应可读取复盘草案")
	}

	// 提交复盘：确认 55kg 回写 M2，供应应从 40 变为 55。
	res, err := boss.SubmitReview(week, dto.WeekReviewSubmitRequest{
		Version: draft.Version, Decisions: "契约测试：确认实际采收高于预计",
		HarvestConfirms: []dto.HarvestConfirm{{PlanID: row.ID, Kg: 55}},
	}, fmt.Sprintf("review-test-submit-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatalf("提交复盘：%v", err)
	}
	if res.Status != "closed" || res.ConfirmedRows != 1 || res.Version != draft.Version+1 {
		t.Fatalf("复盘结果异常：%+v", res)
	}
	after, err := boss.Plans(week)
	if err != nil {
		t.Fatalf("复盘后计划：%v", err)
	}
	if after.Status != "closed" {
		t.Fatalf("复盘后周状态应为 closed，实际 %s", after.Status)
	}
	for _, r := range after.Rows {
		if r.ID == row.ID {
			if r.ActualHarvestKg == nil || *r.ActualHarvestKg != 55 {
				t.Fatalf("实际采收量未回写：%+v", r.ActualHarvestKg)
			}
		}
	}
	for _, s := range after.Supply {
		if s.VarietyID == row.VarietyID && s.PlannedHarvestKg != 55 {
			t.Fatalf("供应量未按确认值重算：%.1f", s.PlannedHarvestKg)
		}
	}

	// 草案反映已复盘与确认值。
	draft2, err := boss.ReviewDraft(week)
	if err != nil {
		t.Fatalf("复盘后草案：%v", err)
	}
	if !draft2.Reviewed || draft2.ReviewedAt == nil || draft2.Decisions == "" {
		t.Fatalf("复盘记录未体现：%+v", draft2)
	}
	for _, h := range draft2.Harvests {
		if h.PlanID == row.ID && (h.ConfirmedKg == nil || *h.ConfirmedKg != 55) {
			t.Fatalf("确认值未落库：%+v", h.ConfirmedKg)
		}
	}

	// 锁定：重复提交应 409，计划行编辑应失败。
	if _, err := boss.SubmitReview(week, dto.WeekReviewSubmitRequest{Version: after.Version}, fmt.Sprintf("review-test-dup-%d", time.Now().UnixNano())); err == nil {
		t.Fatal("已关闭周不应可重复提交复盘")
	}
	if _, err := boss.UpdatePlanRow(row.ID, dto.UpdatePlanRowRequest{Destination: strPtrLocal("测试")}); err == nil {
		t.Fatal("已关闭周的计划行不应可编辑")
	}
	// 权限：worker 无 plan:manage，不应提交复盘。
	if _, err := worker.SubmitReview(week, dto.WeekReviewSubmitRequest{Version: after.Version}, fmt.Sprintf("review-test-worker-%d", time.Now().UnixNano())); err == nil {
		t.Fatal("普通工人不应可提交周复盘")
	}

	// 撤回复盘：closed → published，复盘记录作废，可重新提交。
	reopened, err := boss.ReopenWeek(week, after.Version)
	if err != nil {
		t.Fatalf("撤回复盘：%v", err)
	}
	if reopened.Status != "published" {
		t.Fatalf("撤回复盘后状态异常：%s", reopened.Status)
	}
	draft3, err := boss.ReviewDraft(week)
	if err != nil {
		t.Fatalf("撤回复盘后草案：%v", err)
	}
	if draft3.Reviewed {
		t.Fatal("撤回复盘后草案不应显示已复盘")
	}
	if _, err := boss.SubmitReview(week, dto.WeekReviewSubmitRequest{Version: reopened.Version}, fmt.Sprintf("review-test-resubmit-%d", time.Now().UnixNano())); err != nil {
		t.Fatalf("撤回复盘后重新提交：%v", err)
	}
}

func strPtrLocal(v string) *string { return &v }

// cleanupReviewWeek 清理独立测试周的计划行与周状态，使其回到可重建的草稿态。
func cleanupReviewWeek(t *testing.T, cl apiClient, week string) {
	t.Helper()
	plans, err := cl.Plans(week)
	if err != nil {
		t.Fatalf("清理周计划：%v", err)
	}
	version := plans.Version
	if plans.Status == "closed" {
		if _, err := cl.ReopenWeek(week, version); err != nil {
			t.Fatalf("清理撤回复盘：%v", err)
		}
		version++
	}
	if plans.Status == "published" || plans.Status == "closed" {
		if _, err := cl.UnpublishPlanWeek(week, version); err != nil {
			t.Fatalf("清理撤回发布：%v", err)
		}
		plans, _ = cl.Plans(week)
	}
	for _, r := range plans.Rows {
		if err := cl.DeletePlanRow(r.ID); err != nil {
			t.Fatalf("清理计划行 %d：%v", r.ID, err)
		}
	}
}
