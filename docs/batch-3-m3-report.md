# 批次 3 · M3 农事执行交付报告（执行记录、批次码、拍照上传、任务状态流转）

日期：2026-12-21
范围：按 `design.md` 与 P0 顺序实施 M3 农事执行：执行记录（批次码、投入品、拍照、异常、执行日期/数量）、批次码唯一性与自动生成、图片上传与本地存储、任务状态流转与执行率口径、采收实际产量回写、桌面端「任务与执行」页重构，以及相应的单测、视图测试、快照、冒烟、契约测试与文档。

## 1. 交付物一览

| 层 | 文件 | 变更 |
| --- | --- | --- |
| 迁移 | `migrations/0004_execution.sql`（新） | `execution_records` 增加 `work_date DATE NOT NULL DEFAULT CURRENT_DATE`、`quantity_kg NUMERIC(10,2) NOT NULL DEFAULT 0`；索引 `idx_exec_task`、`idx_exec_work_date`；部分唯一索引 `uq_exec_batch_code (batch_code) WHERE batch_code <> '' AND deleted_at IS NULL`；`planting_plans` 增加 `actual_harvest_kg NUMERIC(10,2)`；新增 `upload_files` 表与 `idx_upload_sha` |
| 模型/配置 | `internal/platform/models.go`、`config.go`、`auth.go` | `PlantingPlan.ActualHarvestKg`、`ExecutionRecord.WorkDate/QuantityKg`、`UploadFile`；`FARM_UPLOAD_DIR`（默认 `./uploads`）；权限点 `task:execute`、`exec:view`、`exec:create`、`exec:manage` 与角色赋权 |
| 上传 | `internal/upload/upload.go`（新） | `POST /api/v1/uploads`（multipart 字段 `file`，JPG/PNG/WebP/GIF，≤5MB）；SHA-256 去重；本地目录 `YYYY/MM/<sha12>-<rand>.<ext>`；写 `upload_files` 与审计 `upload.create`；`GET /uploads/*` 静态访问 |
| 任务 | `internal/task/task.go`、`execution.go`（新） | 任务列表增加执行聚合与普通员工数据范围；`PATCH /tasks/:id/status` 状态机；执行记录 `GET/POST/PATCH/DELETE`；批次码自动生成/唯一冲突 409；照片地址校验；任务自动开始；实际采收回写；SSE 与审计 |
| 计划 | `internal/plan/plan.go` | `plannedHarvestByVariety` 改为 `SUM(COALESCE(actual_harvest_kg, expected_harvest_kg))`（实际采收优先），并在 `SupplyRow` 返回 `actual_harvest_kg`、在 `PlanRow` 返回 `actual_harvest_kg` |
| 看板 | `internal/performance/performance.go` | 复核执行率/逾期口径（已完成任务中带执行记录的比例、完成日期 ≤ 截止日期为按时）；无逻辑改动 |
| 种子 | `internal/platform/seed.go` | 两条种子执行记录补齐 `work_date`/`quantity_kg`，并同步对应计划行 `actual_harvest_kg`（150 / 30）；新增 `employee`（小李，普通员工）演示账号 |
| 服务入口 | `cmd/server/main.go` | 启动时创建上传目录、`MaxMultipartMemory=8MB`、注册 upload 路由与静态目录 |
| 桌面端 | `cmd/desktop/api.go`、`app.go`、`view_execution.go`（新）、`imageutil.go`（新）、`views.go` | 上传（multipart）、执行记录、任务状态 API；执行记录表单/批次码/日期/数量/投入品/异常/照片（选择器 + 拖拽、缩略图、移除、上传中态）；任务详情与状态按钮；执行记录列表与选中行编辑/删除；客户端图片压缩（长边 ≤1600、JPEG 质量递减至 ≤500KB）；按权限显隐与普通员工范围提示 |
| 测试 | `internal/task/execution_test.go`、`internal/upload/upload_test.go`、`cmd/desktop/execution_view_test.go`、`cmd/desktop/imageutil_test.go`、`cmd/desktop/execution_integration_test.go`（均新） | 校验纯函数、角色权限矩阵、上传拒绝/类型识别、压缩算法、执行表单/编辑/移除/照片上限/只读角色/责任人范围视图测试、M3 真实后端契约测试 |
| 冒烟 | `scripts/smoke.sh` | 追加 M3 段落：上传/静态访问/去重/非法类型、执行记录（自动批次码/照片/重复批次码 409/编辑/删除）、状态流转与重开权限、检查员只读、普通员工范围 |
| 文档/快照 | `README.md`、`docs/snapshots/*.png` | 接口表、账号表、桌面端说明、测试命令、环境变量、进度；重新生成快照（含 M3 任务与执行页） |

