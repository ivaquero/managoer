[Español](README.md) · **简体中文**

# mancha · 萨尔瓦多农场管理平台

mancha 是面向在萨（萨尔瓦多）中国人的农场生产与经营管理平台，把「需求 → 计划 → 任务 → 检查 → 绩效 → 复盘」的管理闭环搬到线上，让管理动作有数据、有留痕、可复盘。

**Go 全栈**：MyGo 原生桌面 UI（无 WebView）· Gin 后端 · PostgreSQL · SSE 实时预警。

## 解决什么问题

| 问题 | 表现 |
| --- | --- |
| 生产无序 | 安排随意，产品断档、供应不足 |
| 缺目标责任 | 员工各行其是，绩效不达标 |
| 执行疏失 | 推诿拖延，屡错良机 |
| 观念纪律落差 | 员工努力但效率低、不服管 |

核心痛点是「计划—责任—执行—检查—激励—改进」的管理闭环缺位。软件承担事务性、数据性、追踪性工作；责任落实、现场农艺判断、培训沟通与清退决策仍由管理者完成。

```mermaid
flowchart LR
  A["需求输入<br/>销售 / 加工 / 餐饮"] --> B["周滚动计划<br/>安全库存 / 断档预警"]
  B --> C["责任到人<br/>任务单 / A-B 角"]
  C --> D["执行记录<br/>育苗→采收 / 拍照"]
  D --> E["检查整改<br/>日周检查 / 复查销项"]
  E --> F["绩效看板<br/>保供率 / 逾期 / 损耗"]
  F --> G["周复盘<br/>异常整改 / 试种评估"]
  G --> B
```

业务覆盖三大板块：种养殖（叶菜第一、二梯队，茄果、瓜果、根茎、香辛、大田与养殖）、加工（面点、卤制品等半成品）、餐饮休闲（菜单、成本、卫生检查、采购、预订）。

**边界**：不做微服务 / K8s / 消息队列，不做完整 ERP，当前不做移动端；软件只做留痕、汇总、预警，不自动决定清退或奖惩。

## 建设目标与验收指标

- 叶菜周保供可追踪、断档风险提前预警；每品种「育苗→收获」全流程电子化。
- 任务到人、期限到日、检查有记录、逾期有升级；绩效由业务数据自动汇总，不手工填数。
- 周复盘按时完成，异常整改与试种评估可追踪；为库存、销售、加工、培训扩展预留统一数据基础。
- 验收指标：叶菜周供应达成率、断档次数；任务按时完成率、逾期率；执行记录完成率、整改按期销项率；损耗率、质量合格率、试种成功率；一线单次填报 ≤ 3 分钟；周复盘按时完成率。

## 功能模块

| 模块 | 内容 | 状态 |
| --- | --- | --- |
| M0 平台基础 | 用户 / 角色 / 权限、地块、品种、附件、审计、配置、SSE | 已完成 |
| M1 需求与汇总 | 销售 / 加工 / 餐饮 / 其他需求简表，周需求汇总 | 已完成 |
| M2 生产计划 | 周滚动种植计划、需求引用与漂移、安全库存、断档预警、发布快照、周复盘回写 | 已完成 |
| M3 农事执行 | 任务单、育苗→采收执行记录、批次码、拍照上传、逾期提醒 | 已完成 |
| M4 检查与整改 | 检查单、问题照片、整改期限、复查销项、异常升级 | 已完成 |
| M5 绩效与看板 | 供应达成率、断档次数、按时完成率、损耗率、质量合格率、试种成功率及按人/地块/品种明细 | 已完成 |
| M6 库存与采购 | 农资 / 农产品批次、出入库流水、结存与损耗 | 已完成 |
| M7 销售与配送 | 客户、订单、配送；订单确认回写需求，配送自动出库 | 已完成 |
| M8 加工管理 | 加工批次、领用自动出库、质检、产出率与成本 | 已完成 |
| M9 知识与培训 | SOP 文档与发布、培训场次、签到与简单考试、汇总统计 | 已完成 |
| M10 人员与纪律 | 岗位职责与 A/B 角、交接、书面警告与证据链、改进期（只留痕） | 已完成 |
| M11 试种评估 | 试验批次、产量 / 成本 / 病虫害 / 市场接受度 / 复种价值与结论 | 已完成 |
| M12 报表驾驶舱 | 周报、月报、CSV 导出、管理驾驶舱（只读业务数据实时聚合） | 已完成 |
| M13 餐饮休闲 | 菜品与成本、每日菜单、卫生检查与整改、餐饮采购、预订 | 已完成 |
| 运营增强 · 审计日志 | 审计留痕查询：按操作人 / 动作 / 实体 / 起止日期 / 关键词筛选、分页、筛选项聚合与 CSV 导出 | 已完成 |
| 运营增强 · 账号管理 | 账号新建、角色调整与启停用即时生效、管理员重置密码、所有角色自助改密 | 已完成 |
| 桌面端打包与验收 | `mygo.json` + `go tool mygo build`：Windows 安装程序、macOS 应用包、Linux deb/rpm/install.sh；真实窗口 16 页验收 | 已完成 |

