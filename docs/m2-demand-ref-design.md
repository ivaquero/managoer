# M2 生产计划引用 M1 需求汇总 · 设计方案（待评审）

**范围**：`design.md` M2 生产计划（P0）与 M1 需求汇总的衔接机制；同时覆盖周计划的数据模型、编辑/发布状态机、接口与桌面端交互。
**不在本次范围**：种植计划书正文排版、M3 执行记录、M4 检查整改、M5 详细绩效报表（仅说明受影响的汇总口径）。

---

## 1. 背景与目标

M1 已实现需求简表与周需求汇总：`week × variety` 粒度的需求（按销售/加工/餐饮/其他拆分）。M2 排产必须**引用**该汇总，同时守住三条既有边界：

1. **M1 只输出需求，不直接改计划**（`design.md` 5. 模块设计与数据流）。
2. **数据一次录入**（`design.md` 1. 设计原则 5）：需求只在 M1 录入，计划侧不再重复填写"周需求"。
3. **发布后计划稳定、可追溯**：已发布的周计划与绩效/预警不能因后续需求被修改而"悄悄变化"。

核心目标：

- 排产时按品种看到 **M1 周需求 vs 计划可供应量**，并即时得到缺口/断档预警。
- 计划发布时冻结当周需求口径（快照），发布后 M1 变化可被检测为"需求漂移"并提示处理。
- 消除当前 Gate 原型中 `planting_plans.demand_kg`（行级手填需求）与 M1 汇总两套口径并存的问题。

---

## 2. 核心设计决策

### 2.1 需求粒度：品种 × 周，而不是计划行

**推荐**：需求只存在于 `周 × 品种` 粒度。一个品种当周可能分布在多个地块/多行计划，**需求不拆分到行**；供需对比与断档判定在品种粒度聚合：

```
周需求(品种)        = M1 汇总（或已发布快照）
计划可采收(品种)    = Σ 该周该品种所有计划行的 expected_harvest_kg
可供应量(品种)      = 计划可采收 + 安全库存(品种)
缺口                = max(0, 周需求 - 可供应量)
状态                = 断档(shortage)  可供应量 < 周需求
                      偏紧(risk)      周需求 ≤ 可供应量 < 周需求 + 安全库存
                      充足(ok)        可供应量 ≥ 周需求 + 安全库存
```

### 2.2 备选方案对比

| 方案 | 做法 | 优点 | 缺点 | 结论 |
| --- | --- | --- | --- | --- |
| A. 行级复制 | 计划表单点"引用需求"，把品种周需求写入每行 `planting_plans.demand_kg` | 改动最小，沿用现有行级字段 | 同品种多行会重复计数或需要人工拆量；M1 变更后行内值过期；仍是两套口径 | 不采用 |
| B. 纯实时计算 | 计划页每次实时读 M1 汇总，不落快照 | 最简单，无漂移问题 | 已发布计划/看板/预警会随 M1 编辑而变动，无留痕，不满足可追溯与稳定考核 | 不采用 |
| **C. 周状态 + 发布快照**（推荐） | 草稿周实时引用 M1；发布时把当周需求与安全库存冻结为快照；已发布周读快照并检测 M1 漂移 | 单一需求来源；草稿所见即最新；已发布口径稳定；漂移可见可追溯 | 需新增 `plan_weeks`、`plan_demand_snapshots` 两张表与状态机 | **采用** |

### 2.3 草稿跟随、发布冻结

- **草稿（draft）**：需求**实时**读取 M1 汇总（不落库），M1 一变，草稿页的供需/缺口立即更新。
- **发布（published）**：发布事务内把当周 M1 汇总（含四来源拆分、条数）、品种安全库存冻结为快照；此后计划页、看板、预警**读取快照**。
- **漂移（drift）**：实时比对"M1 当前汇总"与"发布快照"；有差异时在周计划页/看板给出提示与差值，**不自动改动快照**。

---

