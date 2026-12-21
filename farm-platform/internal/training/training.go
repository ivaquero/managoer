// Package training 对应 M9 知识与培训（P1）：制度/SOP 库、培训场次、签到与考试。
// 只做留痕与汇总，不替代现场培训和沟通；清退决策由管理者线下完成。
package training

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
	"farm-platform/pkg/validate"
)

type Service struct{ DB *gorm.DB }

const (
	SOPDraft     = "draft"
	SOPPublished = "published"

	AttendPresent = "present"
	AttendAbsent  = "absent"
)

type sopRow struct {
	ID          int64      `gorm:"column:id"`
	DocCode     string     `gorm:"column:doc_code"`
	Title       string     `gorm:"column:title"`
	Category    string     `gorm:"column:category"`
	DocVersion  string     `gorm:"column:doc_version"`
	Content     string     `gorm:"column:content"`
	Status      string     `gorm:"column:status"`
	EffectiveOn *time.Time `gorm:"column:effective_on"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
}

func (r sopRow) dto() dto.SOPDocumentDTO {
	return dto.SOPDocumentDTO{
		ID: r.ID, DocCode: r.DocCode, Title: r.Title, Category: r.Category,
		DocVersion: r.DocVersion, Content: r.Content, Status: r.Status,
		EffectiveOn: r.EffectiveOn, CreatedAt: r.CreatedAt,
	}
}

// SOPs 返回制度/SOP 文档列表。
func (s *Service) SOPs() ([]dto.SOPDocumentDTO, error) {
	rows := []sopRow{}
	if err := s.DB.Raw(`SELECT id, doc_code, title, category, doc_version, content, status, effective_on, created_at
		FROM sop_documents WHERE deleted_at IS NULL ORDER BY id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.SOPDocumentDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// CreateSOP 新建制度/SOP 文档，文档编码唯一。
func (s *Service) CreateSOP(req dto.CreateSOPDocumentRequest, actor platform.Claims) (dto.SOPDocumentDTO, error) {
	var out dto.SOPDocumentDTO
	code := strings.TrimSpace(req.DocCode)
	if err := validate.NotEmpty("文档编码", code); err != nil {
		return out, err
	}
	if err := validate.NotEmpty("文档标题", strings.TrimSpace(req.Title)); err != nil {
		return out, err
	}
	version := strings.TrimSpace(req.DocVersion)
	if version == "" {
		version = "v1"
	}
	var n int64
	if err := s.DB.Table("sop_documents").Where("doc_code = ? AND deleted_at IS NULL", code).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("文档编码已存在：" + code)
	}
	if err := s.DB.Exec(`INSERT INTO sop_documents (doc_code, title, category, doc_version, content, status, created_by)
		VALUES (?,?,?,?,?,?,?)`, code, req.Title, req.Category, version, req.Content, SOPDraft, actor.UserID).Error; err != nil {
		return out, err
	}
	return s.sopByCode(code)
}

// PublishSOP 发布制度/SOP，生效日取当前日期；重复发布返回 409。
func (s *Service) PublishSOP(id int64, actor platform.Claims) (dto.SOPDocumentDTO, error) {
	var out dto.SOPDocumentDTO
	var status string
	if err := s.DB.Raw(`SELECT status FROM sop_documents WHERE id=? AND deleted_at IS NULL`, id).Scan(&status).Error; err != nil {
		return out, err
	}
	if status == "" {
		return out, errs.NotFound("制度/SOP 文档不存在")
	}
	if status == SOPPublished {
		return out, errs.Conflict("文档已发布，不可重复发布")
	}
	if err := s.DB.Exec(`UPDATE sop_documents SET status=?, effective_on=CURRENT_DATE, version=version+1, updated_at=now() WHERE id=? AND deleted_at IS NULL`, SOPPublished, id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "training.sop.publish", "sop_document", strconv.FormatInt(id, 10), nil)
	out, err := s.sopByID(id)
	return out, err
}

