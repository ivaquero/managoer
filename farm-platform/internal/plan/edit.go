package plan

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
	"farm-platform/pkg/validate"
)

// lockWeek 在事务内确保周头存在并加行锁（SELECT ... FOR UPDATE），用于发布/撤回/刷新与计划行写入。
func lockWeek(tx *gorm.DB, week string) (weekRow, error) {
	if err := tx.Exec(`INSERT INTO plan_weeks (week, status, created_at, updated_at, version)
		VALUES (?, 'draft', now(), now(), 1) ON CONFLICT (week) DO NOTHING`, week).Error; err != nil {
		return weekRow{}, err
	}
	var wr weekRow
	if err := tx.Raw(`SELECT week, status, version, demand_snapshot_at, published_at
		FROM plan_weeks WHERE week = ? FOR UPDATE`, week).Scan(&wr).Error; err != nil {
		return weekRow{}, err
	}
	if wr.Week == "" {
		return weekRow{}, errs.Internal("周计划头初始化失败")
	}
	return wr, nil
}

func parseDateField(field, v string) (time.Time, error) {
	if err := validate.Date(field, v); err != nil {
		return time.Time{}, err
	}
	return time.ParseInLocation("2006-01-02", v, time.Local)
}

func validatePlanDates(sow, transplant, harvestStart, harvestEnd time.Time) error {
	if sow.After(transplant) || !transplant.Before(harvestStart) || harvestStart.After(harvestEnd) {
		return errs.BadRequest("日期顺序应为 播种 ≤ 定植 < 采收开始 ≤ 采收结束")
	}
	return nil
}

func validatePlanRefs(db *gorm.DB, plotID, varietyID int64, ownerID *int64) error {
	var n int64
	if plotID <= 0 {
		return errs.BadRequest("请选择地块")
	}
	if err := db.Table("plots").Where("id = ? AND deleted_at IS NULL", plotID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.BadRequest("地块不存在")
	}
	if varietyID <= 0 {
		return errs.BadRequest("请选择品种")
	}
	if err := db.Table("varieties").Where("id = ? AND deleted_at IS NULL", varietyID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.BadRequest("品种不存在")
	}
	if ownerID != nil && *ownerID > 0 {
		if err := db.Table("users").Where("id = ? AND active = TRUE", *ownerID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return errs.BadRequest("责任人不存在或已停用")
		}
	}
	return nil
}

func validateArea(v float64) error {
	if err := validate.Positive("面积（亩）", v); err != nil {
		return err
	}
	if v > 10000 {
		return errs.BadRequest("面积（亩）超出合理范围")
	}
	return nil
}

func validateExpectedHarvest(v float64) error {
	if err := validate.Positive("预计可采收量", v); err != nil {
		return err
	}
	if v > 1000000 {
		return errs.BadRequest("预计可采收量超出合理范围")
	}
	return nil
}

func validateDestination(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 50 {
		return "", errs.BadRequest("去向不能超过 50 字")
	}
	return s, nil
}

const planPublishedMsg = "该周计划已发布，请先撤回发布后再调整计划行"