## 3. 数据模型

### 3.1 新增 `plan_weeks`（周计划头 / 状态）

```sql
CREATE TABLE plan_weeks (
    id              BIGSERIAL PRIMARY KEY,
    week            TEXT        NOT NULL UNIQUE,          -- ISO 周，如 2026-W52
    status          TEXT        NOT NULL DEFAULT 'draft', -- draft | published | closed
    demand_snapshot_at TIMESTAMPTZ,                       -- 快照冻结/最近刷新时间
    demand_snapshot_by BIGINT REFERENCES users(id),
    published_at    TIMESTAMPTZ,
    published_by    BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1        -- 乐观锁：发布/撤回/刷新快照时校验
);
```

- 周头在首次新增计划行、或查看/发布某周时惰性创建（默认 `draft`）。
- 同一时刻只有一个活动版本；不做多版本历史表（P0 靠审计日志留痕，后续需要再引入 revision）。

### 3.2 新增 `plan_demand_snapshots`（发布快照）

```sql
CREATE TABLE plan_demand_snapshots (
    id             BIGSERIAL PRIMARY KEY,
    week           TEXT          NOT NULL,
    variety_id     BIGINT        NOT NULL REFERENCES varieties(id),
    demand_kg      NUMERIC(10,2) NOT NULL DEFAULT 0,
    sales_kg       NUMERIC(10,2) NOT NULL DEFAULT 0,
    processing_kg  NUMERIC(10,2) NOT NULL DEFAULT 0,
    dining_kg      NUMERIC(10,2) NOT NULL DEFAULT 0,
    other_kg       NUMERIC(10,2) NOT NULL DEFAULT 0,
    safety_stock_kg NUMERIC(10,2) NOT NULL DEFAULT 0,     -- 冻结当时品种安全库存
    entry_count    INTEGER       NOT NULL DEFAULT 0,       -- 冻结时 M1 需求条数
    captured_at    TIMESTAMPTZ   NOT NULL DEFAULT now(),
    captured_by    BIGINT        REFERENCES users(id),
    UNIQUE (week, variety_id)
);
```

- 快照按周整周替换（事务内 `DELETE WHERE week=?` + 批量插入），以 M1 汇总的**全部品种**为行集合（含需求为 0 的，便于对比"无需求品种"）。
- 只有 `published` 周有快照；`draft` 周表内无记录，读取时走实时 M1 汇总。

### 3.3 变更 `planting_plans`

| 变更 | 说明 |
| --- | --- |
| **移除行级 `demand_kg`** | `ALTER TABLE planting_plans DROP COLUMN demand_kg`；计划表单与 DTO 不再包含该字段 |
| **移除行级 `status`** | 行状态由周状态 `plan_weeks.status` 统一表达（原 `draft/published` 行级字段废弃） |
| 保留字段 | `week`、`plot_id`、`variety_id`、`area_mu`、`sow_date`、`transplant_date`、`harvest_start`、`harvest_end`、`owner_user_id`、`expected_harvest_kg`、`destination` |
| 新增字段 | `created_by BIGINT`、`updated_by BIGINT`（留痕，可空） |
| 索引 | 保留 `idx_plans_week`；新增 `(week, variety_id)` 复合索引支撑供需聚合 |

> "在田可采收量"口径：M3 上线前，计划行的 `expected_harvest_kg` 即预计可采收量；M3 上线后若引入实际在田回写，新增 `actual_harvest_kg`，供应量公式优先取实际值（字段预留，本期不建）。

### 3.4 变更 `tasks`：发布生成任务幂等

发布时为该周计划行生成任务（P0 规则见 5.2）。为防止"撤回→修改→再发布"重复建单：

```sql
ALTER TABLE tasks ADD COLUMN source_key TEXT;             -- 如 plan:12:harvest:2026-W52
CREATE UNIQUE INDEX uq_tasks_source_key ON tasks (source_key) WHERE source_key IS NOT NULL;
```

