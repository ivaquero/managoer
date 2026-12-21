# 批次 4 · M4 检查整改交付报告（检查单、整改闭环、复查销项、督办升级）

日期：2026-12-21
范围：按 `design.md` 与 P0 顺序收尾 M4 检查整改。M4 主体代码（迁移、后端服务、桌面端视图、单测/契约测试/冒烟脚本）在进入本批次前已落盘并通过 `go test ./...`，但尚未完成端到端验证与批次收尾。本批次完成运行环境恢复、端到端验证，并修复验证中暴露的 5 个真实缺陷，补齐快照与报告。

## 1. 交付物一览

| 层 | 文件 | 变更 |
| --- | --- | --- |
| 数据 | `migrations/0005_inspection.sql`（既有） | `inspections` / `inspection_items` / `rectifications` 三表；检查项异常须备注、检查项到整改单的部分唯一索引、整改单状态与督办字段；本批次未改结构 |
| 后端 | `internal/inspection/inspection.go`、`rectification.go`（既有 + 本次修复） | 检查单 CRUD（全部通过自动闭环、异常项须说明、日期不晚于今天）、整改单下发/提交/复查/升级/删除状态机、SSE `rectification` 事件、审计；**修复**：整改单创建空照片导致 JSONB 22P02、未指定照片时继承检查单现场照片、worker 数据范围误按地块归属扩张 |
| 种子 | `internal/platform/seed_inspection.go`（本次修复） | 日检待整改 + 周检已销项两张种子；**修复**：待整改单 `RectifyPhotos` 零值导致种子事务整体回滚 |
| 权限 | `internal/platform/auth.go`（既有） | `inspect:view/manage`、`rect:view/manage/rectify/review/escalate`；boss/supervisor 全权、inspector 登记与复查、worker 查看与提交本人整改、employee 无检查整改权限 |
| 桌面端 | `cmd/desktop/view_inspection.go`、`api.go`、`app.go`（既有） | 检查整改页：新建检查单（检查项/结果/说明/照片）、检查单列表与详情、下发整改表单、整改单列表/详情/提交/复查/升级；按权限显隐；本批次未改视图逻辑 |
| 测试 | `cmd/desktop/inspection_integration_test.go`、`internal/inspection/inspection_test.go`（本次修复/新增） | **修正**：employee 检查单列表断言改为期望 403（与权限设计一致）；**新增**：`TestWorkerScopeExcludesPlotOwnership` 守护责任人可见范围不因地块归属扩张 |
| 冒烟 | `scripts/smoke.sh`（本次修复） | **修复**：Windows Git Bash（MSYS2）将 `/uploads/...` 作为 python 命令行参数时自动改写为本地绝对路径，改用 `${UPURL#/}` 传参并在 python 内补回前导 `/` |
| 快照 | `docs/snapshots/08-inspection.png`（新） | 检查整改页：检查单列表、检查项表单、整改单汇总；其余 7 张快照重生成 |
| 文档 | `docs/batch-4-m4-report.md`（新） | 本报告 |

## 2. 关键设计与口径

### 2.1 检查单与检查项

- **检查单** `inspections`：日检 / 周检；可关联地块、任务、被检查人；记录检查人、检查日期、现场照片、备注、状态（`open` / `closed`）。
- **自动闭环**：检查项全部 `pass` 或 `na` 时，检查单创建即置 `closed`；存在 `fail` 项时保持 `open`，待整改单全部销项后自动闭环。
- **检查项** `inspection_items`：结果取 `pass`（合格）/ `fail`（异常）/ `na`（不适用）；`fail` 必须填写问题说明，否则 400。
- **日期**：检查日期默认当天，不允许晚于今天（400）。
- **照片**：复用 M3 上传能力，业务表只存 `/uploads/...` 地址，最多 9 张，须先上传登记，否则 400。

### 2.2 整改单状态机与业务口径

