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
- 连接数：开发机 PostgreSQL 的 `max_connections` 很小，而 `go test ./...` 每个包一个进程、包内并行测试同时跑。夹具只开一个连接池（上限 4，`application_name` 为 schema 名，建删 schema 也用它），并且测试持有夹具期间要占本机的一个测试槽（共 8 个，临时目录 `shj-persisttest-slots/` 下的文件锁，本机所有测试进程和 worktree 共用；同一测试开多个夹具共用一个槽；进程崩溃时锁自动释放）。槽满时排队，最多等 5 分钟，超时判失败并写明原因。测试自己另开连接池时上限同样不超过 4。`make test-persist` 只跑本目录全部子包。
- 超时：单个集成测试的数据库操作默认 30 秒上限。

## 4. 离线测试

- `make test-offline` 不设置 `SHJ_TEST_DATABASE_URL`、`SHJ_TEST_REDIS_URL`，所有需要这两者的测试调用 `t.Skip` 并打印跳过原因（缺哪个变量）。
- 只有 `persist` 夹具能判断“连不上”。其他包的集成测试通过夹具取连接，不自己读环境变量。
- 纯函数包（`rules/**`、`platform/**`）和不依赖数据库的测试在离线时照常运行。
- 持续集成（amd64）跑 `make test-offline`；连开发机的 `make test` 在本机跑，阶段门禁时必须全绿。

## 5. P1 表结构草案（P1-S03）

主持人合同草案，B 线据此写迁移（P1-B01、P1-B04、P1-B05、P1-B09）。依据：`02_requirements/15`§2.1、§3.1、§3.3、§4、§15；`05_technology/02`§1.1；`08_operations/03`§5.1（实名状态码）；DEC-2026-106⑤。ISS-138、ISS-139 已由 DEC-2026-108 裁决，结论已并入下文，出入清单见文末 §7。

### 5.1 通用约定

- 迁移编号（接 `00001`）：`00002_accounts.sql`、`00003_account_credentials.sql`、`00004_characters.sql`、`00005_character_names.sql`、`00006_character_world_state.sql`，一表一个迁移，按外键依赖排序。B 线要合并或拆分时先在 `docs/tasks/P1/README.md` 合同变更表登记。
- ID：`bigint`，由 `platform/id` 在应用侧生成（正整数，`CHECK (… > 0)`），表上不设序列或默认值。
- 时间：审计时间（`created_at` 等）与到期时间都用 `timestamptz`，取值由应用从 `platform/clock` 传入，不写 `DEFAULT now()`，以便假时钟测试。到期类一律存**绝对到期时间戳**，不存剩余秒数（`AGENTS.md`§4；`05_technology/02`§1.1“进度与规则态”一行）。
- 状态列：`text` 加 `CHECK (col IN (…))`，取大写机器码。实名状态码取自 `08_operations/03`§5.1；其余状态码按 `15`§2.1、§3.3 的中文状态名定码；`05_technology/02` 没有账号与角色状态机，DEC-2026-108① 确认沿用（见 §7）。新增状态值写新迁移改 `CHECK`。
- 配置引用列（门派、地图）存配置行 `id` 的 `text`，不建外键，由应用按已加载的配置版本校验。
- 玩法数值（角色槽上限、回收期天数、名称保留天数等）不写进 `CHECK`，从配置读；表上只约束非负、非空这类结构性条件。
- 外键默认 `ON DELETE RESTRICT`：账号和角色永不物理删除，删除和注销只改状态（`15`§3.3“历史、处罚和高价值资产审计使用ID保留”）。

### 5.2 `accounts`（00002）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `account_id` | `bigint PRIMARY KEY` | 稳定内部账号 ID（15§2.1） |
| `auth_state` | `text NOT NULL DEFAULT 'UNAUTHENTICATED'`，`CHECK IN ('UNAUTHENTICATED','AUTHENTICATING','AUTHENTICATED')` | 认证状态：未认证、认证中、已认证（DEC-2026-108① 确认）。P1 用户名密码注册成功即写 `AUTHENTICATED` |
| `realname_state` | `text NOT NULL DEFAULT 'UNVERIFIED'`，`CHECK IN ('UNVERIFIED','VERIFYING','ADULT','MINOR','VERIFY_FAILED','REVIEW_REQUIRED')` | 实名/年龄状态，码取 08_operations/03§5.1。**默认未验证**；P1 实名直通不改写此列（DEC-2026-106⑤） |
| `age_band` | `text NULL`，P1 加 `CHECK (age_band IS NULL)` | 年龄段。P1 只允许 `NULL`（=未知，不按成年处理）；取值与未成年保护并入 P8 合规（DEC-2026-108②，ISS-141，同属 ISS-035、ISS-050 的 P8 范围），值域定了再写迁移放开 |
| `realname_rule_version` | `text NULL` | 实名规则版本（15§15），P8 写 |
| `status` | `text NOT NULL DEFAULT 'NORMAL'`，`CHECK IN ('NORMAL','RESTRICTED','FROZEN','BANNED')` | 认证与业务状态：正常、临时限制、冻结、封禁。**不表达删除**：注销冷静期与已注销只看 `deletion_state`（DEC-2026-108③）。`RESTRICTED` 为 15§2.1 的“临时限制”，DEC 列的“正常、冻结、封禁”之外保留，见 §7 |
| `restriction_scope` | `text[] NOT NULL DEFAULT '{}'` | 受限功能列表（15§2.1、§15）；P1 不写 |
| `restriction_expire_at` | `timestamptz NULL` | 限制到期绝对时间（15§15 `restriction_expire`）；P1 不写 |
| `session_version` | `bigint NOT NULL DEFAULT 0`，`CHECK (session_version >= 0)` | 会话版本。吊销、顶号、退出时 `+1`；Redis 里的值只是缓存（P1-B04） |
| `deletion_state` | `text NOT NULL DEFAULT 'NONE'`，`CHECK IN ('NONE','PENDING','DELETED')` | 删除状态，**唯一**表达删除的列：`NONE` 未申请，`PENDING` 注销冷静期，`DELETED` 已注销（DEC-2026-108③）。冻结期间申请注销时 `status` 保持 `FROZEN`；P1 不写 |
| `deletion_expire_at` | `timestamptz NULL` | 注销冷静期结束的绝对时间（15§2.3 的 30 日从配置读）；P1 不写 |
| `created_at` / `updated_at` | `timestamptz NOT NULL` | |

- 索引：主键即可，登录按凭据查（5.3）。
- 登录判定：`status` 与 `deletion_state` **两者都查**，`status = 'NORMAL'`（或按受限范围放行的 `RESTRICTED`）且 `deletion_state = 'NONE'` 才放行；`PENDING` 的登录语义（取消注销入口）由 P8 注销任务定，P1 不写该值。
- 15§15 的 `auth_methods` 由 `account_credentials` 表达；`minor_playtime_ref`、`minor_spend_ref` 与 15§2.1 冻结所带的“到期时间、永久标记、安全原因”在实名防沉迷（P8）与处罚系统落地时由新迁移加，P1 不建（DEC-2026-108④）。
- 谁写：`account`（注册建行；会话版本 `+1`）。谁读：`account`（登录、业务状态判定）、`api`（选角时的实名与业务状态门槛）。

### 5.3 `account_credentials`（00003）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `credential_id` | `bigint PRIMARY KEY` | |
| `account_id` | `bigint NOT NULL REFERENCES accounts` | 一个账号可有多种认证方式（15§2.1“可更换的认证方式”） |
| `method` | `text NOT NULL`，`CHECK IN ('PASSWORD')` | 认证方式。P1 只有用户名密码；渠道、邮箱、手机号以后由新迁移加值 |
| `identifier` | `text NOT NULL` | 归一化后的登录标识（P1 为账号名，归一化规则由 P1-B02 按其依据实现） |
| `secret_hash` | `text NULL`，`CHECK (method <> 'PASSWORD' OR secret_hash IS NOT NULL)` | Argon2id PHC 串（含参数与盐，P1-B02）。不存明文，不进日志 |
| `created_at` / `updated_at` | `timestamptz NOT NULL` | |
| `revoked_at` | `timestamptz NULL` | 解绑时间；非空即不能用于登录 |

- 约束与索引：`UNIQUE (method, identifier)`（并发注册同名只有一个成功，P1-B02）；`INDEX (account_id)`。
- 解绑后的标识能否被别人重新注册，设计没说，P1 按 `UNIQUE` 不复用。
- 谁写：`account`（注册、改密）。谁读：`account`（登录）。

### 5.4 `characters`（00004）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `character_id` | `bigint PRIMARY KEY` | 稳定角色 ID（`stable_character_id`，05_technology/02§1.1 锁序表），与显示名分离（15§3.1） |
| `account_id` | `bigint NOT NULL REFERENCES accounts` | |
| `slot` | `smallint NOT NULL`，`CHECK (slot >= 0)` | 角色槽序号。上限（默认 4、最大 8，15§3.1）从配置读，由应用校验 |
| `class_id` | `text NOT NULL` | 门派，配置 `class/classes` 的 `id`（`qmj`、`zyw`、`bcd`、`wly`） |
| `display_name` | `text NOT NULL` | 当前显示名（原样，未归一化）；唯一性由 `character_names` 保证 |
| `appearance` | `jsonb NOT NULL` | 外观：体型/性别表现、基础脸型、发型、肤色（15§3.1），键名与取值由 P1-B05 按配置定；只存，不参与任何战斗计算 |
| `lifecycle` | `text NOT NULL DEFAULT 'ACTIVE'`，`CHECK IN ('ACTIVE','PENDING_DELETE','PURGED')` | 生命周期：正常、回收期（删除后 7 日内可恢复）、永久删除（15§3.3；DEC-2026-108① 确认沿用）。P1 只写 `ACTIVE` |
| `delete_requested_at` | `timestamptz NULL` | 发起删除时间（“30 日内最多 3 次”统计用）；P1 不写 |
| `purge_at` | `timestamptz NULL`，`CHECK (lifecycle <> 'PENDING_DELETE' OR purge_at IS NOT NULL)` | 回收期结束的绝对时间；P1 不写 |
| `create_request_id` | `text NOT NULL` | 建角请求的 `request_id`（公共信封）；同一请求重复提交返回首次结果（P1-B05） |
| `last_login_at` | `timestamptz NULL` | 最近一次进入世界（选角卡“最近登录”，15§3.2） |
| `created_at` / `updated_at` | `timestamptz NOT NULL` | |

- 约束与索引：`UNIQUE (account_id, create_request_id)`；部分唯一索引 `UNIQUE (account_id, slot) WHERE lifecycle = 'ACTIVE'`（回收期角色保留原槽号以便恢复，但不占槽，15§3.3“没有空槽时先释放一个槽位”）；`INDEX (account_id)`。
- 选角卡要的“境界节点、红名状态”不在本表：境界与红名属进度与规则态，P1 没有表（DEC-2026-108：角色卡显示配置初始阶段，ISS-139①）；“最后所在地图”读 `character_world_state`。
- 谁写：建角事务（与 `character_names` 同一事务，P1-B05）；进入世界编排写 `last_login_at`。谁读：角色列表与选择（P1-B06）、进入世界编排（P1-B09）。

### 5.5 `character_names`（00005）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `name_norm` | `text PRIMARY KEY` | 归一化名称（Unicode 归一化、相似混淆折叠后的键，规则由 P1-B05 实现）。主键即“服务器唯一”（15§3.1）；首发单服，不带服务器列（DEC-2026-106⑥） |
| `character_id` | `bigint NOT NULL REFERENCES characters` | 占用或保留该名的角色 |
| `display_name` | `text NOT NULL` | 占名时的原样名称 |
| `held_since` | `timestamptz NOT NULL` | 开始占用时间 |
| `release_at` | `timestamptz NULL` | 保留到期的绝对时间。`NULL` = 当前在用；永久删除后置为删除时间加保留期（15§3.3 的 30 日从配置读），到期后由清理任务删行。P1 不写 |

- 索引：`INDEX (character_id)`。一个角色同时只有一行 `release_at IS NULL`（应用保证；玩家改名在以后阶段，届时旧名行写 `release_at`）。GM 测试角色改名（`RenameTestCharacters`，总指挥 2026-12-08 裁决）例外：只改测试账号的角色，旧名行直接删除、立即释放，曾用名记在逐个改名的 `ops.action.executed` 审计里。
- 曾用名审计（15§3.4“审计保留全部曾用名”、15§15 `name_history`）不靠本表，本表行在保留期满后会删除；改名功能落地时另建历史表（DEC-2026-108，ISS-139②）。
- 建角事务：先插 `characters` 再插本表；本表主键冲突即“名称已被占用”，整个事务回滚（P1-B01 并发测试、P1-B05）。
- 谁写：建角事务。谁读：名称校验（唯一性查询）。

### 5.6 `character_world_state`（00006）

世界态快照（05_technology/02§1.1“世界态”一行）：在线时权威在 zone 内存，本表是最近一次快照，崩溃时允许回退到它。

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `character_id` | `bigint PRIMARY KEY REFERENCES characters` | |
| `map_id` | `text NOT NULL` | 所在地图，配置 `maps` 的 `id` |
| `pos_x_mm` / `pos_y_mm` | `integer NOT NULL`，`CHECK (… >= 0)` | 位置，毫米整数，地图西南角为原点（P1-S05 坐标系；与 `MOVE_SPEED` 同单位） |
| `hp` | `bigint NOT NULL`，`CHECK (hp >= 0)` | 当前生命 |
| `mp` | `bigint NOT NULL`，`CHECK (mp >= 0)` | 当前灵力（15§4 的“法力”，代码里称 MP） |
| `cooldowns` | `jsonb NOT NULL DEFAULT '{}'` | 冷却：`{"<冷却键>": <到期 Unix 毫秒整数>}`，冷却键为技能 `id`（共享冷却组以后另定）。**存绝对到期时间戳**；保存时剔除已到期项；恢复时与当前服务端时间比较，重连下发到期时间而不是剩余时长 |
| `statuses` | `jsonb NOT NULL DEFAULT '[]'`，`CHECK` 为数组 | 00019（P2-A01、P2-A14 他方请求）：换图保留的状态，`port.Status` 列表的 JSON（键为 Go 字段名），含持续伤害的锁定部分 `Dot`、已跳次数 `Ticked`、处理器实例的 `IntervalMs`、`Handler`、`HandlerState`（base64）。到期都是绝对 Unix 毫秒。持久层原样存取，不剔除已到期项：进入世界时由世界运行时按当前时间剔除 |
| `shields` | `jsonb NOT NULL DEFAULT '[]'`，`CHECK` 为数组 | 00019：换图保留的护盾，`port.Shield` 列表（剩余量与绝对到期），存取同上 |
| `snapshot_at` | `timestamptz NOT NULL` | 存档时间（快照取样时的服务端时间，不是写库时间） |
| `updated_at` | `timestamptz NOT NULL` | 写库时间 |

