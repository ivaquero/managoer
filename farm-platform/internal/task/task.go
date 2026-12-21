// Package task 对应 M3 农事执行：任务单列表、创建、状态流转、逾期判定与事件推送；
// 执行记录（批次码、投入品、拍照、异常、执行日期与数量）见 execution.go。
package task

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

// TaskTypes 是任务表单允许的任务类型。
var TaskTypes = []string{"育苗", "定植", "田管", "采收", "检查", "其他"}

// TaskStatuses 是任务状态可取值。
var TaskStatuses = []string{"pending", "in_progress", "done"}

type Service struct {
	DB  *gorm.DB
	Hub *sse.Hub
}

type taskRow struct {
	ID                int64      `gorm:"column:id"`
	PlanID            *int64     `gorm:"column:plan_id"`
	Title             string     `gorm:"column:title"`
	TaskType          string     `gorm:"column:task_type"`
	AssigneeID        int64      `gorm:"column:assignee_id"`
	AssigneeName      string     `gorm:"column:assignee_name"`
	CheckerID         *int64     `gorm:"column:checker_id"`
	CheckerName       string     `gorm:"column:checker_name"`
	DueDate           string     `gorm:"column:due_date"`
	Status            string     `gorm:"column:status"`
	DoneLate          bool       `gorm:"column:done_late"`
	PastDue           bool       `gorm:"column:past_due"`
	CompletedAt       *time.Time `gorm:"column:completed_at"`
	Note              string     `gorm:"column:note"`
	ExecutionCount    int        `gorm:"column:execution_count"`
	LastExecutionDate string     `gorm:"column:last_execution_date"`
	ExecutedKg        float64    `gorm:"column:executed_kg"`
	CreatedAt         time.Time  `gorm:"column:created_at"`
}

const taskSelect = `SELECT t.id, t.plan_id, t.title, t.task_type, t.assignee_id,
	COALESCE(au.display_name, '') AS assignee_name,
	t.checker_id, COALESCE(cu.display_name, '') AS checker_name,
	to_char(t.due_date, 'YYYY-MM-DD') AS due_date, t.status,
	(t.status = 'done' AND t.completed_at IS NOT NULL AND t.completed_at::date > t.due_date) AS done_late,
	(t.status IN ('pending','in_progress') AND t.due_date < CURRENT_DATE) AS past_due,
	t.completed_at, t.note,
	(SELECT COUNT(*) FROM execution_records er WHERE er.task_id = t.id AND er.deleted_at IS NULL) AS execution_count,
	COALESCE((SELECT to_char(MAX(er.work_date), 'YYYY-MM-DD') FROM execution_records er
		WHERE er.task_id = t.id AND er.deleted_at IS NULL), '') AS last_execution_date,
	COALESCE((SELECT SUM(er.quantity_kg) FROM execution_records er
		WHERE er.task_id = t.id AND er.deleted_at IS NULL), 0) AS executed_kg,
	t.created_at
	FROM tasks t
	LEFT JOIN users au ON au.id = t.assignee_id
	LEFT JOIN users cu ON cu.id = t.checker_id
	WHERE t.deleted_at IS NULL`

func toDTO(r taskRow) dto.TaskDTO {
	return dto.TaskDTO{
		ID: r.ID, PlanID: r.PlanID, Title: r.Title, TaskType: r.TaskType,
		AssigneeID: r.AssigneeID, AssigneeName: r.AssigneeName,
		CheckerID: r.CheckerID, CheckerName: r.CheckerName,
		DueDate: r.DueDate, Status: r.Status, Overdue: r.DoneLate || r.PastDue,
		CompletedAt: r.CompletedAt, Note: r.Note,
		ExecutionCount: r.ExecutionCount, LastExecutionDate: r.LastExecutionDate, ExecutedKg: r.ExecutedKg,
		CreatedAt: r.CreatedAt,
	}
}

// List 返回任务列表；week 非空时只返回该 ISO 周内到期的任务。
// 普通员工（employee）只能看到指派给自己的任务。
func (s *Service) List(week string, actor platform.Claims) ([]dto.TaskDTO, error) {
	rows := make([]taskRow, 0)
	q := taskSelect
	args := make([]any, 0, 3)
	if actor.Role == platform.RoleEmployee {
		q += ` AND t.assignee_id = ?`
		args = append(args, actor.UserID)
	}
	if week == "" {
		q += ` ORDER BY t.due_date DESC, t.id DESC`
	} else {
		start, end, err := platform.WeekRange(week)
		if err != nil {
			return nil, errs.BadRequest(err.Error())
		}
		q += ` AND t.due_date >= ? AND t.due_date < ? ORDER BY t.due_date DESC, t.id DESC`
		args = append(args, start, end)
	}
	if err := s.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.TaskDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDTO(r))
	}
	return out, nil
}