func (s *Service) sopByCode(code string) (dto.SOPDocumentDTO, error) {
	var r sopRow
	if err := s.DB.Raw(`SELECT id, doc_code, title, category, doc_version, content, status, effective_on, created_at
		FROM sop_documents WHERE doc_code=? AND deleted_at IS NULL`, code).Scan(&r).Error; err != nil {
		return dto.SOPDocumentDTO{}, err
	}
	if r.ID == 0 {
		return dto.SOPDocumentDTO{}, errs.NotFound("制度/SOP 文档不存在")
	}
	return r.dto(), nil
}

func (s *Service) sopByID(id int64) (dto.SOPDocumentDTO, error) {
	var r sopRow
	if err := s.DB.Raw(`SELECT id, doc_code, title, category, doc_version, content, status, effective_on, created_at
		FROM sop_documents WHERE id=? AND deleted_at IS NULL`, id).Scan(&r).Error; err != nil {
		return dto.SOPDocumentDTO{}, err
	}
	if r.ID == 0 {
		return dto.SOPDocumentDTO{}, errs.NotFound("制度/SOP 文档不存在")
	}
	return r.dto(), nil
}

type sessionRow struct {
	ID          int64     `gorm:"column:id"`
	Title       string    `gorm:"column:title"`
	SOPID       *int64    `gorm:"column:sop_id"`
	SOPTitle    string    `gorm:"column:sop_title"`
	TrainerID   *int64    `gorm:"column:trainer_id"`
	TrainerName string    `gorm:"column:trainer_name"`
	TrainedOn   time.Time `gorm:"column:trained_on"`
	DurationMin int       `gorm:"column:duration_min"`
	Location    string    `gorm:"column:location"`
	PassScore   float64   `gorm:"column:pass_score"`
	Attendees   int       `gorm:"column:attendees"`
	Present     int       `gorm:"column:present"`
	Passed      int       `gorm:"column:passed"`
	AvgScore    *float64  `gorm:"column:avg_score"`
	Note        string    `gorm:"column:note"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (r sessionRow) dto() dto.TrainingSessionDTO {
	return dto.TrainingSessionDTO{
		ID: r.ID, Title: r.Title, SOPID: r.SOPID, SOPTitle: r.SOPTitle,
		TrainerID: r.TrainerID, TrainerName: r.TrainerName, TrainedOn: r.TrainedOn,
		DurationMin: r.DurationMin, Location: r.Location, PassScore: r.PassScore,
		Attendees: r.Attendees, Present: r.Present, Passed: r.Passed, AvgScore: r.AvgScore,
		Note: r.Note, CreatedAt: r.CreatedAt,
	}
}

const sessionSelect = `SELECT t.id, t.title, t.sop_id, COALESCE(s.title,'') AS sop_title,
	t.trainer_id, COALESCE(u.display_name,'') AS trainer_name, t.trained_on, t.duration_min,
	t.location, t.pass_score, t.note, t.created_at,
	COUNT(a.id) FILTER (WHERE a.deleted_at IS NULL)::int AS attendees,
	COUNT(a.id) FILTER (WHERE a.deleted_at IS NULL AND a.status='present')::int AS present,
	COUNT(a.id) FILTER (WHERE a.deleted_at IS NULL AND a.score IS NOT NULL AND a.score >= t.pass_score)::int AS passed,
	AVG(a.score) FILTER (WHERE a.deleted_at IS NULL AND a.score IS NOT NULL) AS avg_score
	FROM training_sessions t
	LEFT JOIN sop_documents s ON s.id=t.sop_id AND s.deleted_at IS NULL
	LEFT JOIN users u ON u.id=t.trainer_id
	LEFT JOIN training_attendances a ON a.session_id=t.id AND a.deleted_at IS NULL
	WHERE t.deleted_at IS NULL`

// Sessions 返回培训场次列表（含签到与成绩汇总）。
func (s *Service) Sessions() ([]dto.TrainingSessionDTO, error) {
	rows := []sessionRow{}
	err := s.DB.Raw(sessionSelect + ` GROUP BY t.id, s.title, u.display_name ORDER BY t.trained_on DESC, t.id DESC`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]dto.TrainingSessionDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// CreateSession 新建培训场次。
func (s *Service) CreateSession(req dto.CreateTrainingSessionRequest, actor platform.Claims) (dto.TrainingSessionDTO, error) {
	var out dto.TrainingSessionDTO
	if err := validate.NotEmpty("培训主题", strings.TrimSpace(req.Title)); err != nil {
		return out, err
	}
	if req.DurationMin < 0 {
		return out, errs.BadRequest("培训时长不能为负")
	}
	pass := req.PassScore
	if pass == 0 {
		pass = 60
	}
	if pass < 0 || pass > 100 {
		return out, errs.BadRequest("及格分需在 0-100 之间")
	}
	trained := time.Now()
	if req.TrainedOn != "" {
		if err := validate.Date("培训日期", req.TrainedOn); err != nil {
			return out, err
		}
		trained, _ = time.Parse("2006-01-02", req.TrainedOn)
	}
	if req.SOPID != nil {
		var n int64
		if err := s.DB.Table("sop_documents").Where("id=? AND deleted_at IS NULL", *req.SOPID).Count(&n).Error; err != nil {
			return out, err
		}
		if n == 0 {
			return out, errs.BadRequest("关联的制度/SOP 不存在")
		}
	}
	if req.TrainerID != nil {
		var n int64
		if err := s.DB.Table("users").Where("id=? AND active=true", *req.TrainerID).Count(&n).Error; err != nil {
			return out, err
		}
		if n == 0 {
			return out, errs.BadRequest("培训人不存在或未启用")
		}
	}
	if err := s.DB.Exec(`INSERT INTO training_sessions
		(title, sop_id, trainer_id, trained_on, duration_min, location, pass_score, note, created_by)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		req.Title, req.SOPID, req.TrainerID, trained, req.DurationMin, req.Location, pass, req.Note, actor.UserID).Error; err != nil {
		return out, err
	}
	var id int64
	if err := s.DB.Raw(`SELECT id FROM training_sessions WHERE title=? ORDER BY id DESC LIMIT 1`, req.Title).Scan(&id).Error; err != nil {
		return out, err
	}
	list, err := s.Sessions()
	if err != nil {
		return out, err
	}
	for _, v := range list {
		if v.ID == id {
			return v, nil
		}
	}
	return out, errs.Internal("培训场次创建后未找到")
}