- 保存：整行覆盖的 upsert，旧快照不覆盖新快照（P1-B09）：`INSERT … ON CONFLICT (character_id) DO UPDATE SET … WHERE character_world_state.snapshot_at < EXCLUDED.snapshot_at`。
- 没有行 = 角色从未进入世界：进入世界编排按配置的新角色出生点、满生命满灵力进入（满值由世界运行时按属性算），首次快照时建行；建角事务不建本行。数据库出错与“没有行”必须区分，前者进入失败（P1-B09）。
- 快照时机：周期快照（`WORLD-RUNTIME-V1` 的 `world_runtime.snapshot_interval_ms`）、登出与换图快照（05_technology/02§1.1）。写库在地图循环外的工作协程执行（P1-S04），热路径不碰数据库。
- P2 起换图保留（`on_map_change` KEEP）的状态与护盾随快照存进 `statuses`、`shields`（00019），整行覆盖时一并替换；其余状态、读条、仇恨仍不存。P1 时世界态里的“状态”（增益减益）、读条、仇恨不存，登出、崩溃与断线重连后都不恢复战斗态（DEC-2026-108，ISS-139③）。生死状态与灰名、罪恶计时属进度与规则态，以后随各自领域事务入库，不进本表；与本表冲突时以数据库已提交事实为准（05_technology/02§1.1 失败回滚第 3 条）。
- 谁写：`persist` 实现 A 线定义的世界态保存接口（P1-S04、P1-B09），由世界运行时的存档协程调用。实现是 `persist.WorldStateStore`（一条 upsert 语句即一个事务；`snapshot_at` 相等或更旧都不覆盖，`applied=false`；冷却按快照时刻剔除已到期项，读出按键排序）；存档协程应包一层 `persist.RetryingStateStore`（运行配置 `SaveRetry{Attempts, Backoff}`：失败按线性退避重试，每次失败记告警日志，用尽后记错误日志并累加 `Failures` 供告警；`Load` 不重试，进入世界在数据库故障时直接失败）。谁读：进入世界编排、断线重连（P1-B11）、角色列表的“最后所在地图”（P1-B06）。

## 6. Redis 键约定（P1-S03）

Redis 只放会话、连接票据、角色在线租约和限流计数，**可丢失、可重建，不保存任何资产事实**（05_technology/02§1.1“会话与限流”一行）。账号与角色事实只在 PostgreSQL。

### 6.1 前缀与通用规则

- 每个键 = 前缀 + 键名，所有键都经前缀函数拼接，代码里不直接写完整键名（与 §3 一致）。
  - 运行环境：`shj:<env>:`，`<env>` 取部署环境 `dev`、`test`、`staging`、`production`（与配置 `environment_scope` 同一套值），由装配代码传入。
  - 集成测试：`t:<12 位十六进制>:`（`persisttest.Fixture.Prefix`），与运行前缀处在同一位置，测试与运行代码用同一套键名函数。运行前缀永不以 `t:` 开头，§3 的残留清理不会误删。
- 下文模板里 `{P}` 表示前缀，ID 用十进制。
- 令牌、票据、设备标识、IP、登录标识**不以原文出现在键名或值里**：键名用其 SHA-256 的小写十六进制（记作 `<…_h>`）。令牌与票据原文只在签发时返回客户端一次，Redis 泄露不能直接拿来登录。令牌与票据来自密码学安全随机源（P1-B04），不少于 32 字节。
- 时间一律从 `platform/clock` 取，以 Unix 毫秒整数作为参数传给 Lua 脚本或命令，不用 Redis 的 `TIME`（假时钟测试与确定性）。值里的时间也是 Unix 毫秒绝对时间。
- 过期一律用 `PX`（毫秒），取值来自下表所列参数集键，不写死时长。
- 多步判断（比较后续期、比较后删除、令牌桶、滑动窗口）用 Lua 脚本保证原子。

### 6.2 键清单

| 类别 | 键模板 | 类型与值 | TTL 来源 | 写 / 读 |
|---|---|---|---|---|
| 会话 | `{P}sess:<token_h>` | Hash：`account_id`、`session_version`、`device_h`、`created_ms` | `ACCOUNT-SESSION-V1` 的 `session.ttl_ms` | 写：登录（`account`）；读：带令牌的 HTTP 接口、换票据、重连 |
| 账号当前会话 | `{P}acct:<account_id>:sess` | String：当前会话的 `token_h` | 同会话 | 写：登录、退出、吊销；读：顶号检查（同一账号只允许 1 个权威会话，15§2.2） |
| 会话版本缓存 | `{P}acct:<account_id>:sv` | String：`accounts.session_version` 十进制 | 同会话 | 写：登录与吊销时（先提交 PostgreSQL 再写缓存）；读：令牌与票据校验 |
| 顶号确认 | `{P}takeover:<takeover_h>` | Hash：`account_id`、`device_h`、`session_version`（签发时读到的版本）、`issued_ms` | `ACCOUNT-SESSION-V1` 的 `takeover.ttl_ms` | 写：登录结果为 `LOGIN_OUTCOME_TAKEOVER_REQUIRED` 时；取出并删除：`ConfirmTakeover`（确认或取消都删） |
| 删除再验证 | `{P}reverify:<token_h>` | Hash：`account_id`、`session_version`、`purpose`（`DELETE_CHARACTER`）、`character_id`、`issued_ms` | `ACCOUNT-SESSION-V1` 的 `reverify.ttl_ms`（占位，ISS-310） | 写：`ReverifyIdentity` 密码校验通过（P2-B16）；取出并删除：`DeleteCharacter`（无论成败都删；名称不符、在线、次数已满这些不需要令牌的检查在取令牌之前做，不消耗令牌） |
| 连接票据 | `{P}tkt:<ticket_h>` | Hash：`account_id`、`character_id`、`session_version`、`token_h`、`issued_ms` | `ACCOUNT-SESSION-V1` 的 `ticket.ttl_ms` | 写：选角成功（P1-B06）；取出并删除：网关握手（P1-B07） |
| 角色在线租约 | `{P}lease:char:<character_id>` | String：持有者标识 `<node_id>:<conn_id>:<session_version>` | 复用 `WORLD-NET-V1` 的 `net.disconnect_timeout_ms`（DEC-2026-108⑤），心跳续期 | 写：进入世界（`SET NX PX`）、心跳续期、离开释放；读：进入世界、顶号检查 |
| 账号在线角色 | `{P}lease:acct:<account_id>` | String：在线的 `character_id` | 与角色租约同设、同续、同释放 | 写：同上；读：登录时“旧设备仍在线”判断（P1-B10） |
| 限流：账号失败窗口 | `{P}rl:acct:fail:<login_h>` | ZSET：分数为失败时刻毫秒，成员为时刻加随机后缀 | `ACCOUNT-AUTH-RATE-V1` 的 `account.fail_window_ms` | 写：登录失败；读：登录前检查 |
| 限流：账号锁定 | `{P}rl:acct:lock:<login_h>` | String：锁定结束的 Unix 毫秒 | `account.lockout_ms` | 写：窗口内失败数达到 `account.fail_count`；读：登录前检查（锁定期内正确密码也拒，ISS-134） |
| 限流：设备 | `{P}rl:dev:<device_h>` | Hash 令牌桶：`tokens`、`ts_ms` | 填满时间 = `device.rate_window_ms × device.burst_count ÷ device.rate_count`，向上取整到毫秒 | 写读：每次认证请求（登录与注册） |
| 限流：IP 认证 | `{P}rl:ip:<ip_h>` | Hash 令牌桶：`tokens`、`ts_ms` | 填满时间 = `ip.rate_window_ms × ip.burst_count ÷ ip.rate_count`，向上取整到毫秒 | 写读：每次登录与注册（合计） |
| 限流：IP 注册 | `{P}rl:ip:reg:<ip_h>` | ZSET：分数为注册时刻毫秒 | `ip.register_window_ms` | 写读：每次注册，窗口内达到 `ip.register_count` 即拒 |

键名说明：

- `<login_h>`：归一化登录标识（凭据 `method` 加 `identifier`）的哈希，**不用 `account_id`**：不存在的账号也照样计数，响应不暴露账号是否存在（P1-B03）。
- `<device_h>`：客户端设备标识的哈希；`<ip_h>`：规范化后的客户端 IP 文本（IPv4 点分十进制、IPv6 按 RFC 5952 压缩写法）的哈希。是否按网段聚合，设计没说，P1 按单个地址。
- 令牌桶：容量 `burst_count`，每 `rate_window_ms` 补充 `rate_count` 个，按经过的毫秒线性补充、向下取整到整令牌，Lua 里只用整数运算。桶缺失视为满桶，所以 TTL 取填满时间。
- 滑动窗口：每次写入前先 `ZREMRANGEBYSCORE` 删掉窗口外成员再计数，写入后 `PEXPIRE` 到窗口长度。
- 三维任一维超限即拒绝并返回对应错误码，只限流不处罚（DEC-2026-106②）。

### 6.3 会话、票据与租约的校验

- 会话有效 = `sess:<token_h>` 存在，且其中 `session_version` 等于 `acct:<account_id>:sv`（缓存缺失时从 `accounts.session_version` 重载）。吊销 = PostgreSQL 里 `session_version + 1` 提交后更新 `sv` 缓存，并删除旧 `sess` 与 `acct:<account_id>:sess`；即使删除失败，版本不符也会拒绝旧令牌。
- 票据一次性：握手时用 `GETDEL` 或等价 Lua 原子取出并删除，取不到即“票据已用或已过期”。取出后再校验：会话 `sess:<token_h>` 仍在、`session_version` 与当前一致、票据里的角色属于该账号。退出按 §5.2 处理，等同吊销：`session_version + 1` 提交后更新 `sv` 缓存并删除当前会话，本账号的所有旧令牌与未用票据一并失效，不必逐个删票据（主持人裁决，以 §5.2 为准）。
- 顶号确认：`takeover_token` 一次性，确认时原子取出并删除；吊销旧会话用 `UPDATE accounts SET session_version = session_version + 1 WHERE account_id = $1 AND session_version = $2`（`$2` 为确认记录里的版本），影响 0 行即“已被别的设备抢先确认或旧会话已变”，返回 `AUTH_TAKEOVER_EXPIRED`。两台新设备同时确认只有一个成功（P1-B10）。取消只删确认记录，旧会话不受影响。“旧会话在线”按 `lease:acct:<account_id>` 判断；没有在线角色时登录直接就绪，并按 §5.2 把之前的会话吊销（版本加一），一个账号同一时间只有一个有效会话（P1-B10）。
- 租约：`SET NX PX` 取得；续期与释放都用“值等于自己的持有者标识才 `PEXPIRE` / `DEL`”的 Lua，防止误续、误删别人的租约。同一角色同一时间只有一个持有者（P1-B09）。续期间隔取心跳间隔 `net.heartbeat_interval_ms`，必须小于租约 TTL。`authredis.Store` 的 `AcquireLease`、`RenewLease`、`ReleaseLease` 三个 Lua 脚本同时维护 `lease:acct:<account_id>`（同设、同续；释放时只在它仍指向本角色时删除）；续期发现键不存在即按 §6.4 以原持有者 `SET` 回来。

### 6.4 丢失后如何重建

Redis 整库丢失（重启、清空、切换）时：

| 键 | 丢失后果 | 重建方式 |
|---|---|---|
| 会话、账号当前会话 | 所有令牌失效 | 用户重新登录生成新会话；账号与角色数据不受影响（P1-B04 测试） |
| 会话版本缓存 | 无 | 下次校验时从 `accounts.session_version` 重载 |
| 顶号确认 | 未确认的顶号失效 | 确认时返回 `AUTH_TAKEOVER_EXPIRED`，用户重新登录 |
| 连接票据 | 未用票据失效 | 客户端用会话令牌重新选角换票；会话也丢了则先重新登录 |
| 角色在线租约、账号在线角色 | 在线连接暂时失去互斥标记 | 在线连接下次心跳续期发现键不存在，用 `SET NX` 以原持有者标识重新取得；取不到（已被别的连接取得）即断开本连接并让角色离开地图。最终防线在世界侧：一个角色同时只能在一个地图循环里，进入地图时已在则拒绝（A 线）；顶号仍等世界侧离开完成（P1-B10） |
| 限流计数 | 计数归零 | 不重建；只是限流放宽一个窗口，没有资产后果 |

PostgreSQL 是账号、凭据、角色、角色名和世界态快照的唯一事实来源，任何 Redis 键都不能作为恢复这些数据的依据。

## 7. 状态码出入清单（DEC-2026-108①）

核对对象：`05_technology/02` 全文状态机（§5.1 起各节）。结果：**`05_technology/02` 没有账号认证、业务、删除或角色生命周期的状态机**（只有会话与限流的存放位置、角色锁序资源类型 10），实名状态码在 `08_operations/03`§5.1。故下表“05/02 码”一栏为“无”，按 DEC 的“名称与迁移一致照用”处理：草案码保留，仅按 DEC-2026-108③ 改删除相关值。

| 列 | 草案码 | 05/02 码 | 处理 |
|---|---|---|---|
| `accounts.auth_state` | `UNAUTHENTICATED`、`AUTHENTICATING`、`AUTHENTICATED` | 无 | 照用 |
| `accounts.realname_state` | 取自 `08_operations/03`§5.1 | 无（05/02 不涉及） | 照用 |
| `accounts.status` | `NORMAL`、`RESTRICTED`、`FROZEN`、`DELETION_COOLDOWN`、`DELETED` | 无 | 去掉 `DELETION_COOLDOWN`、`DELETED`；新增 `BANNED`（封禁，DEC③）；`RESTRICTED` 保留（15§2.1 临时限制，DEC 未提，待总指挥确认可否并入 `FROZEN`） |
| `accounts.deletion_state` | `NONE`、`COOLDOWN`、`DELETED` | 无 | `COOLDOWN` 改名 `PENDING`（DEC③） |
| `characters.lifecycle` | `ACTIVE`、`PENDING_DELETE`、`PURGED` | 无 | 照用 |
| `accounts.age_band` | 仅 `NULL` | 无 | 不变，取值并入 P8 合规 |

补充约束：`restriction_scope`、`restriction_expire_at` 为 `RESTRICTED` 所用，P1 不写；冻结详情与未成年保护引用字段延后 P8（DEC④）。

## 8. P2 表结构草案与迁移编号（P2-S03）

主持人合同草案。依据：`05_technology/02`§1.1、§2、§3、§4、§5、§8、§10；`02_requirements/07`§15.1；`02_requirements/15`§5、§15；`02_requirements/10`§13.3；FR-ASSET-001、FR-ASSET-002、NFR-REL-001。协议侧对应 `asset.proto`、`asset_types.proto`、`asset_views.proto`、`world_loot.proto`（P2-S01、P2-S07）。

“草案加可校验的约束”：§8.3–§8.9 的七个迁移由本任务落地（关键约束要能在数据库层面独立生效），约束测试在 `server/internal/persist/schema_p2_*_test.go`，连开发机 PostgreSQL 的临时 schema 运行（§3）。§8.10 的表只是草案，由 B 线各任务按表写迁移；落地时与草案不同的地方先在 `docs/tasks/P2/README.md` 合同变更表登记。

### 8.1 通用约定（在 §5.1 之上追加）