// CreateRow 在草稿周新增一条计划行；已发布/已关闭周禁止新增。
func (s *Service) CreateRow(req dto.PlanRowRequest, actor platform.Claims) (dto.PlanRow, error) {
	week := normalizeWeek(req.Week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.PlanRow{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if err := validateArea(req.AreaMu); err != nil {
		return dto.PlanRow{}, err
	}
	if err := validateExpectedHarvest(req.ExpectedHarvestKg); err != nil {
		return dto.PlanRow{}, err
	}
	sow, err := parseDateField("播种日期", req.SowDate)
	if err != nil {
		return dto.PlanRow{}, err
	}
	transplant, err := parseDateField("定植日期", req.TransplantDate)
	if err != nil {
		return dto.PlanRow{}, err
	}
	hs, err := parseDateField("采收开始日期", req.HarvestStart)
	if err != nil {
		return dto.PlanRow{}, err
	}
	he, err := parseDateField("采收结束日期", req.HarvestEnd)
	if err != nil {
		return dto.PlanRow{}, err
	}
	if err := validatePlanDates(sow, transplant, hs, he); err != nil {
		return dto.PlanRow{}, err
	}
	dest, err := validateDestination(req.Destination)
	if err != nil {
		return dto.PlanRow{}, err
	}
	owner := req.OwnerUserID
	if owner != nil && *owner <= 0 {
		owner = nil
	}
	if err := validatePlanRefs(s.DB, req.PlotID, req.VarietyID, owner); err != nil {
		return dto.PlanRow{}, err
	}

	var newID int64
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, week)
		if err != nil {
			return err
		}
		if wr.Status != StatusDraft {
			return errs.Conflict(planPublishedMsg)
		}
		uid := actor.UserID
		p := platform.PlantingPlan{
			Week: week, PlotID: req.PlotID, VarietyID: req.VarietyID, AreaMu: req.AreaMu,
			SowDate: &sow, TransplantDate: &transplant, HarvestStart: &hs, HarvestEnd: &he,
			OwnerUserID: owner, ExpectedHarvestKg: Round1(req.ExpectedHarvestKg), Destination: dest,
			CreatedBy: &uid, UpdatedBy: &uid, Version: 1,
		}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		newID = p.ID
		platform.Audit(tx, &uid, "plan.row.create", "planting_plan", strconv.FormatInt(p.ID, 10), map[string]any{
			"week": week, "plot_id": p.PlotID, "variety_id": p.VarietyID, "expected_harvest_kg": p.ExpectedHarvestKg,
		})
		return nil
	})
	if err != nil {
		return dto.PlanRow{}, err
	}
	return s.rowByID(newID)
}

func findPlanError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errs.NotFound("计划行不存在")
	}
	return err
}

// UpdateRow 修改草稿周的计划行；已发布/已关闭周禁止修改。
func (s *Service) UpdateRow(id int64, req dto.UpdatePlanRowRequest, actor platform.Claims) (dto.PlanRow, error) {
	var existing platform.PlantingPlan
	if err := s.DB.First(&existing, id).Error; err != nil {
		return dto.PlanRow{}, findPlanError(err)
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, existing.Week)
		if err != nil {
			return err
		}
		if wr.Status != StatusDraft {
			return errs.Conflict(planPublishedMsg)
		}
		var p platform.PlantingPlan
		if err := tx.First(&p, id).Error; err != nil {
			return findPlanError(err)
		}
		if req.PlotID != nil {
			p.PlotID = *req.PlotID
		}
		if req.VarietyID != nil {
			p.VarietyID = *req.VarietyID
		}
		if req.AreaMu != nil {
			if err := validateArea(*req.AreaMu); err != nil {
				return err
			}
			p.AreaMu = *req.AreaMu
		}
		if req.ExpectedHarvestKg != nil {
			if err := validateExpectedHarvest(*req.ExpectedHarvestKg); err != nil {
				return err
			}
			p.ExpectedHarvestKg = Round1(*req.ExpectedHarvestKg)
		}
		if req.SowDate != nil {
			d, err := parseDateField("播种日期", *req.SowDate)
			if err != nil {
				return err
			}
			p.SowDate = &d
		}
		if req.TransplantDate != nil {
			d, err := parseDateField("定植日期", *req.TransplantDate)
			if err != nil {
				return err
			}
			p.TransplantDate = &d
		}
		if req.HarvestStart != nil {
			d, err := parseDateField("采收开始日期", *req.HarvestStart)
			if err != nil {
				return err
			}
			p.HarvestStart = &d
		}
		if req.HarvestEnd != nil {
			d, err := parseDateField("采收结束日期", *req.HarvestEnd)
			if err != nil {
				return err
			}
			p.HarvestEnd = &d
		}
		if req.OwnerUserID != nil {
			if *req.OwnerUserID <= 0 {
				p.OwnerUserID = nil
			} else {
				o := *req.OwnerUserID
				p.OwnerUserID = &o
			}
		}
		if req.Destination != nil {
			dest, err := validateDestination(*req.Destination)
			if err != nil {
				return err
			}
			p.Destination = dest
		}
		if p.SowDate == nil || p.TransplantDate == nil || p.HarvestStart == nil || p.HarvestEnd == nil {
			return errs.BadRequest("播种、定植、采收开始与结束日期均不能为空")
		}
		if err := validatePlanDates(*p.SowDate, *p.TransplantDate, *p.HarvestStart, *p.HarvestEnd); err != nil {
			return err
		}
		if err := validatePlanRefs(tx, p.PlotID, p.VarietyID, p.OwnerUserID); err != nil {
			return err
		}
		uid := actor.UserID
		updates := map[string]any{
			"plot_id": p.PlotID, "variety_id": p.VarietyID, "area_mu": p.AreaMu,
			"sow_date": p.SowDate, "transplant_date": p.TransplantDate,
			"harvest_start": p.HarvestStart, "harvest_end": p.HarvestEnd,
			"owner_user_id": p.OwnerUserID, "expected_harvest_kg": p.ExpectedHarvestKg,
			"destination": p.Destination, "updated_by": uid, "updated_at": time.Now(),
			"version": gorm.Expr("version + 1"),
		}
		res := tx.Model(&platform.PlantingPlan{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("计划行不存在")
		}
		platform.Audit(tx, &uid, "plan.row.update", "planting_plan", strconv.FormatInt(id, 10), map[string]any{
			"week": p.Week, "plot_id": p.PlotID, "variety_id": p.VarietyID, "expected_harvest_kg": p.ExpectedHarvestKg,
		})
		return nil
	})
	if err != nil {
		return dto.PlanRow{}, err
	}
	return s.rowByID(id)
}

