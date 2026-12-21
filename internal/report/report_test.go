package report

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"mancha/internal/platform"
	"mancha/pkg/dto"
)

func TestResolvePeriodWeekly(t *testing.T) {
	p, err := resolvePeriod("weekly", "2026-W52")
	if err != nil {
		t.Fatalf("解析周期间失败：%v", err)
	}
	if p.kind != KindWeekly || p.period != "2026-W52" {
		t.Fatalf("周期标识异常：%+v", p)
	}
	if got := p.start.Format("2006-01-02"); got != "2026-12-21" {
		t.Fatalf("周起始日应为 2026-12-21，得到 %s", got)
	}
	if got := p.end.Format("2006-01-02"); got != "2026-12-28" {
		t.Fatalf("周结束开区间应为 2026-12-28，得到 %s", got)
	}
	if len(p.weeks) != 1 || p.weeks[0] != "2026-W52" {
		t.Fatalf("周报覆盖周异常：%v", p.weeks)
	}
}

func TestResolvePeriodMonthly(t *testing.T) {
	p, err := resolvePeriod("monthly", "2026-12")
	if err != nil {
		t.Fatalf("解析月期间失败：%v", err)
	}
	if p.kind != KindMonthly || p.period != "2026-12" {
		t.Fatalf("周期标识异常：%+v", p)
	}
	if got := p.start.Format("2006-01-02"); got != "2026-12-01" {
		t.Fatalf("月起始日应为 2026-12-01，得到 %s", got)
	}
	if got := p.end.Format("2006-01-02"); got != "2027-01-01" {
		t.Fatalf("月结束开区间应为 2027-01-01，得到 %s", got)
	}
	// 覆盖周按「周一落在该月内」归属：2026-12 应有 4 周（跨年残周归入下月）。
	if len(p.weeks) != 4 {
		t.Fatalf("2026-12 应覆盖 4 个 ISO 周，得到 %d：%v", len(p.weeks), p.weeks)
	}
	for _, wk := range p.weeks {
		ws, _, werr := platform.WeekRange(wk)
		if werr != nil {
			t.Fatalf("周 %s 非法：%v", wk, werr)
		}
		if ws.Month() != time.December || ws.Year() != 2026 {
			t.Fatalf("周 %s 的周一 %s 不应落在 2026-12 之外", wk, ws.Format("2006-01-02"))
		}
	}
}

func TestResolvePeriodDefaultsAndErrors(t *testing.T) {
	p, err := resolvePeriod("", "")
	if err != nil {
		t.Fatalf("空参数应默认当前周：%v", err)
	}
	if p.kind != KindWeekly || p.period == "" {
		t.Fatalf("默认周期间异常：%+v", p)
	}
	pm, err := resolvePeriod("monthly", "")
	if err != nil || pm.period != time.Now().Format("2006-01") {
		t.Fatalf("空月份应默认当前月：%+v, err=%v", pm, err)
	}
	for _, tc := range []struct{ kind, period string }{
		{"weekly", "2026-13"},
		{"weekly", "2026-00"},
		{"weekly", "2026-W99"},
		{"weekly", "nope"},
		{"monthly", "2026-1"},
		{"monthly", "2026-13"},
		{"monthly", "abc"},
		{"quarterly", "2026-Q1"},
	} {
		if _, err := resolvePeriod(tc.kind, tc.period); err == nil {
			t.Fatalf("非法周期 %s/%s 应报错", tc.kind, tc.period)
		}
	}
}