- 金额、数量、修为一律 `bigint` 整数（最小单位），不用浮点与 `numeric` 小数。比例类存万分比或百万分比整数。
- 绝对到期时间戳：所有“到期、保护到期、可撤销截止、重置时刻、保留截止”都是 `timestamptz` 绝对时刻，由应用从 `platform/clock` 算好写入，不存剩余秒数，表上不写 `DEFAULT now()`。清单见 §8.12。
- 状态与枚举：`text` 加 `CHECK (… IN (…))`，取值与 proto 枚举去掉前缀后的名字一致（如 `ITEM_LOCATION_BAG` → `BAG`），状态机名照 `05_technology/02`。位置枚举、来源分类按技术合同全量写进 `CHECK`，本阶段不用的值也在，后续阶段不再改 `CHECK`。
- 只追加：已提交的事实表挂 `shj_reject_change()` 触发器（00008 建），`UPDATE`/`DELETE` 返回 `restrict_violation`（SQLSTATE 23001）；纠正用新行（冲正分录、反向事件）。`asset_requests` 只拦 `UPDATE`，保留期满可删。
- 幂等键：客户端命令用 `(character_id, request_id)`；服务端发起的事务用自己的业务键（击杀结算 = `death_event_id`，任务进度 = 根事件 ID + 目标 ID，奖励 = `entitlement_id`），这些键在各自的表上是主键或唯一约束。
- ID：`bigint`，应用侧 `platform/id` 生成，`CHECK (… > 0)`。proto 里的 `string` ID 是这些整数的十进制。死亡事件 ID 的格式由 P2-S05 定，先用 `text`。
- `request_id` 按发起者唯一（DEC-2026-163①）：角色发起的命令按 `(character_id, request_id)`（`asset_requests`），账号级命令（账号仓库、删除与恢复角色、账号设置）按 `(account_id, request_id)`（`account_asset_requests`，00016，§8.4.1）。不同发起者的同名 `request_id` 互不影响（客户端生成的串不能挡住别人的命令）。

### 8.2 迁移编号

| 编号 | 文件 | 表 | 谁写 | 状态 |
|---|---|---|---|---|
| 00007 | `00007_accounts_is_test.sql` | `accounts.is_test` 与 `bot_` 回填 | P2-S03 代 P2-B17 落地（编号须排在全部资产表之前） | 已落地 |
| 00008 | `00008_asset_requests.sql` | `asset_requests`、函数 `shj_reject_change()` | P2-S03 | 已落地 |
| 00009 | `00009_containers.sql` | `containers` | P2-S03 | 已落地 |
| 00010 | `00010_items.sql` | `items`（实例与堆叠批次的位置、所有者、来源） | P2-S03 | 已落地 |
| 00011 | `00011_wallets.sql` | `wallets` | P2-S03 | 已落地 |
| 00012 | `00012_wallet_entries.sql` | `wallet_entries` | P2-S03 | 已落地 |
| 00013 | `00013_kill_settlements.sql` | `kill_settlements` | P2-S03 | 已落地 |
| 00014 | `00014_equipment_instances.sql` | `equipment_instances`；`items` 加唯一 `(item_id, kind)` | P2-B01 | 已落地（§8.10.1） |
| 00015 | `00015_item_events.sql` | `item_events`（实例事件账本）；`items` 终态守卫触发器 | P2-B01 | 已落地（§8.10.2） |
| 00016 | `00016_account_asset_requests.sql` | `account_asset_requests`（账号级命令的请求结果） | P2-B03 | 已落地（§8.4.1） |
| 00017 | `00017_wallet_entries_compensation.sql` | `wallet_entries` 加 `ticket_id`、`audit_ref` 与补偿约束 | P2-B03 | 已落地（§8.8） |
| 00018 | `00018_asset_requests_gm_grant.sql` | `asset_requests`、`account_asset_requests` 的 `operation` 加 `GM_GRANT` | P2-S06 | 已落地（§8.4） |
| 00019 | `00019_character_world_state_statuses.sql` | `character_world_state` 加 `statuses`、`shields` | B 线（P2-A01、P2-A14 他方请求） | 已落地（§5.6） |
| 00020 | `00020_character_relocations.sql` | `character_relocations`、`character_map_arrivals` | B 线（P2-S04 位置类事务，P2-A14 他方请求） | 已落地（§8.13） |
| 00021 | `00021_landmark_discoveries.sql` | `landmark_discoveries` | B 线（P2-A15 他方请求，先于 P2-B12 落地） | 已落地（§8.14） |
| 00022 | `00022_asset_requests_item_use_refund.sql` | `asset_requests`、`account_asset_requests` 的 `operation` 加 `ITEM_USE_REFUND` | B 线（ISS-275①） | 已落地（§8.4） |
| 00023 | `00023_item_events_merged_in.sql` | `item_events` 的 `event_type` 加 `MERGED_IN`（并入） | B 线（ISS-277①） | 已落地（§8.10.2） |
| 00024 | `00024_character_relocations_compensation.sql` | `character_relocations` 加 `compensation`、`voided` | B 线（P2-B12，ISS-273③） | 已落地（§8.13） |
| 00025 | `00025_wallet_entries_sink.sql` | `wallet_entries` 加去向分类 `SINK` 与 `sink_subclass` | B 线（P2-B12，ISS-280③） | 已落地（§8.8） |
| 00026 | `00026_item_events_reason.sql` | `item_events` 加 `reason`（账本行原因码，退还写 DEATH 等） | B 线（ISS-275① 补充） | 已落地（§8.10.2） |
| 00027 | `00027_ground_drops.sql` | `ground_drops` | P2-B06 | 已落地（§8.10.3） |
| 00028 | `00028_kill_loot_audit.sql` | `kill_loot_audit` | P2-B06 | 已落地（§8.10.4） |
| 00029 | `00029_character_progress.sql` | `character_progress` | P2-B06 提前落地（归 P2-B09） | 已落地（§8.10.5） |
| 00030 | `00030_cultivation_entries.sql` | `cultivation_entries` | P2-B06 提前落地（归 P2-B09） | 已落地（§8.10.6） |
| 00031 | `00031_equipment_vendor_liability.sql` | `equipment_instances` 加 `vendor_liability` | P2-B06（ISS-292） | 已落地（§8.10.1） |
| 00032 | `00032_shop_orders.sql` | `shop_orders` | P2-B10 | 已落地（§8.10.8） |
| 00033 | `00033_shop_purchase_counters.sql` | `shop_purchase_counters` | P2-B10 | 已落地（§8.10.9） |
| 00034 | `00034_wallet_entries_npc_shop.sql` | `wallet_entries` 加去向子类 `NPC_SHOP`，`SINK` 入账只许是冲正 | B 线（P2-B10b，ISS-300①） | 已落地（§8.8） |
| 00035 | `00035_buyback_entries.sql` | `buyback_entries` | P2-B11 | 已落地（§8.10.10） |
| 00036 | `00036_starter_grant.sql` | 两张请求结果表的 `operation` 加 `STARTER_GRANT`；`items.source_class` 加 `STARTER`；`item_events` 出生装发放记录的部分索引 | B 线（ISS-305①） | 已落地（§8.4、§8.6、§8.10.2） |
| 00037 | `00037_wallet_entries_vendor_sale.sql` | `wallet_entries` 来源分类加 `VENDOR_SALE`、加列 `origin_source_class`、约束 `wallet_entries_vendor_sale` | B 线（P2-B11b，ISS-306①） | 已落地（§8.8） |
| 00038 | `00038_cultivation_entries_spend.sql` | `cultivation_entries` 允许突破的扣减分录：来源分类加 `SINK`、约束 `cultivation_entries_spend` | B 线（P2-B09b，ISS-308②） | 已落地（§8.10.6） |
| 00039 | `00039_character_lifecycle_settings.sql` | `characters` 占槽唯一索引改为 `characters_held_slot_uq`（ACTIVE 与 PENDING_DELETE 都占槽）；`character_deletions`、`account_settings`、`settings`、`character_hotbars`；两张请求结果表的 `operation` 加 `HOTBAR_WRITE` | P2-B16 | 已落地（§8.10.17、§8.10.18、§8.4） |
| 00040 | `00040_quest_instances.sql` | `quest_instances` | P2-B13 | 已落地（§8.10.12） |
| 00041 | `00041_quest_objective_progress.sql` | `quest_objective_progress`、`quest_progress_events` | P2-B13 | 已落地（§8.10.13） |
| 00042 | `00042_cultivation_entries_offered.sql` | `cultivation_entries` 加 `offered_amount`（封顶前应得量）、`legacy`（00042 前的历史行）、约束 `cultivation_entries_offered`；入账分录可为 0（整笔被封顶截掉）；来源分类加 `ADJUST`（门槛重结算截断，`THRESHOLD_RESETTLE`） | B 线（P2-B09c，ISS-308 追加裁决） | 已落地（§8.10.6） |
| 00043 | `00043_reward_entitlements_pending_claims.sql` | `reward_entitlements`、`pending_claims`；`quest_instances.reward_snapshot` | P2-B14 | 已落地（§8.10.14、§8.10.15） |
| 00044 | `00044_map_discoveries.sql` | `map_discoveries`（角色进过的地图，回填存档地图与已激活界碑所在地图） | B 线（总指挥 2026-12-25，ISS-321） | 已落地（§8.15） |
| 00045 | `00045_map_discoveries_backfill.sql` | `map_discoveries` 第二次回填（默认已发现的出生图与主城；到达记录、位置事务、击杀结算能证明进过的地图） | B 线（总指挥 2026-12-25，ISS-321 补充裁决） | 已落地（§8.15） |
| 00046 | `00046_tutorial_progress.sql` | `tutorial_progress`；两张请求结果表的 `operation` 加 `TUTORIAL_GRANT` | P2-B15 | 已落地（§8.10.16） |
| 00047 | `00047_quest_pins.sql` | `quest_pins`（任务手动置顶顺序）；两张请求结果表的 `operation` 加 `QUEST_PIN_SET` | P2-B13c | 已落地（§8.10.19） |
| 00048 | `00048_landmark_discoveries_waystone.sql` | `landmark_discoveries` 加列 `waystone`（界碑激活与普通地标发现分开） | P2-S07e | 已落地（§8.14） |
| 00049 | `00049_gm_realm_node_sets.sql` | `gm_realm_node_sets`；两张请求结果表的 `operation` 加 `GM_SET_REALM_NODE` | P2-S06b | 已落地（§8.16） |
| 00050 | `00050_ground_drops_tutorial.sql` | `ground_drops` 加 `source_kind`（`KILL`/`TUTORIAL`）、`entitlement_id`；`death_event_id`、`draw_seq` 改可空（教学武器没有）；约束 `ground_drops_source_shape`；守卫冻结新列 | B 线（ISS-331，总指挥 2026-12-25） | 已落地（§8.10.3 教学武器落地） |
| 00051 | `00051_accounts_agreement.sql` | `accounts` 加 `agreement_version`、`agreement_accepted_at`（注册时接受的协议版本与时刻，成对有值或成对为空） | P2-B18 | 已落地（§8.17） |
| 00052 | `00052_announcements.sql` | `announcements`（GM 发布的登录页公告；版本上升、撤回后冻结、不许删除） | P2-B18 | 已落地（§8.18） |
| 00053 | `00053_character_skill_loadouts.sql` | `character_skill_loadouts`（功法、技能栏与功法切换记录）；`wallet_entries` 去向子类加 `MANUAL_SWITCH` | P2-A09 | 已落地（§8.10.7、§8.8） |
| 00054 | `00054_items_acquired_at.sql` | `items` 加列 `acquired_at`（获得时间，旧行为空） | P2-S07i | 已落地（§8.6） |
| 00055 | `00055_landmark_qh_waystone_backfill.sql` | `landmark_discoveries` 回填青丘驿界碑 `lm_qh_waystone`：本迁移之前建的每个角色补一行界碑激活（时间取建角时间，已有的保留），去青丘的路线自此要求该界碑 | D 线（P2-D05，总指挥 2026-12-30） | 已落地 |
| 00056 | `00056_asset_requests_gm_quest_state.sql` | `asset_requests` 与 `account_asset_requests` 的 operation 取值加 `GM_SET_QUEST_STATE`（GM 任务跳转，AssetOperation 36）；只放宽取值 | D 线（P2-D09） | 已落地 |
| 00057 | `00057_asset_requests_gm_equip_item.sql` | `asset_requests` 与 `account_asset_requests` 的 operation 取值加 `GM_EQUIP_ITEM`（GM 工坊页穿戴，AssetOperation 37）；只放宽取值 | D 线（P2-D09） | 已落地 |
| 00058 | `00058_items_test_mark_owner.sql` | `items.test_marked` 去掉生成表达式改为存储列（默认 false），触发器 `items_test_mark_only_adds`：GM、TEST 来源总带标记，标记只能加、不能去（23001）；`item_events` 的 `event_type` 加 `TEST_MARKED`；回填：测试账号名下未带标记的活实例逐件记一行 `TEST_MARKED`（请求号、根事件、配置哈希 `migration:ISS-407`）后只改 `test_marked`，可重复执行 | 资产内核（ISS-407，总指挥 2026-12-31） | 已落地（§8.6、§8.10.2） |

编号连续是检查脚本的硬要求（§1）。00014 起的号是按任务依赖排的建议顺序：B 线某个任务先于排在它前面的任务合入时，取当时下一个空号，并在本表把后面的号顺延，不留空号；表名与归属任务不变。

顺延记录：`landmark_discoveries` 原排 00029，随 P2-A15 他方请求提前落地为 00021；原 00021–00028 的八个草案（`ground_drops` 至 `buyback_entries`）各顺延一号为 00022–00029，00030 起不变。§8.11 的编号列已同步。

顺延记录（ISS-275①）：`ITEM_USE_REFUND` 的取值放宽落地为 00022；原 00022–00036 的十五个草案（`ground_drops` 至 `settings`）各顺延一号为 00023–00037。§8.11 的编号列已同步。

顺延记录（ISS-277①）：`item_events` 的 `MERGED_IN` 取值放宽落地为 00023；原 00023–00037 的十五个草案（`ground_drops` 至 `settings`）各顺延一号为 00024–00038。§8.11 的编号列已同步。

顺延记录（P2-B12）：`character_relocations` 的补偿标记与作废记录落地为 00024；原 00024–00038 的十五个草案（`ground_drops` 至 `settings`）各顺延一号为 00025–00039。§8.11 的编号列已同步。

顺延记录（P2-B12，ISS-280③）：`wallet_entries` 的去向分类落地为 00025；原 00025–00039 的十五个草案（`ground_drops` 至 `settings`）各顺延一号为 00026–00040。§8.11 的编号列已同步。

顺延记录（ISS-275① 补充）：`item_events` 的 `reason` 列落地为 00026（排在 P2-B12 的 00024、00025 之后合入）；原 00026–00040 的十五个草案（`ground_drops` 至 `settings`）各顺延一号为 00027–00041。§8.11 的编号列已同步。

顺延记录（P2-B06）：`ground_drops`、`kill_loot_audit` 落地为 00027、00028；击杀结算要在同一事务里写修为分录，`character_progress`、`cultivation_entries`（归 P2-B09）随 P2-B06 提前落地为 00029、00030（P2-B09 只加节点推进，不再建表）；`equipment_instances.vendor_liability`（ISS-292）落地为 00031；原 00031–00041 的十一个草案（`character_skill_loadouts` 至 `settings`）各顺延一号为 00032–00042。§8.11 的编号列已同步。

顺延记录（P2-B10）：`shop_orders`、`shop_purchase_counters` 先于 `character_skill_loadouts` 合入，落地为 00032、00033；`character_skill_loadouts` 草案改排 00034，00035 起不变。

顺延记录（P2-B10b，ISS-300①）：`wallet_entries` 的 `NPC_SHOP` 子类与 `SINK` 冲正落地为 00034；原 00034–00042 的九个草案（`character_skill_loadouts` 至 `settings`）各顺延一号为 00035–00043。§8.11 的编号列已同步。

