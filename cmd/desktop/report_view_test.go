package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mancha/pkg/dto"
)

func reportFixture(perms ...string) *app {
	a := fixtureApp()
	a.perms.Set(append(a.perms.Peek(), perms...))
	kpi := dto.ReportKPI{
		LeafSupplyRate: 0.8333, LeafItems: 6, LeafMet: 5, ShortageCount: 1,
		TaskOnTimeRate: 0.7273, TasksTotal: 14, TasksDone: 11, TasksOverdue: 2,
		RectOnTimeRate: 1, RectClosed: 1, RectOpen: 1,
	}
	trend := []dto.ReportTrendPoint{
		{Week: "2026-W51", LeafItems: 6, LeafMet: 5, LeafSupplyRate: 0.8333, TasksDone: 11, TaskOnTimeRate: 0.8182, RectClosed: 1, RectOnTimeRate: 1, SalesAmount: 388.2},
		{Week: "2026-W52", LeafItems: 6, LeafMet: 5, LeafSupplyRate: 0.8333, ShortageCount: 1, TasksDone: 11, TasksOverdue: 2, TaskOnTimeRate: 0.7273, RectClosed: 1, RectOnTimeRate: 1, SalesAmount: 285.5},
	}
	a.reportCockpit.Set(&dto.ReportCockpit{
		Week: "2026-W52", StartDate: "2026-12-21", EndDate: "2026-12-27", KPI: kpi, Trend: trend,
		Metrics:     []dto.ReportMetric{{Category: "需求与计划", Name: "需求合计", Value: "285.0 kg"}},
		Risks:       []string{"断档品种 1 项，需优先排产或调拨"},
		SalesAmount: 285.5, SnapshotCount: 2,
	})
	a.reportTrend.Set(trend)
	a.reportWeek.Set("2026-W52")
	a.reportMonth.Set("2026-12")
	a.reportWeekly.Set(&dto.ReportDTO{
		Kind: "weekly", Period: "2026-W52", Title: "2026-W52 周报", StartDate: "2026-12-21", EndDate: "2026-12-27",
		Weeks: []string{"2026-W52"}, KPI: kpi, SalesAmount: 285.5,
		Highlights: []string{"销售订单 4 单，金额 285.5 元"},
		Risks:      []string{"断档品种 1 项，需优先排产或调拨"},
	})
	a.reportMonthly.Set(&dto.ReportDTO{
		Kind: "monthly", Period: "2026-12", Title: "2026-12 月报", StartDate: "2026-12-01", EndDate: "2026-12-31",
		Weeks: []string{"2026-W50", "2026-W51", "2026-W52"}, KPI: kpi,
	})
	a.reportSnapshots.Set([]dto.ReportSnapshotDTO{
		{ID: 1, Kind: "weekly", Period: "2026-W52", Title: "2026-W52 周报", Version: 2, GeneratorName: "陈场长", GeneratedAt: time.Date(2026, 12, 21, 17, 30, 0, 0, time.Local)},
	})
	return a
}

func TestReportPageView(t *testing.T) {
	a := reportFixture("report:view", "report:manage")
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("报表驾驶舱"); err != nil {
		t.Fatalf("click 报表驾驶舱: %v", err)
	}
	for _, want := range []string{
		"报表驾驶舱", "M12 · 2026-W52", "叶菜周供应达成率", "83.3%", "期间销售金额",
		"近 6 周趋势", "2026-W51", "2026-W52",
		"本期业务量", "需求合计", "285.0 kg",
		"风险提示", "断档品种 1 项，需优先排产或调拨",
		"周报", "2026-W52 周报 · 2026-12-21 ~ 2026-12-27", "查询周报", "生成周报快照", "导出周报 CSV",
		"月报", "2026-12 月报", "查询月报", "生成月报快照", "导出月报 CSV",
		"报表快照", "销售订单 4 单，金额 285.5 元",
	} {
		if !tt.HasText(want) {
			t.Fatalf("报表驾驶舱缺少文本 %q", want)
		}
	}
	tt.Scroll(ui.Point{X: 1020, Y: 300}, 0, 1750)
	tt.Frame()
	for _, want := range []string{"报表快照", "v2", "陈场长"} {
		if !tt.HasText(want) {
			t.Fatalf("报表快照列表缺少文本 %q", want)
		}
	}
	if !a.can("report:manage") {
		t.Fatal("boss 应具备 report:manage")
	}
}

func TestReportPageViewReadOnly(t *testing.T) {
	a := reportFixture("report:view")
	tt := ui.NewTester(a.root, 1360, 860)
	defer tt.Close()
	if err := tt.Click("报表驾驶舱"); err != nil {
		t.Fatalf("click 报表驾驶舱: %v", err)
	}
	if !tt.HasText("查询周报") || !tt.HasText("导出周报 CSV") {
		t.Fatal("只读用户应可查看与导出报表")
	}
	for _, hidden := range []string{"生成周报快照", "生成月报快照"} {
		if tt.HasText(hidden) {
			t.Fatalf("无 report:manage 不应渲染 %q", hidden)
		}
	}
}