## 2. 关键设计与口径

### 2.1 数据模型

- **执行记录** `execution_records`：`task_id`、`batch_code`、`input_items`、`photos`（JSONB 字符串数组，存 `/uploads/...` 地址）、`abnormal`、`work_date`（执行日期，默认当天，不允许晚于今天）、`quantity_kg`（本次完成量，≥0，两位小数）、`recorded_by`、软删除 `deleted_at`、`version`。
- **批次码**：留空自动生成 `SC-{YYMMDD}-{任务ID}-{两位序号}`（按任务+执行日期计数并探测冲突）；手填 1–40 字，禁止空格与斜杠。全局唯一由部分唯一索引 `uq_exec_batch_code` 保证（`batch_code <> '' AND deleted_at IS NULL`），冲突返回 409「批次码已存在，请更换」。
- **照片**：业务表只存已上传文件 URL（最多 9 张）。`upload_files` 登记 `url/name/mime/size_bytes/sha256/uploaded_by`；相同内容（SHA-256 + MIME）复用已有 URL 与文件；服务端仅接受 `http.DetectContentType` 判定为 `image/jpeg|png|webp|gif` 的内容，大小上限 5MB（413）。本地存储路径 `FARM_UPLOAD_DIR/YYYY/MM/<sha 前 12 位>-<随机 6 字节>.<ext>`，`GET /uploads/...` 由 Gin 静态提供。
- **计划行实际采收** `planting_plans.actual_harvest_kg`：由该计划行关联的 `采收` 任务的全部未删除执行记录 `quantity_kg` 合计决定；任一记录增/改/删或采收任务完成时同步：
  - 合计 `> 0` → 写为合计值；
  - 合计 `= 0` → 置 `NULL`，供应量回退使用 `expected_harvest_kg`。
  幂等更新仅在值发生变化时递增 `version`。

### 2.2 供应量口径（实际采收优先）

`plannedHarvestKg = Σ COALESCE(actual_harvest_kg, expected_harvest_kg)`（按周 × 品种）。`SupplyRow.PlannedHarvestKg` 即该有效值，同时新增 `SupplyRow.ActualHarvestKg`（实际值合计）与 `PlanRow.ActualHarvestKg`（可空）便于展示与核对。可供应量、缺口、供应达成率、断档数沿用 M2 公式与「无需求品种不计入分母」口径。

### 2.3 任务状态机与权限矩阵

- 状态：`pending`（待办）→ `in_progress`（进行中）→ `done`（已完成）；`done → in_progress`（重新打开）仅 `exec:manage`；不支持退回 `pending`（409）；同状态重复请求幂等返回当前任务。
- 完成写 `completed_at = now()`；重新打开清空 `completed_at`；按时完成率沿用 `completed_at::date <= due_date`。
- 首次为 `pending` 任务填报执行记录时，任务自动置为 `in_progress`（不写 `completed_at`）。
- 操作授权：具备 `exec:manage`（boss、supervisor）可操作/代填报任意任务；其他角色（worker、employee）只能操作指派给自己的任务，否则 403。执行记录的修改/删除限填报人本人或 `exec:manage`。
- 普通员工（employee）数据范围：任务列表仅返回 `assignee_id = 本人`；执行记录列表仅返回本人填报或本人任务下的记录；填报/上传需任务为本人。
- 权限矩阵：

| 权限点 | boss | supervisor | worker | inspector | employee | sales / processor | warehouse |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `task:view` | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | — |
| `task:create` | ✓ | ✓ | — | — | — | — | — |
| `task:execute` | ✓ | ✓ | ✓ | — | ✓ | — | — |
| `exec:view` | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | — |
| `exec:create` | ✓ | ✓ | ✓ | — | ✓ | — | — |
| `exec:manage` | ✓ | ✓ | — | — | — | — | — |

### 2.4 执行率与看板口径（复核结论）

