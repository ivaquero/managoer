package report

import (
	"time"

	"gorm.io/gorm"

	"mancha/internal/platform"
)

// Seed 在报表快照为空时生成当前周报与当前月报快照，便于桌面端直接演示。
// 已有快照则跳过，不覆盖用户生成的版本。
func Seed(db *gorm.DB) error {
	var n int64
	if err := db.Table("report_snapshots").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	svc := &Service{DB: db}
	var uid int64
	_ = db.Raw(`SELECT id FROM users WHERE username = 'boss'`).Scan(&uid).Error
	var by *int64
	if uid > 0 {
		by = &uid
	}
	week, err := svc.Weekly(platform.WeekOf(time.Now()))
	if err != nil {
		return err
	}
	if _, err := svc.saveSnapshot(week, by); err != nil {
		return err
	}
	month, err := svc.Monthly(time.Now().Format("2006-01"))
	if err != nil {
		return err
	}
	_, err = svc.saveSnapshot(month, by)
	return err
}
