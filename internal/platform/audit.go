package platform

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"mancha/pkg/dto"
	"mancha/pkg/errs"
)

const (
	auditDefaultPageSize = 20
	auditMaxPageSize     = 100
	auditExportLimit     = 5000
)

// auditFilter 是审计日志查询条件；UserID 为 "0" 表示只看系统写入（无操作用户）。
type auditFilter struct {
	Action   string
	Entity   string
	UserID   string // "" 全部；"0" 系统；其余为正整数用户 ID
	From     string // YYYY-MM-DD（含当日）
	To       string // YYYY-MM-DD（含当日）
	Keyword  string
	Page     int
	PageSize int
}

// auditRow 是审计日志联表查询的扫描行。
type auditRow struct {
	ID        int64     `gorm:"column:id"`
	UserID    *int64    `gorm:"column:user_id"`
	UserName  string    `gorm:"column:user_name"`
	UserRole  string    `gorm:"column:user_role"`
	Action    string    `gorm:"column:action"`
	Entity    string    `gorm:"column:entity"`
	EntityID  string    `gorm:"column:entity_id"`
	Detail    string    `gorm:"column:detail"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// parseAuditFilter 从查询串解析并校验过滤条件。
func parseAuditFilter(c *gin.Context) (auditFilter, error) {
	f := auditFilter{
		Action:   strings.TrimSpace(c.Query("action")),
		Entity:   strings.TrimSpace(c.Query("entity")),
		UserID:   strings.TrimSpace(c.Query("user_id")),
		From:     strings.TrimSpace(c.Query("from")),
		To:       strings.TrimSpace(c.Query("to")),
		Keyword:  strings.TrimSpace(c.Query("q")),
		Page:     1,
		PageSize: auditDefaultPageSize,
	}
	if v := strings.TrimSpace(c.Query("page")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, errs.BadRequest("page 应为正整数")
		}
		f.Page = n
	}
	if v := strings.TrimSpace(c.Query("page_size")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > auditMaxPageSize {
			return f, errs.BadRequest("page_size 应在 1–100 之间")
		}
		f.PageSize = n
	}
	if f.UserID != "" {
		n, err := strconv.ParseInt(f.UserID, 10, 64)
		if err != nil || n < 0 {
			return f, errs.BadRequest("user_id 应为非负整数")
		}
		f.UserID = strconv.FormatInt(n, 10)
	}
	if f.From != "" {
		if _, err := time.ParseInLocation("2006-01-02", f.From, time.Local); err != nil {
			return f, errs.BadRequest("起始日期格式应为 YYYY-MM-DD")
		}
	}
	if f.To != "" {
		if _, err := time.ParseInLocation("2006-01-02", f.To, time.Local); err != nil {
			return f, errs.BadRequest("结束日期格式应为 YYYY-MM-DD")
		}
	}
	if f.From != "" && f.To != "" && f.From > f.To {
		return f, errs.BadRequest("起始日期不能晚于结束日期")
	}
	return f, nil
}

// escapeLike 转义 ILIKE 模式中的通配符，避免用户输入被当作模式。
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// auditWhere 生成审计日志过滤 SQL（不含 WHERE 关键字）与参数；日期按本地日界含首含尾。
func auditWhere(f auditFilter) (string, []any) {
	conds := make([]string, 0, 6)
	args := make([]any, 0, 8)
	if f.Action != "" {
		conds = append(conds, "al.action = ?")
		args = append(args, f.Action)
	}
	if f.Entity != "" {
		conds = append(conds, "al.entity = ?")
		args = append(args, f.Entity)
	}
	switch f.UserID {
	case "":
	case "0":
		conds = append(conds, "al.user_id IS NULL")
	default:
		conds = append(conds, "al.user_id = ?")
		args = append(args, f.UserID)
	}
	if f.From != "" {
		start, err := time.ParseInLocation("2006-01-02", f.From, time.Local)
		if err == nil {
			conds = append(conds, "al.created_at >= ?")
			args = append(args, start)
		}
	}
	if f.To != "" {
		end, err := time.ParseInLocation("2006-01-02", f.To, time.Local)
		if err == nil {
			conds = append(conds, "al.created_at < ?")
			args = append(args, end.AddDate(0, 0, 1))
		}
	}
	if f.Keyword != "" {
		like := "%" + escapeLike(f.Keyword) + "%"
		conds = append(conds, "(al.action ILIKE ? OR al.entity ILIKE ? OR al.entity_id ILIKE ? OR COALESCE(al.detail::text, '') ILIKE ?)")
		args = append(args, like, like, like, like)
	}
	if len(conds) == 0 {
		return "TRUE", args
	}
	return strings.Join(conds, " AND "), args
}

// toDTO 转换为接口 DTO：系统写入显示「系统」，用户已不存在时回退「用户#ID」，非法详情归一为 {}。
func (r auditRow) toDTO() dto.AuditLogDTO {
	detail := json.RawMessage(strings.TrimSpace(r.Detail))
	if len(detail) == 0 || !json.Valid(detail) {
		detail = json.RawMessage("{}")
	}
	name := r.UserName
	if r.UserID == nil {
		name = "系统"
	} else if name == "" {
		name = "用户#" + strconv.FormatInt(*r.UserID, 10)
	}
	return dto.AuditLogDTO{
		ID:        r.ID,
		UserID:    r.UserID,
		UserName:  name,
		UserRole:  r.UserRole,
		Action:    r.Action,
		Entity:    r.Entity,
		EntityID:  r.EntityID,
		Detail:    detail,
		CreatedAt: r.CreatedAt,
	}
}

func (h *Handlers) auditCount(where string, args []any) (int64, error) {
	var total int64
	err := h.DB.Raw("SELECT COUNT(*) FROM audit_logs al WHERE "+where, args...).Scan(&total).Error
	return total, err
}

func (h *Handlers) auditRows(where string, args []any, limit, offset int) ([]auditRow, error) {
	rows := make([]auditRow, 0, limit)
	query := `SELECT al.id, al.user_id,
		COALESCE(NULLIF(u.display_name, ''), u.username, '') AS user_name,
		COALESCE(u.role, '') AS user_role,
		al.action, al.entity, al.entity_id,
		COALESCE(al.detail::text, '{}') AS detail, al.created_at
		FROM audit_logs al LEFT JOIN users u ON u.id = al.user_id
		WHERE ` + where + ` ORDER BY al.created_at DESC, al.id DESC`
	params := append([]any{}, args...)
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		params = append(params, limit, offset)
	}
	err := h.DB.Raw(query, params...).Scan(&rows).Error
	return rows, err
}

// ListAuditLogs 分页查询审计日志（只读，按时间倒序），支持操作人/动作/实体/日期/关键词过滤。
func (h *Handlers) ListAuditLogs(c *gin.Context) {
	f, err := parseAuditFilter(c)
	if err != nil {
		Fail(c, err)
		return
	}
	where, args := auditWhere(f)
	total, err := h.auditCount(where, args)
	if err != nil {
		Fail(c, err)
		return
	}
	rows, err := h.auditRows(where, args, f.PageSize, (f.Page-1)*f.PageSize)
	if err != nil {
		Fail(c, err)
		return
	}
	out := dto.AuditLogPage{
		Items:    make([]dto.AuditLogDTO, 0, len(rows)),
		Total:    total,
		Page:     f.Page,
		PageSize: f.PageSize,
	}
	if total > 0 {
		out.Pages = int(math.Ceil(float64(total) / float64(f.PageSize)))
	}
	for _, r := range rows {
		out.Items = append(out.Items, r.toDTO())
	}
	OK(c, out)
}

// AuditFacets 返回筛选项：全量动作、实体、有留痕的用户，以及是否存在系统写入。
func (h *Handlers) AuditFacets(c *gin.Context) {
	out := dto.AuditFacets{
		Actions:  []string{},
		Entities: []string{},
		Users:    []dto.AuditUserOption{},
	}
	if err := h.DB.Raw("SELECT DISTINCT action FROM audit_logs ORDER BY action").Scan(&out.Actions).Error; err != nil {
		Fail(c, err)
		return
	}
	if err := h.DB.Raw("SELECT DISTINCT entity FROM audit_logs WHERE entity <> '' ORDER BY entity").Scan(&out.Entities).Error; err != nil {
		Fail(c, err)
		return
	}
	if err := h.DB.Raw(`SELECT u.id AS id,
		COALESCE(NULLIF(u.display_name, ''), u.username) AS name, COALESCE(u.role, '') AS role
		FROM (SELECT DISTINCT user_id FROM audit_logs WHERE user_id IS NOT NULL) au
		JOIN users u ON u.id = au.user_id ORDER BY u.id`).Scan(&out.Users).Error; err != nil {
		Fail(c, err)
		return
	}
	if err := h.DB.Raw("SELECT EXISTS(SELECT 1 FROM audit_logs WHERE user_id IS NULL)").Scan(&out.HasSystem).Error; err != nil {
		Fail(c, err)
		return
	}
	OK(c, out)
}

// ExportAuditLogs 按相同过滤条件导出审计日志 CSV（UTF-8 BOM，最多最新 5000 条）。
func (h *Handlers) ExportAuditLogs(c *gin.Context) {
	f, err := parseAuditFilter(c)
	if err != nil {
		Fail(c, err)
		return
	}
	where, args := auditWhere(f)
	rows, err := h.auditRows(where, args, auditExportLimit, 0)
	if err != nil {
		Fail(c, err)
		return
	}
	name, data, err := auditCSV(rows, time.Now())
	if err != nil {
		Fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Data(200, "text/csv; charset=utf-8", data)
}

// auditCSV 生成审计日志 CSV：BOM 开头，列为 日志ID/时间/操作人/角色/动作/实体/实体ID/详情。
func auditCSV(rows []auditRow, now time.Time) (string, []byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"日志ID", "时间", "操作人", "角色", "动作", "实体", "实体ID", "详情"}); err != nil {
		return "", nil, err
	}
	for _, r := range rows {
		d := r.toDTO()
		role := d.UserRole
		if role != "" {
			role = RoleLabel(role)
		}
		rec := []string{
			strconv.FormatInt(d.ID, 10),
			r.CreatedAt.Local().Format("2006-01-02 15:04:05"),
			d.UserName,
			role,
			d.Action,
			d.Entity,
			d.EntityID,
			string(d.Detail),
		}
		if err := w.Write(rec); err != nil {
			return "", nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", nil, err
	}
	return "mancha-audit-" + now.Format("20060102-150405") + ".csv", buf.Bytes(), nil
}
