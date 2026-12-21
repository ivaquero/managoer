// Package sales 对应 M7 销售与配送（P1）：客户、订单、配送。
// 订单确认回写 M1 需求；配送自动生成 inventory_movements(out, ref_type='sale')，不另建库存。
package sales

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/demand"
	"farm-platform/internal/inventory"
	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
	"farm-platform/pkg/validate"
)

// 订单状态与配送渠道。
const (
	StatusDraft     = "draft"
	StatusConfirmed = "confirmed"
	StatusDelivered = "delivered"
	StatusCancelled = "cancelled"

	ChannelRetail     = "retail"
	ChannelRestaurant = "restaurant"
	ChannelProcessing = "processing"
	ChannelOther      = "other"
)

type Service struct {
	DB  *gorm.DB
	Hub *sse.Hub
}

type customerRow struct {
	ID           int64     `gorm:"column:id"`
	CustomerCode string    `gorm:"column:customer_code"`
	Name         string    `gorm:"column:name"`
	Contact      string    `gorm:"column:contact"`
	Phone        string    `gorm:"column:phone"`
	Channel      string    `gorm:"column:channel"`
	Note         string    `gorm:"column:note"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (r customerRow) dto() dto.SalesCustomerDTO {
	return dto.SalesCustomerDTO{
		ID: r.ID, CustomerCode: r.CustomerCode, Name: r.Name, Contact: r.Contact,
		Phone: r.Phone, Channel: r.Channel, Note: r.Note, CreatedAt: r.CreatedAt,
	}
}

type orderRow struct {
	ID               int64      `gorm:"column:id"`
	OrderNo          string     `gorm:"column:order_no"`
	CustomerID       int64      `gorm:"column:customer_id"`
	CustomerName     string     `gorm:"column:customer_name"`
	VarietyID        int64      `gorm:"column:variety_id"`
	VarietyName      string     `gorm:"column:variety_name"`
	InventoryBatchID *int64     `gorm:"column:inventory_batch_id"`
	BatchCode        string     `gorm:"column:batch_code"`
	QuantityKg       float64    `gorm:"column:quantity_kg"`
	UnitPrice        float64    `gorm:"column:unit_price"`
	Amount           float64    `gorm:"column:amount"`
	OrderDate        time.Time  `gorm:"column:order_date"`
	DeliveryDate     *time.Time `gorm:"column:delivery_date"`
	Status           string     `gorm:"column:status"`
	DemandID         *int64     `gorm:"column:demand_id"`
	DeliveredAt      *time.Time `gorm:"column:delivered_at"`
	Note             string     `gorm:"column:note"`
	Version          int        `gorm:"column:version"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
}

func (r orderRow) dto() dto.SalesOrderDTO {
	return dto.SalesOrderDTO{
		ID: r.ID, OrderNo: r.OrderNo, CustomerID: r.CustomerID, CustomerName: r.CustomerName,
		VarietyID: r.VarietyID, VarietyName: r.VarietyName, InventoryBatchID: r.InventoryBatchID,
		BatchCode: r.BatchCode, QuantityKg: r.QuantityKg, UnitPrice: r.UnitPrice, Amount: r.Amount,
		OrderDate: r.OrderDate, DeliveryDate: r.DeliveryDate, Status: r.Status, DemandID: r.DemandID,
		DeliveredAt: r.DeliveredAt, Note: r.Note, Version: r.Version, CreatedAt: r.CreatedAt,
	}
}

const orderSelect = `SELECT o.id, o.order_no, o.customer_id, COALESCE(c.name,'') AS customer_name,
	o.variety_id, COALESCE(v.name,'') AS variety_name, o.inventory_batch_id, COALESCE(b.batch_code,'') AS batch_code,
	o.quantity_kg, o.unit_price, o.amount, o.order_date, o.delivery_date, o.status,
	o.demand_id, o.delivered_at, o.note, o.version, o.created_at
	FROM sales_orders o
	LEFT JOIN sales_customers c ON c.id=o.customer_id
	LEFT JOIN varieties v ON v.id=o.variety_id
	LEFT JOIN inventory_batches b ON b.id=o.inventory_batch_id
	WHERE o.deleted_at IS NULL`

