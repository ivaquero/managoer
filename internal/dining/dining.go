package dining

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mancha/internal/platform"
	"mancha/pkg/dto"
	"mancha/pkg/errs"
	"mancha/pkg/validate"
)

// Service 提供 M13 餐饮休闲的数据读写。
type Service struct{ DB *gorm.DB }

const (
	MealBreakfast = "breakfast"
	MealLunch     = "lunch"
	MealDinner    = "dinner"

	HygienePass = "pass"
	HygieneFail = "fail"

	ReservationBooked    = "booked"
	ReservationConfirmed = "confirmed"
	ReservationServed    = "served"
	ReservationCancelled = "cancelled"

	dateLayout = "2006-01-02"
	timeLayout = "15:04"
)

// ===== 菜品与成本 =====

type dishRow struct {
	ID            int64     `gorm:"column:id"`
	Name          string    `gorm:"column:name"`
	Category      string    `gorm:"column:category"`
	Price         float64   `gorm:"column:price"`
	Cost          float64   `gorm:"column:cost"`
	Note          string    `gorm:"column:note"`
	CreatedByName string    `gorm:"column:created_by_name"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (r dishRow) dto() dto.DiningDishDTO {
	return dto.DiningDishDTO{
		ID: r.ID, Name: r.Name, Category: r.Category,
		Price: round2(r.Price), Cost: round2(r.Cost),
		Margin: round2(r.Price - r.Cost), CostRate: costRate(r.Price, r.Cost),
		Note: r.Note, CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt,
	}
}

const dishSelect = `SELECT d.id, d.name, d.category, d.price, d.cost, d.note,
	COALESCE(u.display_name,'') AS created_by_name, d.created_at
	FROM dining_dishes d
	LEFT JOIN users u ON u.id = d.created_by
	WHERE d.deleted_at IS NULL`

// Dishes 返回菜品列表（含成本、毛利与成本率）。
func (s *Service) Dishes() ([]dto.DiningDishDTO, error) {
	rows := []dishRow{}
	if err := s.DB.Raw(dishSelect + ` ORDER BY d.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DiningDishDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *Service) dishByID(id int64) (dto.DiningDishDTO, error) {
	var r dishRow
	if err := s.DB.Raw(dishSelect+` AND d.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.DiningDishDTO{}, err
	}
	if r.ID == 0 {
		return dto.DiningDishDTO{}, errs.NotFound("菜品不存在")
	}
	return r.dto(), nil
}

// CreateDish 新建菜品：名称必填，分类默认「热菜」，售价与成本不可为负。
func (s *Service) CreateDish(req dto.CreateDiningDishRequest, actor platform.Claims) (dto.DiningDishDTO, error) {
	var out dto.DiningDishDTO
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return out, errs.BadRequest("菜品名称不能为空")
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "热菜"
	}
	if req.Price < 0 || req.Cost < 0 {
		return out, errs.BadRequest("售价与成本不能为负")
	}
	var id int64
	if err := s.DB.Raw(`INSERT INTO dining_dishes (name, category, price, cost, note, created_by)
		VALUES (?,?,?,?,?,?) RETURNING id`,
		name, category, round2(req.Price), round2(req.Cost), strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.dish.create", "dining_dish", strconv.FormatInt(id, 10),
		map[string]any{"name": name, "price": round2(req.Price), "cost": round2(req.Cost)})
	return s.dishByID(id)
}

// ===== 每日菜单 =====

type menuRow struct {
	ID            int64     `gorm:"column:id"`
	MenuDate      time.Time `gorm:"column:menu_date"`
	Meal          string    `gorm:"column:meal"`
	DishID        *int64    `gorm:"column:dish_id"`
	DishName      string    `gorm:"column:dish_name"`
	Price         float64   `gorm:"column:price"`
	Cost          float64   `gorm:"column:cost"`
	Note          string    `gorm:"column:note"`
	CreatedByName string    `gorm:"column:created_by_name"`
}

func (r menuRow) dto() dto.DiningMenuEntryDTO {
	return dto.DiningMenuEntryDTO{
		ID: r.ID, MenuDate: r.MenuDate.Format(dateLayout), Meal: r.Meal,
		DishID: r.DishID, DishName: r.DishName, Price: round2(r.Price), Cost: round2(r.Cost),
		Note: r.Note, CreatedByName: r.CreatedByName,
	}
}

const menuSelect = `SELECT m.id, m.menu_date, m.meal, m.dish_id,
	COALESCE(NULLIF(m.dish_name,''), d.name, '') AS dish_name,
	m.price, COALESCE(d.cost, 0) AS cost, m.note,
	COALESCE(u.display_name,'') AS created_by_name
	FROM dining_menu_plans m
	LEFT JOIN dining_dishes d ON d.id = m.dish_id AND d.deleted_at IS NULL
	LEFT JOIN users u ON u.id = m.created_by
	WHERE m.deleted_at IS NULL`

// Menu 返回指定日期（默认今天）的菜单，按早/午/晚餐次排序。
func (s *Service) Menu(date string) ([]dto.DiningMenuEntryDTO, error) {
	d, err := normalizeDate("菜单日期", date)
	if err != nil {
		return nil, err
	}
	rows := []menuRow{}
	if err := s.DB.Raw(menuSelect+` AND m.menu_date = ?
		ORDER BY CASE m.meal WHEN 'breakfast' THEN 1 WHEN 'lunch' THEN 2 ELSE 3 END, m.id`, d).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DiningMenuEntryDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *Service) menuByID(id int64) (dto.DiningMenuEntryDTO, error) {
	var r menuRow
	if err := s.DB.Raw(menuSelect+` AND m.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.DiningMenuEntryDTO{}, err
	}
	if r.ID == 0 {
		return dto.DiningMenuEntryDTO{}, errs.NotFound("菜单项不存在")
	}
	return r.dto(), nil
}