- 执行记录完成率 = `完成且存在未删除执行记录的任务数 / 已完成任务数`（M0 已定义 SQL，M3 执行记录落地后数据来源生效，口径不变）。
- 任务按时完成率 = `完成后 completed_at::date <= due_date 的任务数 / 已完成任务数`；逾期未完成 = `pending/in_progress 且 due_date < CURRENT_DATE`；均统计全部任务（含跨周）。
- 看板底部口径说明补充「实际采收优先」与执行记录/按时完成率定义。

### 2.5 审计与实时事件

- 审计动作：`upload.create`、`execution.create`、`execution.update`、`execution.delete`、`task.status`（`detail` 含 `from/to/title` 或批次码、日期、数量、照片数、异常标记）。
- SSE：`task.executed`、`task.execution.updated`、`task.execution.deleted`、`task.completed`、`task.status`、`warning/plan.harvest.actual`（采收实际回写提示），继续沿用 `task`/`warning` 主题与客户端 2s 重连。

### 2.6 客户端图片压缩

`prepareImageForUpload`：读取本地图片，≤500KB 原样上传；超过时解码后按 1600→1200→900→640 逐级区域平均缩小，并以 JPEG 质量 82→72→62→50→40 编码，取首个 ≤500KB 结果（命名改为 `.jpg`）；超大的 WebP/GIF 提示先转 JPG/PNG；无法解码或压缩后仍超限给出明确错误。上传逐张进行，单张失败不影响其余，完成后汇总提示并刷新表单缩略图；上传中禁用选择与提交。

