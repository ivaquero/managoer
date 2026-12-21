package performance

import (
	"time"

	"farm-platform/internal/inventory"
	"farm-platform/internal/plan"
	"farm-platform/internal/processing"
	"farm-platform/internal/trial"
	"farm-platform/pkg/dto"
)

// dimSpec 描述一个绩效明细维度的分组列与连接、名称来源。
type dimSpec struct {
	key    string // by_user / by_plot / by_variety
	group  string // 任务侧分组表达式（基于别名 t / pp）
	joinPP string // 任务侧是否需要 join planting_plans
	// rectGroup 整改侧分组表达式（基于别名 r / i / rp）
	rectGroup string
	rectJoin  string
}

var dimSpecs = []dimSpec{
	{
		key: "by_user", group: "t.assignee_id",
		rectGroup: "r.assignee_id",
	},
	{
		key: "by_plot", group: "pp.plot_id", joinPP: "LEFT JOIN planting_plans pp ON pp.id = t.plan_id AND pp.deleted_at IS NULL",
		rectGroup: "i.plot_id", rectJoin: "LEFT JOIN inspections i ON i.id = r.inspection_id AND i.deleted_at IS NULL",
	},
	{
		key: "by_variety", group: "pp.variety_id", joinPP: "LEFT JOIN planting_plans pp ON pp.id = t.plan_id AND pp.deleted_at IS NULL",
		// 品种维度整改经检查单关联任务→计划→品种；无任务关联的检查单不计入品种维度。
		rectGroup: "rp.variety_id",
		rectJoin:  "LEFT JOIN inspections i ON i.id = r.inspection_id AND i.deleted_at IS NULL LEFT JOIN tasks rt ON rt.id = i.task_id AND rt.deleted_at IS NULL LEFT JOIN planting_plans rp ON rp.id = rt.plan_id AND rp.deleted_at IS NULL",
	},
}

// detailRow 是单个维度一行聚合的原始扫描结果。
type detailRow struct {
	DimID      int64   `gorm:"column:dim_id"`
	DimName    string  `gorm:"column:dim_name"`
	Total      int     `gorm:"column:total"`
	Done       int     `gorm:"column:done"`
	Overdue    int     `gorm:"column:overdue"`
	OnTime     int     `gorm:"column:on_time"`
	WithExec   int     `gorm:"column:with_exec"`
	ExecKg     float64 `gorm:"column:exec_kg"`
	RectTotal  int     `gorm:"column:rect_total"`
	RectClosed int     `gorm:"column:rect_closed"`
	RectOnTime int     `gorm:"column:rect_on_time"`
}

func (r detailRow) toDTO() dto.PerformanceDetail {
	d := dto.PerformanceDetail{
		DimID: r.DimID, DimName: r.DimName,
		TasksTotal: r.Total, TasksDone: r.Done, TasksOverdue: r.Overdue,
		ExecKg: r.ExecKg, RectTotal: r.RectTotal, RectClosed: r.RectClosed,
	}
	if r.Done > 0 {
		d.TaskOnTimeRate = float64(r.OnTime) / float64(r.Done)
		d.ExecRecordRate = float64(r.WithExec) / float64(r.Done)
	}
	if r.RectClosed > 0 {
		d.RectOnTimeRate = float64(r.RectOnTime) / float64(r.RectClosed)
	}
	return d
}

func nameExpr(dim string) string {
	switch dim {
	case "by_user":
		return "COALESCE(u.display_name, '')"
	case "by_plot":
		return "COALESCE(pl.name, '')"
	case "by_variety":
		return "COALESCE(v.name, '')"
	}
	return "''"
}

// taskAggQuery 按维度聚合任务与执行量。执行量用相关子查询，避免与任务行 join 造成重复计数。
func taskAggQuery(spec dimSpec) string {
	join := spec.joinPP
	nameJoin := ""
	switch spec.key {
	case "by_user":
		nameJoin = "LEFT JOIN users u ON u.id = " + spec.group
	case "by_plot":
		nameJoin = "LEFT JOIN plots pl ON pl.id = " + spec.group
	case "by_variety":
		nameJoin = "LEFT JOIN varieties v ON v.id = " + spec.group
	}
	return `SELECT ` + spec.group + ` AS dim_id, ` + nameExpr(spec.key) + ` AS dim_name,
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE t.status = 'done') AS done,
		COUNT(*) FILTER (WHERE t.status IN ('pending','in_progress') AND t.due_date < CURRENT_DATE) AS overdue,
		COUNT(*) FILTER (WHERE t.status = 'done' AND t.completed_at IS NOT NULL AND t.completed_at::date <= t.due_date) AS on_time,
		COUNT(*) FILTER (WHERE t.status = 'done' AND EXISTS (
			SELECT 1 FROM execution_records er WHERE er.task_id = t.id AND er.deleted_at IS NULL)) AS with_exec,
		COALESCE(SUM((SELECT COALESCE(SUM(er2.quantity_kg), 0) FROM execution_records er2
			WHERE er2.task_id = t.id AND er2.deleted_at IS NULL)), 0) AS exec_kg
		FROM tasks t ` + join + ` ` + nameJoin + `
		WHERE t.deleted_at IS NULL AND ` + spec.group + ` IS NOT NULL
		GROUP BY ` + spec.group + `, ` + nameExpr(spec.key) + `
		ORDER BY ` + spec.group
}