// AddMenu 排入每日菜单：引用菜品时默认沿用其名称、售价与成本；自定义菜名时成本记 0。
func (s *Service) AddMenu(req dto.CreateDiningMenuRequest, actor platform.Claims) (dto.DiningMenuEntryDTO, error) {
	var out dto.DiningMenuEntryDTO
	date, err := normalizeDate("菜单日期", req.MenuDate)
	if err != nil {
		return out, err
	}
	meal := strings.TrimSpace(req.Meal)
	if meal == "" {
		meal = MealLunch
	}
	if err := validate.OneOf("餐次", meal, MealBreakfast, MealLunch, MealDinner); err != nil {
		return out, err
	}
	if req.Price < 0 {
		return out, errs.BadRequest("售价不能为负")
	}
	name := strings.TrimSpace(req.DishName)
	price := round2(req.Price)
	var dishID *int64
	if req.DishID != nil {
		if *req.DishID <= 0 {
			return out, errs.BadRequest("菜品 ID 不合法")
		}
		dish, derr := s.dishByID(*req.DishID)
		if derr != nil {
			return out, derr
		}
		dishID = req.DishID
		name = dish.Name
		if price == 0 {
			price = dish.Price
		}
	}
	if name == "" {
		return out, errs.BadRequest("请选择菜品或填写菜名")
	}
	menuDate, _ := time.Parse(dateLayout, date)
	var id int64
	if err := s.DB.Raw(`INSERT INTO dining_menu_plans (menu_date, meal, dish_id, dish_name, price, note, created_by)
		VALUES (?,?,?,?,?,?,?) RETURNING id`,
		menuDate, meal, dishID, name, price, strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.menu.add", "dining_menu_plan", strconv.FormatInt(id, 10),
		map[string]any{"menu_date": date, "meal": meal, "dish_name": name, "price": price})
	return s.menuByID(id)
}

// RemoveMenu 从当日菜单移除一项（软删除）。
func (s *Service) RemoveMenu(id int64, actor platform.Claims) ([]dto.DiningMenuEntryDTO, error) {
	var n int64
	if err := s.DB.Table("dining_menu_plans").Where("id = ? AND deleted_at IS NULL", id).Count(&n).Error; err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errs.NotFound("菜单项不存在")
	}
	if err := s.DB.Exec(`UPDATE dining_menu_plans SET deleted_at = now(), updated_at = now(), version = version + 1 WHERE id = ?`, id).Error; err != nil {
		return nil, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.menu.remove", "dining_menu_plan", strconv.FormatInt(id, 10), nil)
	return s.Menu("")
}

// ===== 卫生检查 =====