## 快速开始

前置：Go 1.27+、PostgreSQL（默认连接 127.0.0.1:5432，用户 `postgres`，trust 认证）。

```bash
# 1) 启动 PostgreSQL；仓库自带本地开发集群，数据目录 .dev/pgdata
pg_ctl -D .dev/pgdata -l .dev/pg.log start

# 2) 启动后端（默认 :8080；自动创建 mancha 库、执行迁移并写入种子）
go run ./cmd/server

# 3) 另开终端启动桌面端（MyGo 原生 UI）
go run ./cmd/desktop
```

> 本地开发提示：PostgreSQL 19 在 Windows 下偶发 autovacuum worker 崩溃（退出码 5），可在 `.dev/pgdata/postgresql.conf` 追加 `autovacuum = off`。

演示账号（种子自动写入，初始密码 `mancha123`）：

| 用户名 | 姓名 | 角色 | 权限要点 |
| --- | --- | --- | --- |
| boss | 陈场长 | 场长 / 老板 | 全部权限 |
| supervisor | 林主管 | 生产主管 | 需求、计划、任务、执行、检查整改、P1 各模块管理与看板 |
| worker | 阿明 | 分区责任人 | 查看需求 / 计划 / 任务 / 看板；执行本人任务并填报记录、上传照片；查看培训 |
| inspector | 小周 | 检查员 | 查看计划 / 任务 / 执行；检查单与整改登记、复查销项；查看培训 |
| processor | 何师傅 | 加工 / 餐饮 | 需求管理、加工批次与领用、质检、培训管理 |
| sales | 苏小莉 | 销售 | 需求管理、客户 / 订单 / 配送、库存与培训只读 |
| employee | 小李 | 普通员工 | 仅查看本人任务与执行记录，可填报本人执行记录 |
| warehouse（角色） | — | 仓管 | 库存查看与出入库管理、销售只读、培训只读（暂无演示账号） |

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `MANCHA_ADDR` | `:8080` | 后端监听地址 |
| `MANCHA_DATABASE_URL` | `postgres://postgres@127.0.0.1:5432/mancha?sslmode=disable` | PostgreSQL DSN；库不存在时自动创建（开发便利） |
| `MANCHA_JWT_SECRET` | `mancha-dev-secret-change-me` | JWT 签名密钥，**生产必须修改** |
| `MANCHA_TOKEN_TTL_HOURS` | `12` | 令牌有效期（小时） |
| `MANCHA_UPLOAD_DIR` | `./uploads` | 图片本地存储目录（`GET /uploads/...` 静态访问） |
| `MANCHA_API` | `http://127.0.0.1:8080` | 桌面端访问的后端地址 |

## 目录结构

