# 批次 16 · 桌面端打包与验收 报告

**范围**：MyGo 打包配置与图标资源、Windows 安装程序、macOS `.app` 与 Linux 分发产物交叉构建、`mygo vet` 原生 UI 静态检查清零、真实窗口逐页验收。
**结论**：已完成。Windows 产物可直接安装/卸载并打开真实窗口，登录后 16 个页面全部可用；全部单测与 `mygo vet` 通过。

## 1. 交付内容

| 层 | 内容 |
| --- | --- |
| 打包配置 | 根目录新增 `mygo.json`：`name/slug: Mancha/mancha`、`identifier: com.mancha.desktop`、`version: 0.1.0`、`main: ./cmd/desktop`、`out: build`；`linux.webview=false`、`linux.command=mancha`、`linux.categories=[Office]` |
| 图标资源 | 新增 `resources/icon.png`（1024×1024 PNG，深绿渐变底 + 白色幼苗 + 金色太阳 + 田垄弧线），构建时自动生成 `.icns` / Windows 图标 / Linux 桌面图标 |
| 工具链 | `go.mod` 增加 `tool github.com/egoist/mygo/cmd/mygo`（v1.0.0-beta.14），统一用 `go tool mygo` 调用；`go.sum` 随之补齐工具依赖 |
| 忽略规则 | `.gitignore` 增加 `/build/`、`/.mygo/`、`mygo_windows_*.syso` |
| 原生 UI 修复 | 修复 `mygo vet` 报告的 5 处「视图体内读取信号」：照片缩略图列表改用 `ui.Dynamic`（`view_execution.go`、`view_inspection.go` 两处），整改单可编辑判定上移到 `Dynamic` 体（`view_execution.go`），周复盘采收确认列表改用嵌套 `ui.Dynamic`（`view_plans.go`） |
| 文档 | 双语 README 增补状态行、目录说明、路线图与「桌面端打包与验收」章节；`docs/design.md` 第 10 节补充打包约束与产物说明 |

## 2. 构建产物（`go tool mygo build`）

| 平台 | 产物 | 说明 |
| --- | --- | --- |
| windows/amd64 | `build/windows-amd64/Mancha.exe`（32.4 MB）、`mancha-setup-0.1.0-amd64.exe`（7.0 MB） | 自动下载 NSIS 3.13；EXE 嵌入图标与版本信息（ProductName/CompanyName `Mancha`、Version `0.1.0`、Copyright `© 2026 Mancha`） |
| darwin/universal | `build/darwin-universal/Mancha.app`（61.8 MB） | arm64+amd64 通用二进制，`Info.plist` 含 `CFBundleIdentifier=com.mancha.desktop`、`CFBundleShortVersionString=0.1.0`、`AppIcon.icns`；Windows 上跳过 `.dmg` 制作（需 macOS） |
| linux/amd64 | `mancha`（31.2 MB）、`mancha_0.1.0_amd64.deb`、`mancha-0.1.0-1.x86_64.rpm`、`mancha-0.1.0-linux-amd64.tar.gz`、`PKGBUILD`、`install.sh`、desktop 条目与 256/512 图标 | 原生 UI 不依赖 WebKitGTK |

`go tool mygo doctor`：go ✓、signtool ✓、gh ✓、cargo ✓；makensis 在首次构建时自动下载；bun/zig 为可选缺失；android 无 SDK（不涉及）。

## 3. 验收结果

### 3.1 静态检查与测试

- `gofmt -l` 无输出；`go vet ./...` 通过；`go tool mygo vet` 0 问题（此前 5 处）。
- `go test ./...` 全绿（`cmd/desktop` 含视图/快照/契约测试 5.19s，其余包通过）。
- `go mod tidy` 后构建与测试仍通过。

### 3.2 Windows 安装 / 卸载

