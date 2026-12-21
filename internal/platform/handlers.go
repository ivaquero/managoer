package platform

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mancha/pkg/dto"
	"mancha/pkg/errs"
	"mancha/pkg/sse"
	"mancha/pkg/validate"
)

// Handlers 汇总 M0 平台基础模块的处理器依赖。
type Handlers struct {
	DB  *gorm.DB
	TM  *TokenManager
	Hub *sse.Hub
}

// RegisterRoutes 注册公开与受保护的平台路由（受保护路由由调用方传入已挂认证中间件的分组）。
func (h *Handlers) RegisterRoutes(api *gin.RouterGroup, protected *gin.RouterGroup) {
	api.POST("/auth/login", h.Login)

	protected.GET("/me", h.Me)
	protected.GET("/users", RequirePerm(PermPlatformRead), h.ListUsers)
	protected.POST("/users", RequirePerm(PermUserManage), h.CreateUser)
	protected.PATCH("/users/:id", RequirePerm(PermUserManage), h.UpdateUser)
	protected.POST("/users/:id/reset-password", RequirePerm(PermUserManage), h.ResetUserPassword)
	protected.POST("/auth/password", h.ChangePassword)
	protected.GET("/plots", RequirePerm(PermPlatformRead), h.ListPlots)
	protected.GET("/varieties", RequirePerm(PermPlatformRead), h.ListVarieties)
	protected.GET("/events", h.Events)
	protected.GET("/audit-logs", RequirePerm(PermAuditView), h.ListAuditLogs)
	protected.GET("/audit-logs/facets", RequirePerm(PermAuditView), h.AuditFacets)
	protected.GET("/audit-logs/export", RequirePerm(PermAuditView), h.ExportAuditLogs)
}

// Login 校验账号密码并签发 JWT。
func (h *Handlers) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, errs.BadRequest("请求体格式不正确"))
		return
	}
	if err := validate.NotEmpty("用户名", req.Username); err != nil {
		Fail(c, err)
		return
	}
	if err := validate.NotEmpty("密码", req.Password); err != nil {
		Fail(c, err)
		return
	}
	var u User
	err := h.DB.Where("username = ? AND active = TRUE", strings.TrimSpace(req.Username)).First(&u).Error
	if err != nil || !CheckPassword(u.PasswordHash, req.Password) {
		Fail(c, errs.Unauthorized("用户名或密码错误"))
		return
	}
	token, exp, err := h.TM.Issue(u)
	if err != nil {
		Fail(c, err)
		return
	}
	uid := u.ID
	Audit(h.DB, &uid, "auth.login", "user", fmt.Sprint(u.ID), map[string]any{"username": u.Username})
	OK(c, dto.LoginResponse{
		Token: token, ExpiresAt: exp,
		User: toUserDTO(u),
	})
}

// Me 返回当前登录用户。
func (h *Handlers) Me(c *gin.Context) {
	cl, _ := CurrentUser(c)
	var u User
	if err := h.DB.First(&u, cl.UserID).Error; err != nil {
		Fail(c, errs.NotFound("用户不存在"))
		return
	}
	OK(c, toUserDTO(u))
}

func toUserDTO(u User) dto.User {
	return dto.User{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role,
		Active: u.Active, CreatedAt: u.CreatedAt, Perms: PermsOf(u.Role),
	}
}

// ListUsers 返回可指派用户列表（默认仅启用账号，供任务表单选择责任人）；
// 账号管理页传 include_inactive=1 时返回全部（含已停用）账号。
func (h *Handlers) ListUsers(c *gin.Context) {
	q := h.DB.Order("id ASC")
	if c.Query("include_inactive") != "1" {
		q = q.Where("active = TRUE")
	}
	var users []User
	if err := q.Find(&users).Error; err != nil {
		Fail(c, err)
		return
	}
	out := make([]dto.User, 0, len(users))
	for _, u := range users {
		out = append(out, toUserDTO(u))
	}
	OK(c, out)
}

// ListPlots 返回地块列表（含责任人姓名）。
func (h *Handlers) ListPlots(c *gin.Context) {
	var rows []struct {
		ID        int64   `gorm:"column:id"`
		Name      string  `gorm:"column:name"`
		Zone      string  `gorm:"column:zone"`
		AreaMu    float64 `gorm:"column:area_mu"`
		OwnerID   *int64  `gorm:"column:owner_id"`
		OwnerName string  `gorm:"column:owner_name"`
	}
	err := h.DB.Raw(`SELECT p.id, p.name, p.zone, p.area_mu, p.owner_user_id AS owner_id,
		COALESCE(u.display_name, '') AS owner_name
		FROM plots p LEFT JOIN users u ON u.id = p.owner_user_id
		WHERE p.deleted_at IS NULL ORDER BY p.id`).Scan(&rows).Error
	if err != nil {
		Fail(c, err)
		return
	}
	out := make([]dto.Plot, 0, len(rows))
	for _, r := range rows {
		out = append(out, dto.Plot{ID: r.ID, Name: r.Name, Zone: r.Zone, AreaMu: r.AreaMu, OwnerID: r.OwnerID, OwnerName: r.OwnerName})
	}
	OK(c, out)
}

// ListVarieties 返回品种列表。
func (h *Handlers) ListVarieties(c *gin.Context) {
	var vs []Variety
	if err := h.DB.Order("category ASC, id ASC").Find(&vs).Error; err != nil {
		Fail(c, err)
		return
	}
	out := make([]dto.Variety, 0, len(vs))
	for _, v := range vs {
		out = append(out, dto.Variety{ID: v.ID, Name: v.Name, Category: v.Category, Tier: v.Tier, SafetyStockKg: v.SafetyStockKg, Unit: v.Unit})
	}
	OK(c, out)
}

// Events 提供 SSE 预警推送：/api/v1/events?topics=warning,task,rectification。
func (h *Handlers) Events(c *gin.Context) {
	topics := make([]string, 0, 3)
	for _, t := range strings.Split(c.Query("topics"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			topics = append(topics, t)
		}
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok || h.Hub == nil {
		Fail(c, errs.Internal("当前连接不支持 SSE"))
		return
	}
	ch, cancel := h.Hub.Subscribe(topics...)
	defer cancel()

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	_, _ = fmt.Fprintf(c.Writer, "event: hello\ndata: {\"topics\":%q}\n\n", strings.Join(topics, ","))
	flusher.Flush()

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.Topic, ev.Marshal())
			flusher.Flush()
		case <-ping.C:
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			flusher.Flush()
		}
	}
}
