// Package trial 对应 M11 试种评估（P1）：试验批次记录产量/成本/病虫害/市场接受度/复种价值与结论。
// 结论进入推广决策，不自动替换第一梯队；成功率由 success/failed 结论驱动 M5。
package trial

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/validate"
)

type Service struct{ DB *gorm.DB }

const (
	ResultPending = "pending"
	ResultSuccess = "success"
	ResultFailed  = "failed"
)

type batchRow struct {
	ID           int64      `gorm:"column:id"`
	TrialCode    string     `gorm:"column:trial_code"`
	Title        string     `gorm:"column:title"`
	VarietyID    *int64     `gorm:"column:variety_id"`
	VarietyName  string     `gorm:"column:variety_name"`
	PlotID       *int64     `gorm:"column:plot_id"`
	SowDate      *time.Time `gorm:"column:sow_date"`
	HarvestDate  *time.Time `gorm:"column:harvest_date"`
	YieldKg      float64    `gorm:"column:yield_kg"`
	Cost         float64    `gorm:"column:cost"`
	PestScore    int        `gorm:"column:pest_score"`
	MarketScore  int        `gorm:"column:market_score"`
	ReplantValue int        `gorm:"column:replant_value"`
	Result       string     `gorm:"column:result"`
	Conclusion   string     `gorm:"column:conclusion"`
	DecidedAt    *time.Time `gorm:"column:decided_at"`
	Note         string     `gorm:"column:note"`
}

func (r batchRow) dto() dto.TrialBatchDTO {
	return dto.TrialBatchDTO{
		ID: r.ID, TrialCode: r.TrialCode, Title: r.Title, VarietyID: r.VarietyID,
		VarietyName: r.VarietyName, PlotID: r.PlotID, SowDate: r.SowDate, HarvestDate: r.HarvestDate,
		YieldKg: r.YieldKg, Cost: r.Cost, PestScore: r.PestScore, MarketScore: r.MarketScore,
		ReplantValue: r.ReplantValue, Result: r.Result, Conclusion: r.Conclusion,
		DecidedAt: r.DecidedAt, Note: r.Note,
	}
}

// Batches 返回试种批次列表。
func (s *Service) Batches() ([]dto.TrialBatchDTO, error) {
	out := []dto.TrialBatchDTO{}
	rows := []batchRow{}
	err := s.DB.Raw(`SELECT t.id, t.trial_code, t.title, t.variety_id, COALESCE(v.name,'') AS variety_name,
		t.plot_id, t.sow_date, t.harvest_date, t.yield_kg, t.cost, t.pest_score, t.market_score,
		t.replant_value, t.result, t.conclusion, t.decided_at, t.note
		FROM trial_batches t LEFT JOIN varieties v ON v.id=t.variety_id AND v.deleted_at IS NULL
		WHERE t.deleted_at IS NULL ORDER BY t.id DESC`).Scan(&rows).Error
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// Create 新建试种批次，评分需在 0-5。
func (s *Service) Create(req dto.CreateTrialBatchRequest, actor platform.Claims) (dto.TrialBatchDTO, error) {
	var out dto.TrialBatchDTO
	code := strings.TrimSpace(req.TrialCode)
	if err := validate.NotEmpty("试种批次号", code); err != nil {
		return out, err
	}
	if req.YieldKg < 0 || req.Cost < 0 {
		return out, errs.BadRequest("产量与成本不能为负")
	}
	for label, score := range map[string]int{"病虫害评分": req.PestScore, "市场接受度": req.MarketScore, "复种价值": req.ReplantValue} {
		if score < 0 || score > 5 {
			return out, errs.BadRequest(label + " 需在 0-5 之间")
		}
	}
	sow, harvest, err := parseDates(req.SowDate, req.HarvestDate)
	if err != nil {
		return out, err
	}
	var n int64
	if err := s.DB.Table("trial_batches").Where("trial_code = ? AND deleted_at IS NULL", code).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("试种批次号已存在：" + code)
	}
	err = s.DB.Exec(`INSERT INTO trial_batches
		(trial_code, title, variety_id, plot_id, sow_date, harvest_date, yield_kg, cost, pest_score, market_score, replant_value, note, created_by)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		code, req.Title, req.VarietyID, req.PlotID, sow, harvest, req.YieldKg, req.Cost,
		req.PestScore, req.MarketScore, req.ReplantValue, req.Note, actor.UserID).Error
	if err != nil {
		return out, err
	}
	list, err := s.Batches()
	if err != nil {
		return out, err
	}
	for _, b := range list {
		if b.TrialCode == code {
			return b, nil
		}
	}
	return out, errs.Internal("试种批次创建后未找到")
}

// Decide 登记试种结论；pending 不计入成功率分母。
func (s *Service) Decide(id int64, req dto.TrialDecisionRequest, actor platform.Claims) (dto.TrialBatchDTO, error) {
	var out dto.TrialBatchDTO
	if err := validate.OneOf("试种结论", req.Result, ResultSuccess, ResultFailed); err != nil {
		return out, err
	}
	var n int64
	if err := s.DB.Table("trial_batches").Where("id=? AND deleted_at IS NULL", id).Count(&n).Error; err != nil {
		return out, err
	}
	if n == 0 {
		return out, errs.NotFound("试种批次不存在")
	}
	if err := s.DB.Exec(`UPDATE trial_batches SET result=?, conclusion=?, decided_by=?, decided_at=now(), updated_at=now(), version=version+1 WHERE id=?`,
		req.Result, req.Conclusion, actor.UserID, id).Error; err != nil {
		return out, err
	}
	list, err := s.Batches()
	if err != nil {
		return out, err
	}
	for _, b := range list {
		if b.ID == id {
			return b, nil
		}
	}
	return out, errs.Internal("评估后未找到批次")
}

// SuccessRate 返回试种成功率 = success / (success + failed)，无结论批次返回 nil。
func (s *Service) SuccessRate() (*float64, error) {
	var st struct {
		Success int64 `gorm:"column:success"`
		Failed  int64 `gorm:"column:failed"`
	}
	err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE result='success') AS success,
		COUNT(*) FILTER (WHERE result='failed') AS failed
		FROM trial_batches WHERE deleted_at IS NULL`).Scan(&st).Error
	if err != nil {
		return nil, err
	}
	total := st.Success + st.Failed
	if total == 0 {
		return nil, nil
	}
	rate := float64(st.Success) / float64(total)
	return &rate, nil
}

func parseDates(sow, harvest string) (*time.Time, *time.Time, error) {
	var s, h *time.Time
	if sow != "" {
		if err := validate.Date("播种日期", sow); err != nil {
			return nil, nil, err
		}
		t, _ := time.Parse("2006-01-02", sow)
		s = &t
	}
	if harvest != "" {
		if err := validate.Date("收获日期", harvest); err != nil {
			return nil, nil, err
		}
		t, _ := time.Parse("2006-01-02", harvest)
		h = &t
	}
	return s, h, nil
}

// RegisterRoutes 注册 M11 试种路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}
	rg.GET("/trial/batches", platform.RequirePerm(platform.PermTrialView), func(c *gin.Context) {
		list, err := svc.Batches()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/trial/batches", platform.RequirePerm(platform.PermTrialManage), func(c *gin.Context) {
		var req dto.CreateTrialBatchRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.Create(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/trial/batches/:id/decide", platform.RequirePerm(platform.PermTrialManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			platform.Fail(c, errs.BadRequest("批次 ID 不合法"))
			return
		}
		var req dto.TrialDecisionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.Decide(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
