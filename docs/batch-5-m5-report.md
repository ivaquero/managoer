# 批次 5 · M5 绩效明细交付报告（按人/地块/品种下钻）

日期：2026-12-21
范围：按 `design.md` 与 P0 顺序实施 M5 绩效明细。在既有看板汇总（`GET /dashboard/summary`）之上新增按责任人、地块、品种三个维度的只读下钻明细，配套 DTO、后端查询、桌面端看板表格、单测/契约测试/冒烟/快照。遵循「绩效只读业务数据，不手工填数」原则。

## 1. 交付物一览

| 层 | 文件 | 变更 |
| --- | --- | --- |
| DTO | `pkg/dto/dto.go` | 新增 `PerformanceDetail`（维度行：任务数/完成/逾期/按时率/执行记录率/执行量/整改数/销项数/按期销项率 + 品种供应口径）与 `PerformanceBreakdown`（三维度明细 + P1 占位指标 + 生成时间） |
| 后端 | `internal/performance/breakdown.go`（新） | `Breakdown(week)` 按三维度聚合任务与执行量（相关子查询避免重复计数）、整改按期销项率；品种维度复用 M2 周计划供需口径；P1 指标保留空值 |
| 路由 | `internal/performance/performance.go` | 新增 `GET /api/v1/dashboard/breakdown?week=...`，`dashboard:view` 权限守卫 |
| 桌面端 API | `cmd/desktop/api.go` | `apiClient.Breakdown(week)` |
| 桌面端状态 | `cmd/desktop/app.go` | 新增 `breakdown` 与 `perfByUser/perfByPlot/perfByVariety` 信号；reload 拉取明细并拆分绑定；退出登录清空 |
| 桌面端视图 | `cmd/desktop/views.go` | 绩效看板改为 ScrollView；新增三张下钻明细表（按责任人/地块/品种），品种表附需求/可供应/缺口/状态列；补充口径说明 |
| 单测 | `internal/performance/breakdown_test.go`（新） | 维度覆盖、SQL 结构、整改按期口径、比率换算与零分母、排序 |
| 契约测试 | `cmd/desktop/performance_integration_test.go`（新） | 真实后端三维度非空、比率范围、品种供应字段、与看板整改合计一致、P1 空值、employee 403 |
| 冒烟 | `scripts/smoke.sh` | 追加 M5 段：三维度明细、比率与计数断言、品种供应口径、P1 占位、整改合计对齐、employee 403 |
| 快照 | `docs/snapshots/06-dashboard.png`（重生成） | 看板新增三张绩效明细表的可视化 |

## 2. 关键设计与口径

### 2.1 三个维度

| 维度 | 分组键 | 任务归属路径 | 整改归属路径 |
| --- | --- | --- | --- |
| 按责任人 | `tasks.assignee_id` | 直接 | `rectifications.assignee_id` |
| 按地块 | `planting_plans.plot_id` | `tasks.plan_id → planting_plans` | `rectifications.inspection_id → inspections.plot_id` |
| 按品种 | `planting_plans.variety_id` | `tasks.plan_id → planting_plans` | `rectifications → inspections.task_id → tasks.plan_id → planting_plans.variety_id` |

- 地块/品种维度**仅统计归属到计划行的任务**：冒烟与演示中手工创建的任务无 `plan_id`，不计入这两个维度；按责任人维度则统计全部任务。因此三个维度的任务总数可能不同，属预期口径。
- 品种维度整改仅计入能与任务→计划关联的检查单；无任务关联的检查单（如种子中的日检）不计入品种维度整改。按责任人维度的整改合计与看板总数一致。

### 2.2 指标口径（与看板汇总同源）