type hygieneRow struct {
	ID            int64      `gorm:"column:id"`
	Area          string     `gorm:"column:area"`
	CheckedOn     time.Time  `gorm:"column:checked_on"`
	Result        string     `gorm:"column:result"`
	Issue         string     `gorm:"column:issue"`
	Rectified     bool       `gorm:"column:rectified"`
	RectifiedAt   *time.Time `gorm:"column:rectified_at"`
	Note          string     `gorm:"column:note"`
	CreatedByName string     `gorm:"column:created_by_name"`
}

func (r hygieneRow) dto() dto.DiningHygieneDTO {
	return dto.DiningHygieneDTO{
		ID: r.ID, Area: r.Area, CheckedOn: r.CheckedOn.Format(dateLayout), Result: r.Result,
		Issue: r.Issue, Rectified: r.Rectified, RectifiedAt: r.RectifiedAt,
		Note: r.Note, CreatedByName: r.CreatedByName,
	}
}

const hygieneSelect = `SELECT h.id, h.area, h.checked_on, h.result, h.issue, h.rectified, h.rectified_at, h.note,
	COALESCE(u.display_name,'') AS created_by_name
	FROM dining_hygiene_checks h
	LEFT JOIN users u ON u.id = h.created_by
	WHERE h.deleted_at IS NULL`

// Hygiene 返回卫生检查列表（按检查日期倒序）。
func (s *Service) Hygiene() ([]dto.DiningHygieneDTO, error) {
	rows := []hygieneRow{}
	if err := s.DB.Raw(hygieneSelect + ` ORDER BY h.checked_on DESC, h.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DiningHygieneDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *Service) hygieneByID(id int64) (dto.DiningHygieneDTO, error) {
	var r hygieneRow
	if err := s.DB.Raw(hygieneSelect+` AND h.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.DiningHygieneDTO{}, err
	}
	if r.ID == 0 {
		return dto.DiningHygieneDTO{}, errs.NotFound("卫生检查记录不存在")
	}
	return r.dto(), nil
}

// CreateHygiene 登记卫生检查：result 为 pass/fail；fail 必须填写问题说明。
func (s *Service) CreateHygiene(req dto.CreateDiningHygieneRequest, actor platform.Claims) (dto.DiningHygieneDTO, error) {
	var out dto.DiningHygieneDTO
	area := strings.TrimSpace(req.Area)
	if area == "" {
		return out, errs.BadRequest("检查区域不能为空")
	}
	date, err := normalizeDate("检查日期", req.CheckedOn)
	if err != nil {
		return out, err
	}
	if err := validate.OneOf("检查结果", req.Result, HygienePass, HygieneFail); err != nil {
		return out, err
	}
	issue := strings.TrimSpace(req.Issue)
	if req.Result == HygieneFail && issue == "" {
		return out, errs.BadRequest("不合格检查需填写问题说明")
	}
	checkedOn, _ := time.Parse(dateLayout, date)
	var id int64
	if err := s.DB.Raw(`INSERT INTO dining_hygiene_checks (area, checked_on, result, issue, note, created_by)
		VALUES (?,?,?,?,?,?) RETURNING id`,
		area, checkedOn, req.Result, issue, strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.hygiene.create", "dining_hygiene_check", strconv.FormatInt(id, 10),
		map[string]any{"area": area, "result": req.Result})
	return s.hygieneByID(id)
}

