package inspection

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
	"farm-platform/pkg/validate"
)

// RectFilter 是整改单列表的筛选条件（Week/From/To 按整改期限筛选）。
type RectFilter struct {
	InspectionID int64
	AssigneeID   int64
	Status       string
	Week         string
	From         string
	To           string
	Overdue      bool
}

type rectRow struct {
	ID              int64      `gorm:"column:id"`
	InspectionID    int64      `gorm:"column:inspection_id"`
	InspectionTitle string     `gorm:"column:inspection_title"`
	CheckType       string     `gorm:"column:check_type"`
	CheckDate       string     `gorm:"column:check_date"`
	ItemID          *int64     `gorm:"column:item_id"`
	ItemName        string     `gorm:"column:item_name"`
	Title           string     `gorm:"column:title"`
	Issue           string     `gorm:"column:issue"`
	Requirement     string     `gorm:"column:requirement"`
	Photos          string     `gorm:"column:photos"`
	AssigneeID      int64      `gorm:"column:assignee_id"`
	AssigneeName    string     `gorm:"column:assignee_name"`
	ReviewerID      int64      `gorm:"column:reviewer_id"`
	ReviewerName    string     `gorm:"column:reviewer_name"`
	DueDate         string     `gorm:"column:due_date"`
	Status          string     `gorm:"column:status"`
	Overdue         bool       `gorm:"column:overdue"`
	Escalated       bool       `gorm:"column:escalated"`
	EscalatedBy     *int64     `gorm:"column:escalated_by"`
	EscalatedByName string     `gorm:"column:escalated_by_name"`
	EscalatedAt     *time.Time `gorm:"column:escalated_at"`
	EscalateNote    string     `gorm:"column:escalate_note"`
	RectifyNote     string     `gorm:"column:rectify_note"`
	RectifyPhotos   string     `gorm:"column:rectify_photos"`
	RectifiedBy     *int64     `gorm:"column:rectified_by"`
	RectifiedByName string     `gorm:"column:rectified_by_name"`
	RectifiedAt     *time.Time `gorm:"column:rectified_at"`
	ReviewedBy      *int64     `gorm:"column:reviewed_by"`
	ReviewedByName  string     `gorm:"column:reviewed_by_name"`
	ReviewedAt      *time.Time `gorm:"column:reviewed_at"`
	ReviewNote      string     `gorm:"column:review_note"`
	CreatedBy       *int64     `gorm:"column:created_by"`
	CreatedByName   string     `gorm:"column:created_by_name"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int        `gorm:"column:version"`
}

const rectSelect = `SELECT r.id, r.inspection_id, i.title AS inspection_title, i.check_type,
	to_char(i.check_date, 'YYYY-MM-DD') AS check_date,
	r.item_id, COALESCE(ii.name, '') AS item_name,
	r.title, r.issue, r.requirement, COALESCE(r.photos::text, '[]') AS photos,
	r.assignee_id, COALESCE(au.display_name, '') AS assignee_name,
	r.reviewer_id, COALESCE(rvu.display_name, '') AS reviewer_name,
	to_char(r.due_date, 'YYYY-MM-DD') AS due_date, r.status,
	(r.status <> 'closed' AND r.due_date < CURRENT_DATE) AS overdue,
	r.escalated, r.escalated_by, COALESCE(eu.display_name, '') AS escalated_by_name, r.escalated_at, r.escalate_note,
	r.rectify_note, COALESCE(r.rectify_photos::text, '[]') AS rectify_photos,
	r.rectified_by, COALESCE(rfu.display_name, '') AS rectified_by_name, r.rectified_at,
	r.reviewed_by, COALESCE(rvu2.display_name, '') AS reviewed_by_name, r.reviewed_at, r.review_note,
	r.created_by, COALESCE(cu.display_name, '') AS created_by_name,
	r.created_at, r.updated_at, r.version
	FROM rectifications r
	JOIN inspections i ON i.id = r.inspection_id AND i.deleted_at IS NULL
	LEFT JOIN inspection_items ii ON ii.id = r.item_id AND ii.deleted_at IS NULL
	LEFT JOIN users au ON au.id = r.assignee_id
	LEFT JOIN users rvu ON rvu.id = r.reviewer_id
	LEFT JOIN users eu ON eu.id = r.escalated_by
	LEFT JOIN users rfu ON rfu.id = r.rectified_by
	LEFT JOIN users rvu2 ON rvu2.id = r.reviewed_by
	LEFT JOIN users cu ON cu.id = r.created_by
	WHERE r.deleted_at IS NULL`

func toRectDTO(r rectRow) dto.RectificationDTO {
	return dto.RectificationDTO{
		ID: r.ID, InspectionID: r.InspectionID, InspectionTitle: r.InspectionTitle,
		CheckType: r.CheckType, CheckDate: r.CheckDate,
		ItemID: r.ItemID, ItemName: r.ItemName,
		Title: r.Title, Issue: r.Issue, Requirement: r.Requirement, Photos: decodePhotos(r.Photos),
		AssigneeID: r.AssigneeID, AssigneeName: r.AssigneeName,
		ReviewerID: r.ReviewerID, ReviewerName: r.ReviewerName,
		DueDate: r.DueDate, Status: r.Status, Overdue: r.Overdue,
		Escalated: r.Escalated, EscalatedBy: r.EscalatedBy, EscalatedByName: r.EscalatedByName,
		EscalatedAt: r.EscalatedAt, EscalateNote: r.EscalateNote,
		RectifyNote: r.RectifyNote, RectifyPhotos: decodePhotos(r.RectifyPhotos),
		RectifiedBy: r.RectifiedBy, RectifiedByName: r.RectifiedByName, RectifiedAt: r.RectifiedAt,
		ReviewedBy: r.ReviewedBy, ReviewedByName: r.ReviewedByName, ReviewedAt: r.ReviewedAt,
		ReviewNote: r.ReviewNote,
		CreatedBy:  r.CreatedBy, CreatedByName: r.CreatedByName,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version,
	}
}

// ListRectifications 返回整改单列表；分区责任人仅能看到指派给自己的整改单。
func (s *Service) ListRectifications(f RectFilter, actor platform.Claims) ([]dto.RectificationDTO, error) {
	q := rectSelect
	args := make([]any, 0, 10)
	if actor.Role == platform.RoleWorker {
		q += ` AND r.assignee_id = ?`
		args = append(args, actor.UserID)
	}
	if f.InspectionID > 0 {
		q += ` AND r.inspection_id = ?`
		args = append(args, f.InspectionID)
	}
	if f.AssigneeID > 0 {
		q += ` AND r.assignee_id = ?`
		args = append(args, f.AssigneeID)
	}
	if f.Status != "" {
		if err := validate.OneOf("整改单状态", f.Status, RectStatuses...); err != nil {
			return nil, err
		}
		q += ` AND r.status = ?`
		args = append(args, f.Status)
	}
	if f.Week != "" {
		start, end, err := platform.WeekRange(f.Week)
		if err != nil {
			return nil, errs.BadRequest(err.Error())
		}
		q += ` AND r.due_date >= ? AND r.due_date < ?`
		args = append(args, start, end)
	}
	if f.From != "" {
		if err := validate.Date("开始日期", f.From); err != nil {
			return nil, err
		}
		q += ` AND r.due_date >= ?::date`
		args = append(args, f.From)
	}
	if f.To != "" {
		if err := validate.Date("结束日期", f.To); err != nil {
			return nil, err
		}
		q += ` AND r.due_date <= ?::date`
		args = append(args, f.To)
	}
	if f.Overdue {
		q += ` AND r.status <> 'closed' AND r.due_date < CURRENT_DATE`
	}
	q += ` ORDER BY CASE r.status WHEN 'submitted' THEN 0 WHEN 'pending' THEN 1 ELSE 2 END, r.due_date ASC, r.id DESC`
	rows := make([]rectRow, 0)
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.RectificationDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRectDTO(r))
	}
	return out, nil
}

func (s *Service) getRect(id int64, actor *platform.Claims) (dto.RectificationDTO, error) {
	q := rectSelect + ` AND r.id = ?`
	args := []any{id}
	if actor != nil && actor.Role == platform.RoleWorker {
		q += ` AND r.assignee_id = ?`
		args = append(args, actor.UserID)
	}
	var r rectRow
	if err := s.DB.Raw(q, args...).Scan(&r).Error; err != nil {
		return dto.RectificationDTO{}, err
	}
	if r.ID == 0 {
		return dto.RectificationDTO{}, errs.NotFound("整改单不存在")
	}
	return toRectDTO(r), nil
}

// GetRectification 读取单张整改单（带数据范围校验）。
func (s *Service) GetRectification(id int64, actor platform.Claims) (dto.RectificationDTO, error) {
	return s.getRect(id, &actor)
}

// syncInspectionStatus 按「是否存在未闭环异常」重算检查单状态：
// 异常项未关联已销项整改单，或存在未销项整改单 → open；否则 closed。仅在状态变化时写库。
func syncInspectionStatus(tx *gorm.DB, inspectionID int64) error {
	var cur string
	if err := tx.Raw(`SELECT status FROM inspections WHERE id = ? AND deleted_at IS NULL`, inspectionID).Scan(&cur).Error; err != nil {
		return err
	}
	if cur == "" {
		return nil
	}
	var open bool
	if err := tx.Raw(`SELECT (
		EXISTS (SELECT 1 FROM inspection_items ii WHERE ii.inspection_id = ? AND ii.deleted_at IS NULL AND ii.result = 'fail'
			AND NOT EXISTS (SELECT 1 FROM rectifications r WHERE r.item_id = ii.id AND r.status = 'closed' AND r.deleted_at IS NULL))
		OR EXISTS (SELECT 1 FROM rectifications r WHERE r.inspection_id = ? AND r.deleted_at IS NULL AND r.status <> 'closed')
	)`, inspectionID, inspectionID).Scan(&open).Error; err != nil {
		return err
	}
	next := "closed"
	if open {
		next = "open"
	}
	if next == cur {
		return nil
	}
	return tx.Exec(`UPDATE inspections SET status = ?, updated_at = now(), version = version + 1
		WHERE id = ? AND deleted_at IS NULL`, next, inspectionID).Error
}

func (s *Service) resolveUser(id int64, perm, roleLabel string) (platform.User, error) {
	var u platform.User
	if err := s.DB.Where("id = ? AND active = TRUE", id).First(&u).Error; err != nil {
		return platform.User{}, errs.BadRequest(roleLabel + "不存在或已停用")
	}
	if !platform.HasPerm(u.Role, perm) {
		return platform.User{}, errs.BadRequest(fmt.Sprintf("%s %s（%s）无对应权限", roleLabel, u.DisplayName, platform.RoleLabel(u.Role)))
	}
	return u, nil
}

// CreateRectification 针对异常检查项（或整张检查单）下发整改单：
// 整改责任人须具备 rect:rectify、复查人须具备 rect:review 且不得与责任人相同；整改期限不早于今天；
// 同一检查项仅允许存在一张未删除整改单。
func (s *Service) CreateRectification(req dto.CreateRectificationRequest, actor platform.Claims) (dto.RectificationDTO, error) {
	var ins platform.Inspection
	if err := s.DB.First(&ins, req.InspectionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.RectificationDTO{}, errs.NotFound("检查单不存在")
		}
		return dto.RectificationDTO{}, err
	}
	title, err := validateText("整改事项", req.Title, 120)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	if title == "" {
		return dto.RectificationDTO{}, errs.BadRequest("请填写整改事项")
	}
	issue, err := validateText("问题描述", req.Issue, 500)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	requirement, err := validateText("整改要求", req.Requirement, 300)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	due, err := resolveDueDate(req.DueDate)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	// 未显式指定照片时，继承检查单的现场问题照片，作为整改证据起点。
	rectPhotos := req.Photos
	if len(rectPhotos) == 0 {
		rectPhotos = decodePhotos(ins.Photos)
	}
	photos, err := validatePhotos(s.DB, rectPhotos)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	assignee, err := s.resolveUser(req.AssigneeID, platform.PermRectRectify, "整改责任人")
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	reviewerID := ins.InspectorID
	if req.ReviewerID != nil && *req.ReviewerID > 0 {
		reviewerID = *req.ReviewerID
	}
	reviewer, err := s.resolveUser(reviewerID, platform.PermRectReview, "复查人")
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	if reviewer.ID == assignee.ID {
		return dto.RectificationDTO{}, errs.BadRequest("复查人不能与整改责任人为同一人")
	}

	var itemID *int64
	var itemName string
	if req.ItemID != nil && *req.ItemID > 0 {
		var it struct {
			ID           int64  `gorm:"column:id"`
			InspectionID int64  `gorm:"column:inspection_id"`
			Name         string `gorm:"column:name"`
			Result       string `gorm:"column:result"`
		}
		if err := s.DB.Raw(`SELECT id, inspection_id, name, result FROM inspection_items WHERE id = ? AND deleted_at IS NULL`, *req.ItemID).Scan(&it).Error; err != nil {
			return dto.RectificationDTO{}, err
		}
		if it.ID == 0 {
			return dto.RectificationDTO{}, errs.BadRequest("关联检查项不存在")
		}
		if it.InspectionID != ins.ID {
			return dto.RectificationDTO{}, errs.BadRequest("关联检查项不属于该检查单")
		}
		if it.Result != "fail" {
			return dto.RectificationDTO{}, errs.BadRequest("仅异常检查项可下发整改单")
		}
		var exists bool
		if err := s.DB.Raw(`SELECT EXISTS(SELECT 1 FROM rectifications WHERE item_id = ? AND deleted_at IS NULL)`, it.ID).Scan(&exists).Error; err != nil {
			return dto.RectificationDTO{}, err
		}
		if exists {
			return dto.RectificationDTO{}, errs.Conflict("该检查项已下发整改单")
		}
		id := it.ID
		itemID = &id
		itemName = it.Name
	}

	uid := actor.UserID
	var newID int64
	var events []sse.Event
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var cur platform.Inspection
		if err := tx.Raw(`SELECT id, title, check_type, inspector_id FROM inspections
			WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, ins.ID).Scan(&cur).Error; err != nil {
			return err
		}
		if cur.ID == 0 {
			return errs.NotFound("检查单不存在")
		}
		rec := platform.Rectification{
			InspectionID: ins.ID, ItemID: itemID, Title: title, Issue: issue, Requirement: requirement,
			Photos: encodePhotos(photos), RectifyPhotos: "[]", AssigneeID: assignee.ID, ReviewerID: reviewer.ID,
			DueDate: due, Status: "pending", CreatedBy: &uid,
		}
		if err := tx.Create(&rec).Error; err != nil {
			if isUniqueViolation(err) {
				return errs.Conflict("该检查项已下发整改单")
			}
			return err
		}
		newID = rec.ID
		if err := syncInspectionStatus(tx, ins.ID); err != nil {
			return err
		}
		platform.Audit(tx, &uid, "rectification.create", "rectification", fmt.Sprint(rec.ID), map[string]any{
			"inspection_id": ins.ID, "item_id": itemID, "title": title,
			"assignee_id": assignee.ID, "reviewer_id": reviewer.ID, "due_date": due.Format("2006-01-02"),
		})
		source := checkTypeLabel(cur.CheckType) + " · " + cur.Title
		if itemName != "" {
			source = "检查项「" + itemName + "」· " + cur.Title
		}
		events = append(events, sse.Event{
			Topic: "rectification", Type: "rectification.created",
			Title: "整改单下发：" + title,
			Body:  fmt.Sprintf("责任人 %s · 期限 %s · 复查人 %s · 来源 %s", assignee.DisplayName, due.Format("2006-01-02"), reviewer.DisplayName, source),
		})
		return nil
	})
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	s.publish(events)
	return s.getRect(newID, nil)
}

