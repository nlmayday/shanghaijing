# e2e

归属：C。

浏览器端到端测试（Playwright，用本机已装的 Chrome）。

- `make e2e`：目标地址读环境变量 `SHJ_WORKBENCH_URL`（工作台网页地址），没设时用 `SHJ_DEV_HOST` 加 ops-web 端口（`deploy/PORTS.md`）。
- `tests/workbench.spec.ts`：数值工作台走查（试玩清单 20 步，未实现或与清单不一致的步骤标 `test.fixme`，原因见 `docs/tasks/P0/C.md` C12 进度）；期望数字只在 `expected/workbench.json`。
- `tests/client.spec.ts`：客户端冒烟（样张页、世界原型页）；地址读 `SHJ_WEB_URL`，没设时用 `SHJ_DEV_HOST` 加 player-web 端口。
- `p1/`：P1 试玩清单第 1–16 步（P1-C14），`make e2e` 与 `tests/` 一起跑（`playwright.config.ts` 的 `testMatch`）。文件按序号先后执行：`1-account`（第 1、3、4、5、2 步，每次运行只注册 1 个一次性账号，第 2 步把它锁掉）、`2-solo`（甲：第 6、7、9–12、15、14 步）、`3-duo`（甲乙两个浏览器上下文：第 8、13、16 步）、`4-hud-occlusion`（模拟世界页量 HUD 遮挡）。
  - 甲、乙是固定账号（`accounts.ts` 的 `p1-jia`、`p1-yi`）；每个浏览器上下文是一台设备（设备 ID 写进 localStorage 的 `shj.device_id`）。
  - 限流：不加任何绕过开关；`p1/auth-budget.ts` 在发起登录、注册、顶号确认前等到“最近一分钟”留有余量（设备 8 次、IP 25 次），计数记在账号文件旁的 `auth-log.json`。
  - 断线（第 15 步）：Chromium 的离线开关不影响已建立的 WebSocket，`p1/players.ts` 经 `routeWebSocket` 转发游戏连接，断网时同时打开离线开关并掐断连接。
  - 实体、死亡 tick 读开发与 devhost 构建里的 `window.__shjDebug`；坐标读调试面板。第 14 步等高伤害训练怪（后端排队中），在 `2-solo.spec.ts` 填好 `KILLER` 前标 fixme。
- 失败时在 `test-results/` 留截图与跟踪文件（不进 git）。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
