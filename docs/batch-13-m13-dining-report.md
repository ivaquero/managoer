# 批次 13 · M13 餐饮休闲（P2）验收报告

**范围**：菜品与成本、每日菜单、卫生检查与整改、餐饮采购、预订与状态流转、汇总指标。
**定位**：餐饮休闲的留痕与汇总；软件不自动结算、不自动处罚。
**结论**：已完成，全部测试与冒烟通过。

## 1. 交付内容

| 层 | 内容 |
| --- | --- |
| 迁移 | `migrations/0015_dining.sql`：`dining_dishes`、`dining_menu_plans`、`dining_hygiene_checks`、`dining_purchases`、`dining_reservations` 五张表及索引 |
| 权限 | `dining:view` / `dining:manage`：`boss`、`supervisor`、`processor`（加工/餐饮）拥有；其余角色无权限 |
| 服务 | `internal/dining`：菜品（毛利/成本率）、每日菜单（引用菜品或自定义菜名）、卫生检查（不合格必填问题说明，整改销项）、餐饮采购（金额 = 数量 × 单价，两位小数）、预订（booked → confirmed → served / cancelled）、汇总 `Stats`；全部写操作落审计 |
| DTO | `pkg/dto/dto.go` M13 段：菜品、菜单项、卫生检查、采购、预订、汇总及请求结构 |
| 路由 | `GET/POST /dining/dishes`、`GET/POST /dining/menu`、`DELETE /dining/menu/:id`、`GET/POST /dining/hygiene`、`POST /dining/hygiene/:id/rectify`、`GET/POST /dining/purchases`、`GET/POST /dining/reservations`、`POST /dining/reservations/:id/status`、`GET /dining/stats` |
| 桌面端 | `view_dining.go` 与侧栏「P2 决策支持 → 餐饮休闲」：KPI（菜品数、平均成本率、卫生合格率、本月采购金额、待履约预订）、菜品与成本、每日菜单、卫生检查、餐饮采购、预订六块；`api.go` 新增 14 个客户端方法，`app.go` 新增 6 个列表/汇总信号与 26 个表单信号，按 `dining:view` 加载 |
| 快照 | 新增 `docs/snapshots/19-dining.png`、`20-dining-detail.png`（共 20 张） |

## 2. 关键口径

- **菜品成本率** = 成本 / 售价（售价 ≤ 0 返回空）；毛利 = 售价 − 成本。
- **平均成本率** = 全部菜品成本合计 / 售价合计（仅售价 > 0 的菜品参与）；售价合计为 0 时为空。
- **菜单**：按日期（默认今天）+ 餐次（早/午/晚）排入；引用菜品时默认沿用名称、售价与成本，`price>0` 可覆盖售价；自定义菜名成本记 0；软删除移除。
- **卫生检查**：`result` 仅 `pass/fail`；`fail` 必须填写 `issue`；仅不合格且未整改可登记整改（重复整改 409，合格单整改 400）；合格率 = 合格数 / 检查总数。
- **采购**：数量 > 0、单价 ≥ 0；`amount = round2(qty × unit_price)`；本月金额按 `purchased_on >= date_trunc('month', CURRENT_DATE)` 统计。
- **预订**：初始 `booked`；允许 `booked → confirmed/served/cancelled`、`confirmed → served/cancelled`；终态（`served`/`cancelled`）与同状态重复变更返回 409/400；`res_time` 可空，非空需 `HH:MM`；待履约 = `booked + confirmed`，今日及以后另行统计单数与人数。

## 3. 验证结果

- `gofmt`、`go vet ./...`、`go build ./...` 通过；`GOOS=darwin GOARCH=arm64 go build ./cmd/desktop` 交叉编译通过。
- `go test ./...` 全绿，含新增 `internal/dining/dining_test.go`（采购金额、成本率、日期规范化、预订状态机）、`cmd/desktop/dining_view_test.go`（页面渲染与只读显隐）、`cmd/desktop/dining_integration_test.go`（`TestM13DiningAgainstServer`）。
- 12 个 `AgainstServer` 契约测试全部 PASS（含 M13）。
- `scripts/smoke.sh` exit=0：新增 M13 段实测菜品创建（margin=12、cost_rate=0.4）、非法售价 400、菜单引用与移除、非法日期 400、不合格缺说明 400、整改成功与重复整改 409、采购金额 30.83、预订 `booked→confirmed→served` 与终态取消 409、非法时间 400、汇总断言、processor 200、worker/employee 403。
- 服务重启加载 `0015_dining.sql`，`/healthz` 返回 `ok`。

## 4. 说明与边界

- 餐饮采购独立留痕，不自动写入 M6 库存流水；如需联动库存可后续迭代。
- 预订不自动占用桌位或判定冲突，仅登记与状态追踪。
- 菜品暂不支持编辑/删除，菜单项支持移除；如需菜品下架可后续扩展软删除。
- `README.md`（西班牙语）与 `README.zh-CN.md` 已更新 M13 状态与目录树。
