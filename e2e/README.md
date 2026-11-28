# e2e

归属：C。

浏览器端到端测试（Playwright，用本机已装的 Chrome）。

- `make e2e`：目标地址读环境变量 `SHJ_WORKBENCH_URL`（工作台网页地址），没设时用 `SHJ_DEV_HOST` 加 ops-web 端口（`deploy/PORTS.md`）。
- `tests/workbench.spec.ts`：数值工作台走查（试玩清单第 1、2、3、5、6 步）；期望数字只在 `expected/workbench.json`。
- 失败时在 `test-results/` 留截图与跟踪文件（不进 git）。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
