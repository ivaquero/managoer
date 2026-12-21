// Package inspection 对应 M4 检查与整改：日/周检查单、检查项（合格/异常/不适用）、
// 问题现场照片、整改单下发→整改→复查销项闭环与异常升级；检查单状态随整改单自动收敛。
package inspection

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
	"farm-platform/pkg/validate"
)

const (
	maxCheckPhotos = 9
	maxCheckItems  = 20
)

// CheckTypes 是检查单类型：日检 / 周检。
var CheckTypes = []string{"daily", "weekly"}

// ItemResults 是检查项结果：合格 / 异常 / 不适用。
var ItemResults = []string{"pass", "fail", "na"}

// RectStatuses 是整改单状态：待整改 / 已整改待复查 / 已销项。
var RectStatuses = []string{"pending", "submitted", "closed"}

// Service 汇总 M4 检查整改的数据库与事件推送依赖。
type Service struct {
	DB  *gorm.DB
	Hub *sse.Hub
}

// InspectFilter 是检查单列表的筛选条件。
type InspectFilter struct {
	Week      string // 检查日期所在 ISO 周
	CheckType string
	Status    string
	From      string
	To        string
	PlotID    int64
	TaskID    int64
}

type inspectionRow struct {
	ID             int64     `gorm:"column:id"`
	CheckDate      string    `gorm:"column:check_date"`
	CheckType      string    `gorm:"column:check_type"`
	Title          string    `gorm:"column:title"`
	PlotID         *int64    `gorm:"column:plot_id"`
	PlotName       string    `gorm:"column:plot_name"`
	TaskID         *int64    `gorm:"column:task_id"`
	TaskTitle      string    `gorm:"column:task_title"`
	TargetUserID   *int64    `gorm:"column:target_user_id"`
	TargetUserName string    `gorm:"column:target_user_name"`
	InspectorID    int64     `gorm:"column:inspector_id"`
	InspectorName  string    `gorm:"column:inspector_name"`
	Status         string    `gorm:"column:status"`
	Note           string    `gorm:"column:note"`
	Photos         string    `gorm:"column:photos"`
	ItemCount      int       `gorm:"column:item_count"`
	FailCount      int       `gorm:"column:fail_count"`
	RectTotal      int       `gorm:"column:rect_total"`
	RectClosed     int       `gorm:"column:rect_closed"`
	RectOverdue    int       `gorm:"column:rect_overdue"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	Version        int       `gorm:"column:version"`
}

const inspectionSelect = `SELECT i.id, to_char(i.check_date, 'YYYY-MM-DD') AS check_date, i.check_type, i.title,
	i.plot_id, COALESCE(p.name, '') AS plot_name,
	i.task_id, COALESCE(t.title, '') AS task_title,
	i.target_user_id, COALESCE(tu.display_name, '') AS target_user_name,
	i.inspector_id, COALESCE(iu.display_name, '') AS inspector_name,
	i.status, i.note, COALESCE(i.photos::text, '[]') AS photos,
	(SELECT COUNT(*) FROM inspection_items ii WHERE ii.inspection_id = i.id AND ii.deleted_at IS NULL) AS item_count,
	(SELECT COUNT(*) FROM inspection_items ii WHERE ii.inspection_id = i.id AND ii.deleted_at IS NULL AND ii.result = 'fail') AS fail_count,
	(SELECT COUNT(*) FROM rectifications r WHERE r.inspection_id = i.id AND r.deleted_at IS NULL) AS rect_total,
	(SELECT COUNT(*) FROM rectifications r WHERE r.inspection_id = i.id AND r.deleted_at IS NULL AND r.status = 'closed') AS rect_closed,
	(SELECT COUNT(*) FROM rectifications r WHERE r.inspection_id = i.id AND r.deleted_at IS NULL AND r.status <> 'closed' AND r.due_date < CURRENT_DATE) AS rect_overdue,
	i.created_at, i.updated_at, i.version
	FROM inspections i
	LEFT JOIN plots p ON p.id = i.plot_id
	LEFT JOIN tasks t ON t.id = i.task_id AND t.deleted_at IS NULL
	LEFT JOIN users tu ON tu.id = i.target_user_id
	LEFT JOIN users iu ON iu.id = i.inspector_id
	WHERE i.deleted_at IS NULL`

// workerScope 限定分区责任人可见的检查单：被检查人、关联地块/任务责任人，或其名下整改单所属检查单。
const workerScope = ` AND (i.target_user_id = ? OR EXISTS (
		SELECT 1 FROM rectifications r WHERE r.inspection_id = i.id AND r.assignee_id = ? AND r.deleted_at IS NULL)
	OR EXISTS (SELECT 1 FROM tasks t2 WHERE t2.id = i.task_id AND t2.assignee_id = ? AND t2.deleted_at IS NULL)
	OR EXISTS (SELECT 1 FROM plots p2 WHERE p2.id = i.plot_id AND p2.owner_user_id = ?))`

type itemRow struct {
	ID                  int64  `gorm:"column:id"`
	InspectionID        int64  `gorm:"column:inspection_id"`
	Seq                 int    `gorm:"column:seq"`
	Name                string `gorm:"column:name"`
	Result              string `gorm:"column:result"`
	Remark              string `gorm:"column:remark"`
	RectificationID     int64  `gorm:"column:rectification_id"`
	RectificationStatus string `gorm:"column:rectification_status"`
}

const itemSelect = `SELECT ii.id, ii.inspection_id, ii.seq, ii.name, ii.result, ii.remark,
	COALESCE(r.id, 0) AS rectification_id, COALESCE(r.status, '') AS rectification_status
	FROM inspection_items ii
	LEFT JOIN rectifications r ON r.item_id = ii.id AND r.deleted_at IS NULL
	WHERE ii.deleted_at IS NULL`

func toInspectionDTO(r inspectionRow, items []dto.InspectionItemDTO) dto.InspectionDTO {
	if items == nil {
		items = []dto.InspectionItemDTO{}
	}
	return dto.InspectionDTO{
		ID: r.ID, CheckDate: r.CheckDate, CheckType: r.CheckType, Title: r.Title,
		PlotID: r.PlotID, PlotName: r.PlotName, TaskID: r.TaskID, TaskTitle: r.TaskTitle,
		TargetUserID: r.TargetUserID, TargetUserName: r.TargetUserName,
		InspectorID: r.InspectorID, InspectorName: r.InspectorName,
		Status: r.Status, Note: r.Note, Photos: decodePhotos(r.Photos),
		ItemCount: r.ItemCount, FailCount: r.FailCount,
		RectTotal: r.RectTotal, RectClosed: r.RectClosed, RectOverdue: r.RectOverdue,
		Items: items, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version,
	}
}

// ---------- 通用校验与编码 ----------

func parseID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func validateText(field, s string, maxRunes int) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > maxRunes {
		return "", errs.BadRequest(fmt.Sprintf("%s不能超过 %d 字", field, maxRunes))
	}
	return s, nil
}

// validatePhotos 校验照片为已上传的 /uploads/ 地址（去重，最多 9 张）。
func validatePhotos(db *gorm.DB, in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		u := strings.TrimSpace(raw)
		if u == "" || seen[u] {
			continue
		}
		if !strings.HasPrefix(u, "/uploads/") || strings.Contains(u, "..") {
			return nil, errs.BadRequest("照片地址无效，请先上传")
		}
		var n int64
		if err := db.Table("upload_files").Where("url = ?", u).Count(&n).Error; err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, errs.BadRequest("照片不存在，请重新上传")
		}
		seen[u] = true
		out = append(out, u)
		if len(out) > maxCheckPhotos {
			return nil, errs.BadRequest("最多上传 9 张照片")
		}
	}
	return out, nil
}

func encodePhotos(photos []string) string {
	if photos == nil {
		photos = []string{}
	}
	b, err := json.Marshal(photos)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodePhotos(raw string) []string {
	out := make([]string, 0)
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "uq_rect_item")
}

// resolveCheckDate 解析检查日期：留空默认当天，不允许晚于今天。
func resolveCheckDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	today := time.Now().Format("2006-01-02")
	if s == "" {
		s = today
	}
	if err := validate.Date("检查日期", s); err != nil {
		return time.Time{}, err
	}
	d, _ := time.ParseInLocation("2006-01-02", s, time.Local)
	td, _ := time.ParseInLocation("2006-01-02", today, time.Local)
	if d.After(td) {
		return time.Time{}, errs.BadRequest("检查日期不能晚于今天")
	}
	return d, nil
}

// resolveDueDate 解析整改期限：必填，不允许早于今天。
func resolveDueDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errs.BadRequest("请填写整改期限")
	}
	if err := validate.Date("整改期限", s); err != nil {
		return time.Time{}, err
	}
	d, _ := time.ParseInLocation("2006-01-02", s, time.Local)
	td, _ := time.ParseInLocation("2006-01-02", time.Now().Format("2006-01-02"), time.Local)
	if d.Before(td) {
		return time.Time{}, errs.BadRequest("整改期限不能早于今天")
	}
	return d, nil
}

func (s *Service) publish(events []sse.Event) {
	if s.Hub == nil {
		return
	}
	for _, ev := range events {
		s.Hub.Publish(ev)
	}
}

func checkTypeLabel(t string) string {
	if t == "weekly" {
		return "周检"
	}
	return "日检"
}

func rectStatusLabel(st string) string {
	switch st {
	case "submitted":
		return "待复查"
	case "closed":
		return "已销项"
	default:
		return "待整改"
	}
}

// ---------- 检查单 ----------

func (s *Service) loadItems(inspectionIDs []int64) (map[int64][]dto.InspectionItemDTO, error) {
	out := make(map[int64][]dto.InspectionItemDTO, len(inspectionIDs))
	if len(inspectionIDs) == 0 {
		return out, nil
	}
	rows := make([]itemRow, 0)
	if err := s.DB.Raw(itemSelect+` AND ii.inspection_id IN ? ORDER BY ii.inspection_id, ii.seq, ii.id`, inspectionIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		it := dto.InspectionItemDTO{ID: r.ID, Seq: r.Seq, Name: r.Name, Result: r.Result, Remark: r.Remark}
		if r.RectificationID > 0 {
			id := r.RectificationID
			it.RectificationID = &id
			it.RectificationStatus = r.RectificationStatus
		}
		out[r.InspectionID] = append(out[r.InspectionID], it)
	}
	return out, nil
}

// ListInspections 返回检查单列表；分区责任人仅能看到与自己相关的检查单。
func (s *Service) ListInspections(f InspectFilter, actor platform.Claims) ([]dto.InspectionDTO, error) {
	q := inspectionSelect
	args := make([]any, 0, 12)
	if actor.Role == platform.RoleWorker {
		q += workerScope
		args = append(args, actor.UserID, actor.UserID, actor.UserID, actor.UserID)
	}
	if f.Week != "" {
		start, end, err := platform.WeekRange(f.Week)
		if err != nil {
			return nil, errs.BadRequest(err.Error())
		}
		q += ` AND i.check_date >= ? AND i.check_date < ?`
		args = append(args, start, end)
	}
	if f.CheckType != "" {
		if err := validate.OneOf("检查类型", f.CheckType, CheckTypes...); err != nil {
			return nil, err
		}
		q += ` AND i.check_type = ?`
		args = append(args, f.CheckType)
	}
	if f.Status != "" {
		if err := validate.OneOf("检查单状态", f.Status, "open", "closed"); err != nil {
			return nil, err
		}
		q += ` AND i.status = ?`
		args = append(args, f.Status)
	}
	if f.From != "" {
		if err := validate.Date("开始日期", f.From); err != nil {
			return nil, err
		}
		q += ` AND i.check_date >= ?::date`
		args = append(args, f.From)
	}
	if f.To != "" {
		if err := validate.Date("结束日期", f.To); err != nil {
			return nil, err
		}
		q += ` AND i.check_date <= ?::date`
		args = append(args, f.To)
	}
	if f.PlotID > 0 {
		q += ` AND i.plot_id = ?`
		args = append(args, f.PlotID)
	}
	if f.TaskID > 0 {
		q += ` AND i.task_id = ?`
		args = append(args, f.TaskID)
	}
	q += ` ORDER BY i.check_date DESC, i.id DESC`
	rows := make([]inspectionRow, 0)
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	items, err := s.loadItems(ids)
	if err != nil {
		return nil, err
	}
	out := make([]dto.InspectionDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toInspectionDTO(r, items[r.ID]))
	}
	return out, nil
}

// getInspection 读取单张检查单（含检查项与整改汇总）；actor 非 nil 且为分区责任人时按可见范围过滤。
func (s *Service) getInspection(id int64, actor *platform.Claims) (dto.InspectionDTO, error) {
	q := inspectionSelect + ` AND i.id = ?`
	args := []any{id}
	if actor != nil && actor.Role == platform.RoleWorker {
		q += workerScope
		args = append(args, actor.UserID, actor.UserID, actor.UserID, actor.UserID)
	}
	var r inspectionRow
	if err := s.DB.Raw(q, args...).Scan(&r).Error; err != nil {
		return dto.InspectionDTO{}, err
	}
	if r.ID == 0 {
		return dto.InspectionDTO{}, errs.NotFound("检查单不存在")
	}
	items, err := s.loadItems([]int64{id})
	if err != nil {
		return dto.InspectionDTO{}, err
	}
	return toInspectionDTO(r, items[id]), nil
}

// GetInspection 读取单张检查单（带数据范围校验）。
func (s *Service) GetInspection(id int64, actor platform.Claims) (dto.InspectionDTO, error) {
	return s.getInspection(id, &actor)
}

// CreateInspection 新建检查单与检查项：检查日期不晚于今天；至少 1 项、最多 20 项；
// 存在异常项（result=fail）时检查单为待销项（open），否则自动闭环（closed）。
func (s *Service) CreateInspection(req dto.CreateInspectionRequest, actor platform.Claims) (dto.InspectionDTO, error) {
	if err := validate.OneOf("检查类型", req.CheckType, CheckTypes...); err != nil {
		return dto.InspectionDTO{}, err
	}
	title, err := validateText("检查主题", req.Title, 120)
	if err != nil {
		return dto.InspectionDTO{}, err
	}
	if title == "" {
		return dto.InspectionDTO{}, errs.BadRequest("请填写检查主题")
	}
	checkDate, err := resolveCheckDate(req.CheckDate)
	if err != nil {
		return dto.InspectionDTO{}, err
	}
	note, err := validateText("检查说明", req.Note, 500)
	if err != nil {
		return dto.InspectionDTO{}, err
	}
	photos, err := validatePhotos(s.DB, req.Photos)
	if err != nil {
		return dto.InspectionDTO{}, err
	}
	if len(req.Items) == 0 {
		return dto.InspectionDTO{}, errs.BadRequest("请至少填写一个检查项")
	}
	if len(req.Items) > maxCheckItems {
		return dto.InspectionDTO{}, errs.BadRequest(fmt.Sprintf("检查项不能超过 %d 项", maxCheckItems))
	}
	type cleanItem struct{ name, result, remark string }
	items := make([]cleanItem, 0, len(req.Items))
	failCount := 0
	for i, it := range req.Items {
		name, err := validateText("检查项名称", it.Name, 60)
		if err != nil {
			return dto.InspectionDTO{}, err
		}
		if name == "" {
			return dto.InspectionDTO{}, errs.BadRequest(fmt.Sprintf("第 %d 个检查项缺少名称", i+1))
		}
		result := strings.TrimSpace(it.Result)
		if err := validate.OneOf("检查项结果", result, ItemResults...); err != nil {
			return dto.InspectionDTO{}, err
		}
		remark, err := validateText("检查项备注", it.Remark, 200)
		if err != nil {
			return dto.InspectionDTO{}, err
		}
		if result == "fail" {
			if remark == "" {
				return dto.InspectionDTO{}, errs.BadRequest(fmt.Sprintf("异常检查项「%s」须填写问题说明", name))
			}
			failCount++
		}
		items = append(items, cleanItem{name: name, result: result, remark: remark})
	}
	plotID, taskID, targetID, err := s.resolveInspectionRefs(req.PlotID, req.TaskID, req.TargetUserID)
	if err != nil {
		return dto.InspectionDTO{}, err
	}

	status := "closed"
	if failCount > 0 {
		status = "open"
	}
	uid := actor.UserID
	var newID int64
	var events []sse.Event
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		ins := platform.Inspection{
			CheckDate: checkDate, CheckType: req.CheckType, Title: title,
			PlotID: plotID, TaskID: taskID, TargetUserID: targetID,
			InspectorID: uid, Status: status, Note: note, Photos: encodePhotos(photos),
		}
		if err := tx.Create(&ins).Error; err != nil {
			return err
		}
		newID = ins.ID
		rows := make([]platform.InspectionItem, 0, len(items))
		for i, it := range items {
			rows = append(rows, platform.InspectionItem{
				InspectionID: ins.ID, Seq: i + 1, Name: it.name, Result: it.result, Remark: it.remark,
			})
		}
		if err := tx.Create(&rows).Error; err != nil {
			return err
		}
		platform.Audit(tx, &uid, "inspection.create", "inspection", fmt.Sprint(ins.ID), map[string]any{
			"title": title, "check_type": req.CheckType, "check_date": checkDate.Format("2006-01-02"),
			"items": len(items), "fail_count": failCount, "photos": len(photos), "status": status,
		})
		if failCount > 0 {
			body := fmt.Sprintf("%s · 异常 %d 项 · 检查人 %s", checkTypeLabel(req.CheckType), failCount, actor.Username)
			events = append(events, sse.Event{
				Topic: "rectification", Type: "inspection.created",
				Title: "检查发现异常：" + title, Body: body,
			})
		}
		return nil
	})
	if err != nil {
		return dto.InspectionDTO{}, err
	}
	s.publish(events)
	return s.getInspection(newID, nil)
}

func (s *Service) resolveInspectionRefs(plotID, taskID, targetID *int64) (*int64, *int64, *int64, error) {
	if plotID != nil && *plotID <= 0 {
		plotID = nil
	}
	if plotID != nil {
		var n int64
		if err := s.DB.Table("plots").Where("id = ? AND deleted_at IS NULL", *plotID).Count(&n).Error; err != nil {
			return nil, nil, nil, err
		}
		if n == 0 {
			return nil, nil, nil, errs.BadRequest("关联地块不存在")
		}
	}
	if taskID != nil && *taskID <= 0 {
		taskID = nil
	}
	if taskID != nil {
		var n int64
		if err := s.DB.Table("tasks").Where("id = ? AND deleted_at IS NULL", *taskID).Count(&n).Error; err != nil {
			return nil, nil, nil, err
		}
		if n == 0 {
			return nil, nil, nil, errs.BadRequest("关联任务不存在")
		}
	}
	if targetID != nil && *targetID <= 0 {
		targetID = nil
	}
	if targetID != nil {
		var n int64
		if err := s.DB.Table("users").Where("id = ? AND active = TRUE", *targetID).Count(&n).Error; err != nil {
			return nil, nil, nil, err
		}
		if n == 0 {
			return nil, nil, nil, errs.BadRequest("被检查人不存在或已停用")
		}
	}
	return plotID, taskID, targetID, nil
}

// UpdateInspection 修改检查单的标题、说明与现场照片（不修改检查项）。
func (s *Service) UpdateInspection(id int64, req dto.UpdateInspectionRequest, actor platform.Claims) (dto.InspectionDTO, error) {
	var ins platform.Inspection
	if err := s.DB.First(&ins, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.InspectionDTO{}, errs.NotFound("检查单不存在")
		}
		return dto.InspectionDTO{}, err
	}
	updates := map[string]any{"updated_at": time.Now(), "version": gorm.Expr("version + 1")}
	if req.Title != nil {
		title, err := validateText("检查主题", *req.Title, 120)
		if err != nil {
			return dto.InspectionDTO{}, err
		}
		if title == "" {
			return dto.InspectionDTO{}, errs.BadRequest("请填写检查主题")
		}
		updates["title"] = title
	}
	if req.Note != nil {
		note, err := validateText("检查说明", *req.Note, 500)
		if err != nil {
			return dto.InspectionDTO{}, err
		}
		updates["note"] = note
	}
	if req.Photos != nil {
		photos, err := validatePhotos(s.DB, *req.Photos)
		if err != nil {
			return dto.InspectionDTO{}, err
		}
		updates["photos"] = gorm.Expr("?::jsonb", encodePhotos(photos))
	}
	if err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&platform.Inspection{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates).Error; err != nil {
			return err
		}
		uid := actor.UserID
		platform.Audit(tx, &uid, "inspection.update", "inspection", fmt.Sprint(id), map[string]any{"title": ins.Title})
		return nil
	}); err != nil {
		return dto.InspectionDTO{}, err
	}
	return s.getInspection(id, nil)
}

// DeleteInspection 软删除检查单及其检查项；存在未销项整改单时禁止删除（409）。
func (s *Service) DeleteInspection(id int64, actor platform.Claims) error {
	var ins platform.Inspection
	if err := s.DB.First(&ins, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("检查单不存在")
		}
		return err
	}
	var open bool
	if err := s.DB.Raw(`SELECT EXISTS(SELECT 1 FROM rectifications
		WHERE inspection_id = ? AND deleted_at IS NULL AND status <> 'closed')`, id).Scan(&open).Error; err != nil {
		return err
	}
	if open {
		return errs.Conflict("检查单下存在未销项整改单，不可删除")
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		if err := tx.Model(&platform.Inspection{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"deleted_at": now, "updated_at": now, "version": gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&platform.InspectionItem{}).Where("inspection_id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"deleted_at": now, "updated_at": now, "version": gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		// 连同该检查单下已销项的整改单一并软删除，保持看板与列表口径一致（未销项整改单已在上面拦截）。
		if err := tx.Model(&platform.Rectification{}).Where("inspection_id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"deleted_at": now, "updated_at": now, "version": gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		uid := actor.UserID
		platform.Audit(tx, &uid, "inspection.delete", "inspection", fmt.Sprint(id), map[string]any{"title": ins.Title})
		return nil
	})
}

// RegisterRoutes 注册 M4 检查单与整改单路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, hub *sse.Hub) {
	svc := &Service{DB: db, Hub: hub}
	registerInspectionRoutes(rg, svc)
	registerRectificationRoutes(rg, svc)
}

func registerInspectionRoutes(rg *gin.RouterGroup, svc *Service) {
	rg.GET("/inspections", platform.RequirePerm(platform.PermInspectView), func(c *gin.Context) {
		actor, _ := platform.CurrentUser(c)
		var plotID, taskID int64
		if raw := strings.TrimSpace(c.Query("plot_id")); raw != "" {
			id, ok := parseID(raw)
			if !ok {
				platform.Fail(c, errs.BadRequest("地块 ID 不合法"))
				return
			}
			plotID = id
		}
		if raw := strings.TrimSpace(c.Query("task_id")); raw != "" {
			id, ok := parseID(raw)
			if !ok {
				platform.Fail(c, errs.BadRequest("任务 ID 不合法"))
				return
			}
			taskID = id
		}
		list, err := svc.ListInspections(InspectFilter{
			Week: strings.TrimSpace(c.Query("week")), CheckType: strings.TrimSpace(c.Query("type")),
			Status: strings.TrimSpace(c.Query("status")), From: strings.TrimSpace(c.Query("from")),
			To: strings.TrimSpace(c.Query("to")), PlotID: plotID, TaskID: taskID,
		}, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.GET("/inspections/:id", platform.RequirePerm(platform.PermInspectView), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("检查单 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		item, err := svc.GetInspection(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, item)
	})
	rg.POST("/inspections", platform.RequirePerm(platform.PermInspectManage), func(c *gin.Context) {
		var req dto.CreateInspectionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		created, err := svc.CreateInspection(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(201, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: created})
	})
	rg.PATCH("/inspections/:id", platform.RequirePerm(platform.PermInspectManage), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("检查单 ID 不合法"))
			return
		}
		var req dto.UpdateInspectionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.UpdateInspection(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})
	rg.DELETE("/inspections/:id", platform.RequirePerm(platform.PermInspectManage), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("检查单 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		if err := svc.DeleteInspection(id, actor); err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, gin.H{"id": id, "deleted": true})
	})
}
