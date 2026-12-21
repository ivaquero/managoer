// Package processing 对应 M8 加工管理（P1）：加工批次领用库存、产出、质检、保质期与成本。
// 质检结果驱动 M5 质量合格率 = 已质检批次中 passed 的占比。
package processing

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
	CheckPending = "pending"
	CheckPassed  = "passed"
	CheckFailed  = "failed"
)

type batchRow struct {
	ID            int64      `gorm:"column:id"`
	BatchCode     string     `gorm:"column:batch_code"`
	Title         string     `gorm:"column:title"`
	VarietyID     *int64     `gorm:"column:variety_id"`
	VarietyName   string     `gorm:"column:variety_name"`
	SourceBatchID *int64     `gorm:"column:source_batch_id"`
	InputKg       float64    `gorm:"column:input_kg"`
	OutputKg      float64    `gorm:"column:output_kg"`
	YieldRate     float64    `gorm:"column:yield_rate"`
	CheckResult   string     `gorm:"column:check_result"`
	CheckNote     string     `gorm:"column:check_note"`
	CheckedAt     *time.Time `gorm:"column:checked_at"`
	ShelfLifeDays int        `gorm:"column:shelf_life_days"`
	Cost          float64    `gorm:"column:cost"`
	ProducedOn    time.Time  `gorm:"column:produced_on"`
	Note          string     `gorm:"column:note"`
}

func (r batchRow) dto() dto.ProcessingBatchDTO {
	return dto.ProcessingBatchDTO{
		ID: r.ID, BatchCode: r.BatchCode, Title: r.Title, VarietyID: r.VarietyID,
		VarietyName: r.VarietyName, SourceBatchID: r.SourceBatchID, InputKg: r.InputKg,
		OutputKg: r.OutputKg, YieldRate: r.YieldRate, CheckResult: r.CheckResult,
		CheckNote: r.CheckNote, CheckedAt: r.CheckedAt, ShelfLifeDays: r.ShelfLifeDays,
		Cost: r.Cost, ProducedOn: r.ProducedOn, Note: r.Note,
	}
}

// Batches 返回加工批次列表。
func (s *Service) Batches() ([]dto.ProcessingBatchDTO, error) {
	out := []dto.ProcessingBatchDTO{}
	rows := []batchRow{}
	err := s.DB.Raw(`SELECT p.id, p.batch_code, p.title, p.variety_id, COALESCE(v.name,'') AS variety_name,
		p.source_batch_id, p.input_kg, p.output_kg, p.yield_rate, p.check_result, p.check_note,
		p.checked_at, p.shelf_life_days, p.cost, p.produced_on, p.note
		FROM processing_batches p LEFT JOIN varieties v ON v.id=p.variety_id AND v.deleted_at IS NULL
		WHERE p.deleted_at IS NULL ORDER BY p.produced_on DESC, p.id DESC`).Scan(&rows).Error
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// Create 新建加工批次，产出率 = output/input。
func (s *Service) Create(req dto.CreateProcessingBatchRequest, actor platform.Claims) (dto.ProcessingBatchDTO, error) {
	var out dto.ProcessingBatchDTO
	code := strings.TrimSpace(req.BatchCode)
	if err := validate.NotEmpty("加工批次号", code); err != nil {
		return out, err
	}
	if req.InputKg < 0 || req.OutputKg < 0 || req.Cost < 0 || req.ShelfLifeDays < 0 {
		return out, errs.BadRequest("投入量/产出量/成本/保质期不能为负")
	}
	produced := time.Now()
	if req.ProducedOn != "" {
		if err := validate.Date("生产日期", req.ProducedOn); err != nil {
			return out, err
		}
		produced, _ = time.Parse("2006-01-02", req.ProducedOn)
	}
	yieldRate := 0.0
	if req.InputKg > 0 {
		yieldRate = req.OutputKg / req.InputKg
	}
	var n int64
	if err := s.DB.Table("processing_batches").Where("batch_code = ? AND deleted_at IS NULL", code).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("加工批次号已存在：" + code)
	}
	err := s.DB.Exec(`INSERT INTO processing_batches
		(batch_code, title, variety_id, source_batch_id, input_kg, output_kg, yield_rate, shelf_life_days, cost, produced_on, note, created_by)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		code, req.Title, req.VarietyID, req.SourceBatchID, req.InputKg, req.OutputKg, yieldRate,
		req.ShelfLifeDays, req.Cost, produced, req.Note, actor.UserID).Error
	if err != nil {
		return out, err
	}
	list, err := s.Batches()
	if err != nil {
		return out, err
	}
	for _, b := range list {
		if b.BatchCode == code {
			return b, nil
		}
	}
	return out, errs.Internal("加工批次创建后未找到")
}

// Check 登记质检结论；重复质检以最新结论覆盖。
func (s *Service) Check(id int64, req dto.ProcessingCheckRequest, actor platform.Claims) (dto.ProcessingBatchDTO, error) {
	var out dto.ProcessingBatchDTO
	if err := validate.OneOf("质检结论", req.Result, CheckPassed, CheckFailed); err != nil {
		return out, err
	}
	var n int64
	if err := s.DB.Table("processing_batches").Where("id=? AND deleted_at IS NULL", id).Count(&n).Error; err != nil {
		return out, err
	}
	if n == 0 {
		return out, errs.NotFound("加工批次不存在")
	}
	if err := s.DB.Exec(`UPDATE processing_batches SET check_result=?, check_note=?, checked_by=?, checked_at=now(), updated_at=now(), version=version+1 WHERE id=?`,
		req.Result, req.Note, actor.UserID, id).Error; err != nil {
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
	return out, errs.Internal("质检后未找到批次")
}

// QualityPassRate 返回质量合格率 = passed / (passed + failed)，无质检批次返回 nil。
func (s *Service) QualityPassRate() (*float64, error) {
	var st struct {
		Passed int64 `gorm:"column:passed"`
		Failed int64 `gorm:"column:failed"`
	}
	err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE check_result='passed') AS passed,
		COUNT(*) FILTER (WHERE check_result='failed') AS failed
		FROM processing_batches WHERE deleted_at IS NULL`).Scan(&st).Error
	if err != nil {
		return nil, err
	}
	total := st.Passed + st.Failed
	if total == 0 {
		return nil, nil
	}
	rate := float64(st.Passed) / float64(total)
	return &rate, nil
}

// RegisterRoutes 注册 M8 加工路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}
	rg.GET("/processing/batches", platform.RequirePerm(platform.PermProcessingView), func(c *gin.Context) {
		list, err := svc.Batches()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/processing/batches", platform.RequirePerm(platform.PermProcessingManage), func(c *gin.Context) {
		var req dto.CreateProcessingBatchRequest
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
	rg.POST("/processing/batches/:id/check", platform.RequirePerm(platform.PermProcessingManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			platform.Fail(c, errs.BadRequest("批次 ID 不合法"))
			return
		}
		var req dto.ProcessingCheckRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.Check(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