```text
mancha/
├─ cmd/
│  ├─ server/          # Gin 后端（模块化单体）
│  └─ desktop/         # MyGo 原生桌面端（登录 + 业务页面 + REST/SSE 客户端）
├─ internal/
│  ├─ platform/        # M0：配置、迁移、用户/JWT/RBAC、幂等、审计、种子、SSE
│  ├─ demand/          # M1 需求与周汇总
│  ├─ plan/            # M2 周滚动计划、发布快照、周复盘
│  ├─ task/            # M3 任务与执行记录
│  ├─ upload/          # M3 图片上传
│  ├─ inspection/      # M4 检查与整改
│  ├─ performance/     # M5 绩效看板与明细
│  ├─ inventory/       # M6 库存与采购
│  ├─ sales/           # M7 销售与配送
│  ├─ processing/      # M8 加工管理
│  ├─ training/        # M9 知识与培训
│  ├─ people/          # M10 人员与纪律
│  ├─ trial/           # M11 试种评估
│  ├─ report/          # M12 报表驾驶舱
│  └─ dining/          # M13 餐饮休闲（菜品成本、菜单、卫生、采购、预订）
│     （platform/audit.go：审计日志查询、筛选 / 聚合项 / CSV 导出）
│     （platform/users.go：账号新建 / 停用、角色调整与密码维护）
├─ pkg/                # dto / errs / validate / sse
├─ migrations/         # PostgreSQL 迁移（embed，按文件名顺序执行）
├─ scripts/smoke.sh    # 端到端冒烟脚本
├─ deploy/             # 环境变量样例、备份脚本
├─ docs/               # 软件设计文档 design.md；批次验收报告与界面快照（本地产物，未入库）
├─ README.md           # 主文档（西班牙语）
├─ README.zh-CN.md     # 中文文档（本文件）
└─ .dev/pgdata         # 本地开发用 PostgreSQL 数据目录（未入库）
```

## 测试与验证

```bash
go vet ./...
go test ./...                                           # 单测 + 视图测试 + 无窗口快照
MANCHA_PASS=mancha123 bash scripts/smoke.sh            # 端到端冒烟（需先启动后端）
go test ./cmd/desktop -run AgainstServer -v -count=1    # 桌面端 ↔ 真实后端契约测试
go test ./cmd/desktop -run TestSnapshots                # 重新生成 docs/snapshots/*.png
GOOS=darwin GOARCH=arm64 go build -o /tmp/mancha-desktop ./cmd/desktop   # 交叉编译验证
```

## 文档

- 软件设计（架构、技术选型、数据模型、接口、权限、部署与里程碑）：`docs/design.md`
- 各批次实现报告与桌面端快照：`docs/`（本地产物，未纳入版本库）
- 路线图：M0–M13 规划模块、审计日志查询、账号管理与桌面端打包已完成；后续（移动端、签名与自动更新、运营增强）待定

## 桌面端打包与验收

打包由根目录 `mygo.json` 驱动（`main: ./cmd/desktop`、`out: build`、图标 `resources/icon.png`），MyGo CLI 已作为 Go 工具固定在 `go.mod`：

```sh
go tool mygo doctor                                  # 检查 Go / NSIS / signtool 等构建环境
go tool mygo vet                                     # Go vet + 原生 UI 模型检查
go tool mygo build -platform windows/amd64           # Mancha.exe + mancha-setup-0.1.0-amd64.exe
go tool mygo build -platform darwin/universal,linux/amd64
```

- Windows：安装程序默认安装到 `%LOCALAPPDATA%\Programs\Mancha`，无需管理员权限，`/S` 为静默安装；卸载通过「设置 > 应用」或安装目录下 `Uninstall.exe`。
- macOS：在 Windows/Linux 上只生成未签名的 `build/darwin-universal/Mancha.app`；`.dmg`、Developer ID 签名与公证需在 macOS 上执行。
- Linux：`build/linux-amd64/` 生成可执行文件、`.deb`、`.rpm`、`PKGBUILD`、`install.sh` 与 tar 归档。
- 产物未配置代码签名证书：Windows 会触发 SmartScreen 提示，正式分发前在 `mygo.json` 配置 `windows.certificate` 或 `signCommand`（macOS 对应 `macos.signingIdentity` 与 `macos.notarize`）。
- 真实窗口验收：启动 PostgreSQL 与后端后运行 `Mancha.exe`，用演示账号登录，逐页核对「管理闭环 / P1 扩展 / P2 决策支持 / 运营增强」共 16 页、SSE 连接状态与表单提交；本机实拍截图见 `docs/snapshots/real-*.png`。
