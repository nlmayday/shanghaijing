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

- 索引：`INDEX (character_id)`。一个角色同时只有一行 `release_at IS NULL`（应用保证；改名在以后阶段，届时旧名行写 `release_at`）。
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
| `snapshot_at` | `timestamptz NOT NULL` | 存档时间（快照取样时的服务端时间，不是写库时间） |
| `updated_at` | `timestamptz NOT NULL` | 写库时间 |

- 保存：整行覆盖的 upsert，旧快照不覆盖新快照（P1-B09）：`INSERT … ON CONFLICT (character_id) DO UPDATE SET … WHERE character_world_state.snapshot_at < EXCLUDED.snapshot_at`。
- 没有行 = 角色从未进入世界：进入世界编排按配置的新角色出生点、满生命满灵力进入（满值由世界运行时按属性算），首次快照时建行；建角事务不建本行。数据库出错与“没有行”必须区分，前者进入失败（P1-B09）。
- 快照时机：周期快照（`WORLD-RUNTIME-V1` 的 `world_runtime.snapshot_interval_ms`）、登出与换图快照（05_technology/02§1.1）。写库在地图循环外的工作协程执行（P1-S04），热路径不碰数据库。
- 世界态里的“状态”（增益减益）、读条、仇恨 P1 不存，登出、崩溃与断线重连后都不恢复战斗态（DEC-2026-108，ISS-139③）。生死状态与灰名、罪恶计时属进度与规则态，以后随各自领域事务入库，不进本表；与本表冲突时以数据库已提交事实为准（05_technology/02§1.1 失败回滚第 3 条）。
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
