package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/sse"
	"farm-platform/pkg/validate"
)

const maxExecPhotos = 9

// ExecFilter 是执行记录列表的筛选条件。
type ExecFilter struct {
	TaskID int64
	Week   string // 按任务截止日期所在 ISO 周筛选
	From   string // 执行日期起（YYYY-MM-DD）
	To     string // 执行日期止（YYYY-MM-DD）
}

type execRow struct {
	ID             int64     `gorm:"column:id"`
	TaskID         int64     `gorm:"column:task_id"`
	TaskTitle      string    `gorm:"column:task_title"`
	TaskType       string    `gorm:"column:task_type"`
	TaskStatus     string    `gorm:"column:task_status"`
	BatchCode      string    `gorm:"column:batch_code"`
	InputItems     string    `gorm:"column:input_items"`
	Photos         string    `gorm:"column:photos"`
	Abnormal       string    `gorm:"column:abnormal"`
	WorkDate       string    `gorm:"column:work_date"`
	QuantityKg     float64   `gorm:"column:quantity_kg"`
	RecordedBy     int64     `gorm:"column:recorded_by"`
	RecordedByName string    `gorm:"column:recorded_by_name"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	Version        int       `gorm:"column:version"`
}

const execSelect = `SELECT er.id, er.task_id, t.title AS task_title, t.task_type, t.status AS task_status,
	er.batch_code, COALESCE(er.input_items, '') AS input_items,
	COALESCE(er.photos::text, '[]') AS photos,
	COALESCE(er.abnormal, '') AS abnormal,
	to_char(er.work_date, 'YYYY-MM-DD') AS work_date, er.quantity_kg,
	COALESCE(er.recorded_by, 0) AS recorded_by, COALESCE(ru.display_name, '') AS recorded_by_name,
	er.created_at, er.updated_at, er.version
	FROM execution_records er
	JOIN tasks t ON t.id = er.task_id
	LEFT JOIN users ru ON ru.id = er.recorded_by
	WHERE er.deleted_at IS NULL AND t.deleted_at IS NULL`

func toExecDTO(r execRow) dto.ExecutionRecordDTO {
	photos := make([]string, 0)
	if strings.TrimSpace(r.Photos) != "" {
		_ = json.Unmarshal([]byte(r.Photos), &photos)
	}
	if photos == nil {
		photos = []string{}
	}
	return dto.ExecutionRecordDTO{
		ID: r.ID, TaskID: r.TaskID, TaskTitle: r.TaskTitle, TaskType: r.TaskType, TaskStatus: r.TaskStatus,
		BatchCode: r.BatchCode, InputItems: r.InputItems, Photos: photos, Abnormal: r.Abnormal,
		WorkDate: r.WorkDate, QuantityKg: r.QuantityKg, RecordedBy: r.RecordedBy,
		RecordedByName: r.RecordedByName, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version,
	}
}

func parseID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func validateQuantity(v float64) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, errs.BadRequest("完成数量不能为负数")
	}
	if v > 1000000 {
		return 0, errs.BadRequest("完成数量超出合理范围")
	}
	return round2(v), nil
}

func normalizeBatchCode(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if len([]rune(s)) > 40 {
		return "", errs.BadRequest("批次码不能超过 40 字")
	}
	if strings.ContainsAny(s, " \t\r\n/\\") {
		return "", errs.BadRequest("批次码不能包含空格或斜杠")
	}
	return s, nil
}

func resolveWorkDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	today := time.Now().Format("2006-01-02")
	if s == "" {
		s = today
	}
	if err := validate.Date("执行日期", s); err != nil {
		return time.Time{}, err
	}
	d, _ := time.ParseInLocation("2006-01-02", s, time.Local)
	td, _ := time.ParseInLocation("2006-01-02", today, time.Local)
	if d.After(td) {
		return time.Time{}, errs.BadRequest("执行日期不能晚于今天")
	}
	return d, nil
}

func validateText(field, s string, maxRunes int) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > maxRunes {
		return "", errs.BadRequest(fmt.Sprintf("%s不能超过 %d 字", field, maxRunes))
	}
	return s, nil
}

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
		if len(out) > maxExecPhotos {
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

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "uq_exec_batch_code")
}

// syncPlanActual 按计划行关联采收任务的全部执行记录合计，回写 planting_plans.actual_harvest_kg；
// 合计为 0 时置 NULL（供应量回退使用预计可采收量）。返回回写后的实际采收量（无记录时为 nil）。
func syncPlanActual(tx *gorm.DB, planID int64) (*float64, error) {
	if err := tx.Exec(`UPDATE planting_plans pp
		SET actual_harvest_kg = CASE WHEN sub.total > 0 THEN sub.total ELSE NULL END,
			updated_at = now(), version = pp.version + 1
		FROM (
			SELECT COALESCE(SUM(er.quantity_kg), 0)::numeric(10,2) AS total
			FROM execution_records er
			JOIN tasks t ON t.id = er.task_id
			WHERE t.plan_id = ? AND t.task_type = '采收' AND t.deleted_at IS NULL AND er.deleted_at IS NULL
		) sub
		WHERE pp.id = ? AND pp.deleted_at IS NULL
			AND pp.actual_harvest_kg IS DISTINCT FROM (CASE WHEN sub.total > 0 THEN sub.total ELSE NULL END)::numeric(10,2)`,
		planID, planID).Error; err != nil {
		return nil, err
	}
	var row struct {
		Actual *float64 `gorm:"column:actual_harvest_kg"`
	}
	if err := tx.Raw(`SELECT actual_harvest_kg FROM planting_plans WHERE id = ?`, planID).Scan(&row).Error; err != nil {
		return nil, err
	}
	return row.Actual, nil
}

func autoBatchCode(tx *gorm.DB, taskID int64, workDate time.Time) (string, error) {
	base := fmt.Sprintf("SC-%s-%d", workDate.Format("060102"), taskID)
	var n int64
	if err := tx.Raw(`SELECT COUNT(*) FROM execution_records
		WHERE task_id = ? AND work_date = ? AND deleted_at IS NULL`, taskID, workDate.Format("2006-01-02")).Scan(&n).Error; err != nil {
		return "", err
	}
	seq := int(n) + 1
	for i := 0; i < 1000; i++ {
		code := fmt.Sprintf("%s-%02d", base, seq)
		var exists bool
		if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM execution_records WHERE batch_code = ? AND deleted_at IS NULL)`, code).Scan(&exists).Error; err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
		seq++
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano()%1000000), nil
}