插入使用 `ON CONFLICT (source_key) DO NOTHING`，已存在任务不重复生成。

### 3.5 迁移与回填（`0003_plan_week_demand.sql`）

1. 建 `plan_weeks`、`plan_demand_snapshots`，`tasks` 加 `source_key`。
2. 对已有数据的每个周：
   - 建 `plan_weeks(week, status='published')`（Gate 原型数据视为已发布）。
   - 由旧 `planting_plans.demand_kg` **按品种求和**回填快照（保持旧看板数值不变），`safety_stock_kg` 取品种当前值。
3. 删除 `planting_plans.demand_kg`、`planting_plans.status`。
4. 种子数据（新库）策略：**当前周设为 `published`**（快照来自 M1 种子汇总 + 现有可采收量，刻意制造 1 个断档品种），**下周设为 `draft`**（实时引用 M1），用于演示"已发布漂移提示"与"草稿自动跟随"。

---

## 4. 口径与算法

### 4.1 供需对比行（`SupplyRow`）

数据来源：`variety` 全集为左表，分别左连"计划聚合"与"需求（实时或快照）"。

| 字段 | 含义 |
| --- | --- |
| `variety_id / variety_name / category / tier` | 品种信息 |
| `demand_kg` + `sales/processing/dining/other_kg` | 周需求（草稿=实时 M1；已发布=快照） |
| `safety_stock_kg` | 安全库存（草稿=品种当前值；已发布=快照值） |
| `planned_harvest_kg` | Σ 当周该品种计划行 `expected_harvest_kg` |
| `supply_kg` | `planned_harvest_kg + safety_stock_kg` |
| `shortage_kg` | `max(0, demand_kg - supply_kg)`，保留 1 位小数 |
| `status` | `shortage` / `risk` / `ok`，判定见 2.1 |
| `flags` | `unplanned`（有需求但无计划行）、`no_demand`（有计划行但需求为 0）、`drift`（已发布且 M1 有变化） |
| `live_demand_kg` | 已发布周返回 M1 当前汇总值，供漂移展示；草稿周与 `demand_kg` 相同 |

排序：第一梯队 → 第二梯队 → 其他；同梯队按品种 ID。

### 4.2 漂移判定（仅已发布周）

- 对每个品种比较：快照 `demand_kg` vs 实时 M1 `demand_kg`，以及快照 `safety_stock_kg` vs 品种当前安全库存。
- 任一品种差值 ≠ 0 即 `has_drift = true`，返回差异列表：`{variety_id, variety_name, snapshot_kg, live_kg, delta_kg, safety_stock_delta_kg}`。
- 漂移**只提示不自动应用**。处理方式（按权限 `plan:manage`）：
  - **刷新需求快照**（不改计划行）：按最新 M1 汇总 + 当前安全库存重写快照，审计留痕，重新计算断档预警与看板。
  - **重新排产**：撤回发布回草稿 → 修改计划行 → 再次发布（任务生成幂等）。

### 4.3 对 M5 绩效看板的影响（口径统一）

| 指标 | 新口径 |
| --- | --- |
| 叶菜周供应达成率 | `第一梯队且 demand_kg > 0 的品种中 status != shortage 的数量 / 第一梯队且 demand_kg > 0 的品种总数`；`no_demand` 品种不计入分母 |
| 断档次数 | 当周 `status == shortage` 的品种数（含 `unplanned` 未排产项） |
| 预警文案 | 断档：`{品种}` 缺口 `{shortage_kg}` kg（未排产时注明"未排产"）；偏紧：安全库存将被消耗；漂移：`M1 需求已变化（{品种} {+/-x} kg）`；逾期任务保持现状 |
| 数据来源 | 已发布周读快照并把漂移项加入 warnings；草稿周读实时需求（不计入已发布周报） |

### 4.4 边界情况

