# 批次 11 · M10 人员与纪律（P1，只留痕不自动清退）实施报告

## 1. 范围与边界

按 `managoer.md` 需求与 `design.md` 约束，M10 覆盖：**岗位职责、A/B 角、交接清单、书面警告、改进期、证据链**。
模块定位为「留痕与汇总」：所有动作只写记录与审计日志，**不会自动作出停岗、扣罚或清退决定**；清退须由管理者按线下合法程序办理。

## 2. 数据模型（`migrations/0013_people.sql`）

| 表 | 关键字段 | 状态机 / 约束 |
|---|---|---|
| `staff_duties` | `user_id`（A 角）、`backup_user_id`（B 角）、`post`、`duty`、`effective_on`、`note` | 同一人同岗位重复登记返回 409；A/B 角不可同人 |
| `staff_handovers` | `title`、`from_user_id`、`to_user_id`、`handover_on`、`items`、`confirmed_at` | `pending → confirmed`；重复确认 409；双方须为不同启用用户 |
| `discipline_warnings` | `warning_no`、`user_id`、`level`（`verbal`/`written`）、`reason`、`occurred_on`、`evidence` JSONB、`acknowledged_at`、`issued_by` | `issued → acknowledged`；警告编号部分唯一索引，重复 409 |
| `improvement_plans` | `warning_id`、`user_id`、`goal`、`start_on`、`end_on`、`result`（`ongoing/passed/failed`）、`reviewed_at`、`review_note`、`evidence` JSONB | 同一警告同时仅允许一个 `ongoing` 改进期（重复 409）；仅 `ongoing` 可复查 |

全部表沿用项目约定：`version` 乐观锁、`created_at/updated_at/deleted_at`、`created_by`。

**证据链**：`discipline_warnings.evidence` 与 `improvement_plans.evidence` 均为 JSONB 字符串数组，条目可为现场文字说明或已上传照片地址；写入时去空去重、单条 ≤200 字、最多 9 条，读取时解码为 `[]string`；空值显式 `CAST(? AS jsonb)`，规避空串写 JSONB 的 `22P02`。

## 3. 后端

- **新增包** `internal/people/people.go`（Service + 路由 + 证据编解码/校验 + 汇总）。
- **DTO**：`StaffDutyDTO/CreateStaffDutyRequest`、`StaffHandoverDTO/CreateStaffHandoverRequest`、`DisciplineWarningDTO/CreateDisciplineWarningRequest`、`ImprovementPlanDTO/StartImprovementRequest/ReviewImprovementRequest`、`PeopleStats`。
- **权限点**：新增 `people:view` / `people:manage`。仅 `boss`（全权限）与 `supervisor` 可见可管；`worker` / `inspector` / `warehouse` / `processor` / `sales` / `employee` 均无访问权（403），避免纪律留痕数据外泄。
- **路由**（挂在 `/api/v1`，写操作带审计日志并参与幂等键）：
  - `GET/POST /people/duties`
  - `GET/POST /people/handovers`、`POST /people/handovers/:id/confirm`
  - `GET/POST /people/warnings`、`POST /people/warnings/:id/acknowledge`
  - `GET /people/improvements`、`POST /people/warnings/:id/improvements`、`POST /people/improvements/:id/review`
  - `GET /people/stats`
- **汇总口径** `Stats()`：岗位总数 / 已指定 B 角数、交接总数 / 待确认数、警告总数 / 已知悉数、改进期进行中 / 已结 / 通过数，全部为纯计数，不含自动处置判断。
- **种子** `seed_people.go`（幂等，以 `staff_duties` 是否存在判断）：3 条岗位职责与 A/B 角、2 条交接（1 待确认 1 已确认）、2 条警告（1 书面已知悉、1 口头刚出具）、2 个改进期（1 已验证通过、1 进行中）。

## 4. 桌面端

