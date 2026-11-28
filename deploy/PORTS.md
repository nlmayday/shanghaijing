# 开发机端口分配

开发机地址放在环境变量 `SHJ_DEV_HOST`，不写进仓库。本项目只用 18000–18999 段（参考项目 mir3 占用 17xxx、15432、16379）。新增服务在这里登记再用。

| 端口 | 服务 | 起用阶段 |
|---:|---|---|
| 18000 | 数值工作台计算接口（HTTP + JSON，`gmapi`）<!-- workbench-api --> | P0 |
| 18010 | 数值工作台与 GM 页面（`ops/`）<!-- ops-web --> | P0 |
| 18020 | 玩家网页与客户端样张页（`web/`）<!-- player-web --> | P0 |
| 18030 | 游戏服 WebSocket（`gateway`） | P1 |
| 18040 | GM 与运营接口（`gmapi`） | P1 |
| 18432 | PostgreSQL<!-- postgres --> | P0 |
| 18379 | Redis<!-- redis --> | P0 |

`<!-- 键 -->` 是 `deploy/deploy.sh` 里的服务键；`deploy/deploy_test.sh` 用它核对 `deploy.sh --dry-run` 打印的端口与本表一致。新增服务时两边一起改。

18100–18999 留给并行的试玩栈（每套栈整体偏移 100，例如第二套用 18100–18199；`SHJ_STACK=1` 部署第二套）。
