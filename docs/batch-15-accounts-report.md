# 批次 15 · 运营增强：账号与密码管理 验收报告

**范围**：账号新建、姓名/角色调整、启停用、管理员重置密码、所有角色自助改密、按数据库当前状态校验令牌、桌面端「账号管理」页。
**定位**：在 M0 既有 `users` 表与 RBAC 角色表上补齐运营期账号生命周期；不新增数据库迁移、不引入自定义角色。
**结论**：已完成，全部单元测试、视图测试、契约测试与端到端冒烟通过。

## 1. 交付内容

| 层 | 内容 |
| --- | --- |
| 服务 | `internal/platform/users.go`：`normalizeUsername`（2–32 位 `[A-Za-z0-9_.-]`）、`normalizeDisplayName`（1–40 字符）、`validatePassword`（≥8 字符且 ≤72 字节）、`validateAssignableRole`（8 个内置角色）、`selfChangeError` / `lastBossError` 保护、`CreateUser`、`UpdateUser`、`ResetUserPassword`、`ChangePassword` |
| 鉴权 | `internal/platform/middleware.go` 新增 `UserGuardMiddleware(db)`，挂于 `AuthMiddleware` 之后：每请求按数据库当前账号校验，账号不存在/已停用返回 401，角色与用户名以数据库为准写回 Claims |
| 权限 | 新增 `user:manage`（仅 `boss`，加入 `allPerms`）；账号写接口要求 `user:manage`；`POST /api/v1/auth/password` 任意已登录角色可用 |
| DTO | `pkg/dto/dto.go`：`User` 增 `active`、`created_at`；新增 `CreateUserRequest`、`UpdateUserRequest`、`ResetPasswordRequest`、`ChangePasswordRequest` |
| 路由 | `POST /api/v1/users`（201）、`PATCH /api/v1/users/:id`、`POST /api/v1/users/:id/reset-password`、`POST /api/v1/auth/password`；`GET /api/v1/users` 默认仅启用账号，`?include_inactive=1` 返回全部 |
| 桌面端 | `cmd/desktop/view_users.go` 与侧栏「运营增强 → 账号管理」：KPI（账号总数/启用账号/我的账号/角色数量）、修改我的密码、新建账号、账号维护（目标账号 + 新角色调整、重置密码）、账号列表（用户名/姓名/角色/状态/创建时间/操作停用·启用）；`api.go` 新增 `CreateUser`、`UpdateUser`、`ResetUserPassword`、`ChangePassword`、`UsersAll`；`app.go` 新增 `accounts` 列表信号与 10 个表单信号，按 `user:manage` 加载并重置；所有人可见自助改密，管理区仅 `user:manage` 渲染 |
| 快照 | 新增 `docs/snapshots/22-users.png`（共 22 张） |
| 文档 | 双语 README 增补「运营增强 · 账号管理」模块行、目录树说明与路线图；`docs/design.md` 权限表与接口设计补充账号/密码与鉴权守卫说明 |

## 2. 口径与保护

- **用户名**：2–32 位字母、数字、下划线、点或短横线；查重不区分大小写（含软删除记录），重复返回 409；创建后不可修改。
- **姓名**：去首尾空白后 1–40 字符；**角色**：8 个内置角色（boss / supervisor / worker / inspector / warehouse / processor / sales / employee）。
- **密码**：至少 8 个字符且不超过 bcrypt 上限 72 字节；初始密码、重置密码与自助改密同一口径；示例账号默认密码 `mancha123` 仍可用于首次登录。
- **管理员重置**：仅更新密码哈希；旧密码立即失效，新密码可登录。
- **自助改密**：必须校验原密码（错误返回 400）；新旧密码相同返回 400；成功后旧密码不可登录。
- **自我保护**：管理员不能停用当前登录账号，也不能修改当前登录账号的角色；若目标账号是当前唯一启用的场长/老板，阻止停用或降级（错误信息「至少保留一个启用的场长/老板账号」）。
- **即时性**：停用或删除账号后既有令牌立即返回 401；角色调整后同一令牌立即按新角色鉴权（菜单显示需重新登录刷新）。
- **审计**：`user.create`、`user.update`、`user.reset_password`、`auth.change_password` 写 `audit_logs`，详情只含用户名/姓名/角色/启停用，**不记录密码明文**。
- **用户列表语义**：`GET /api/v1/users` 默认只返回启用账号，供任务责任人、检查被检查人等下拉使用；账号管理页通过 `?include_inactive=1` 获取全量账号以展示与恢复停用账号。

## 3. 验证结果

- `gofmt -l` 无输出；`go vet ./...`、`go build ./...` 通过；`GOOS=darwin GOARCH=arm64 go build ./cmd/desktop` 交叉编译通过。
- `go test ./...` 全绿，含新增：
  - `internal/platform/users_test.go`：`TestNormalizeUsername`、`TestNormalizeDisplayName`、`TestValidatePassword`、`TestValidateAssignableRole`、`TestSelfChangeError`、`TestLastBossError`；
  - `cmd/desktop/users_view_test.go`：`TestUsersPageView`、`TestUsersPageViewReadOnly`、`TestAccountLabels`（含 `ensureUserDefaults` 预选与停用标签）；
  - `cmd/desktop/users_integration_test.go`：`TestUsersManagementAgainstServer`。
- 14 个 `AgainstServer` 契约测试全部 PASS（含新增账号管理契约测试与既有 M4 检查整改回归）。
- `scripts/smoke.sh` exit=0，新增 M15 段实测：新建 201、重复 409、非法角色/短密码/非法用户名 400、worker 改角色前 cockpit 403 → 调整 supervisor 后同一令牌 200、自我停用/改角色 400、不存在 404、重置密码后旧密码 401 新密码可登录、自助改密错误旧密码/同密码 400、停用后旧令牌与登录均 401、worker 建号/改号 403、employee 重置 403、employee 改密错误旧密码 400、审计 `user.create` 不包含密码明文。
- 重启服务后 `/healthz` 正常；快照 `22-users.png` 渲染正常（KPI、改密、新建、账号维护、账号列表五块完整）。

## 4. 说明与边界

- 账号仅支持停用/启用，不提供物理删除或软删除接口，保留历史留痕与业务引用。
- 不提供自助注册、忘记密码、邮件/短信验证；按农场内网场景由管理员建号与重置密码。
- 自助改密不吊销现有 JWT（令牌在过期或账号停用前仍有效）；角色调整服务端即时生效，桌面端菜单/按钮的权限集合仍来自登录响应，重新登录后刷新。
- 密码策略仅约束长度（≥8 字符且 ≤72 字节），未做复杂度与历史密码校验。
- `user:manage` 仅授予 `boss`；`supervisor` 等角色可读取启用账号列表用于指派（沿袭原有 `platform:read` 行为），但不能创建、修改、重置账号，也不能看到停用账号。
- 「账号管理」入口对所有角色可见：普通角色仅显示「修改我的密码」与权限提示，不渲染任何账号管理控件。