1. **有需求无计划行**：`unplanned`，`planned_harvest_kg=0`，`shortage = demand`，状态 `shortage`，提示"未排产"。
2. **有计划行无需求**：`no_demand`，`demand=0`，按 2.1 公式 `supply ≥ 0 + safety` 才为 ok，否则会落入 risk/shortage——需特判：`no_demand` 时状态固定为 `ok`（或新增展示态 `no_demand`，不计入断档与达成率），仅作提示。**本方案：status 仍按公式但 flags 标 `no_demand`，看板/预警排除 `no_demand` 品种。**
3. **同品种多行**：仅聚合，不做行间拆量；新增计划行表单实时提示"该品种剩余缺口"。
4. **品种改名/软删除**：快照存 `variety_id`，展示时关联查询名称；软删除品种仍可历史回显。
5. **单位**：需求与可采收量统一 kg（`varieties.unit` 固定 kg），前端不做换算。
6. **并发**：发布/撤回/刷新快照均为事务 + `SELECT ... FOR UPDATE` 锁 `plan_weeks` 行，请求体携带 `version`，不一致返回 409 `CodeConflict`。
7. **空周**：无任何计划行也无 M1 需求 → 版本可查看、不允许发布（400："该周无计划行"）。

---

## 5. 状态机与生命周期

```mermaid
stateDiagram-v2
  [*] --> draft: 新增计划行 / 打开周
  draft --> published: 发布（冻结 M1 快照 + 生成任务）
  published --> draft: 撤回发布（保留已生成任务，审计）
  published --> published: 刷新需求快照（不改计划行，审计）
  published --> closed: 关闭周（周期结束，可选）
  draft --> draft: 实时引用 M1（不落快照）
```

### 5.1 状态定义

| 状态 | 计划行可编辑 | 需求来源 | 允许操作 |
| --- | --- | --- | --- |
| draft 草稿 | 是（增/改/软删） | 实时 M1 汇总 | 发布 |
| published 已发布 | 否（只读） | 发布快照 | 刷新需求快照、撤回发布、关闭 |
| closed 已关闭 | 否 | 发布快照 | 只读（P0 可选，暂不提供界面） |

### 5.2 发布动作（单事务）

1. 校验周状态为 `draft`、版本号一致、至少 1 条计划行。
2. 取 M1 当周汇总（全部品种）+ 品种安全库存 → 整周替换写入 `plan_demand_snapshots`，写 `demand_snapshot_at/by`。
3. 生成任务（P0 规则）：对每条计划行，若 `harvest_start` 落在该周内（或采收窗口与该周相交且无更早周已生成），生成 1 条 `task_type='采收'` 任务：`title="采收{品种}（{地块}）"`、`assignee=计划行 owner_user_id`、`checker` 为空（由主管后续指派或取周负责人）、`due_date=harvest_start`、`plan_id=计划行 ID`、`source_key="plan:{plan_id}:harvest:{week}"`；`ON CONFLICT DO NOTHING`。
4. 更新 `plan_weeks`：`status='published'`、`published_at/by`、`version+1`。
5. 写审计 `plan.publish`（含生成任务数、断档品种列表）。
6. 推送 SSE `task.created`（每条新任务）与 `warning`（存在断档/漂移时）。

> 任务模板在 P0 只做"采收"一类；定植/田管等按需在后续规则表扩展（预留 `task_rules` 不在本期）。

### 5.3 刷新需求快照（仅已发布，权限 `plan:manage`）

- 事务：锁周行 → 重新抓取 M1 汇总与安全库存 → 整周替换快照 → `version+1` → 审计 `plan.demand.refresh`（记录前后差异）→ 发布 `warning` 事件（若断档状态变化）。
- 若 M1 对某品种需求变为 0，快照仍保留该行（`demand_kg=0`），以体现"曾发布过的需求口径"。

### 5.4 撤回发布（权限 `plan:manage`）