// Create 校验并创建任务单，写审计并推送 task 主题 SSE 事件。
func (s *Service) Create(req dto.CreateTaskRequest, actor platform.Claims) (dto.TaskDTO, error) {
	req.Title = strings.TrimSpace(req.Title)
	if err := validate.NotEmpty("任务标题", req.Title); err != nil {
		return dto.TaskDTO{}, err
	}
	if len([]rune(req.Title)) > 120 {
		return dto.TaskDTO{}, errs.BadRequest("任务标题不能超过 120 字")
	}
	if err := validate.OneOf("任务类型", req.TaskType, TaskTypes...); err != nil {
		return dto.TaskDTO{}, err
	}
	if req.AssigneeID <= 0 {
		return dto.TaskDTO{}, errs.BadRequest("请选择责任人")
	}
	if err := validate.Date("截止日期", req.DueDate); err != nil {
		return dto.TaskDTO{}, err
	}
	due, _ := time.ParseInLocation("2006-01-02", req.DueDate, time.Local)

	var assignee platform.User
	if err := s.DB.Where("id = ? AND active = TRUE", req.AssigneeID).First(&assignee).Error; err != nil {
		return dto.TaskDTO{}, errs.BadRequest("责任人不存在或已停用")
	}
	if req.CheckerID != nil && *req.CheckerID > 0 {
		var checker platform.User
		if err := s.DB.First(&checker, *req.CheckerID).Error; err != nil {
			return dto.TaskDTO{}, errs.BadRequest("检查人不存在")
		}
	} else {
		req.CheckerID = nil
	}
	if req.PlanID != nil {
		if *req.PlanID <= 0 {
			req.PlanID = nil
		} else {
			var n int64
			if err := s.DB.Table("planting_plans").Where("id = ? AND deleted_at IS NULL", *req.PlanID).Count(&n).Error; err != nil {
				return dto.TaskDTO{}, err
			}
			if n == 0 {
				return dto.TaskDTO{}, errs.BadRequest("关联的种植计划不存在")
			}
		}
	}

	t := platform.Task{
		PlanID: req.PlanID, Title: req.Title, TaskType: req.TaskType,
		AssigneeID: req.AssigneeID, CheckerID: req.CheckerID,
		DueDate: due, Status: "pending", Note: strings.TrimSpace(req.Note),
	}
	if err := s.DB.Create(&t).Error; err != nil {
		return dto.TaskDTO{}, fmt.Errorf("create task: %w", err)
	}
	uid := actor.UserID
	platform.Audit(s.DB, &uid, "task.create", "task", fmt.Sprint(t.ID),
		map[string]any{"title": t.Title, "assignee_id": t.AssigneeID, "due_date": req.DueDate})

	if s.Hub != nil {
		s.Hub.Publish(sse.Event{
			Topic: "task", Type: "task.created",
			Title: "新任务：" + t.Title,
			Body:  "责任人 " + assignee.DisplayName + " · 截止 " + req.DueDate,
		})
	}
	return s.GetByID(t.ID)
}

// GetByID 重新读取任务详情（含姓名、逾期标记与执行记录聚合）。
func (s *Service) GetByID(id int64) (dto.TaskDTO, error) {
	var r taskRow
	if err := s.DB.Raw(taskSelect+` AND t.id = ?`, id).Scan(&r).Error; err != nil {
		return dto.TaskDTO{}, err
	}
	if r.ID == 0 {
		return dto.TaskDTO{}, errs.NotFound("任务不存在")
	}
	return toDTO(r), nil
}

// canOperate 判断当前用户能否操作任务：具备 exec:manage 的管理角色可操作任意任务，
// 其余角色只能操作指派给自己的任务。
func canOperate(actor platform.Claims, assigneeID int64) bool {
	if platform.HasPerm(actor.Role, platform.PermExecManage) {
		return true
	}
	return actor.UserID == assigneeID
}

