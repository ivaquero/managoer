# 萨尔瓦多农场管理平台 · farm-platform

按 `../design.md` 分批次构建的 Go 全栈实现：**MyGo 原生桌面 UI（无 WebView）+ Gin 后端 + PostgreSQL + SSE 预警**。

当前进度：**批次 0 · 原型验证 Gate 已完成**（`docs/gate-report.md`）；**批次 1 · M1 需求与汇总已完成**（`docs/batch-1-m1-report.md`）；**批次 2 · M2 生产计划（引用 M1 需求汇总）已完成**（`docs/batch-2-m2-report.md`，设计见 `docs/m2-demand-ref-design.md`）；**批次 3 · M3 农事执行（执行记录、批次码、拍照上传、任务状态流转）已完成**（`docs/batch-3-m3-report.md`）。

## 目录结构

```text
farm-platform/
├─ cmd/
│  ├─ server/          # Gin 后端（模块化单体）
│  └─ desktop/         # MyGo 原生桌面端（登录 + 四类界面 + REST/SSE 客户端 + 无窗口视图测试）
├─ internal/
│  ├─ platform/        # M0：配置、数据库/迁移、用户与 JWT/RBAC、幂等、审计、seed、SSE 端点
│  ├─ demand/          # M1：需求简表录入/修改/软删除 + 周需求汇总
│  ├─ plan/            # M2：周计划聚合、草稿实时引用 M1 / 发布冻结快照、漂移检测、计划行 CRUD、发布状态机与幂等任务生成
│  ├─ task/            # M3：任务列表/创建/状态流转、执行记录（批次码唯一、照片、实际采收回写）、SSE 推送
│  ├─ upload/          # M3：图片上传（multipart、类型/5MB 校验、SHA-256 去重、本地存储与 /uploads 静态访问）
│  ├─ performance/     # M5：绩效看板（只读 SQL 汇总）
│  └─ inspection/ inventory/ sales/ processing/ training/ people/ trial/ report/  # P1/P2 预留占位
├─ pkg/
│  ├─ dto/             # 前后端共享结构体
│  ├─ errs/            # 统一错误码
│  ├─ validate/        # 入参校验
│  └─ sse/             # 进程内 SSE 订阅/广播中心
├─ migrations/         # PostgreSQL 迁移（embed，按文件名顺序执行）
├─ scripts/smoke.sh    # 最小链路冒烟脚本
├─ docs/               # Gate 报告与无窗口渲染快照
└─ deploy/             # 环境变量样例与备份脚本
```

## 快速开始（Windows / 开发环境）

前置：Go 1.27+、PostgreSQL（本机 `psql` 可用）。

```bash
# 1) 启动 PostgreSQL（任意可用实例即可；后端会自动创建 farm_platform 库并迁移）
#    本仓库开发期使用项目本地集群：<repo>/.dev/pgdata，端口 5432，trust 认证
postgres -D ../.dev/pgdata -p 5432

# 2) 启动后端（默认 :8080，默认 DSN postgres://postgres@127.0.0.1:5432/farm_platform?sslmode=disable）
cd farm-platform
go run ./cmd/server

# 3) 启动桌面端（MyGo 原生 UI，无 WebView）
go run ./cmd/desktop
#    后端地址可用环境变量 FARM_API 覆盖，默认 http://127.0.0.1:8080
```

演示账号（seed 自动写入，初始密码 `farm123456`）：

| 用户名 | 姓名 | 角色 | 权限要点 |
| --- | --- | --- | --- |
| boss | 陈场长 | 场长/老板 | 全部权限（含执行管理 `exec:manage`、审计查看） |
| supervisor | 林主管 | 生产主管 | 需求管理、计划管理、任务创建/执行、执行记录管理（`exec:manage` 可代填报/修改/删除/重开）、看板 |
| worker | 阿明 | 分区责任人 | 查看计划/任务/看板；接收/流转本人任务（`task:execute`）、填执行记录、拍照上传（`exec:create`）；**不能**创建任务/管理计划/录入需求（403） |
| inspector | 小周 | 检查员 | 查看计划/任务/执行记录/看板（只读，无 `exec:create`） |
| employee | 小李 | 普通员工 | 仅查看**指派给自己**的任务与本人执行记录；可填报本人任务执行记录、上传照片 |
| sales | 苏小莉 | 销售 | 查看 + 录入/维护需求（M1） |
| processor | 何师傅 | 加工/餐饮 | 查看 + 录入/维护需求（M1） |

