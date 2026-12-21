package plan

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
)

// reviewText 校验复盘结论长度，去除首尾空白。
func reviewText(field, s string, maxRunes int) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > maxRunes {
		return "", errs.BadRequest(fmt.Sprintf("%s不能超过 %d 字", field, maxRunes))
	}
	return s, nil
}

// reviewStats 与 M5 看板同口径：任务/整改指标统计全部未删除记录，避免跨周任务被漏计。
type reviewStats struct {
	TasksTotal   int `gorm:"column:tasks_total"`
	TasksDone    int `gorm:"column:tasks_done"`
	TasksOverdue int `gorm:"column:tasks_overdue"`
	TasksOnTime  int `gorm:"column:tasks_on_time"`
	WithExec     int `gorm:"column:with_exec"`
	RectTotal    int `gorm:"column:rect_total"`
	RectClosed   int `gorm:"column:rect_closed"`
	RectOverdue  int `gorm:"column:rect_overdue"`
	RectOnTime   int `gorm:"column:rect_on_time"`
}

func (s *Service) reviewStats() (reviewStats, error) {
	var st reviewStats
	err := s.DB.Raw(`SELECT
		(SELECT COUNT(*) FROM tasks WHERE deleted_at IS NULL) AS tasks_total,
		(SELECT COUNT(*) FROM tasks WHERE deleted_at IS NULL AND status = 'done') AS tasks_done,
		(SELECT COUNT(*) FROM tasks WHERE deleted_at IS NULL AND status IN ('pending','in_progress') AND due_date < CURRENT_DATE) AS tasks_overdue,
		(SELECT COUNT(*) FROM tasks WHERE deleted_at IS NULL AND status = 'done' AND completed_at IS NOT NULL AND completed_at::date <= due_date) AS tasks_on_time,
		(SELECT COUNT(*) FROM tasks t WHERE t.deleted_at IS NULL AND t.status = 'done' AND EXISTS (
			SELECT 1 FROM execution_records er WHERE er.task_id = t.id AND er.deleted_at IS NULL)) AS with_exec,
		(SELECT COUNT(*) FROM rectifications WHERE deleted_at IS NULL) AS rect_total,
		(SELECT COUNT(*) FROM rectifications WHERE deleted_at IS NULL AND status = 'closed') AS rect_closed,
		(SELECT COUNT(*) FROM rectifications WHERE deleted_at IS NULL AND status <> 'closed' AND due_date < CURRENT_DATE) AS rect_overdue,
		(SELECT COUNT(*) FROM rectifications WHERE deleted_at IS NULL AND status = 'closed' AND reviewed_at IS NOT NULL AND reviewed_at::date <= due_date) AS rect_on_time`).Scan(&st).Error
	return st, err
}

type reviewHarvestRow struct {
	PlanID      int64    `gorm:"column:plan_id"`
	PlotName    string   `gorm:"column:plot_name"`
	VarietyName string   `gorm:"column:variety_name"`
	ExpectedKg  float64  `gorm:"column:expected_kg"`
	AutoActual  *float64 `gorm:"column:auto_actual"`
	Confirmed   *float64 `gorm:"column:confirmed"`
}

func (s *Service) reviewHarvests(week string) ([]dto.ReviewHarvest, error) {
	rows := make([]reviewHarvestRow, 0)
	err := s.DB.Raw(`SELECT pp.id AS plan_id,
		COALESCE(p.name, '') AS plot_name, COALESCE(v.name, '') AS variety_name,
		pp.expected_harvest_kg AS expected_kg, pp.actual_harvest_kg AS auto_actual,
		(SELECT (elem->>'kg')::numeric FROM week_reviews rh,
			jsonb_array_elements(rh.confirmed_harvest) elem
			WHERE rh.week = pp.week AND (elem->>'plan_id')::bigint = pp.id LIMIT 1) AS confirmed
		FROM planting_plans pp
		LEFT JOIN plots p ON p.id = pp.plot_id AND p.deleted_at IS NULL
		LEFT JOIN varieties v ON v.id = pp.variety_id AND v.deleted_at IS NULL
		WHERE pp.week = ? AND pp.deleted_at IS NULL
		ORDER BY pp.id`, week).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]dto.ReviewHarvest, 0, len(rows))
	for _, r := range rows {
		suggested := r.ExpectedKg
		if r.AutoActual != nil {
			suggested = *r.AutoActual
		}
		confirmed := r.Confirmed
		if confirmed != nil {
			suggested = *confirmed
		}
		out = append(out, dto.ReviewHarvest{
			PlanID: r.PlanID, PlotName: r.PlotName, VarietyName: r.VarietyName,
			ExpectedKg: Round1(r.ExpectedKg), AutoActualKg: r.AutoActual, ConfirmedKg: confirmed,
			SuggestedKg: Round1(suggested),
		})
	}
	return out, nil
}