// Attendances 返回培训签到记录；sessionID<=0 时返回全部。
func (s *Service) Attendances(sessionID int64) ([]dto.TrainingAttendanceDTO, error) {
	q := `SELECT a.id, a.session_id, t.title AS session_title, a.user_id, COALESCE(u.display_name,'') AS user_name,
		a.status, a.score, a.note, a.created_at
		FROM training_attendances a
		JOIN training_sessions t ON t.id=a.session_id
		LEFT JOIN users u ON u.id=a.user_id
		WHERE a.deleted_at IS NULL`
	args := []any{}
	if sessionID > 0 {
		q += ` AND a.session_id=?`
		args = append(args, sessionID)
	}
	q += ` ORDER BY a.created_at DESC, a.id DESC`
	out := []dto.TrainingAttendanceDTO{}
	if err := s.DB.Raw(q, args...).Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// RecordAttendance 登记签到与考试成绩；同场次同一人重复登记返回 409。
func (s *Service) RecordAttendance(sessionID int64, req dto.CreateTrainingAttendanceRequest, actor platform.Claims) (dto.TrainingAttendanceDTO, error) {
	var out dto.TrainingAttendanceDTO
	var n int64
	if err := s.DB.Table("training_sessions").Where("id=? AND deleted_at IS NULL", sessionID).Count(&n).Error; err != nil {
		return out, err
	}
	if n == 0 {
		return out, errs.NotFound("培训场次不存在")
	}
	if err := s.DB.Table("users").Where("id=? AND active=true", req.UserID).Count(&n).Error; err != nil {
		return out, err
	}
	if n == 0 {
		return out, errs.BadRequest("参训人员不存在或未启用")
	}
	status := req.Status
	if status == "" {
		status = AttendPresent
	}
	if err := validate.OneOf("签到状态", status, AttendPresent, AttendAbsent); err != nil {
		return out, err
	}
	if req.Score != nil && (*req.Score < 0 || *req.Score > 100) {
		return out, errs.BadRequest("成绩需在 0-100 之间")
	}
	if err := s.DB.Table("training_attendances").Where("session_id=? AND user_id=? AND deleted_at IS NULL", sessionID, req.UserID).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("该人员在此场次已有签到记录")
	}
	if err := s.DB.Exec(`INSERT INTO training_attendances (session_id, user_id, status, score, note, created_by)
		VALUES (?,?,?,?,?,?)`, sessionID, req.UserID, status, req.Score, req.Note, actor.UserID).Error; err != nil {
		return out, err
	}
	var id int64
	if err := s.DB.Raw(`SELECT id FROM training_attendances WHERE session_id=? AND user_id=? ORDER BY id DESC LIMIT 1`, sessionID, req.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "training.attendance.create", "training_attendance", strconv.FormatInt(id, 10),
		map[string]any{"session_id": sessionID, "user_id": req.UserID, "status": status})
	list, err := s.Attendances(sessionID)
	if err != nil {
		return out, err
	}
	for _, v := range list {
		if v.ID == id {
			return v, nil
		}
	}
	return out, errs.Internal("签到记录创建后未找到")
}