## 已实现接口（Gate 范围）

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/healthz` | 公开 | 健康检查（含 DB ping 与 SSE 连接数） |
| POST | `/api/v1/auth/login` | 公开 | 登录，签发 JWT（默认 12h） |
| GET | `/api/v1/me` | 登录 | 当前用户 |
| GET | `/api/v1/users` | 登录 | 用户列表（任务表单责任人/检查人选项） |
| GET | `/api/v1/demands?week=YYYY-Www` | `demand:view` | 需求明细（M1，默认当前 ISO 周） |
| GET | `/api/v1/demands/summary?week=YYYY-Www` | `demand:view` | 周需求汇总：按品种合计并按销售/加工/餐饮/其他拆分 |
| POST | `/api/v1/demands` | `demand:manage` | 录入需求；支持 `Idempotency-Key`；写审计 |
| PATCH | `/api/v1/demands/:id` | `demand:manage` | 修改需求（来源/品种/数量/备注） |
| DELETE | `/api/v1/demands/:id` | `demand:manage` | 软删除需求并写审计 |
| GET | `/api/v1/plots` | 登录 | 地块列表（含责任人） |
| GET | `/api/v1/varieties` | 登录 | 品种列表（类别、梯队、安全库存） |
| GET | `/api/v1/plans?week=YYYY-Www` | `plan:view` | 周计划聚合：周状态/版本、需求引用（草稿 `live` / 已发布 `snapshot` + 漂移）、品种供需对比 `supply[]`、计划行 `rows[]` |
| POST | `/api/v1/plans` | `plan:manage` | 草稿周新增计划行（已发布周返回 409）；写审计 `plan.row.create` |
| PATCH | `/api/v1/plans/:id` | `plan:manage` | 修改草稿周计划行；写审计 `plan.row.update` |
| DELETE | `/api/v1/plans/:id` | `plan:manage` | 软删除草稿周计划行；写审计 `plan.row.delete` |
| POST | `/api/v1/plan-weeks/:week/publish` | `plan:manage` | 发布（请求体 `{"version":N}`）：冻结 M1 需求快照、生成采收任务（`source_key` 幂等）、状态置已发布；版本冲突 409 |
| POST | `/api/v1/plan-weeks/:week/unpublish` | `plan:manage` | 撤回发布：已发布 → 草稿，保留快照与已生成任务 |
| POST | `/api/v1/plan-weeks/:week/refresh-demand` | `plan:manage` | 已发布周按最新 M1 汇总与安全库存重写需求快照（不改计划行），审计 `plan.demand.refresh` |
| GET | `/api/v1/tasks?week=YYYY-Www` | `task:view` | 任务列表（含逾期标记、执行记录数/累计完成量/最近执行日期；week 可选；普通员工仅本人任务） |
| POST | `/api/v1/tasks` | `task:create` | 创建任务；支持 `Idempotency-Key`；写审计；推送 SSE `task` 事件 |
| PATCH | `/api/v1/tasks/:id/status` | `task:execute` | 任务状态流转：`pending→in_progress→done`；`done→in_progress` 仅 `exec:manage`；责任人只能操作本人任务；采收任务完成同步计划行实际采收；写审计 `task.status` |
| GET | `/api/v1/executions?task_id=&week=&from=&to=` | `exec:view` | 执行记录列表（含任务标题/类型/状态、填报人；普通员工仅本人填报或本人任务下的记录） |
| POST | `/api/v1/tasks/:id/executions` | `exec:create` | 填报执行记录（批次码留空自动生成 `SC-{YYMMDD}-{任务ID}-{序号}`；手填全局唯一，冲突 409）；照片须为已上传 `/uploads/` 地址（最多 9 张）；首次填报自动将待办任务置为进行中；采收记录合计回写 `planting_plans.actual_harvest_kg`；支持 `Idempotency-Key`；写审计 `execution.create` |
| PATCH | `/api/v1/executions/:id` | `exec:create` | 修改执行记录（仅填报人本人或 `exec:manage`）；同步实际采收；写审计 `execution.update` |
| DELETE | `/api/v1/executions/:id` | `exec:create` | 软删除执行记录（仅填报人本人或 `exec:manage`）；同步实际采收（合计为 0 时置空回退预计量）；写审计 `execution.delete` |
| POST | `/api/v1/uploads` | `exec:create` | multipart 字段 `file` 上传图片（JPG/PNG/WebP/GIF，≤5MB）；SHA-256 去重；写入 `upload_files`；返回 `{url,name,mime,size_bytes,sha256}` |
| GET | `/uploads/<YYYY/MM/文件名>` | 公开 | 上传图片静态访问（本地目录由 `FARM_UPLOAD_DIR` 指定） |
| GET | `/api/v1/dashboard/summary?week=` | `dashboard:view` | 绩效看板（只读业务数据实时计算；供应量“实际采收优先”：计划行已回写实际值取实际，否则取预计） |
| GET | `/api/v1/events?topics=warning,task,rectification` | 登录 | SSE 长连接：`hello` + 事件 + 15s 心跳，断线由客户端自动重连 |

统一响应：`{"code":0,"message":"ok","data":...}`；错误：`{"code":40001,"message":"..."}`（错误码见 `pkg/errs`）。

## 桌面端原型（Gate 四类界面）

- **登录页**：账号密码校验、错误提示。
- **需求与汇总**（M1，登录后默认页）：录入需求表单（来源/品种/数量/备注）、周需求汇总表（按来源拆分+合计）、需求明细与删除；按权限显隐操作入口。
- **地块与品种**：两张原生表格（可排序列、可调列宽）。
- **周滚动计划**（M2）：草稿态实时引用 M1 汇总、已发布态读取冻结快照并提示需求漂移；品种供需对比表（需求四来源拆分 / 安全库存 / 计划可采收 / 可供应量 / 缺口 / 状态 / 未排产·无需求·需求变化标记）；计划行明细与草稿态增/改/删表单（实时缺口提示）；发布确认、撤回发布、刷新需求快照（按 `plan:manage` 显隐）。
- **任务与执行**（M3）：新建任务单表单；任务列表（可点选行，显示状态/逾期/执行记录数/备注）；选中任务详情面板（状态流转按钮：开始执行 / 完成任务 / 管理角色可重新打开；填报入口）；执行记录填报表单（批次码留空自动生成、执行日期、完成数量、投入品、异常说明、现场照片——系统选择器选图或拖拽上传、缩略图预览与移除、客户端压缩至 500KB 内后上传、最多 9 张）；执行记录列表（批次码/日期/数量/异常/照片数/填报人，选中行可载入编辑或删除，仅填报人本人或管理角色）。按权限显隐：检查员只读、普通员工仅本人任务可填报。
- **绩效看板**：8 个 KPI 卡片（叶菜周供应达成率——第一梯队有需求品种口径、断档次数——按品种计数、任务按时完成率、逾期未完成任务、执行记录完成率；损耗率/质量合格率/试种成功率占位标注 P1 接入）+ 预警与待办列表（断档/偏紧/需求漂移/逾期），并注明实际采收优先口径。
- 顶栏：业务周选择、SSE 实时连接状态、最新实时事件、当前用户/角色、退出登录。

## 测试与验证

```bash
go test ./...                                   # 单元测试 + 视图测试 + 无窗口渲染快照
go test ./cmd/desktop -run TestSnapshots        # 重新生成 docs/snapshots/*.png
bash scripts/smoke.sh                           # 后端最小链路冒烟（需先启动 server）
go test ./cmd/desktop -run 'TestAPIClientAgainstRunningServer|TestM2PlanLifecycleAgainstServer|TestM3ExecutionLifecycleAgainstServer' -v   # 桌面端客户端 ↔ 真实后端契约测试（M1/M2/M3）
GOOS=darwin GOARCH=arm64 go build -o /tmp/farm-desktop-darwin-arm64 ./cmd/desktop   # macOS 交叉编译验证
```

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `FARM_ADDR` | `:8080` | 后端监听地址 |
| `FARM_DATABASE_URL` | `postgres://postgres@127.0.0.1:5432/farm_platform?sslmode=disable` | PostgreSQL DSN；库不存在时自动创建（开发便利） |
| `FARM_JWT_SECRET` | `farm-dev-secret-change-me` | JWT 签名密钥，**生产必须修改** |
| `FARM_TOKEN_TTL_HOURS` | `12` | 令牌有效期（小时） |
| `FARM_UPLOAD_DIR` | `./uploads` | 图片本地存储目录（`GET /uploads/...` 静态访问）；后续可替换为 S3 兼容对象存储 |
| `FARM_API` | `http://127.0.0.1:8080` | 桌面端访问的后端地址 |

## 进度与下一批次

- 已完成：批次 0（原型 Gate，`docs/gate-report.md`）；批次 1 · M1 需求与汇总（`docs/batch-1-m1-report.md`）；批次 2 · M2 生产计划（`docs/batch-2-m2-report.md`）；批次 3 · M3 农事执行（`docs/batch-3-m3-report.md`）。
- 下一步（P0 顺序）：**M4 检查整改**（检查单、整改闭环、复检、SSE `rectification` 事件）→ M5 绩效明细（按人/地块/品种的损耗率、质量合格率、试种成功率，替换看板占位）。
- 之后：批次 4 · P1（M6–M11）、批次 5 · P2（M12–M13）。

更完整的验证结论、已知限制见 `docs/gate-report.md`、`docs/batch-1-m1-report.md`、`docs/batch-2-m2-report.md` 与 `docs/batch-3-m3-report.md`。
