# 批次 8 · P1 扩展：M7 销售与配送

## 一、目标与结论

按批次 7 报告建议推进 P1 的 M7 销售与配送：建立客户、订单、配送三段数据，关闭两处此前明确记录的口径缺口——**销售出库不再手工登记**，由配送动作自动写入 `inventory_movements(out, ref_type='sale')`；**订单确认回写 M1 需求**，使销售预测直接进入周计划的需求侧。至此 M6 库存的 `sale` 流水来源由手工升级为单据驱动，P0 闭环与 P1 扩展进一步贯通。

提交与推送：批次 7 代码已于本批次开始前提交并推送，远端 `master` 为 `320ee80`（`feat: add P1 inventory, processing and trial modules with dashboard metrics`）。

## 二、实现范围

### 2.1 后端

| 项 | 内容 |
|---|---|
| 迁移 | `migrations/0010_sales.sql`：`sales_customers`（客户）、`sales_orders`（订单）、`sales_deliveries`（配送）；订单含 `demand_id` 回写指针与 `inventory_batch_id` 出库批次；配送含 `movement_id` 指向自动生成的库存流水 |
| 权限 | 新增 `sales:view` / `sales:manage`；boss/supervisor 全权限，sales 读写，warehouse 只读，employee 无权限（403） |
| Service | `internal/sales/sales.go`：客户 CRUD（新建）、订单 CRUD、状态机 `draft → confirmed → delivered`，以及 `cancelled`；配送登记 |
| 需求回写 | 确认订单时通过 `demand.Service.Create` 写入一条 `source='sales'` 的 M1 需求，周次取订单日期的 ISO 周，备注含订单号；`demand_id` 注入订单，重复确认返回 409 且不重复回写 |
| 库存联动 | 配送时在同一事务内调用 `inventory.Service.CreateMovement` 写 `out` 流水（`ref_type='sale'`、`ref_id=订单 ID`），再写配送记录并置订单为 `delivered`；重复配送 409；未关联库存批次的订单拒绝配送 |
| 库存校验 | 确认订单即校验批次结存，库存不足返回 409；配送数量须大于 0 且不超过订单数量，留空按订单数量出库 |
| 审计 | 客户新建、订单新建/确认/配送/取消均写 `audit_logs` |

订单号为必填但允许留空自动生成（`SO-YYYYMMDD-<5位序号>`），重复订单号返回 409。

### 2.2 桌面端

- 侧栏「P1 扩展」新增「销售与配送」入口（`views.go`）。
- `cmd/desktop/view_sales.go`：新建客户表单、新建订单表单（客户/品种/农产品批次/数量/单价/日期）、订单表格（四种状态与操作按钮）、配送登记面板、配送记录表格。
- `api.go` 新增 8 个方法（客户列表/新建、订单列表/新建/动作/配送、配送记录）；`app.go` 新增 4 个数据信号与 12 个表单信号，reload 按 `sales:view` 权限加载。
- 快照新增 `13-sales.png`，展示四种订单状态、需求 ID 与配送出库流水关联。

### 2.3 种子与冒烟

- `seed_sales.go`：幂等写入 2 客户（零售/餐饮）、3 订单（confirmed/draft/cancelled），已确认订单回写一条 M1 需求；由 `Seed` 在 `seedP1` 之后调用。
- `smoke.sh` 新增 M7 段：新建客户→新建订单→确认（断言 `demand_id` 非空）→配送（断言配送记录含 `movement_id`）→库存批次出库量 20/结存 70→重复配送 409→employee 403。
- `sales_integration_test.go`：端到端契约，覆盖草稿金额 240、需求回写、自动出库后结存 70、重复配送拒绝、sales 角色可读、employee 403。
- `internal/sales/sales_test.go`：守护查询行到 DTO 的映射与状态常量。

## 三、验证结果

| 项 | 结果 |
|---|---|
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过；`TestM7SalesAgainstServer`、`TestSnapshots` 显式 `-v` 复跑通过 |
| `scripts/smoke.sh` | exit=0；M7 段全部断言通过，实测订单确认回写 `demand_id=31`、配送流水 `movement_id=22`、出库 20kg 后结存 70kg |
| 快照 | 13 张，新增 `13-sales.png` |
| 交叉编译 | darwin/arm64 桌面端、linux/amd64 服务端通过 |
| 服务状态 | 重启后 `/healthz` 200，迁移 `0010_sales.sql` 已应用，种子客户/订单可读 |

## 四、口径说明与已知限制

1. **回写而非双写**：M1 需求由确认动作新增一条，取消订单不删除已回写需求（需求作为历史预测保留，可在 M1 手动删除），避免跨模块硬删除。
2. **配送即出库**：库存流水在配送时生成，不在确认时生成；确认仅做可用量校验，因此确认后至配送前仍可能被其他单据消耗库存，届时配送返回 409。
3. **部分配送**：单订单只允许一次配送且数量不超过订单量，未实现分批配送与尾单状态；超出部分需另建订单。
4. **无收款/发票**：M7 当前只覆盖订单、配送与客户，不记录收款、发票与应收；需求文档中的“收款可选”留待后续。
5. **加工领用仍未联动**：M8 加工批次的 `source_batch_id` 仍是登记字段，领用库存尚未自动写流水；这是 P1 下一个可闭合的口径缺口。
6. `docs/` 被仓库既有 `.gitignore` 忽略，本报告与前八份报告一致，不进入版本库。

## 五、下一步

P1 剩余模块：M9 知识与培训、M10 人员与纪律、M12 报表驾驶舱。建议优先 **M8 加工领用自动出库**（在 M7 建立的联动范式上补齐 `processing` 的库存来源），随后再做 M9/M10 的留痕模块与 M12 报表聚合。