- **状态**：`pending`（待整改）→ `submitted`（已整改待复查）→ `closed`（已销项）；`submitted` → `pending`（复查退回重做）；`pending/submitted` 可升级督办（`escalated` 标记 + 督办说明），不直接改变状态。
- **下发约束**：仅异常检查项可下发整改；同一检查项仅允许一张未删除整改单，重复下发 409（部分唯一索引 `uq_rect_item` 兜底）。
- **照片继承**：下发时未指定照片，自动继承检查单现场问题照片作为整改证据起点；显式指定则以指定为准。本批次修复该行为。
- **角色分工**：下发限 inspector / supervisor / boss；提交整改限责任人本人（`rect:rectify`）；复查销项限 inspector / supervisor / boss（`rect:review`）；升级督办限具备 `rect:escalate` 角色。
- **验收**：复查通过写 `reviewed_by` / `reviewed_at` / `review_note`，检查单在其名下全部整改单销项后自动 `closed`；已销项整改单禁止再次提交或删除（409）。
- **看板指标**：`rect_total` / `rect_closed` / `rect_open` / `rect_submitted` / `rect_overdue` / `rect_on_time_rate`（按期销项率）；口径为按期销项数 / 已销项数，无销项时为 0。

### 2.3 数据可见范围

- boss / supervisor / inspector：可见全部检查单与整改单。
- worker（分区责任人）：可见被检查人为本人、关联任务责任人为本人、或本人为整改责任人的检查单；整改单仅可见指派给本人的。**不因地块归属扩张可见范围**（本批次修复，避免同地块上无关检查单泄露）。
- employee（普通员工）：无 `inspect:view` / `rect:view`，列表接口返回 403，符合 `design.md` 第 8 章职责划分。

## 3. 本批次修复的缺陷

验证从「服务无法启动」到「契约测试全绿」共暴露 5 个真实缺陷，均已修复：

| # | 缺陷 | 根因 | 修复 | 影响 |
| --- | --- | --- | --- | --- |
| 1 | 服务启动失败：种子事务回滚，`inspections=0` | `seed_inspection.go` 中待整改单 `RectifyPhotos` 未初始化，Go 零值 `""` 写入 JSONB 触发 PostgreSQL 22P02 | 补 `RectifyPhotos: "[]"` | 阻断本地开发与演示 |
| 2 | `POST /rectifications` 返回 500「服务内部错误」 | 与 #1 同源：`CreateRectification` 构造记录时遗漏 `RectifyPhotos` | 构造时显式 `RectifyPhotos: "[]"` | 整改单下发全链路不可用 |
| 3 | 整改单照片为空，冒烟断言失败 | 服务端未实现「下发时继承检查单现场照片」，而脚本与业务语义均期望继承 | `req.Photos` 为空时 `decodePhotos(ins.Photos)` 继承 | 整改证据链缺失 |
| 4 | 工人可见与本人无关的检查单 | `workerScope` 第四条按 `plots.owner_user_id` 扩张可见范围 | 移除地块归属条件，并同步减少一个 SQL 参数；补单测守护 | 越权数据泄露 |
| 5 | 冒烟脚本在 M4 段中断（退出码 22） | MSYS2 将传给 python 的 `/uploads/...` 参数改写为 `C:/.../PortableGit/uploads/...` | 用 `${UPURL#/}` 传参并在 python 内补回 `/`（与 M3 段一致） | Windows 下端到端验证不可用 |

另：契约测试原断言 employee 检查单列表返回空数组，与权限设计（无 `inspect:view`）矛盾，已修正为期望 403。

**环境备注**：本地 PostgreSQL 19 使用中文 locale，数据库不存在时报错为「数据库…不存在」，而 `platform.Open()` 仅匹配英文 `does not exist`，自动建库分支未触发。本批次手动建库绕过；该匹配逻辑的健壮性列为后续建议（见第 6 节）。

## 4. 验证矩阵