顺延记录（P2-B11）：`buyback_entries` 先于 `character_skill_loadouts` 合入，落地为 00035；`character_skill_loadouts` 草案改排 00036，00037 起不变。

顺延记录（ISS-305①）：临时出生装的取值放宽与索引落地为 00036；原 00036–00043 的八个草案（`character_skill_loadouts` 至 `settings`）各顺延一号为 00037–00044。§8.11 的编号列已同步。

顺延记录（P2-B11b，ISS-306①）：`wallet_entries` 的 `VENDOR_SALE` 来源与原来源分类列落地为 00037；原 00037–00044 的八个草案（`character_skill_loadouts` 至 `settings`）各顺延一号为 00038–00045。§8.11 的编号列已同步。

顺延记录（P2-B09b，ISS-308②）：`cultivation_entries` 的突破扣减分录落地为 00038；原 00038–00045 的八个草案（`character_skill_loadouts` 至 `settings`）各顺延一号为 00039–00046。§8.11 的编号列已同步。

顺延记录（P2-B16）：角色生命周期与设置（原草案 00045、00046，合成一个迁移，连同快捷栏布局）先合入，落地为 00039；P2-B13 的 00040、00041 不变（它与本任务并行，已按这两个号开工）；`character_skill_loadouts` 改排 00042，`reward_entitlements`、`pending_claims`、`tutorial_progress` 各顺延一号为 00043–00045。§8.11 的编号列已同步。

顺延记录（P2-B13）：`quest_instances`、`quest_objective_progress` 与 `quest_progress_events` 按 P2-B16 留的号落地为 00040、00041，其余编号不变。

顺延记录（P2-B09c，ISS-308 追加裁决）：`cultivation_entries.offered_amount` 落地为 00042（排在 P2-B13 的 00040、00041 之后）；原 00042–00045 的四个草案（`character_skill_loadouts`、`reward_entitlements`、`pending_claims`、`tutorial_progress`）各顺延一号为 00043–00046。§8.11 的编号列已同步。

顺延记录（P2-B14）：`reward_entitlements`、`pending_claims`（原草案 00044、00045）合成一个迁移落地为 00043（排在 P2-B09c 的 00042 之后），同一迁移给 `quest_instances` 加 `reward_snapshot`；`character_skill_loadouts` 顺延为 00044，`tutorial_progress` 前移为 00045。§8.11 的编号列已同步。

顺延记录（ISS-321）：`map_discoveries` 先于两个草案合入，落地为 00044；`character_skill_loadouts`、`tutorial_progress` 各顺延一号为 00045、00046。

顺延记录（ISS-321 补充裁决）：`map_discoveries` 第二次回填落地为 00045；`character_skill_loadouts`、`tutorial_progress` 再各顺延一号为 00046、00047。

顺延记录（P2-B15）：`tutorial_progress` 先于 `character_skill_loadouts` 合入，落地为 00046（同一迁移放宽两张请求结果表的 `operation`，加 `TUTORIAL_GRANT`）；`character_skill_loadouts` 改排 00047。

顺延记录（P2-B13c）：`quest_pins` 先于 `character_skill_loadouts` 合入，落地为 00047（同一迁移放宽两张请求结果表的 `operation`，加 `QUEST_PIN_SET`）；`character_skill_loadouts` 改排 00048。

顺延记录（P2-S07e）：`landmark_discoveries.waystone` 先于 `character_skill_loadouts` 合入，落地为 00048；`character_skill_loadouts` 改排 00049。

顺延记录（P2-B18）：`accounts` 协议列与 `announcements` 先于 `character_skill_loadouts` 合入，落地为 00051、00052（迁移编号不许留空号，`TestEmbeddedMigrationsAreWellFormed`）；`character_skill_loadouts` 改排 00053。

### 8.3 `accounts.is_test`（00007）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `is_test` | `boolean NOT NULL DEFAULT false` | 账号级测试标记（DEC-2026-151①）。回填：`account_credentials` 里 `PASSWORD` 标识（小写）以 `bot_` 开头的账号置真，其余不动；`ADD COLUMN IF NOT EXISTS` 加条件 `UPDATE`，重复执行无害 |

- 谁写：GM 接口置位与清除、机器人注册路径（P2-B17、D 线）；玩家注册与登录路径不写。谁读：只经 `IsTestAccount`（P2-B17：实现 `persist/accountdb.Store.IsTestAccount`，接口 `asset/eligibility.TestAccounts` 定义在使用方）。

### 8.4 `asset_requests`（00008）

资产命令的幂等与结果（`05_technology/02`§2；`AssetCommandResult`、`AssetResultQuery`）。

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `character_id` | `bigint NOT NULL REFERENCES characters` | 发起命令的角色 |
| `request_id` | `text NOT NULL`，非空且不超过 128 字符 | 客户端请求 ID |
| `sub_key` | `text NOT NULL DEFAULT ''` | 拾取逐件结果用掉落 ID（`PickupRequest.drop_ids` 每件一个事务，DEC-2026-160②）；其他命令为空串 |
| `operation` | `text NOT NULL`，`CHECK IN` `AssetOperation` 全部值（00008 建时 28 个；00018 加服务端内部命令 `GM_GRANT`，P2-S06；00022 加服务端内部命令 `ITEM_USE_REFUND`，ISS-275①；00036 加服务端内部命令 `STARTER_GRANT`，ISS-305①；00039 加快捷栏布局 `HOTBAR_WRITE`，P2-B16；00046 加服务端内部命令 `TUTORIAL_GRANT`，P2-B15；00047 加任务置顶 `QUEST_PIN_SET`，P2-B13c） | |
| `request_hash` | `text NOT NULL` | 请求内容哈希：同一 `request_id` 内容不同回 `REQUEST_ID_REUSED` |
| `status` | `text NOT NULL`，`CHECK IN ('SUCCESS','REJECTED','FAILED_FINAL')` | 只存最终结果。`FAILED_RETRYABLE` 只在未提交时返回、`UNKNOWN` 是调用方不知道，**两者都不落库**（约束挡住） |
| `error_code` | `text NULL`，`CHECK ((status = 'SUCCESS') = (error_code IS NULL))` | `ErrorCode` 名 |
| `result` | `bytea NOT NULL` | 序列化的 `AssetCommandResult`，重放原样返回 |
| `root_event_id` | `text NULL`，成功时必填 | |
| `config_hash` | `text NOT NULL` | |
| `accepted_at` / `committed_at` | `timestamptz NOT NULL` | 受理时刻（信封 `submitted_at`）与提交时刻 |
| `retain_until` | `timestamptz NOT NULL`，`> committed_at` | **绝对到期**：结果保留截止，保留期取配置；到期由清理任务删除 |

- 唯一：`PRIMARY KEY (character_id, request_id, sub_key)`——同一角色同一 `request_id`（拾取则同一件）只有一条结果。索引 `(retain_until)`。
- 写入：`SUCCESS` 随业务变更同一事务写；业务事务被数据库拒绝后，`REJECTED`/`FAILED_FINAL` 另起一个只写本表的事务记下（再次提交同一请求时直接返回）。`UPDATE` 被触发器拒绝。
- “处理中”（`ASSET_QUERY_STATUS_IN_PROGRESS`）不在本表：受理到提交之间的状态只在地图循环的去重表与待处理标记里（§1.1），以及执行器正在执行的命令集合（`asset/tx`）。
- 读写者（P2-B03）：执行器 `asset/tx` 经 `persist/requestdb` 读写本表与 §8.4.1；`SUCCESS` 的结果行与业务变更同一事务，提交前失败两者一起不存在；`REJECTED`/`FAILED_FINAL` 在业务事务回滚后另起事务写入。`retain_until` = 提交时刻 + 结果保留期（运行配置，取值待定，ISS-245）。

#### 8.4.1 `account_asset_requests`（00016，P2-B03）

账号级命令的请求结果（DEC-2026-163①）。列、`CHECK`、只拦 `UPDATE` 的触发器与 `asset_requests` 相同，只把 `character_id` 换成 `account_id bigint NOT NULL REFERENCES accounts`。唯一：`PRIMARY KEY (account_id, request_id, sub_key)`；索引 `(retain_until)`。同一 `request_id` 由角色与其账号分别发起，是两条互不相干的请求（约束测试 `TestAccountRequestIDHasOneResult`）。不改 `asset_requests` 的主键（部署冒烟检查 `asset_requests_pkey`），所以分表而不是加列。

### 8.5 `containers`（00009）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `container_id` | `bigint PRIMARY KEY` | |
| `kind` | `text NOT NULL`，`CHECK IN ('BAG','QUEST_BAG','EQUIPPED','CHAR_WAREHOUSE','ACCOUNT_WAREHOUSE')` | 同 `ContainerKind`。宗门仓库到宗门阶段由新迁移加值和 `owner_guild_id` |
| `owner_character_id` | `bigint NULL REFERENCES characters` | 账号仓库以外必填 |
| `owner_account_id` | `bigint NULL REFERENCES accounts` | 仅账号仓库，且只有它 |
| `capacity` | `integer NOT NULL`，`>= 0` | 当前格数（突破加格同一事务改，BASE-B12）；数值来自配置，表上不写上限 |
| `version` | `bigint NOT NULL DEFAULT 0` | 任一格变化加 1（`ContainerView.version`） |
| `created_at` / `updated_at` | `timestamptz NOT NULL` | |

- 唯一：每个角色每种容器一个 `(owner_character_id, kind)`；每个账号一个账号仓库 `(owner_account_id, kind)`。另有 `(container_id, kind)`、`(container_id, kind, owner_character_id)`、`(container_id, kind, owner_account_id)` 三个唯一键，只为 `items` 的组合外键所用。
- 已用格数不超过容量由应用在锁内校验（容量会随突破变化，不做成约束）。

### 8.6 `items`（00010）

一行一个物品实例或堆叠批次，**位置只存在这一行**（不另建位置表，避免两份事实）。装备的生成输入在 `equipment_instances`（§8.10.1，一对一）；兽魂实例到 P3 以同样方式挂一张 `soul_instances` 并给 `kind` 加值。

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `item_id` | `bigint PRIMARY KEY` | 装备实例 ID 与堆叠 ID 共用一个 ID 空间（`ContainerSlot.item_id`） |
| `kind` | `CHECK IN ('EQUIPMENT','STACK')` | |
| `template_id` | `text NOT NULL` | |
| `amount` | `bigint NOT NULL`，`> 0`；装备恒为 1 | 堆叠数量；拆分合并守恒由事务保证并写 `item_events` |
| `binding` | `CHECK IN ('UNBOUND','CHARACTER','ACCOUNT')` | |
| `bound_owner_id` | `bigint NULL`，`(binding = 'UNBOUND') = (bound_owner_id IS NULL)` | 绑定对象（角色或账号 ID） |
| `source_class` | `text NOT NULL`，`CHECK IN` 来源分类 12 值，00036 起加 `STARTER`（临时出生装，ISS-305①） | `06_data/03`§2 |
| `test_marked` | `boolean NOT NULL DEFAULT false`（00058 起为存储列；00010–00057 为 `GENERATED ALWAYS AS (source_class IN ('GM','TEST')) STORED`） | **测试标记**（P2-S06；ISS-407）：GM、TEST 来源总为 true（触发器 `items_test_mark_only_adds`）；实例创建在或换所有者进入测试账号（`accounts.is_test`）持有时由资产内核打上（`instance.markForOwner`，账号标记每个事务读一次），测试账号击杀的掉落在击杀结算时打上；只能加、不能去（把 true 改回 false 返回 23001），移动、拆分、合并、重铸都保留；带与不带标记的堆叠不合并（`instance.CanStack`）。来源分类保持原值，不因测试标记改成 TEST |
| `root_event_id` | `text NOT NULL`，非空 | 生成根事件（不变量 6） |
| `replaces_item_id` | `bigint NULL REFERENCES items` | 替代实例指向原实例 |
| `source_event_id`、`source_map_id`、`source_region`、`source_monster_template_id` | `text NULL` | 来源（`ItemInstanceView` 14–18） |
| `location` | `text NOT NULL`，`CHECK IN` 技术合同§3 的 18 个位置 | 不认识的值写不进来（TX-014） |
| `container_id`、`container_kind` | `bigint NULL`、`text NULL`，同空同非空 | 容器类位置（`BAG`、`EQUIPPED`、`CHAR_WAREHOUSE`、`ACCOUNT_WAREHOUSE`、`GUILD_WAREHOUSE`）必填 |
| `slot` | `integer NULL`，`>= 0` | 格序号；穿戴位以外的容器必填 |
| `equip_slot` | `text NULL` | 穿戴部位 ID；仅穿戴位必填 |
| `location_ref_id` | `bigint NULL`，`> 0` | 地面与托管类位置的引用：`GROUND` → `ground_drops.drop_id`，`NPC_BUYBACK_ESCROW` → `buyback_entries.buyback_entry_id`，`PENDING_CLAIM` → `pending_claims.pending_claim_id`，各托管 → 业务单 ID，`GM_ISOLATION` → 案件 ID |
| `owner_character_id` / `owner_account_id` | `bigint NULL`，外键，最多一个 | 当前所有者 |
| `locked` | `boolean NOT NULL DEFAULT false` | 玩家锁定 |
| `expires_at` | `timestamptz NULL` | **绝对到期**：有时限物品 |
| `acquired_at` | `timestamptz NULL`（00054） | **获得时间**（P2-S07i）：进入本人持有（背包、穿戴、角色仓库、账号仓库）的绝对时刻，命令时钟；在持有内移动不变，从持有之外进入或换角色所有者时更新（`instance.AcquiredAfter`）；旧行与从未进入持有的行为空（`ItemInstanceView.acquired_at_unix_ms` = 0，未知、不算新） |
| `version` | `bigint NOT NULL DEFAULT 0` | 乐观版本 |
| `created_at` / `updated_at` | `timestamptz NOT NULL` | |

“实例只有一个当前位置”在数据库层面由下面几条共同保证（测试 `TestItemHasExactlyOneLocation`、`TestItemContainerMatchesLocationAndOwner`）：

1. 主键：同一实例不能有第二行，也就不能有第二个位置。
2. `items_one_location`：容器类位置只有容器、没有引用；地面与托管类只有引用、没有容器；`CONSUMED`、`DESTROYED` 两者皆无。一行不可能同时“在背包又在地上”。
3. `items_location_matches_container` 加组合外键 `(container_id, container_kind) → containers (container_id, kind)`：`BAG` 只能在 `BAG`/`QUEST_BAG` 容器，其余容器位置一一对应。
4. 组合外键 `(container_id, container_kind, owner_character_id)`、`(…, owner_account_id)`：实例只能在自己所有者的容器里。
5. 唯一索引：`(container_id, slot)`、`(container_id, equip_slot)`——一格一件；`(location, location_ref_id) WHERE location IN ('GROUND','NPC_BUYBACK_ESCROW')`——一件地面掉落、一条回购各对应一个实例。
6. `items_slot_shape`、所有者三条 `CHECK`：格位形状与位置一致；角色容器必须有角色所有者，账号仓库必须有账号所有者；地面、队内分配、宗门仓库与终态可以没有所有者。

应用侧仍负责：位置迁移只走显式边（P2-B01）、容量、绑定能进哪个仓库（15§7）、终态不可再变（不变量 2，B 线可用触发器再加一道）。

