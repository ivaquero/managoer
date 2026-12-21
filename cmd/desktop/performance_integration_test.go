package main

import (
	"os"
	"testing"
)

// TestM5PerformanceBreakdownAgainstServer 验证桌面端 M5 绩效明细契约：
// 三维度明细可读、任务/执行/整改口径与看板汇总一致、品种维度带供应口径、P1 指标与看板同源、权限守卫。
func TestM5PerformanceBreakdownAgainstServer(t *testing.T) {
	base := os.Getenv("MANCHA_API")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if _, err := newAPIClient(base).Login("boss", "mancha123"); err != nil {
		t.Skipf("后端未启动或不可达（%s）：%v", base, err)
	}
	boss, _ := mustLogin(t, base, "boss")
	emp, _ := mustLogin(t, base, "employee")

	week := "2026-W52"
	bd, err := boss.Breakdown(week)
	if err != nil {
		t.Fatalf("绩效明细：%v", err)
	}
	if bd.Week != week {
		t.Fatalf("明细周次异常：%s", bd.Week)
	}
	if len(bd.ByUser) == 0 || len(bd.ByPlot) == 0 || len(bd.ByVariety) == 0 {
		t.Fatalf("三维度明细不应为空：user=%d plot=%d variety=%d", len(bd.ByUser), len(bd.ByPlot), len(bd.ByVariety))
	}
	// 比率范围为 [0,1]，任务数/执行量非负。
	for _, row := range bd.ByUser {
		assertDetailRow(t, "by_user", row.DimID, row.TasksTotal, row.TasksDone, row.TasksOverdue, row.TaskOnTimeRate, row.ExecRecordRate, row.ExecKg)
	}
	for _, row := range bd.ByPlot {
		assertDetailRow(t, "by_plot", row.DimID, row.TasksTotal, row.TasksDone, row.TasksOverdue, row.TaskOnTimeRate, row.ExecRecordRate, row.ExecKg)
	}
	for _, row := range bd.ByVariety {
		assertDetailRow(t, "by_variety", row.DimID, row.TasksTotal, row.TasksDone, row.TasksOverdue, row.TaskOnTimeRate, row.ExecRecordRate, row.ExecKg)
		if row.DemandKg == nil || row.SupplyKg == nil || row.ShortageKg == nil {
			t.Fatalf("品种维度应带供应口径：%+v", row)
		}
	}
	// 与看板汇总的整改总数一致（按人维度汇总）。
	sum, err := boss.Summary(week)
	if err != nil {
		t.Fatalf("看板汇总：%v", err)
	}
	rectFromUsers := 0
	seenRect := map[int64]bool{}
	for _, row := range bd.ByUser {
		if !seenRect[row.DimID] {
			rectFromUsers += row.RectTotal
			seenRect[row.DimID] = true
		}
	}
	if rectFromUsers != sum.RectTotal {
		t.Fatalf("按人维度整改合计 %d 应等于看板整改总数 %d", rectFromUsers, sum.RectTotal)
	}
	// P1 指标（M6/M8/M11）由业务数据实时聚合，应与看板同源且范围合法。
	for label, rate := range map[string]*float64{
		"损耗率": bd.LossRate, "质量合格率": bd.QualityPassRate, "试种成功率": bd.TrialSuccessRate,
	} {
		if rate == nil || *rate < 0 || *rate > 1 {
			t.Fatalf("%s 应为 [0,1] 区间内的非空值：%+v", label, rate)
		}
	}
	if bd.LossRate == nil || sum.LossRate == nil || *bd.LossRate != *sum.LossRate {
		t.Fatal("损耗率在明细与看板中应一致")
	}
	if bd.QualityPassRate == nil || sum.QualityPassRate == nil || *bd.QualityPassRate != *sum.QualityPassRate {
		t.Fatal("质量合格率在明细与看板中应一致")
	}
	if bd.TrialSuccessRate == nil || sum.TrialSuccessRate == nil || *bd.TrialSuccessRate != *sum.TrialSuccessRate {
		t.Fatal("试种成功率在明细与看板中应一致")
	}
	// 普通员工无看板权限，明细接口应 403。
	if _, err := emp.Breakdown(week); err == nil {
		t.Fatal("普通员工不应读取绩效明细")
	}
}

func assertDetailRow(t *testing.T, label string, id int64, total, done, overdue int, onTime, execRate, execKg float64) {
	t.Helper()
	if total < 0 || done < 0 || overdue < 0 || done > total || execKg < 0 {
		t.Fatalf("%s 维度 %d 计数异常：total=%d done=%d overdue=%d execKg=%.2f", label, id, total, done, overdue, execKg)
	}
	if onTime < 0 || onTime > 1 || execRate < 0 || execRate > 1 {
		t.Fatalf("%s 维度 %d 比率越界：onTime=%.2f execRate=%.2f", label, id, onTime, execRate)
	}
}
