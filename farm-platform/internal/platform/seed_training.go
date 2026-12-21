package platform

import (
	"time"

	"gorm.io/gorm"
)

// seedTraining 写入 M9 演示数据：2 份 SOP（1 已发布）、2 场培训、3 条签到考试。
// 幂等：以文档编码 SOP-001 存在性判断，重复执行不重复写入。
func seedTraining(db *gorm.DB) error {
	var n int64
	if err := db.Table("sop_documents").Where("doc_code = 'SOP-001'").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	today := time.Now()
	return db.Transaction(func(tx *gorm.DB) error {
		// 两份 SOP：一份已发布（叶菜采收规范），一份草稿（加工卫生）。
		if err := tx.Exec(`INSERT INTO sop_documents (doc_code, title, category, doc_version, content, status, effective_on, created_by)
			VALUES ('SOP-001','叶菜采收与分级规范','采收作业','v2','采收前检查农药安全间隔期；按批次采收并分级称重；异常单独存放并上报。','published',?,
			(SELECT id FROM users WHERE username='supervisor'))`, today).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO sop_documents (doc_code, title, category, doc_version, content, status, created_by)
			VALUES ('SOP-002','加工间卫生操作卡','加工卫生','v1','班前洗手消毒；工服每日更换；设备每批次清洁并记录。','draft',
			(SELECT id FROM users WHERE username='processor'))`).Error; err != nil {
			return err
		}
		var sop1, sop2 int64
		if err := tx.Raw(`SELECT id FROM sop_documents WHERE doc_code='SOP-001'`).Scan(&sop1).Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT id FROM sop_documents WHERE doc_code='SOP-002'`).Scan(&sop2).Error; err != nil {
			return err
		}
		// 两场培训：一场关联已发布 SOP（主管主讲），一场关联加工 SOP（加工师傅主讲）。
		if err := tx.Exec(`INSERT INTO training_sessions (title, sop_id, trainer_id, trained_on, duration_min, location, pass_score, note, created_by)
			VALUES ('叶菜采收规范培训',?, (SELECT id FROM users WHERE username='supervisor'), ?, 45, 'A区田间', 60, '演示：现场培训', (SELECT id FROM users WHERE username='supervisor'))`, sop1, today).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO training_sessions (title, sop_id, trainer_id, trained_on, duration_min, location, pass_score, note, created_by)
			VALUES ('加工卫生操作培训',?, (SELECT id FROM users WHERE username='processor'), ?, 30, '加工间', 60, '演示：班前培训', (SELECT id FROM users WHERE username='processor'))`, sop2, today.AddDate(0, 0, -1)).Error; err != nil {
			return err
		}
		var session1, session2 int64
		if err := tx.Raw(`SELECT id FROM training_sessions WHERE title='叶菜采收规范培训'`).Scan(&session1).Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT id FROM training_sessions WHERE title='加工卫生操作培训'`).Scan(&session2).Error; err != nil {
			return err
		}
		type att struct {
			session, user int64
			status        string
			score         any
			note          string
		}
		atts := []att{
			{session1, 1, "present", 85.0, "考核合格"},
			{session1, 2, "present", 92.0, "考核优秀"},
			{session2, 1, "present", 55.0, "需补训"},
			{session2, 2, "absent", nil, "请假"},
		}
		for _, a := range atts {
			if err := tx.Exec(`INSERT INTO training_attendances (session_id, user_id, status, score, note, created_by)
				VALUES (?,?,?,?,?,?)`, a.session, a.user, a.status, a.score, a.note, 1).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
