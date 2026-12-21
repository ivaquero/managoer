package platform

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// DefaultPassword 是种子账号的初始密码（仅用于本地原型与演示）。
const DefaultPassword = "farm123456"

// WeekOf 返回 t 所在 ISO 周，形如 2026-W52。
func WeekOf(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

func ptrTime(t time.Time) *time.Time { return &t }
func ptrInt64(v int64) *int64        { return &v }

// Seed 写入原型演示数据：基础数据仅空库时写入；需求种子在 demand_entries 为空时补齐（兼容已有开发库升级）。
func Seed(db *gorm.DB) error {
	var count int64
	if err := db.Model(&User{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		if err := seedBase(db); err != nil {
			return err
		}
	}
	if err := ensureDemoUsers(db); err != nil {
		return err
	}
	if err := seedDemands(db); err != nil {
		return err
	}
	if err := seedPlanWeeks(db); err != nil {
		return err
	}
	if err := seedInspection(db); err != nil {
		return err
	}
	if err := seedP1(db); err != nil {
		return err
	}
	if err := seedSales(db); err != nil {
		return err
	}
	if err := seedTraining(db); err != nil {
		return err
	}
	return seedPeople(db)
}

// ensureDemoUsers 补齐销售、加工/餐饮、普通员工演示账号（M1/M3 演示角色），已存在则跳过。
func ensureDemoUsers(db *gorm.DB) error {
	demo := []User{
		{Username: "sales", DisplayName: "苏小莉", Role: RoleSales},
		{Username: "processor", DisplayName: "何师傅", Role: RoleProcessor},
		{Username: "employee", DisplayName: "小李", Role: RoleEmployee},
	}
	hash, err := HashPassword(DefaultPassword)
	if err != nil {
		return err
	}
	for _, u := range demo {
		var n int64
		if err := db.Model(&User{}).Where("username = ?", u.Username).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		u.PasswordHash = hash
		u.Active = true
		if err := db.Create(&u).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedBase(db *gorm.DB) error {
	hash, err := HashPassword(DefaultPassword)
	if err != nil {
		return err
	}
	now := time.Now()
	thisWeek := WeekOf(now)

	return db.Transaction(func(tx *gorm.DB) error {
		users := []User{
			{Username: "boss", PasswordHash: hash, DisplayName: "陈场长", Role: RoleBoss, Active: true},
			{Username: "supervisor", PasswordHash: hash, DisplayName: "林主管", Role: RoleSupervisor, Active: true},
			{Username: "worker", PasswordHash: hash, DisplayName: "阿明", Role: RoleWorker, Active: true},
			{Username: "inspector", PasswordHash: hash, DisplayName: "小周", Role: RoleInspector, Active: true},
		}
		if err := tx.Create(&users).Error; err != nil {
			return err
		}
		boss, supervisor, worker, inspector := users[0], users[1], users[2], users[3]

		plots := []Plot{
			{Name: "A1 叶菜一区", Zone: "A区", AreaMu: 2.5, OwnerUserID: ptrInt64(worker.ID)},
			{Name: "A2 叶菜二区", Zone: "A区", AreaMu: 2.0, OwnerUserID: ptrInt64(worker.ID)},
			{Name: "B1 瓜果区", Zone: "B区", AreaMu: 5.0, OwnerUserID: ptrInt64(worker.ID)},
			{Name: "C1 茄果区", Zone: "C区", AreaMu: 3.0, OwnerUserID: ptrInt64(supervisor.ID)},
		}
		if err := tx.Create(&plots).Error; err != nil {
			return err
		}

		varieties := []Variety{
			{Name: "空心菜", Category: "叶菜", Tier: "第一梯队", SafetyStockKg: 40, Unit: "kg"},
			{Name: "小白菜", Category: "叶菜", Tier: "第一梯队", SafetyStockKg: 40, Unit: "kg"},
			{Name: "上海青", Category: "叶菜", Tier: "第一梯队", SafetyStockKg: 35, Unit: "kg"},
			{Name: "菜苔", Category: "叶菜", Tier: "第一梯队", SafetyStockKg: 30, Unit: "kg"},
			{Name: "芥菜", Category: "叶菜", Tier: "第二梯队", SafetyStockKg: 20, Unit: "kg"},
			{Name: "茄子", Category: "茄果", Tier: "", SafetyStockKg: 30, Unit: "kg"},
			{Name: "黄瓜", Category: "茄果", Tier: "", SafetyStockKg: 30, Unit: "kg"},
			{Name: "冬瓜", Category: "瓜果", Tier: "", SafetyStockKg: 50, Unit: "kg"},
		}
		if err := tx.Create(&varieties).Error; err != nil {
			return err
		}

		// 本周计划：需求由 M1 汇总引用（发布快照），包含达标、偏紧与断档风险品种，供周计划与看板演示。
		type planSeed struct {
			plot, variety    int // 下标
			area, expectedKg float64
			dest             string
		}
		seedPlan := func(week string, s planSeed, dayOffset int) (PlantingPlan, error) {
			p := PlantingPlan{
				Week: week, PlotID: plots[s.plot].ID, VarietyID: varieties[s.variety].ID,
				AreaMu: s.area, OwnerUserID: plots[s.plot].OwnerUserID,
				SowDate:           ptrTime(day(now).AddDate(0, 0, -20+dayOffset)),
				TransplantDate:    ptrTime(day(now).AddDate(0, 0, -10+dayOffset)),
				HarvestStart:      ptrTime(day(now).AddDate(0, 0, -1+dayOffset)),
				HarvestEnd:        ptrTime(day(now).AddDate(0, 0, 5+dayOffset)),
				ExpectedHarvestKg: s.expectedKg, Destination: s.dest,
			}
			return p, tx.Create(&p).Error
		}
		var plans []PlantingPlan
		weekRows := []planSeed{
			{0, 0, 1.2, 150, "加工/餐饮"},
			{0, 1, 1.0, 140, "销售/配送"},
			{1, 2, 1.0, 45, "销售/配送"},
			{1, 3, 0.8, 70, "销售/配送"},
			{2, 6, 1.5, 45, "农贸市场"},
			{3, 5, 1.2, 30, "餐饮/员工"},
		}
		for _, r := range weekRows {
			p, err := seedPlan(thisWeek, r, 0)
			if err != nil {
				return err
			}
			plans = append(plans, p)
		}
		nextWeekRows := []planSeed{
			{0, 0, 1.2, 125, "加工/餐饮"},
			{1, 1, 1.0, 55, "销售/配送"},
			{2, 7, 2.0, 100, "批发"},
		}
		for _, r := range nextWeekRows {
			p, err := seedPlan(WeekOf(now.AddDate(0, 0, 7)), r, 7)
			if err != nil {
				return err
			}
			plans = append(plans, p)
		}

		// 任务：含按时完成、逾期完成、未完成逾期、待办四类，便于看板计算。
		tasks := []Task{
			{PlanID: ptrInt64(plans[0].ID), Title: "采收空心菜（A1 地块）", TaskType: "采收",
				AssigneeID: worker.ID, CheckerID: ptrInt64(supervisor.ID), DueDate: day(now).AddDate(0, 0, -2),
				Status: "done", CompletedAt: ptrTime(day(now).AddDate(0, 0, -2).Add(10 * time.Hour)), Note: "第一批批次"},
			{PlanID: ptrInt64(plans[5].ID), Title: "采收茄子（C1 地块）", TaskType: "采收",
				AssigneeID: worker.ID, CheckerID: ptrInt64(supervisor.ID), DueDate: day(now).AddDate(0, 0, -3),
				Status: "done", CompletedAt: ptrTime(day(now).AddDate(0, 0, -1).Add(9 * time.Hour)), Note: "延迟一天完成"},
			{PlanID: ptrInt64(plans[2].ID), Title: "追肥上海青（A2 地块）", TaskType: "田管",
				AssigneeID: worker.ID, CheckerID: ptrInt64(supervisor.ID), DueDate: day(now).AddDate(0, 0, -1),
				Status: "pending", Note: "断档风险品种，优先处理"},
			{PlanID: ptrInt64(plans[4].ID), Title: "黄瓜搭架引蔓（B1 地块）", TaskType: "田管",
				AssigneeID: worker.ID, CheckerID: ptrInt64(supervisor.ID), DueDate: day(now).AddDate(0, 0, 1),
				Status: "pending"},
			{Title: "育苗：菜苔补播", TaskType: "育苗",
				AssigneeID: worker.ID, CheckerID: ptrInt64(supervisor.ID), DueDate: day(now),
				Status: "pending"},
			{Title: "叶菜区周检查", TaskType: "检查",
				AssigneeID: inspector.ID, CheckerID: ptrInt64(supervisor.ID), DueDate: day(now).AddDate(0, 0, -1),
				Status: "pending"},
		}
		if err := tx.Create(&tasks).Error; err != nil {
			return err
		}

		// 为已完成任务补执行记录，支撑“执行记录完成率”；采收记录数量合计即计划行实际采收量。
		recs := []ExecutionRecord{
			{TaskID: tasks[0].ID, BatchCode: "SC-KXC-" + now.Format("0102") + "-01", InputItems: "无",
				WorkDate: day(now).AddDate(0, 0, -2), QuantityKg: 150, RecordedBy: ptrInt64(worker.ID)},
			{TaskID: tasks[1].ID, BatchCode: "SC-QZ-" + now.Format("0102") + "-01", InputItems: "无",
				Abnormal: "果面少量日灼", WorkDate: day(now).AddDate(0, 0, -1), QuantityKg: 30, RecordedBy: ptrInt64(worker.ID)},
		}
		for i := range recs {
			recs[i].Photos = "[]"
		}
		if err := tx.Create(&recs).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE planting_plans SET actual_harvest_kg = ? WHERE id = ?`, 150.0, *tasks[0].PlanID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE planting_plans SET actual_harvest_kg = ? WHERE id = ?`, 30.0, *tasks[1].PlanID).Error; err != nil {
			return err
		}
		_ = boss
		return nil
	})
}

// seedDemands 在需求表为空时补入演示需求（M1），不改动已有周计划。
func seedDemands(db *gorm.DB) error {
	var n int64
	if err := db.Table("demand_entries").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var varieties []Variety
	var users []User
	if err := db.Find(&varieties).Error; err != nil {
		return err
	}
	if err := db.Find(&users).Error; err != nil {
		return err
	}
	varID := map[string]int64{}
	for _, v := range varieties {
		varID[v.Name] = v.ID
	}
	userID := map[string]int64{}
	for _, u := range users {
		userID[u.Username] = u.ID
	}
	if len(varID) == 0 || len(userID) == 0 {
		return nil
	}
	now := time.Now()
	cur := WeekOf(now)
	next := WeekOf(now.AddDate(0, 0, 7))
	rows := []struct {
		week, source, variety string
		qty                   float64
		note                  string
		by                    string
	}{
		{cur, "sales", "空心菜", 130, "市区叶菜周供", "sales"},
		{cur, "sales", "小白菜", 100, "", "sales"},
		{cur, "sales", "上海青", 90, "", "sales"},
		{cur, "processing", "空心菜", 30, "面条/卤制品配菜", "processor"},
		{cur, "processing", "小白菜", 15, "", "processor"},
		{cur, "dining", "菜苔", 40, "快餐+休闲餐", "boss"},
		{cur, "dining", "上海青", 20, "", "boss"},
		{cur, "other", "黄瓜", 20, "农贸市场试销", "supervisor"},
		{next, "sales", "空心菜", 100, "", "sales"},
		{next, "sales", "小白菜", 90, "", "sales"},
		{next, "processing", "空心菜", 20, "", "processor"},
		{next, "dining", "菜苔", 30, "", "boss"},
	}
	for _, r := range rows {
		vid, ok1 := varID[r.variety]
		uid, ok2 := userID[r.by]
		if !ok1 || !ok2 {
			continue
		}
		if err := db.Exec(`INSERT INTO demand_entries (week, source, variety_id, quantity_kg, note, created_by)
			VALUES (?, ?, ?, ?, ?, ?)`, r.week, r.source, vid, r.qty, r.note, uid).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedPlanWeeks 为新库补齐周状态：当前周已发布（快照取 M1 汇总），其余周为草稿（实时引用 M1）。
// 已存在 plan_weeks 记录的周跳过（兼容由 0003 迁移回填的旧库）。
func seedPlanWeeks(db *gorm.DB) error {
	var weeks []struct {
		Week string `gorm:"column:week"`
	}
	if err := db.Raw(`SELECT DISTINCT week FROM planting_plans WHERE deleted_at IS NULL ORDER BY week`).Scan(&weeks).Error; err != nil {
		return err
	}
	cur := WeekOf(time.Now())
	for _, w := range weeks {
		var n int64
		if err := db.Raw(`SELECT count(*) FROM plan_weeks WHERE week = ?`, w.Week).Scan(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if w.Week != cur {
			if err := db.Exec(`INSERT INTO plan_weeks (week, status, updated_at) VALUES (?, 'draft', now())`, w.Week).Error; err != nil {
				return err
			}
			continue
		}
		if err := db.Exec(`INSERT INTO plan_weeks (week, status, demand_snapshot_at, published_at, created_at, updated_at)
			VALUES (?, 'published', now(), now(), now(), now())`, w.Week).Error; err != nil {
			return err
		}
		if err := db.Exec(`INSERT INTO plan_demand_snapshots
			(week, variety_id, demand_kg, sales_kg, processing_kg, dining_kg, other_kg, safety_stock_kg, entry_count, captured_at)
			SELECT ?, v.id,
				COALESCE((SELECT SUM(d.quantity_kg) FROM demand_entries d WHERE d.week = ? AND d.variety_id = v.id AND d.deleted_at IS NULL), 0),
				COALESCE((SELECT SUM(d.quantity_kg) FROM demand_entries d WHERE d.week = ? AND d.variety_id = v.id AND d.deleted_at IS NULL AND d.source = 'sales'), 0),
				COALESCE((SELECT SUM(d.quantity_kg) FROM demand_entries d WHERE d.week = ? AND d.variety_id = v.id AND d.deleted_at IS NULL AND d.source = 'processing'), 0),
				COALESCE((SELECT SUM(d.quantity_kg) FROM demand_entries d WHERE d.week = ? AND d.variety_id = v.id AND d.deleted_at IS NULL AND d.source = 'dining'), 0),
				COALESCE((SELECT SUM(d.quantity_kg) FROM demand_entries d WHERE d.week = ? AND d.variety_id = v.id AND d.deleted_at IS NULL AND d.source = 'other'), 0),
				COALESCE(v.safety_stock_kg, 0),
				COALESCE((SELECT COUNT(*) FROM demand_entries d WHERE d.week = ? AND d.variety_id = v.id AND d.deleted_at IS NULL), 0),
				now()
			FROM varieties v WHERE v.deleted_at IS NULL
			ON CONFLICT (week, variety_id) DO NOTHING`,
			w.Week, w.Week, w.Week, w.Week, w.Week, w.Week, w.Week).Error; err != nil {
			return err
		}
	}
	return nil
}
