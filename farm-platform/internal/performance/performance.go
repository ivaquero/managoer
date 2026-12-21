// Package performance 对应 M5 绩效与看板：只读业务数据实时计算，不手工填数。
package performance

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/inventory"
	"farm-platform/internal/plan"
	"farm-platform/internal/platform"
	"farm-platform/internal/processing"
	"farm-platform/internal/trial"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
)

type Service struct{ DB *gorm.DB }

type taskStats struct {
	Total    int `gorm:"column:total"`
	Done     int `gorm:"column:done"`
	Overdue  int `gorm:"column:overdue"`
	OnTime   int `gorm:"column:on_time"`
	WithExec int `gorm:"column:with_exec"`
}

type rectStats struct {
	Total     int `gorm:"column:total"`
	Closed    int `gorm:"column:closed"`
	Open      int `gorm:"column:open_cnt"`
	Submitted int `gorm:"column:submitted"`
	Overdue   int `gorm:"column:overdue"`
	OnTime    int `gorm:"column:on_time"`
}

// Summary 汇总叶菜保供与预警（按所选业务周），以及任务执行指标（全部任务，避免跨周任务被漏计）。
// 供应口径：草稿周读 M1 实时汇总，已发布周读发布快照；无需求品种（demand_kg=0）不计入达成率分母与断档数。
func (s *Service) Summary(week string) (dto.DashboardSummary, error) {
	out := dto.DashboardSummary{
		Week: week, Warnings: []string{}, GeneratedAt: time.Now(),
	}
	wp, err := (&plan.Service{DB: s.DB}).Weekly(week)
	if err != nil {
		return out, err
	}
	for _, r := range wp.Supply {
		if r.Status == "shortage" {
			out.ShortageCount++
		}
		// 叶菜周供应达成率：第一梯队且有需求（demand_kg > 0）的品种中 status != shortage 的占比。
		if r.Tier == "第一梯队" && r.DemandKg > 0 {
			out.LeafItems++
			if r.Status != "shortage" {
				out.LeafMet++
			}
		}
	}
	out.Warnings = append(out.Warnings, plan.BuildWarnings(wp.Supply, wp.DemandRef)...)
	if out.LeafItems > 0 {
		out.LeafSupplyRate = float64(out.LeafMet) / float64(out.LeafItems)
	}

	var st taskStats
	err = s.DB.Raw(`SELECT COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'done') AS done,
		COUNT(*) FILTER (WHERE status IN ('pending','in_progress') AND due_date < CURRENT_DATE) AS overdue,
		COUNT(*) FILTER (WHERE status = 'done' AND completed_at IS NOT NULL AND completed_at::date <= due_date) AS on_time,
		COUNT(*) FILTER (WHERE status = 'done' AND EXISTS (
			SELECT 1 FROM execution_records er WHERE er.task_id = tasks.id AND er.deleted_at IS NULL)) AS with_exec
		FROM tasks WHERE deleted_at IS NULL`).Scan(&st).Error
	if err != nil {
		return out, err
	}
	out.TasksTotal, out.TasksDone, out.TasksOverdue = st.Total, st.Done, st.Overdue
	if st.Done > 0 {
		out.TaskOnTimeRate = float64(st.OnTime) / float64(st.Done)
		out.ExecRecordRate = float64(st.WithExec) / float64(st.Done)
	}
	if st.Overdue > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("逾期未完成任务 %d 项", st.Overdue))
	}

	// M4 整改指标：按期销项率 = 已销项且复查日期不晚于期限的整改单 / 已销项整改单；
	// 逾期未销项 = 未销项且期限已过；待复查 = 已提交整改等待复查。
	var rs rectStats
	err = s.DB.Raw(`SELECT COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'closed') AS closed,
		COUNT(*) FILTER (WHERE status <> 'closed') AS open_cnt,
		COUNT(*) FILTER (WHERE status = 'submitted') AS submitted,
		COUNT(*) FILTER (WHERE status <> 'closed' AND due_date < CURRENT_DATE) AS overdue,
		COUNT(*) FILTER (WHERE status = 'closed' AND reviewed_at IS NOT NULL AND reviewed_at::date <= due_date) AS on_time
		FROM rectifications WHERE deleted_at IS NULL`).Scan(&rs).Error
	if err != nil {
		return out, err
	}
	out.RectTotal, out.RectClosed, out.RectOpen, out.RectSubmitted, out.RectOverdue = rs.Total, rs.Closed, rs.Open, rs.Submitted, rs.Overdue
	if rs.Closed > 0 {
		out.RectOnTimeRate = float64(rs.OnTime) / float64(rs.Closed)
	}
	if rs.Overdue > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("逾期未销项整改 %d 项", rs.Overdue))
	}
	if rs.Submitted > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("待复查整改 %d 项", rs.Submitted))
	}
	// M6/M8/M11 的 P1 指标：只读业务流水实时聚合，无数据时保留 nil。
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

// RegisterRoutes 注册 M5 看板路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}
	rg.GET("/dashboard/summary", platform.RequirePerm(platform.PermDashboardView), func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		if _, _, err := platform.WeekRange(week); err != nil {
			platform.Fail(c, errs.BadRequest(err.Error()))
			return
		}
		sum, err := svc.Summary(week)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, sum)
	})
	// M5 绩效明细：按人/地块/品种下钻，只读业务数据。
	rg.GET("/dashboard/breakdown", platform.RequirePerm(platform.PermDashboardView), func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		if _, _, err := platform.WeekRange(week); err != nil {
			platform.Fail(c, errs.BadRequest(err.Error()))
			return
		}
		out, err := svc.Breakdown(week)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