// RectifyHygiene 登记不合格检查已整改：合格单不可整改，已整改不可重复登记。
func (s *Service) RectifyHygiene(id int64, actor platform.Claims) (dto.DiningHygieneDTO, error) {
	var out dto.DiningHygieneDTO
	cur, err := s.hygieneByID(id)
	if err != nil {
		return out, err
	}
	if cur.Result == HygienePass {
		return out, errs.BadRequest("合格检查无需整改")
	}
	if cur.Rectified {
		return out, errs.Conflict("该检查已完成整改")
	}
	if err := s.DB.Exec(`UPDATE dining_hygiene_checks SET rectified = true, rectified_at = now(), updated_at = now(), version = version + 1 WHERE id = ?`, id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.hygiene.rectify", "dining_hygiene_check", strconv.FormatInt(id, 10), nil)
	return s.hygieneByID(id)
}

// ===== 餐饮采购 =====

type purchaseRow struct {
	ID            int64     `gorm:"column:id"`
	ItemName      string    `gorm:"column:item_name"`
	Qty           float64   `gorm:"column:qty"`
	Unit          string    `gorm:"column:unit"`
	UnitPrice     float64   `gorm:"column:unit_price"`
	Amount        float64   `gorm:"column:amount"`
	Supplier      string    `gorm:"column:supplier"`
	PurchasedOn   time.Time `gorm:"column:purchased_on"`
	Note          string    `gorm:"column:note"`
	CreatedByName string    `gorm:"column:created_by_name"`
}

func (r purchaseRow) dto() dto.DiningPurchaseDTO {
	return dto.DiningPurchaseDTO{
		ID: r.ID, ItemName: r.ItemName, Qty: round2(r.Qty), Unit: r.Unit,
		UnitPrice: round2(r.UnitPrice), Amount: round2(r.Amount), Supplier: r.Supplier,
		PurchasedOn: r.PurchasedOn.Format(dateLayout), Note: r.Note, CreatedByName: r.CreatedByName,
	}
}

const purchaseSelect = `SELECT p.id, p.item_name, p.qty, p.unit, p.unit_price, p.amount, p.supplier, p.purchased_on, p.note,
	COALESCE(u.display_name,'') AS created_by_name
	FROM dining_purchases p
	LEFT JOIN users u ON u.id = p.created_by
	WHERE p.deleted_at IS NULL`

// Purchases 返回餐饮采购记录（按采购日期倒序）。
func (s *Service) Purchases() ([]dto.DiningPurchaseDTO, error) {
	rows := []purchaseRow{}
	if err := s.DB.Raw(purchaseSelect + ` ORDER BY p.purchased_on DESC, p.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DiningPurchaseDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *Service) purchaseByID(id int64) (dto.DiningPurchaseDTO, error) {
	var r purchaseRow
	if err := s.DB.Raw(purchaseSelect+` AND p.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.DiningPurchaseDTO{}, err
	}
	if r.ID == 0 {
		return dto.DiningPurchaseDTO{}, errs.NotFound("采购记录不存在")
	}
	return r.dto(), nil
}

// CreatePurchase 登记餐饮采购：数量必须大于 0，金额按 qty * unit_price 两位小数计算。
func (s *Service) CreatePurchase(req dto.CreateDiningPurchaseRequest, actor platform.Claims) (dto.DiningPurchaseDTO, error) {
	var out dto.DiningPurchaseDTO
	item := strings.TrimSpace(req.ItemName)
	if item == "" {
		return out, errs.BadRequest("采购品名不能为空")
	}
	if err := validate.Positive("数量", req.Qty); err != nil {
		return out, err
	}
	if req.UnitPrice < 0 {
		return out, errs.BadRequest("单价不能为负")
	}
	unit := strings.TrimSpace(req.Unit)
	if unit == "" {
		unit = "kg"
	}
	date, err := normalizeDate("采购日期", req.PurchasedOn)
	if err != nil {
		return out, err
	}
	purchasedOn, _ := time.Parse(dateLayout, date)
	amount := purchaseAmount(req.Qty, req.UnitPrice)
	var id int64
	if err := s.DB.Raw(`INSERT INTO dining_purchases (item_name, qty, unit, unit_price, amount, supplier, purchased_on, note, created_by)
		VALUES (?,?,?,?,?,?,?,?,?) RETURNING id`,
		item, round2(req.Qty), unit, round2(req.UnitPrice), amount, strings.TrimSpace(req.Supplier), purchasedOn,
		strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.purchase.create", "dining_purchase", strconv.FormatInt(id, 10),
		map[string]any{"item_name": item, "qty": round2(req.Qty), "amount": amount})
	return s.purchaseByID(id)
}

// ===== 预订 =====

type reservationRow struct {
	ID            int64     `gorm:"column:id"`
	CustomerName  string    `gorm:"column:customer_name"`
	Phone         string    `gorm:"column:phone"`
	PartySize     int       `gorm:"column:party_size"`
	ResDate       time.Time `gorm:"column:res_date"`
	ResTime       string    `gorm:"column:res_time"`
	TableNo       string    `gorm:"column:table_no"`
	Status        string    `gorm:"column:status"`
	Deposit       float64   `gorm:"column:deposit"`
	Note          string    `gorm:"column:note"`
	CreatedByName string    `gorm:"column:created_by_name"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (r reservationRow) dto() dto.DiningReservationDTO {
	return dto.DiningReservationDTO{
		ID: r.ID, CustomerName: r.CustomerName, Phone: r.Phone, PartySize: r.PartySize,
		ResDate: r.ResDate.Format(dateLayout), ResTime: r.ResTime, TableNo: r.TableNo,
		Status: r.Status, Deposit: round2(r.Deposit), Note: r.Note,
		CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt,
	}
}

const reservationSelect = `SELECT r.id, r.customer_name, r.phone, r.party_size, r.res_date, r.res_time, r.table_no,
	r.status, r.deposit, r.note, COALESCE(u.display_name,'') AS created_by_name, r.created_at
	FROM dining_reservations r
	LEFT JOIN users u ON u.id = r.created_by
	WHERE r.deleted_at IS NULL`

// Reservations 返回预订列表；date 与 status 均可留空表示不过滤。
func (s *Service) Reservations(date, status string) ([]dto.DiningReservationDTO, error) {
	sql := reservationSelect
	args := []any{}
	if strings.TrimSpace(date) != "" {
		if err := validate.Date("预订日期", date); err != nil {
			return nil, err
		}
		sql += ` AND r.res_date = ?`
		args = append(args, date)
	}
	if strings.TrimSpace(status) != "" {
		if err := validate.OneOf("预订状态", status, ReservationBooked, ReservationConfirmed, ReservationServed, ReservationCancelled); err != nil {
			return nil, err
		}
		sql += ` AND r.status = ?`
		args = append(args, status)
	}
	rows := []reservationRow{}
	if err := s.DB.Raw(sql+` ORDER BY r.res_date DESC, r.res_time, r.id DESC`, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DiningReservationDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *Service) reservationByID(id int64) (dto.DiningReservationDTO, error) {
	var r reservationRow
	if err := s.DB.Raw(reservationSelect+` AND r.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.DiningReservationDTO{}, err
	}
	if r.ID == 0 {
		return dto.DiningReservationDTO{}, errs.NotFound("预订不存在")
	}
	return r.dto(), nil
}