- 静默安装（`/S`）退出码 0，落盘 `%LOCALAPPDATA%\Programs\Mancha\`：`Mancha.exe`、`Uninstall.exe`、`icon.png`、`.mygo-files`，并创建开始菜单快捷方式 `Mancha.lnk`。
- 从安装目录启动 `Mancha.exe`：窗口标题「萨尔瓦多农场管理平台」，进程存活（约 85 MB 工作集）。
- 静默卸载退出码 0，安装目录与开始菜单快捷方式均已移除。
- 产物未配置证书：`Get-AuthenticodeSignature` 为 `NotSigned`，正式分发前需配置 `windows.certificate` 或 `signCommand`。

### 3.3 真实窗口逐页验收

环境：本机交互桌面会话（1920×1080），PostgreSQL + `mancha-server.exe` 已启动，`/healthz` 返回 `ok`。

1. 启动 `Mancha.exe`，登录页渲染正常（用户名/密码输入框、演示账号提示、后端地址 `http://127.0.0.1:8080`）。
2. 实际键入 `boss` 凭据并点击登录：进入「需求与汇总」，顶部显示「实时预警已连接」「场长（场长/老板）」，业务周 `2026-W52`，需求明细 38 条。
3. 依次点击侧栏 16 个页面，全部切换正确且数据渲染完整：

| # | 页面 | 截图 | 关键内容 |
| --- | --- | --- | --- |
| 1 | 需求与汇总 | `real-03-demands.png` | 汇总 1160.0 kg / 38 条；录入表单与删除操作可见 |
| 2 | 地块与品种 | `real-04-plots.png` | 地块与品种列表 |
| 3 | 周滚动计划 | `real-05-plans.png` | 周计划行、供需状态与发布入口 |
| 4 | 任务与执行 | `real-06-tasks.png` | 68 项任务、执行记录填报表单 |
| 5 | 检查整改 | `real-07-inspect.png` | 检查单、整改单与复查列表 |
| 6 | 绩效看板 | `real-08-dashboard.png` | 指标卡（供应达成率 50%、断档 2、按时完成 93%、逾期 2 等）与按责任人/地块明细 |
| 7 | 库存与采购 | `real-09-inventory.png` | 库存与采购流水 |
| 8 | 销售与配送 | `real-10-sales.png` | 订单与配送 |
| 9 | 加工管理 | `real-11-processing.png` | 加工批次与领用 |
| 10 | 知识与培训 | `real-12-training.png` | SOP 版本、培训场次与签到 |
| 11 | 人员与纪律 | `real-13-people.png` | 岗位职责、交接、警告与改进计划 |
| 12 | 试种评估 | `real-14-trial.png` | 试种批次与评估 |
| 13 | 报表驾驶舱 | `real-15-report.png` | 周报/月报汇总与快照 |
| 14 | 餐饮休闲 | `real-16-dining.png` | 菜品成本、每日菜单、卫生与预订 KPI |
| 15 | 账号管理 | `real-17-users.png` | 账号列表、新建/重置密码/启停用 |
| 16 | 审计日志 | `real-18-audit.png` | 筛选栏、分页与操作流水 |

登录页与输入态另存 `real-01-login.png`、`real-02-login-filled.png`，均位于 `docs/snapshots/`（本地产物，未入库）。

## 4. 说明与边界

- **签名**：Windows 未签名会触发 SmartScreen；macOS `.app` 在非 macOS 上仅有链接器 ad-hoc 签名，无法制作 `.dmg` 与公证；正式发布需在对应平台配置签名身份或 CI。
- **Linux 包**：本次仅验证打包产物生成与归档内容，未在 Linux 实机做安装与运行测试。
- **安装路径**：通过 Git Bash 调 `cmd` 传 `/D=` 时落在默认目录，因此以默认路径完成验收；安装器支持交互选择目录。
- **自动化程度**：真实窗口验收采用桌面截屏 + 模拟键鼠，逐页截图留档；`mygo vet` 已可纳入 CI 作为静态门禁。
