# AGENTS.md

所有在本仓库工作的 AI agent（Claude、Codex 及其他）都按本文件做事。人也一样。

《山海玄劫》是一款原创的 2D 刷怪打宝 MMORPG：修仙题材，自由 PK，自由交易，兽魂构筑，宗门争夺灵脉。服务端 Go，客户端 TypeScript + React + PixiJS，协议 WebSocket + Protobuf，存储 PostgreSQL + Redis。

## 1. 开工前先读

1. [docs/tasks/README.md](docs/tasks/README.md)：阶段、四条线、任务写法、完成标准。
2. 你所在阶段的 `docs/tasks/Pn/README.md` 和你那条线的文件。
3. 任务“依据”里列的设计文档章节。读原文，不凭印象。
4. 做战斗、装备、兽魂、技能相关的任务（A、B、F 线）前，读 [docs/architecture/combat-and-items.md](docs/architecture/combat-and-items.md)。它规定属性怎样重算、装备怎样穿戴、伤害走哪条管线、效果能用哪三种方式影响结算。与它冲突的实现不能合入。
5. 做试验场相关的任务前，读 [docs/architecture/test-range.md](docs/architecture/test-range.md)。
6. 做世界渲染、地图工具、地图与地标美术前，读 [docs/architecture/world-projection.md](docs/architecture/world-projection.md)。

设计文档都在 `design/` 目录下（`design/00_governance` 至 `design/08_operations`），入口是 `design/README.md`。任务、代码注释和提交说明里写的 `02_requirements/05`§4 这类出处，都是相对 `design/` 的路径。`design/` 只在开发机上，不进 git。在 git worktree 里工作时它不存在，执行 `make design-link` 建立指向主检出目录的链接。

设计文档之间冲突时的裁决顺序：决策台账（`00_governance/03`）> 主数值表（`02_requirements/00`）> 各系统专项（`02_requirements/04`–`25`）> 技术、数据、测试、界面文档 > 内容文档。

## 2. 目录与归属

```text
proto/shj/v1/        协议定义，Go 与 TypeScript 代码由它生成
server/              Go 服务端
  cmd/               可执行程序：gameserver、仿真与校验工具、机器人
  internal/
    platform/        时钟、随机源、ID、日志、指标（共享，合同任务才改）
    rules/           纯公式库：无 IO、无全局状态、确定性
    gamedata/        配置加载、Schema 与跨表校验、热更新
    world/           世界运行时：zone、移动、可见范围、战斗、AI、刷新
    content/         技能、装备效果、兽魂神通的行为模块（F 线），只通过内容接口接入
    asset/           资产内核：物品实例、钱包、账本、幂等、事务
    domain/          各业务域：背包、装备生产、兽魂、任务、市场、宗门等
    persist/         PostgreSQL、Redis、迁移
    account/ gateway/ api/   账号、WebSocket 接入、HTTP 接口
    gmapi/           GM 与运营接口
    telemetry/       埋点事件
web/                 玩家客户端（React 界面 + PixiJS 世界）
ops/                 GM 试验场、数值工作台、运营后台（不打进玩家包）
data/config/         配置表（YAML），按配置域分目录
data/schema/         配置 Schema
data/maps/           地图数据
tools/               素材转换、占位图生成等工具
art/                 生成的美术原图（只在开发机上，不进 git）
deploy/              容器与部署脚本
e2e/                 浏览器端到端测试
docs/tasks/          任务清单
docs/architecture/   代码架构设计（战斗与物品内核、试验场等）
design/              设计文档库（只在开发机上，不进 git）
```

四条代码线、一条内容线和一条美术线各有自己的目录，见 `docs/tasks/README.md` 第 2 节。**只改自己线的目录。** 需要别的线配合，在对方线文件的“他方请求”里登记。共享文件只在合同任务里改。

## 3. 做一条任务的步骤