// ListExecutions 返回执行记录列表；普通员工只能看到自己填报或自己负责任务下的记录。
func (s *Service) ListExecutions(f ExecFilter, actor platform.Claims) ([]dto.ExecutionRecordDTO, error) {
	q := execSelect
	args := make([]any, 0, 8)
	if actor.Role == platform.RoleEmployee {
		q += ` AND (er.recorded_by = ? OR t.assignee_id = ?)`
		args = append(args, actor.UserID, actor.UserID)
	}
	if f.TaskID > 0 {
		q += ` AND er.task_id = ?`
		args = append(args, f.TaskID)
	}
	if f.Week != "" {
		start, end, err := platform.WeekRange(f.Week)
		if err != nil {
			return nil, errs.BadRequest(err.Error())
		}
		q += ` AND t.due_date >= ? AND t.due_date < ?`
		args = append(args, start, end)
	}
	if f.From != "" {
		if err := validate.Date("开始日期", f.From); err != nil {
			return nil, err
		}
		q += ` AND er.work_date >= ?::date`
		args = append(args, f.From)
	}
	if f.To != "" {
		if err := validate.Date("结束日期", f.To); err != nil {
			return nil, err
		}
		q += ` AND er.work_date <= ?::date`
		args = append(args, f.To)
	}
	q += ` ORDER BY er.work_date DESC, er.id DESC`
	rows := make([]execRow, 0)
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.ExecutionRecordDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toExecDTO(r))
	}
	return out, nil
}

