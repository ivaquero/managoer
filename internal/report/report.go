// Package report 对应 M12 报表驾驶舱（P2）：周报、月报、导出与管理驾驶舱。
// 全部指标由业务数据只读聚合，不手工填数；报表快照只保存已生成的报告内容。
package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mancha/internal/inventory"
	"mancha/internal/plan"
	"mancha/internal/platform"
	"mancha/internal/processing"
	"mancha/internal/trial"
	"mancha/pkg/dto"
	"mancha/pkg/errs"
)

type Service struct{ DB *gorm.DB }

const (
	KindWeekly  = "weekly"
	KindMonthly = "monthly"
)

// periodRange 是解析后的报表期间：end 为开区间（次日 00:00）。
type periodRange struct {
	kind   string
	period string
	start  time.Time
	end    time.Time
	weeks  []string
}

var monthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// monthRange 解析 YYYY-MM，返回 [当月 1 日, 次月 1 日)。
func monthRange(period string) (time.Time, time.Time, error) {
	if !monthPattern.MatchString(period) {
		return time.Time{}, time.Time{}, fmt.Errorf("月份格式应为 YYYY-MM")
	}
	t, err := time.ParseInLocation("2006-01", period, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
	return start, start.AddDate(0, 1, 0), nil
}

// weeksOfMonth 返回周一落在该月内的 ISO 周（跨月的残周归入下一个月报，避免重复统计）。
func weeksOfMonth(start, end time.Time) []string {
	out := make([]string, 0, 5)
	d := start
	for d.Weekday() != time.Monday {
		d = d.AddDate(0, 0, 1)
	}
	for d.Before(end) {
		out = append(out, platform.WeekOf(d))
		d = d.AddDate(0, 0, 7)
	}
	return out
}

func resolvePeriod(kind, period string) (periodRange, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = KindWeekly
	}
	period = strings.TrimSpace(period)
	switch kind {
	case KindWeekly:
		if period == "" {
			period = platform.WeekOf(time.Now())
		}
		start, end, err := platform.WeekRange(period)
		if err != nil {
			return periodRange{}, errs.BadRequest("周格式应为 YYYY-Www")
		}
		wk := platform.WeekOf(start)
		return periodRange{kind: kind, period: wk, start: start, end: end, weeks: []string{wk}}, nil
	case KindMonthly:
		if period == "" {
			period = time.Now().Format("2006-01")
		}
		start, end, err := monthRange(period)
		if err != nil {
			return periodRange{}, errs.BadRequest("月份格式应为 YYYY-MM")
		}
		return periodRange{kind: kind, period: period, start: start, end: end, weeks: weeksOfMonth(start, end)}, nil
	default:
		return periodRange{}, errs.BadRequest("kind 仅支持 weekly / monthly")
	}
}