// Stats 返回培训汇总：文档数/已发布/场次数/参训人次/出勤率/成绩通过率。
func (s *Service) Stats() (dto.TrainingStats, error) {
	var out dto.TrainingStats
	if err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL)::int AS sop_count,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND status='published')::int AS published_sop
		FROM sop_documents`).Scan(&out).Error; err != nil {
		return out, err
	}
	if err := s.DB.Raw(`SELECT COUNT(*) FILTER (WHERE deleted_at IS NULL)::int FROM training_sessions`).Scan(&out.SessionCount).Error; err != nil {
		return out, err
	}
	var st struct {
		Total   int64 `gorm:"column:total"`
		Present int64 `gorm:"column:present"`
		Scored  int64 `gorm:"column:scored"`
		Passed  int64 `gorm:"column:passed"`
	}
	if err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE a.deleted_at IS NULL) AS total,
		COUNT(*) FILTER (WHERE a.deleted_at IS NULL AND a.status='present') AS present,
		COUNT(*) FILTER (WHERE a.deleted_at IS NULL AND a.score IS NOT NULL) AS scored,
		COUNT(*) FILTER (WHERE a.deleted_at IS NULL AND a.score IS NOT NULL AND a.score >= t.pass_score) AS passed
		FROM training_attendances a JOIN training_sessions t ON t.id=a.session_id`).Scan(&st).Error; err != nil {
		return out, err
	}
	out.Attendees = int(st.Total)
	if st.Total > 0 {
		rate := float64(st.Present) / float64(st.Total)
		out.PresentRate = &rate
	}
	if st.Scored > 0 {
		rate := float64(st.Passed) / float64(st.Scored)
		out.PassRate = &rate
	}
	return out, nil
}

// RegisterRoutes 注册 M9 培训路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}

	rg.GET("/training/sop", platform.RequirePerm(platform.PermTrainingView), func(c *gin.Context) {
		list, err := svc.SOPs()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/training/sop", platform.RequirePerm(platform.PermTrainingManage), func(c *gin.Context) {
		var req dto.CreateSOPDocumentRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateSOP(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/training/sop/:id/publish", platform.RequirePerm(platform.PermTrainingManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("文档 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.PublishSOP(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/training/sessions", platform.RequirePerm(platform.PermTrainingView), func(c *gin.Context) {
		list, err := svc.Sessions()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/training/sessions", platform.RequirePerm(platform.PermTrainingManage), func(c *gin.Context) {
		var req dto.CreateTrainingSessionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateSession(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/training/attendances", platform.RequirePerm(platform.PermTrainingView), func(c *gin.Context) {
		id, _ := strconv.ParseInt(c.Query("session_id"), 10, 64)
		list, err := svc.Attendances(id)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/training/sessions/:id/attendances", platform.RequirePerm(platform.PermTrainingManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("场次 ID 不合法"))
			return
		}
		var req dto.CreateTrainingAttendanceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.RecordAttendance(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/training/stats", platform.RequirePerm(platform.PermTrainingView), func(c *gin.Context) {
		out, err := svc.Stats()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
