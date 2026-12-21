# 批次 14 · 运营增强：审计日志查询 验收报告

**范围**：审计日志只读查询（分页、筛选、筛选项聚合、CSV 导出）、桌面端「审计日志」页。
**定位**：对 M0 已落库的 `audit_logs` 写作留痕做查询与导出；不新增审计写入点、不修改既有写操作。
**结论**：已完成，全部测试与冒烟通过。

## 1. 交付内容

| 层 | 内容 |
| --- | --- |
| 服务 | `internal/platform/audit.go`：`parseAuditFilter`（筛选解析与校验）、`auditWhere`（参数化 SQL 条件 + LIKE 通配符转义）、`auditRow.toDTO`、`ListAuditLogs`、`AuditFacets`、`ExportAuditLogs`、`auditCSV` |
| 权限 | 沿用 `audit:view`（仅 `boss` 拥有；supervisor / worker / employee 等均 403）；不新增权限点 |
| DTO | `pkg/dto/dto.go` 新增 `AuditLogDTO`、`AuditLogPage`、`AuditUserOption`、`AuditFacets` |
| 路由 | `GET /api/v1/audit-logs`、`GET /api/v1/audit-logs/facets`、`GET /api/v1/audit-logs/export`（均要求 `audit:view`） |
| 桌面端 | `view_audit.go` 与侧栏「运营增强 → 审计日志」：总数/分页信息、操作人 / 动作 / 实体下拉、起止日期、关键词输入、查询/重置/导出 CSV、上一页/下一页、操作流水表格；`api.go` 新增 `AuditLogs`、`AuditFacets`、`AuditExport`，`app.go` 新增 11 个信号与按 `audit:view` 的加载/重置；复用 `view_report.go` 的 `saveExportFile` 将导出写入 `exports/` |
| 快照 | 新增 `docs/snapshots/21-audit.png`（共 21 张） |
| 文档 | 双语 README 增补「运营增强 · 审计日志」状态行与目录树说明；`docs/design.md` 第 7 节补充审计接口说明 |

## 2. 接口与口径

- **列表** `GET /audit-logs`：查询参数 `action`、`entity`、`user_id`（`0` 表示系统写入，无操作用户）、`from` / `to`（`YYYY-MM-DD`，含当日）、`q`（关键字，匹配动作 / 实体 / 实体 ID / 详情 JSON）、`page`（≥1）、`page_size`（1–100，默认 20）；按 `created_at` 倒序、`id` 倒序返回；响应含 `items / total / page / page_size / pages`。
- **校验**：非法页码、`page_size > 100`、非法日期、`from > to`、非整数 `user_id` 均返回 400。
- **联表**：左联 `users` 取操作人显示名与角色（无对应用户时显示为空，DTO 中 `user_id` 为 `null`）；用户筛选值为 `0` 时只匹配 `user_id IS NULL`。
- **筛选项** `GET /audit-logs/facets`：全量 `DISTINCT action`、非空 `DISTINCT entity`、出现在审计日志中的用户选项（`id / name / role`），以及 `has_system`（是否存在系统写入）。
- **导出** `GET /audit-logs/export`：沿用同一组筛选参数，导出最新最多 5000 条；UTF-8 BOM，列顺序 `日志ID, 时间, 操作人, 角色, 动作, 实体, 实体ID, 详情`，角色输出中文名，`Content-Disposition` 文件名 `mancha-audit-YYYYMMDD-HHMMSS.csv`。
- **安全**：全部查询参数化执行；关键字经 `escapeLike` 转义 `%`、`_`、`\`，避免通配符注入；只读接口不改动审计数据。

## 3. 验证结果

- `gofmt`、`go vet ./...`、`go build ./...` 通过；`GOOS=darwin GOARCH=arm64 go build ./cmd/desktop` 交叉编译通过。
- `go test ./...` 全绿，含新增：
  - `internal/platform/audit_test.go`：`TestParseAuditFilter`、`TestAuditWhere`、`TestAuditRowToDTO`、`TestAuditCSV`；
  - `cmd/desktop/audit_view_test.go`：`TestAuditPageView`、`TestAuditPageEmptyView`、`TestAuditDetailText`、`TestAuditOptionLabels`；
  - `cmd/desktop/audit_integration_test.go`：`TestAuditLogAgainstServer`。
- 13 个 `AgainstServer` 契约测试全部 PASS（含新增审计契约测试）。
- `scripts/smoke.sh` exit=0：审计段实测分页列表（total 1642 / pages 329）、动作 + 关键字筛选（136 条）、今日 + 用户筛选（948 条）、`page_size=101` 400、`from>to` 400、facets（49 个动作 / 24 个实体 / 7 个用户）、导出响应头与 UTF-8 BOM、136 行 CSV、worker / employee 403。
- 服务重启后 `/healthz` 正常；快照 `21-audit.png` 渲染正常（无横向截断，操作流水表可见）。

## 4. 说明与边界

- 不新增审计写入点；审计覆盖范围仍由各模块既有的写操作决定。
- 详情列在桌面端压缩为单行摘要（超过 96 字符截断显示 `…`），完整 JSON 以接口与 CSV 导出为准。
- 导出上限 5000 条，超出需用更窄的筛选条件分批导出；列表页保持每页 20 条。
- 目前仅 `boss` 拥有 `audit:view`；如后续需要主管查看，可在权限表中扩展，无需改接口。