func inClause(n int) string {
	if n <= 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func weekArgs(weeks []string, repeat int) []any {
	args := make([]any, 0, len(weeks)*repeat)
	for i := 0; i < repeat; i++ {
		for _, w := range weeks {
			args = append(args, w)
		}
	}
	return args
}

type taskPeriodRow struct {
	Total    int `gorm:"column:total"`
	Done     int `gorm:"column:done"`
	Overdue  int `gorm:"column:overdue"`
	OnTime   int `gorm:"column:on_time"`
	WithExec int `gorm:"column:with_exec"`
}

type rectPeriodRow struct {
	Total     int `gorm:"column:total"`
	Closed    int `gorm:"column:closed"`
	OpenCnt   int `gorm:"column:open_cnt"`
	Submitted int `gorm:"column:submitted"`
	Overdue   int `gorm:"column:overdue"`
	OnTime    int `gorm:"column:on_time"`
}

func (s *Service) supplyStats(weeks []string) (items, met, shortage int, err error) {
	for _, wk := range weeks {
		wp, werr := (&plan.Service{DB: s.DB}).Weekly(wk)
		if werr != nil {
			return 0, 0, 0, werr
		}
		for _, r := range wp.Supply {
			if r.Status == "shortage" {
				shortage++
			}
			// 供应达成口径与 M5 看板一致：仅第一梯队且有需求（demand_kg > 0）的品种计入分母。
			if r.Tier == "第一梯队" && r.DemandKg > 0 {
				items++
				if r.Status != "shortage" {
					met++
				}
			}
		}
	}
	return items, met, shortage, nil
}

func (s *Service) taskStats(start, end time.Time) (taskPeriodRow, error) {
	var row taskPeriodRow
	err := s.DB.Raw(`SELECT COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'done') AS done,
		COUNT(*) FILTER (WHERE status IN ('pending','in_progress') AND due_date < CURRENT_DATE) AS overdue,
		COUNT(*) FILTER (WHERE status = 'done' AND completed_at IS NOT NULL AND completed_at::date <= due_date) AS on_time,
		COUNT(*) FILTER (WHERE status = 'done' AND EXISTS (
			SELECT 1 FROM execution_records er WHERE er.task_id = tasks.id AND er.deleted_at IS NULL)) AS with_exec
		FROM tasks WHERE deleted_at IS NULL AND due_date >= ? AND due_date < ?`,
		start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&row).Error
	return row, err
}

func (s *Service) rectStats(start, end time.Time) (rectPeriodRow, error) {
	var row rectPeriodRow
	err := s.DB.Raw(`SELECT COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'closed') AS closed,
		COUNT(*) FILTER (WHERE status <> 'closed') AS open_cnt,
		COUNT(*) FILTER (WHERE status = 'submitted') AS submitted,
		COUNT(*) FILTER (WHERE status <> 'closed' AND due_date < CURRENT_DATE) AS overdue,
		COUNT(*) FILTER (WHERE status = 'closed' AND reviewed_at IS NOT NULL AND reviewed_at::date <= due_date) AS on_time
		FROM rectifications WHERE deleted_at IS NULL AND due_date >= ? AND due_date < ?`,
		start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&row).Error
	return row, err
}

// Weekly 生成指定 ISO 周的周报（空周默认当前周）。
func (s *Service) Weekly(week string) (dto.ReportDTO, error) {
	p, err := resolvePeriod(KindWeekly, week)
	if err != nil {
		return dto.ReportDTO{}, err
	}
	return s.build(p)
}

// Monthly 生成指定自然月的月报（空月默认当前月）。
func (s *Service) Monthly(month string) (dto.ReportDTO, error) {
	p, err := resolvePeriod(KindMonthly, month)
	if err != nil {
		return dto.ReportDTO{}, err
	}
	return s.build(p)
}

// build 是周报/月报的统一聚合流程。期间口径：
//   - 叶菜供应：期间覆盖的各 ISO 周按 M5 供需口径汇总；
//   - 任务/整改：按截止日期落在期间内统计，公式与 M5 看板一致；
//   - 库存/销售/加工/培训/人员/试种：按业务日期落在期间内汇总；
//   - 损耗率/质量合格率/试种成功率：沿用 M6/M8/M11 累计口径（P1 未按周切片）。
func (s *Service) build(p periodRange) (dto.ReportDTO, error) {
	out := dto.ReportDTO{
		Kind:        p.kind,
		Period:      p.period,
		Title:       p.period + " " + dto.KindLabel(p.kind),
		StartDate:   p.start.Format("2006-01-02"),
		EndDate:     p.end.AddDate(0, 0, -1).Format("2006-01-02"),
		Weeks:       append([]string(nil), p.weeks...),
		Highlights:  []string{},
		Risks:       []string{},
		GeneratedAt: time.Now(),
	}
	if out.Weeks == nil {
		out.Weeks = []string{}
	}

	// 1) M2 供需口径汇总叶菜供应达成率与断档次数。
	items, met, shortage, err := s.supplyStats(p.weeks)
	if err != nil {
		return out, err
	}
	out.KPI.LeafItems, out.KPI.LeafMet, out.KPI.ShortageCount = items, met, shortage
	if items > 0 {
		out.KPI.LeafSupplyRate = float64(met) / float64(items)
	}

	// 2) 任务与整改（期间内到期）。
	ts, err := s.taskStats(p.start, p.end)
	if err != nil {
		return out, err
	}
	out.KPI.TasksTotal, out.KPI.TasksDone, out.KPI.TasksOverdue = ts.Total, ts.Done, ts.Overdue
	if ts.Done > 0 {
		out.KPI.TaskOnTimeRate = float64(ts.OnTime) / float64(ts.Done)
		out.KPI.ExecRecordRate = float64(ts.WithExec) / float64(ts.Done)
	}
	rs, err := s.rectStats(p.start, p.end)
	if err != nil {
		return out, err
	}
	out.KPI.RectTotal, out.KPI.RectClosed, out.KPI.RectOpen = rs.Total, rs.Closed, rs.OpenCnt
	out.KPI.RectSubmitted, out.KPI.RectOverdue = rs.Submitted, rs.Overdue
	if rs.Closed > 0 {
		out.KPI.RectOnTimeRate = float64(rs.OnTime) / float64(rs.Closed)
	}

	// 3) M1 需求、M2 计划（按周归属）。
	if len(p.weeks) > 0 {
		var planRow struct {
			DemandKg  float64 `gorm:"column:demand_kg"`
			PlanRows  int     `gorm:"column:plan_rows"`
			PlannedKg float64 `gorm:"column:planned_kg"`
			ActualKg  float64 `gorm:"column:actual_kg"`
		}
		ph := inClause(len(p.weeks))
		q := fmt.Sprintf(`SELECT
			COALESCE((SELECT SUM(quantity_kg) FROM demand_entries WHERE deleted_at IS NULL AND week IN (%s)),0) AS demand_kg,
			COALESCE((SELECT COUNT(*) FROM planting_plans WHERE deleted_at IS NULL AND week IN (%s)),0) AS plan_rows,
			COALESCE((SELECT SUM(expected_harvest_kg) FROM planting_plans WHERE deleted_at IS NULL AND week IN (%s)),0) AS planned_kg,
			COALESCE((SELECT SUM(COALESCE(actual_harvest_kg,0)) FROM planting_plans WHERE deleted_at IS NULL AND week IN (%s)),0) AS actual_kg`, ph, ph, ph, ph)
		if err := s.DB.Raw(q, weekArgs(p.weeks, 4)...).Scan(&planRow).Error; err != nil {
			return out, err
		}
		out.DemandKg, out.PlanRows = planRow.DemandKg, planRow.PlanRows
		out.PlannedHarvestKg, out.ActualHarvestKg = planRow.PlannedKg, planRow.ActualKg
	}

	// 4) M3 执行、M4 检查。
	var execRow struct {
		Executions int     `gorm:"column:executions"`
		ExecQty    float64 `gorm:"column:exec_qty"`
	}
	if err := s.DB.Raw(`SELECT COUNT(*) AS executions, COALESCE(SUM(quantity_kg),0) AS exec_qty
		FROM execution_records WHERE deleted_at IS NULL AND work_date >= ? AND work_date < ?`,
		out.StartDate, p.end.Format("2006-01-02")).Scan(&execRow).Error; err != nil {
		return out, err
	}
	out.Executions, out.ExecQtyKg = execRow.Executions, execRow.ExecQty

	var inspRow struct {
		Inspections int `gorm:"column:inspections"`
	}
	if err := s.DB.Raw(`SELECT COUNT(*) AS inspections FROM inspections
		WHERE deleted_at IS NULL AND check_date >= ? AND check_date < ?`,
		out.StartDate, p.end.Format("2006-01-02")).Scan(&inspRow).Error; err != nil {
		return out, err
	}
	out.Inspections = inspRow.Inspections

	// 5) M6 库存流水、M7 销售配送。
	var stockRow struct {
		InKg   float64 `gorm:"column:in_kg"`
		OutKg  float64 `gorm:"column:out_kg"`
		LossKg float64 `gorm:"column:loss_kg"`
	}
	if err := s.DB.Raw(`SELECT
		COALESCE(SUM(quantity) FILTER (WHERE movement_type = 'in'),0) AS in_kg,
		COALESCE(SUM(quantity) FILTER (WHERE movement_type = 'out'),0) AS out_kg,
		COALESCE(SUM(quantity) FILTER (WHERE movement_type = 'loss'),0) AS loss_kg
		FROM inventory_movements WHERE deleted_at IS NULL AND happened_at >= ? AND happened_at < ?`,
		out.StartDate, p.end.Format("2006-01-02")).Scan(&stockRow).Error; err != nil {
		return out, err
	}
	out.StockInKg, out.StockOutKg, out.StockLossKg = stockRow.InKg, stockRow.OutKg, stockRow.LossKg

	var salesRow struct {
		Orders     int     `gorm:"column:orders"`
		Amount     float64 `gorm:"column:amount"`
		Deliveries int     `gorm:"column:deliveries"`
	}
	if err := s.DB.Raw(`SELECT
		(SELECT COUNT(*) FROM sales_orders WHERE deleted_at IS NULL AND status <> 'cancelled' AND order_date >= ? AND order_date < ?) AS orders,
		COALESCE((SELECT SUM(amount) FROM sales_orders WHERE deleted_at IS NULL AND status <> 'cancelled' AND order_date >= ? AND order_date < ?),0) AS amount,
		(SELECT COUNT(*) FROM sales_deliveries d JOIN sales_orders o ON o.id = d.order_id AND o.deleted_at IS NULL
			WHERE d.deleted_at IS NULL AND d.delivered_at::date >= ? AND d.delivered_at::date < ?) AS deliveries`,
		out.StartDate, p.end.Format("2006-01-02"),
		out.StartDate, p.end.Format("2006-01-02"),
		out.StartDate, p.end.Format("2006-01-02")).Scan(&salesRow).Error; err != nil {
		return out, err
	}
	out.SalesOrders, out.SalesAmount, out.Deliveries = salesRow.Orders, salesRow.Amount, salesRow.Deliveries

	// 6) M8 加工、M9 培训、M10 人员纪律、M11 试种。
	var procRow struct {
		Batches  int     `gorm:"column:batches"`
		OutputKg float64 `gorm:"column:output_kg"`
	}
	if err := s.DB.Raw(`SELECT COUNT(*) AS batches, COALESCE(SUM(output_kg),0) AS output_kg
		FROM processing_batches WHERE deleted_at IS NULL AND produced_on >= ? AND produced_on < ?`,
		out.StartDate, p.end.Format("2006-01-02")).Scan(&procRow).Error; err != nil {
		return out, err
	}
	out.ProcessingBatches, out.ProcessingOutputKg = procRow.Batches, procRow.OutputKg

	var trainRow struct {
		Sessions   int `gorm:"column:sessions"`
		Attendees  int `gorm:"column:attendees"`
		WarningCnt int `gorm:"column:warnings"`
		ImproveCnt int `gorm:"column:improvements"`
	}
	if err := s.DB.Raw(`SELECT
		(SELECT COUNT(*) FROM training_sessions WHERE deleted_at IS NULL AND trained_on >= ? AND trained_on < ?) AS sessions,
		(SELECT COUNT(*) FROM training_attendances a JOIN training_sessions ts ON ts.id = a.session_id AND ts.deleted_at IS NULL
			WHERE a.deleted_at IS NULL AND ts.trained_on >= ? AND ts.trained_on < ?) AS attendees,
		(SELECT COUNT(*) FROM discipline_warnings WHERE deleted_at IS NULL AND occurred_on >= ? AND occurred_on < ?) AS warnings,
		(SELECT COUNT(*) FROM improvement_plans WHERE deleted_at IS NULL AND start_on >= ? AND start_on < ?) AS improvements`,
		out.StartDate, p.end.Format("2006-01-02"),
		out.StartDate, p.end.Format("2006-01-02"),
		out.StartDate, p.end.Format("2006-01-02"),
		out.StartDate, p.end.Format("2006-01-02")).Scan(&trainRow).Error; err != nil {
		return out, err
	}
	out.TrainingSessions, out.TrainingAttendees = trainRow.Sessions, trainRow.Attendees
	out.WarningsIssued, out.Improvements = trainRow.WarningCnt, trainRow.ImproveCnt

	var trialRow struct {
		Batches int `gorm:"column:batches"`
		Success int `gorm:"column:success"`
	}
	if err := s.DB.Raw(`SELECT COUNT(*) AS batches,
		COUNT(*) FILTER (WHERE result = 'success') AS success
		FROM trial_batches WHERE deleted_at IS NULL
		AND COALESCE(sow_date, created_at::date) >= ? AND COALESCE(sow_date, created_at::date) < ?`,
		out.StartDate, p.end.Format("2006-01-02")).Scan(&trialRow).Error; err != nil {
		return out, err
	}
	out.TrialBatches, out.TrialSuccess = trialRow.Batches, trialRow.Success

	// 7) P1 指标（累计口径）。
	loss, err := (&inventory.Service{DB: s.DB}).LossRate()
	if err != nil {
		return out, err
	}
	quality, err := (&processing.Service{DB: s.DB}).QualityPassRate()
	if err != nil {
		return out, err
	}
	success, err := (&trial.Service{DB: s.DB}).SuccessRate()
	if err != nil {
		return out, err
	}
	out.KPI.LossRate, out.KPI.QualityPassRate, out.KPI.TrialSuccessRate = loss, quality, success

	s.buildNotes(&out)
	return out, nil
}

// buildNotes 依据报表结果自动生成要点与风险提示（只提示，不自动决策）。
func (s *Service) buildNotes(out *dto.ReportDTO) {
	k := out.KPI
	if k.ShortageCount > 0 {
		out.Risks = append(out.Risks, fmt.Sprintf("断档品种 %d 项，需优先排产或调拨", k.ShortageCount))
	} else if k.LeafItems > 0 && k.LeafSupplyRate >= 0.9 {
		out.Highlights = append(out.Highlights, fmt.Sprintf("叶菜供应达成率 %.1f%%，保供稳定", k.LeafSupplyRate*100))
	}
	if k.TasksOverdue > 0 {
		out.Risks = append(out.Risks, fmt.Sprintf("逾期未完成任务 %d 项", k.TasksOverdue))
	}
	if k.TasksDone > 0 && k.TaskOnTimeRate >= 0.9 {
		out.Highlights = append(out.Highlights, fmt.Sprintf("任务按时完成率 %.1f%%（已完成 %d 项）", k.TaskOnTimeRate*100, k.TasksDone))
	}
	if k.TasksDone > 0 && k.TaskOnTimeRate < 0.8 {
		out.Risks = append(out.Risks, fmt.Sprintf("任务按时完成率 %.1f%%，低于 80%%", k.TaskOnTimeRate*100))
	}
	if k.RectOverdue > 0 {
		out.Risks = append(out.Risks, fmt.Sprintf("逾期未销项整改 %d 项", k.RectOverdue))
	}
	if k.RectClosed > 0 && k.RectOnTimeRate >= 0.9 {
		out.Highlights = append(out.Highlights, fmt.Sprintf("整改按期销项率 %.1f%%（已销项 %d 项）", k.RectOnTimeRate*100, k.RectClosed))
	}
	if k.LossRate != nil && *k.LossRate > 0.05 {
		out.Risks = append(out.Risks, fmt.Sprintf("累计损耗率 %.1f%%，高于 5%% 关注线", *k.LossRate*100))
	}
	if k.QualityPassRate != nil && *k.QualityPassRate < 0.8 {
		out.Risks = append(out.Risks, fmt.Sprintf("加工质量合格率 %.1f%%，低于 80%%", *k.QualityPassRate*100))
	}
	if out.SalesAmount > 0 {
		out.Highlights = append(out.Highlights, fmt.Sprintf("销售订单 %d 单，金额 %.1f 元", out.SalesOrders, out.SalesAmount))
	}
	if out.StockLossKg > 0 {
		out.Risks = append(out.Risks, fmt.Sprintf("期间库存损耗 %.1f kg", out.StockLossKg))
	}
	if out.TrainingSessions > 0 {
		out.Highlights = append(out.Highlights, fmt.Sprintf("培训 %d 场、参训 %d 人次", out.TrainingSessions, out.TrainingAttendees))
	}
	if out.WarningsIssued > 0 {
		out.Risks = append(out.Risks, fmt.Sprintf("新增纪律警告留痕 %d 条，按流程跟进改进期（不自动处置）", out.WarningsIssued))
	}
	if out.TrialSuccess > 0 {
		out.Highlights = append(out.Highlights, fmt.Sprintf("试种成功 %d 批", out.TrialSuccess))
	}
}

// Cockpit 返回管理驾驶舱：指定周（默认当前周）的指标 + 以该周为终点的近 6 周趋势。
func (s *Service) Cockpit(week string) (dto.ReportCockpit, error) {
	p, err := resolvePeriod(KindWeekly, week)
	if err != nil {
		return dto.ReportCockpit{}, err
	}
	rep, err := s.build(p)
	if err != nil {
		return dto.ReportCockpit{}, err
	}
	out := dto.ReportCockpit{
		Week: p.period, StartDate: rep.StartDate, EndDate: rep.EndDate,
		KPI: rep.KPI, Metrics: rep.Metrics(), Risks: rep.Risks, SalesAmount: rep.SalesAmount,
		GeneratedAt: time.Now(),
	}
	for i := 5; i >= 0; i-- {
		wp, werr := resolvePeriod(KindWeekly, platform.WeekOf(p.start.AddDate(0, 0, -7*i)))
		if werr != nil {
			return out, werr
		}
		pt, perr := s.trendPoint(wp)
		if perr != nil {
			return out, perr
		}
		out.Trend = append(out.Trend, pt)
	}
	if err := s.DB.Raw(`SELECT COUNT(*) FROM report_snapshots`).Scan(&out.SnapshotCount).Error; err != nil {
		return out, err
	}
	return out, nil
}

func (s *Service) trendPoint(p periodRange) (dto.ReportTrendPoint, error) {
	pt := dto.ReportTrendPoint{Week: p.period}
	items, met, shortage, err := s.supplyStats(p.weeks)
	if err != nil {
		return pt, err
	}
	pt.LeafItems, pt.LeafMet, pt.ShortageCount = items, met, shortage
	if items > 0 {
		pt.LeafSupplyRate = float64(met) / float64(items)
	}
	ts, err := s.taskStats(p.start, p.end)
	if err != nil {
		return pt, err
	}
	pt.TasksTotal, pt.TasksDone, pt.TasksOverdue = ts.Total, ts.Done, ts.Overdue
	if ts.Done > 0 {
		pt.TaskOnTimeRate = float64(ts.OnTime) / float64(ts.Done)
	}
	rs, err := s.rectStats(p.start, p.end)
	if err != nil {
		return pt, err
	}
	pt.RectClosed, pt.RectOverdue = rs.Closed, rs.Overdue
	if rs.Closed > 0 {
		pt.RectOnTimeRate = float64(rs.OnTime) / float64(rs.Closed)
	}
	if loss, lerr := (&inventory.Service{DB: s.DB}).LossRate(); lerr == nil {
		pt.LossRate = loss
	}
	if err := s.DB.Raw(`SELECT COALESCE(SUM(amount),0) FROM sales_orders
		WHERE deleted_at IS NULL AND status <> 'cancelled' AND order_date >= ? AND order_date < ?`,
		p.start.Format("2006-01-02"), p.end.Format("2006-01-02")).Scan(&pt.SalesAmount).Error; err != nil {
		return pt, err
	}
	return pt, nil
}

// GenerateSnapshot 生成或刷新指定周期的报表快照（kind+period 唯一，重复生成递增 version）。
func (s *Service) GenerateSnapshot(kind, period string, actor platform.Claims) (dto.ReportSnapshotDTO, error) {
	p, err := resolvePeriod(kind, period)
	if err != nil {
		return dto.ReportSnapshotDTO{}, err
	}
	rep, err := s.build(p)
	if err != nil {
		return dto.ReportSnapshotDTO{}, err
	}
	uid := actor.UserID
	out, err := s.saveSnapshot(rep, &uid)
	if err != nil {
		return out, err
	}
	platform.Audit(s.DB, &uid, "report.snapshot.generate", "report_snapshot", strconv.FormatInt(out.ID, 10),
		map[string]any{"kind": out.Kind, "period": out.Period, "version": out.Version})
	return out, nil
}

func (s *Service) saveSnapshot(rep dto.ReportDTO, generatedBy *int64) (dto.ReportSnapshotDTO, error) {
	raw, err := json.Marshal(rep)
	if err != nil {
		return dto.ReportSnapshotDTO{}, err
	}
	var by any
	if generatedBy != nil {
		by = *generatedBy
	}
	err = s.DB.Exec(`INSERT INTO report_snapshots (kind, period, title, payload, generated_by, generated_at, created_at, updated_at, version)
		VALUES (?, ?, ?, CAST(? AS jsonb), ?, now(), now(), now(), 1)
		ON CONFLICT (kind, period) DO UPDATE SET
			title = EXCLUDED.title,
			payload = EXCLUDED.payload,
			generated_by = EXCLUDED.generated_by,
			generated_at = now(),
			updated_at = now(),
			version = report_snapshots.version + 1`,
		rep.Kind, rep.Period, rep.Title, string(raw), by).Error
	if err != nil {
		return dto.ReportSnapshotDTO{}, err
	}
	return s.resolveSnapshot(rep.Kind, rep.Period)
}

type snapshotRow struct {
	ID            int64     `gorm:"column:id"`
	Kind          string    `gorm:"column:kind"`
	Period        string    `gorm:"column:period"`
	Title         string    `gorm:"column:title"`
	Payload       string    `gorm:"column:payload"`
	GeneratedBy   *int64    `gorm:"column:generated_by"`
	GeneratorName string    `gorm:"column:generator_name"`
	GeneratedAt   time.Time `gorm:"column:generated_at"`
	Version       int       `gorm:"column:version"`
}

func (r snapshotRow) toDTO() dto.ReportSnapshotDTO {
	return dto.ReportSnapshotDTO{
		ID: r.ID, Kind: r.Kind, Period: r.Period, Title: r.Title,
		Payload: json.RawMessage(r.Payload), GeneratedBy: r.GeneratedBy,
		GeneratorName: r.GeneratorName, GeneratedAt: r.GeneratedAt, Version: r.Version,
	}
}

const snapshotSelect = `SELECT s.id, s.kind, s.period, s.title, s.payload::text AS payload, s.generated_by,
	COALESCE(u.display_name,'') AS generator_name, s.generated_at, s.version
	FROM report_snapshots s LEFT JOIN users u ON u.id = s.generated_by`

func (s *Service) resolveSnapshot(kind, period string) (dto.ReportSnapshotDTO, error) {
	var row snapshotRow
	err := s.DB.Raw(snapshotSelect+` WHERE s.kind = ? AND s.period = ?`, kind, period).Scan(&row).Error
	if err != nil {
		return dto.ReportSnapshotDTO{}, err
	}
	if row.ID == 0 {
		return dto.ReportSnapshotDTO{}, errs.NotFound("报表快照不存在")
	}
	return row.toDTO(), nil
}

// Snapshots 返回已保存的报表快照列表（kind 为空返回全部，按生成时间倒序）。
func (s *Service) Snapshots(kind string, limit int) ([]dto.ReportSnapshotDTO, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" && kind != KindWeekly && kind != KindMonthly {
		return nil, errs.BadRequest("kind 仅支持 weekly / monthly")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	rows := make([]snapshotRow, 0)
	q := snapshotSelect
	args := []any{}
	if kind != "" {
		q += ` WHERE s.kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY s.generated_at DESC, s.id DESC LIMIT ?`
	args = append(args, limit)
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.ReportSnapshotDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDTO())
	}
	return out, nil
}