1. 在自己线的文件里按顺序取第一条依赖已满足的任务。
2. 读“依据”里的设计章节。
3. 先写“测试先行”里的测试，运行，确认它们失败。
4. 写实现，让测试通过。
5. 检查（DEC-2026-134）：开发中随时跑 `make check-quick`（只查相对 `origin/main` 的改动范围，秒级到分钟级）；**推送前跑一次完整 `make check`**（含 data-check；`check-quick` 在 `data/` 有改动时也跑它）。变基到最新 `main` 之后**只跑** `make check-quick SINCE=<变基前的 origin/main 提交>`（范围＝自己的改动＋新进来的改动）；仅当新进来的提交动了 `proto/`、`server/internal/platform/`、`server/internal/rules/`、`server/go.mod`、`Makefile`、`web/budget.config.json` 时才重跑完整 `make check`（`check-quick` 发现这种情况会自动改跑完整检查）。`make check`、`check-quick`、`check-main` 开头会自动检测生成代码与依赖是否过期（proto 与 buf 配置、`pnpm-lock.yaml` 的哈希与戳文件比），过期就自动重新生成或 `pnpm install --frozen-lockfile`，不用手动先跑 `make gen`。判断检查成败看 make 自身的退出码；不要把 `make check` 接管道后判断，确需截尾时用 `set -o pipefail` 或检查 `${PIPESTATUS[0]}`。完整 `make check`（含经由它的 `make check-main`、`make ci`）在本机加锁，同一时间只跑一套，后来的会打印“等待另一套检查”并排队，不要重复启动也不要手动删锁；锁在 `${TMPDIR:-/tmp}/shj-check.lock`，持有者进程不存在时自动清理，`check-quick` 不加锁。
6. 提交并合入 `main`，勾掉任务。
7. 发现设计文档有矛盾或缺口：不改设计文档，不自己发明规则，在 `docs/tasks/ISSUES.md` 登记，先做不受影响的部分。

不做任务清单以外的功能。觉得缺任务，在阶段 `README.md` 的“合同变更”里提出。

## 4. 游戏系统硬规则

这些规则来自设计文档的红线和架构原则，任何任务都不能破坏。违反任何一条的代码不能合入。

**权威与确定性**

- 服务端权威。客户端只提交意图（往哪走、对谁放什么技能、买哪件东西），不提交结果。伤害、掉落、货币、资产都由服务端计算。
- 一张地图的世界状态只由一个顺序执行的循环修改（地图单写者）。别的 goroutine 通过投递命令与它交互，不直接读写它的内存。
- 时间和随机数只通过 `platform` 的接口取。禁止在玩法代码里直接调用 `time.Now()` 和 `math/rand`。随机源按用途分流（`02_requirements/05`§3.3），同一输入同一种子必须得到同一结果。
- 到期类计时保存绝对到期时间戳，不保存剩余秒数。业务日在 05:00 切换。

**数值与公式**

- 数值只来自 `data/config`。代码里不写死任何玩法数值（伤害系数、概率、价格、上限、时长）。
- 属性永远整体重算，不对属性做加减；全游戏只有一条伤害管线，每次结算留下逐步明细；装备和兽魂实例只存生成的输入，不存算好的属性（详见 `docs/architecture/combat-and-items.md`）。
- 公式只写在 `server/internal/rules`。世界运行时和业务域调用它，不另写一份。客户端需要预览数值时向服务端取，不在 TypeScript 里重写公式。
- 主数值表（`02_requirements/00`）是唯一数值口径。改任何常驻产出、消耗或战斗数值，都要重跑 P0 的回归和仿真。
- 取整方式按设计文档逐处写明的 `floor`、`ceil` 或四舍五入，不能凭习惯。金额和概率不用浮点累加，用整数或定点数。

**资产**

