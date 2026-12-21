# 批次 7 · P1 扩展：M6 库存 / M8 加工 / M11 试种

## 一、目标与结论

按 design.md「P0 先跑通闭环、M6–M13 在 P1 扩展」的递进顺序，本批次实现 P1 三个核心业务模块——M6 库存与采购、M8 加工管理、M11 试种评估，并将 M5 绩效看板中三个长期为 `null` 的 P1 指标（损耗率/质量合格率/试种成功率）替换为业务数据实时聚合。至此 M5 全部七个 KPI 均有真实口径，绩效「只读业务数据、不手工填数」原则贯穿 P0/P1。

## 二、实现范围

### 2.1 后端

| 模块 | 迁移 | Service / 路由 | 关键口径 |
|---|---|---|---|
| M6 库存 | `0007_inventory.sql`：`inventory_batches`（批次，produce/input）、`inventory_movements`（in/out/loss/adjust 流水） | `internal/inventory/inventory.go`：批次 CRUD、出入库登记、结存查询、损耗率 | 结存 = 入库 − 出库 − 损耗 + 调整；超领/超损耗返回 409；损耗率 = produce 批次 loss/in |
| M8 加工 | `0008_processing.sql`：`processing_batches`（领用库存批次、投入/产出、产出率、质检、保质期、成本） | `internal/processing/processing.go`：批次 CRUD、质检登记、合格率 | 产出率 = output/input；质检 passed/failed/pending；合格率 = passed/(passed+failed) |
| M11 试种 | `0009_trial.sql`：`trial_batches`（产量/成本/病虫害/市场/复种评分、结论） | `internal/trial/trial.go`：批次 CRUD、评估登记、成功率 | 评分 0–5；结论 success/failed/pending；成功率 = success/(success+failed)，pending 不计入分母 |

权限：新增 `inventory:view/manage`、`processing:view/manage`、`trial:view/manage` 六个权限点。boss/supervisor 全权限；仓管仅库存、加工仅加工、销售仅库存只读；普通员工无三模块权限（403）。

### 2.2 M5 指标接入

- `performance.Summary` 与 `Breakdown` 均调用三个 Service 的聚合方法，替换原 `null` 占位；两处同源，契约测试断言一致。
- 损耗率只统计 `kind='produce'` 批次，避免农资采购入库稀释分母（种子数据 8kg/100kg = 8%，而非 8/150）。
- 无对应业务数据时保留 `nil`，看板显示「—」，不伪造 0%。

### 2.3 桌面端

- 侧边栏新增「P1 扩展」分组：库存与采购 / 加工管理 / 试种评估三个页面（`cmd/desktop/view_p1.go`）。
- 库存页：批次表格（入库/出库/损耗/结存）+ 流水表格 + 新建批次/出入库登记表单（按权限显隐）。
- 加工页：批次表格（产出率/质检/成本）+ 质检通过/不合格操作。
- 试种页：批次表格（六项评分/结论）+ 成功/失败评估操作。
- 看板三个 KPI 卡由占位「—」改为真实指标（快照显示 8% / 50% / 67%）。
- API 客户端新增 10 个方法；reload 按 view 权限加载三类数据；新增快照 `10-inventory.png`、`11-processing.png`、`12-trial.png`。

### 2.4 种子与冒烟

- `seed_p1.go`：幂等写入 2 个库存批次（含 4 条流水）、2 个加工批次（1 passed / 1 failed）、4 个试种批次（2 success / 1 failed / 1 pending）。
- `smoke.sh` 新增 P1 段：批次创建→入库→损耗→超领拒绝（409）、加工质检、试种评估、三模块 employee 403；M5 段断言改为三指标非空且与看板同源。

## 三、验证结果

| 项 | 结果 |
|---|---|
| 环境 | PostgreSQL 干净重建，9 个迁移全部执行；种子计数：库存批次 2 / 流水 4 / 加工 2 / 试种 4 |
| 指标实测 | 损耗率 8%、质量合格率 50%、试种成功率 66.7%（Summary 与 Breakdown 一致） |
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过（新增 inventory/processing/trial 单测 + P1 契约测试 + 更新 M5 契约断言） |
| `scripts/smoke.sh` | exit=0，P1 段全部断言通过 |
| 快照 | 12 张，新增 3 张 P1 页面；看板三指标由占位改为真实值 |
| 交叉编译 | darwin/arm64 桌面端、linux/amd64 服务端均通过 |

## 四、口径说明与已知限制

1. **损耗率口径**：仅农产品批次（produce）的 loss/in；农资领用走 out 不计损耗。重复质检/重复评估以最新结论覆盖。
2. **全局聚合**：三指标统计全部未删除记录，非按周切片（与 M5 任务/整改指标一致）。跨周业务会计入当前查看周，这是 P0/P1 统一口径选择。
3. **M6 采购与出库来源**：流水 `ref_type` 记录 harvest/sale/processing/manual 等来源，但 M7 销售、M8 加工领用尚未自动写入库存流水（当前为手工登记），后续 P1 模块接入时需补自动联动。
4. **质量合格率**：以加工批次质检结论为准，未接入 M4 检查单的质量项；试种成功率以评估结论为准，结论仅供推广决策，不自动替换第一梯队。
5. 报告位于 `docs/`，该目录被仓库既有 `.gitignore` 忽略，与前六份报告一致。

## 五、下一步

P1 剩余模块：M7 销售与配送（订单/配送/客户，联动库存出库与需求）、M9 知识与培训、M10 人员与纪律、M12 报表驾驶舱。建议优先 M7——它可将 M6 库存的 `sale` 出库从手工登记升级为订单自动联动，并反哺 M1 需求。
