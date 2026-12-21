# 批次 9 · P1 扩展：M8 加工领用自动出库

## 一、目标与结论

按批次 8 报告建议，关闭 P1 最后一处库存口径缺口：**加工批次领用库存不再手工登记流水**，由领用动作在事务内自动生成 `inventory_movements(out, ref_type='processing')`。至此设计文档 §5 约定的「M6 库存由 M3 采收入库、M7 销售出库、M8 加工领用」三条来源全部实现单据驱动、统一流水。

提交与推送：批次 8 代码已于本批次开始前提交并推送，远端 `master` = `dbdc642`（`feat: add M7 sales and delivery with inventory outbound linkage`）。本批次改动**尚未提交**。

## 二、实现范围

### 2.1 后端

| 项 | 内容 |
|---|---|
| 迁移 | `migrations/0011_processing_issue.sql`：`processing_issues` 表（batch_id / source_batch_id / quantity_kg / happened_at / movement_id / note），`(batch_id, source_batch_id)` 唯一约束防重复领用 |
| DTO | `ProcessingBatchDTO` 新增 `IssuedKg`（已领用累计）；新增 `ProcessingIssueDTO`、`CreateProcessingIssueRequest` |
| Service | `internal/processing/processing.go`：`Issues(batchID)` 查询领用记录；`Issue(id, req, actor)` 领用动作 |
| 库存联动 | 领用在同一事务内调用 `inventory.Service.CreateMovement` 写 `out` 流水（`ref_type='processing'`、`ref_id=加工批次 ID`），再落领用记录；重复领用（同批次同来源）409 |
| 投入口径 | 领用后 `input_kg` 以领用累计（`SELECT SUM(quantity_kg) FROM processing_issues`）为准重算，`yield_rate = output_kg / input_kg`；产出量可先为 0 后补录 |
| 校验 | 领用量 > 0、来源批次须为农产品批次、库存充足（复用 `CreateMovement` 的 409）、批次存在 |
| 审计 | 领用写 `audit_logs`（`processing.batch.issue`，含量/来源/流水 ID） |

路由：`GET /api/v1/processing/issues?batch_id=`、`POST /api/v1/processing/batches/:id/issue`，均沿用 `processing:view` / `processing:manage` 权限，不新增权限点（加工领用属加工域职责）。

### 2.2 桌面端

- `cmd/desktop/view_p1.go` 加工页新增「领用库存」面板（加工批次 / 来源批次 / 领用量三个控件与领用按钮），批次表新增「已领用」列，新增「领用记录」表（加工批次 / 来源批次 / 领用量 / 日期 / 流水 ID / 备注）。
- `api.go` 新增 `ProcessingIssues` / `IssueProcessingBatch`；`app.go` 新增 `procIssues` 数据信号与 `piBatch/piSource/piQty` 表单信号，reload 按 `processing:view` 加载领用记录。
- 快照 `11-processing.png` 更新，展示领用面板、已领用列与流水 ID 关联。

### 2.3 种子与测试

- 种子保持不动：历史加工批次 P-001/P-002 为登记数据（`input_kg` 已填），不补领用流水，避免改写既有 M5 损耗率口径（8%）。领用联动由冒烟与契约测试验证。
- `processing_test.go`：新增 `TestBatchRowDTOMapsIssuedKg` 守护领用量映射。
- `processing_issue_integration_test.go`（新增）：端到端契约——新建库存批次入库 100→加工批次→领用 25→断言 `issued_kg=25` / `input_kg=25` / 库存出库 25 结存 75 / 重复领用 409 / 领用记录含 `movement_id` / processor 可读 / employee 403。
- `smoke.sh` 新增 M8 领用段：上述同一链路，含重复 409、流水关联、库存结存断言。

## 三、验证结果

| 项 | 结果 |
|---|---|
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过；`TestM8ProcessingIssueAgainstServer`、`TestSnapshots` 显式复跑通过 |
| `scripts/smoke.sh` | exit=0；M8 段实测 `issued_kg=25`、`input_kg=25`、流水 `movement_id=43`、库存 out=25/balance=75、重复领用 409、employee 403 |
| 快照 | 13 张，`11-processing.png` 更新（领用面板/已领用列/领用记录表） |
| 交叉编译 | darwin/arm64 桌面端、linux/amd64 服务端通过 |
| 服务状态 | 重启后 `/healthz` 200，迁移 `0011_processing_issue.sql` 已应用，`GET /processing/issues` 返回 200 |

## 四、口径说明与已知限制

1. **投入以领用为准**：一旦发生领用，`input_kg` 被重写为领用累计值；新建批次时填写的 `input_kg` 仅作占位，领用后失效。历史种子批次无领用记录，`IssuedKg=0` 但 `input_kg` 保留登记值，两条口径并存（展示时分别列出「投入 / 已领用」）。
2. **单一来源批次不可重复领用**：`(batch_id, source_batch_id)` 唯一约束。若需从多个库存批次领用，可分别建不同来源记录；同一来源需追加时须先删除原领用记录（当前无删除接口）。
3. **产出率需补录产出**：领用发生在产出登记之前时 `output_kg=0`、`yield_rate=0`；产出通过批次创建时一次性录入，尚无独立的产出补录动作。
4. **未联动 M5 质量合格率**：质量合格率仍以加工批次 `check_result` 为准，未接 M4 检查质量项。
5. `docs/` 被仓库既有 `.gitignore` 忽略，本报告与前八份一致，不进入版本库。

## 五、下一步

P1 剩余模块：M9 知识与培训、M10 人员与纪律、M12 报表驾驶舱（P2）。建议按里程碑顺序推进 **M9 培训记录**（支撑 M10 警告留痕），随后 M10 人员纪律留痕，最后 P2 的 M12 报表驾驶舱（汇总 M1–M11 全量指标）。