- 资产事实以 PostgreSQL 已提交的事务为准。一个资产命令一个数据库事务，提交成功才是事实。禁止先改内存再“稍后补写数据库”。Redis 和客户端缓存不保存资产事实。
- 一个物品实例只在一个位置，只有一个所有者。钱包余额和材料数量不为负。
- 每个资产命令带 `request_id`，重复提交返回原结果。
- 每一笔货币和物品的产生与消失都写账本，带来源或去向分类。
- 多实例加锁按 ID 排序，避免死锁。
- 状态机和事务合同以 `05_technology/02` 为准，状态名、迁移和失败处理照它实现。

**产品红线**

- 仙品、神品兽魂只来自野外真实掉落。合成、商店、活动、付费、GM 测试资产都不能产出或洗成它们。
- 永久装备死亡不掉落。死亡损失只按 `02_requirements/12` 的规则结算。
- 重型神通必须有前摇和可见预警，可以被打断或躲开。
- 灵粹绑定，不能通过挂机、付费、交易获得。
- 绑定材料参与生产后，产物绑定。绑定状态和税权状态不能通过重铸、拆分、转移重置。
- 正式团战（灵脉战、约战、赛事）死亡不掉魂。
- 占领灵脉不给封图权：非占领者照常进入、打怪、拿掉落。
- 付费只给月契修行加成、便利和外观（DEC-2026-016）。付费不给灵石、材料、装备、兽魂，不改掉率、战斗属性、风险结算和 PVP 规则，不卖免死亡损失。
- PC 与手机的玩法规则一致（伤害、目标资格、结算相同）。视野是唯一放宽项：用户 2026-12-01 决定 PC 优先，PC 的取景可以比手机看得更远，PVP 公平性的处理方式登记在决策台账与 `04_ux/01`（见对应 DEC）。手机适配与手机取景在 P9 定。
- GM 和测试产生的资产带测试标记，不能进市场、不能与正式资产交易或合成。

## 5. 服务端代码规范

- Go 标准风格，`gofmt`、`go vet`、`staticcheck` 无告警。
- 包按业务域划分，不按技术类型（不要 `utils`、`models`、`helpers` 这类大杂烩包）。
- 技能、装备效果、兽魂神通的独有机制写成 `content/` 下的行为模块，通过注册表接入；引擎代码不按技能或物品编号写分支。`content` 只导入 `world/combat/api`、`rules`、`platform`，只通过战斗上下文操作世界。
- 依赖方向：`rules` 不依赖任何业务包；`world`、`domain` 依赖 `rules`、`asset`、`gamedata`；谁也不依赖 `gateway`、`api`、`gmapi`。跨域调用走接口，接口定义在使用方。
- 错误必须处理并带上下文返回，不吞错。面向玩家的错误用错误码，文案在客户端。
- 世界循环的热路径不做数据库访问，不阻塞，尽量不分配内存。带基准测试。
- 日志用结构化日志，带角色 ID、请求 ID、配置版本。不记录密码、令牌和实名信息。
- 第三方依赖保持精简：WebSocket、PostgreSQL 驱动、迁移、Redis、Protobuf、YAML。新增依赖要在提交说明里写理由。
- 文件不超过 800 行，函数不超过 50 行，嵌套不超过 4 层。

## 6. 客户端代码规范

- TypeScript 严格模式，不用 `any`。
- 世界画面用 PixiJS，界面（HUD、面板、弹窗）用 React + HTML/CSS。界面尽量用 CSS 画，只在做不到时用图片。
- 状态层只保存服务端下发的权威快照和明确标注的本地预测。不在客户端计算伤害、掉落和价格。
- **包体积要小，加载要快。** 预算（gzip 后）：登录与选角首屏脚本不超过 120 KB，不含 PixiJS；世界模块（含 PixiJS）懒加载，不超过 350 KB；每个系统面板单独分包，不超过 40 KB。`make check` 会检查，超了不能合入。
- 不引入 UI 组件库、状态管理框架和工具大全类依赖。新增依赖要在提交说明里写体积和理由。
- 资源只通过资源清单按 ID 加载，不写死路径。
- 文案全部走文案表，不在组件里写死中文。

