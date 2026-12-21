package platform

import (
	"errors"
	"sort"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"mancha/pkg/errs"
)

// 角色常量。
const (
	RoleBoss       = "boss"       // 场长/老板
	RoleSupervisor = "supervisor" // 生产主管
	RoleWorker     = "worker"     // 分区责任人
	RoleInspector  = "inspector"  // 检查员
	RoleWarehouse  = "warehouse"  // 仓管
	RoleProcessor  = "processor"  // 加工/餐饮
	RoleSales      = "sales"      // 销售
	RoleEmployee   = "employee"   // 普通员工
)

// RoleLabel 返回角色中文名。
func RoleLabel(role string) string {
	if v, ok := roleLabels[role]; ok {
		return v
	}
	return role
}

var roleLabels = map[string]string{
	RoleBoss:       "场长/老板",
	RoleSupervisor: "生产主管",
	RoleWorker:     "分区责任人",
	RoleInspector:  "检查员",
	RoleWarehouse:  "仓管",
	RoleProcessor:  "加工/餐饮",
	RoleSales:      "销售",
	RoleEmployee:   "普通员工",
}

// 权限点（P0 阶段覆盖需求、计划、任务、执行、看板与审计）。
const (
	PermPlatformRead     = "platform:read"
	PermDemandView       = "demand:view"
	PermDemandManage     = "demand:manage"
	PermPlanView         = "plan:view"
	PermPlanManage       = "plan:manage"
	PermTaskView         = "task:view"
	PermTaskCreate       = "task:create"
	PermTaskExecute      = "task:execute"
	PermExecView         = "exec:view"
	PermExecCreate       = "exec:create"
	PermExecManage       = "exec:manage"
	PermInspectView      = "inspect:view"
	PermInspectManage    = "inspect:manage"
	PermRectView         = "rect:view"
	PermRectManage       = "rect:manage"
	PermRectRectify      = "rect:rectify"
	PermRectReview       = "rect:review"
	PermRectEscalate     = "rect:escalate"
	PermDashboardView    = "dashboard:view"
	PermAuditView        = "audit:view"
	PermInventoryView    = "inventory:view"
	PermInventoryManage  = "inventory:manage"
	PermProcessingView   = "processing:view"
	PermProcessingManage = "processing:manage"
	PermTrialView        = "trial:view"
	PermTrialManage      = "trial:manage"
	PermSalesView        = "sales:view"
	PermSalesManage      = "sales:manage"
	PermTrainingView     = "training:view"
	PermTrainingManage   = "training:manage"
	PermPeopleView       = "people:view"
	PermPeopleManage     = "people:manage"
	PermReportView       = "report:view"
	PermReportManage     = "report:manage"
	PermDiningView       = "dining:view"
	PermDiningManage     = "dining:manage"
	PermUserManage       = "user:manage"
)