// SetStatus 执行任务状态流转：pending → in_progress（开始执行）→ done（完成）。
// 已完成任务仅管理角色（exec:manage）可重新打开为 in_progress。
// 采收任务完成时按执行记录合计同步计划行实际采收量。
func (s *Service) SetStatus(id int64, req dto.TaskStatusRequest, actor platform.Claims) (dto.TaskDTO, error) {
	req.Status = strings.TrimSpace(req.Status)
	if err := validate.OneOf("任务状态", req.Status, TaskStatuses...); err != nil {
		return dto.TaskDTO{}, err
	}
	if req.Status == "pending" {
		return dto.TaskDTO{}, errs.Conflict("任务不支持退回到待处理状态")
	}
	var t platform.Task
	if err := s.DB.First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.TaskDTO{}, errs.NotFound("任务不存在")
		}
		return dto.TaskDTO{}, err
	}
	if !canOperate(actor, t.AssigneeID) {
		return dto.TaskDTO{}, errs.Forbidden("只能操作指派给自己的任务")
	}
	manager := platform.HasPerm(actor.Role, platform.PermExecManage)
	if t.Status == req.Status {
		return s.GetByID(id)
	}
	switch {
	case t.Status == "pending" && req.Status == "in_progress":
	case t.Status == "pending" && req.Status == "done":
	case t.Status == "in_progress" && req.Status == "done":
	case t.Status == "done" && req.Status == "in_progress":
		if !manager {
			return dto.TaskDTO{}, errs.Forbidden("仅生产主管或场长可重新打开已完成任务")
		}
	default:
		return dto.TaskDTO{}, errs.Conflict(fmt.Sprintf("任务状态不能从 %s 变更为 %s", t.Status, req.Status))
	}

	var events []sse.Event
	var actual *float64
	var assigneeName string
	_ = s.DB.Raw(`SELECT COALESCE(display_name,'') FROM users WHERE id = ?`, t.AssigneeID).Scan(&assigneeName).Error
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		updates := map[string]any{"status": req.Status, "updated_at": now, "version": gorm.Expr("version + 1")}
		if req.Status == "done" {
			updates["completed_at"] = now
		} else {
			updates["completed_at"] = nil
		}
		res := tx.Model(&platform.Task{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if t.PlanID != nil && t.TaskType == "采收" {
			v, err := syncPlanActual(tx, *t.PlanID)
			if err != nil {
				return err
			}
			actual = v
		}
		uid := actor.UserID
		platform.Audit(tx, &uid, "task.status", "task", fmt.Sprint(id),
			map[string]any{"from": t.Status, "to": req.Status, "title": t.Title})
		if req.Status == "done" {
			title := "任务完成：" + t.Title
			body := "责任人 " + assigneeName
			if actual != nil {
				body += fmt.Sprintf(" · 实际采收回写 %.1f kg", *actual)
			}
			events = append(events, sse.Event{Topic: "task", Type: "task.completed", Title: title, Body: body})
			if actual != nil {
				events = append(events, sse.Event{
					Topic: "warning", Type: "plan.harvest.actual",
					Title: "采收实际产量已回写：" + t.Title,
					Body:  fmt.Sprintf("计划行实际采收 %.1f kg，供应量按实际值优先计算", *actual),
				})
			}
		} else {
			body := "责任人 " + assigneeName
			if t.Status == "done" {
				body += " · 由 " + actor.Username + " 重新打开"
			}
			events = append(events, sse.Event{Topic: "task", Type: "task.status", Title: "任务开始：" + t.Title, Body: body})
		}
		return nil
	})
	if err != nil {
		return dto.TaskDTO{}, err
	}
	if s.Hub != nil {
		for _, ev := range events {
			s.Hub.Publish(ev)
		}
	}
	return s.GetByID(id)
}

// RegisterRoutes 注册 M3 任务与执行路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, hub *sse.Hub) {
	svc := &Service{DB: db, Hub: hub}
	rg.GET("/tasks", platform.RequirePerm(platform.PermTaskView), func(c *gin.Context) {
		actor, _ := platform.CurrentUser(c)
		list, err := svc.List(c.Query("week"), actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/tasks", platform.RequirePerm(platform.PermTaskCreate), func(c *gin.Context) {
		var req dto.CreateTaskRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		created, err := svc.Create(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(201, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: created})
	})
	rg.PATCH("/tasks/:id/status", platform.RequirePerm(platform.PermTaskExecute), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("任务 ID 不合法"))
			return
		}
		var req dto.TaskStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.SetStatus(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})

	rg.GET("/executions", platform.RequirePerm(platform.PermExecView), func(c *gin.Context) {
		actor, _ := platform.CurrentUser(c)
		var taskID int64
		if raw := strings.TrimSpace(c.Query("task_id")); raw != "" {
			id, ok := parseID(raw)
			if !ok {
				platform.Fail(c, errs.BadRequest("任务 ID 不合法"))
				return
			}
			taskID = id
		}
		list, err := svc.ListExecutions(ExecFilter{
			TaskID: taskID, Week: strings.TrimSpace(c.Query("week")),
			From: strings.TrimSpace(c.Query("from")), To: strings.TrimSpace(c.Query("to")),
		}, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/tasks/:id/executions", platform.RequirePerm(platform.PermExecCreate), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("任务 ID 不合法"))
			return
		}
		var req dto.CreateExecutionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		created, err := svc.CreateExecution(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(201, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: created})
	})
	rg.PATCH("/executions/:id", platform.RequirePerm(platform.PermExecCreate), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("执行记录 ID 不合法"))
			return
		}
		var req dto.UpdateExecutionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		updated, err := svc.UpdateExecution(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, updated)
	})
	rg.DELETE("/executions/:id", platform.RequirePerm(platform.PermExecCreate), func(c *gin.Context) {
		id, ok := parseID(c.Param("id"))
		if !ok {
			platform.Fail(c, errs.BadRequest("执行记录 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		if err := svc.DeleteExecution(id, actor); err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, gin.H{"id": id, "deleted": true})
	})
}
