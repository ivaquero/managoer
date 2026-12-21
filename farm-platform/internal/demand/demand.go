// Package demand 对应 M1 需求与订单：销售/加工/餐饮需求简表录入与周需求汇总。
// 边界：M1 只输出需求，不直接改写种植计划（planting_plans），由 M2 排产引用。
package demand

import (
	"fmt"
	"math"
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

// 需求来源枚举。
const (
	SourceSales      = "sales"
	SourceProcessing = "processing"
	SourceDining     = "dining"
	SourceOther      = "other"
)

// SourceLabels 是来源代码到中文标签的映射。
var SourceLabels = map[string]string{
	SourceSales:      "销售",
	SourceProcessing: "加工",
	SourceDining:     "餐饮",
	SourceOther:      "其他",
}

// SourceLabel 返回来源中文名。
func SourceLabel(src string) string {
	if v, ok := SourceLabels[src]; ok {
		return v
	}
	return src
}

// Entry 是 demand_entries 表的 GORM 模型。
type Entry struct {
	ID         int64 `gorm:"primaryKey"`
	Week       string
	Source     string
	VarietyID  int64
	QuantityKg float64
	Note       string
	CreatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

func (Entry) TableName() string { return "demand_entries" }

// Service 提供需求简表的读写与汇总。
type Service struct {
	DB  *gorm.DB
	Hub *sse.Hub
}

// notifyDrift 当 M1 写入命中已发布周时推送 warning 事件（type=demand.drift，不落库），
// 提示计划员到周计划页刷新需求快照或撤回重排；不直接修改计划数据。
func (s *Service) notifyDrift(week string) {
	if s.Hub == nil || week == "" {
		return
	}
	var n int64
	if err := s.DB.Raw(`SELECT count(*) FROM plan_weeks WHERE week = ? AND status = 'published'`, week).Scan(&n).Error; err != nil || n == 0 {
		return
	}
	s.Hub.Publish(sse.Event{
		Topic: "warning", Type: "demand.drift",
		Title: fmt.Sprintf("M1 需求已变化（周 %s）", week),
		Body:  "已发布周计划与最新需求不一致，请刷新需求快照或撤回重排",
	})
}

type entryRow struct {
	ID            int64     `gorm:"column:id"`
	Week          string    `gorm:"column:week"`
	Source        string    `gorm:"column:source"`
	VarietyID     int64     `gorm:"column:variety_id"`
	VarietyName   string    `gorm:"column:variety_name"`
	Category      string    `gorm:"column:category"`
	Tier          string    `gorm:"column:tier"`
	QuantityKg    float64   `gorm:"column:quantity_kg"`
	Note          string    `gorm:"column:note"`
	CreatedByName string    `gorm:"column:created_by_name"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

const entrySelect = `SELECT d.id, d.week, d.source, d.variety_id, v.name AS variety_name, v.category, v.tier,
	d.quantity_kg, d.note, COALESCE(u.display_name, '') AS created_by_name, d.created_at
	FROM demand_entries d
	JOIN varieties v ON v.id = d.variety_id
	LEFT JOIN users u ON u.id = d.created_by
	WHERE d.deleted_at IS NULL`

func toDTO(r entryRow) dto.DemandEntryDTO {
	return dto.DemandEntryDTO{
		ID: r.ID, Week: r.Week, Source: r.Source, SourceLabel: SourceLabel(r.Source),
		VarietyID: r.VarietyID, VarietyName: r.VarietyName, Category: r.Category, Tier: r.Tier,
		QuantityKg: r.QuantityKg, Note: r.Note, CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt,
	}
}

// List 返回指定周的需求明细，最新录入在前。
func (s *Service) List(week string) ([]dto.DemandEntryDTO, error) {
	rows := make([]entryRow, 0)
	if err := s.DB.Raw(entrySelect+` AND d.week = ? ORDER BY d.id DESC`, week).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DemandEntryDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDTO(r))
	}
	return out, nil
}

// Summary 按品种汇总周需求，并按销售/加工/餐饮/其他拆分。
func (s *Service) Summary(week string) (dto.DemandSummary, error) {
	out := dto.DemandSummary{Week: week, Items: []dto.DemandSummaryItem{}, GeneratedAt: time.Now()}
	if err := s.DB.Raw(`SELECT d.variety_id, v.name AS variety_name, v.category, v.tier,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'sales'), 0) AS sales_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'processing'), 0) AS processing_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'dining'), 0) AS dining_kg,
		COALESCE(SUM(d.quantity_kg) FILTER (WHERE d.source = 'other'), 0) AS other_kg,
		COALESCE(SUM(d.quantity_kg), 0) AS demand_kg
		FROM demand_entries d
		JOIN varieties v ON v.id = d.variety_id
		WHERE d.deleted_at IS NULL AND d.week = ?
		GROUP BY d.variety_id, v.name, v.category, v.tier, v.id
		ORDER BY CASE v.tier WHEN '第一梯队' THEN 0 WHEN '第二梯队' THEN 1 ELSE 2 END, v.id`, week).
		Scan(&out.Items).Error; err != nil {
		return out, err
	}
	var cnt struct {
		N     int     `gorm:"column:n"`
		Total float64 `gorm:"column:total"`
	}
	if err := s.DB.Raw(`SELECT COUNT(*) AS n, COALESCE(SUM(quantity_kg), 0) AS total
		FROM demand_entries WHERE deleted_at IS NULL AND week = ?`, week).Scan(&cnt).Error; err != nil {
		return out, err
	}
	out.EntryCount = cnt.N
	out.TotalKg = round1(cnt.Total)
	for i := range out.Items {
		out.Items[i].SalesKg = round1(out.Items[i].SalesKg)
		out.Items[i].ProcessingKg = round1(out.Items[i].ProcessingKg)
		out.Items[i].DiningKg = round1(out.Items[i].DiningKg)
		out.Items[i].OtherKg = round1(out.Items[i].OtherKg)
		out.Items[i].DemandKg = round1(out.Items[i].DemandKg)
	}
	return out, nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func (s *Service) getByID(id int64) (dto.DemandEntryDTO, error) {
	var r entryRow
	if err := s.DB.Raw(entrySelect+` AND d.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.DemandEntryDTO{}, err
	}
	if r.ID == 0 {
		return dto.DemandEntryDTO{}, errs.NotFound("需求记录不存在")
	}
	return toDTO(r), nil
}