## 3. 接口清单（M3 新增/扩展）

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/v1/uploads` | `exec:create` | multipart `file` 上传图片，返回 `{url,name,mime,size_bytes,sha256}`（201） |
| GET | `/uploads/YYYY/MM/<file>` | 公开 | 本地图片静态访问 |
| GET | `/api/v1/tasks?week=` | `task:view` | 追加 `completed_at`、`execution_count`、`last_execution_date`、`executed_kg`；普通员工仅本人任务 |
| PATCH | `/api/v1/tasks/:id/status` | `task:execute` | 请求体 `{"status":"in_progress"|"done"}`；返回更新后的 `TaskDTO` |
| GET | `/api/v1/executions?task_id=&week=&from=&to=` | `exec:view` | 执行记录列表（按执行日期倒序） |
| POST | `/api/v1/tasks/:id/executions` | `exec:create` | 填报执行记录（201；支持 `Idempotency-Key`） |
| PATCH | `/api/v1/executions/:id` | `exec:create` | 部分字段修改 |
| DELETE | `/api/v1/executions/:id` | `exec:create` | 软删除，返回 `{id,deleted:true}` |

`GET /api/v1/plans` 的 `supply[]` 新增 `actual_harvest_kg`，`rows[]` 新增 `actual_harvest_kg`（可空）。

## 4. 验收对照

| 验收点 | 结果 | 证据 |
| --- | --- | --- |
| 执行记录含批次码、投入品、拍照、异常、执行日期与数量 | 通过 | 迁移 0004、`ExecutionRecordDTO`、桌面端表单、契约测试 `rec1/rec2`、冒烟 M3 段 |
| 批次码唯一；留空自动生成；冲突可读错误 | 通过 | `uq_exec_batch_code` 部分唯一索引 + 预检 + 唯一冲突兜底；冒烟「duplicate batch_code => http 409」；单测 `TestNormalizeBatchCode` |
| 图片上传：类型/大小限制、SHA-256 去重、静态访问 | 通过 | `internal/upload` 单测；冒烟上传/GET 200/去重/非图片 400；契约测试 5MB+1 拒绝与字节一致性 |
| 客户端压缩到 300–500KB 目标 | 通过 | `imageutil_test.go` 大 PNG 压缩为 ≤500KB JPEG 并验证尺寸/可解码；小图原样直传 |
| 任务状态流转 pending→in_progress→done、完成时间、重开权限 | 通过 | `SetStatus` 单测权限 + 冒烟状态流转段 + 契约测试（worker done、worker reopen 403、supervisor reopen 成功、pending 拒绝） |
| 首次填报自动开始任务、任务列表执行聚合 | 通过 | 契约测试断言 `status=in_progress`、`execution_count=1`、`executed_kg=7.5`；冒烟输出 |
| 实际采收回写与供应量实际优先；删除记录回退 | 通过 | 契约测试 7.5→10→12→4.5→删除归零回退 25；单测 `TestValidateQuantity` 等 |
| 执行记录完成率/按时完成率口径可用 | 通过 | `performance` 口径复核；冒烟看板输出 `exec_record_rate=1`、`task_on_time_rate=0.5` |
| 角色权限：责任人/普通员工可填报本人任务；检查员只读；管理角色可代操作 | 通过 | 角色权限单测 `TestRoleExecutionPerms`；视图测试 `TestExecutionRolePermissions`；冒烟 RBAC 段；契约测试检查员/普通员工范围 |
| 桌面端填报与照片上传可用、可测试 | 通过 | 视图测试 `TestExecutionFormAndValidation`、`TestAddPhotoLimitAndUploadGuards`；快照 `05-tasks.png`；无窗口测试可注入照片状态 |
| 审计与 SSE | 通过 | 审计动作清单与 `sse.Event` 推送；冒烟 SSE 仍捕获 `task.created`（M3 事件复用同主题） |
| 回归：M1/M2 全部测试与冒烟通过 | 通过 | 见第 5 节 |

## 5. 验证记录

在重置后的本地开发库（`DROP DATABASE farm_platform WITH (FORCE)` → 新服务自动迁移 `0001`–`0004` 并写入新种子）上执行：

```bash
go build ./... && go test ./...                         # 全部通过（含 M3 新单测、视图测试）
go test ./cmd/desktop -run TestSnapshots                # 重新生成 docs/snapshots/*.png（含 05-tasks）
bash scripts/smoke.sh                                   # exit=0；M3 段全部断言通过
go test ./cmd/desktop -run 'TestAPIClientAgainstRunningServer|TestM2PlanLifecycleAgainstServer|TestM3ExecutionLifecycleAgainstServer' -v   # 3 个契约测试全部 PASS
GOOS=darwin GOARCH=arm64 go build -o /tmp/farm-desktop-darwin-arm64 ./cmd/desktop   # 通过
GOOS=linux GOARCH=amd64 go build -o /tmp/farm-server-linux ./cmd/server             # 通过
```

数据库落地核对：`schema_migrations` 含 `0004_execution.sql`；`execution_records` 种子为 `SC-KXC-1221-01`（2026-12-19，150kg）与 `SC-QZ-1221-01`（2026-12-20，30kg）；对应两条计划行 `actual_harvest_kg` 为 150 / 30。

## 6. 已知限制与后续建议

1. **静态图片公开访问**：`GET /uploads/...` 未鉴权（桌面端 `netimage` 通过 URL 加载图片，无法附加 Bearer 头）。当前为内网/单机原型可接受；上线到公网前应改为带签名的短期 URL 或网关鉴权，并补充内容安全策略。
2. **对象存储替换点**：`internal/upload.Service` 已隔离落盘与 URL 生成（`Save`/`filePath`），后续可切换 S3 兼容对象存储并在 `upload_files` 记录对象键，不改业务表。
3. **EXIF 方向**：客户端压缩用标准库解码，不自动按 EXIF 旋转（MyGo 显示层 `DecodeBitmapScaled` 会处理方向）；如需服务端一致需引入 EXIF 解析或在压缩阶段按方向重排像素。
4. **无删除任务接口**：契约/冒烟会创建测试任务并保留（执行记录已清理）；后续可补任务软删除或测试专用清理，避免长期累积。
5. **草稿 30s 定时刷新**、**跨周采收实际量**（同一计划行跨两周的采收任务记录合计已按计划行全域合计，符合口径）、**图片压缩仅 JPG/PNG** 为当前边界。
6. **人工桌面验收与打包**：无交互桌面环境仍未做真实窗口人工验收与安装包产物；已通过无窗口渲染快照、视图测试、交叉编译验证。

## 7. 下一步

按 P0 顺序进入 **M4 检查整改**：检查单（检查项/结果/照片）、整改单闭环（下发→整改→复检）、SSE `rectification` 事件、与任务/执行记录关联、看板质量指标接入准备；随后 **M5 绩效明细**（按人/地块/品种的损耗率、质量合格率、试种成功率，替换看板占位）。