// Customers 返回客户列表。
func (s *Service) Customers() ([]dto.SalesCustomerDTO, error) {
	rows := []customerRow{}
	if err := s.DB.Raw(`SELECT id, customer_code, name, contact, phone, channel, note, created_at
		FROM sales_customers WHERE deleted_at IS NULL ORDER BY id`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.SalesCustomerDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// CreateCustomer 新建客户，客户编码唯一。
func (s *Service) CreateCustomer(req dto.CreateSalesCustomerRequest, actor platform.Claims) (dto.SalesCustomerDTO, error) {
	var out dto.SalesCustomerDTO
	code := strings.TrimSpace(req.CustomerCode)
	name := strings.TrimSpace(req.Name)
	if err := validate.NotEmpty("客户编码", code); err != nil {
		return out, err
	}
	if err := validate.NotEmpty("客户名称", name); err != nil {
		return out, err
	}
	channel := req.Channel
	if channel == "" {
		channel = ChannelRetail
	}
	if err := validate.OneOf("客户渠道", channel, ChannelRetail, ChannelRestaurant, ChannelProcessing, ChannelOther); err != nil {
		return out, err
	}
	var n int64
	if err := s.DB.Table("sales_customers").Where("customer_code = ? AND deleted_at IS NULL", code).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("客户编码已存在：" + code)
	}
	if err := s.DB.Exec(`INSERT INTO sales_customers (customer_code, name, contact, phone, channel, note, created_by)
		VALUES (?,?,?,?,?,?,?)`, code, name, req.Contact, req.Phone, channel, req.Note, actor.UserID).Error; err != nil {
		return out, err
	}
	var id int64
	if err := s.DB.Raw(`SELECT id FROM sales_customers WHERE customer_code=?`, code).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "sales.customer.create", "sales_customer", strconv.FormatInt(id, 10), map[string]any{"code": code, "name": name})
	return s.customerByID(id)
}

func (s *Service) customerByID(id int64) (dto.SalesCustomerDTO, error) {
	var r customerRow
	if err := s.DB.Raw(`SELECT id, customer_code, name, contact, phone, channel, note, created_at
		FROM sales_customers WHERE id=? AND deleted_at IS NULL`, id).Scan(&r).Error; err != nil {
		return dto.SalesCustomerDTO{}, err
	}
	if r.ID == 0 {
		return dto.SalesCustomerDTO{}, errs.NotFound("客户不存在")
	}
	return r.dto(), nil
}