// DraftReview 汇总 M1-M5 当周数据生成复盘草案，纯只读不落库。
func (s *Service) DraftReview(week string) (dto.WeekReviewDraft, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.WeekReviewDraft{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	out := dto.WeekReviewDraft{Week: week, Warnings: []string{}, GeneratedAt: time.Now()}
	wr, err := ensureWeek(s.DB, week)
	if err != nil {
		return out, err
	}
	out.WeekStatus, out.Version = wr.Status, wr.Version
	sc, err := computeSupply(s.DB, wr)
	if err != nil {
		return out, err
	}
	out.DemandRef, out.Supply = sc.Ref, sc.Supply
	out.Warnings = append(out.Warnings, BuildWarnings(sc.Supply, sc.Ref)...)
	harvests, err := s.reviewHarvests(week)
	if err != nil {
		return out, err
	}
	out.Harvests = harvests
	st, err := s.reviewStats()
	if err != nil {
		return out, err
	}
	out.TasksTotal, out.TasksDone, out.TasksOverdue = st.TasksTotal, st.TasksDone, st.TasksOverdue
	out.RectTotal, out.RectClosed, out.RectOverdue = st.RectTotal, st.RectClosed, st.RectOverdue
	if st.TasksDone > 0 {
		out.TaskOnTimeRate = float64(st.TasksOnTime) / float64(st.TasksDone)
		out.ExecRecordRate = float64(st.WithExec) / float64(st.TasksDone)
	}
	if st.RectClosed > 0 {
		out.RectOnTimeRate = float64(st.RectOnTime) / float64(st.RectClosed)
	}
	if st.TasksOverdue > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("逾期未完成任务 %d 项", st.TasksOverdue))
	}
	if st.RectOverdue > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("逾期未销项整改 %d 项", st.RectOverdue))
	}
	var rev struct {
		Decisions  string    `gorm:"column:decisions"`
		ReviewedAt time.Time `gorm:"column:reviewed_at"`
	}
	err = s.DB.Raw(`SELECT decisions, reviewed_at FROM week_reviews WHERE week = ?`, week).Scan(&rev).Error
	if err != nil {
		return out, err
	}
	if !rev.ReviewedAt.IsZero() {
		out.Reviewed, out.ReviewedAt, out.Decisions = true, &rev.ReviewedAt, rev.Decisions
	}
	return out, nil
}

// validateReviewConfirms 校验采收确认：计划行 ID 正数、kg 非负、同一行不重复。
func validateReviewConfirms(confirms []dto.HarvestConfirm) error {
	seen := map[int64]bool{}
	for _, cf := range confirms {
		if cf.PlanID <= 0 || cf.Kg < 0 {
			return errs.BadRequest("采收确认参数不合法")
		}
		if seen[cf.PlanID] {
			return errs.BadRequest("同一计划行重复确认")
		}
		seen[cf.PlanID] = true
	}
	return nil
}

