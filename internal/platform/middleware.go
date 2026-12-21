package platform

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mancha/pkg/errs"
)

const ctxUserKey = "mancha.user"

// AuthMiddleware 解析 Bearer JWT 并写入 gin.Context。
func AuthMiddleware(tm *TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			Fail(c, errs.Unauthorized("缺少访问令牌"))
			return
		}
		claims, err := tm.Parse(strings.TrimSpace(strings.TrimPrefix(raw, "Bearer ")))
		if err != nil {
			Fail(c, err)
			return
		}
		c.Set(ctxUserKey, claims)
		c.Next()
	}
}

// UserGuardMiddleware 用数据库当前状态校验令牌账号：停用/删除立即失效，角色变更即时生效。
func UserGuardMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := CurrentUser(c)
		if !ok {
			Fail(c, errs.Unauthorized("未登录"))
			return
		}
		var u User
		if err := db.Where("deleted_at IS NULL").First(&u, cl.UserID).Error; err != nil || !u.Active {
			Fail(c, errs.Unauthorized("账号已停用或不存在"))
			return
		}
		if u.Role != cl.Role || u.Username != cl.Username {
			cl.Role = u.Role
			cl.Username = u.Username
			c.Set(ctxUserKey, &cl)
		}
		c.Next()
	}
}

// CurrentUser 取出当前请求的登录用户。
func CurrentUser(c *gin.Context) (Claims, bool) {
	v, ok := c.Get(ctxUserKey)
	if !ok {
		return Claims{}, false
	}
	cl, ok := v.(*Claims)
	if !ok || cl == nil {
		return Claims{}, false
	}
	return *cl, true
}

// RequirePerm 校验当前用户角色是否拥有权限点。
func RequirePerm(perm string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := CurrentUser(c)
		if !ok {
			Fail(c, errs.Unauthorized("未登录"))
			return
		}
		if !HasPerm(u.Role, perm) {
			Fail(c, errs.Forbidden("当前角色无权执行该操作"))
			return
		}
		c.Next()
	}
}

// RequireAnyPerm 校验当前用户角色拥有给定权限点中的任意一个（用于上传等跨模块共享接口）。
func RequireAnyPerm(perms ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := CurrentUser(c)
		if !ok {
			Fail(c, errs.Unauthorized("未登录"))
			return
		}
		for _, perm := range perms {
			if HasPerm(u.Role, perm) {
				c.Next()
				return
			}
		}
		Fail(c, errs.Forbidden("当前角色无权执行该操作"))
	}
}

type captureWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w captureWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w captureWriter) WriteString(s string) (int, error) {
	w.body.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// IdempotencyMiddleware 实现写接口幂等：同一 Idempotency-Key 重放首次响应。
func IdempotencyMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if key == "" || c.Request.Method == "GET" {
			c.Next()
			return
		}
		var saved IdempotencyKey
		err := db.Where("key = ?", key).First(&saved).Error
		if err == nil {
			if saved.Method != c.Request.Method || saved.Path != c.Request.URL.Path {
				Fail(c, errs.Conflict("Idempotency-Key 已用于其他请求"))
				return
			}
			c.Data(saved.StatusCode, "application/json; charset=utf-8", []byte(saved.ResponseBody))
			c.Abort()
			return
		}
		if err != gorm.ErrRecordNotFound {
			Fail(c, err)
			return
		}

		orig := c.Writer
		buf := &bytes.Buffer{}
		cw := captureWriter{ResponseWriter: orig, body: buf}
		c.Writer = cw
		c.Next()
		c.Writer = orig

		body := strings.TrimSpace(buf.String())
		if body != "" && json.Valid([]byte(body)) && c.Writer.Status() < 500 {
			_ = db.Exec(`INSERT INTO idempotency_keys (key, method, path, status_code, response_body, created_at)
				VALUES (?, ?, ?, ?, ?::jsonb, ?) ON CONFLICT (key) DO NOTHING`,
				key, c.Request.Method, c.Request.URL.Path, c.Writer.Status(), body, time.Now()).Error
		}
	}
}

// Audit 写入关键操作审计日志；失败只记录不影响主流程。
func Audit(db *gorm.DB, userID *int64, action, entity, entityID string, detail any) {
	raw := "{}"
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			raw = string(b)
		}
	}
	_ = db.Exec(`INSERT INTO audit_logs (user_id, action, entity, entity_id, detail, created_at)
		VALUES (?, ?, ?, ?, ?::jsonb, ?)`, userID, action, entity, entityID, raw, time.Now()).Error
}
