# deploy

归属：D。

容器与部署脚本。端口分配见 `PORTS.md`。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 部署参数

`deploy.conf`（进 git）放部署脚本的参数，同名环境变量优先。现有：

- `SHJ_MIGRATE_WAIT_S`：迁移容器的等待上限（秒），超过即按迁移失败处理、不切换版本。
- `SHJ_RECONCILE_INTERVAL_S`、`SHJ_RECONCILE_WINDOW`、`SHJ_RECONCILE_KEEP_DAYS`：资产对账定时任务（P2-D12）的运行间隔（秒）、
  每次汇总的流水窗口、报告保留天数，经 deploy.sh 写进开发机 `.env`。

## 资产对账定时任务（P2-D12）

compose 的 `reconcile` 服务（`reconcile.Dockerfile`、`reconcile-loop.sh`）在部署切换版本后起来先跑一次
`shj-reconcile`，之后每日一次。工具只开只读事务，不改数据。报告在 `reconcile` 卷的
`reconcile-<UTC 时间>.md`，`latest.md` 指向最新一份；有差异或没跑成时往同卷的 `alerts.log` 追加一行 JSON
告警（`asset.reconcile.discrepancy`、`asset.reconcile.failed`），同时打到 `docker compose logs reconcile`。
本机手动对账用 `make reconcile`。

## 已知问题：colima 下 compose run 的附着流可能卡住

开发机的 Docker 跑在 colima 虚拟机里。2026-12-15 一次部署中，`docker compose run --rm gameserver migrate`
的迁移已经完成并打出结果、容器里也没有进程了，客户端却一直挂在附着流上不返回，部署卡了二十多分钟，
只能手动删容器。因此迁移改由 `migrate_wait.sh` 执行：容器后台运行（`compose run -d`），按容器状态轮询
等它退出，取退出码、打出日志、删掉容器；超时、退出码非 0、取不到退出码都按失败处理，旧版本照常运行。
其他需要等容器结束的步骤也不要依赖附着流。行为测试：`migrate_wait_test.sh`（由 `deploy_test.sh` 调用）。
