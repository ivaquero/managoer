# 批次 2 · M2 生产计划（引用 M1 需求汇总）实施报告

**日期**：2026-12-21
**范围**：按 `docs/m2-demand-ref-design.md`（4 个决策点均采用推荐方案）落地 M2：周状态与发布快照数据模型、供需对比与漂移检测、计划行编辑、发布/撤回/刷新需求快照状态机、发布生成采收任务（幂等）、看板口径适配、桌面端周计划页重构、测试与文档。
**不在本批次**：种植计划书正文排版（P1）、M3 执行记录、M4 检查整改、M5 绩效明细/报表。

---

## 1. 结论

M2 已按 P0 完成并验证通过：

- 草稿周需求**实时跟随 M1 汇总**（`demand_ref.mode=live`，不落快照）；
- 发布时**冻结整周需求快照**（`plan_demand_snapshots`），已发布周读快照；M1 后续变化仅产生**漂移提示**，不自动改写快照；
- `plan:manage` 可执行**刷新需求快照**（不改计划行）或**撤回 → 调整 → 再发布**；
- 已发布周**禁止增/改/删计划行**（返回 409），撤回后恢复可编辑；发布/撤回/刷新均带 `version` 乐观锁，冲突返回 409；
- 发布为采收窗口与业务周相交的计划行生成 `task_type='采收'` 任务，`tasks.source_key` 唯一索引保证撤回再发布**幂等跳过**；
- 看板口径改为按品种：`no_demand` 品种不计入达成率分母与断档数，`unplanned`（有需求无计划）按断档计且缺口 = 周需求；已发布周读快照并追加漂移预警；
- 桌面端周计划页按设计 7.1 重构：状态徽标与需求引用说明、漂移横幅、品种供需对比表、计划行明细、草稿态新增/编辑表单（实时缺口提示）、发布确认条、刷新/撤回按钮（按 `plan:manage` 显隐）。

---

## 2. 数据模型与迁移

新增 `migrations/0003_plan_week_demand.sql`：

| 对象 | 说明 |
| --- | --- |
| `plan_weeks` | 周头：`status`（draft/published/closed）、`demand_snapshot_at/by`、`published_at/by`、`version`（乐观锁） |
| `plan_demand_snapshots` | 发布/刷新冻结的「周 × 品种」需求快照：四来源拆分 + `safety_stock_kg` + `entry_count` + `captured_at/by`，`UNIQUE(week, variety_id)` |
| `planting_plans` | 删除行级 `demand_kg`、`status`；新增 `created_by`/`updated_by` 与 `(week, variety_id)` 索引 |
| `tasks` | 新增 `source_key TEXT` + 部分唯一索引 `uq_tasks_source_key` |

旧数据兼容回填：已有计划行的周视为 `published`，快照按旧 `planting_plans.demand_kg` 按品种求和、安全库存取品种当前值（保持旧看板数值），随后删除旧列。

新库种子（`internal/platform/seed.go`）：当前周 `published`（快照来自 M1 种子汇总），下周及其余周 `draft`；演示数据覆盖 偏紧（空心菜）、断档（上海青）、无需求（茄子）、未排产断档（下周菜苔）等场景。

模型同步：`platform.PlanWeek`、`platform.PlanDemandSnapshot`、`PlantingPlan`（去 `DemandKg/Status`，加 `CreatedBy/UpdatedBy`）、`Task.SourceKey`。

---

## 3. 后端实现

### 3.1 需求引用与供需对比（`internal/plan/plan.go`）

- `Weekly(week)` 惰性创建周头并返回新结构：
  `{week, status, version, demand_ref{mode,captured_at,has_drift,drift[]}, supply[], rows[]}`。
- 需求来源：草稿读 `demand_entries` 实时汇总；已发布/已关闭读 `plan_demand_snapshots`；`live_demand_kg` 始终返回 M1 实时值供漂移展示。
- 供需公式：`supply_kg = planned_harvest_kg + safety_stock_kg`，`Classify` 判定 `ok/risk/shortage`；`judgeSupply` 追加边界规则：
  - `planned=0 && demand>0` → `unplanned`、`shortage`、`shortage_kg = demand`；
  - `demand=0 && planned>0` → `no_demand`（状态仍按公式，看板/预警排除）；
  - `drift` 标记来自漂移检测。
