# 批次 12 · M12 报表驾驶舱（P2）实施报告

## 1. 范围与边界

按需求与 `design.md` 约束，M12 覆盖：**周报、月报、CSV 导出、管理驾驶舱**。
模块定位为「只读聚合与留痕」：全部指标由业务表实时聚合，不手工填数；快照只保存已生成的报告内容（不替代业务数据），报表不自动作出处置决定。

## 2. 数据模型（`migrations/0014_report.sql`）

| 表 | 关键字段 | 约束 |
|---|---|---|
| `report_snapshots` | `kind`（`weekly`/`monthly`）、`period`（`YYYY-Www` / `YYYY-MM`）、`title`、`payload` JSONB（完整 `ReportDTO`）、`generated_by`、`generated_at`、`version` | `uq_report_snapshots_kind_period` 唯一索引：同一周期重复生成执行 `UPDATE ... version + 1`；`idx_report_snapshots_generated_at` 支持倒序列表 |

## 3. 后端

- **新增包** `internal/report/report.go`：`resolvePeriod` 解析 ISO 周（`platform.WeekRange`）与自然月；月报覆盖周取「周一落入该月」的 ISO 周（跨月残周归下月，避免重复统计）。
- **聚合口径**：
  - 叶菜供应达成率 / 断档：按报表覆盖各周复用 M2 `Weekly` 供需结果，口径与 M5 一致（仅第一梯队且有需求品种计入分母，`demand_kg > 0`）；
  - 任务 / 整改：按 `due_date` 落在期间统计，逾期与按时判定与 M5 看板一致（`completed_at::date <= due_date`、`reviewed_at::date <= due_date`）；
  - 需求 / 计划、执行 / 检查、库存流水、销售 / 配送、加工、培训出勤、警告 / 改进期、试种：按业务日期落在期间汇总；
  - 损耗率、质量合格率、试种成功率：沿用 M6/M8/M11 累计口径（P1 指标未按周切片），报表标注为「累计」。
- **自动要点**：`buildNotes` 依据结果生成正向要点（高达成率、按时率高、销售/培训/试种成果）与风险提示（断档、逾期任务/整改、损耗超 5%、合格率低于 80%、库存损耗、警告留痕），只提示不决策。
- **管理驾驶舱** `Cockpit(week)`：所选周 KPI + 以该周为终点的近 6 周趋势（供应达成率、断档、任务按时率、逾期任务、整改按期率、损耗率、销售金额）+ 本期业务量 + 风险提示 + 快照总数。
- **快照** `GenerateSnapshot(kind, period, actor)`：按 `kind+period` 插入或刷新并递增 `version`，写审计 `report.snapshot.generate`。
- **导出** `Export(kind, period)`：三列 CSV（`模块,指标,数值`），UTF-8 BOM，含报表信息、绩效指标、业务数据、风险提示、报告要点、生成时间。
- **权限**：新增 `report:view` / `report:manage`，仅 `boss`（全权限）与 `supervisor` 拥有；`worker` / `inspector` / `warehouse` / `processor` / `sales` / `employee` 均 403。
- **路由**：`GET /reports/cockpit`、`GET /reports/weekly`、`GET /reports/monthly`、`GET /reports/snapshots`、`POST /reports/snapshots`（幂等中间件生效）、`GET /reports/export`（`Content-Disposition` + `text/csv; charset=utf-8`）。
- **种子** `internal/report/seed.go`：快照表为空时生成当前周报与当前月报快照，已有快照则跳过、不覆盖用户版本。

## 4. 桌面端

- 新增 `cmd/desktop/view_report.go` 与侧栏「P2 决策支持 → 报表驾驶舱」入口：
  - 驾驶舱 KPI 卡片（叶菜供应达成率、任务按时完成率、整改按期销项率、期间销售金额）
  - 近 6 周趋势表
  - 本期业务量列表 + 风险提示
  - 周报区：周输入（`YYYY-Www`）、查询、生成快照（仅 `report:manage`）、导出 CSV（保存至工作目录 `exports/`）、正文（KPI 行 + 业务量 + 报告要点 + 风险提示）
  - 月报区：月份输入（`YYYY-MM`）、查询、生成快照、导出 CSV、正文
  - 报表快照表（类型、周期、标题、版本、生成人、生成时间，含最近导出路径提示）