- 新增 `cmd/desktop/view_people.go` 与侧栏「P1 扩展 → 人员与纪律」入口：
  - 汇总 KPI（岗位含 B 角、交接待确认/总数、警告含已知悉、改进期进行中/已结、改进期通过）
  - 管理面板（仅 `people:manage`）：新建岗位职责（A 角/B 角/岗位/职责）、新建交接清单、记录警告（编号/当事人/级别/事由/证据链，`；` 分隔多条）、启动改进期
  - 记录表：岗位职责与 A/B 角、交接清单（待确认可点「确认交接」）、警告留痕与证据链（`issued` 可点「确认知悉」）、改进期（`ongoing` 可点「通过 / 未通过」）
- `api.go` 新增 12 个客户端方法；`app.go` 增加 5 个数据信号、16 个表单信号、初始化/注销重置与按 `people:view` 权限加载；修复命名冲突（复用 `trainingUserIDs`，新增 `backupUserIDs`）。
- 快照新增 `15-people.png`（共 15 张），展示 KPI、三块新建面板与岗位职责表。

## 5. 测试与验证

| 项 | 结果 |
|---|---|
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过（新增 `internal/people/people_test.go` 证据链校验与编解码单测） |
| 契约测试 `TestM10PeopleDisciplineAgainstServer` | 通过：岗位 A/B 角回填与重复 409、交接确认与重复 409、警告编号唯一/证据 2 条/知悉与重复 409、改进期重复启动 409、复查通过并留痕、重复复查 409、汇总计数、boss/supervisor 可读、worker/employee 403 |
| `scripts/smoke.sh` | exit=0；M10 段实测岗位 A=阿明 B=小周、交接确认、9 处 409 断言、证据链长度与 stats 计数、employee/worker 403 |
| 种子实测 | `/people/stats`：`duty_count=4, backup_covered=4, handover_total=3, handover_pending=1, warning_count=3, warning_acknowledged=2, improvement_ongoing=1, improvement_closed=2, improvement_passed=2` |
| 快照 | 15 张，新增 `15-people.png` |
| 交叉编译 | darwin/arm64 桌面端、linux/amd64 服务端通过 |
| 服务 | 重启后 `/healthz` 200，迁移 `0013` 与种子生效 |

### 过程中修复的问题

1. **种子占位符错位**：`staff_handovers` 第二条插入把 `created_by` 写成 `?` 并传入时间值，PostgreSQL 报 `bigint` 输入语法无效（`22P02`，服务启动失败）。改为子查询取 `boss` 用户 ID 后通过。
2. **汇总计数丢失**：`Stats()` 用同一目标结构体连续四次 `Scan`，GORM 每次扫描都会重置结构体，导致仅最后一段（改进期）计数保留。改为四段独立临时结构体再合并赋值后，实测计数恢复正常。

## 6. 口径与已知限制

- 警告级别区分口头（`verbal`）与书面（`written`），但仅作留痕分类，**不自动关联绩效扣分、停岗或清退**。
- 改进期复查结论只写记录与审计，不触发人事动作；改进期与警告一一关联但可多次启动（须前一个已复查）。
- 证据链条目仅做长度/数量规整，不强制为已上传图片；照片类证据由业务方粘贴已上传 URL。
- 交接清单 `items` 为自由文本，无逐项勾选结构；暂无记录删除/作废接口（与检查整改早期批次一致，后续按需补 PATCH/DELETE）。
- 数据权限收紧为仅 `boss`/`supervisor`，不同于培训模块对多个岗位开放只读。

## 7. 下一步

P1 扩展（M6 库存、M7 销售、M8 加工、M9 培训、M10 人员纪律、M11 试种）已全部落地，M5 三个 P1 指标已于批次 7 接入真实聚合。
剩余为 P2：**M12 报表驾驶舱**（周报、月报、导出、管理驾驶舱，基于 M5 与业务数据）与 **M13 餐饮休闲**（菜单、成本、卫生、采购、预订）。