- 漂移检测（仅已发布）：逐品种比较快照 `demand_kg` 与 M1 实时值、快照 `safety_stock_kg` 与品种当前安全库存；任一非零即产生 `drift[]` 条目与 `has_drift=true`；发布后新增品种仅在出现实时需求时计为漂移。
- `BuildWarnings` 统一生成预警文案：断档（未排产注明）、偏紧、需求漂移、安全库存变化。

### 3.2 计划行编辑与状态机（`internal/plan/edit.go`）

- 计划行 `POST/PATCH/DELETE /api/v1/plans`：仅草稿周允许（`plan:manage`）；事务内 `SELECT ... FOR UPDATE` 锁 `plan_weeks` 行；校验地块/品种/责任人存在、面积与预计可采收 > 0、日期顺序 `播种 ≤ 定植 < 采收开始 ≤ 采收结束`；写审计 `plan.row.create/update/delete`。
- `Publish`：锁周头 → 校验草稿与 `version` → 至少 1 条计划行 → 整周替换快照（全部品种）→ 为采收窗口 `[harvest_start, harvest_end]` 与业务周 `[周一, 下周一)` 相交的计划行生成采收任务（`title=采收{品种}（{地块}）`、`assignee=计划行责任人`、`due_date=harvest_start`、`source_key=plan:{plan_id}:harvest:{week}`，已存在则 `skipped_tasks++`）→ 更新周状态/发布人/版本 → 审计 `plan.publish` → 事务提交后推送 SSE（每条新任务 `task.created`；存在预警时一条 `warning/plan.shortage`）。
- `Unpublish`：已发布 → 草稿，清空 `published_at/by`，保留快照与已生成任务，审计 `plan.unpublish`。
- `RefreshDemand`：仅已发布周；按最新 M1 汇总 + 当前安全库存整周重写快照，审计 `plan.demand.refresh`（含刷新前漂移明细），必要时推送 `warning/plan.demand.refresh`。
- 权限：新增 `plan:manage`（boss、supervisor）。

### 3.3 M1 联动与看板适配

- `internal/demand`：`Create/Update/Delete` 成功后若命中已发布周，推送 `warning` 主题 `type=demand.drift`（不落库、不改计划），提示"刷新需求快照或撤回重排"。
- `internal/performance`：改读 `plan.Weekly` 的 `supply[]`；`leaf_supply_rate = 第一梯队且 demand_kg>0 中 status!=shortage 的数量 / 同口径总数`；`shortage_count` 改为品种数；`warnings` 复用 `BuildWarnings`（含漂移）。

---

## 4. 桌面端实现

- `cmd/desktop/api.go`：新增 `CreatePlanRow/UpdatePlanRow/DeletePlanRow/PublishPlanWeek/UnpublishPlanWeek/RefreshPlanDemand`。
- `cmd/desktop/view_plans.go`（新）：周计划页重构与全部交互逻辑（表单校验、实时缺口提示、编辑态回填、发布确认、撤回、刷新、删除）。
- `cmd/desktop/app.go`：新增 `planData/planSupply` 状态与计划行表单 signals；`reloadAsync` 同步保存聚合数据并补齐表单默认值。
- `cmd/desktop/views.go`：移除旧的只读计划表与行级状态计数，更新看板指标口径说明与提示文案。
- 实时性：订阅 `warning,task,rectification` 主题，收到 M1 漂移、发布任务等事件后自动 `reloadAsync`，草稿页供需与已发布页漂移横幅即时更新。
- 快照：`docs/snapshots/04-plans.png`（草稿态：供需对比 + 计划行 + 新增表单 + 实时缺口提示）、新增 `docs/snapshots/07-plan-published.png`（已发布 + 漂移 + 刷新/撤回）。