- `api.go` 新增 6 个客户端方法（`ReportCockpit`、`ReportWeekly`、`ReportMonthly`、`ReportSnapshots`、`GenerateReportSnapshot`、`ReportExport`，导出为原始 CSV 下载）；`app.go` 新增 8 个信号（含 `reportWeek`、`reportMonth`、`reportExportPath`）、初始化、注销重置与按 `report:view` 在 `reloadAsync` 中加载。
- 快照新增 `16-report.png`、`17-report-detail.png`、`18-report-snapshots.png`（共 18 张），展示驾驶舱 KPI、趋势、业务量、周报/月报正文与快照列表。

## 5. 测试与验证

| 项 | 结果 |
|---|---|
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过（新增 `internal/report/report_test.go`：期间解析/默认值/非法输入、CSV 导出（BOM、比率、空分母）、要点生成） |
| 契约测试 `TestM12ReportCockpitAgainstServer` | 通过：驾驶舱 6 周趋势、周报/月报周期与区间、非法周/月报错、快照版本递增（`prev+1`）、幂等重放同版本、主管刷新、快照列表命中、CSV 文件名/BOM/关键行、worker 全部 403 |
| `scripts/smoke.sh` | exit=0；M12 段实测 cockpit `trend=6 metrics=22 risks=3`、周报/月报、`weekly=2026-W52`、非法周 400、快照 `v12→v12(重放)→v13`、导出行与 BOM、worker/employee 403 |
| 视图测试 | `TestReportPageView` / `TestReportPageViewReadOnly` 通过（只读用户不渲染生成快照按钮） |
| 快照 | 18 张（新增 16/17/18） |
| 交叉编译 | darwin/arm64 桌面端通过 |
| 服务 | 重启后 `/healthz` 200，迁移 `0014` 与报表种子生效 |

### 过程中修复的问题

1. **趋势点重复赋值**：`trendPoint` 中 `LossRate` 赋值写了两遍，清理为单次赋值。
2. **驾驶舱缺少销售金额字段**：桌面端卡片需要期间销售金额，`ReportCockpit` 增加 `sales_amount` 并由 `rep.SalesAmount` 填充。
3. **报表页卡片纵向拉伸**：滚动页中 `card(s.Grow(1))` 作为 Column 子项抢占剩余高度，改为不生长并按内容定高；趋势表高度调至 6 行完整显示。
4. **默认密码不一致（重命名批次遗留）**：`README.md` 仍写旧值，统一为代码/测试/冒烟一致的 `DefaultPassword`（`mancha123`），并同步开发库已有演示账号哈希；登录页占位文案同步修正。
5. **本地 PostgreSQL 进程随命令退出**：Windows 下 `pg_ctl start` 子进程在工具调用结束后被回收，改为后台任务直接运行 `postgres.exe -D .dev/pgdata`，服务与数据库稳定存活。

## 6. 口径与已知限制

- 损耗率、质量合格率、试种成功率为全局累计口径，未按周切片；报表标注「累计」，避免误读为期间值。
- 月报覆盖周按周一归属月份，跨月残周归入下月月报，可能与自然日直觉不同。
- 快照内容为生成时刻的聚合结果，不随业务数据自动更新，需重新生成（版本递增）获取最新内容。
- 报表导出在桌面端固定保存至当前工作目录 `exports/`，未接系统文件保存对话框。
- 报表不提供按人/地块/品种下钻（见 M5 绩效明细），不做趋势预测与同比分析。

## 7. 下一步

P0 与 P1 全部模块及 M12 报表驾驶舱已落地；剩余 P2 **M13 餐饮休闲**（菜单、成本、卫生检查、采购、预订）。
