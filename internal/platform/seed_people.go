package platform

import (
	"time"

	"gorm.io/gorm"
)

// seedPeople 写入 M10 演示数据：3 条岗位职责与 A/B 角、2 条交接清单（1 待确认）、
// 2 条警告留痕（1 已确认）、2 个改进期（1 进行中 / 1 已验证通过）。
// 幂等：以 staff_duties 是否存在判断，重复执行不重复写入。
func seedPeople(db *gorm.DB) error {
	var n int64
	if err := db.Table("staff_duties").Where("deleted_at IS NULL").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	now := time.Now()
	return db.Transaction(func(tx *gorm.DB) error {
		// 岗位职责与 A/B 角：各演示账号主责岗位，B 角由另一启用账号备份。
		duties := []struct {
			user, post, duty, backup, note string
		}{
			{"worker", "叶菜区责任人", "A 区叶菜日常巡查、采收与批次记录；异常上报主管", "inspector", "以周计划地块分工为准"},
			{"inspector", "质量检查员", "采收前质量抽检、整改跟进与销项确认", "supervisor", ""},
			{"processor", "加工与餐饮", "加工间卫生、加工批次与成本记录", "supervisor", "休班时由主管代管"},
		}
		for _, d := range duties {
			if err := tx.Exec(`INSERT INTO staff_duties (user_id, post, duty, backup_user_id, effective_on, note, created_by)
				VALUES ((SELECT id FROM users WHERE username=?),(?),?,(SELECT id FROM users WHERE username=?),?,?,
					(SELECT id FROM users WHERE username='boss'))`,
				d.user, d.post, d.duty, d.backup, day(now).AddDate(0, 0, -14), d.note).Error; err != nil {
				return err
			}
		}

		// 交接清单：1 条已确认（历史），1 条待确认（今日）。
		if err := tx.Exec(`INSERT INTO staff_handovers (title, from_user_id, to_user_id, handover_on, items, status, confirmed_at, note, created_by)
			VALUES ('周末值班交接',(SELECT id FROM users WHERE username='worker'),(SELECT id FROM users WHERE username='inspector'),
				?, '未采收批次：上海青 A2 区待采收' || E'\n' || '农资：叶面肥 2 袋', 'confirmed', ?, '田间巡查与物资核对完毕',
				(SELECT id FROM users WHERE username='boss'))`,
			day(now).AddDate(0, 0, -1), day(now).AddDate(0, 0, -1).Add(17*time.Hour)).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO staff_handovers (title, from_user_id, to_user_id, handover_on, items, status, note, created_by)
			VALUES ('检查整改交接',(SELECT id FROM users WHERE username='inspector'),(SELECT id FROM users WHERE username='worker'),
				?, '整改待复核 2 条' || E'\n' || '检查照片 3 张', 'pending', '待接收方逐项确认',
				(SELECT id FROM users WHERE username='boss'))`,
			day(now)).Error; err != nil {
			return err
		}

		// 警告留痕：1 条已确认（书面），1 条刚出具（口头）。
		if err := tx.Exec(`INSERT INTO discipline_warnings (warning_no, user_id, level, reason, occurred_on, evidence, status, acknowledged_at, note, issued_by)
			VALUES ('W-DEMO-001',(SELECT id FROM users WHERE username='worker'),'written',
				'未按批次记录采收重量，导致批次追溯不完整', ?,
				CAST(? AS jsonb), 'acknowledged', ?, '已当面告知，纳入改进期跟踪',
				(SELECT id FROM users WHERE username='supervisor'))`,
			day(now).AddDate(0, 0, -6),
			`["现场复核记录（称重单据缺失）","当日采收批次登记缺 1 条"]`,
			day(now).AddDate(0, 0, -6).Add(18*time.Hour)).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO discipline_warnings (warning_no, user_id, level, reason, occurred_on, evidence, status, note, issued_by)
			VALUES ('W-DEMO-002',(SELECT id FROM users WHERE username='processor'),'verbal',
				'加工领用未当班登记，库存流水滞后', ?,
				CAST(? AS jsonb), 'issued', '口头提醒并留痕，待当事人确认知悉',
				(SELECT id FROM users WHERE username='supervisor'))`,
			day(now).AddDate(0, 0, -1),
			`["领用台账核对记录：2 批次滞后一日"]`).Error; err != nil {
			return err
		}
		var w1, w2 int64
		if err := tx.Raw(`SELECT id FROM discipline_warnings WHERE warning_no='W-DEMO-001'`).Scan(&w1).Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT id FROM discipline_warnings WHERE warning_no='W-DEMO-002'`).Scan(&w2).Error; err != nil {
			return err
		}

		// 改进期：W-DEMO-001 已验证通过；W-DEMO-002 进行中。
		if err := tx.Exec(`INSERT INTO improvement_plans (warning_id, user_id, goal, start_on, end_on, result, reviewed_at, review_note, evidence, note, created_by)
			VALUES (?, (SELECT id FROM users WHERE username='worker'),
				'一周内每批次完整登记采收重量与批次号', ?, ?, 'passed', ?, '复查一周采收记录完整，批次称重齐全',
				CAST(? AS jsonb), '改进期 7 天', (SELECT id FROM users WHERE username='supervisor'))`,
			w1, day(now).AddDate(0, 0, -5), day(now).AddDate(0, 0, -1),
			day(now).AddDate(0, 0, -1).Add(16*time.Hour),
			`["复查 5 批次记录均完整"]`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO improvement_plans (warning_id, user_id, goal, start_on, end_on, result, note, created_by)
			VALUES (?, (SELECT id FROM users WHERE username='processor'),
				'连续两周当班登记加工领用并补齐台账', ?, ?, 'ongoing', '口头警告后启动，尚未复查',
				(SELECT id FROM users WHERE username='supervisor'))`,
			w2, day(now), day(now).AddDate(0, 0, 14)).Error; err != nil {
			return err
		}
		return nil
	})
}