// CreateReservation 新建预订：初始状态 booked；res_time 省略或为空时表示未定具体时间。
func (s *Service) CreateReservation(req dto.CreateDiningReservationRequest, actor platform.Claims) (dto.DiningReservationDTO, error) {
	var out dto.DiningReservationDTO
	name := strings.TrimSpace(req.CustomerName)
	if name == "" {
		return out, errs.BadRequest("预订人不能为空")
	}
	if req.PartySize <= 0 {
		return out, errs.BadRequest("人数必须大于 0")
	}
	if req.Deposit < 0 {
		return out, errs.BadRequest("订金不能为负")
	}
	date, err := normalizeDate("预订日期", req.ResDate)
	if err != nil {
		return out, err
	}
	resTime := strings.TrimSpace(req.ResTime)
	if resTime != "" {
		if _, perr := time.Parse(timeLayout, resTime); perr != nil {
			return out, errs.BadRequest("预订时间需为 HH:MM 格式")
		}
	}
	resDate, _ := time.Parse(dateLayout, date)
	var id int64
	if err := s.DB.Raw(`INSERT INTO dining_reservations
		(customer_name, phone, party_size, res_date, res_time, table_no, status, deposit, note, created_by)
		VALUES (?,?,?,?,?,?,?,?,?,?) RETURNING id`,
		name, strings.TrimSpace(req.Phone), req.PartySize, resDate, resTime, strings.TrimSpace(req.TableNo),
		ReservationBooked, round2(req.Deposit), strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.reservation.create", "dining_reservation", strconv.FormatInt(id, 10),
		map[string]any{"customer_name": name, "party_size": req.PartySize, "res_date": date})
	return s.reservationByID(id)
}

