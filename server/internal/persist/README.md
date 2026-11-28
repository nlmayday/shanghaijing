# server/internal/persist

归属：B 线。迁移编号规则和本文件的约定归主持人（P0-S07），只在合同任务里改。

PostgreSQL、Redis、迁移。资产事实以 PostgreSQL 已提交的事务为准，Redis 不保存资产事实（`AGENTS.md`§4）。

## 1. 迁移

- 位置：`server/internal/persist/migrations/`，用 `embed` 嵌进服务端二进制。
- 文件名：`NNNNN_<小写英文与下划线>.sql`，五位编号从 `00001` 开始，连续、不重复，例如 `00001_migration_meta.sql`。编号重复或不连续时检查脚本报错（P0-B16）。
- 只向前：不写回滚迁移。要撤销一张表或一个字段，新写一个迁移。已合入 `main` 的迁移文件不再修改。
- 一个迁移一个事务。迁移执行器用 PostgreSQL 咨询锁保证同一时间只有一个进程在迁移，执行记录写在元数据表 `schema_migrations`（编号、文件名、内容 SHA-256、执行时间）。启动时发现已执行迁移的内容哈希变了，拒绝启动。
- 谁写：迁移文件统一由 B 线编写。A、D 线需要表结构时，在 `docs/tasks/Pn/B.md` 的“他方请求”里登记。
- P0 只允许出现迁移框架自己的元数据表，不建任何业务表。

## 2. 连接与环境变量

连接信息只从环境变量读，代码和仓库里不写主机地址、口令。变量名：

| 变量 | 用途 |
|---|---|
| `SHJ_DATABASE_URL` | 服务进程连接 PostgreSQL，`postgres://` URL |
| `SHJ_REDIS_URL` | 服务进程连接 Redis，`redis://` URL |
| `SHJ_TEST_DATABASE_URL` | 集成测试连接开发机 PostgreSQL |
| `SHJ_TEST_REDIS_URL` | 集成测试连接开发机 Redis，使用 1 号库 |
| `SHJ_TEST_REQUIRE_STORES` | 设为 `1` 时，缺连接信息的集成测试判失败而不是跳过 |

开发机上的口令由 `make deploy` 生成，只保存在开发机和本机不进仓库的文件里（`deploy/.db-password`、`deploy/.redis-password`），`make test` 读这两个文件和 `SHJ_DEV_HOST` 拼出测试 URL，只放进测试进程的环境变量。端口见 `deploy/PORTS.md`。

## 3. 集成测试

- 临时 schema：每个测试一个，名字 `t_<12 位小写十六进制随机串>`。测试连接的 `search_path` 指向它，迁移在其中从头执行到最新。
- Redis 键前缀：每个测试一个，`t:<同一随机串>:`。代码里所有 Redis 键都经过前缀函数拼接，不直接写键名。
- 清理责任：夹具建 schema 和前缀时就用 `t.Cleanup` 登记删除（`DROP SCHEMA … CASCADE`；按前缀 `SCAN` 后删除，不用 `KEYS`），测试中途失败也执行。`make test` 结束后再扫一遍开发机，`t_` 开头且超过 1 小时的 schema 和 `t:` 前缀键视为残留，报告并删除。
- 并行：每个测试各用各的 schema 和前缀，可以 `t.Parallel()`。
- 超时：单个集成测试的数据库操作默认 30 秒上限。

## 4. 离线测试

- `make test-offline` 不设置 `SHJ_TEST_DATABASE_URL`、`SHJ_TEST_REDIS_URL`，所有需要这两者的测试调用 `t.Skip` 并打印跳过原因（缺哪个变量）。
- 只有 `persist` 夹具能判断“连不上”。其他包的集成测试通过夹具取连接，不自己读环境变量。
- 纯函数包（`rules/**`、`platform/**`）和不依赖数据库的测试在离线时照常运行。
- 持续集成（amd64）跑 `make test-offline`；连开发机的 `make test` 在本机跑，阶段门禁时必须全绿。