// Rectify 整改责任人提交整改：pending → submitted，记录整改说明与整改后照片。
func (s *Service) Rectify(id int64, req dto.RectifyRequest, actor platform.Claims) (dto.RectificationDTO, error) {
	var rec platform.Rectification
	if err := s.DB.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.RectificationDTO{}, errs.NotFound("整改单不存在")
		}
		return dto.RectificationDTO{}, err
	}
	if rec.AssigneeID != actor.UserID && !platform.HasPerm(actor.Role, platform.PermRectManage) {
		return dto.RectificationDTO{}, errs.Forbidden("只能提交指派给自己的整改单")
	}
	note, err := validateText("整改说明", req.RectifyNote, 500)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	if note == "" {
		return dto.RectificationDTO{}, errs.BadRequest("请填写整改说明")
	}
	photos, err := validatePhotos(s.DB, req.RectifyPhotos)
	if err != nil {
		return dto.RectificationDTO{}, err
	}

	uid := actor.UserID
	var events []sse.Event
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var cur platform.Rectification
		if err := tx.Raw(`SELECT id, inspection_id, title, assignee_id, reviewer_id, status, escalated
			FROM rectifications WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&cur).Error; err != nil {
			return err
		}
		if cur.ID == 0 {
			return errs.NotFound("整改单不存在")
		}
		if cur.Status == "closed" {
			return errs.Conflict("整改单已销项，无需重复提交")
		}
		if cur.Status == "submitted" {
			return errs.Conflict("整改单已提交，等待复查")
		}
		now := time.Now()
		res := tx.Model(&platform.Rectification{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"status": "submitted", "rectify_note": note,
			"rectify_photos": gorm.Expr("?::jsonb", encodePhotos(photos)),
			"rectified_by":   uid, "rectified_at": now,
			"reviewed_by": nil, "reviewed_at": nil, "review_note": "",
			"updated_at": now, "version": gorm.Expr("version + 1"),
		})
		if res.Error != nil {
			return res.Error
		}
		if err := syncInspectionStatus(tx, cur.InspectionID); err != nil {
			return err
		}
		platform.Audit(tx, &uid, "rectification.rectify", "rectification", fmt.Sprint(id), map[string]any{
			"inspection_id": cur.InspectionID, "photos": len(photos),
		})
		reviewerName := ""
		_ = tx.Raw(`SELECT COALESCE(display_name, '') FROM users WHERE id = ?`, cur.ReviewerID).Scan(&reviewerName).Error
		events = append(events, sse.Event{
			Topic: "rectification", Type: "rectification.submitted",
			Title: "整改待复查：" + cur.Title,
			Body:  fmt.Sprintf("整改说明：%s · 待 %s 复查", note, reviewerName),
		})
		return nil
	})
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	s.publish(events)
	return s.getRect(id, nil)
}

// Review 复查人复检：通过 → 销项（closed）；不通过（须填写原因）→ 退回整改（pending）。
func (s *Service) Review(id int64, req dto.ReviewRequest, actor platform.Claims) (dto.RectificationDTO, error) {
	var rec platform.Rectification
	if err := s.DB.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.RectificationDTO{}, errs.NotFound("整改单不存在")
		}
		return dto.RectificationDTO{}, err
	}
	if rec.ReviewerID != actor.UserID && !platform.HasPerm(actor.Role, platform.PermRectManage) {
		return dto.RectificationDTO{}, errs.Forbidden("仅指定复查人或管理角色可复查整改单")
	}
	note, err := validateText("复查意见", req.ReviewNote, 500)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	if !req.Approved && note == "" {
		return dto.RectificationDTO{}, errs.BadRequest("复查不通过须填写退回原因")
	}

	uid := actor.UserID
	var events []sse.Event
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var cur platform.Rectification
		if err := tx.Raw(`SELECT id, inspection_id, title, status, due_date
			FROM rectifications WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&cur).Error; err != nil {
			return err
		}
		if cur.ID == 0 {
			return errs.NotFound("整改单不存在")
		}
		if cur.Status != "submitted" {
			return errs.Conflict("仅待复查的整改单可复查")
		}
		now := time.Now()
		nextStatus := "closed"
		if !req.Approved {
			nextStatus = "pending"
		}
		updates := map[string]any{
			"status": nextStatus, "review_note": note,
			"reviewed_by": uid, "reviewed_at": now,
			"updated_at": now, "version": gorm.Expr("version + 1"),
		}
		if !req.Approved {
			updates["rectified_by"] = nil
			updates["rectified_at"] = nil
		}
		if err := tx.Model(&platform.Rectification{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates).Error; err != nil {
			return err
		}
		if err := syncInspectionStatus(tx, cur.InspectionID); err != nil {
			return err
		}
		platform.Audit(tx, &uid, "rectification.review", "rectification", fmt.Sprint(id), map[string]any{
			"inspection_id": cur.InspectionID, "approved": req.Approved, "note": note,
		})
		reviewerName := ""
		_ = tx.Raw(`SELECT COALESCE(display_name, '') FROM users WHERE id = ?`, uid).Scan(&reviewerName).Error
		if req.Approved {
			timing := "按期销项"
			if now.Format("2006-01-02") > cur.DueDate.Format("2006-01-02") {
				timing = "逾期销项"
			}
			body := fmt.Sprintf("复查人 %s · %s", reviewerName, timing)
			if note != "" {
				body += " · " + note
			}
			events = append(events, sse.Event{
				Topic: "rectification", Type: "rectification.closed",
				Title: "整改已销项：" + cur.Title, Body: body,
			})
		} else {
			events = append(events, sse.Event{
				Topic: "rectification", Type: "rectification.rejected",
				Title: "整改被退回：" + cur.Title,
				Body:  fmt.Sprintf("复查人 %s：%s", reviewerName, note),
			})
		}
		return nil
	})
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	s.publish(events)
	return s.getRect(id, nil)
}