func validateQuantity(q float64) error {
	if q <= 0 {
		return errs.BadRequest("需求数量必须大于 0")
	}
	if q > 1000000 {
		return errs.BadRequest("需求数量超出合理范围")
	}
	return nil
}

func validateNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 200 {
		return "", errs.BadRequest("备注不能超过 200 字")
	}
	return note, nil
}

func (s *Service) varietyExists(id int64) error {
	var n int64
	if err := s.DB.Table("varieties").Where("id = ? AND deleted_at IS NULL", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.BadRequest("品种不存在")
	}
	return nil
}

// Create 校验并录入一条需求，写审计日志；不修改任何种植计划数据。
func (s *Service) Create(req dto.CreateDemandRequest, actor platform.Claims) (dto.DemandEntryDTO, error) {
	if _, _, err := platform.WeekRange(req.Week); err != nil {
		return dto.DemandEntryDTO{}, errs.BadRequest("业务周格式应为 YYYY-Www")
	}
	if err := validate.OneOf("需求来源", req.Source, SourceSales, SourceProcessing, SourceDining, SourceOther); err != nil {
		return dto.DemandEntryDTO{}, err
	}
	if req.VarietyID <= 0 {
		return dto.DemandEntryDTO{}, errs.BadRequest("请选择品种")
	}
	if err := validateQuantity(req.QuantityKg); err != nil {
		return dto.DemandEntryDTO{}, err
	}
	note, err := validateNote(req.Note)
	if err != nil {
		return dto.DemandEntryDTO{}, err
	}
	if err := s.varietyExists(req.VarietyID); err != nil {
		return dto.DemandEntryDTO{}, err
	}
	e := Entry{
		Week: req.Week, Source: req.Source, VarietyID: req.VarietyID,
		QuantityKg: round1(req.QuantityKg), Note: note, CreatedBy: &actor.UserID, Version: 1,
	}
	if err := s.DB.Create(&e).Error; err != nil {
		return dto.DemandEntryDTO{}, fmt.Errorf("create demand: %w", err)
	}
	platform.Audit(s.DB, &actor.UserID, "demand.create", "demand_entry", strconv.FormatInt(e.ID, 10),
		map[string]any{"week": e.Week, "source": e.Source, "variety_id": e.VarietyID, "quantity_kg": e.QuantityKg})
	s.notifyDrift(e.Week)
	return s.getByID(e.ID)
}