- **任务数/完成/逾期**：完成 = `status='done'`；逾期 = 未完成且截止日已过。
- **按时完成率** = 已完成且 `completed_at::date <= due_date` 的占比，分母为该维度已完成任务；无完成时保持 0。
- **执行记录率** = 已完成任务中带未删除执行记录的占比。
- **执行量 kg** = 该维度全部任务关联执行记录 `quantity_kg` 之和；用相关子查询聚合，避免 join 造成重复计数。
- **整改数/销项数/按期销项率** = 变更工单与看板一致：按期 = 销项且 `reviewed_at::date <= due_date`；无销项时保持 0。
- **品种供应口径**：需求、可供应、缺口、状态直接复用 `plan.Service.Weekly(week)` 的 `SupplyRow`，保证与周计划页一致；无需求品种仍返回（状态 ok），但不计入看板达成率分母。
- **P1 占位**：损耗率、质量合格率、试种成功率依赖 M6 库存、M8 加工、M11 试种（均为 P1 占位包），在 P0 返回 `null`，桌面端显示「—/依赖 P1 接入」。

### 2.3 性能与一致性

- 每个维度执行 3 条查询（任务聚合、整改聚合、品种缺项补名），合计 9 条 SQL + 1 次周计划汇总；数据量为单机农场规模，无需缓存。
- 明细结果按维度 ID 升序稳定排序，便于快照与契约断言复现。

## 3. 验证矩阵

在重置后的本地开发库（`DROP DATABASE farm_platform WITH (FORCE)` → 新服务自动迁移 `0001`–`0005` 并写入新种子）上执行，全部通过：

| 验证项 | 结果 | 证据 |
| --- | --- | --- |
| `go vet ./...` / `go build ./...` | 通过 | 无输出、无错误 |
| `go test ./...` | 通过 | 含 M5 单测、M4/M5 契约测试及 M1–M4 全部既有测试 |
| `bash scripts/smoke.sh` | 通过（exit=0） | M5 段全部断言通过 |
| 快照重生成 | 通过 | `06-dashboard.png` 含三张绩效明细表 |
| 交叉编译 darwin/arm64 desktop | 通过 | `/tmp/farm-desktop-darwin-arm64` |
| 交叉编译 linux/amd64 server | 通过 | `/tmp/farm-server-linux` |

冒烟 M5 段关键输出：

```text
breakdown: user=2 plot=4 variety=4
user sample: [('阿明', 13, 2, 180, 2), ('小周', 1, 0, 0, 0)]
variety sample: [('空心菜', 160, 190, 'risk'), ('上海青', 110, 80, 'shortage'), ('茄子', 0, 60, 'ok'), ('黄瓜', 20, 75, 'ok')]
rect total from breakdown: 2 dashboard: 2
employee breakdown => http 403 (expect 403)
```

## 4. 已知限制与后续建议

1. **P1 指标未接入**：损耗率、质量合格率、试种成功率在 P0 为 `null`。接入 M6/M8/M11 后需补计算口径与明细列，并更新契约测试（当前断言 P0 为空值）。
2. **维度任务总数差异**：按责任人含无计划任务，地块/品种仅含有计划任务。看板用户若对比三表总数会看到差异，属口径设计；后续可在界面标注「按责任人含全部任务」以避免误解。
3. **品种维度整改覆盖**：无任务关联的检查单不进入品种维度整改统计，按人维度与看板总数才完全一致。若需品种维度也全量覆盖，需为检查单增加品种字段或明确地块主品种映射。
4. **查询次数**：明细每次 10 条 SQL（9 + 周汇总），当前规模可接受；数据量增大后建议改为单条 CTE 聚合或加缓存。
5. **人工桌面验收**：无交互桌面环境，看板明细仅通过无窗口渲染快照与视图测试验证；真实窗口滚动、宽度自适应与安装包产物尚未人工验收。

## 5. 下一步

P0 主闭环（需求 → 计划 → 任务执行 → 检查整改 → 绩效）已全部打通。按 `design.md` 第 10 节，后续进入 **P1 扩展**：M6 库存与采购、M7 销售订单、M8 加工与餐饮、M9 知识与培训、M10 人员与纪律、M11 试种评估，其中 M6/M8/M11 将补齐 M5 的三个 P1 绩效指标。也可先做 P0 收尾验证（周复盘回写 M2 的闭环演练）再进入 P1。
