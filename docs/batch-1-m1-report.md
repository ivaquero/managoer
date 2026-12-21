# 批次 1 · M1 需求与汇总 交付报告

对应 `design.md`：M1 需求与订单（P0）——销售/加工/餐饮需求简表、周需求汇总；边界为 **只输出需求，不直接改计划**，由 M2 据此排产。

## 1. 交付内容

### 1.1 数据库（`migrations/0002_demand.sql`）
- 新增 `demand_entries` 表：`week`（ISO 业务周）、`source`（sales 销售 / processing 加工 / dining 餐饮 / other 其他）、`variety_id`、`quantity_kg`（>0 约束）、`note`、`created_by`，并按设计约定包含 `created_at/updated_at/version/deleted_at`。
- 索引：`idx_demand_week`、`idx_demand_variety`。
- 种子数据：演示账号补充 `sales`（苏小莉，销售）、`processor`（何师傅，加工/餐饮）；本周 8 条 + 下周 4 条需求（仅当 `demand_entries` 为空时写入，兼容已有开发库）。

### 1.2 后端（`internal/demand`）
| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/v1/demands?week=YYYY-Www` | `demand:view` | 需求明细（品种/类别/梯队/来源/数量/备注/录入人） |
| GET | `/api/v1/demands/summary?week=YYYY-Www` | `demand:view` | 周需求汇总：按品种合计，并按销售/加工/餐饮/其他拆分；返回总合计与条数 |
| POST | `/api/v1/demands` | `demand:manage` | 录入需求；校验业务周、来源枚举、品种存在、数量 >0 且 ≤1,000,000、备注 ≤200 字；支持 `Idempotency-Key` |
| PATCH | `/api/v1/demands/:id` | `demand:manage` | 修改来源/品种/数量/备注（可选字段），`version+1` |
| DELETE | `/api/v1/demands/:id` | `demand:manage` | 软删除（写 `deleted_at`），`version+1` |

- 权限：`boss` 全部；`supervisor / sales / processor` 可查看+管理；`worker / inspector / warehouse / employee` 仅可查看。
- 所有写操作写审计日志（`demand.create / demand.update / demand.delete`）。
- 登录与 `/me` 响应新增 `perms` 字段，桌面端据此控制入口显隐与任务表单显示（RBAC 前后端一致）。
- 未新增任何修改 `planting_plans` 的代码：M1 只输出需求。

### 1.3 桌面端（MyGo 原生 UI，无 WebView）
- 侧栏新增首项 **「需求与汇总」**，登录后默认进入该页。
- 页面由三部分组成：
  1. **录入需求** 表单卡（来源下拉、品种下拉、数量 kg、备注、添加需求按钮）；无 `demand:manage` 权限时替换为只读说明。
  2. **周需求汇总（按品种）** 表格：品种 / 类别 / 梯队 / 销售kg / 加工kg / 餐饮kg / 其他kg / 合计kg，并显示“合计 xxx kg · n 条需求”。
  3. **需求明细** 表格：ID / 来源 / 品种 / 类别 / 数量kg / 备注 / 录入人 / 操作（删除，仅 `demand:manage` 可见）。
- 顶栏业务周切换会同步刷新需求明细、汇总、周计划、任务与看板；录入/删除成功后自动重新拉取。

## 2. 验证结果

| 验证项 | 结果 | 证据 |
| --- | --- | --- |
| 自动迁移与需求种子 | 通过 | 启动日志无错误；`GET /api/v1/demands` 返回 8 条本周需求；汇总合计 445.0 kg |
| 周需求汇总口径 | 通过 | 空心菜 销售130 + 加工30 = 160；上海青 销售90 + 餐饮20 = 110；小白菜 100+15=115；菜苔 40；黄瓜 20 |
| 录入 + 幂等 | 通过 | 冒烟脚本：同一 `Idempotency-Key` 两次 POST 返回同一 ID（13/13）；汇总 445 → 470 kg、8 → 9 条 |
| 修改 | 通过 | `PATCH /demands/13 {"quantity_kg":35}` 返回 35 kg |
| 软删除 | 通过 | `DELETE /demands/13` 后汇总还原为 445 kg / 8 条 |
| 边界（不改计划） | 通过 | 录入/删除前后周计划“空心菜”计划需求仍为 120 kg；契约测试逐行比对 `plans.Rows` 的 `id` 与 `demand_kg` 未变化 |
| RBAC | 通过 | `worker` POST `/demands` 返回 `403 {"code":40301,...}`；仅读角色界面显示“无录入/删除权限”且无删除按钮 |
| 桌面端视图 | 通过 | `TestPagesRenderAndNavigate`（默认需求页、汇总合计、明细录入人）、`TestDemandFormValidation`（未选品种/非法数量/离线提示）、`TestDemandReadOnlyRole` |
| 客户端 ↔ 后端契约 | 通过 | `TestAPIClientAgainstRunningServer`：需求创建 → 汇总增加 12.5 kg → 计划不变 → 删除 → 汇总还原；worker 被拒 |
| 渲染快照 | 通过 | `docs/snapshots/02-demands.png`（及 01/03–06 全量快照） |
| 单元测试 / 静态检查 | 通过 | `go test ./...`、`go vet ./...` 全部通过 |

## 3. 已知限制

1. 需求修改目前仅开放接口（PATCH），桌面端仅提供录入与删除入口；编辑表单待后续按需补充。
2. 需求与周计划仍是两套口径（计划行 `demand_kg` 为 Gate 阶段的演示值，M1 汇总为真实录入值）；**M2 排产时如何引用需求汇总**（自动带出/手工确认）属于下一批次设计点。
3. 需求变更暂未推送 SSE 事件（SSE 主题仍为 warning/task/rectification）；后续如需要“需求变化提醒计划员”再扩展主题。
4. 冒烟/契约测试会持续向开发库追加测试任务，未提供任务删除接口，开发库中任务数会逐步增加。

## 4. 下一步（M2 生产计划）

- 计划行新增/编辑、发布（发布后生成任务单）、种植计划书。
- 周计划引用 M1 周需求汇总作为“周需求”参考（建议：发布前对比差异，不自动覆盖已发布计划）。
- 看板/断档判定继续使用计划行的需求口径，待 M2 完成后统一为“计划引用需求汇总”。