- `published → draft`：清空/不删快照？**保留最近快照行但草稿态不读取**（便于再次发布前对比），审计 `plan.unpublish`；已生成任务保留（不删）。
- 再次发布时，快照整体替换、任务靠 `source_key` 幂等跳过。

---

## 6. 接口设计

### 6.1 周计划聚合读取（改造现有 `GET /api/v1/plans?week=`）

```json
{
  "week": "2026-W52",
  "status": "published",
  "demand_ref": {
    "mode": "snapshot",              // draft 时为 "live"
    "captured_at": "2026-12-21T17:30:00+08:00",
    "has_drift": true,
    "drift": [
      {"variety_id": 1, "variety_name": "空心菜", "snapshot_kg": 160, "live_kg": 185, "delta_kg": 25, "safety_stock_delta_kg": 0}
    ]
  },
  "supply": [
    {
      "variety_id": 3, "variety_name": "上海青", "category": "叶菜", "tier": "第一梯队",
      "demand_kg": 110, "sales_kg": 90, "processing_kg": 0, "dining_kg": 20, "other_kg": 0,
      "safety_stock_kg": 35, "planned_harvest_kg": 45, "supply_kg": 80,
      "shortage_kg": 30, "status": "shortage", "flags": ["drift"], "live_demand_kg": 135
    }
  ],
  "rows": [
    {
      "id": 12, "week": "2026-W52", "plot_id": 2, "plot_name": "A2 叶菜二区",
      "variety_id": 3, "variety_name": "上海青", "category": "叶菜", "tier": "第一梯队",
      "area_mu": 1.0, "sow_date": "2026-12-01", "transplant_date": "2026-12-11",
      "harvest_start": "2026-12-20", "harvest_end": "2026-12-26", "harvest_window": "12-20 ~ 12-26",
      "owner_user_id": 3, "owner_name": "阿明", "expected_harvest_kg": 45,
      "destination": "销售/配送", "version": 1
    }
  ]
}
```

- 兼容策略：现有桌面端读取 `rows`；`supply` 为新增核心结构，`rows` 不再含 `demand_kg/status`。