// DeleteRow 软删除草稿周的计划行；已发布/已关闭周禁止删除。
func (s *Service) DeleteRow(id int64, actor platform.Claims) error {
	var existing platform.PlantingPlan
	if err := s.DB.First(&existing, id).Error; err != nil {
		return findPlanError(err)
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, existing.Week)
		if err != nil {
			return err
		}
		if wr.Status != StatusDraft {
			return errs.Conflict(planPublishedMsg)
		}
		uid := actor.UserID
		now := time.Now()
		res := tx.Model(&platform.PlantingPlan{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"deleted_at": now, "updated_at": now, "updated_by": uid, "version": gorm.Expr("version + 1"),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("计划行不存在")
		}
		platform.Audit(tx, &uid, "plan.row.delete", "planting_plan", strconv.FormatInt(id, 10), map[string]any{
			"week": existing.Week,
		})
		return nil
	})
}

// writeSnapshots 整周替换需求快照：以全部品种为行集合，需求取 M1 实时汇总，安全库存取品种当前值。
func writeSnapshots(tx *gorm.DB, week string, capturedAt time.Time, actorID int64) (int, error) {
	varieties, err := loadVarieties(tx)
	if err != nil {
		return 0, err
	}
	live, err := liveDemandByVariety(tx, week)
	if err != nil {
		return 0, err
	}
	if err := tx.Exec(`DELETE FROM plan_demand_snapshots WHERE week = ?`, week).Error; err != nil {
		return 0, err
	}
	for _, v := range varieties {
		agg := live[v.ID]
		if err := tx.Exec(`INSERT INTO plan_demand_snapshots
			(week, variety_id, demand_kg, sales_kg, processing_kg, dining_kg, other_kg, safety_stock_kg, entry_count, captured_at, captured_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			week, v.ID, Round1(agg.DemandKg), Round1(agg.SalesKg), Round1(agg.ProcessingKg), Round1(agg.DiningKg),
			Round1(agg.OtherKg), Round1(v.SafetyStockKg), agg.EntryCount, capturedAt, actorID).Error; err != nil {
			return 0, err
		}
	}
	return len(varieties), nil
}

type namePair struct {
	ID   int64  `gorm:"column:id"`
	Name string `gorm:"column:name"`
}

// createHarvestTask 为计划行生成采收任务；source_key 唯一索引保证撤回再发布不重复建单。
func createHarvestTask(tx *gorm.DB, planID int64, week, title string, assignee int64, due time.Time, now time.Time) (id int64, skipped bool, err error) {
	sourceKey := fmt.Sprintf("plan:%d:harvest:%s", planID, week)
	var existingID int64
	if err := tx.Raw(`SELECT COALESCE(MAX(id), 0) FROM tasks WHERE source_key = ?`, sourceKey).Scan(&existingID).Error; err != nil {
		return 0, false, err
	}
	if existingID > 0 {
		return 0, true, nil
	}
	if err := tx.Exec(`INSERT INTO tasks (plan_id, title, task_type, assignee_id, due_date, status, note, source_key, created_at, updated_at, version)
		VALUES (?, ?, '采收', ?, ?::date, 'pending', '', ?, ?, ?, 1)`,
		planID, title, assignee, due.Format("2006-01-02"), sourceKey, now, now).Error; err != nil {
		return 0, false, err
	}
	if err := tx.Raw(`SELECT COALESCE(MAX(id), 0) FROM tasks WHERE source_key = ?`, sourceKey).Scan(&id).Error; err != nil {
		return 0, false, err
	}
	return id, false, nil
}

func (s *Service) publishEvents(events []sse.Event) {
	if s.Hub == nil {
		return
	}
	for _, ev := range events {
		s.Hub.Publish(ev)
	}
}

// Publish 发布周计划：冻结 M1 需求快照、为符合条件的计划行生成采收任务、状态置为已发布。
func (s *Service) Publish(week string, req dto.PlanWeekActionRequest, actor platform.Claims) (dto.PublishResult, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.PublishResult{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if req.Version <= 0 {
		return dto.PublishResult{}, errs.BadRequest("缺少周计划版本号 version")
	}
	out := dto.PublishResult{Week: week, Status: StatusPublished, GeneratedTaskIDs: []int64{}, Warnings: []string{}}
	var events []sse.Event
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, week)
		if err != nil {
			return err
		}
		if wr.Status != StatusDraft {
			return errs.Conflict("该周计划已发布，不能重复发布")
		}
		if wr.Version != req.Version {
			return errs.Conflict("周计划版本已变化，请刷新后重试")
		}
		var plans []platform.PlantingPlan
		if err := tx.Where("week = ? AND deleted_at IS NULL", week).Order("id").Find(&plans).Error; err != nil {
			return err
		}
		if len(plans) == 0 {
			return errs.BadRequest("该周无计划行，无法发布")
		}
		now := time.Now()
		if _, err := writeSnapshots(tx, week, now, actor.UserID); err != nil {
			return err
		}

		varieties, err := loadVarieties(tx)
		if err != nil {
			return err
		}
		varNames := make(map[int64]string, len(varieties))
		for _, v := range varieties {
			varNames[v.ID] = v.Name
		}
		plots := make([]namePair, 0)
		if err := tx.Raw(`SELECT id, name FROM plots`).Scan(&plots).Error; err != nil {
			return err
		}
		plotNames := make(map[int64]string, len(plots))
		for _, p := range plots {
			plotNames[p.ID] = p.Name
		}

		weekStart, weekEnd, _ := platform.WeekRange(week)
		for _, p := range plans {
			if p.HarvestStart == nil || p.HarvestEnd == nil {
				continue
			}
			hs := time.Date(p.HarvestStart.Year(), p.HarvestStart.Month(), p.HarvestStart.Day(), 0, 0, 0, 0, time.Local)
			he := time.Date(p.HarvestEnd.Year(), p.HarvestEnd.Month(), p.HarvestEnd.Day(), 0, 0, 0, 0, time.Local)
			// 采收窗口与业务周相交才生成该周的采收任务。
			if !hs.Before(weekEnd) || he.Before(weekStart) {
				continue
			}
			assignee := actor.UserID
			if p.OwnerUserID != nil && *p.OwnerUserID > 0 {
				assignee = *p.OwnerUserID
			}
			title := fmt.Sprintf("采收%s（%s）", varNames[p.VarietyID], plotNames[p.PlotID])
			tid, skipped, err := createHarvestTask(tx, p.ID, week, title, assignee, hs, now)
			if err != nil {
				return err
			}
			if skipped {
				out.SkippedTasks++
				continue
			}
			out.GeneratedTaskIDs = append(out.GeneratedTaskIDs, tid)
			events = append(events, sse.Event{
				Topic: "task", Type: "task.created",
				Title: "新任务：" + title, Body: "计划发布生成 · 截止 " + hs.Format("2006-01-02"),
			})
		}

		newVersion := wr.Version + 1
		if err := tx.Exec(`UPDATE plan_weeks SET status = 'published', demand_snapshot_at = ?, demand_snapshot_by = ?,
			published_at = ?, published_by = ?, updated_at = ?, version = ? WHERE week = ?`,
			now, actor.UserID, now, actor.UserID, now, newVersion, week).Error; err != nil {
			return err
		}
		out.Version = newVersion
		wr.Status = StatusPublished
		wr.Version = newVersion
		wr.DemandSnapshotAt = &now
		wr.PublishedAt = &now
		calc, err := computeSupply(tx, wr)
		if err != nil {
			return err
		}
		out.Warnings = BuildWarnings(calc.Supply, calc.Ref)
		uid := actor.UserID
		platform.Audit(tx, &uid, "plan.publish", "plan_week", week, map[string]any{
			"generated_tasks": len(out.GeneratedTaskIDs), "skipped_tasks": out.SkippedTasks,
			"warnings": out.Warnings,
		})
		if len(out.Warnings) > 0 {
			events = append(events, sse.Event{
				Topic: "warning", Type: "plan.shortage",
				Title: fmt.Sprintf("周计划 %s 已发布，存在供应预警", week),
				Body:  strings.Join(out.Warnings, "；"),
			})
		}
		return nil
	})
	if err != nil {
		return dto.PublishResult{}, err
	}
	s.publishEvents(events)
	return out, nil
}

// Unpublish 撤回发布：已发布 → 草稿。保留最近快照行与已生成任务，草稿态读取实时需求。
func (s *Service) Unpublish(week string, req dto.PlanWeekActionRequest, actor platform.Claims) (dto.PlanWeekResult, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.PlanWeekResult{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if req.Version <= 0 {
		return dto.PlanWeekResult{}, errs.BadRequest("缺少周计划版本号 version")
	}
	out := dto.PlanWeekResult{Week: week, Status: StatusDraft}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, week)
		if err != nil {
			return err
		}
		if wr.Status != StatusPublished {
			return errs.Conflict("该周计划尚未发布，无法撤回")
		}
		if wr.Version != req.Version {
			return errs.Conflict("周计划版本已变化，请刷新后重试")
		}
		newVersion := wr.Version + 1
		if err := tx.Exec(`UPDATE plan_weeks SET status = 'draft', published_at = NULL, published_by = NULL,
			updated_at = now(), version = ? WHERE week = ?`, newVersion, week).Error; err != nil {
			return err
		}
		out.Version = newVersion
		uid := actor.UserID
		platform.Audit(tx, &uid, "plan.unpublish", "plan_week", week, map[string]any{"from_version": wr.Version})
		return nil
	})
	if err != nil {
		return dto.PlanWeekResult{}, err
	}
	return out, nil
}

// RefreshDemand 按最新 M1 汇总与当前安全库存重写已发布周的需求快照（不改计划行）。
func (s *Service) RefreshDemand(week string, req dto.PlanWeekActionRequest, actor platform.Claims) (dto.PlanWeekResult, error) {
	week = normalizeWeek(week)
	if _, _, err := platform.WeekRange(week); err != nil {
		return dto.PlanWeekResult{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if req.Version <= 0 {
		return dto.PlanWeekResult{}, errs.BadRequest("缺少周计划版本号 version")
	}
	out := dto.PlanWeekResult{Week: week, Status: StatusPublished, Warnings: []string{}}
	var events []sse.Event
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		wr, err := lockWeek(tx, week)
		if err != nil {
			return err
		}
		if wr.Status != StatusPublished {
			return errs.Conflict("仅已发布的周计划可刷新需求快照")
		}
		if wr.Version != req.Version {
			return errs.Conflict("周计划版本已变化，请刷新后重试")
		}
		before, err := computeSupply(tx, wr)
		if err != nil {
			return err
		}
		now := time.Now()
		n, err := writeSnapshots(tx, week, now, actor.UserID)
		if err != nil {
			return err
		}
		newVersion := wr.Version + 1
		if err := tx.Exec(`UPDATE plan_weeks SET demand_snapshot_at = ?, demand_snapshot_by = ?,
			updated_at = ?, version = ? WHERE week = ?`, now, actor.UserID, now, newVersion, week).Error; err != nil {
			return err
		}
		wr.Version = newVersion
		wr.DemandSnapshotAt = &now
		after, err := computeSupply(tx, wr)
		if err != nil {
			return err
		}
		out.Version = newVersion
		out.DemandRef = &after.Ref
		out.Warnings = BuildWarnings(after.Supply, after.Ref)
		uid := actor.UserID
		platform.Audit(tx, &uid, "plan.demand.refresh", "plan_week", week, map[string]any{
			"refreshed_varieties": n, "drift_before": before.Ref.Drift, "warnings": out.Warnings,
		})
		if len(before.Ref.Drift) > 0 || len(out.Warnings) > 0 {
			body := strings.Join(out.Warnings, "；")
			if body == "" {
				body = "需求快照已按最新 M1 汇总刷新"
			}
			events = append(events, sse.Event{
				Topic: "warning", Type: "plan.demand.refresh",
				Title: fmt.Sprintf("周计划 %s 需求快照已刷新", week), Body: body,
			})
		}
		return nil
	})
	if err != nil {
		return dto.PlanWeekResult{}, err
	}
	s.publishEvents(events)
	return out, nil
}

// RegisterRoutes 注册 M2 路由：周计划聚合读取、计划行编辑与周状态操作。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, hub *sse.Hub) {
	svc := &Service{DB: db, Hub: hub}

	rg.GET("/plans", platform.RequirePerm(platform.PermPlanView), func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		wp, err := svc.Weekly(week)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, wp)
	})

	rg.POST("/plans", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		var req dto.PlanRowRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		created, err := svc.CreateRow(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(http.StatusCreated, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: created})
	})

	rg.PATCH("/plans/:id", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("计划行 ID 不合法"))
			return
		}
		var req dto.UpdatePlanRowRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.UpdateRow(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})

	rg.DELETE("/plans/:id", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("计划行 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		if err := svc.DeleteRow(id, actor); err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, gin.H{"id": id, "deleted": true})
	})

	bindAction := func(week string, c *gin.Context) (dto.PlanWeekActionRequest, bool) {
		var req dto.PlanWeekActionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return req, false
		}
		return req, true
	}

	rg.POST("/plan-weeks/:week/publish", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		req, ok := bindAction(c.Param("week"), c)
		if !ok {
			return
		}
		actor, _ := platform.CurrentUser(c)
		res, err := svc.Publish(c.Param("week"), req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, res)
	})

	rg.POST("/plan-weeks/:week/unpublish", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		req, ok := bindAction(c.Param("week"), c)
		if !ok {
			return
		}
		actor, _ := platform.CurrentUser(c)
		res, err := svc.Unpublish(c.Param("week"), req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, res)
	})

	rg.POST("/plan-weeks/:week/refresh-demand", platform.RequirePerm(platform.PermPlanManage), func(c *gin.Context) {
		req, ok := bindAction(c.Param("week"), c)
		if !ok {
			return
		}
		actor, _ := platform.CurrentUser(c)
		res, err := svc.RefreshDemand(c.Param("week"), req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, res)
	})
}