### 8.7 `wallets`（00011）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `wallet_id` | `bigint PRIMARY KEY` | |
| `owner_character_id` / `owner_account_id` | 恰有一个 | 灵石归角色；玄玉归账号（表已能建，本阶段无入口） |
| `currency_id` | `text NOT NULL` | `currencies` 配置行 `id` |
| `balance` | `bigint NOT NULL DEFAULT 0`，**`CHECK (balance >= 0)`** | 余额不为负由数据库挡住：两个并发扣款合计超过余额时，后一个 `UPDATE` 违反约束（测试 `TestWalletBalanceNeverNegative`） |
| `version` | `bigint NOT NULL DEFAULT 0` | |
| `created_at` / `updated_at` | `timestamptz NOT NULL` | |

- 唯一：`(owner_character_id, currency_id)`、`(owner_account_id, currency_id)`；`(wallet_id, currency_id)` 供分录外键。
- 预留额只在地图循环内存（§1.1），不建列。钱包托管子账户（`MARKET`、`DIRECT_TRADE` 等）到 P5 另建 `wallet_escrows`，同样非负、同样走分录。

### 8.8 `wallet_entries`（00012）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `entry_id` | `bigint PRIMARY KEY` | |
| `wallet_id`、`currency_id` | 组合外键 → `wallets (wallet_id, currency_id)` | 分录币种必须是钱包币种 |
| `direction` | `CHECK IN ('CREDIT','DEBIT')` | |
| `amount` | `bigint`，`> 0` | |
| `balance_before` / `balance_after` | `bigint`，都 `>= 0`；`after = before ± amount` | |
| `business_type` / `business_id` / `leg` | `text NOT NULL`，非空 | **唯一 `(business_type, business_id, leg)`** |
| `counterparty` | `text NULL` | |
| `source_class` | `text NOT NULL`，12 值（00025 起加 `SINK`，00037 起加 `VENDOR_SALE`，见下） | 来源分类缺失被拒 |
| `request_id`、`root_event_id` | `text NOT NULL` | 服务端发起的事务填其幂等键 |
| `reverses_entry_id` | `bigint NULL REFERENCES wallet_entries`，部分唯一 | 冲正引用原分录，每条最多被冲正一次 |
| `config_hash` | `text NOT NULL` | |
| `created_at` | `timestamptz NOT NULL` | |

- 只追加（触发器）。余额等于分录累计由事务与对账报告（P2-D12）保证。
- 补偿（00017，P2-B03，DEC-2026-166）：加 `ticket_id text NULL`、`audit_ref text NULL`；约束 `wallet_entries_compensation_audit`：`source_class = 'COMPENSATION'` 时两者都非空（`NOT VALID`，只约束新行）。GM 向正式账号补发只走 `COMPENSATION`；`GM`、`TEST` 来源的入账只进测试账号钱包由账本保证（`wallet.ErrTestSourceLive`）。约束测试 `TestCompensationEntryNeedsTicketAndAudit`。
- 去向分类（00025，P2-B12，ISS-280③ 总指挥 2026-12-09）：`06_data/03`§2 只列来源分类，消耗另设一类：`source_class` 加 `SINK`（共 13 值），加列 `sink_subclass text NULL CHECK IN ('SERVICE_FEE')`；约束 `wallet_entries_sink`：`SINK` 与子类非空互为充要，`SINK` 只能是 `DEBIT`（`NOT VALID`，只约束新行）。现有子类 `SERVICE_FEE`（NPC 服务费：区域传送费，以后的 NPC 服务费照用）。Go 侧 `wallet.SourceSink`、`wallet.SinkServiceFee`，`Posting.Validate` 同样校验。约束测试 `TestSinkEntryStoresSubclass`。
- NPC 商店（00034，P2-B10b，ISS-300① 总指挥 2026-12-14）：子类加 `NPC_SHOP`（商店购买扣款，不与 `SERVICE_FEE` 混用）；`wallet_entries_sink` 改为 `SINK` 只能是 `DEBIT` 或冲正（`reverses_entry_id` 非空）。误购撤销是原扣款的冲正：同一分类与子类（`SINK`/`NPC_SHOP`）的入账，`reverses_entry_id` 引用原分录（原分录的 `request_id` 即购买请求号），`request_id` 为撤销命令自己的请求号，不算新产出，不用 `STORE` 来源。Go 侧 `wallet.SinkNPCShop`；`ReverseIn` 要求 `SINK` 分录只能以 `SINK` 冲正、非 `SINK` 分录不能以 `SINK` 冲正，子类沿用原分录。约束测试 `TestShopSinkAndItsReversal`。
- 功法切换（00053，P2-A09）：子类加 `MANUAL_SWITCH`（功法切换费，06 §11），不与 `SERVICE_FEE`、`NPC_SHOP` 混用。Go 侧 `wallet.SinkManualSwitch`。
- NPC 出售（00037，P2-B11b，ISS-306① 总指挥 2026-12-14）：出售所得记来源分类 `VENDOR_SALE`（共 14 值），加列 `origin_source_class text NULL`（被卖实例原来的来源分类，非空串，不能是 `SINK`、`VENDOR_SALE`）；约束 `wallet_entries_vendor_sale`：`VENDOR_SALE` 与 `origin_source_class` 非空互为充要，`VENDOR_SALE` 只能是 `CREDIT` 或冲正（`NOT VALID`，只约束新行）。回购是出售入账的冲正：同一分类、同一原来源分类的扣款，`reverses_entry_id` 引用原入账。`wallet.entry.posted` 埋点带 `origin_source_class`。
- `leg` 约定：一笔业务对每个钱包一条腿，写成 `<角色或账号 ID>:<用途>`（如击杀结算给每个获得者一条 `char:<id>:kill`）。

### 8.9 `kill_settlements`（00013）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `death_event_id` | `text PRIMARY KEY` | **同一死亡事件只有一条结算**；也是结算事务的幂等键（P2-S04、P2-S05） |
| `map_id`、`monster_template_id`、`node` | | 来源地图、怪物、强度节点（10§13.3 `source`） |
| `seed_version` | `text NOT NULL` | 随机流种子版本 |
| `participants`、`qualification` | `jsonb NOT NULL` | 归属与贡献快照、资格 |
| `owner_kind` / `owner_character_id` / `owner_party_id` | `CHECK IN ('NONE','CHARACTER','PARTY')` 与形状一致 | 归属 |
| `plan_hash` | `text NOT NULL` | 结算计划哈希：重放带来的计划与已提交的不同即告警 |
| `config_hash` | `text NOT NULL` | |
| `killed_at` / `committed_at` | `timestamptz NOT NULL` | |

- 只追加（触发器）。逐次抽取的审计在 `kill_loot_audit`（§8.10.4）。

### 8.10 交 B 线落地的表（草案）

#### 8.10.1 `equipment_instances`（P2-B01）

装备专项§15.1 全量建，一行对应 `items` 中一行 `kind = 'EQUIPMENT'`。只存生成输入，不存算好的属性（`docs/architecture/combat-and-items.md`）。

| 列 | 类型与约束 |
|---|---|
| `item_id` | `bigint PRIMARY KEY REFERENCES items` |
| `item_level`、`node` | `smallint NOT NULL`，`>= 0` |
| `slot_id`、`quality_id`、`aptitude_band_id` | `text NOT NULL`（§15.1 `slot`、`grade`） |
| `aptitude_micro` | `bigint NOT NULL`，`> 0`（资质倍率百万分比） |
| `affixes` | `jsonb NOT NULL`（`[{affix_id, tier, value}]`，`value` 整数） |
| `base_share` | `bigint NOT NULL`（预算份额，整数定点，单位照 `rules/item`） |
| `set_id`、`unique_id` | `text NULL` |
| `enhance_level` | `smallint NOT NULL DEFAULT 0` |
| `enhance_batches` | `jsonb NOT NULL DEFAULT '[]'`（`[{material_id, qty, bound, spirit_stone}]`，整数） |
| `enhance_surplus` | `bigint NOT NULL DEFAULT 0` |
| `reforge_slot`、`reforge_count`、`reforge_pending` | `smallint NULL`、`smallint NOT NULL DEFAULT 0`、`jsonb NULL` |
| `progression_entitlement` | `boolean NOT NULL DEFAULT false`（进度授权标记，任务过渡装备用） |
| `original_owner_id` | `bigint NULL`（`current_owner` 就是 `items` 的所有者列，不重复存） |
| `lineage` | `jsonb NULL`（打造投入的三件实例 ID） |
| `vein_tax_right_ref` | `bigint NULL`（P6 起引用税权行） |
| `rule_version`、`seed_branch` | `text NOT NULL` |

落地（P2-B01，00014）与草案的差别：加列 `kind text NOT NULL DEFAULT 'EQUIPMENT' CHECK (kind = 'EQUIPMENT')`，组合外键 `(item_id, kind) → items (item_id, kind)`（为此 `items` 加唯一 `items_id_kind_uq`），堆叠批次在数据库层挂不上装备行，有装备行的实例也改不成堆叠；`affixes`、`enhance_batches`、`lineage` 约束为 JSON 数组；`reforge_slot`、`reforge_count`、`enhance_*` 非负，`original_owner_id`、`vein_tax_right_ref` 为正。约束测试 `TestEquipmentInstancesConstraints`。

00031（P2-B06，ISS-292 总指挥 2026-12-10）加列 `vendor_liability bigint NOT NULL DEFAULT 0 CHECK (vendor_liability >= 0)`：生成时算出的 NPC 出售负债（公式在 `rules`，世界随计划带来 `lootplan.Drop.VendorLiability`），击杀结算时写入；出售按存下的值结清、不重算。约束测试 `TestEquipmentVendorLiability`。`original_owner_id` 在第一个拾取者的拾取事务里写（ISS-289），只写空值。

#### 8.10.2 `item_events`（实例事件账本，P2-B01）

`event_id bigint PK`；`item_id REFERENCES items`；`event_type CHECK IN ('CREATED','MOVED','SPLIT','MERGED','MERGED_IN','BOUND','LOCKED','UNLOCKED','CONSUMED','DESTROYED')`；`from_location`、`to_location`（同 `items.location` 的 `CHECK`，`CREATED` 时 `from` 为空）；`from_container_id`、`to_container_id`、`from_slot`、`to_slot`、`from_ref_id`、`to_ref_id`；`amount_before`、`amount_after bigint`；`request_id text NOT NULL`；`root_event_id text NOT NULL`；`business_type`、`business_id text`；`config_hash text NOT NULL`；`created_at`。唯一 `(root_event_id, item_id, seq)`（`seq smallint`：同一根事件对同一实例的第几步）。只追加。

落地（P2-B01，00015）与草案的差别：加 `CHECK ((event_type = 'CREATED') = (from_location IS NULL))`、数量非负、`request_id`/`root_event_id`/`config_hash` 非空、`seq > 0`，索引 `(item_id, event_id)`；同一迁移给 `items` 加终态守卫触发器 `items_terminal_frozen`（`location IN ('CONSUMED','DESTROYED')` 的行任何 `UPDATE` 都返回 23001，§3 不变量 2）。约束测试 `TestItemEventsLedgerAndTerminalGuard`；从 P1 库前向执行 `TestMigrationsForwardFromP1`。00023（ISS-277①）给 `event_type` 加 `MERGED_IN`（并入）：新产出的数量并入已有活堆叠、不新建实例时（归营符补偿退还），那一堆记一行，没有来源实例，前后位置都是这一堆所在的格，数量从原数到并入后，根事件是产出事件（`compensation:<原 request_id>`）；原语 `instance.MergeIn`，提交后发 BUSINESS 事件 `asset.instance.merged_in`（ISS-278，source_type 由调用方给，退还为 `COMPENSATION`）。00026（ISS-275① 补充）加列 `reason text NULL CHECK (reason <> '')`：账本行的原因码，取 `instance.Op.Reason`；目前只有归营符退还写（`RefundReason` 去掉前缀的短名 `DEATH`、`LEFT_MAP`、`CAMP_UNAVAILABLE`、`RELOCATE_FAILED`，CREATED 与 MERGED_IN 两条路径都写），其余行为 NULL；约束测试 `TestItemEventsReason`。00036（ISS-305①）加部分索引 `item_events_starter_idx (business_id) WHERE business_type = 'STARTER_GRANT'`：临时出生装发放前按账本判断本角色是否已经发过（`business_id` = `starter:<character_id>:qr_e`，与 `request_id`、根事件相同），卖掉、分解后也不再补；约束测试 `TestStarterGrantSchema`。00058（ISS-407）给 `event_type` 加 `TEST_MARKED`：只记“这一行加上了测试标记”，前后位置都是实例当前所在、数量不变；目前只有 00058 的回填写（请求号、根事件、配置哈希 `migration:ISS-407`，业务类型 `MIGRATION`、业务号 `ISS-407`，`event_id` 取 Snowflake 格式、节点号 1023 留给迁移）；约束与回填测试 `TestISS407BackfillMarksTestAccountInstances`、`TestISS407TestMarkOnlyAdds`。事务内原语在 `server/internal/asset/instance`，它们读写的 `instance.Store` 由 `persist/itemdb` 在一个已开事务上实现（不开始、不提交）；对账查询 `itemdb.Store.Reconcile`（BASE-B01）。

#### 8.10.3 `ground_drops`（P2-B06）

`drop_id bigint PK`；`death_event_id text NOT NULL REFERENCES kill_settlements`；`draw_seq smallint NOT NULL`，唯一 `(death_event_id, draw_seq)`；`map_id text`、`pos_x_mm`、`pos_y_mm integer >= 0`；`state CHECK IN ('CREATED','PROTECTED','PUBLIC','PICKED','EXPIRED','CANCELLED')`（技术合同§5.1；`PLANNED` 只在内存，未提交不落库）；`owner_kind CHECK IN ('NONE','CHARACTER','PARTY')`、`owner_character_id`、`owner_party_id`（形状同 §8.9）；**`protected_until timestamptz NULL`**、**`expires_at timestamptz NOT NULL`**（绝对时刻，`GroundDrop.protected_until_unix_ms`、`expires_at_unix_ms`）；`high_value boolean NOT NULL`；`picked_by_character_id bigint NULL`、`picked_request_id text NULL`、`closed_at timestamptz NULL`；`state IN ('PICKED','EXPIRED')` 时 `closed_at` 必填，`PICKED` 时拾取者必填。实例落在 `items.location = 'GROUND'`、`location_ref_id = drop_id`。索引 `(map_id, state)`、`(expires_at) WHERE state IN ('PROTECTED','PUBLIC')`（到期扫描）。

落地（P2-B06，00027）与草案的差别：`draw_seq` 用 `integer`（`lootplan` 的序号是 int32，兽魂与材料序号段超出 smallint）；加列 `map_instance text NOT NULL`（循环重启按地图实例恢复，`LiveDrops`）、`item_id UNIQUE REFERENCES items`、`roll_kind CHECK IN ('EQUIPMENT','MATERIAL')`、`monster_entity_id bigint NOT NULL >= 0`（`GroundDrop` 要显示）、`created_at`；`owner_character_id`、`picked_by_character_id` 外键到 `characters`；加 CHECK：`PROTECTED` 必有 `protected_until`，`protected_until <= expires_at`，有保护期必有归属者，`PICKED` 时拾取者与请求号都必填；索引改为 `(map_instance) WHERE` 未终结、`(expires_at) WHERE` 未终结（含 `CREATED`）、`(death_event_id)`；触发器：终结行（`PICKED`、`EXPIRED`、`CANCELLED`）任何 `UPDATE` 返回 23001，未终结行只许改状态与关闭列，不许删除。约束测试 `TestGroundDropsConstraints`。读写在 `persist/lootdb`。