### 6.2 计划行编辑（草稿态）

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/v1/plans` | `plan:manage` | 新增计划行；周状态必须为 draft（或不存在，自动建草稿周） |
| PATCH | `/api/v1/plans/:id` | `plan:manage` | 修改计划行（面积/日期/可采收量/责任人/去向等） |
| DELETE | `/api/v1/plans/:id` | `plan:manage` | 软删除计划行（仅草稿周） |

请求体（POST）示例：

```json
{
  "week": "2026-W52", "plot_id": 2, "variety_id": 3, "area_mu": 1.0,
  "sow_date": "2026-12-01", "transplant_date": "2026-12-11",
  "harvest_start": "2026-12-20", "harvest_end": "2026-12-26",
  "owner_user_id": 3, "expected_harvest_kg": 45, "destination": "销售/配送"
}
```

校验：日期顺序 `sow ≤ transplant < harvest_start ≤ harvest_end`；`area_mu > 0`、`expected_harvest_kg > 0`；地块/品种/责任人存在；同周同地块同品种允许多行（不同茬口）。

### 6.3 周状态操作

| 方法 | 路径 | 权限 | 请求体 | 返回 |
| --- | --- | --- | --- | --- |
| POST | `/api/v1/plan-weeks/:week/publish` | `plan:manage` | `{"version": 2}` | `{week, status:"published", generated_task_ids:[...], skipped_tasks:n, warnings:[...]}` |
| POST | `/api/v1/plan-weeks/:week/unpublish` | `plan:manage` | `{"version": 3}` | `{week, status:"draft"}` |
| POST | `/api/v1/plan-weeks/:week/refresh-demand` | `plan:manage` | `{"version": 3}` | `{week, demand_ref:{...}, warnings:[...]}` |

所有写操作支持 `Idempotency-Key`（沿用现有中间件）；版本冲突返回 `409 CodeConflict`。

### 6.4 对既有接口的影响

- `GET /api/v1/dashboard/summary?week=`：内部改读"供应对比"（发布读快照 / 草稿读实时），KPI 口径见 4.3；响应字段保持兼容，`shortage_count` 改为品种数。
- `GET /api/v1/plans?week=`：响应结构升级（见 6.1）。
- M1 接口不变；`POST/PATCH/DELETE /api/v1/demands` 成功后，若命中已发布的周，服务端追加一条 `warning`（`type=demand.drift`，不落库，仅 SSE）提示计划员。

---

## 7. 桌面端交互设计（MyGo 原生，无 WebView）

### 7.1 周滚动计划页布局（自上而下）

1. **标题行**：`周滚动计划` + 业务周 + 状态徽标（`草稿` / `已发布`）+ 引用说明：
   - 草稿：`需求实时引用 M1 汇总（每 30s 或切换/操作后刷新）`
   - 已发布：`需求已冻结于 12-21 17:30`；若漂移：红色/警示文案 `M1 需求已变化：空心菜 +25 kg、上海青 +25 kg` + 按钮 `刷新需求快照`（仅 `plan:manage`）
   - 右侧按钮：`发布计划`（草稿）/ `撤回发布`（已发布），按 `plan:manage` 显隐。
2. **品种供需对比表**（每品种一行）：

   | 品种 | 类别 | 梯队 | 周需求kg | 销售 | 加工 | 餐饮 | 其他 | 安全库存 | 计划可采收 | 可供应量 | 缺口 | 状态 | 标记 |
   | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |

   - 状态着色：充足绿 / 偏紧黄 / 断档红；`未排产`、`无需求`、`需求变化 +25` 用徽标/文字标在"标记"列。
   - 行内不再出现手填需求。
3. **计划行明细表**：

   | 品种 | 地块 | 面积亩 | 采收窗口 | 责任人 | 预计可采收kg | 去向 | 操作 |
   | --- | --- | --- | --- | --- | --- | --- | --- |

   - 草稿态显示 `编辑` / `删除` 与 `新增计划行` 表单卡；已发布态隐藏操作列（显示"已发布，如需调整请先撤回发布"）。
4. **新增/编辑计划行表单**（草稿态）：地块下拉、品种下拉、面积、播种/定植/采收起止日期、责任人下拉、预计可采收 kg、去向、保存/取消。
   - 实时提示条（选择品种后）：`M1 周需求 {D} kg；该品种已排产 {H} kg；本行 +{E} kg → 发布后缺口 {max(0, D-(H+E+safety))} kg`。
   - 保存 → 刷新聚合 → 供需对比与提示即时更新。
5. **发布确认对话框**：展示"将生成 N 条采收任务、断档品种 M 个、需求引用方式（实时→冻结快照）"；确认调用发布接口；成功后提示生成任务数并刷新。

### 7.2 SSE 与自动刷新

- 现有 `warning,task,rectification` 主题复用：`demand.drift`、断档预警走 `warning`；发布生成任务走 `task`。桌面端收到事件后刷新当前周计划与看板。
- 草稿周实时性：切换页面/周、任何 M1 写入后的 SSE 事件、以及 30s 定时器触发 `reloadAsync`（避免频繁轮询数据库）。

---

## 8. 权限、审计与 SSE

| 权限点 | 角色 | 说明 |
| --- | --- | --- |
| `plan:view` | 全部角色（现有） | 查看周计划、供需对比 |
| `plan:manage`（新增） | boss、supervisor | 新增/修改/删除计划行、发布、撤回、刷新需求快照 |

审计事件（沿用 `audit_logs`）：`plan.row.create / plan.row.update / plan.row.delete`、`plan.publish`、`plan.unpublish`、`plan.demand.refresh`。

SSE 事件：

| 主题 | type | 触发 |
| --- | --- | --- |
| warning | `demand.drift` | M1 需求写入命中已发布周 |
| warning | `plan.shortage` | 发布/刷新快照后出现或消除断档（可选，P0 可只在发布时提示） |
| task | `task.created` | 发布生成任务 |

---

## 9. 影响面与实施拆分

| 步骤 | 内容 | 主要文件 |
| --- | --- | --- |
| S1 数据层 | `0003_plan_week_demand.sql`（建表、回填、删列、`tasks.source_key`）；更新 seed（当前周已发布、下周草稿） | `migrations/`、`internal/platform/{models,seed}.go` |
| S2 供应聚合 | `internal/plan` 新增：`Supply(week)`、`DemandRef`、草稿/快照切换、漂移检测、`GET /plans` 新结构 | `internal/plan/`、`pkg/dto` |
| S3 计划编辑与状态机 | 计划行 CRUD、重新发布/撤回/刷新、任务生成（`source_key` 幂等）、审计、SSE | `internal/plan/`、`internal/task/`（复用推送） |
| S4 看板适配 | `internal/performance` 改读供应对比，口径 4.3 | `internal/performance/` |
| S5 桌面端 | 周计划页重构（状态条 + 供需对比表 + 计划行表 + 表单 + 发布确认）；权限 `plan:manage` 显隐；SSE 刷新 | `cmd/desktop/{views,view_plans,app,api}.go` |
| S6 验证与文档 | 单测（聚合/漂移/幂等/状态机）、冒烟脚本、契约测试、快照、README/报告 | `scripts/`、`docs/`、`cmd/desktop/*_test.go` |

---

## 10. 验收标准（测试要点）

1. 草稿周：M1 新增/删除需求后，`GET /plans` 的 `supply[].demand_kg` 实时变化，`mode=live`，无快照行。
2. 发布周：发布后快照行数 = 品种数；再改 M1 → `has_drift=true`、`drift[].delta_kg` 正确，`supply[].demand_kg` 仍为快照值；看板/预警不变但出现漂移提醒。
3. `refresh-demand` 后：快照更新为新 M1 值、`has_drift=false`、审计新增 `plan.demand.refresh`、看板随新快照变化。
4. 发布生成任务：每条符合条件的计划行生成 1 条采收任务；重复发布/撤回再发布不重复建单（`source_key` 幂等，返回 `skipped_tasks`）。
5. 已发布周禁止修改计划行（403/409 按设计返回 409 业务冲突或 400 状态不允许），撤回后可编辑。
6. 边界：有需求无计划 → `unplanned`、断档、缺口=需求；有计划无需求 → `no_demand`，不计入达成率分母与断档数；同品种多行时聚合正确。
7. 并发：两个客户端带相同旧 `version` 发布 → 一个成功一个 409。
8. 看板：达成率分母排除无需求品种、含未排产的第一梯队品种；断档次数按品种。
9. 回归：M1 冒烟/契约测试、桌面端既有 4 页视图测试与快照全部通过（更新后的周计划快照）。

---

## 11. 待确认问题（附推荐）

1. **草稿周需求刷新方式**：推荐"实时跟随 M1"（页面/事件触发刷新，无手动步骤）；备选"仅手动点引用按钮才更新"（更可控但易忘刷新）。—— 推荐前者。
2. **已发布周遇到 M1 变化**：推荐"只提示不自动改，由 `plan:manage` 选择刷新快照或撤回重排"；备选"自动跟随最新需求"（简单但破坏发布稳定性）。—— 推荐前者。
3. **已发布周是否允许直接增补计划行**：推荐"不允许，先撤回发布再调整"（状态清晰、审计简单）；备选"允许增补并实时更新预警"。—— 推荐前者，若实际管理上需要"滚动加行"可改为按周锁定可配置。
4. **无需求品种的达成率口径**：推荐"不计入分母、单列 `无需求` 标记"。—— 推荐前者。

确认以上 4 点（或指出调整）后，按第 9 节 S1–S6 落地实现。
