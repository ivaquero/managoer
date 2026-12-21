# 批次 10 · P1 扩展：M9 知识与培训

## 一、目标与结论

按批次 9 报告建议推进 P1 的 M9 知识与培训，建立制度/SOP 库、培训场次、签到与考试三段数据。定位遵循需求文档 §1.5/§2.7：**只做留痕与汇总，不替代现场培训沟通、不自动决定奖惩或清退**。出勤率与成绩通过率由签到记录自动汇总，管理者据此开展线下沟通与决策。

提交与推送：批次 9 代码已于本批次开始前提交并推送，远端 `master` = `b942140`（`feat: add M8 processing stock issue with automatic inventory outbound`）。本批次改动**尚未提交**。

## 二、实现范围

### 2.1 后端

| 项 | 内容 |
|---|---|
| 迁移 | `migrations/0012_training.sql`：`sop_documents`（制度/SOP，含 `doc_version` 与 `draft/published` 状态）、`training_sessions`（场次，`pass_score` 及格分）、`training_attendances`（签到/成绩，`(session_id, user_id)` 唯一）；乐观锁字段统一为 `version` |
| 权限 | 新增 `training:view` / `training:manage`：boss/supervisor 全权限，processor 读写，worker/inspector/warehouse/sales 只读，employee 无（403） |
| Service | `internal/training/training.go`：SOP 新建与发布（重复发布 409）、场次 CRUD（关联 SOP/培训人校验）、签到考试登记（同场次同人重复 409）、统计汇总 |
| 汇总口径 | 场次 `attendees/present/passed/avg_score` 由签到记录聚合；`Stats` 出勤率 = 出席人次 / 总签到人次，通过率 = 成绩达标人次 / 有成绩人次（均分不计入无成绩者） |
| 审计 | SOP 发布、签到登记写 `audit_logs` |

路由：SOP `GET/POST /training/sop`、`POST /training/sop/:id/publish`；场次 `GET/POST /training/sessions`；签到 `GET /training/attendances`、`POST /training/sessions/:id/attendances`；统计 `GET /training/stats`。

### 2.2 桌面端

- 新增 `cmd/desktop/view_training.go`：汇总 KPI（SOP 数/已发布/场次/人次/出勤率/通过率）、新建 SOP 与培训场次表单、SOP 库表（草稿显示发布按钮）、培训场次表（签到/出席/达标/均分）、签到登记表单与记录表。
- 侧栏「P1 扩展」新增「知识与培训」入口；`api.go` 新增 8 个方法；`app.go` 新增 4 个数据信号与 12 个表单信号，reload 按 `training:view` 加载。
- 快照新增 `14-training.png`。

### 2.3 种子与测试

- `seed_training.go`：幂等写入 2 份 SOP（1 已发布）、2 场培训、4 条签到考试；实测出勤率 75%、通过率 66.7%。
- `training_test.go`：守护 SOP/签到状态枚举与场次 DTO 汇总映射。
- `training_integration_test.go`：端到端契约——SOP 建→发布→重复发布 409→场次关联→签到 85 分→重复签到 409→场次汇总（签到 1/出席 1/达标 1/均分 85）→统计非空→processor 可读 / employee 403。
- `smoke.sh` 新增 M9 段：上述同一链路，含双 409、汇总与统计断言。

## 三、验证结果

| 项 | 结果 |
|---|---|
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过；`TestM9TrainingAgainstServer`、`TestSnapshots` 显式复跑通过 |
| `scripts/smoke.sh` | exit=0；M9 段实测 SOP 发布生效日、重复发布 409、签到 85 分、重复签到 409、场次汇总 1/1/1/85、统计出勤 85.7%/通过 83.3%、employee 403 |
| 快照 | 14 张，新增 `14-training.png` |
| 交叉编译 | darwin/arm64 桌面端、linux/amd64 服务端通过 |
| 服务状态 | 重启后 `/healthz` 200，迁移 `0012_training.sql` 已应用，培训种子可读 |

## 四、口径说明与已知限制

1. **通过率口径**：仅统计有成绩记录者，缺考/请假不计入分母；出勤率按签到人次计，未签到者不在分母内（非全员覆盖）。
2. **SOP 版本为登记字段**：`doc_version` 由填写者维护，发布不自动递增版本；编辑正文需新建文档，尚无版本演进与历史留档。
3. **无考试题库**：成绩为手工录入的单一分数，未实现简单考试、试卷与自动判分；需求中的"简单考试"仅落到成绩记录层。
4. **无岗位操作卡独立实体**：操作卡以 SOP 文档（分类字段）表达，未单独建模。
5. **未接 M10**：本批次只建培训数据，岗位职责/A-B 角/交接清单/书面警告/改进期等 M10 内容尚未实现；培训记录可作为后续警告的证据链来源。
6. `docs/` 被仓库既有 `.gitignore` 忽略，本报告与前九份一致，不进入版本库。

## 五、下一步

P1 剩余 **M10 人员与纪律**（岗位职责、A/B 角、交接清单、书面警告、改进期、证据链，只留痕不自动清退）。建议下一批次完成 M10，实现 P1 全模块闭环；随后进入 P2 的 M12 报表驾驶舱（汇总 M1–M11 全量指标）与 M13 餐饮休闲。
