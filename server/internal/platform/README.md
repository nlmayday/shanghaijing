# server/internal/platform

归属：主持人（合同任务）。

时钟、随机源、ID、日志、指标。玩法代码只通过这里取时间和随机数。

| 包 | 内容 |
|---|---|
| `clock` | `Clock` 接口、真实时钟、测试用假时钟；业务日计算（默认 Asia/Shanghai，05:00 切日，时区由调用方传入） |
| `rng` | `RNG_COMBAT`、`RNG_LOOT`、`RNG_GEN` 三条确定性随机流；算法与版本号见导出常量 `Algorithm`、`AlgorithmVersion` |
| `id` | ID 生成接口；时间有序的 64 位实现与测试用确定性序列。节点号 1023（`MigrationNode`）保留给迁移和回填（ISS-407④），运行中的生成器与游戏服 `SHJ_ID_NODE` 用它都启动失败 |
| `log` | 基于 `log/slog` 的结构化日志；请求 ID、角色 ID、配置版本、配置哈希字段；自动脱敏密码、令牌、实名信息 |
| `forbidcheck` | 检查 `rules/`、`world/`、`domain/`、`content/` 下直接调用 `time.Now` 或导入 `math/rand` 的代码，随 `go test ./...` 进 `make check` |
| `importcheck` | 公式库导入方向（P0-S04）：`rules/` 下只导入标准库、`platform`、`rules/` 内的包；`num`、`build`、`contract` 不导入公式包；内容导入方向（P1-S06）：`content/` 只导入标准库、`world/combat/api`、`rules`、`platform` 与 `content` 内的包（测试另可导入 `combattest`），`internal/` 下其余包不导入 `content`；随 `go test ./...` 进 `make check` |

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
