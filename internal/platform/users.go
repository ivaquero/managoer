package platform

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mancha/pkg/dto"
	"mancha/pkg/errs"
	"mancha/pkg/validate"
)

// assignableRoles 是账号管理允许分配的角色集合（与 RBAC 角色表一致）。
var assignableRoles = []string{
	RoleBoss, RoleSupervisor, RoleWorker, RoleInspector,
	RoleWarehouse, RoleProcessor, RoleSales, RoleEmployee,
}

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{2,32}$`)

// normalizeUsername 去除首尾空白后校验用户名格式：2–32 位字母、数字、下划线、点或短横线。
func normalizeUsername(v string) (string, error) {
	v = strings.TrimSpace(v)
	if !usernamePattern.MatchString(v) {
		return "", errs.BadRequest("用户名需为 2–32 位字母、数字、下划线、点或短横线")
	}
	return v, nil
}

// normalizeDisplayName 去除首尾空白并限制长度 1–40 字符。
func normalizeDisplayName(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", errs.BadRequest("姓名不能为空")
	}
	if utf8.RuneCountInString(v) > 40 {
		return "", errs.BadRequest("姓名不能超过 40 个字符")
	}
	return v, nil
}

// validatePassword 校验密码长度：至少 8 个字符，且不超过 bcrypt 上限 72 字节。
func validatePassword(field, pw string) error {
	if utf8.RuneCountInString(pw) < 8 {
		return errs.BadRequest(field + "长度至少 8 位")
	}
	if len(pw) > 72 {
		return errs.BadRequest(field + "过长（最多 72 字节）")
	}
	return nil
}

// validateAssignableRole 校验角色属于内置角色集合。
func validateAssignableRole(role string) error {
	return validate.OneOf("角色", role, assignableRoles...)
}

// selfChangeError 阻止管理员对自己停用或变更角色，避免当场失去登录/管理能力。
func selfChangeError(targetID, actorID int64, req dto.UpdateUserRequest) error {
	if targetID != actorID {
		return nil
	}
	if req.Active != nil && !*req.Active {
		return errs.BadRequest("不能停用当前登录账号")
	}
	if req.Role != nil {
		return errs.BadRequest("不能修改当前登录账号的角色")
	}
	return nil
}

// lastBossError 在目标账号是当前唯一启用的场长/老板、且本次变更会使其不再满足条件时阻止操作。
func lastBossError(target User, role *string, active *bool, otherActiveBoss int64) error {
	losingBoss := (role != nil && *role != RoleBoss) || (active != nil && !*active)
	if target.Role == RoleBoss && target.Active && losingBoss && otherActiveBoss == 0 {
		return errs.BadRequest("至少保留一个启用的场长/老板账号")
	}
	return nil
}

func isDuplicateErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint")
}

// CreateUser 新建账号（仅 user:manage）：创建后立即可登录，写操作留痕但不记录密码。
func (h *Handlers) CreateUser(c *gin.Context) {
	var req dto.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, errs.BadRequest("请求体格式不正确"))
		return
	}
	username, err := normalizeUsername(req.Username)
	if err != nil {
		Fail(c, err)
		return
	}
	display, err := normalizeDisplayName(req.DisplayName)
	if err != nil {
		Fail(c, err)
		return
	}
	if err := validateAssignableRole(req.Role); err != nil {
		Fail(c, err)
		return
	}
	if err := validatePassword("初始密码", req.Password); err != nil {
		Fail(c, err)
		return
	}
	var existing int64
	if err := h.DB.Unscoped().Model(&User{}).
		Where("LOWER(username) = LOWER(?)", username).Count(&existing).Error; err != nil {
		Fail(c, err)
		return
	}
	if existing > 0 {
		Fail(c, errs.Conflict("用户名已存在"))
		return
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		Fail(c, fmt.Errorf("hash password: %w", err))
		return
	}
	u := User{
		Username: username, PasswordHash: hash, DisplayName: display,
		Role: req.Role, Active: true, Version: 1,
	}
	if err := h.DB.Create(&u).Error; err != nil {
		if isDuplicateErr(err) {
			Fail(c, errs.Conflict("用户名已存在"))
			return
		}
		Fail(c, fmt.Errorf("create user: %w", err))
		return
	}
	actor, _ := CurrentUser(c)
	Audit(h.DB, &actor.UserID, "user.create", "user", strconv.FormatInt(u.ID, 10),
		map[string]any{"username": u.Username, "display_name": u.DisplayName, "role": u.Role})
	c.JSON(201, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: toUserDTO(u)})
}

// UpdateUser 修改账号姓名、角色或启停用状态（仅 user:manage）。
func (h *Handlers) UpdateUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		Fail(c, errs.BadRequest("账号 ID 不合法"))
		return
	}
	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, errs.BadRequest("请求体格式不正确"))
		return
	}
	var target User
	if err := h.DB.First(&target, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			Fail(c, errs.NotFound("账号不存在"))
			return
		}
		Fail(c, err)
		return
	}
	actor, _ := CurrentUser(c)
	if err := selfChangeError(target.ID, actor.UserID, req); err != nil {
		Fail(c, err)
		return
	}
	updates := map[string]any{}
	detail := map[string]any{"username": target.Username}
	if req.DisplayName != nil {
		name, err := normalizeDisplayName(*req.DisplayName)
		if err != nil {
			Fail(c, err)
			return
		}
		if name != target.DisplayName {
			updates["display_name"] = name
			detail["display_name"] = name
		}
	}
	if req.Role != nil {
		if err := validateAssignableRole(*req.Role); err != nil {
			Fail(c, err)
			return
		}
		if *req.Role != target.Role {
			updates["role"] = *req.Role
			detail["role"] = *req.Role
		}
	}
	if req.Active != nil && *req.Active != target.Active {
		updates["active"] = *req.Active
		detail["active"] = *req.Active
	}
	if len(updates) == 0 {
		OK(c, toUserDTO(target))
		return
	}
	var otherBosses int64
	if target.Role == RoleBoss && target.Active {
		if err := h.DB.Model(&User{}).
			Where("role = ? AND active = TRUE AND id <> ?", RoleBoss, target.ID).
			Count(&otherBosses).Error; err != nil {
			Fail(c, err)
			return
		}
	}
	if err := lastBossError(target, req.Role, req.Active, otherBosses); err != nil {
		Fail(c, err)
		return
	}
	updates["updated_at"] = time.Now()
	updates["version"] = gorm.Expr("version + 1")
	if err := h.DB.Model(&User{}).Where("id = ? AND deleted_at IS NULL", target.ID).Updates(updates).Error; err != nil {
		if isDuplicateErr(err) {
			Fail(c, errs.Conflict("账号数据冲突"))
			return
		}
		Fail(c, fmt.Errorf("update user: %w", err))
		return
	}
	var updated User
	if err := h.DB.First(&updated, target.ID).Error; err != nil {
		Fail(c, err)
		return
	}
	Audit(h.DB, &actor.UserID, "user.update", "user", strconv.FormatInt(updated.ID, 10), detail)
	OK(c, toUserDTO(updated))
}

// ResetUserPassword 管理员重置指定账号密码（仅 user:manage）；密码不落审计明文。
func (h *Handlers) ResetUserPassword(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		Fail(c, errs.BadRequest("账号 ID 不合法"))
		return
	}
	var req dto.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, errs.BadRequest("请求体格式不正确"))
		return
	}
	if err := validatePassword("新密码", req.Password); err != nil {
		Fail(c, err)
		return
	}
	var target User
	if err := h.DB.First(&target, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			Fail(c, errs.NotFound("账号不存在"))
			return
		}
		Fail(c, err)
		return
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		Fail(c, fmt.Errorf("hash password: %w", err))
		return
	}
	if err := h.DB.Model(&User{}).Where("id = ? AND deleted_at IS NULL", target.ID).
		Updates(map[string]any{"password_hash": hash, "updated_at": time.Now(), "version": gorm.Expr("version + 1")}).Error; err != nil {
		Fail(c, fmt.Errorf("reset password: %w", err))
		return
	}
	actor, _ := CurrentUser(c)
	Audit(h.DB, &actor.UserID, "user.reset_password", "user", strconv.FormatInt(target.ID, 10),
		map[string]any{"username": target.Username, "target_name": target.DisplayName})
	OK(c, gin.H{"id": target.ID, "reset": true})
}

// ChangePassword 当前登录用户自助修改密码（任何已登录角色可用），需校验原密码。
func (h *Handlers) ChangePassword(c *gin.Context) {
	actor, ok := CurrentUser(c)
	if !ok {
		Fail(c, errs.Unauthorized("未登录"))
		return
	}
	var req dto.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, errs.BadRequest("请求体格式不正确"))
		return
	}
	if err := validate.NotEmpty("原密码", req.OldPassword); err != nil {
		Fail(c, err)
		return
	}
	if err := validatePassword("新密码", req.NewPassword); err != nil {
		Fail(c, err)
		return
	}
	var u User
	if err := h.DB.First(&u, actor.UserID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			Fail(c, errs.NotFound("账号不存在"))
			return
		}
		Fail(c, err)
		return
	}
	if !CheckPassword(u.PasswordHash, req.OldPassword) {
		Fail(c, errs.BadRequest("原密码不正确"))
		return
	}
	if req.NewPassword == req.OldPassword {
		Fail(c, errs.BadRequest("新密码不能与原密码相同"))
		return
	}
	hash, err := HashPassword(req.NewPassword)
	if err != nil {
		Fail(c, fmt.Errorf("hash password: %w", err))
		return
	}
	if err := h.DB.Model(&User{}).Where("id = ? AND deleted_at IS NULL", u.ID).
		Updates(map[string]any{"password_hash": hash, "updated_at": time.Now(), "version": gorm.Expr("version + 1")}).Error; err != nil {
		Fail(c, fmt.Errorf("change password: %w", err))
		return
	}
	Audit(h.DB, &actor.UserID, "auth.change_password", "user", strconv.FormatInt(u.ID, 10),
		map[string]any{"username": u.Username})
	OK(c, gin.H{"changed": true})
}
