# 批次 0 · 原型验证 Gate 报告

对应 `design.md` 第 12 章「里程碑 1：原型验证（1–2 周）」与第 13 章风险应对中的 **Go / MyGo 路线 Gate**。
本批次结论：**Gate 通过（有条件）**——MyGo 原生 UI 的表格、表单、看板、无窗口测试、Windows 构建与 macOS 交叉编译均验证可用；Gin + PostgreSQL + JWT/RBAC + SSE 最小链路端到端打通；真实窗口进程可启动，但当前执行环境为无交互桌面会话，未完成人工交互验收与安装包打包。

## 1. 验证目标与结果

| Gate 验证项 | 结果 | 证据 |
| --- | --- | --- |
| MyGo 原生 UI 表格（地块/品种/周计划/任务） | 通过 | `cmd/desktop/views.go`、`docs/snapshots/02-plots.png`、`03-plans.png`、`04-tasks.png` |
| MyGo 原生 UI 表单（登录、任务单） | 通过 | 视图测试 `TestLoginViewValidation`、`TestPagesRenderAndNavigate`；`docs/snapshots/01-login.png`、`04-tasks.png` |
| MyGo 原生 UI 看板（KPI + 预警列表） | 通过 | `docs/snapshots/05-dashboard.png`；`ui.Tester` 断言 75% / 断档预警等文本 |
| 无 WebView 约束 | 满足 | 全工程仅引入 `github.com/egoist/mygo` 的 `ui` + `style` 包，未创建 Web 窗口/页面，无 HTML/JS 资源 |
| Windows 构建与运行 | 通过 | `go build ./cmd/desktop` 生成 `bin/desktop.exe`（约 24 MB）；进程启动存活（约 76 MB 内存，`Console` 会话） |
| 双平台可移植（macOS） | 通过（仅交叉编译） | `GOOS=darwin GOARCH=arm64 go build ./cmd/desktop` 成功（约 22 MB）；未在 macOS 实机运行/打包 |
| Gin + PostgreSQL 最小链路 | 通过 | `bash scripts/smoke.sh`：`/healthz`、登录、`/me`、`/plots`、`/varieties`、`/plans`、`/tasks`、`/dashboard/summary` 全部 200 |
| JWT + RBAC | 通过 | `worker` 调用 `POST /api/v1/tasks` 返回 `403 {"code":40301,...}`；`boss` 成功；`internal/platform` 单测覆盖权限矩阵 |
| SSE 预警链路 | 通过 | `smoke.sh` 捕获 `event: hello` 与 `event: task/data: {"type":"task.created",...}`；15s 心跳；客户端断线 2s 重连；契约测试断言客户端收到 `task.created` |
| 幂等写入 | 通过 | 相同 `Idempotency-Key` 两次 `POST /api/v1/tasks` 返回同一任务 ID（`first=7 replay=7`、契约测试 `first.ID == second.ID`）；不同路径复用同一 Key 返回 409 |
| 自动迁移与种子数据 | 通过 | 首次启动自动 `CREATE DATABASE farm_platform` → 执行 `migrations/0001_init.sql` → 写入 4 用户、4 地块、8 品种、9 条周计划、6 条任务、2 条执行记录 |
| 桌面端 ↔ 后端契约 | 通过 | `go test ./cmd/desktop -run TestAPIClientAgainstRunningServer -v`：登录、基础数据、周计划、SSE、幂等建单、看板汇总全部通过 |
| 单元测试 | 通过 | `go test ./...`：`cmd/desktop`、`internal/plan`、`internal/platform` 全部通过 |

## 2. 本批次交付内容

- **工程骨架**：`cmd/server`、`cmd/desktop`、`internal/*`（platform / plan / task / performance 已实现，M1/M4/M6–M12 为占位包）、`pkg/{dto,errs,validate,sse}`、`migrations/`、`deploy/`、`scripts/`、`docs/`。
- **M0 平台基础（Gate 子集）**：配置加载、GORM 连接与自动建库、迁移器、bcrypt 密码、JWT、RBAC 权限表、`Idempotency-Key` 幂等中间件、审计日志、统一响应与错误码。
- **M2 周计划（只读）**：按 ISO 周查询；供应判定规则 `可供应量 = 在田可采收量 + 安全库存`，`< 周需求` 为断档（给出缺口 kg），`< 周需求 + 安全库存` 为偏紧。
- **M3 任务（列表 + 创建）**：校验、逾期/逾期完成判定、审计、SSE 推送。
- **M5 绩效看板**：SQL/只读计算——叶菜周供应达成率、断档次数、任务按时完成率、逾期未完成任务、执行记录完成率；损耗率、质量合格率、试种成功率返回 `null` 并在界面标注「P1 接入」。
- **桌面端（Gate 四类界面 + 登录 + 顶栏）**：地块/品种列表、周滚动计划表格、任务表单与列表、绩效看板、业务周切换、SSE 状态与实时事件提示。
- **测试资产**：单测（权限、JWT、ISO 周、供应判定边界）、视图测试（无窗口）、快照测试（`docs/snapshots/*.png`）、后端冒烟脚本、客户端契约测试。

## 3. 已知限制与风险

1. **真实窗口人工验收未完成**：当前会话截屏为黑屏（无交互桌面），仅验证进程存活与无窗口渲染快照；需在带显示器的 Windows / macOS 上人工过一遍登录→四页→建单→SSE 提示。
2. **打包/安装包未验证**：仅验证 `go build` 产物与 macOS 交叉编译，尚未使用 MyGo CLI 生成安装包（Windows installer / macOS app bundle）。
3. **看板未使用图表控件**：Gate 阶段用 KPI 卡片 + 预警列表；`ui.Chart` 等图表组件尚未验证，P0 后期再评估。
4. **P0 业务闭环尚不完整**：M1 需求、M2 计划编辑/发布、M3 执行记录与批次码/图片上传、M4 检查整改与复查销项、M5 绩效明细/奖惩依据尚未实现，目前为 Gate 原型。
5. **安全基线**：默认 JWT 密钥与演示密码仅用于本地开发；TLS、令牌刷新、上传大小限制、SSE 连接数限制在部署批次补齐。
6. **任务指标口径**：任务按时完成率/逾期数统计全部任务（不按周过滤），避免跨周任务漏计；看板说明已同步。
7. **时间/时区**：日期按本机时区（Asia/Shanghai 开发环境）处理；后续如部署到萨尔瓦多需统一业务时区口径。

## 4. 下一批次建议（批次 1 · P0 闭环）

1. **M1 需求与订单**：需求简表录入、按周汇总；只输出需求，不直接改计划。
2. **M2 计划**：计划行新增/编辑、发布（发布后按计划生成任务单）、计划书。
3. **M3 执行**：执行记录（批次码、投入品、拍照压缩上传、异常）；任务状态流转（待办→进行中→完成）。
4. **M4 检查整改**：检查表、问题登记、整改期限、复查销项、异常升级。
5. **M5 绩效**：周复盘入口、奖惩依据导出；接上执行记录完成率与质量指标。
6. **工程**：M0 补齐用户/角色管理、附件、配置；后端集成测试（httptest + 测试库）；桌面端人工验收脚本与打包。