func TestExportCSV(t *testing.T) {
	rate := 0.75
	rep := dto.ReportDTO{
		Kind: "weekly", Period: "2026-W52", Title: "2026-W52 周报",
		StartDate: "2026-12-21", EndDate: "2026-12-27", Weeks: []string{"2026-W52"},
		KPI: dto.ReportKPI{
			LeafSupplyRate: 0.5, LeafItems: 4, LeafMet: 2, ShortageCount: 1,
			TaskOnTimeRate: 0.8, TasksTotal: 5, TasksDone: 5, TasksOverdue: 1, ExecRecordRate: 0.6,
			RectOnTimeRate: 1, RectTotal: 2, RectClosed: 1, RectOpen: 1,
			QualityPassRate: &rate,
		},
		DemandKg: 120, PlanRows: 3, PlannedHarvestKg: 130, ActualHarvestKg: 110,
		Executions: 4, ExecQtyKg: 90, Inspections: 2,
		StockInKg: 100, StockOutKg: 40, StockLossKg: 5,
		SalesOrders: 3, SalesAmount: 256.5, Deliveries: 2,
		ProcessingBatches: 1, ProcessingOutputKg: 18,
		TrainingSessions: 1, TrainingAttendees: 3, WarningsIssued: 1, Improvements: 1,
		TrialBatches: 2, TrialSuccess: 1,
		Highlights:  []string{"销售订单 3 单，金额 256.5 元"},
		Risks:       []string{"断档品种 1 项，需优先排产或调拨"},
		GeneratedAt: time.Date(2026, 12, 21, 17, 30, 5, 0, time.Local),
	}
	raw, err := exportCSV(rep)
	if err != nil {
		t.Fatalf("导出 CSV 失败：%v", err)
	}
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV 应带 UTF-8 BOM")
	}
	rows, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil {
		t.Fatalf("解析导出 CSV 失败：%v", err)
	}
	if len(rows) == 0 || len(rows[0]) != 3 {
		t.Fatalf("CSV 应为三列：%v", rows)
	}
	idx := map[string]string{}
	for _, r := range rows {
		if len(r) != 3 {
			t.Fatalf("CSV 行列数异常：%v", r)
		}
		idx[r[0]+"|"+r[1]] = r[2]
	}
	checks := map[string]string{
		"报表信息|类型":        "周报",
		"报表信息|周期":        "2026-W52",
		"报表信息|区间":        "2026-12-21 ~ 2026-12-27",
		"绩效指标|叶菜周供应达成率":  "50.0%",
		"绩效指标|任务按时完成率":   "80.0%",
		"绩效指标|执行记录完成率":   "60.0%",
		"绩效指标|整改按期销项率":   "100.0%",
		"绩效指标|损耗率（累计）":   "—",
		"绩效指标|质量合格率（累计）": "75.0%",
		"绩效指标|试种成功率（累计）": "—",
		"业务数据·销售配送|销售金额": "256.5 元",
		"业务数据·库存|损耗":     "5.0 kg",
		"风险提示|提示 1":      "断档品种 1 项，需优先排产或调拨",
		"报告要点|要点 1":      "销售订单 3 单，金额 256.5 元",
		"元数据|生成时间":       "2026-12-21 17:30:05",
	}
	for k, want := range checks {
		if got, ok := idx[k]; !ok || got != want {
			t.Fatalf("CSV 行 %q 期望 %q，得到 %q（存在=%v）", k, want, got, ok)
		}
	}

	// 分母为 0 的比率显示「—」，不除以零。
	empty := dto.ReportDTO{Kind: "monthly", Period: "2026-12", Weeks: []string{}, GeneratedAt: rep.GeneratedAt}
	rawEmpty, err := exportCSV(empty)
	if err != nil {
		t.Fatalf("空报表导出失败：%v", err)
	}
	rowsEmpty, err := csv.NewReader(bytes.NewReader(rawEmpty[3:])).ReadAll()
	if err != nil {
		t.Fatalf("解析空报表 CSV 失败：%v", err)
	}
	got := map[string]string{}
	for _, r := range rowsEmpty {
		got[r[0]+"|"+r[1]] = r[2]
	}
	for _, k := range []string{"绩效指标|叶菜周供应达成率", "绩效指标|任务按时完成率", "绩效指标|整改按期销项率"} {
		if got[k] != "—" {
			t.Fatalf("无分母时 %s 应为 —，得到 %q", k, got[k])
		}
	}
	if got["报表信息|类型"] != "月报" {
		t.Fatalf("月报类型异常：%q", got["报表信息|类型"])
	}
}

func TestBuildNotes(t *testing.T) {
	loss, quality := 0.08, 0.7
	out := dto.ReportDTO{
		KPI: dto.ReportKPI{
			LeafSupplyRate: 0.8, LeafItems: 5, LeafMet: 4, ShortageCount: 1,
			TaskOnTimeRate: 0.7, TasksDone: 10, TasksOverdue: 2,
			RectOnTimeRate: 0.5, RectClosed: 2, RectOverdue: 1,
			LossRate: &loss, QualityPassRate: &quality,
		},
		StockLossKg: 3.5, SalesAmount: 200, SalesOrders: 2,
		TrainingSessions: 1, TrainingAttendees: 4, WarningsIssued: 1, TrialSuccess: 1,
	}
	(&Service{}).buildNotes(&out)
	risks := strings.Join(out.Risks, "\n")
	for _, want := range []string{"断档品种 1 项", "逾期未完成任务 2 项", "任务按时完成率 70.0%，低于 80%", "逾期未销项整改 1 项", "累计损耗率 8.0%", "质量合格率 70.0%", "期间库存损耗 3.5 kg", "新增纪律警告留痕 1 条"} {
		if !strings.Contains(risks, want) {
			t.Fatalf("风险提示缺少 %q：%s", want, risks)
		}
	}
	highlights := strings.Join(out.Highlights, "\n")
	for _, want := range []string{"销售订单 2 单，金额 200.0 元", "培训 1 场、参训 4 人次", "试种成功 1 批"} {
		if !strings.Contains(highlights, want) {
			t.Fatalf("报告要点缺少 %q：%s", want, highlights)
		}
	}
	if strings.Contains(highlights, "保供稳定") {
		t.Fatalf("有断档时不应给出保供稳定要点：%s", highlights)
	}

	good := dto.ReportDTO{
		KPI: dto.ReportKPI{
			LeafSupplyRate: 0.95, LeafItems: 10, LeafMet: 9, ShortageCount: 0,
			TaskOnTimeRate: 1, TasksDone: 5, TasksOverdue: 0,
			RectOnTimeRate: 1, RectClosed: 3, RectOverdue: 0,
		},
	}
	(&Service{}).buildNotes(&good)
	gh := strings.Join(good.Highlights, "\n")
	for _, want := range []string{"保供稳定", "任务按时完成率 100.0%", "整改按期销项率 100.0%"} {
		if !strings.Contains(gh, want) {
			t.Fatalf("正向要点缺少 %q：%s", want, gh)
		}
	}
	if len(good.Risks) != 0 {
		t.Fatalf("正向报表不应有风险提示：%v", good.Risks)
	}
}

func TestKindLabel(t *testing.T) {
	if dto.KindLabel("weekly") != "周报" || dto.KindLabel("monthly") != "月报" {
		t.Fatal("报表类型中文名异常")
	}
}