// Orders 返回订单列表，可按状态过滤。
func (s *Service) Orders(status string) ([]dto.SalesOrderDTO, error) {
	q := orderSelect
	args := []any{}
	if status != "" {
		q += ` AND o.status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY o.order_date DESC, o.id DESC`
	rows := []orderRow{}
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.SalesOrderDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *Service) getOrder(id int64) (dto.SalesOrderDTO, error) {
	var r orderRow
	if err := s.DB.Raw(orderSelect+` AND o.id=?`, id).Scan(&r).Error; err != nil {
		return dto.SalesOrderDTO{}, err
	}
	if r.ID == 0 {
		return dto.SalesOrderDTO{}, errs.NotFound("销售订单不存在")
	}
	return r.dto(), nil
}

// Deliveries 返回配送记录；orderID<=0 时返回全部。
func (s *Service) Deliveries(orderID int64) ([]dto.SalesDeliveryDTO, error) {
	q := `SELECT d.id, d.order_id, o.order_no, d.quantity_kg, d.delivered_at, d.driver, d.note, d.movement_id, d.created_at
		FROM sales_deliveries d JOIN sales_orders o ON o.id=d.order_id
		WHERE d.deleted_at IS NULL`
	args := []any{}
	if orderID > 0 {
		q += ` AND d.order_id=?`
		args = append(args, orderID)
	}
	q += ` ORDER BY d.delivered_at DESC, d.id DESC`
	out := []dto.SalesDeliveryDTO{}
	if err := s.DB.Raw(q, args...).Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// CreateOrder 新建草稿订单；订单号留空时自动生成。
func (s *Service) CreateOrder(req dto.CreateSalesOrderRequest, actor platform.Claims) (dto.SalesOrderDTO, error) {
	var out dto.SalesOrderDTO
	orderNo := strings.TrimSpace(req.OrderNo)
	if orderNo == "" {
		orderNo = "SO-" + time.Now().Format("20060102") + "-" + strconv.FormatInt(time.Now().UnixNano()%100000, 10)
	}
	if req.QuantityKg <= 0 {
		return out, errs.BadRequest("订单数量必须大于 0")
	}
	if req.UnitPrice < 0 {
		return out, errs.BadRequest("单价不能为负数")
	}
	orderDate := time.Now()
	if req.OrderDate != "" {
		if err := validate.Date("订单日期", req.OrderDate); err != nil {
			return out, err
		}
		orderDate, _ = time.Parse("2006-01-02", req.OrderDate)
	}
	var deliveryDate any
	if req.DeliveryDate != "" {
		if err := validate.Date("交付日期", req.DeliveryDate); err != nil {
			return out, err
		}
		d, _ := time.Parse("2006-01-02", req.DeliveryDate)
		deliveryDate = d
	}
	var n int64
	if err := s.DB.Table("sales_customers").Where("id=? AND deleted_at IS NULL", req.CustomerID).Count(&n).Error; err != nil {
		return out, err
	}
	if n == 0 {
		return out, errs.BadRequest("客户不存在")
	}
	if err := s.DB.Table("varieties").Where("id=? AND deleted_at IS NULL", req.VarietyID).Count(&n).Error; err != nil {
		return out, err
	}
	if n == 0 {
		return out, errs.BadRequest("品种不存在")
	}
	if req.InventoryBatchID != nil {
		var kind string
		if err := s.DB.Raw(`SELECT kind FROM inventory_batches WHERE id=? AND deleted_at IS NULL`, *req.InventoryBatchID).Scan(&kind).Error; err != nil {
			return out, err
		}
		if kind != inventory.KindProduce {
			return out, errs.BadRequest("出库批次须为农产品批次")
		}
	}
	if err := s.DB.Table("sales_orders").Where("order_no = ? AND deleted_at IS NULL", orderNo).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("订单号已存在：" + orderNo)
	}
	amount := req.QuantityKg * req.UnitPrice
	if err := s.DB.Exec(`INSERT INTO sales_orders
		(order_no, customer_id, variety_id, inventory_batch_id, quantity_kg, unit_price, amount, order_date, delivery_date, status, note, created_by)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		orderNo, req.CustomerID, req.VarietyID, req.InventoryBatchID, req.QuantityKg, req.UnitPrice, amount,
		orderDate, deliveryDate, StatusDraft, req.Note, actor.UserID).Error; err != nil {
		return out, err
	}
	var id int64
	if err := s.DB.Raw(`SELECT id FROM sales_orders WHERE order_no=?`, orderNo).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "sales.order.create", "sales_order", strconv.FormatInt(id, 10), map[string]any{"order_no": orderNo, "quantity_kg": req.QuantityKg})
	return s.getOrder(id)
}

// ConfirmOrder 确认订单：校验库存，并回写一条 M1 销售需求；重复确认返回 409。
func (s *Service) ConfirmOrder(id int64, actor platform.Claims) (dto.SalesOrderDTO, error) {
	o, err := s.getOrder(id)
	if err != nil {
		return o, err
	}
	if o.Status != StatusDraft {
		return o, errs.Conflict("仅草稿订单可确认，当前状态：" + o.Status)
	}
	if o.InventoryBatchID != nil {
		balance, err := (&inventory.Service{DB: s.DB}).Balance(*o.InventoryBatchID)
		if err != nil {
			return o, err
		}
		if balance < o.QuantityKg {
			return o, errs.Conflict("库存不足，无法确认订单：结存 " + strconv.FormatFloat(balance, 'f', 2, 64) + " kg")
		}
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var demandID *int64
		if o.DemandID == nil {
			created, derr := (&demand.Service{DB: tx, Hub: s.Hub}).Create(dto.CreateDemandRequest{
				Week: platform.WeekOf(o.OrderDate), Source: demand.SourceSales,
				VarietyID: o.VarietyID, QuantityKg: o.QuantityKg,
				Note: "M7 订单 " + o.OrderNo + " 回写需求",
			}, actor)
			if derr != nil {
				return derr
			}
			demandID = &created.ID
		}
		return tx.Exec(`UPDATE sales_orders SET status=?, demand_id=COALESCE(?, demand_id), version=version+1, updated_at=now()
			WHERE id=? AND deleted_at IS NULL AND status=?`, StatusConfirmed, demandID, id, StatusDraft).Error
	})
	if err != nil {
		return o, err
	}
	platform.Audit(s.DB, &actor.UserID, "sales.order.confirm", "sales_order", strconv.FormatInt(id, 10), map[string]any{"order_no": o.OrderNo, "demand_id": o.DemandID})
	return s.getOrder(id)
}

// DeliverOrder 配送登记：确认单自动生成销售出库流水，重复配送返回 409。
func (s *Service) DeliverOrder(id int64, req dto.SalesDeliverRequest, actor platform.Claims) (dto.SalesOrderDTO, error) {
	o, err := s.getOrder(id)
	if err != nil {
		return o, err
	}
	if o.Status != StatusConfirmed {
		return o, errs.Conflict("仅已确认订单可配送，当前状态：" + o.Status)
	}
	if o.InventoryBatchID == nil {
		return o, errs.BadRequest("订单未关联库存批次，无法自动出库")
	}
	qty := req.QuantityKg
	if qty == 0 {
		qty = o.QuantityKg
	}
	if qty <= 0 || qty > o.QuantityKg {
		return o, errs.BadRequest("配送数量须大于 0 且不超过订单数量")
	}
	delivered := time.Now()
	if req.DeliveredAt != "" {
		if err := validate.Date("配送日期", req.DeliveredAt); err != nil {
			return o, err
		}
		delivered, _ = time.Parse("2006-01-02", req.DeliveredAt)
	}
	var movementID int64
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		mv, merr := (&inventory.Service{DB: tx}).CreateMovement(dto.CreateInventoryMovementRequest{
			BatchID: *o.InventoryBatchID, MovementType: inventory.MoveOut, Quantity: qty,
			HappenedAt: req.DeliveredAt, RefType: "sale", RefID: &o.ID,
			Note: "订单 " + o.OrderNo + " 配送出库",
		}, actor)
		if merr != nil {
			return merr
		}
		movementID = mv.ID
		if err := tx.Exec(`INSERT INTO sales_deliveries (order_id, quantity_kg, delivered_at, driver, note, movement_id, created_by)
			VALUES (?,?,?,?,?,?,?)`, id, qty, delivered, req.Driver, req.Note, movementID, actor.UserID).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE sales_orders SET status=?, delivered_at=?, version=version+1, updated_at=now()
			WHERE id=? AND deleted_at IS NULL AND status=?`, StatusDelivered, delivered, id, StatusConfirmed).Error
	})
	if err != nil {
		return o, err
	}
	platform.Audit(s.DB, &actor.UserID, "sales.order.deliver", "sales_order", strconv.FormatInt(id, 10), map[string]any{"order_no": o.OrderNo, "quantity_kg": qty, "movement_id": movementID})
	return s.getOrder(id)
}