---

## 5. 验证结果

| 验证项 | 结果 |
| --- | --- |
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过（`internal/plan` 新增 `TestJudgeSupply`、`TestBuildWarnings`；桌面端新增已发布漂移视图、表单校验/编辑提示、只读角色、M2 契约测试） |
| `bash scripts/smoke.sh`（全新库） | 通过，覆盖：当前周已发布快照 → M1 写入后 `has_drift=true`、快照需求不变、实时值 +25、看板出现漂移预警 → `refresh-demand` 后漂移消除 → 删除需求再刷新还原；下周草稿 `mode=live` 实时跟随 M1；未来周计划行新增/修改 → 发布生成任务 → 已发布周新增/修改/重复发布/旧版本撤回均 409 → 撤回 → 再发布幂等跳过 1 条、新增 1 条 → 清理回草稿；worker 读计划 200、发布 403 |
| 契约测试 `TestAPIClientAgainstRunningServer`、`TestM2PlanLifecycleAgainstServer` | 通过（真实后端） |
| 桌面端视图测试与快照 | 7 个视图测试通过；快照已更新并人工查看确认布局 |
| 全新库种子 | 当前周 2026-W52：`published / snapshot / has_drift=false`，叶菜达成率 75%（4 项达标 3 项），断档 1（上海青缺口 30），偏紧 1（空心菜）；下周 2026-W53：`draft / live`，菜苔 `unplanned` 缺口 30，冬瓜 `no_demand` |

### 验收标准对照（设计第 10 节）

1. 草稿周实时跟随 M1：冒烟"draft week"段验证（`mode=live`、`demand_kg` 随新增/删除变化）。
2. 发布周快照冻结与漂移：冒烟"M1 -> M2 published week"段验证；看板预警追加漂移且断档数不变。
3. `refresh-demand`：冒烟验证版本递增、`has_drift=false`、预警按新快照重算；审计 `plan.demand.refresh` 写入。
4. 发布生成任务与幂等：冒烟 `publish#1` 生成 1 条、`publish#2` `generated=[new] skipped=1`；契约测试同样断言。
5. 已发布周禁止改计划行：冒烟新增/修改 409；撤回后可编辑。
6. 边界：`unplanned`、`no_demand`、同品种多行聚合（`plannedHarvestByVariety` 求和）由 `TestJudgeSupply` 与冒烟/契约覆盖。
7. 并发：旧 `version` 撤回/发布返回 409（冒烟 `stale version`）。
8. 看板口径：断档按品种、分母排除无需求（当前周 `leaf_items=4` 而非含无需求品种的 6+）。
9. 回归：M1 冒烟与契约、桌面端既有测试与快照全部通过。

---

## 6. 已知限制与后续

1. **草稿实时刷新触发**：当前依赖页面/周切换、操作后与 SSE 事件触发；设计 7.2 提到的 30 秒定时刷新未实现（可作为桌面端后续优化）。
2. **任务生成规则**：P0 仅生成"采收"一类；按采收窗口与业务周相交判定，若同一计划行采收窗口跨两周且两周均发布，会各自生成一条任务（`source_key` 含周）。
3. **`closed` 状态**：数据模型与读取已兼容，界面与关闭接口未提供（P0 可选）。
4. **计划书正文**：未在本批次范围（M2 其余界面项），P1 排期处理。
5. **旧库迁移**：`0003` 将历史周全部回填为 `published` 且快照取旧行级 `demand_kg`，可能与既有 M1 数据存在差异（属预期漂移提示）；本仓库开发库已重建为全新种子数据。
6. **人工验收**：当前环境无交互桌面，桌面端仍以 MyGo `ui.NewTester` 无窗口渲染测试与快照完成验证，打包与真机交互留待可交互环境。

---

## 7. 下一批次

按 P0 顺序进入 **M3 农事执行**：执行记录（批次码、投入品、拍照上传、异常说明）、任务状态流转（进行中/完成）、执行记录完成率与逾期口径完善。