## 7. 界面与风格统一

- 颜色、字号、间距、圆角、阴影、动效时长全部用 `web/src/styles/tokens.css` 里的变量（依据 `04_ux/01`）。组件里不写裸色值和裸像素值。
- 通用控件（按钮、面板、物品格、提示、确认框、标签页、进度条）只用 `web/src/ui/` 里的那一套，不各写各的。新控件先加到样张页。
- 品质色、风险等级色、伤害类型色全游戏一致，取自 tokens。
- **PC 优先**（2026-12-01 用户决定）：以 PC 1920×1080 为基准设计、1280×720 为最小支持尺寸，键盘鼠标操作（快捷键技能栏、鼠标点选与点地、可拖动的窗口式面板）。参考 2.5D 刷怪 MMO 的通行操作习惯，但界面、美术和名称全部原创。手机适配（触控、摇杆、844×390）放到 P9，届时另做手机布局，不把 PC 界面硬缩小。
- 每个界面按 `04_ux/02` 的 Screen ID 实现，五种状态（加载、空、正常、错误、禁用）都要有。
- `ops/` 里的 GM 页面用同一套 tokens，但不必做手机适配。

## 8. 美术资源

- 外部素材只用许可明确的，并登记在 `ASSET_LICENSES.csv`。不使用任何商业游戏的图片、音效、数据和名称。
- 前期占位用 Flare 的开源素材（CC-BY-SA 3.0）和工具生成的占位图。占位规则见 `docs/tasks/README.md` 第 8 节。
- 生成的图片放 `art/`，按资源 ID 命名，同类别用同一份风格前缀提示词。`art/` 暂不公开，不进 git；在 git worktree 里同样用 `make design-link` 链到主检出目录。许可登记 `ASSET_LICENSES.csv` 照常进 git。
- 从上游转换出来的素材包不进 git，由 `make assets` 生成。

## 9. 这是公开仓库

- 设计文档目录 `design/` 和美术原图目录 `art/` 不进 git。不要把它们 `git add -f` 进来，也不要把设计文档成段抄进代码注释、任务文件或提交说明。引用时写文档名和节号。
- 不提交密钥、口令、令牌、内网地址和个人信息。连接信息走环境变量，示例写在 `.env.example`。
- 不提交生成物（`dist/`、`node_modules/`、覆盖率报告、素材包、数据库备份）。

## 10. Git

- 主干开发。每条任务在短分支上做，分支名 `<线>/<任务编号>`，例如 `a/P1-A04`。并行工作时每个 agent 用自己的 git worktree。
- 合入前变基到最新 `main`，按 §3 第 5 步检查（完整 `make check` 在推送前跑一次；变基后只跑 `make check-quick SINCE=<变基前的 origin/main 提交>`，新进来的提交动了共享代码时才重跑完整检查），再快进合入并推送。
- 兜底：主持人约每合入 5 个提交在 `main` 上跑一次 `make check-main`（全量检查）。失败就停止合入，先修。
- 提交信息格式 `<type>(<范围>): <任务编号> <说明>`，type 用 `feat`、`fix`、`refactor`、`docs`、`test`、`chore`、`perf`、`ci`。例如 `feat(world): P1-A04 位移预算桶与路径校验`。
- 不改写已推送的历史，不强推 `main`。

## 11. 开发环境

- 代码在本机写。PostgreSQL、Redis 和游戏服务跑在内网开发机的 Docker 上，本机不跑容器。开发机地址放在环境变量 `SHJ_DEV_HOST`。
- 常用命令（P0 提供）：`make check`、`make test`、`make gen`、`make data-check`、`make assets`、`make deploy`、`make e2e`。
- 集成测试连开发机上的真实数据库，每次用临时 schema，跑完删除。没有网络时用 `make test-offline`。