// CancelOrder 取消草稿或已确认订单；不影响库存流水。
func (s *Service) CancelOrder(id int64, actor platform.Claims) (dto.SalesOrderDTO, error) {
	o, err := s.getOrder(id)
	if err != nil {
		return o, err
	}
	if o.Status != StatusDraft && o.Status != StatusConfirmed {
		return o, errs.Conflict("当前订单状态不可取消：" + o.Status)
	}
	if err := s.DB.Exec(`UPDATE sales_orders SET status=?, version=version+1, updated_at=now()
		WHERE id=? AND deleted_at IS NULL`, StatusCancelled, id).Error; err != nil {
		return o, err
	}
	platform.Audit(s.DB, &actor.UserID, "sales.order.cancel", "sales_order", strconv.FormatInt(id, 10), map[string]any{"order_no": o.OrderNo})
	return s.getOrder(id)
}

// RegisterRoutes 注册 M7 路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, hub *sse.Hub) {
	svc := &Service{DB: db, Hub: hub}

	rg.GET("/sales/customers", platform.RequirePerm(platform.PermSalesView), func(c *gin.Context) {
		list, err := svc.Customers()
		if err != nil {
			platform.Fail(c, fmt.Errorf("list sales customers: %w", err))
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/sales/customers", platform.RequirePerm(platform.PermSalesManage), func(c *gin.Context) {
		var req dto.CreateSalesCustomerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateCustomer(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.GET("/sales/orders", platform.RequirePerm(platform.PermSalesView), func(c *gin.Context) {
		list, err := svc.Orders(c.Query("status"))
		if err != nil {
			platform.Fail(c, fmt.Errorf("list sales orders: %w", err))
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/sales/orders", platform.RequirePerm(platform.PermSalesManage), func(c *gin.Context) {
		var req dto.CreateSalesOrderRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateOrder(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.GET("/sales/deliveries", platform.RequirePerm(platform.PermSalesView), func(c *gin.Context) {
		id, _ := strconv.ParseInt(c.Query("order_id"), 10, 64)
		list, err := svc.Deliveries(id)
		if err != nil {
			platform.Fail(c, fmt.Errorf("list sales deliveries: %w", err))
			return
		}
		platform.OK(c, list)
	})

	registerOrderAction := func(action string, fn func(int64, platform.Claims) (dto.SalesOrderDTO, error)) {
		rg.POST("/sales/orders/:id/"+action, platform.RequirePerm(platform.PermSalesManage), func(c *gin.Context) {
			id, err := strconv.ParseInt(c.Param("id"), 10, 64)
			if err != nil || id <= 0 {
				platform.Fail(c, errs.BadRequest("订单 ID 不合法"))
				return
			}
			actor, _ := platform.CurrentUser(c)
			out, err := fn(id, actor)
			if err != nil {
				platform.Fail(c, err)
				return
			}
			platform.OK(c, out)
		})
	}
	registerOrderAction("confirm", svc.ConfirmOrder)
	registerOrderAction("cancel", svc.CancelOrder)

	rg.POST("/sales/orders/:id/deliver", platform.RequirePerm(platform.PermSalesManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("订单 ID 不合法"))
			return
		}
		var req dto.SalesDeliverRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.DeliverOrder(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
