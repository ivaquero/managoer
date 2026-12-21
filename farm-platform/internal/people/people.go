// Package people 对应 M10 人员与纪律（P1）：岗位职责与 A/B 角、交接清单、书面警告、改进期与证据链。
// 只做留痕与汇总，不自动清退、停岗或奖惩；相关处置须由管理者按线下合法程序作出。
package people

import (
	"encoding/json"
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
	HandoverPending   = "pending"
	HandoverConfirmed = "confirmed"

	LevelVerbal  = "verbal"
	LevelWritten = "written"

	WarningIssued       = "issued"
	WarningAcknowledged = "acknowledged"

	ImprovementOngoing = "ongoing"
	ImprovementPassed  = "passed"
	ImprovementFailed  = "failed"

	maxEvidence = 9
)

// ===== 证据链编解码 =====

// validateEvidence 规整证据链条目（去空去重、单条不超过 200 字、最多 9 条）。
// 条目可为文字说明或已上传照片地址，二者在同一证据链中按顺序留痕。
func validateEvidence(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		if len([]rune(v)) > 200 {
			return nil, errs.BadRequest("证据条目不能超过 200 字")
		}
		seen[v] = true
		out = append(out, v)
		if len(out) > maxEvidence {
			return nil, errs.BadRequest("证据链最多 9 条")
		}
	}
	return out, nil
}

