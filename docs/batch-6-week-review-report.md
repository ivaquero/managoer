# 批次 6 · 周复盘回写 M2（P0 闭环收口）

## 一、目标与结论

补齐 P0 管理闭环最后一环「绩效 → 周复盘 → 回到 M2」。此前 M3 执行完成的实际采收回写（`syncPlanActual`）与已发布周锁定均已实现，但缺少一个管理者显式确认、汇总复盘并关闭周的动作：`plan_weeks.status` 的 `closed` 态从未启用，复盘结论无持久化，确认值无法回写 M2 供应计算。

本批次实现周复盘完整闭环，并补齐 `closed → published` 的撤回复盘动作使状态机自洽。P0 主闭环（需求 → 计划 → 任务 → 检查 → 绩效 → 周复盘 → 计划）至此全部打通。

## 二、实现范围

### 2.1 后端

| 项 | 内容 |
|---|---|
| 迁移 | `0006_week_review.sql`：`week_reviews` 表（week 唯一、decisions、confirmed_harvest JSONB、reviewer、timestamp）；`plan_weeks` 增 `reviewed_at/reviewed_by` |
| Service | `internal/plan/review.go`：`DraftReview`（M1-M5 汇总只读草案）、`SubmitReview`（版本锁 + 确认值回写 + 关闭周 + SSE + 审计）、`ReopenWeek`（撤回复盘） |
| 汇总口径 | 任务/整改指标与 M5 看板同源（全部未删除记录，按时率按完成日 ≤ 截止日、按期销项按复查日 ≤ 期限）；供应复用 `computeSupply`，已发布/已关闭周均读快照 |
| 回写规则 | `harvest_confirms` 的 kg 回写 `planting_plans.actual_harvest_kg`；kg ≤ 0 置 NULL（供应回退预计值），与 M3 口径一致；供应量即时重算 |
| 路由 | `GET /plan-weeks/:week/review`（`plan:view`）、`POST .../review`（`plan:manage`）、`POST .../reopen`（`plan:manage`） |
| 权限 | 草案只读需 `plan:view`；提交/撤回需 `plan:manage`。普通员工 403、工人不可提交 |

### 2.2 桌面端

- 周计划页已发布态新增「周复盘」按钮；复盘面板展示汇总指标、预警、逐计划行采收确认输入、结论输入、提交/撤回复盘。
- API 客户端新增 `ReviewDraft` / `SubmitReview` / `ReopenWeek`；reload 时按 `plan:view` 与周状态加载草案。
- 已关闭态显示「撤回复盘」，关闭周的提交按钮隐藏，计划行只读。

### 2.3 状态机

`draft → published（发布生成任务）→ closed（复盘关闭，回写确认值）→ published（撤回复盘，作废复盘记录）`

- 草案实时计算不落库；提交时落 `week_reviews` 并加锁周。
- 乐观锁：发布/撤回/刷新/复盘/撤回复盘均校验 `version`，变更返回 409。
- 幂等：提交复盘、发布复用 `Idempotency-Key` 中间件。

## 三、验证结果

| 项 | 结果 |
|---|---|
| 环境 | PostgreSQL 干净重建，6 个迁移全部执行，`week_reviews` 结构与预期一致 |
| 端到端（手动） | 草案 6 行、确认 180kg 回写后供应 140→180、周 closed、重复提交 409、计划行编辑 409、employee 403 |
| 契约测试 | `TestWeekReviewLifecycleAgainstServer`：草案→提交→回写→关闭→锁定→撤回复盘→再提交全通过；可 `-count=2` 重复运行 |
| 单测 | `review_test.go`：`reviewText` 边界、`mustJSON` 序列化、`validateReviewConfirms` 非法输入 |
| 冒烟 | `scripts/smoke.sh` 新增 P0 闭环段，exit=0，可重复运行（清理逻辑覆盖 closed 周） |
| 快照 | 新增 `09-week-review.png`，复盘面板渲染正常（汇总、预警、确认输入、提交按钮） |
| 静态/编译 | `go vet ./...` 无输出；`go build ./...` 通过 |
| 全量测试 | `go test ./...` 全绿（cmd/desktop 与 7 个 internal 包） |
| 交叉编译 | darwin/arm64 桌面端、linux/amd64 服务端均通过 |

## 四、发现并修复的问题

1. **测试周冲突**：M3 契约测试与周复盘契约测试均用 +35 天周，后者关闭该周后前者清理逻辑只处理 published 导致失败。已将周复盘测试移至 +42 天周、冒烟复盘段移至 +49 天周，三者错开。
2. **closed 周无法重置**：冒烟/契约测试重复运行时，已关闭周无法清理。补齐 `reopen` 动作（管理者撤回复盘），同时使状态机完整。
3. **冒烟版本错用**：提交复盘时用发布前 `version` 导致 409；改用草案返回的新版本。
4. **JSONB 写入**：确认值列表写入 `confirmed_harvest` 使用显式 `CAST(? AS jsonb)`，避免 M4 曾出现的空字符串 22P02 问题。

## 五、已知限制

1. 周复盘草案的任务/整改指标统计全部未删除记录（与 M5 看板一致），并非严格按周切片；跨周任务会计入当前查看周。这是 P0 的口径选择，若需按周精确统计需扩展任务与检查单的周归属。
2. 损耗率 / 质量合格率 / 试种成功率三个 P1 指标仍为 `null`，依赖 M6/M8/M11。
3. 复盘结论为自由文本，尚无结构化「异常整改 / 试种评估」字段；P1 扩展 M11 后可结构化。
4. `docs/` 目录被仓库既有 `.gitignore` 忽略，本报告在磁盘可查但未纳入版本控制（前五份报告同样如此）。

## 六、下一步

P0 主闭环已完成。P1 扩展建议顺序：

1. **M6 库存与采购**：接收 M3 采收入库，补 `loss_rate`；M7 销售出库、M8 加工领用统一出入库口径。
2. **M8 加工管理**：补 `quality_pass_rate`，批次追溯与领用库存。
3. **M11 试种评估**：补 `trial_success_rate`，评估结论进入推广决策但不自动替换第一梯队。
4. **周复盘结构化**：随 M11 落地，将复盘中的异常整改与试种评估从自由文本升级为结构化字段。