// SetReservationStatus 推进预订状态：booked → confirmed → served，或 booked/confirmed → cancelled。
func (s *Service) SetReservationStatus(id int64, req dto.DiningReservationStatusRequest, actor platform.Claims) (dto.DiningReservationDTO, error) {
	var out dto.DiningReservationDTO
	if err := validate.OneOf("预订状态", req.Status, ReservationConfirmed, ReservationServed, ReservationCancelled); err != nil {
		return out, err
	}
	cur, err := s.reservationByID(id)
	if err != nil {
		return out, err
	}
	if terr := checkReservationTransition(cur.Status, req.Status); terr != nil {
		return out, terr
	}
	if err := s.DB.Exec(`UPDATE dining_reservations SET status = ?, updated_at = now(), version = version + 1 WHERE id = ?`,
		req.Status, id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "dining.reservation.status", "dining_reservation", strconv.FormatInt(id, 10),
		map[string]any{"from": cur.Status, "to": req.Status})
	return s.reservationByID(id)
}

// ===== 汇总 =====

// Stats 返回餐饮休闲汇总：菜品成本率、卫生合格率与未整改问题、本月采购金额、预订情况。
func (s *Service) Stats() (dto.DiningStats, error) {
	var st dto.DiningStats
	var row struct {
		DishCount              int     `gorm:"column:dish_count"`
		DishPriceSum           float64 `gorm:"column:dish_price_sum"`
		DishCostSum            float64 `gorm:"column:dish_cost_sum"`
		HygieneTotal           int     `gorm:"column:hygiene_total"`
		HygienePass            int     `gorm:"column:hygiene_pass"`
		HygieneOpen            int     `gorm:"column:hygiene_open"`
		PurchaseCountMonth     int     `gorm:"column:purchase_count_month"`
		PurchaseAmountMonth    float64 `gorm:"column:purchase_amount_month"`
		ReservationTotal       int     `gorm:"column:reservation_total"`
		ReservationActive      int     `gorm:"column:reservation_active"`
		ReservationUpcoming    int     `gorm:"column:reservation_upcoming"`
		ReservationUpcomingPax int     `gorm:"column:reservation_upcoming_pax"`
	}
	if err := s.DB.Raw(`SELECT
		(SELECT COUNT(*) FROM dining_dishes WHERE deleted_at IS NULL) AS dish_count,
		(SELECT COALESCE(SUM(price), 0) FROM dining_dishes WHERE deleted_at IS NULL) AS dish_price_sum,
		(SELECT COALESCE(SUM(cost), 0) FROM dining_dishes WHERE deleted_at IS NULL) AS dish_cost_sum,
		(SELECT COUNT(*) FROM dining_hygiene_checks WHERE deleted_at IS NULL) AS hygiene_total,
		(SELECT COUNT(*) FROM dining_hygiene_checks WHERE deleted_at IS NULL AND result = 'pass') AS hygiene_pass,
		(SELECT COUNT(*) FROM dining_hygiene_checks WHERE deleted_at IS NULL AND result = 'fail' AND NOT rectified) AS hygiene_open,
		(SELECT COUNT(*) FROM dining_purchases WHERE deleted_at IS NULL AND purchased_on >= date_trunc('month', CURRENT_DATE)::date) AS purchase_count_month,
		(SELECT COALESCE(SUM(amount), 0) FROM dining_purchases WHERE deleted_at IS NULL AND purchased_on >= date_trunc('month', CURRENT_DATE)::date) AS purchase_amount_month,
		(SELECT COUNT(*) FROM dining_reservations WHERE deleted_at IS NULL) AS reservation_total,
		(SELECT COUNT(*) FROM dining_reservations WHERE deleted_at IS NULL AND status IN ('booked','confirmed')) AS reservation_active,
		(SELECT COUNT(*) FROM dining_reservations WHERE deleted_at IS NULL AND status IN ('booked','confirmed') AND res_date >= CURRENT_DATE) AS reservation_upcoming,
		(SELECT COALESCE(SUM(party_size), 0) FROM dining_reservations WHERE deleted_at IS NULL AND status IN ('booked','confirmed') AND res_date >= CURRENT_DATE) AS reservation_upcoming_pax`).Scan(&row).Error; err != nil {
		return st, err
	}
	st = dto.DiningStats{
		DishCount: row.DishCount, HygieneTotal: row.HygieneTotal, HygienePass: row.HygienePass,
		HygieneOpenIssues: row.HygieneOpen, PurchaseCountMonth: row.PurchaseCountMonth,
		PurchaseAmountMonth: round2(row.PurchaseAmountMonth), ReservationTotal: row.ReservationTotal,
		ReservationActive: row.ReservationActive, ReservationUpcoming: row.ReservationUpcoming,
		ReservationUpcomingPax: row.ReservationUpcomingPax,
	}
	st.AvgCostRate = costRate(row.DishPriceSum, row.DishCostSum)
	if row.HygieneTotal > 0 {
		v := float64(row.HygienePass) / float64(row.HygieneTotal)
		st.HygienePassRate = &v
	}
	return st, nil
}