// Update 修改一条需求记录（字段可选），写审计日志。
func (s *Service) Update(id int64, req dto.UpdateDemandRequest, actor platform.Claims) (dto.DemandEntryDTO, error) {
	var e Entry
	if err := s.DB.First(&e, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return dto.DemandEntryDTO{}, errs.NotFound("需求记录不存在")
		}
		return dto.DemandEntryDTO{}, err
	}
	updates := map[string]any{}
	if req.Source != nil {
		if err := validate.OneOf("需求来源", *req.Source, SourceSales, SourceProcessing, SourceDining, SourceOther); err != nil {
			return dto.DemandEntryDTO{}, err
		}
		updates["source"] = *req.Source
	}
	if req.VarietyID != nil {
		if err := s.varietyExists(*req.VarietyID); err != nil {
			return dto.DemandEntryDTO{}, err
		}
		updates["variety_id"] = *req.VarietyID
	}
	if req.QuantityKg != nil {
		if err := validateQuantity(*req.QuantityKg); err != nil {
			return dto.DemandEntryDTO{}, err
		}
		updates["quantity_kg"] = round1(*req.QuantityKg)
	}
	if req.Note != nil {
		note, err := validateNote(*req.Note)
		if err != nil {
			return dto.DemandEntryDTO{}, err
		}
		updates["note"] = note
	}
	if len(updates) == 0 {
		return s.getByID(id)
	}
	updates["updated_at"] = time.Now()
	updates["version"] = gorm.Expr("version + 1")
	if err := s.DB.Model(&Entry{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates).Error; err != nil {
		return dto.DemandEntryDTO{}, fmt.Errorf("update demand: %w", err)
	}
	platform.Audit(s.DB, &actor.UserID, "demand.update", "demand_entry", strconv.FormatInt(id, 10), updates)
	s.notifyDrift(e.Week)
	return s.getByID(id)
}

// Delete 软删除一条需求记录，写审计日志。
func (s *Service) Delete(id int64, actor platform.Claims) error {
	var e Entry
	if err := s.DB.First(&e, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return errs.NotFound("需求记录不存在")
		}
		return err
	}
	res := s.DB.Model(&Entry{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
		"deleted_at": time.Now(),
		"updated_at": time.Now(),
		"version":    gorm.Expr("version + 1"),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errs.NotFound("需求记录不存在")
	}
	platform.Audit(s.DB, &actor.UserID, "demand.delete", "demand_entry", strconv.FormatInt(id, 10), map[string]any{"week": e.Week})
	s.notifyDrift(e.Week)
	return nil
}

// RegisterRoutes 注册 M1 路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, hub *sse.Hub) {
	svc := &Service{DB: db, Hub: hub}

	rg.GET("/demands", platform.RequirePerm(platform.PermDemandView), func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		if _, _, err := platform.WeekRange(week); err != nil {
			platform.Fail(c, errs.BadRequest(err.Error()))
			return
		}
		list, err := svc.List(week)
		if err != nil {
			platform.Fail(c, fmt.Errorf("list demands: %w", err))
			return
		}
		platform.OK(c, list)
	})

	rg.GET("/demands/summary", platform.RequirePerm(platform.PermDemandView), func(c *gin.Context) {
		week := c.DefaultQuery("week", platform.WeekOf(time.Now()))
		if _, _, err := platform.WeekRange(week); err != nil {
			platform.Fail(c, errs.BadRequest(err.Error()))
			return
		}
		sum, err := svc.Summary(week)
		if err != nil {
			platform.Fail(c, fmt.Errorf("summary demands: %w", err))
			return
		}
		platform.OK(c, sum)
	})

	rg.POST("/demands", platform.RequirePerm(platform.PermDemandManage), func(c *gin.Context) {
		var req dto.CreateDemandRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		created, err := svc.Create(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(201, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: created})
	})

	rg.PATCH("/demands/:id", platform.RequirePerm(platform.PermDemandManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("需求记录 ID 不合法"))
			return
		}
		var req dto.UpdateDemandRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.Update(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})

	rg.DELETE("/demands/:id", platform.RequirePerm(platform.PermDemandManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("需求记录 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		if err := svc.Delete(id, actor); err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, gin.H{"id": id, "deleted": true})
	})
}
