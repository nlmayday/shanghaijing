# server/cmd

归属：D。

可执行程序：游戏服、仿真与校验工具（`shj-sim`、`shj-cfg`）、地图烘焙（`shj-mapbake`，`make maps`）、资产对账（`shj-reconcile`，`make reconcile`，P2-D12：只读事务核对实例位置、钱包总账、生成根事件、堆叠账本与到期清理，有差异退出码 3）、机器人（`shj-bot`：`run` 跑 N 个机器人，`provision` 按注册限流补账号池，`report` 出负载报告；`make bot`、`make bot-provision`）。`internal/worldload` 是游戏服与机器人共用的配置加载与进程内地图烘焙。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
