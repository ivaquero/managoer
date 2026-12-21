package platform

import (
	"time"

	"gorm.io/gorm"
)

// seedSales 写入 M7 演示数据（客户与三种订单状态）。
// 幂等：以客户编码 C-001 存在性判断，重复执行不重复写入。
func seedSales(db *gorm.DB) error {
	var n int64
	if err := db.Model(&struct{}{}).Table("sales_customers").Where("customer_code = 'C-001'").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	today := time.Now()
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO sales_customers (customer_code, name, contact, phone, channel, note, created_by)
			VALUES ('C-001','市区白领客户','陈女士','13800000001','retail','演示：零售客户',(SELECT id FROM users WHERE username='sales'))`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO sales_customers (customer_code, name, contact, phone, channel, note, created_by)
			VALUES ('C-002','中心餐厅','王经理','13800000002','restaurant','演示：餐饮客户',(SELECT id FROM users WHERE username='sales'))`).Error; err != nil {
			return err
		}
		var harvestID int64
		if err := tx.Raw(`SELECT id FROM inventory_batches WHERE batch_code='B-HARVEST-001' AND deleted_at IS NULL`).Scan(&harvestID).Error; err != nil {
			return err
		}
		if harvestID == 0 {
			return nil
		}
		// 已确认订单回写一条 M1 销售需求，草稿与取消单不产生需求。
		if err := tx.Exec(`INSERT INTO demand_entries (week, source, variety_id, quantity_kg, note, created_by)
			VALUES (?, 'sales', 1, 15, 'M7 订单 SO-DEMO-001 回写需求', (SELECT id FROM users WHERE username='sales'))`, WeekOf(today)).Error; err != nil {
			return err
		}
		var demandID int64
		if err := tx.Raw(`SELECT id FROM demand_entries WHERE note='M7 订单 SO-DEMO-001 回写需求' ORDER BY id DESC LIMIT 1`).Scan(&demandID).Error; err != nil {
			return err
		}
		orders := []struct {
			no, status string
			qty, price float64
			customer   int64
		}{
			{"SO-DEMO-001", "confirmed", 15, 8, 1},
			{"SO-DEMO-002", "draft", 8, 6, 2},
			{"SO-DEMO-003", "cancelled", 5, 7, 1},
		}
		for _, o := range orders {
			var did any
			if o.status == "confirmed" {
				did = demandID
			}
			if err := tx.Exec(`INSERT INTO sales_orders
				(order_no, customer_id, variety_id, inventory_batch_id, quantity_kg, unit_price, amount, order_date, status, demand_id, note, created_by)
				VALUES (?, ?, 1, ?, ?, ?, ?, ?, ?, ?, '演示：M7 销售订单', (SELECT id FROM users WHERE username='sales'))`,
				o.no, o.customer, harvestID, o.qty, o.price, o.qty*o.price, today, o.status, did).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