教学武器落地（ISS-331，总指挥 2026-12-25，00050）：加列 `source_kind text NOT NULL DEFAULT 'KILL' CHECK IN ('KILL','TUTORIAL')`、`entitlement_id bigint NULL REFERENCES reward_entitlements`；`death_event_id`、`draw_seq` 改可空。约束 `ground_drops_source_shape`：`KILL` 必有死亡事件与抽取序号、没有资格；`TUTORIAL` 没有死亡事件与序号，必有教学奖励资格，归属 `CHARACTER`，`protected_until = expires_at`（整个存续期只有本人能捡，从不转 `PUBLIC`）。`TUTORIAL` 行由 `TUTORIAL_GRANT`（带地图循环报来的玩家位置）在同一事务里与实例（`items.location = 'GROUND'`）一起写；到期不销毁，到期事务以本人名义提交一次 `PICKUP`（请求号 `tutorial-claim:<drop_id>`），进背包，背包满进奖励暂存（`GROUND → PENDING_CLAIM`，挂该资格），行照常写 `PICKED`。索引 `(owner_character_id) WHERE TUTORIAL 且未终结`（重连读本人的教学掉落）。守卫把两列列入不可改列。约束测试 `TestGroundDropsTutorialSource`。

#### 8.10.4 `kill_loot_audit`（P2-B06）

主键 `(death_event_id, draw_seq)`，`death_event_id REFERENCES kill_settlements`；`roll_kind CHECK IN ('EQUIPMENT','SOUL','MATERIAL','SPIRIT_STONE')`（兽魂序号本阶段占位）；`roll_path jsonb`、`filters jsonb`（10§13.3）；`result_item_id bigint NULL REFERENCES items`；`recipient_character_id bigint NULL`；`ground_drop_id bigint NULL`；`created_at`。只追加。

落地（P2-B06，00028）与草案的差别：`draw_seq integer > 0`；`recipient_character_id > 0`（不加外键：灵石抽取的接收者可以是已删角色的历史行）；`ground_drop_id` 外键到 `ground_drops`；`roll_path` 存整个 `rules/loot.Roll`，`filters` 存 `{eligible_rule, filtered_pool_hash}`。约束测试 `TestKillLootAuditConstraints`。

#### 8.10.5 `character_progress`（P2-B09）

`character_id bigint PK REFERENCES characters`；`realm_node smallint NOT NULL >= 1`；`cultivation bigint NOT NULL >= 0`（当前节点内修为）；`node_reached jsonb NOT NULL DEFAULT '[]'`（已到达节点，同一节点只到达一次）；`breakthrough_bonus_applied smallint[] NOT NULL DEFAULT '{}'`（已加过容量的突破，BASE-B12 只加一次）；`version bigint`；`updated_at`。

落地（P2-B06 提前落地，00029）：按草案；`realm_node` 默认 1，`node_reached` 约束为 JSON 数组。击杀结算第一次给某角色记修为时插入该行（`lootdb.AddCultivation` 先 upsert 再 `FOR UPDATE`），只累加 `cultivation`，不推进节点（归 P2-B09）。约束测试 `TestCultivationLedgerConstraints`。

#### 8.10.6 `cultivation_entries`（P2-B09）

`entry_id bigint PK`；`character_id REFERENCES characters`；`amount bigint > 0`（入账后的整数）；`base_amount bigint >= 0`；`multipliers jsonb NOT NULL`（各乘区，本阶段都是 1）；`budget_account text NULL`；`before`、`after bigint >= 0`；`node_before`、`node_after smallint`；`business_type`、`business_id`、`leg text NOT NULL`，**唯一 `(business_type, business_id, leg)`**（与钱包同规则，击杀结算 `leg = char:<id>:kill`）；`source_class`（12 值）；`request_id`、`root_event_id`、`config_hash`；`created_at`。只追加。

落地（P2-B06 提前落地，00030）与草案的差别：`multipliers` 约束为 JSON 对象，`node_before`、`node_after >= 1`；加索引 `(character_id, entry_id)`。击杀结算的修为分录 `business_type = 'KILL_SETTLEMENT'`、`business_id` = 死亡事件 ID、`source_class = 'NATURAL'`、根事件 `drop:<死亡事件>`。约束测试 `TestCultivationLedgerConstraints`。

突破扣减（P2-B09b，00038；ISS-308②，总指挥 2026-12-15）：突破在命令事务里写一条负数分录，`amount = −边界节点需求`、`base_amount = 0`、`multipliers = {}`、`before` = 突破前节点内修为、`after = before + amount`、`node_before`/`node_after` 为突破前后节点、`business_type = 'BREAKTHROUGH'`、`business_id` = 突破命令的 `request_id`、`leg = char:<id>:breakthrough`、`source_class = 'SINK'`、根事件为命令自己的根事件。`amount` 约束改为 `<> 0`；约束 `cultivation_entries_spend`：负数与 `SINK` 互为充要，负数只许 `BREAKTHROUGH`、`base_amount = 0` 且前后值相符。对账口径：全部分录之和 = 已过小节点需求之和 + 当前节点内修为（小节点按门槛推进不扣减，大境界边界的需求由突破分录扣掉）；边界与最后节点封顶时被截掉的修为没有分录（见 P2-B09b 遗留）。约束测试 `TestCultivationSpendConstraints`。

实际到账与应得量（P2-B09c，00042；ISS-308 追加裁决，总指挥 2026-12-15）：入账分录的 `amount` 只记实际到账的量，边界节点、最后节点封顶截掉的部分不算；新列 `offered_amount bigint NOT NULL` 记封顶前本来应得的量（主表产出预算与封顶浪费统计用：`offered_amount − amount` 就是截掉的量）。约束 `cultivation_entries_offered`：入账分录（`amount >= 0`）`offered_amount > 0` 且 `>= amount`，整笔被截掉时 `amount = 0`；扣减分录（负数）不经封顶，`offered_amount = amount`，所以全表 `sum(offered_amount − amount)` 就是封顶浪费。原 `amount <> 0` 约束去掉（由前一条保证），`cultivation_entries_spend` 同步放开入账为 0，其余不变。入账不新增分录类型。门槛重结算（总指挥 2026-12-15 a)）：门槛调低后重结算（`domain/realm.Reader` 读进度时、突破命令结算当前进度时）若落在边界或最后节点被截，差额写一条负数分录：`source_class = 'ADJUST'`、`business_type = 'THRESHOLD_RESETTLE'`、`business_id`/`request_id` 为重结算键 `resettle:<角色>:<版本>` 或突破命令的请求号、`leg = char:<id>:resettle`、`base_amount = 0`、`offered_amount = amount`，`node_before = node_after` = 结算后的节点，`before` 为截前值、`after = before + amount`。约束 `cultivation_entries_spend` 改为：负数与 `SINK`、`ADJUST` 互为充要，`SINK` 只属于 `BREAKTHROUGH`，`ADJUST` 只属于 `THRESHOLD_RESETTLE`，负数分录 `base_amount = 0` 且前后值相符；来源分类加 `ADJUST`。历史行（总指挥 2026-12-15 b)）：加列 `legacy boolean NOT NULL DEFAULT false`，00042 之前写入的行回填 `legacy = true`、`offered_amount = amount`，`amount` 不改写（迁移里临时停用只追加触发器、只写新列，之后表仍是只追加）；新写入的行都不是 legacy。对账入口 `domain/realm.Rules.Reconcile`（`progressdb.LedgerOf` 加 `rules/realm.Held`）：有 legacy 行的角色标为 legacy、不参与恒等式校验。**正式环境不会有这批数据**：legacy 行只存在于 00042 之前的开发与测试库。对账恒等式“全部分录之和 = 已过小节点需求之和 + 当前节点内修为”（按当前门槛）从此对封顶和门槛重结算也成立，连库测试 `domain/realm` 的 `TestCultivationLedgerReconciles`（不封顶、边界封顶、整笔封顶、各次突破前后、最后节点封顶）、`TestReaderResettleAdjustReconciles`、`TestBreakthroughResettleAdjustReconciles`、`TestReconcileSkipsLegacy`；约束测试 `TestCultivationOfferedConstraints`、`TestCultivationAdjustConstraints`，回填测试 `TestCultivationOfferedBackfill`。限制：调低的是已经走过的小节点门槛时，恒等式按新门槛算会对不上（那部分修为早已用掉，重结算不改它），这种配置改动不在本裁决范围内。

#### 8.10.7 `character_skill_loadouts`（B 线代 P2-A09）

`character_id bigint PK REFERENCES characters`；`active_manual_id text NOT NULL`；`loadout jsonb NOT NULL`（槽位 → 技能 ID）；`free_switch_used boolean NOT NULL DEFAULT false`（第一次切换免费）；`version bigint`；`updated_at`。切换扣灵石时与 `wallet_entries` 同一事务。

落地（P2-A09，00053）与草案的差别：`manual_id text NOT NULL`（非空串）代替 `active_manual_id`；技能栏是 `skill_bar text[] NOT NULL`（按槽位顺序，空槽为空串，末尾空槽不存；一维、不含 NULL，约束 `character_skill_loadouts_bar_ck`），不用 jsonb；切换记录按 06 §11 拆成三列：`trial_used boolean`（首次试修已用）、`free_switch_realm text NOT NULL DEFAULT ''`（已用掉“突破后第一次免费”的大境界，空串为没有）、`switch_cooldown_until timestamptz NULL`（冷却到期的绝对时刻，从未切换为空）；`version >= 1`。没有行等于门派第一条功法（`class/classes.manual_ids` 第一项）、技能栏从未设置、从未切换。守卫触发器 `shj_character_skill_loadouts_guard`：不许删除、角色不许改、每次更新 `version` 上升（`restrict_violation`）。槽数、解锁与跨功法规则由服务端按配置校验（`rules/skill.ValidateSlots`），不进 `CHECK`。资产命令 `SKILL_LOADOUT_SET` 只写本表；`MANUAL_SWITCH` 在同一事务里写本表与扣费分录（`SINK` / `MANUAL_SWITCH`，`leg = char:<id>:manual_switch`，免费切换不写分录）。SQL 在 `persist/loadoutdb`，命令在 `domain/loadout`；约束测试 `TestCharacterSkillLoadoutsSchemaConstraints`。

#### 8.10.8 `shop_orders`（P2-B10）

`order_id bigint PK`；`character_id REFERENCES characters`；`request_id text NOT NULL`，**唯一 `(character_id, request_id)`**；`shop_id`、`offer_id text`、`offer_version bigint`；`unit_price`、`quantity`、`total_price bigint > 0`，`total_price = unit_price * quantity`；`currency_id text`；`state CHECK IN ('COMPLETED','UNDONE')`；**`undo_until timestamptz NOT NULL`**（误购撤销截止，绝对时刻，`ShopPurchaseRecord.undo_until_unix_ms`）；`undo_request_id text NULL`（唯一，撤销只一次）；`item_ids bigint[]`；`committed_at`。

落地（P2-B10，00032）与草案的差别：单价、总价 `>= 0`（`npc/offers.base_price` 最小 0；0 价不写钱包分录）；加 `item_amounts bigint[]`（交付时各实例数量，与 `item_ids` 等长，撤销时核对未使用、未拆分）、`merged boolean`（并入已有堆叠的订单不支持快捷撤销，此时 `item_ids` 为空）、`wallet_entry_id`（撤销冲正的原分录，0 价为空）、`period_start`（计数所在周期，撤销退回同一周期）、`undone_at`；唯一 `(character_id, undo_request_id)`；`UNDONE` 与撤销请求号、撤销时刻互为充要；守卫触发器：`UNDONE` 的行不再改，`COMPLETED` 只能改撤销三列，任何行不删（23001）；索引 `(character_id, undo_until) WHERE state = 'COMPLETED'`（视图的近期购买）。根事件：交付的实例与扣款分录为 `shop:<order_id>`，撤销的销毁与冲正为撤销命令自己的根事件。约束测试 `TestShopOrdersConstraints`；SQL 在 `persist/shopdb`。

#### 8.10.9 `shop_purchase_counters`（P2-B10）

主键 `(scope, owner_id, offer_id, period_start)`，`scope CHECK IN ('CHARACTER','ACCOUNT')`（`LimitScope`）；`purchased bigint NOT NULL >= 0`；**`reset_at timestamptz NOT NULL`**（下一次重置的绝对时刻，业务日 05:00）；`version bigint`。限购上限从配置读，不进 `CHECK`。与到账同一事务。

落地（P2-B10，00033）与草案的差别：`scope` 加 `STOCK`（全服按商品计的库存，`owner_id` 固定 0，`(scope = 'STOCK') = (owner_id = 0)`）；`reset_at` 可空（永久限购或永久库存不重置），非空时须晚于 `period_start`；加 `updated_at`。周期起点：业务日 05:00（`BUSINESS_DAY`）、周一 05:00（`BUSINESS_WEEK`）、不重置为 Unix 0；时区取 `platform/clock.DefaultZone`。跨重置点自然落到新行，维护跨越重置点也只重置一次。行在购买事务里 `INSERT … ON CONFLICT DO NOTHING` 后 `FOR UPDATE` 加锁。约束测试 `TestShopCountersConstraints`。

#### 8.10.10 `buyback_entries`（P2-B11）

`buyback_entry_id bigint PK`；`character_id REFERENCES characters`；`item_id bigint NOT NULL REFERENCES items`；`fifo_seq bigint NOT NULL`，唯一 `(character_id, fifo_seq)`（DEC-2026-155：超上限按先进先出挤掉最早的）；`state CHECK IN ('BUYBACK_AVAILABLE','BOUGHT_BACK','EXPIRED_SALVAGED')`（`SOLD_TO_NPC` 只是出售事务内的瞬间态）；`close_reason CHECK IN ('BOUGHT_BACK','EXPIRED','EVICTED') NULL`；`price bigint > 0`、`currency_id`；`sale_request_id text NOT NULL`，唯一 `(character_id, sale_request_id, item_id)`（同一出售重试只一条回购）；`sold_at`；**`expires_at timestamptz NOT NULL`**（出售提交时刻 + 24 小时，绝对时刻）；`closed_at NULL`。部分唯一 `(item_id) WHERE state = 'BUYBACK_AVAILABLE'`。实例在 `items.location = 'NPC_BUYBACK_ESCROW'`、`location_ref_id = buyback_entry_id`。上限（30）从配置读。

落地（00035，P2-B11）与草案的差别：`price >= 0`（教学装出售价值为 0，0 价条目不写钱包分录、可 0 价回购）；加 `liability_settled`（出售结清的装备出售负债）、`sale_wallet_entry_id`（出售入账分录，回购时冲正它；`price = 0` 时为空，其余必填）、`buyback_request_id`（BOUGHT_BACK 时必填）；守卫触发器：终态行不再改，`BUYBACK_AVAILABLE` 只改状态与关闭列，任何行不删除。SQL 在 `persist/buybackdb`。

#### 8.10.11 `landmark_discoveries`（P2-B12）

主键 `(character_id, landmark_id)`（重复激活不重复写）；`discovered_at`；`request_id`、`root_event_id`。

落地（P2-A15 他方请求，00021）与草案的差别见 §8.14。

#### 8.10.12 `quest_instances`（P2-B13）

