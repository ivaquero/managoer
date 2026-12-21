// Package inventory 对应 M6 库存与采购（P1）：农产品与农资统一批次、统一出入库流水。
// 采收入库、销售出库、加工领用均走 movements，避免多套库存；损耗率由 loss 流水驱动 M5。
package inventory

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
	KindProduce = "produce"
	KindInput   = "input"

	MoveIn     = "in"
	MoveOut    = "out"
	MoveLoss   = "loss"
	MoveAdjust = "adjust"
)

type stats struct {
	InKg   float64 `gorm:"column:in_kg"`
	OutKg  float64 `gorm:"column:out_kg"`
	LossKg float64 `gorm:"column:loss_kg"`
	AdjKg  float64 `gorm:"column:adj_kg"`
}

type batchRow struct {
	ID          int64     `gorm:"column:id"`
	BatchCode   string    `gorm:"column:batch_code"`
	Kind        string    `gorm:"column:kind"`
	VarietyID   *int64    `gorm:"column:variety_id"`
	VarietyName string    `gorm:"column:variety_name"`
	Name        string    `gorm:"column:name"`
	Source      string    `gorm:"column:source"`
	Unit        string    `gorm:"column:unit"`
	InKg        float64   `gorm:"column:in_kg"`
	OutKg       float64   `gorm:"column:out_kg"`
	LossKg      float64   `gorm:"column:loss_kg"`
	AdjKg       float64   `gorm:"column:adj_kg"`
	Note        string    `gorm:"column:note"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (r batchRow) dto() dto.InventoryBatchDTO {
	return dto.InventoryBatchDTO{
		ID: r.ID, BatchCode: r.BatchCode, Kind: r.Kind, VarietyID: r.VarietyID,
		VarietyName: r.VarietyName, Name: r.Name, Source: r.Source, Unit: r.Unit,
		InKg: r.InKg, OutKg: r.OutKg, LossKg: r.LossKg,
		BalanceKg: r.InKg - r.OutKg - r.LossKg + r.AdjKg,
		Note:      r.Note, CreatedAt: r.CreatedAt,
	}
}

// Batches 返回库存批次列表（含结存），可按 kind 过滤。
func (s *Service) Batches(kind string) ([]dto.InventoryBatchDTO, error) {
	out := []dto.InventoryBatchDTO{}
	q := `SELECT b.id, b.batch_code, b.kind, b.variety_id, COALESCE(v.name,'') AS variety_name,
		b.name, b.source, b.unit,
		COALESCE(SUM(m.quantity) FILTER (WHERE m.movement_type='in' AND m.deleted_at IS NULL),0) AS in_kg,
		COALESCE(SUM(m.quantity) FILTER (WHERE m.movement_type='out' AND m.deleted_at IS NULL),0) AS out_kg,
		COALESCE(SUM(m.quantity) FILTER (WHERE m.movement_type='loss' AND m.deleted_at IS NULL),0) AS loss_kg,
		COALESCE(SUM(m.quantity) FILTER (WHERE m.movement_type='adjust' AND m.deleted_at IS NULL),0) AS adj_kg,
		b.note, b.created_at
		FROM inventory_batches b
		LEFT JOIN varieties v ON v.id=b.variety_id AND v.deleted_at IS NULL
		LEFT JOIN inventory_movements m ON m.batch_id=b.id AND m.deleted_at IS NULL
		WHERE b.deleted_at IS NULL`
	args := []any{}
	if kind != "" {
		q += ` AND b.kind = ?`
		args = append(args, kind)
	}
	q += ` GROUP BY b.id, v.name ORDER BY b.id`
	rows := []batchRow{}
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// Movements 返回某批次流水，按日期倒序。
func (s *Service) Movements(batchID int64) ([]dto.InventoryMovementDTO, error) {
	out := []dto.InventoryMovementDTO{}
	if batchID <= 0 {
		return out, errs.BadRequest("批次 ID 不合法")
	}
	err := s.DB.Raw(`SELECT id, batch_id, movement_type, quantity, happened_at, ref_type, ref_id, operator_id, note, created_at
		FROM inventory_movements WHERE batch_id=? AND deleted_at IS NULL ORDER BY happened_at DESC, id DESC`, batchID).Scan(&out).Error
	return out, err
}

// CreateBatch 新建库存批次，批次号唯一。
func (s *Service) CreateBatch(req dto.CreateInventoryBatchRequest, actor platform.Claims) (dto.InventoryBatchDTO, error) {
	var out dto.InventoryBatchDTO
	code := strings.TrimSpace(req.BatchCode)
	if err := validate.NotEmpty("批次号", code); err != nil {
		return out, err
	}
	kind := req.Kind
	if kind == "" {
		kind = KindProduce
	}
	if err := validate.OneOf("批次类型", kind, KindProduce, KindInput); err != nil {
		return out, err
	}
	source := req.Source
	if source == "" {
		source = "purchase"
	}
	if err := validate.OneOf("入库来源", source, "harvest", "purchase", "manual"); err != nil {
		return out, err
	}
	unit := req.Unit
	if unit == "" {
		unit = "kg"
	}
	var n int64
	if err := s.DB.Table("inventory_batches").Where("batch_code = ? AND deleted_at IS NULL", code).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("批次号已存在：" + code)
	}
	if err := s.DB.Exec(`INSERT INTO inventory_batches (batch_code, kind, variety_id, name, source, unit, note, created_by)
		VALUES (?,?,?,?,?,?,?,?)`, code, kind, req.VarietyID, req.Name, source, unit, req.Note, actor.UserID).Error; err != nil {
		return out, err
	}
	var id int64
	if err := s.DB.Raw(`SELECT id FROM inventory_batches WHERE batch_code=?`, code).Scan(&id).Error; err != nil {
		return out, err
	}
	list, err := s.Batches("")
	if err != nil {
		return out, err
	}
	for _, b := range list {
		if b.ID == id {
			return b, nil
		}
	}
	return out, errs.Internal("批次创建后未找到")
}

// CreateMovement 登记出入库流水。out/loss 校验库存充足；adjust 可正可负但不允许结存为负。
func (s *Service) CreateMovement(req dto.CreateInventoryMovementRequest, actor platform.Claims) (dto.InventoryMovementDTO, error) {
	var out dto.InventoryMovementDTO
	if err := validate.OneOf("流水类型", req.MovementType, MoveIn, MoveOut, MoveLoss, MoveAdjust); err != nil {
		return out, err
	}
	if req.Quantity == 0 {
		return out, errs.BadRequest("数量不能为 0")
	}
	if req.MovementType != MoveAdjust && req.Quantity < 0 {
		return out, errs.BadRequest("入库/出库/损耗数量必须为正")
	}
	happened := time.Now()
	if req.HappenedAt != "" {
		if err := validate.Date("发生日期", req.HappenedAt); err != nil {
			return out, err
		}
		t, _ := time.Parse("2006-01-02", req.HappenedAt)
		happened = t
	}
	balance, err := s.balance(req.BatchID)
	if err != nil {
		return out, err
	}
	delta := req.Quantity
	if req.MovementType == MoveOut || req.MovementType == MoveLoss {
		delta = -req.Quantity
	}
	if balance+delta < 0 {
		return out, errs.Conflict("库存不足，当前结存 " + strconv.FormatFloat(balance, 'f', 2, 64) + " kg")
	}
	if err := s.DB.Exec(`INSERT INTO inventory_movements (batch_id, movement_type, quantity, happened_at, ref_type, ref_id, operator_id, note)
		VALUES (?,?,?,?,?,?,?,?)`, req.BatchID, req.MovementType, req.Quantity, happened, req.RefType, req.RefID, actor.UserID, req.Note).Error; err != nil {
		return out, err
	}
	var id int64
	if err := s.DB.Raw(`SELECT id FROM inventory_movements WHERE batch_id=? AND movement_type=? AND quantity=? AND note=? ORDER BY id DESC LIMIT 1`,
		req.BatchID, req.MovementType, req.Quantity, req.Note).Scan(&id).Error; err != nil {
		return out, err
	}
	list, err := s.Movements(req.BatchID)
	if err != nil {
		return out, err
	}
	for _, m := range list {
		if m.ID == id {
			return m, nil
		}
	}
	return out, errs.Internal("流水登记后未找到")
}

// Balance 返回批次当前结存；供 M7 销售确认与 M8 加工领用校验库存。
func (s *Service) Balance(batchID int64) (float64, error) { return s.balance(batchID) }

func (s *Service) balance(batchID int64) (float64, error) {
	if batchID <= 0 {
		return 0, errs.BadRequest("批次 ID 不合法")
	}
	var n int64
	if err := s.DB.Raw(`SELECT count(*) FROM inventory_batches WHERE id=? AND deleted_at IS NULL`, batchID).Scan(&n).Error; err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, errs.NotFound("库存批次不存在")
	}
	var st stats
	err := s.DB.Raw(`SELECT
		COALESCE(SUM(quantity) FILTER (WHERE movement_type='in'),0) AS in_kg,
		COALESCE(SUM(quantity) FILTER (WHERE movement_type='out'),0) AS out_kg,
		COALESCE(SUM(quantity) FILTER (WHERE movement_type='loss'),0) AS loss_kg,
		COALESCE(SUM(quantity) FILTER (WHERE movement_type='adjust'),0) AS adj_kg
		FROM inventory_movements WHERE batch_id=? AND deleted_at IS NULL`, batchID).Scan(&st).Error
	if err != nil {
		return 0, err
	}
	return st.InKg - st.OutKg - st.LossKg + st.AdjKg, nil
}

// LossRate 返回农产品损耗率 = loss / in；农资批次不计入分母，无入库流水时返回 nil。
func (s *Service) LossRate() (*float64, error) {
	var st stats
	err := s.DB.Raw(`SELECT
		COALESCE(SUM(m.quantity) FILTER (WHERE m.movement_type='in'),0) AS in_kg,
		COALESCE(SUM(m.quantity) FILTER (WHERE m.movement_type='loss'),0) AS loss_kg
		FROM inventory_movements m JOIN inventory_batches b ON b.id=m.batch_id AND b.deleted_at IS NULL
		WHERE m.deleted_at IS NULL AND b.kind='produce'`).Scan(&st).Error
	if err != nil || st.InKg <= 0 {
		return nil, err
	}
	rate := st.LossKg / st.InKg
	return &rate, nil
}

// RegisterRoutes 注册 M6 库存路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}
	rg.GET("/inventory/batches", platform.RequirePerm(platform.PermInventoryView), func(c *gin.Context) {
		list, err := svc.Batches(c.Query("kind"))
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.GET("/inventory/movements", platform.RequirePerm(platform.PermInventoryView), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Query("batch_id"), 10, 64)
		if err != nil {
			platform.Fail(c, errs.BadRequest("batch_id 不合法"))
			return
		}
		list, err := svc.Movements(id)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/inventory/batches", platform.RequirePerm(platform.PermInventoryManage), func(c *gin.Context) {
		var req dto.CreateInventoryBatchRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateBatch(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/inventory/movements", platform.RequirePerm(platform.PermInventoryManage), func(c *gin.Context) {
		var req dto.CreateInventoryMovementRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateMovement(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