在重置后的本地开发库（`DROP DATABASE farm_platform WITH (FORCE)` → 新服务自动迁移 `0001`–`0005` 并写入新种子）上执行，全部通过：

| 验证项 | 结果 | 证据 |
| --- | --- | --- |
| `go vet ./...` / `go build ./...` | 通过 | 无输出、无错误 |
| `go test ./...` | 通过 | 含 M4 单测、视图测试、M1/M2/M3/M4 契约测试 |
| `bash scripts/smoke.sh` | 通过（exit=0） | M4 段：全通过自动闭环、异常须说明、未来日期拒绝、worker 403；整改单 item 级 409、照片继承、worker 提交/复查 403、重复提交 409、销项后 409、级联删除、看板指标 |
| 快照重生成 | 通过 | `docs/snapshots/01-login` … `08-inspection` 共 8 张 |
| 种子完整性 | 通过 | `inspections=2`、`inspection_items=10`、`rectifications=2` |
| 交叉编译 darwin/arm64 desktop | 通过 | 产物 `/tmp/farm-desktop-darwin-arm64` |
| 交叉编译 linux/amd64 server | 通过 | 产物 `/tmp/farm-server-linux` |

冒烟 M4 段关键输出：

```text
all-pass inspection: 5 closed fail 0 items 2
inspection fail without remark => http 400
inspection future date => http 400
worker create inspection => http 403
fail inspection: 6 open fail item 18 photos 1
rectification: 4 pending assignee 阿明 reviewer 小周 due 2026-12-23 photos 1
duplicate rectification for same item => http 409
worker rectify empty note => http 400
submitted: submitted by 阿明 photos 1
resubmit => http 409
worker review => http 403
reviewed: closed by 小周 on_time True
inspection after close: closed rect 1 / 1
rectify closed => http 409
delete closed rectification => http 409
delete closed inspection (cascades closed rect) => http 200
rect metrics: on_time_rate=1.00 total=2 closed=1 open=1 submitted=0 overdue=0
```

## 5. 数据库落地核对

`schema_migrations` 含 `0005_inspection.sql`；种子含一张日检（待整改，1 张 `pending` 整改单）与一张周检（已自动闭环，1 张 `closed` 整改单），用于演示按期销项率口径。SSE 主题 `rectification` 在冒烟中随 `task`/`warning` 一同订阅验证。

## 6. 已知限制与后续建议

1. **JSONB 零值防御**：本批次修复了两处构造点遗漏，但模型层仍无统一兜底。任何新增写入点若忘记初始化 `photos` / `rectify_photos`，仍会触发 22P02 并表现为 500。建议：`platform` 模型加 `BeforeCreate`/`BeforeSave` 钩子，或在迁移中把相关列默认值设为 `'[]'::jsonb` 且写入统一走 `encodePhotos`。
2. **自动建库 locale 依赖**：`platform.Open()` 仅识别英文 `does not exist`/`already exists`。中文 locale 环境下应同时匹配 `SQLSTATE 3D000`/`42P04`，或使用 `gorm` 错误码判定。
3. **worker 可见范围口径**：已移除地块归属路径。若业务确需「地块责任人可见本地块所有检查单」，应通过显式授权或配置开关恢复，并同步更新契约测试。
4. **人工桌面验收**：无交互桌面环境，检查整改页仅通过无窗口渲染快照与视图测试验证；安装包产物与真实窗口交互尚未做人工验收。
5. **截图证据链**：整改提交/复查目前只存 URL 数组，未鉴定文件归属与有效性；与 M3 上传一致，公网部署前需改为签名 URL 或网关鉴权。

## 7. 下一步

按 P0 顺序进入 **批次 5 · M5 绩效明细**：按人/地块/品种的损耗率、质量合格率、试种成功率，替换看板占位；绩效只读业务数据，不手工改业务表，奖惩决定仍由管理者确认。M5 完成后 P0 主闭环（需求 → 计划 → 执行 → 检查整改 → 绩效 → 周复盘回 M2）即打通。