var rolePerms = map[string]map[string]bool{
	RoleBoss:       allPerms(),
	RoleSupervisor: {PermPlatformRead: true, PermDemandView: true, PermDemandManage: true, PermPlanView: true, PermPlanManage: true, PermTaskView: true, PermTaskCreate: true, PermTaskExecute: true, PermExecView: true, PermExecCreate: true, PermExecManage: true, PermInspectView: true, PermInspectManage: true, PermRectView: true, PermRectManage: true, PermRectRectify: true, PermRectReview: true, PermRectEscalate: true, PermDashboardView: true, PermInventoryView: true, PermInventoryManage: true, PermProcessingView: true, PermProcessingManage: true, PermTrialView: true, PermTrialManage: true, PermSalesView: true, PermSalesManage: true, PermTrainingView: true, PermTrainingManage: true, PermPeopleView: true, PermPeopleManage: true, PermReportView: true, PermReportManage: true, PermDiningView: true, PermDiningManage: true},
	RoleWorker:     {PermPlatformRead: true, PermDemandView: true, PermPlanView: true, PermTaskView: true, PermTaskExecute: true, PermExecView: true, PermExecCreate: true, PermInspectView: true, PermRectView: true, PermRectRectify: true, PermDashboardView: true, PermTrainingView: true},
	RoleInspector:  {PermPlatformRead: true, PermDemandView: true, PermPlanView: true, PermTaskView: true, PermExecView: true, PermInspectView: true, PermInspectManage: true, PermRectView: true, PermRectManage: true, PermRectReview: true, PermDashboardView: true, PermTrainingView: true},
	RoleWarehouse:  {PermPlatformRead: true, PermDemandView: true, PermDashboardView: true, PermInventoryView: true, PermInventoryManage: true, PermSalesView: true, PermTrainingView: true},
	RoleProcessor:  {PermPlatformRead: true, PermDemandView: true, PermDemandManage: true, PermTaskView: true, PermExecView: true, PermDashboardView: true, PermInventoryView: true, PermProcessingView: true, PermProcessingManage: true, PermTrainingView: true, PermTrainingManage: true, PermDiningView: true, PermDiningManage: true},
	RoleSales:      {PermPlatformRead: true, PermDemandView: true, PermDemandManage: true, PermTaskView: true, PermExecView: true, PermDashboardView: true, PermInventoryView: true, PermSalesView: true, PermSalesManage: true, PermTrainingView: true},
	RoleEmployee:   {PermPlatformRead: true, PermDemandView: true, PermTaskView: true, PermTaskExecute: true, PermExecView: true, PermExecCreate: true},
}

func allPerms() map[string]bool {
	return map[string]bool{
		PermPlatformRead: true, PermDemandView: true, PermDemandManage: true,
		PermPlanView: true, PermPlanManage: true, PermTaskView: true, PermTaskCreate: true,
		PermTaskExecute: true, PermExecView: true, PermExecCreate: true, PermExecManage: true,
		PermInspectView: true, PermInspectManage: true,
		PermRectView: true, PermRectManage: true, PermRectRectify: true, PermRectReview: true, PermRectEscalate: true,
		PermDashboardView: true, PermAuditView: true,
		PermInventoryView: true, PermInventoryManage: true,
		PermProcessingView: true, PermProcessingManage: true,
		PermTrialView: true, PermTrialManage: true,
		PermSalesView: true, PermSalesManage: true,
		PermTrainingView: true, PermTrainingManage: true,
		PermPeopleView: true, PermPeopleManage: true,
		PermReportView: true, PermReportManage: true,
		PermDiningView: true, PermDiningManage: true,
		PermUserManage: true,
	}
}

// HasPerm 判断角色是否拥有权限点。
func HasPerm(role, perm string) bool {
	if p, ok := rolePerms[role]; ok {
		return p[perm]
	}
	return false
}

// PermsOf 返回角色的全部权限点（排序后），随登录响应下发供桌面端控制入口显隐。
func PermsOf(role string) []string {
	p := rolePerms[role]
	out := make([]string, 0, len(p))
	for k := range p {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// HashPassword 使用 bcrypt 生成密码哈希。
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword 校验明文密码与哈希是否匹配。
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Claims 是 JWT 载荷。
type Claims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// TokenManager 负责签发与校验 JWT。
type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

// Issue 为用户签发访问令牌。
func (tm *TokenManager) Issue(u User) (string, time.Time, error) {
	now := time.Now()
	exp := now.Add(tm.ttl)
	claims := Claims{
		UserID:   u.ID,
		Username: u.Username,
		Role:     u.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.Username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(tm.secret)
	return signed, exp, err
}

// Parse 校验令牌并返回载荷；过期返回 CodeTokenExpired。
func (tm *TokenManager) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errs.Unauthorized("不支持的签名算法")
		}
		return tm.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, errs.New(errs.CodeTokenExpired, 401, "登录已过期，请重新登录")
		}
		return nil, errs.Unauthorized("无效的访问令牌")
	}
	return claims, nil
}