`quest_instance_id bigint PK`；`character_id REFERENCES characters`；`quest_id text`；`state CHECK IN ('HIDDEN','TRIGGERABLE','AVAILABLE','ACTIVE','COMPLETABLE','REWARDING','COMPLETED','FAILED','TERMINATED','ABANDONED','MIGRATION_REQUIRED','CLOSED_COMPENSATED')`（技术合同§10）；`quest_version`、`objective_version`、`reward_version text NOT NULL`（接取时固化）；`attempt smallint NOT NULL`；**部分唯一 `(character_id, quest_id) WHERE state IN ('ACTIVE','COMPLETABLE','REWARDING','MIGRATION_REQUIRED')`**（同一任务同一角色只有一个进行中的实例）；唯一 `(character_id, quest_id, attempt)`；`accepted_at`、`completed_at`；`version bigint`。

#### 8.10.13 `quest_objective_progress`、`quest_progress_events`（P2-B13）

`quest_objective_progress`：主键 `(quest_instance_id, objective_id)`；`progress bigint >= 0`；`target bigint > 0`；`version`。`quest_progress_events`：**主键 `(root_event_id, objective_id, quest_instance_id)`**（同一根事件对同一目标最多计一次）；`delta bigint > 0`；`created_at`。只追加。

落地（P2-B13，00040、00041）与草案的差别：

- `quest_instances` 另存 `quest_type`、`title_key`（接取时的任务类型与名称文案键，玩家看到的始终是接取时那一版）、`reward_bundle_id`（可空）、`accept_request_id`、`completable_at`、`closed_at`、`updated_at`。约束：`state = 'COMPLETED'` 当且仅当 `completed_at` 非空；`ABANDONED`、`FAILED`、`TERMINATED`、`CLOSED_COMPENSATED` 当且仅当 `closed_at` 非空。部分唯一索引名 `quest_instances_live_uq`，唯一 `(character_id, quest_id, attempt)` 名 `quest_instances_attempt_uq`。
- 守卫触发器 `shj_quest_instances_guard`：不许删除；`COMPLETED`、`TERMINATED`、`ABANDONED`、`CLOSED_COMPENSATED` 行冻结；固化列（版本、类型、文案键、奖励包、轮次、接取请求、接取时间）不许改；每次更新 `version` 必须上升。违反一律 `restrict_violation`。
- `quest_objective_progress` 另存接取时固化的 `event_type`（十种目标类型）、`spec jsonb`（目标过滤条件，按类型只含允许字段）、`sort_order >= 1`、`desc_key`，以及 `choice_option_id`（只有 `CHOICE` 可非空）、`updated_at`；约束 `progress <= target`。守卫触发器不许删除、不许改固化列、进度不许下降。
- `quest_progress_events` 另存 `progress_before`、`progress_after`（`= before + delta`）、`request_id`；外键 `(quest_instance_id, objective_id)` 指向 `quest_objective_progress`；只追加（`shj_reject_change`）。

#### 8.10.14 `reward_entitlements`（P2-B14）

`entitlement_id bigint PK`；`character_id REFERENCES characters`；`source_type text`、`source_id text`、`reward_key text`，**唯一 `(character_id, source_type, source_id, reward_key)`**（同一任务实例同一奖励只一份资格）；`state CHECK IN ('CREATED','CONSUMED','AWAITING_SYSTEM')`（本命魂、图鉴、外观等系统未上线的记 `AWAITING_SYSTEM`）；`payload jsonb`；`consumed_request_id text NULL`；`created_at`、`consumed_at`。

#### 8.10.15 `pending_claims`（P2-B14）

`pending_claim_id bigint PK`；`character_id REFERENCES characters`；`entitlement_id bigint NULL REFERENCES reward_entitlements`；`seq bigint NOT NULL`，唯一 `(character_id, seq)`（满额时按先后补入）；`state CHECK IN ('DELIVERING','AVAILABLE','CLAIMED','EXPIRED_TO_MAIL')`；`currency_id text NULL`、`currency_amount bigint NULL >= 0`；`source_name_key text`；**`expires_at timestamptz NULL`**（绝对时刻；P2 不过期为空，P5 起按 `market_rules.pending_claim_ttl`）；`claimed_request_id text NULL`；`created_at`、`claimed_at`。条目里的实例在 `items.location = 'PENDING_CLAIM'`、`location_ref_id = pending_claim_id`。

落地（P2-B14，00043，两表合一个迁移）与草案的差别：

- `reward_entitlements` 另存 `settlement_event_id`（结算事件，任务奖励为 `reward:quest:<任务实例>`，发放产生的实例、钱包与修为分录都以它为根事件，重试不变）、章节材料额度 `material_chapter`（可空）、`material_credit_milli`、`material_granted`（本条计入的千分之一份额度与本条实际发出的整数份；同角色同章节累计，整数部分到账、余数带到下一条，25§1）、`version`、`updated_at`。唯一约束名 `reward_entitlements_source_uq`；`state = 'CONSUMED'` 当且仅当 `consumed_at`、`consumed_request_id` 都非空；没有章节时额度与份数为 0。任务奖励的 `source_type = 'QUEST'`、`source_id` = 任务实例 ID、`reward_key` = 奖励包 ID；待上线系统的奖励各一行 `AWAITING_SYSTEM`，`reward_key` = `<奖励包>/<种类>:<引用>`。
- 守卫触发器 `shj_reward_entitlements_guard`：不许删除；`CONSUMED` 行冻结；来源、奖励键、结算事件不许改；每次更新 `version` 上升。违反一律 `restrict_violation`。
- `pending_claims` 另存 `grants jsonb`（条目内容清单，数组）、`version`、`updated_at`；`currency_id` 与 `currency_amount` 同空或同非空（本阶段货币不进暂存，始终为空）；`state = 'CLAIMED'` 当且仅当 `claimed_at`、`claimed_request_id` 都非空。索引 `pending_claims_open_idx`（未领取条目按序）。
- 守卫触发器 `shj_pending_claims_guard`：不许删除；`CLAIMED`、`EXPIRED_TO_MAIL` 冻结；只许 `DELIVERING → AVAILABLE`、`AVAILABLE → CLAIMED | EXPIRED_TO_MAIL`、`DELIVERING → EXPIRED_TO_MAIL`；身份列不许改；`version` 上升。
- 容量 50 条（`ACCOUNT-INVENTORY-RULES-V1/reward_stash.capacity_count`，15§9.1）按 `AVAILABLE` 条数算；满额或已有排队时新条目为 `DELIVERING`，领取后按 `seq` 先后补入。
- 同一迁移给 `quest_instances`（§8.10.12）加 `reward_snapshot jsonb`（总指挥 2026-12-15 方案 b）：接取时固化的奖励包快照，只存发放的生成输入（模板、数量、去向、修为与灵石数额、章节材料额度与材料、教学装备生成参数、待系统奖励），不存算好的属性；提交按快照发放，快照里的模板已下线时该项改发当前版本同位置的对应项并写审计 `quest.reward.version_fallback`。约束 `quest_instances_reward_snapshot_ck`：落行状态（`ACTIVE` 及以后）快照非空且是 JSON 对象（没有奖励包为 `{}`）；守卫 `shj_quest_instances_guard` 换成把快照列入固化列的版本。迁移前已有的行补 `{}`（加列默认值，不触发守卫，随后去掉默认值），有奖励包的这类行提交时整包按当前版本发并写同一审计。

#### 8.10.16 `tutorial_progress`（P2-B15）

主键 `(account_id, tutorial_id)`（教学完成标记按账号，删除角色不重置）；`state CHECK IN ('ACTIVE','COMPLETED','SKIPPED')`；`step smallint >= 0`；`grant_request_id text NULL`（跳过发放只一次）；`updated_at`。

落地（P2-B15，00046）与草案的差别：

- 主键改为 `(character_id, tutorial_id)`、`account_id` 为普通列：当前步骤是角色的（同账号两个角色各走各的教学），账号级“完成过”由部分索引 `tutorial_progress_account_done_idx (account_id, tutorial_id) WHERE completed_at IS NOT NULL` 查出。行不删除（`ON DELETE RESTRICT` 加守卫），删除、恢复、永久删除角色都不重置完成标记。
- `step >= 1`（配置的 `order`）；另存 `attempt`（重看加一）、`replay`、`step_started_at`（本步开始，断线重连回到本步）、`started_at`、`completed_at`、`skipped_at`（第一次完成、跳过，写入后不改，重看结束回到原结果）、`finished_at`（`state = 'ACTIVE'` 当且仅当为空）、`last_request_id`/`last_kind`（单项跳过与重看的幂等：同一请求号回原回执）、`version`。
- `grant_request_id`：教学第三步交付门派武器或一键跳过发放的资产命令请求号，一个角色只有一次。
- 守卫 `shj_tutorial_progress_guard`：不许删除；身份列与开始时刻不许改；`completed_at`、`skipped_at`、`grant_request_id` 一旦非空不许改；`version` 上升。SQL 在 `persist/tutorialdb`。
- 回填：迁移时每个现存角色补一行 `tut_forced` 已完成（迁移时刻），这些角色不再进强制教学，其账号之后新建的角色可一键跳过；不发放任何物品。

#### 8.10.17 角色生命周期（P2-B16）

已落地（00039）。`characters` 已有 `lifecycle`、`delete_requested_at`、`purge_at`（§5.4），不加列：回收期中的角色仍占原槽位（DEC-2026-159⑦），恢复就是回到这一槽，所以草案里的 `deleted_slot`、`restored_at` 不需要（恢复时刻记在 `character_deletions.resolved_at`）。占槽唯一索引 `characters_active_slot_uq` 换成 `characters_held_slot_uq (account_id, slot) WHERE lifecycle IN ('ACTIVE','PENDING_DELETE')`，回收期内该槽不能新建角色；永久删除（`PURGED`）后槽位释放。

新表 `character_deletions`：`deletion_id bigint PK`、`account_id`、`character_id`、`request_id`（唯一 `(account_id, request_id)`）、`requested_at`、**`purge_at timestamptz NOT NULL`**（回收期结束的绝对时刻，`> requested_at`）、`outcome CHECK IN ('PENDING','RESTORED','PURGED')`、`restore_request_id`（只有 `RESTORED` 有，部分唯一 `(account_id, restore_request_id)`）、`resolved_at`（只有 `PENDING` 为空）。每个角色同时最多一行 `PENDING`（部分唯一）。“30 日内最多 3 次”按 `(account_id, requested_at)` 计数，计数在锁住 `accounts` 行后做。永久删除由清理任务（`account.Service.RunPurge`，节奏取 `account/deletion` 的 `purge_sweep_ms`、`purge_batch_count`，占位）在 `purge_at` 到达后执行：`characters.lifecycle = 'PURGED'`，`character_names.release_at = purge_at 后的执行时刻 + name_retention_d`；角色行、实例、账本、请求结果一律保留，按 ID 可查。`release_at` 到期后清理任务删除名称行，名字可再用。

#### 8.10.18 设置与快捷栏（P2-B16）

已落地（00039）。整体乐观版本单独一张头表 `account_settings`：主键 `account_id`、`version bigint > 0`（`SettingsView.version`，从未写过为 0，即没有行）、`schema_version integer > 0`、`updated_at`。`settings`：主键 `(account_id, key)`（外键到 `account_settings`；只存账号同步类，设备类不上传）、`key` 形如 `^[a-z][a-z0-9_.-]*$`、`value jsonb` 只能是布尔、数字、字符串标量、`schema_version`、`updated_at`。只存写过的键；视图按 `data/config/ux/settings` 的登记顺序列出全部账号项，没存的补默认值（DEC-2026-164）。`schema_version` 低于当前结构版本的行读时迁移、下次写时整份改写为当前版本（`domain/settings` 的 `Migrations`）。

`character_hotbars`（总指挥 2026-12-15 合同变更）：主键 `character_id`、`version bigint > 0`（`HotbarView.version`）、`schema_version integer > 0`、`slots jsonb` 数组（`{bar, slot, skill_id | item_template_id}`，只列有内容的格子）、`updated_at`。栏数、每栏格数、ID 合法性由服务端按 `ux/hotbar`、`skill/skills`、`item/item_templates` 校验，不写进 CHECK。

#### 8.10.19 `quest_pins`（P2-B13c）

已落地（00047，总指挥 2026-12-25 合同变更，无草案）。任务手动置顶顺序，一个角色一行：主键 `character_id`（外键到 `characters`，`ON DELETE RESTRICT`）；`quest_instance_ids bigint[] NOT NULL`（按玩家顺序的任务实例 ID；约束 `quest_pins_ids_ck`：一维、无空值、无重复，重复判定用 `shj_int8_array_distinct`；空数组即没有手动置顶）；`version bigint >= 1`（计入任务日志版本 `questdb.LogVersion`）；`updated_at`。条数上限（`QUEST-LIMITS-V1 hud_pin_max`）与“只能是本角色进行中、占任务栏的任务”由 `domain/quest` 校验，不写进 CHECK。完成或放弃的实例读时略过，下次设置时随整份替换去掉。守卫 `shj_quest_pins_guard`：不许删除、角色不许改、每次更新 `version` 上升，违反一律 `restrict_violation`。SQL 在 `persist/questdb`（`Pins`、`SetPins`）。

### 8.11 唯一约束汇总

| 规则 | 约束 | 已落地 |
|---|---|---|
| 实例只有一个当前位置 | `items` 主键 + `items_one_location` 等 CHECK + 组合外键（§8.6） | 是（00010） |
| 一格一件 | `items (container_id, slot)`、`(container_id, equip_slot)` | 是 |
| 一件地面掉落、一条回购各一个实例 | `items (location, location_ref_id) WHERE location IN ('GROUND','NPC_BUYBACK_ESCROW')` | 是 |
| 余额不为负 | `wallets.balance >= 0`、分录 `balance_before/after >= 0` | 是（00011、00012） |
| 同一业务同一腿一条分录 | `wallet_entries (business_type, business_id, leg)`；`cultivation_entries` 同规则 | 是（00012、00030） |
| 同一 `request_id` 一条结果 | `asset_requests (character_id, request_id, sub_key)`；账号级 `account_asset_requests (account_id, request_id, sub_key)` | 是（00008、00016） |
| 补偿分录带工单与审计 | `wallet_entries_compensation_audit` | 是（00017） |
| 消耗分录只扣款（或冲正原消耗）、带去向子类 | `wallet_entries_sink` | 是（00025、00034） |
| 同一死亡事件一条结算 | `kill_settlements (death_event_id)` | 是（00013） |
| 每个所有者每种容器、每个币种一个 | `containers`、`wallets` 的部分唯一索引 | 是 |
| 一次死亡的一次抽取一条审计、一件掉落 | `kill_loot_audit (death_event_id, draw_seq)`、`ground_drops (death_event_id, draw_seq)` | 是（00028、00027） |
| 出售所得带原来源分类、只入账或冲正 | `wallet_entries_vendor_sale` | 是（00037） |
| 突破扣减修为是负数分录、只属于 `BREAKTHROUGH`、前后值相符 | `cultivation_entries_spend` | 是（00038） |
| 入账分录只记实际到账、应得量不小于到账量；负数分录应得量即本身 | `cultivation_entries_offered` | 是（00042） |
| 门槛重结算的截断是负数 `ADJUST` 分录、只属于 `THRESHOLD_RESETTLE`、前后值相符 | `cultivation_entries_spend` | 是（00042） |
| 同一任务一个进行中实例 | `quest_instances` 部分唯一 `quest_instances_live_uq` | 是（00040） |
| 同一根事件对同一目标计一次 | `quest_progress_events` 主键 | 是（00041） |
| 同一奖励一份资格 | `reward_entitlements (character_id, source_type, source_id, reward_key)` | 是（00043） |
| 一个角色一份任务置顶顺序，顺序里同一实例只出现一次 | `quest_pins` 主键、`quest_pins_ids_ck` | 是（00047） |
| 一个角色一条教学一行；教学交付只一次 | `tutorial_progress` 主键 `(character_id, tutorial_id)`；`grant_request_id` 写入后守卫不许改 | 是（00046） |
| 回收期中的角色占原槽位 | `characters_held_slot_uq (account_id, slot) WHERE lifecycle IN ('ACTIVE','PENDING_DELETE')` | 是（00039） |
| 一个角色一条进行中的删除；一次删除、一次恢复各一个请求 | `character_deletions_pending_uq`、`(account_id, request_id)`、`character_deletions_restore_uq` | 是（00039） |
| 一个账号一个设置头、一键一行；一个角色一份快捷栏 | `account_settings` 主键、`settings (account_id, key)`、`character_hotbars` 主键 | 是（00039） |
| 同一出售一条回购 | `buyback_entries (character_id, sale_request_id, item_id)` | 00035 |
| 界碑只发现一次；同一请求只对应一个界碑 | `landmark_discoveries` 主键、`(character_id, request_id)` | 是（00021） |
| 同一位置类事务一条记录；一图只首次到达一次 | `character_relocations (character_id, request_id)`、`character_map_arrivals (character_id, map_id)` | 是（00020） |

