package platform

import (
	"time"

	"gorm.io/gorm"
)

// seedP1 写入 M6/M8/M11 演示数据（P1 模块验收与 M5 指标演示）。
// 幂等：以批次号存在性判断，重复执行不重复写入。
func seedP1(db *gorm.DB) error {
	var n int64
	if err := db.Model(&struct{}{}).Table("inventory_batches").Where("batch_code = 'B-HARVEST-001'").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	today := time.Now()
	return db.Transaction(func(tx *gorm.DB) error {
		// M6：采收入库批次（100kg，损耗 8kg，出库 20kg → 结存 72kg）与农资批次（采购 50kg）。
		if err := tx.Exec(`INSERT INTO inventory_batches (batch_code, kind, variety_id, name, source, unit, note)
			VALUES ('B-HARVEST-001','produce',1,'小白菜采收批次','harvest','kg','演示：采收入库与损耗')`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO inventory_batches (batch_code, kind, name, source, unit, note)
			VALUES ('B-INPUT-001','input','生物农药','purchase','kg','演示：农资采购入库')`).Error; err != nil {
			return err
		}
		var harvestID, inputID int64
		if err := tx.Raw(`SELECT id FROM inventory_batches WHERE batch_code='B-HARVEST-001'`).Scan(&harvestID).Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT id FROM inventory_batches WHERE batch_code='B-INPUT-001'`).Scan(&inputID).Error; err != nil {
			return err
		}
		type mv struct {
			batch int64
			typ   string
			kg    float64
			ref   string
			note  string
		}
		movements := []mv{
			{harvestID, "in", 100, "harvest", "采收入库"},
			{harvestID, "loss", 8, "manual", "运输损耗"},
			{harvestID, "out", 20, "sale", "销售出库"},
			{inputID, "in", 50, "purchase", "采购入库"},
		}
		for _, m := range movements {
			if err := tx.Exec(`INSERT INTO inventory_movements (batch_id, movement_type, quantity, happened_at, ref_type, note)
				VALUES (?,?,?,?,?,?)`, m.batch, m.typ, m.kg, today, m.ref, m.note).Error; err != nil {
				return err
			}
		}

		// M8：两个加工批次，一个质检通过、一个不通过（质量合格率 50%）。
		if err := tx.Exec(`INSERT INTO processing_batches
			(batch_code, title, variety_id, source_batch_id, input_kg, output_kg, yield_rate, check_result, check_note, checked_at, shelf_life_days, cost, produced_on)
			VALUES ('P-001','小白菜净菜加工',1,?,80,60,0.75,'passed','质检合格',now(),3,120,?)`, harvestID, today).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO processing_batches
			(batch_code, title, variety_id, source_batch_id, input_kg, output_kg, yield_rate, check_result, check_note, checked_at, shelf_life_days, cost, produced_on)
			VALUES ('P-002','小白菜腌菜试制',1,?,12,8,0.6667,'failed','微生物指标超标',now(),7,45,?)`, harvestID, today).Error; err != nil {
			return err
		}

		// M11：三个试种批次，两成功一失败一待评估（成功率 66.7%，pending 不计入分母）。
		trials := []struct {
			code, title, result, conclusion string
			yieldKg, cost                   float64
			pest, market, replant           int
		}{
			{"T-001", "韭菜试种", "success", "产量与市场接受度良好，建议纳入推广评估", 320, 180, 1, 4, 4},
			{"T-002", "葱香菜试种", "success", "复种价值高，建议小规模扩种", 210, 150, 2, 3, 5},
			{"T-003", "大田作物试种", "failed", "病虫害风险高，暂不推广", 90, 200, 5, 2, 1},
			{"T-004", "柠檬盆栽试种", "pending", "", 0, 60, 0, 0, 0},
		}
		for _, t := range trials {
			var decided any
			if t.result != "pending" {
				decided = nowOrToday(today)
			}
			if err := tx.Exec(`INSERT INTO trial_batches
				(trial_code, title, variety_id, plot_id, yield_kg, cost, pest_score, market_score, replant_value, result, conclusion, decided_at, sow_date, harvest_date)
				VALUES (?,?,1,1,?,?,?,?,?,?,?,?,?,?)`,
				t.code, t.title, t.yieldKg, t.cost, t.pest, t.market, t.replant, t.result, t.conclusion, decided,
				today.AddDate(0, -2, 0), today.AddDate(0, -1, 0)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func nowOrToday(t time.Time) time.Time { return t }