// ===== 纯函数（便于单测） =====

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// purchaseAmount 计算采购金额：数量 × 单价，四舍五入到两位小数。
func purchaseAmount(qty, unitPrice float64) float64 {
	return round2(qty * unitPrice)
}

// costRate 返回成本率（成本 / 售价）；售价不大于 0 时无意义返回 nil。
func costRate(price, cost float64) *float64 {
	if price <= 0 {
		return nil
	}
	r := cost / price
	return &r
}

// normalizeDate 规范化可选日期：空值取今天，非空必须为 YYYY-MM-DD。
func normalizeDate(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Now().Format(dateLayout), nil
	}
	if err := validate.Date(field, v); err != nil {
		return "", err
	}
	return v, nil
}

// checkReservationTransition 校验预订状态流转是否合法。
func checkReservationTransition(from, to string) error {
	if from == to {
		return errs.BadRequest("预订已处于该状态")
	}
	switch from {
	case ReservationBooked:
		// booked 可推进到 confirmed / served / cancelled
		return nil
	case ReservationConfirmed:
		// confirmed 只能推进到 served 或 cancelled，不能退回 booked
		if to == ReservationServed || to == ReservationCancelled {
			return nil
		}
		return errs.BadRequest("已确认预订不能退回或改为「" + StatusText(to) + "」")
	case ReservationServed:
		return errs.Conflict("预订已就餐，不能再变更状态")
	case ReservationCancelled:
		return errs.Conflict("预订已取消，不能再变更状态")
	default:
		return errs.BadRequest("当前预订状态异常：" + from)
	}
}

// StatusText 返回预订状态中文名（供审计与展示参考）。
func StatusText(status string) string {
	switch status {
	case ReservationBooked:
		return "已预订"
	case ReservationConfirmed:
		return "已确认"
	case ReservationServed:
		return "已就餐"
	case ReservationCancelled:
		return "已取消"
	default:
		return status
	}
}

// RegisterRoutes 注册 M13 餐饮休闲路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}
	view := platform.RequirePerm(platform.PermDiningView)
	manage := platform.RequirePerm(platform.PermDiningManage)

	rg.GET("/dining/dishes", view, func(c *gin.Context) {
		list, err := svc.Dishes()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/dining/dishes", manage, func(c *gin.Context) {
		var req dto.CreateDiningDishRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateDish(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/dining/menu", view, func(c *gin.Context) {
		list, err := svc.Menu(c.Query("date"))
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/dining/menu", manage, func(c *gin.Context) {
		var req dto.CreateDiningMenuRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.AddMenu(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.DELETE("/dining/menu/:id", manage, func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			platform.Fail(c, errs.BadRequest("菜单项 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.RemoveMenu(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/dining/hygiene", view, func(c *gin.Context) {
		list, err := svc.Hygiene()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/dining/hygiene", manage, func(c *gin.Context) {
		var req dto.CreateDiningHygieneRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateHygiene(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/dining/hygiene/:id/rectify", manage, func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			platform.Fail(c, errs.BadRequest("检查记录 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.RectifyHygiene(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/dining/purchases", view, func(c *gin.Context) {
		list, err := svc.Purchases()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/dining/purchases", manage, func(c *gin.Context) {
		var req dto.CreateDiningPurchaseRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreatePurchase(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/dining/reservations", view, func(c *gin.Context) {
		list, err := svc.Reservations(c.Query("date"), c.Query("status"))
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/dining/reservations", manage, func(c *gin.Context) {
		var req dto.CreateDiningReservationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateReservation(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/dining/reservations/:id/status", manage, func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			platform.Fail(c, errs.BadRequest("预订 ID 不合法"))
			return
		}
		var req dto.DiningReservationStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.SetReservationStatus(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/dining/stats", view, func(c *gin.Context) {
		st, err := svc.Stats()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, st)
	})
}
