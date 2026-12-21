package platform

import (
	"time"

	"gorm.io/gorm"
)

// seedInspection 在检查单为空时补入 M4 演示数据：
// 一张日检发现问题待整改（含一张待整改单），一张周检异常项已整改销项（检查单自动闭环，用于演示按期销项率）。
func seedInspection(db *gorm.DB) error {
	var n int64
	if err := db.Model(&Inspection{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	userID := func(username string) int64 {
		var id int64
		_ = db.Raw(`SELECT id FROM users WHERE username = ? AND deleted_at IS NULL`, username).Scan(&id).Error
		return id
	}
	workerID := userID("worker")
	inspectorID := userID("inspector")
	if workerID == 0 || inspectorID == 0 {
		return nil
	}
	var plotID int64
	_ = db.Raw(`SELECT id FROM plots WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&plotID).Error

	now := time.Now()
	today := day(now)
	return db.Transaction(func(tx *gorm.DB) error {
		// 1) 日检：发现蚜虫虫害 → 检查单待销项 + 整改单待整改
		ins1 := Inspection{
			CheckDate: today.AddDate(0, 0, -1), CheckType: "daily", Title: "A1 叶菜区日常检查",
			PlotID: &plotID, TargetUserID: &workerID, InspectorID: inspectorID,
			Status: "open", Note: "田间卫生整体良好，发现蚜虫虫害需限期防治", Photos: "[]",
		}
		if err := tx.Create(&ins1).Error; err != nil {
			return err
		}
		items1 := []InspectionItem{
			{InspectionID: ins1.ID, Seq: 1, Name: "田间卫生与杂草", Result: "pass"},
			{InspectionID: ins1.ID, Seq: 2, Name: "灌溉与排水", Result: "pass"},
			{InspectionID: ins1.ID, Seq: 3, Name: "病虫害情况", Result: "fail", Remark: "空心菜叶片发现蚜虫，部分叶面发黄"},
			{InspectionID: ins1.ID, Seq: 4, Name: "农事操作规范", Result: "pass"},
			{InspectionID: ins1.ID, Seq: 5, Name: "安全防护与工具", Result: "pass"},
		}
		if err := tx.Create(&items1).Error; err != nil {
			return err
		}
		rect1 := Rectification{
			InspectionID: ins1.ID, ItemID: ptrInt64(items1[2].ID),
			Title:       "A1 空心菜蚜虫防治",
			Issue:       "检查发现空心菜叶片有蚜虫，部分叶面发黄，存在扩散风险",
			Requirement: "3 日内完成生物药剂防治并复查虫口密度",
			Photos:      "[]", RectifyPhotos: "[]", AssigneeID: workerID, ReviewerID: inspectorID,
			DueDate: today.AddDate(0, 0, 2), Status: "pending", CreatedBy: ptrInt64(inspectorID),
		}
		if err := tx.Create(&rect1).Error; err != nil {
			return err
		}

		// 2) 周检：记录缺失 → 整改已提交并复查销项（按期），检查单自动闭环
		ins2 := Inspection{
			CheckDate: today.AddDate(0, 0, -2), CheckType: "weekly", Title: "叶菜区周检（计划与记录）",
			PlotID: &plotID, TargetUserID: &workerID, InspectorID: inspectorID,
			Status: "closed", Note: "周计划执行正常，追肥投入品记录已补齐", Photos: "[]",
		}
		if err := tx.Create(&ins2).Error; err != nil {
			return err
		}
		items2 := []InspectionItem{
			{InspectionID: ins2.ID, Seq: 1, Name: "计划执行进度", Result: "pass"},
			{InspectionID: ins2.ID, Seq: 2, Name: "分区责任落实", Result: "pass"},
			{InspectionID: ins2.ID, Seq: 3, Name: "投入品与批次记录", Result: "fail", Remark: "追肥记录未填写投入品用量"},
			{InspectionID: ins2.ID, Seq: 4, Name: "执行记录完整性", Result: "pass"},
			{InspectionID: ins2.ID, Seq: 5, Name: "整改落实复核", Result: "pass"},
		}
		if err := tx.Create(&items2).Error; err != nil {
			return err
		}
		rectifiedAt := today.AddDate(0, 0, -2).Add(16 * time.Hour)
		reviewedAt := today.AddDate(0, 0, -1).Add(9 * time.Hour)
		rect2 := Rectification{
			InspectionID: ins2.ID, ItemID: ptrInt64(items2[2].ID),
			Title:         "补齐上海青追肥投入品记录",
			Issue:         "周检发现追肥记录未填写投入品用量",
			Requirement:   "补录复合肥用量并规范后续填报",
			Photos:        "[]",
			AssigneeID:    workerID,
			ReviewerID:    inspectorID,
			DueDate:       today.AddDate(0, 0, -1),
			Status:        "closed",
			RectifyNote:   "已补录复合肥 2kg 并拍照留存",
			RectifyPhotos: "[]",
			RectifiedBy:   ptrInt64(workerID),
			RectifiedAt:   &rectifiedAt,
			ReviewedBy:    ptrInt64(inspectorID),
			ReviewedAt:    &reviewedAt,
			ReviewNote:    "记录完整，同意销项",
			CreatedBy:     ptrInt64(inspectorID),
		}
		if err := tx.Create(&rect2).Error; err != nil {
			return err
		}
		_ = now
		return nil
	})
}