// Export 导出报表 CSV（UTF-8 带 BOM，便于 Excel 直接打开），返回文件名与内容。
func (s *Service) Export(kind, period string) (string, []byte, error) {
	p, err := resolvePeriod(kind, period)
	if err != nil {
		return "", nil, err
	}
	rep, err := s.build(p)
	if err != nil {
		return "", nil, err
	}
	data, err := exportCSV(rep)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("mancha-report-%s-%s.csv", rep.Kind, rep.Period), data, nil
}

func pctText(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }

func pctWithDenom(v float64, hasDenom bool) string {
	if !hasDenom {
		return "—"
	}
	return pctText(v)
}

func pctPtr(v *float64) string {
	if v == nil {
		return "—"
	}
	return pctText(*v)
}

// exportCSV 将报表整理为「模块,指标,数值」三列 CSV。
func exportCSV(rep dto.ReportDTO) ([]byte, error) {
	k := rep.KPI
	rows := [][]string{
		{"报表信息", "类型", dto.KindLabel(rep.Kind)},
		{"报表信息", "周期", rep.Period},
		{"报表信息", "区间", rep.PeriodLabel()},
		{"报表信息", "覆盖周", strings.Join(rep.Weeks, "、")},
		{"绩效指标", "叶菜周供应达成率", pctWithDenom(k.LeafSupplyRate, k.LeafItems > 0)},
		{"绩效指标", "断档次数", strconv.Itoa(k.ShortageCount)},
		{"绩效指标", "任务按时完成率", pctWithDenom(k.TaskOnTimeRate, k.TasksDone > 0)},
		{"绩效指标", "逾期未完成任务", strconv.Itoa(k.TasksOverdue)},
		{"绩效指标", "执行记录完成率", pctWithDenom(k.ExecRecordRate, k.TasksDone > 0)},
		{"绩效指标", "整改按期销项率", pctWithDenom(k.RectOnTimeRate, k.RectClosed > 0)},
		{"绩效指标", "逾期未销项整改", strconv.Itoa(k.RectOverdue)},
		{"绩效指标", "损耗率（累计）", pctPtr(k.LossRate)},
		{"绩效指标", "质量合格率（累计）", pctPtr(k.QualityPassRate)},
		{"绩效指标", "试种成功率（累计）", pctPtr(k.TrialSuccessRate)},
	}
	for _, m := range rep.Metrics() {
		rows = append(rows, []string{"业务数据·" + m.Category, m.Name, m.Value})
	}
	for i, r := range rep.Risks {
		rows = append(rows, []string{"风险提示", fmt.Sprintf("提示 %d", i+1), r})
	}
	for i, h := range rep.Highlights {
		rows = append(rows, []string{"报告要点", fmt.Sprintf("要点 %d", i+1), h})
	}
	rows = append(rows, []string{"元数据", "生成时间", rep.GeneratedAt.Format("2006-01-02 15:04:05")})

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(rows); err != nil {
		return nil, err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RegisterRoutes 注册 M12 报表驾驶舱路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}
	view := platform.RequirePerm(platform.PermReportView)
	manage := platform.RequirePerm(platform.PermReportManage)

	rg.GET("/reports/cockpit", view, func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		out, err := svc.Cockpit(week)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/reports/weekly", view, func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		out, err := svc.Weekly(week)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/reports/monthly", view, func(c *gin.Context) {
		month := c.DefaultQuery("month", time.Now().Format("2006-01"))
		out, err := svc.Monthly(month)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/reports/snapshots", view, func(c *gin.Context) {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
		list, err := svc.Snapshots(c.Query("kind"), limit)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})

	rg.POST("/reports/snapshots", manage, func(c *gin.Context) {
		var req dto.CreateReportSnapshotRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.GenerateSnapshot(req.Kind, req.Period, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/reports/export", view, func(c *gin.Context) {
		kind := c.DefaultQuery("kind", KindWeekly)
		period := c.Query("period")
		if period == "" {
			if strings.EqualFold(kind, KindMonthly) {
				period = time.Now().Format("2006-01")
			} else {
				period = platform.WeekOf(time.Now())
			}
		}
		name, data, err := svc.Export(kind, period)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
		c.Data(200, "text/csv; charset=utf-8", data)
	})
}