// rectAggQuery 按维度聚合整改单（按期销项率口径与看板一致）。
func rectAggQuery(spec dimSpec) string {
	return `SELECT ` + spec.rectGroup + ` AS dim_id, COUNT(*) AS rect_total,
		COUNT(*) FILTER (WHERE r.status = 'closed') AS rect_closed,
		COUNT(*) FILTER (WHERE r.status = 'closed' AND r.reviewed_at IS NOT NULL AND r.reviewed_at::date <= r.due_date) AS rect_on_time
		FROM rectifications r ` + spec.rectJoin + `
		WHERE r.deleted_at IS NULL AND ` + spec.rectGroup + ` IS NOT NULL
		GROUP BY ` + spec.rectGroup
}

// Breakdown 返回按人/地块/品种的绩效明细；品种维度附带周供应口径（复用 M2 计划供应）。
func (s *Service) Breakdown(week string) (dto.PerformanceBreakdown, error) {
	out := dto.PerformanceBreakdown{
		Week: week, ByUser: []dto.PerformanceDetail{}, ByPlot: []dto.PerformanceDetail{},
		ByVariety: []dto.PerformanceDetail{}, GeneratedAt: time.Now(),
	}
	// 品种供应口径（与看板同源），仅按品种维度回填。
	wp, err := (&plan.Service{DB: s.DB}).Weekly(week)
	if err != nil {
		return out, err
	}
	supplyByVariety := make(map[int64]dto.SupplyRow, len(wp.Supply))
	for _, r := range wp.Supply {
		supplyByVariety[r.VarietyID] = r
	}

	for _, spec := range dimSpecs {
		rows := make([]detailRow, 0)
		if err := s.DB.Raw(taskAggQuery(spec)).Scan(&rows).Error; err != nil {
			return out, err
		}
		// 整改侧按 dim_id 建索引，合并到任务行；任务为空但整改存在的维度也需保留。
		rectRows := make([]detailRow, 0)
		if err := s.DB.Raw(rectAggQuery(spec)).Scan(&rectRows).Error; err != nil {
			return out, err
		}
		rectByID := make(map[int64]detailRow, len(rectRows))
		for _, rr := range rectRows {
			rectByID[rr.DimID] = rr
		}
		merged := make(map[int64]dto.PerformanceDetail, len(rows))
		for _, row := range rows {
			d := row.toDTO()
			if rr, ok := rectByID[row.DimID]; ok {
				d.RectTotal, d.RectClosed = rr.RectTotal, rr.RectClosed
				if rr.RectClosed > 0 {
					d.RectOnTimeRate = float64(rr.RectOnTime) / float64(rr.RectClosed)
				}
			}
			merged[row.DimID] = d
		}
		for id, rr := range rectByID {
			if _, ok := merged[id]; ok {
				continue
			}
			d := dto.PerformanceDetail{DimID: id, RectTotal: rr.RectTotal, RectClosed: rr.RectClosed}
			if rr.RectClosed > 0 {
				d.RectOnTimeRate = float64(rr.RectOnTime) / float64(rr.RectClosed)
			}
			// 补名称。
			var name string
			_ = s.DB.Raw(`SELECT `+nameExpr(spec.key)+` FROM `+dimNameTable(spec.key)+` WHERE id = ?`, id).Scan(&name).Error
			d.DimName = name
			merged[id] = d
		}
		list := make([]dto.PerformanceDetail, 0, len(merged))
		for _, d := range merged {
			if spec.key == "by_variety" {
				if sr, ok := supplyByVariety[d.DimID]; ok {
					demand, expected, supply, shortage := sr.DemandKg, sr.PlannedHarvestKg, sr.SupplyKg, sr.ShortageKg
					d.DemandKg, d.ExpectedKg, d.SupplyKg, d.ShortageKg = &demand, &expected, &supply, &shortage
					d.SupplyStatus = sr.Status
				}
			}
			list = append(list, d)
		}
		sortDetails(list)
		switch spec.key {
		case "by_user":
			out.ByUser = list
		case "by_plot":
			out.ByPlot = list
		case "by_variety":
			out.ByVariety = list
		}
	}
	// P1 指标：与 Summary 同源，只读 M6/M8/M11 业务数据实时聚合。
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
	out.LossRate, out.QualityPassRate, out.TrialSuccessRate = loss, quality, success
	return out, nil
}

func dimNameTable(dim string) string {
	switch dim {
	case "by_user":
		return "users"
	case "by_plot":
		return "plots"
	case "by_variety":
		return "varieties"
	}
	return ""
}

func sortDetails(list []dto.PerformanceDetail) {
	// 按 DimID 稳定升序，保证每次汇总顺序一致，便于快照与契约断言。
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].DimID < list[j-1].DimID; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}