func encodeEvidence(in []string) string {
	if in == nil {
		in = []string{}
	}
	b, err := json.Marshal(in)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeEvidence(raw string) []string {
	out := make([]string, 0)
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// ===== 岗位职责与 A/B 角 =====

type dutyRow struct {
	ID             int64      `gorm:"column:id"`
	UserID         int64      `gorm:"column:user_id"`
	UserName       string     `gorm:"column:user_name"`
	Post           string     `gorm:"column:post"`
	Duty           string     `gorm:"column:duty"`
	BackupUserID   *int64     `gorm:"column:backup_user_id"`
	BackupUserName string     `gorm:"column:backup_user_name"`
	EffectiveOn    *time.Time `gorm:"column:effective_on"`
	Note           string     `gorm:"column:note"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
}

func (r dutyRow) dto() dto.StaffDutyDTO {
	return dto.StaffDutyDTO{
		ID: r.ID, UserID: r.UserID, UserName: r.UserName, Post: r.Post, Duty: r.Duty,
		BackupUserID: r.BackupUserID, BackupUserName: r.BackupUserName,
		EffectiveOn: r.EffectiveOn, Note: r.Note, CreatedAt: r.CreatedAt,
	}
}

const dutySelect = `SELECT d.id, d.user_id, COALESCE(u.display_name,'') AS user_name, d.post, d.duty,
	d.backup_user_id, COALESCE(b.display_name,'') AS backup_user_name,
	d.effective_on, d.note, d.created_at
	FROM staff_duties d
	LEFT JOIN users u ON u.id = d.user_id
	LEFT JOIN users b ON b.id = d.backup_user_id
	WHERE d.deleted_at IS NULL`

// Duties 返回岗位职责与 A/B 角列表。
func (s *Service) Duties() ([]dto.StaffDutyDTO, error) {
	rows := []dutyRow{}
	if err := s.DB.Raw(dutySelect + ` ORDER BY d.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.StaffDutyDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// CreateDuty 新建岗位职责：A 角为 user_id，B 角 backup_user_id 可留空；同一人同岗位重复登记返回 409。
func (s *Service) CreateDuty(req dto.CreateStaffDutyRequest, actor platform.Claims) (dto.StaffDutyDTO, error) {
	var out dto.StaffDutyDTO
	post := strings.TrimSpace(req.Post)
	if err := validate.NotEmpty("岗位", post); err != nil {
		return out, err
	}
	if err := s.requireActiveUser(req.UserID); err != nil {
		return out, err
	}
	if req.BackupUserID != nil {
		if *req.BackupUserID == req.UserID {
			return out, errs.BadRequest("A 角与 B 角不能为同一人")
		}
		if err := s.requireActiveUser(*req.BackupUserID); err != nil {
			return out, err
		}
	}
	var n int64
	if err := s.DB.Table("staff_duties").Where("user_id=? AND post=? AND deleted_at IS NULL", req.UserID, post).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("该人员的岗位职责已存在：" + post)
	}
	effective := time.Now()
	if req.EffectiveOn != "" {
		if err := validate.Date("生效日", req.EffectiveOn); err != nil {
			return out, err
		}
		effective, _ = time.Parse("2006-01-02", req.EffectiveOn)
	}
	var id int64
	if err := s.DB.Raw(`INSERT INTO staff_duties (user_id, post, duty, backup_user_id, effective_on, note, created_by)
		VALUES (?,?,?,?,?,?,?) RETURNING id`,
		req.UserID, post, strings.TrimSpace(req.Duty), req.BackupUserID, effective, strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.duty.create", "staff_duty", strconv.FormatInt(id, 10),
		map[string]any{"user_id": req.UserID, "post": post, "has_backup": req.BackupUserID != nil})
	return s.dutyByID(id)
}

func (s *Service) dutyByID(id int64) (dto.StaffDutyDTO, error) {
	var r dutyRow
	if err := s.DB.Raw(dutySelect+` AND d.id=?`, id).Scan(&r).Error; err != nil {
		return dto.StaffDutyDTO{}, err
	}
	if r.ID == 0 {
		return dto.StaffDutyDTO{}, errs.NotFound("岗位职责不存在")
	}
	return r.dto(), nil
}

// ===== 交接清单 =====

type handoverRow struct {
	ID           int64      `gorm:"column:id"`
	Title        string     `gorm:"column:title"`
	FromUserID   int64      `gorm:"column:from_user_id"`
	FromUserName string     `gorm:"column:from_user_name"`
	ToUserID     int64      `gorm:"column:to_user_id"`
	ToUserName   string     `gorm:"column:to_user_name"`
	HandoverOn   time.Time  `gorm:"column:handover_on"`
	Items        string     `gorm:"column:items"`
	Status       string     `gorm:"column:status"`
	ConfirmedAt  *time.Time `gorm:"column:confirmed_at"`
	Note         string     `gorm:"column:note"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
}

func (r handoverRow) dto() dto.StaffHandoverDTO {
	return dto.StaffHandoverDTO{
		ID: r.ID, Title: r.Title, FromUserID: r.FromUserID, FromUserName: r.FromUserName,
		ToUserID: r.ToUserID, ToUserName: r.ToUserName, HandoverOn: r.HandoverOn,
		Items: r.Items, Status: r.Status, ConfirmedAt: r.ConfirmedAt, Note: r.Note, CreatedAt: r.CreatedAt,
	}
}

const handoverSelect = `SELECT h.id, h.title, h.from_user_id, COALESCE(f.display_name,'') AS from_user_name,
	h.to_user_id, COALESCE(t.display_name,'') AS to_user_name, h.handover_on, h.items, h.status,
	h.confirmed_at, h.note, h.created_at
	FROM staff_handovers h
	LEFT JOIN users f ON f.id = h.from_user_id
	LEFT JOIN users t ON t.id = h.to_user_id
	WHERE h.deleted_at IS NULL`

// Handovers 返回交接清单列表。
func (s *Service) Handovers() ([]dto.StaffHandoverDTO, error) {
	rows := []handoverRow{}
	if err := s.DB.Raw(handoverSelect + ` ORDER BY h.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.StaffHandoverDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// CreateHandover 新建交接清单（初始 pending）；交出人与接收人须为不同启用用户。
func (s *Service) CreateHandover(req dto.CreateStaffHandoverRequest, actor platform.Claims) (dto.StaffHandoverDTO, error) {
	var out dto.StaffHandoverDTO
	title := strings.TrimSpace(req.Title)
	if err := validate.NotEmpty("交接标题", title); err != nil {
		return out, err
	}
	if req.FromUserID == req.ToUserID {
		return out, errs.BadRequest("交出人与接收人不能为同一人")
	}
	if err := s.requireActiveUser(req.FromUserID); err != nil {
		return out, err
	}
	if err := s.requireActiveUser(req.ToUserID); err != nil {
		return out, err
	}
	on := time.Now()
	if req.HandoverOn != "" {
		if err := validate.Date("交接日期", req.HandoverOn); err != nil {
			return out, err
		}
		on, _ = time.Parse("2006-01-02", req.HandoverOn)
	}
	var id int64
	if err := s.DB.Raw(`INSERT INTO staff_handovers (title, from_user_id, to_user_id, handover_on, items, status, note, created_by)
		VALUES (?,?,?,?,?,?,?,?) RETURNING id`,
		title, req.FromUserID, req.ToUserID, on, strings.TrimSpace(req.Items), HandoverPending,
		strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.handover.create", "staff_handover", strconv.FormatInt(id, 10),
		map[string]any{"from_user_id": req.FromUserID, "to_user_id": req.ToUserID})
	return s.handoverByID(id)
}

// ConfirmHandover 确认交接：pending → confirmed；重复确认返回 409。
func (s *Service) ConfirmHandover(id int64, actor platform.Claims) (dto.StaffHandoverDTO, error) {
	var out dto.StaffHandoverDTO
	var status string
	if err := s.DB.Raw(`SELECT status FROM staff_handovers WHERE id=? AND deleted_at IS NULL`, id).Scan(&status).Error; err != nil {
		return out, err
	}
	if status == "" {
		return out, errs.NotFound("交接清单不存在")
	}
	if status == HandoverConfirmed {
		return out, errs.Conflict("交接清单已确认，不可重复确认")
	}
	if err := s.DB.Exec(`UPDATE staff_handovers SET status=?, confirmed_at=now(), version=version+1, updated_at=now()
		WHERE id=? AND deleted_at IS NULL`, HandoverConfirmed, id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.handover.confirm", "staff_handover", strconv.FormatInt(id, 10), nil)
	return s.handoverByID(id)
}

func (s *Service) handoverByID(id int64) (dto.StaffHandoverDTO, error) {
	var r handoverRow
	if err := s.DB.Raw(handoverSelect+` AND h.id=?`, id).Scan(&r).Error; err != nil {
		return dto.StaffHandoverDTO{}, err
	}
	if r.ID == 0 {
		return dto.StaffHandoverDTO{}, errs.NotFound("交接清单不存在")
	}
	return r.dto(), nil
}

// ===== 警告与证据链 =====

type warningRow struct {
	ID             int64      `gorm:"column:id"`
	WarningNo      string     `gorm:"column:warning_no"`
	UserID         int64      `gorm:"column:user_id"`
	UserName       string     `gorm:"column:user_name"`
	Level          string     `gorm:"column:level"`
	Reason         string     `gorm:"column:reason"`
	OccurredOn     time.Time  `gorm:"column:occurred_on"`
	Evidence       string     `gorm:"column:evidence"`
	Status         string     `gorm:"column:status"`
	AcknowledgedAt *time.Time `gorm:"column:acknowledged_at"`
	Note           string     `gorm:"column:note"`
	IssuedBy       *int64     `gorm:"column:issued_by"`
	IssuerName     string     `gorm:"column:issuer_name"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
}

func (r warningRow) dto() dto.DisciplineWarningDTO {
	return dto.DisciplineWarningDTO{
		ID: r.ID, WarningNo: r.WarningNo, UserID: r.UserID, UserName: r.UserName,
		Level: r.Level, Reason: r.Reason, OccurredOn: r.OccurredOn, Evidence: decodeEvidence(r.Evidence),
		Status: r.Status, AcknowledgedAt: r.AcknowledgedAt, Note: r.Note,
		IssuedBy: r.IssuedBy, IssuerName: r.IssuerName, CreatedAt: r.CreatedAt,
	}
}

const warningSelect = `SELECT w.id, w.warning_no, w.user_id, COALESCE(u.display_name,'') AS user_name,
	w.level, w.reason, w.occurred_on, w.evidence::text AS evidence, w.status, w.acknowledged_at,
	w.note, w.issued_by, COALESCE(i.display_name,'') AS issuer_name, w.created_at
	FROM discipline_warnings w
	LEFT JOIN users u ON u.id = w.user_id
	LEFT JOIN users i ON i.id = w.issued_by
	WHERE w.deleted_at IS NULL`

// Warnings 返回警告留痕列表（含证据链）。
func (s *Service) Warnings() ([]dto.DisciplineWarningDTO, error) {
	rows := []warningRow{}
	if err := s.DB.Raw(warningSelect + ` ORDER BY w.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.DisciplineWarningDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// CreateWarning 新建警告留痕（issued）；警告编号唯一，重复返回 409。
func (s *Service) CreateWarning(req dto.CreateDisciplineWarningRequest, actor platform.Claims) (dto.DisciplineWarningDTO, error) {
	var out dto.DisciplineWarningDTO
	no := strings.TrimSpace(req.WarningNo)
	if err := validate.NotEmpty("警告编号", no); err != nil {
		return out, err
	}
	reason := strings.TrimSpace(req.Reason)
	if err := validate.NotEmpty("警告事由", reason); err != nil {
		return out, err
	}
	if err := s.requireActiveUser(req.UserID); err != nil {
		return out, err
	}
	level := req.Level
	if level == "" {
		level = LevelWritten
	}
	if err := validate.OneOf("警告级别", level, LevelVerbal, LevelWritten); err != nil {
		return out, err
	}
	evidence, err := validateEvidence(req.Evidence)
	if err != nil {
		return out, err
	}
	occurred := time.Now()
	if req.OccurredOn != "" {
		if err := validate.Date("事发日期", req.OccurredOn); err != nil {
			return out, err
		}
		occurred, _ = time.Parse("2006-01-02", req.OccurredOn)
	}
	var n int64
	if err := s.DB.Table("discipline_warnings").Where("warning_no=? AND deleted_at IS NULL", no).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("警告编号已存在：" + no)
	}
	var id int64
	if err := s.DB.Raw(`INSERT INTO discipline_warnings (warning_no, user_id, level, reason, occurred_on, evidence, status, note, issued_by)
		VALUES (?,?,?,?,?,CAST(? AS jsonb),?,?,?) RETURNING id`,
		no, req.UserID, level, reason, occurred, encodeEvidence(evidence), WarningIssued,
		strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.warning.create", "discipline_warning", strconv.FormatInt(id, 10),
		map[string]any{"user_id": req.UserID, "level": level, "warning_no": no})
	return s.warningByID(id)
}

// AcknowledgeWarning 记录当事人已知悉：issued → acknowledged；重复确认返回 409。
func (s *Service) AcknowledgeWarning(id int64, actor platform.Claims) (dto.DisciplineWarningDTO, error) {
	var out dto.DisciplineWarningDTO
	var status string
	if err := s.DB.Raw(`SELECT status FROM discipline_warnings WHERE id=? AND deleted_at IS NULL`, id).Scan(&status).Error; err != nil {
		return out, err
	}
	if status == "" {
		return out, errs.NotFound("警告记录不存在")
	}
	if status == WarningAcknowledged {
		return out, errs.Conflict("警告已确认知悉，不可重复确认")
	}
	if err := s.DB.Exec(`UPDATE discipline_warnings SET status=?, acknowledged_at=now(), version=version+1, updated_at=now()
		WHERE id=? AND deleted_at IS NULL`, WarningAcknowledged, id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.warning.acknowledge", "discipline_warning", strconv.FormatInt(id, 10), nil)
	return s.warningByID(id)
}

func (s *Service) warningByID(id int64) (dto.DisciplineWarningDTO, error) {
	var r warningRow
	if err := s.DB.Raw(warningSelect+` AND w.id=?`, id).Scan(&r).Error; err != nil {
		return dto.DisciplineWarningDTO{}, err
	}
	if r.ID == 0 {
		return dto.DisciplineWarningDTO{}, errs.NotFound("警告记录不存在")
	}
	return r.dto(), nil
}

// ===== 改进期 =====

type improvementRow struct {
	ID         int64      `gorm:"column:id"`
	WarningID  int64      `gorm:"column:warning_id"`
	WarningNo  string     `gorm:"column:warning_no"`
	UserID     int64      `gorm:"column:user_id"`
	UserName   string     `gorm:"column:user_name"`
	Goal       string     `gorm:"column:goal"`
	StartOn    time.Time  `gorm:"column:start_on"`
	EndOn      time.Time  `gorm:"column:end_on"`
	Result     string     `gorm:"column:result"`
	ReviewedAt *time.Time `gorm:"column:reviewed_at"`
	ReviewNote string     `gorm:"column:review_note"`
	Evidence   string     `gorm:"column:evidence"`
	Note       string     `gorm:"column:note"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (r improvementRow) dto() dto.ImprovementPlanDTO {
	return dto.ImprovementPlanDTO{
		ID: r.ID, WarningID: r.WarningID, WarningNo: r.WarningNo, UserID: r.UserID, UserName: r.UserName,
		Goal: r.Goal, StartOn: r.StartOn, EndOn: r.EndOn, Result: r.Result,
		ReviewedAt: r.ReviewedAt, ReviewNote: r.ReviewNote, Evidence: decodeEvidence(r.Evidence),
		Note: r.Note, CreatedAt: r.CreatedAt,
	}
}

const improvementSelect = `SELECT p.id, p.warning_id, COALESCE(w.warning_no,'') AS warning_no, p.user_id,
	COALESCE(u.display_name,'') AS user_name, p.goal, p.start_on, p.end_on, p.result,
	p.reviewed_at, p.review_note, p.evidence::text AS evidence, p.note, p.created_at
	FROM improvement_plans p
	LEFT JOIN discipline_warnings w ON w.id = p.warning_id
	LEFT JOIN users u ON u.id = p.user_id
	WHERE p.deleted_at IS NULL`

// Improvements 返回改进期列表。
func (s *Service) Improvements() ([]dto.ImprovementPlanDTO, error) {
	rows := []improvementRow{}
	if err := s.DB.Raw(improvementSelect + ` ORDER BY p.id DESC`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.ImprovementPlanDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

// StartImprovement 为指定警告启动改进期（ongoing）；同一警告存在进行中的改进期时返回 409。
func (s *Service) StartImprovement(warningID int64, req dto.StartImprovementRequest, actor platform.Claims) (dto.ImprovementPlanDTO, error) {
	var out dto.ImprovementPlanDTO
	var w struct {
		ID     int64 `gorm:"column:id"`
		UserID int64 `gorm:"column:user_id"`
	}
	if err := s.DB.Raw(`SELECT id, user_id FROM discipline_warnings WHERE id=? AND deleted_at IS NULL`, warningID).Scan(&w).Error; err != nil {
		return out, err
	}
	if w.ID == 0 {
		return out, errs.NotFound("警告记录不存在")
	}
	goal := strings.TrimSpace(req.Goal)
	if err := validate.NotEmpty("改进目标", goal); err != nil {
		return out, err
	}
	if err := validate.Date("改进期截止日", req.EndOn); err != nil {
		return out, err
	}
	endOn, _ := time.Parse("2006-01-02", req.EndOn)
	startOn := time.Now()
	if req.StartOn != "" {
		if err := validate.Date("改进期起始日", req.StartOn); err != nil {
			return out, err
		}
		startOn, _ = time.Parse("2006-01-02", req.StartOn)
	}
	if endOn.Before(startOn) {
		return out, errs.BadRequest("改进期截止日不能早于起始日")
	}
	var n int64
	if err := s.DB.Table("improvement_plans").Where("warning_id=? AND result=? AND deleted_at IS NULL", warningID, ImprovementOngoing).Count(&n).Error; err != nil {
		return out, err
	}
	if n > 0 {
		return out, errs.Conflict("该警告已有进行中的改进期")
	}
	var id int64
	if err := s.DB.Raw(`INSERT INTO improvement_plans (warning_id, user_id, goal, start_on, end_on, result, note, created_by)
		VALUES (?,?,?,?,?,?,?,?) RETURNING id`,
		warningID, w.UserID, goal, startOn, endOn, ImprovementOngoing, strings.TrimSpace(req.Note), actor.UserID).Scan(&id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.improvement.start", "improvement_plan", strconv.FormatInt(id, 10),
		map[string]any{"warning_id": warningID, "user_id": w.UserID, "end_on": req.EndOn})
	return s.improvementByID(id)
}

// ReviewImprovement 复查改进期：ongoing → passed / failed；已复查返回 409。
func (s *Service) ReviewImprovement(id int64, req dto.ReviewImprovementRequest, actor platform.Claims) (dto.ImprovementPlanDTO, error) {
	var out dto.ImprovementPlanDTO
	var result string
	if err := s.DB.Raw(`SELECT result FROM improvement_plans WHERE id=? AND deleted_at IS NULL`, id).Scan(&result).Error; err != nil {
		return out, err
	}
	if result == "" {
		return out, errs.NotFound("改进期不存在")
	}
	if result != ImprovementOngoing {
		return out, errs.Conflict("改进期已复查，不可重复提交")
	}
	if err := validate.OneOf("改进期结论", req.Result, ImprovementPassed, ImprovementFailed); err != nil {
		return out, err
	}
	evidence, err := validateEvidence(req.Evidence)
	if err != nil {
		return out, err
	}
	if err := s.DB.Exec(`UPDATE improvement_plans SET result=?, reviewed_at=now(), review_note=?,
		evidence=CAST(? AS jsonb), version=version+1, updated_at=now()
		WHERE id=? AND deleted_at IS NULL`,
		req.Result, strings.TrimSpace(req.ReviewNote), encodeEvidence(evidence), id).Error; err != nil {
		return out, err
	}
	platform.Audit(s.DB, &actor.UserID, "people.improvement.review", "improvement_plan", strconv.FormatInt(id, 10),
		map[string]any{"result": req.Result})
	return s.improvementByID(id)
}

func (s *Service) improvementByID(id int64) (dto.ImprovementPlanDTO, error) {
	var r improvementRow
	if err := s.DB.Raw(improvementSelect+` AND p.id=?`, id).Scan(&r).Error; err != nil {
		return dto.ImprovementPlanDTO{}, err
	}
	if r.ID == 0 {
		return dto.ImprovementPlanDTO{}, errs.NotFound("改进期不存在")
	}
	return r.dto(), nil
}

// ===== 汇总 =====

// Stats 返回人员与纪律汇总计数（仅留痕，不做自动处置判断）。
// 注意：GORM Scan 会重置目标结构体，故每段查询使用独立临时结构再合并。
func (s *Service) Stats() (dto.PeopleStats, error) {
	var out dto.PeopleStats
	var duty struct {
		DutyCount     int `gorm:"column:duty_count"`
		BackupCovered int `gorm:"column:backup_covered"`
	}
	if err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL)::int AS duty_count,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND backup_user_id IS NOT NULL)::int AS backup_covered
		FROM staff_duties`).Scan(&duty).Error; err != nil {
		return out, err
	}
	out.DutyCount, out.BackupCovered = duty.DutyCount, duty.BackupCovered

	var ho struct {
		HandoverTotal   int `gorm:"column:handover_total"`
		HandoverPending int `gorm:"column:handover_pending"`
	}
	if err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL)::int AS handover_total,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND status='pending')::int AS handover_pending
		FROM staff_handovers`).Scan(&ho).Error; err != nil {
		return out, err
	}
	out.HandoverTotal, out.HandoverPending = ho.HandoverTotal, ho.HandoverPending

	var ww struct {
		WarningCount        int `gorm:"column:warning_count"`
		WarningAcknowledged int `gorm:"column:warning_acknowledged"`
	}
	if err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL)::int AS warning_count,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND status='acknowledged')::int AS warning_acknowledged
		FROM discipline_warnings`).Scan(&ww).Error; err != nil {
		return out, err
	}
	out.WarningCount, out.WarningAcknowledged = ww.WarningCount, ww.WarningAcknowledged

	var ip struct {
		ImprovementOngoing int `gorm:"column:improvement_ongoing"`
		ImprovementClosed  int `gorm:"column:improvement_closed"`
		ImprovementPassed  int `gorm:"column:improvement_passed"`
	}
	if err := s.DB.Raw(`SELECT
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND result='ongoing')::int AS improvement_ongoing,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND result IN ('passed','failed'))::int AS improvement_closed,
		COUNT(*) FILTER (WHERE deleted_at IS NULL AND result='passed')::int AS improvement_passed
		FROM improvement_plans`).Scan(&ip).Error; err != nil {
		return out, err
	}
	out.ImprovementOngoing, out.ImprovementClosed, out.ImprovementPassed = ip.ImprovementOngoing, ip.ImprovementClosed, ip.ImprovementPassed
	return out, nil
}

// requireActiveUser 校验用户存在且启用，否则返回参数错误。
func (s *Service) requireActiveUser(id int64) error {
	var n int64
	if err := s.DB.Table("users").Where("id=? AND active=true", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.BadRequest("人员不存在或未启用")
	}
	return nil
}

// RegisterRoutes 注册 M10 人员与纪律路由。
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := &Service{DB: db}

	rg.GET("/people/duties", platform.RequirePerm(platform.PermPeopleView), func(c *gin.Context) {
		list, err := svc.Duties()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/people/duties", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		var req dto.CreateStaffDutyRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateDuty(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/people/handovers", platform.RequirePerm(platform.PermPeopleView), func(c *gin.Context) {
		list, err := svc.Handovers()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/people/handovers", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		var req dto.CreateStaffHandoverRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateHandover(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/people/handovers/:id/confirm", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("交接清单 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.ConfirmHandover(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/people/warnings", platform.RequirePerm(platform.PermPeopleView), func(c *gin.Context) {
		list, err := svc.Warnings()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/people/warnings", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		var req dto.CreateDisciplineWarningRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.CreateWarning(req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/people/warnings/:id/acknowledge", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("警告记录 ID 不合法"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.AcknowledgeWarning(id, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/people/improvements", platform.RequirePerm(platform.PermPeopleView), func(c *gin.Context) {
		list, err := svc.Improvements()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, list)
	})
	rg.POST("/people/warnings/:id/improvements", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("警告记录 ID 不合法"))
			return
		}
		var req dto.StartImprovementRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.StartImprovement(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
	rg.POST("/people/improvements/:id/review", platform.RequirePerm(platform.PermPeopleManage), func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			platform.Fail(c, errs.BadRequest("改进期 ID 不合法"))
			return
		}
		var req dto.ReviewImprovementRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			platform.Fail(c, errs.BadRequest("请求体格式不正确"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		out, err := svc.ReviewImprovement(id, req, actor)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})

	rg.GET("/people/stats", platform.RequirePerm(platform.PermPeopleView), func(c *gin.Context) {
		out, err := svc.Stats()
		if err != nil {
			platform.Fail(c, err)
			return
		}
		platform.OK(c, out)
	})
}