### 8.12 绝对到期时间戳列

| 表.列 | 含义 |
|---|---|
| `asset_requests.retain_until`、`account_asset_requests.retain_until` | 结果保留截止 |
| `items.expires_at` | 有时限物品到期 |
| `ground_drops.protected_until` / `ground_drops.expires_at` | 归属保护到期 / 地面总到期 |
| `shop_orders.undo_until` | 误购撤销截止 |
| `shop_purchase_counters.reset_at` | 限购下一次重置（业务日 05:00） |
| `buyback_entries.expires_at` | 回购到期（出售提交 + 24 小时） |
| `pending_claims.expires_at` | 待领取到期（P2 为空） |
| `character_deletions.purge_at`、`characters.purge_at` | 回收期结束 |
| `character_names.release_at`、`accounts.restriction_expire_at`、`accounts.deletion_expire_at`、`character_world_state.cooldowns` 的值 | P1 已有（§5） |
| `character_world_state.statuses`、`character_world_state.shields` 里的 `ExpiresUnixMs`（及 `Dot.ExpiresAt`） | 状态、持续伤害、护盾到期（00019，绝对 Unix 毫秒） |

`created_at`、`committed_at`、`killed_at` 等是审计时刻，不是到期时间。

### 8.13 位置类事务（00020，P2-S04）

实现 `world/port.Relocator`（P2-A14 他方请求），代码 `persist/relocdb`，在 `cmd/shj-gameserver` 装配进 `world.Deps.Relocator`。世界在地图循环外、带超时上下文调用，提交成功后才执行交接。

`character_relocations`：主键 `(character_id, request_id)` 即幂等键；`reason CHECK IN ('TELEPORT','REGION_EXIT','RECALL','RESPAWN','GM')`（`MapTransferReason` 去前缀）；`from_map_id`、`to_map_id`、`portal_id`（区域出口的 `world/portals` 行，其余为空串）、`pos_x_mm`/`pos_y_mm`（落点）、`first_arrival`、`committed_at`。只追加。`character_map_arrivals`：主键 `(character_id, map_id)`，`first_arrived_at`、`request_id`（首次到达的那次事务）。只追加。两表暂不设保留期，量大时另开迁移加清理。

一次 `Relocate` 一个事务，顺序：

1. 锁角色行（`characters … FOR UPDATE`）：同一角色同一时间只有一个位置事务，同一请求的并发重放排在首个之后。角色不存在回 `CHARACTER_NOT_FOUND`。
2. 已有 `(character_id, request_id)` 行：内容（原因、源图、目的图、出口、落点、`compensation`）相同则返回该行的 `first_arrival`，不再写任何东西；内容不同回 `REQUEST_ID_REUSED`。该行是作废记录（`voided`）时也回 `REQUEST_ID_REUSED`（最贴切的现有码：请求号已被别的记录占用，重发永远不会成功；世界按被拒处理，不移动角色）。
3. 扣费钩子 `relocdb.Fees`（`relocdb.Chargeable`：只对 `TELEPORT` 且不是补偿的事务调用；回城、复活、区域出口、GM、补偿都不收费，`reason` 列即来源，24§6.1）：拒绝即整个事务回滚。生产不装钩子：区域传送是 TELEPORT 资产命令（`domain/transport`），在资产事务里扣费并经 `relocdb.RelocateIn` 写位置（同一套第 1、2、4–6 步）。
3a. 补偿事务（`port.Relocation.Compensation`，ISS-273③，00024 加列）：原请求号 = 补偿请求号去掉 `:rollback`（`relocdb.OriginalRequestID`，A 线派生规则）。原请求号还没有记录时，在同一事务里给它插一行作废记录（`voided = true`，源图与目的图取补偿的对调，落点 0，`first_arrival = false`），防止仍在路上的正向事务在补偿之后提交、把位置又写成目的图；原请求已有记录则不动。
4. 源图与目的图记为已到达（`ON CONFLICT DO NOTHING`），目的图这一条是否新插入即 `FirstArrival`。源图一并记，是因为出生图从不经位置事务。
5. 改 `character_world_state` 的 `map_id` 与落点；`snapshot_at`、HP、MP、冷却、状态不动。没有行（进入世界后还没有快照）时不建行，交接后世界的存档建行。
6. 插入 `character_relocations` 行。

与世界存档的先后（ISS-273③ 待设计裁决，现按最保守的口径）：位置事务只改地图与落点、不推进 `snapshot_at`，世界存档仍是最后写入者。交接成功时世界随后的存档（快照时刻更新）覆盖整行，与事务一致；事务提交后角色死亡或加入目的图失败被放回源图时，世界下一次存档把源图写回。两次写之间崩溃，库里是目的图落点，等于“事务已提交、交接未执行”，重登进目的图。事务前取样、事务后才写到的旧周期快照可能把地图暂时写回源图，下一次存档纠正；这段时间崩溃回退到源图，属于“崩溃回退到最近快照”。

### 8.14 界碑激活（00021，P2-A15 他方请求）

实现 `world/port.WaystoneActivator`，代码 `persist/landmarkdb`，在 `cmd/shj-gameserver` 装配进 `world.Deps.Waystones`。世界按 `waystone:<角色>:<landmark_id>` 构造请求 ID（同一角色同一界碑永远同一请求），在地图循环外带超时调用；失败时世界只记日志，下次走进去重试。

`landmark_discoveries`：主键 `(character_id, landmark_id)`；唯一 `(character_id, request_id)`；`map_id`、`discovered_at`（`platform/clock`）、`request_id`、`root_event_id`。只追加。与草案 §8.10.11 的差别：加列 `map_id`（激活时所在地图，审计用）与唯一 `(character_id, request_id)`；界碑激活不由别的事件引起，`root_event_id` 写本次的 `request_id`。

一次 `ActivateWaystone` 一个事务：

1. 已有 `(character_id, request_id)` 行：界碑相同则返回首次结果（`FirstActivation = true`），不再写；界碑不同回 `REQUEST_ID_REUSED`。
2. 插入 `(character_id, landmark_id)`，`ON CONFLICT DO NOTHING`：新插入即 `FirstActivation`；冲突时再读一次第 1 步（并发重放的胜者已提交，返回它的结果），仍没有本请求的行（界碑由别的请求激活过）则 `FirstActivation = false`、不写。角色不存在回 `CHARACTER_NOT_FOUND`。

领域事件：`06_data/03` 没有界碑激活事件，`telemetry/events.yaml` 也未登记，本实现不发事件；口径定下后在提交之后发。传送扣费（P2-B12）读本表判定 `TELEPORT_NOT_DISCOVERED`（`landmarkdb.IsActivated`，在资产事务里读），目的地列表读角色的全部已激活界碑（`landmarkdb.Activated`）。

教学跳过补发（P2-D05，总指挥 2026-12-30）：一键跳过强制教学（TUTORIAL_SKIP）在同一个事务里经 `landmarkdb.GrantWaystone` 写入该教学 ENTER_RADIUS 步骤指向的界碑激活（现为青丘驿界碑 `lm_qh_waystone`），请求 ID `tutorial-skip-waystone:<角色>:<landmark_id>`，根事件为跳过命令的请求号；已有激活保留原行（ON CONFLICT DO NOTHING）。

普通地标发现（00048，P2-S07e，ISS-333②）：同一张表、同一个事务也记普通地标（`world/landmarks` 里 `is_waystone: false`、地图标记启用的地标）的发现。世界按 `landmark:<角色>:<landmark_id>` 构造请求 ID，`WaystoneActivation.Plain = true`，写 `waystone = false`。列 `waystone boolean NOT NULL DEFAULT true`：00048 之前的行都是界碑，默认值即回填。传送（`IsActivated`、`Activated`）与城中药铺档位（`shopdb.ActivatedMaps`）只读 `waystone = true`；任务接取预填（`questdb.Discovered`）两种都读。

### 8.15 地图发现（00044、00045，总指挥 2026-12-25，ISS-321）

实现 `world/port.MapDiscoveries`，代码 `persist/discoverydb`，在 `cmd/shj-gameserver` 装配进 `world.Deps.Discoveries`。依据 `02_requirements/09`§7（地图迷雾按角色永久记录）、`15`§11（世界地图显示已发现区域）；“进入过的地图即已发现”是 ISS-321 的临时口径。

`map_discoveries`：主键 `(character_id, map_id)`；`discovered_at`（`platform/clock`，首次进入的时间）。只追加。区域不存表，世界按 `world/maps.region_id` 从地图推出（一个区域可有多张图，按图记下才不丢信息）。不是资产：不带请求 ID，不写账本，不发领域事件。

- 写：`DiscoverMap` 一条 `INSERT ... ON CONFLICT DO NOTHING`，重复进入、重连、并发写都不改已有行。世界在进入世界成功后、每次换图到达后，在地图循环外另起 goroutine 带超时调用；失败只记日志，下次进图再写。没有 `region_id` 的图（试验场）不写。角色不存在回 `CHARACTER_NOT_FOUND`。
- 读：`DiscoveredMaps` 按 `map_id` 排序，世界在进入世界前（循环外）读一次；读失败不拒绝进入，只带当前地图的区域并记日志。
- 回填：00044 把 `character_world_state.map_id` 与 `landmark_discoveries.map_id` 写进本表（时间取已知最早时间）；之后已有角色第一次登录时当前地图再写一次（幂等）。
- 默认已发现（ISS-321 补充裁决）：出生图（`NEW-CHARACTER-SPAWN-V1` 的 `new_character_spawn.map_id`，w01）与主城（同一参数集选填的 `hub_map_id`，town01）对每个角色都算已发现。世界每次进入世界时把快照里带上它们，并把读回结果里缺的默认图与当前地图一起写入。
- 第二次回填（00045）：只插入缺的行（`ON CONFLICT DO NOTHING`，可重复执行）。每个角色补 w01、town01（时间取建角时间，取值与落地时的配置一致）；再补库里能证明进过的地图：存档地图、已激活界碑所在地图、`character_map_arrivals`（被补偿回滚的到达除外）、`character_relocations` 的目的图（作废的、被补偿回滚的除外）与出发图（补偿事务除外）、本人归属的 `kill_settlements`。`test_` 开头的试验场地图不写。

### 8.16 GM 设置测试角色境界节点（00049，P2-S06b，总指挥 2026-12-25）

资产命令 `GM_SET_REALM_NODE`（服务端内部命令，载荷 `GmRealmNodeSet`，只在 dev、test 装配）由 `domain/realm` 的 `RegisterGMNode` 处理，SQL 在 `persist/progressdb`。在角色锁下一个事务：`character_progress` 的节点设为目标、当前节点内修为清零、`version` 加一；同一事务写一行 `gm_realm_node_sets`。00049 同时把 `GM_SET_REALM_NODE` 加进两张请求结果表的 operation 取值。

`gm_realm_node_sets`：主键 `(character_id, request_id)`；`account_id`、`operator`（GM 请求头的操作者）、`node_from`、`node_to`、`config_hash`、`set_at`（`platform/clock`）。只追加。重发时服务端读本行给出原来的节点从、到。

不写 `cultivation_entries`、`node_reached`、`breakthrough_bonus_applied`，不加容器容量，不动钱包、物品与账本。因此被 GM 设过节点的测试角色，修为流水之和不再等于按节点算出的持有修为（`realm.Reconcile`）；对账时以本表为准跳过这些角色（它们都属于 `is_test` 账号）。

### 8.17 `accounts` 注册协议（00051，P2-B18）

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `agreement_version` | `integer`，可空，`>= 1` | 注册时接受的协议版本（配置 `compliance/user_agreement`；当前版本是否相符由 `account.Service.Register` 校验，不进 CHECK） |
| `agreement_accepted_at` | `timestamptz`，可空 | 接受时刻（注册时刻，`platform/clock`） |

- 约束 `accounts_agreement_pair_ck`：两列同时有值或同时为空。00051 之前的账号与机器人账号（GM 批量建号）两列为空。
- 谁写：玩家注册在建号的同一事务里写（`accountdb.CreateAccount`）。谁读：`accountdb.AccountByID`。

### 8.18 `announcements`（00052，P2-B18）

GM 发布的登录页公告（`domain/announce` 的 `Board`，SQL 在 `persist/announcedb`，GM 接口 `PutAnnouncement`、`DeleteAnnouncement`、`ListGmAnnouncements`）。配置公告（`liveops/announcement`）不进本表，与本表合并下发。

| 列 | 类型与约束 | 说明 |
|---|---|---|
| `announcement_id` | `bigint PRIMARY KEY` | `platform/id` 生成 |
| `title`、`body` | `text NOT NULL`，非空 | 原文，纯文本；长度上限在服务端（`announce.MaxTitleChars`、`MaxBodyChars`） |
| `priority` | `integer NOT NULL`，`>= 0` | 大的排前 |
| `starts_at`、`expires_at` | `timestamptz`；`expires_at` 可空 | 绝对时刻；`expires_at` 须晚于 `starts_at`（`announcements_window_ck`），空为不过期 |
| `version` | `bigint NOT NULL`，`>= 1` | 新建为 1，每次修改与撤回加 1；`announcedb.UpdateAnnouncement` 按旧版本条件更新 |
| `withdrawn_at` | `timestamptz`，可空 | 撤回时刻 |
| `created_by`、`updated_by` | `text NOT NULL`，非空 | GM 请求头的操作者 |
| `created_at`、`updated_at` | `timestamptz NOT NULL` | |

守卫 `shj_announcements_guard`：不许删除（`08_operations/02`§11 不删除已发送历史）；`announcement_id`、`created_by`、`created_at` 不许改；已撤回的行不许再改（含取消撤回）；每次更新 `version` 上升。违反一律 `restrict_violation`。每次 GM 写还记一条 `ops.action.executed`（前后内容摘要）。