// GetExecution 读取单条执行记录。
func (s *Service) GetExecution(id int64) (dto.ExecutionRecordDTO, error) {
	var r execRow
	if err := s.DB.Raw(execSelect+` AND er.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	if r.ID == 0 {
		return dto.ExecutionRecordDTO{}, errs.NotFound("执行记录不存在")
	}
	return toExecDTO(r), nil
}

func (s *Service) publish(events []sse.Event) {
	if s.Hub == nil {
		return
	}
	for _, ev := range events {
		s.Hub.Publish(ev)
	}
}

// CreateExecution 为任务填报执行记录：批次码可手填或自动生成且全局唯一；
// 照片须为已上传的 /uploads/ 地址；首次填报会把待处理任务自动置为进行中；
// 采收任务会按记录数量合计同步计划行实际采收量。
func (s *Service) CreateExecution(taskID int64, req dto.CreateExecutionRequest, actor platform.Claims) (dto.ExecutionRecordDTO, error) {
	var t platform.Task
	if err := s.DB.First(&t, taskID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.ExecutionRecordDTO{}, errs.NotFound("任务不存在")
		}
		return dto.ExecutionRecordDTO{}, err
	}
	if !canOperate(actor, t.AssigneeID) {
		return dto.ExecutionRecordDTO{}, errs.Forbidden("只能为指派给自己的任务填报执行记录")
	}
	batchCode, err := normalizeBatchCode(req.BatchCode)
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	inputItems, err := validateText("投入品", req.InputItems, 200)
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	abnormal, err := validateText("异常说明", req.Abnormal, 500)
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	qty, err := validateQuantity(req.QuantityKg)
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	workDate, err := resolveWorkDate(req.WorkDate)
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	photos, err := validatePhotos(s.DB, req.Photos)
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}

	var recID int64
	var events []sse.Event
	var assigneeName string
	_ = s.DB.Raw(`SELECT COALESCE(display_name,'') FROM users WHERE id = ?`, t.AssigneeID).Scan(&assigneeName).Error
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var cur platform.Task
		if err := tx.Raw(`SELECT id, title, task_type, status, plan_id, assignee_id FROM tasks WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, taskID).Scan(&cur).Error; err != nil {
			return err
		}
		if cur.ID == 0 {
			return errs.NotFound("任务不存在")
		}
		if batchCode == "" {
			code, err := autoBatchCode(tx, taskID, workDate)
			if err != nil {
				return err
			}
			batchCode = code
		} else {
			var exists bool
			if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM execution_records WHERE batch_code = ? AND deleted_at IS NULL)`, batchCode).Scan(&exists).Error; err != nil {
				return err
			}
			if exists {
				return errs.Conflict("批次码已存在，请更换")
			}
		}
		uid := actor.UserID
		rec := platform.ExecutionRecord{
			TaskID: taskID, BatchCode: batchCode, InputItems: inputItems,
			Photos: encodePhotos(photos), Abnormal: abnormal, WorkDate: workDate,
			QuantityKg: qty, RecordedBy: &uid, Version: 1,
		}
		if err := tx.Create(&rec).Error; err != nil {
			if isUniqueViolation(err) {
				return errs.Conflict("批次码已存在，请更换")
			}
			return err
		}
		recID = rec.ID

		started := false
		if cur.Status == "pending" {
			res := tx.Exec(`UPDATE tasks SET status = 'in_progress', updated_at = now(), version = version + 1
				WHERE id = ? AND status = 'pending' AND deleted_at IS NULL`, taskID)
			if res.Error != nil {
				return res.Error
			}
			started = res.RowsAffected > 0
		}
		var actual *float64
		if cur.PlanID != nil && cur.TaskType == "采收" {
			v, err := syncPlanActual(tx, *cur.PlanID)
			if err != nil {
				return err
			}
			actual = v
		}
		platform.Audit(tx, &uid, "execution.create", "execution_record", fmt.Sprint(rec.ID), map[string]any{
			"task_id": taskID, "batch_code": batchCode, "work_date": workDate.Format("2006-01-02"),
			"quantity_kg": qty, "photos": len(photos), "abnormal": abnormal != "",
		})

		parts := []string{assigneeName, workDate.Format("2006-01-02"), "批次 " + batchCode}
		if qty > 0 {
			parts = append(parts, fmt.Sprintf("%.1f kg", qty))
		}
		if abnormal != "" {
			parts = append(parts, "异常："+abnormal)
		}
		events = append(events, sse.Event{
			Topic: "task", Type: "task.executed",
			Title: "执行记录：" + cur.Title, Body: strings.Join(parts, " · "),
		})
		if started {
			events = append(events, sse.Event{
				Topic: "task", Type: "task.status", Title: "任务开始：" + cur.Title,
				Body: "填报执行记录自动进入进行中",
			})
		}
		if actual != nil {
			events = append(events, sse.Event{
				Topic: "warning", Type: "plan.harvest.actual",
				Title: "采收实际产量已回写：" + cur.Title,
				Body:  fmt.Sprintf("计划行实际采收 %.1f kg，供应量按实际值优先计算", *actual),
			})
		}
		return nil
	})
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	s.publish(events)
	return s.GetExecution(recID)
}

// UpdateExecution 修改执行记录：填报人本人或具备 exec:manage 的管理角色可修改。
func (s *Service) UpdateExecution(id int64, req dto.UpdateExecutionRequest, actor platform.Claims) (dto.ExecutionRecordDTO, error) {
	var rec platform.ExecutionRecord
	if err := s.DB.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.ExecutionRecordDTO{}, errs.NotFound("执行记录不存在")
		}
		return dto.ExecutionRecordDTO{}, err
	}
	manager := platform.HasPerm(actor.Role, platform.PermExecManage)
	if !manager && (rec.RecordedBy == nil || *rec.RecordedBy != actor.UserID) {
		return dto.ExecutionRecordDTO{}, errs.Forbidden("只能修改自己填报的执行记录")
	}
	var t platform.Task
	if err := s.DB.First(&t, rec.TaskID).Error; err != nil {
		return dto.ExecutionRecordDTO{}, errs.NotFound("关联任务不存在")
	}

	updates := map[string]any{"updated_at": time.Now(), "version": gorm.Expr("version + 1")}
	if req.BatchCode != nil {
		code, err := normalizeBatchCode(*req.BatchCode)
		if err != nil {
			return dto.ExecutionRecordDTO{}, err
		}
		if code == "" {
			return dto.ExecutionRecordDTO{}, errs.BadRequest("批次码不能为空")
		}
		if code != rec.BatchCode {
			var exists bool
			if err := s.DB.Raw(`SELECT EXISTS(SELECT 1 FROM execution_records
				WHERE batch_code = ? AND id <> ? AND deleted_at IS NULL)`, code, id).Scan(&exists).Error; err != nil {
				return dto.ExecutionRecordDTO{}, err
			}
			if exists {
				return dto.ExecutionRecordDTO{}, errs.Conflict("批次码已存在，请更换")
			}
			updates["batch_code"] = code
		}
	}
	if req.InputItems != nil {
		v, err := validateText("投入品", *req.InputItems, 200)
		if err != nil {
			return dto.ExecutionRecordDTO{}, err
		}
		updates["input_items"] = v
	}
	if req.Abnormal != nil {
		v, err := validateText("异常说明", *req.Abnormal, 500)
		if err != nil {
			return dto.ExecutionRecordDTO{}, err
		}
		updates["abnormal"] = v
	}
	if req.Photos != nil {
		photos, err := validatePhotos(s.DB, *req.Photos)
		if err != nil {
			return dto.ExecutionRecordDTO{}, err
		}
		updates["photos"] = gorm.Expr("?::jsonb", encodePhotos(photos))
	}
	if req.WorkDate != nil {
		d, err := resolveWorkDate(*req.WorkDate)
		if err != nil {
			return dto.ExecutionRecordDTO{}, err
		}
		updates["work_date"] = d
	}
	if req.QuantityKg != nil {
		q, err := validateQuantity(*req.QuantityKg)
		if err != nil {
			return dto.ExecutionRecordDTO{}, err
		}
		updates["quantity_kg"] = q
	}

	var actual *float64
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&platform.ExecutionRecord{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates)
		if res.Error != nil {
			if isUniqueViolation(res.Error) {
				return errs.Conflict("批次码已存在，请更换")
			}
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("执行记录不存在")
		}
		if t.PlanID != nil && t.TaskType == "采收" {
			v, err := syncPlanActual(tx, *t.PlanID)
			if err != nil {
				return err
			}
			actual = v
		}
		uid := actor.UserID
		platform.Audit(tx, &uid, "execution.update", "execution_record", fmt.Sprint(id), map[string]any{
			"task_id": rec.TaskID,
		})
		return nil
	})
	if err != nil {
		return dto.ExecutionRecordDTO{}, err
	}
	events := []sse.Event{{
		Topic: "task", Type: "task.execution.updated",
		Title: "执行记录已更新：" + t.Title, Body: "记录 #" + fmt.Sprint(id),
	}}
	if actual != nil {
		events = append(events, sse.Event{
			Topic: "warning", Type: "plan.harvest.actual",
			Title: "采收实际产量已回写：" + t.Title,
			Body:  fmt.Sprintf("计划行实际采收 %.1f kg，供应量按实际值优先计算", *actual),
		})
	}
	s.publish(events)
	return s.GetExecution(id)
}

// DeleteExecution 软删除执行记录（填报人本人或管理角色），并同步采收实际量。
func (s *Service) DeleteExecution(id int64, actor platform.Claims) error {
	var rec platform.ExecutionRecord
	if err := s.DB.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound("执行记录不存在")
		}
		return err
	}
	manager := platform.HasPerm(actor.Role, platform.PermExecManage)
	if !manager && (rec.RecordedBy == nil || *rec.RecordedBy != actor.UserID) {
		return errs.Forbidden("只能删除自己填报的执行记录")
	}
	var t platform.Task
	_ = s.DB.First(&t, rec.TaskID).Error
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		res := tx.Model(&platform.ExecutionRecord{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{
			"deleted_at": now, "updated_at": now, "version": gorm.Expr("version + 1"),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound("执行记录不存在")
		}
		if t.PlanID != nil && t.TaskType == "采收" {
			if _, err := syncPlanActual(tx, *t.PlanID); err != nil {
				return err
			}
		}
		uid := actor.UserID
		platform.Audit(tx, &uid, "execution.delete", "execution_record", fmt.Sprint(id), map[string]any{
			"task_id": rec.TaskID, "batch_code": rec.BatchCode,
		})
		return nil
	})
	if err != nil {
		return err
	}
	if t.ID > 0 {
		s.publish([]sse.Event{{
			Topic: "task", Type: "task.execution.deleted",
			Title: "执行记录已删除：" + t.Title, Body: "记录 #" + fmt.Sprint(id),
		}})
	}
	return nil
}