// Escalate 异常升级督办：对未销项整改单标记升级并记录督办说明，推送 rectification 主题事件。
func (s *Service) Escalate(id int64, req dto.EscalateRequest, actor platform.Claims) (dto.RectificationDTO, error) {
	var rec platform.Rectification
	if err := s.DB.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.RectificationDTO{}, errs.NotFound("整改单不存在")
		}
		return dto.RectificationDTO{}, err
	}
	if rec.Status == "closed" {
		return dto.RectificationDTO{}, errs.Conflict("已销项整改单无需升级")
	}
	if rec.Escalated {
		return dto.RectificationDTO{}, errs.Conflict("整改单已升级督办")
	}
	note, err := validateText("升级说明", req.Note, 300)
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	if note == "" {
		return dto.RectificationDTO{}, errs.BadRequest("请填写升级督办说明")
	}

	uid := actor.UserID
	var events []sse.Event
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var cur platform.Rectification
		if err := tx.Raw(`SELECT id, inspection_id, title, assignee_id, status, escalated, due_date
			FROM rectifications WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&cur).Error; err != nil {
			return err
		}
		if cur.ID == 0 {
			return errs.NotFound("整改单不存在")
		}
		if cur.Status == "closed" {
			return errs.Conflict("已销项整改单无需升级")
		}
		if cur.Escalated {
			return errs.Conflict("整改单已升级督办")
		}
		now := time.Now()
		if err := tx.Model(&platform.Rectification{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"escalated": true, "escalated_by": uid, "escalated_at": now, "escalate_note": note,
			"updated_at": now, "version": gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		platform.Audit(tx, &uid, "rectification.escalate", "rectification", fmt.Sprint(id), map[string]any{
			"inspection_id": cur.InspectionID, "note": note,
		})
		assigneeName := ""
		_ = tx.Raw(`SELECT COALESCE(display_name, '') FROM users WHERE id = ?`, cur.AssigneeID).Scan(&assigneeName).Error
		events = append(events, sse.Event{
			Topic: "rectification", Type: "rectification.escalated",
			Title: "整改升级督办：" + cur.Title,
			Body:  fmt.Sprintf("责任人 %s · 期限 %s · 督办说明：%s", assigneeName, cur.DueDate.Format("2006-01-02"), note),
		})
		return nil
	})
	if err != nil {
		return dto.RectificationDTO{}, err
	}
	s.publish(events)
	return s.getRect(id, nil)
}

// DeleteRectification 软删除整改单：已销项或已升级督办的不可删除；删除后同步检查单状态。
func (s *Service) DeleteRectification(id int64, actor platform.Claims) error {
	var rec platform.Rectification
	if err := s.DB.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("整改单不存在")
		}
		return err
	}
	if rec.Status == "closed" {
		return errs.Conflict("已销项整改单不可删除")
	}
	if rec.Escalated {
		return errs.Conflict("已升级督办的整改单不可删除")
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		res := tx.Model(&platform.Rectification{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"deleted_at": now, "updated_at": now, "version": gorm.Expr("version + 1"),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("整改单不存在")
		}
		if err := syncInspectionStatus(tx, rec.InspectionID); err != nil {
			return err
		}
		uid := actor.UserID
		platform.Audit(tx, &uid, "rectification.delete", "rectification", fmt.Sprint(id), map[string]any{
			"inspection_id": rec.InspectionID, "title": rec.Title,
		})
		return nil
	})
}

func registerRectificationRoutes(rg *gin.RouterGroup, svc *Service) {
	rg.GET("/rectifications", platform.RequirePerm(platform.PermRectView), func(c *gin.Context) {
		actor, _ := platform.CurrentUser(c)
		var inspectionID, assigneeID int64
		if raw := strings.TrimSpace(c.Query("inspection_id")); raw != "" {
			id, ok := parseID(raw)
			if !ok {
				platform.Fail(c, errs.BadRequest("检查单 ID 不合法"))
				return
			}
			inspectionID = id
		}
		if raw := strings.TrimSpace(c.Query("assignee_id")); raw != "" {
			id, ok := parseID(raw)
			if !ok {
				platform.Fail(c, errs.BadRequest("责任人 ID 不合法"))
				return
			}
			assigneeID = id
		}
		overdue := strings.TrimSpace(c.Query("overdue"))
		list, err := svc.ListRectifications(RectFilter{
			InspectionID: inspectionID, AssigneeID: assigneeID,
			Status: strings.TrimSpace(c.Query("status")), Week: strings.TrimSpace(c.Query("week")),
			From: strings.TrimSpace(c.Query("from")), To: strings.TrimSpace(c.Query("to")),
			Overdue: overdue == "1" || strings.EqualFold(overdue, "true"),
		}, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.GET("/rectifications/:id", platform.RequirePerm(platform.PermRectView), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("整改单 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		item, err := svc.GetRectification(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, item)
	})
	rg.POST("/rectifications", platform.RequirePerm(platform.PermRectManage), func(c *gin.Context) {
		var req dto.CreateRectificationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		created, err := svc.CreateRectification(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(201, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: created})
	})
	rg.PATCH("/rectifications/:id/rectify", platform.RequirePerm(platform.PermRectRectify), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("整改单 ID 不合法"))
			return
		}
		var req dto.RectifyRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.Rectify(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})
	rg.PATCH("/rectifications/:id/review", platform.RequirePerm(platform.PermRectReview), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("整改单 ID 不合法"))
			return
		}
		var req dto.ReviewRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.Review(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})
	rg.PATCH("/rectifications/:id/escalate", platform.RequirePerm(platform.PermRectEscalate), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("整改单 ID 不合法"))
			return
		}
		var req dto.EscalateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.Escalate(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})
	rg.DELETE("/rectifications/:id", platform.RequirePerm(platform.PermRectManage), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("整改单 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		if err := svc.DeleteRectification(id, actor); err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, gin.H{"id": id, "deleted": true})
	})
}