// SubmitReview 提交周复盘：校验已发布周与版本，确认实际采收量回写 M2 计划行，周状态转 closed 并锁定。
func (s *Service) SubmitReview(week string, req dto.WeekReviewSubmitRequest, actor platform.Claims) (dto.WeekReviewResult, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.WeekReviewResult{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if req.Version <= 0 {
		return dto.WeekReviewResult{}, errs.BadRequest("缺少周计划版本号 version")
	}
	decisions, err := reviewText("复盘结论", req.Decisions, 2000)
	if err != nil {
		return dto.WeekReviewResult{}, err
	}
	if err := validateReviewConfirms(req.HarvestConfirms); err != nil {
		return dto.WeekReviewResult{}, err
	}
	out := dto.WeekReviewResult{Week: week, Status: StatusClosed, Warnings: []string{}}
	now := time.Now()
	var events []sse.Event
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, week)
		if err != nil {
			return err
		}
		if wr.Status != StatusPublished {
			return errs.Conflict("仅已发布的周计划可提交复盘")
		}
		if wr.Version != req.Version {
			return errs.Conflict("周计划版本已变化，请刷新后重试")
		}
		// 确认值回写：kg <= 0 视为清空（供应回退预计值），与 M3 syncPlanActual 口径一致。
		confirmJSON := make([]dto.HarvestConfirm, 0, len(req.HarvestConfirms))
		for _, cf := range req.HarvestConfirms {
			var cnt int64
			if err := tx.Raw(`SELECT COUNT(*) FROM planting_plans WHERE id = ? AND week = ? AND deleted_at IS NULL`, cf.PlanID, week).Scan(&cnt).Error; err != nil {
				return err
			}
			if cnt == 0 {
				return errs.BadRequest("确认的计划行不属于该周或已删除")
			}
			var actual any
			if cf.Kg > 0 {
				actual = Round1(cf.Kg)
			}
			if err := tx.Exec(`UPDATE planting_plans SET actual_harvest_kg = ?, updated_at = ?, updated_by = ? WHERE id = ?`,
				actual, now, actor.UserID, cf.PlanID).Error; err != nil {
				return err
			}
			confirmJSON = append(confirmJSON, cf)
		}
		if err := tx.Exec(`INSERT INTO week_reviews (week, status, decisions, confirmed_harvest, reviewed_by, reviewed_at, created_at, updated_at)
			VALUES (?, 'submitted', ?, CAST(? AS jsonb), ?, ?, ?, ?)`, week, decisions, mustJSON(confirmJSON), actor.UserID, now, now, now).Error; err != nil {
			return err
		}
		newVersion := wr.Version + 1
		if err := tx.Exec(`UPDATE plan_weeks SET status = ?, reviewed_at = ?, reviewed_by = ?, updated_at = ?, version = ? WHERE week = ?`,
			StatusClosed, now, actor.UserID, now, newVersion, week).Error; err != nil {
			return err
		}
		out.Version, out.ReviewedAt, out.ConfirmedRows = newVersion, now, len(confirmJSON)
		wr.Status, wr.Version = StatusClosed, newVersion
		after, err := computeSupply(tx, wr)
		if err != nil {
			return err
		}
		out.Warnings = BuildWarnings(after.Supply, after.Ref)
		uid := actor.UserID
		platform.Audit(tx, &uid, "plan.week.review", "plan_week", week, map[string]any{
			"from_version": wr.Version - 1, "confirmed_rows": len(confirmJSON), "decisions": decisions,
		})
		body := fmt.Sprintf("周计划 %s 已复盘关闭，确认采收 %d 行", week, len(confirmJSON))
		if len(out.Warnings) > 0 {
			body += "；预警：" + strings.Join(out.Warnings, "；")
		}
		events = append(events, sse.Event{
			Topic: "warning", Type: "plan.week.reviewed",
			Title: fmt.Sprintf("周计划 %s 已完成复盘", week), Body: body,
		})
		return nil
	})
	if err != nil {
		return dto.WeekReviewResult{}, err
	}
	s.publishEvents(events)
	return out, nil
}

// ReopenWeek 撤回复盘：closed → published，作废复盘记录以便重新提交（管理者显式动作）。
func (s *Service) ReopenWeek(week string, req dto.PlanWeekActionRequest, actor platform.Claims) (dto.PlanWeekResult, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.PlanWeekResult{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if req.Version <= 0 {
		return dto.PlanWeekResult{}, errs.BadRequest("缺少周计划版本号 version")
	}
	out := dto.PlanWeekResult{Week: week, Status: StatusPublished}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, week)
		if err != nil {
			return err
		}
		if wr.Status != StatusClosed {
			return errs.Conflict("该周计划未关闭，无需撤回复盘")
		}
		if wr.Version != req.Version {
			return errs.Conflict("周计划版本已变化，请刷新后重试")
		}
		if err := tx.Exec(`DELETE FROM week_reviews WHERE week = ?`, week).Error; err != nil {
			return err
		}
		newVersion := wr.Version + 1
		if err := tx.Exec(`UPDATE plan_weeks SET status = ?, reviewed_at = NULL, reviewed_by = NULL,
			updated_at = now(), version = ? WHERE week = ?`, StatusPublished, newVersion, week).Error; err != nil {
			return err
		}
		out.Version = newVersion
		uid := actor.UserID
		platform.Audit(tx, &uid, "plan.week.reopen", "plan_week", week, map[string]any{"from_version": wr.Version})
		return nil
	})
	if err != nil {
		return dto.PlanWeekResult{}, err
	}
	return out, nil
}

// mustJSON 将确认列表序列化为 JSON 文本；仅用于本包内的结构化写入。
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// RegisterReviewRoutes 注册周复盘路由（草案读取 + 提交关闭）。
func RegisterReviewRoutes(rg *gin.RouterGroup, db *gorm.DB, hub *sse.Hub) {
	svc := &Service{DB: db, Hub: hub}
	rg.GET("/plan-weeks/:week/review", platform.RequirePerm(platform.PermPlanView), func(c *gin.Context) {
		draft, err := svc.DraftReview(c.Param("week"))
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, draft)
	})
	rg.POST("/plan-weeks/:week/review", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		var req dto.WeekReviewSubmitRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		res, err := svc.SubmitReview(c.Param("week"), req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, res)
	})
	rg.POST("/plan-weeks/:week/reopen", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		var req dto.PlanWeekActionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		res, err := svc.ReopenWeek(c.Param("week"), req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, res)
	})
}
