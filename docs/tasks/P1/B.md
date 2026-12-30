# P1 B 线：账号、会话、网关与角色（服务端）

本阶段目标：让玩家能注册、登录、创建并选择角色，通过受保护的 WebSocket 连接进入世界，断线后能重连，被顶号时旧连接立即失效。

拥有目录：`server/internal/{account,gateway,api,persist}/**`、`proto/shj/v1/account*.proto`。资产内核（`asset`）和业务域（`domain`）本阶段不动，P2 才开始。

共同约定：

- 密码、令牌、票据不写入任何日志。连接信息只从环境变量读。
- Redis 只放会话、票据、租约和限流计数，丢了都能重建；账号和角色事实只在 PostgreSQL。
- 时间通过 `platform/clock` 的接口取，测试用假时钟；ID 用 `platform/id`；日志用 `platform/log`（已带脱敏 `redact.go`）。
- 迁移放 `server/internal/persist/migrations/`，接在 P0 的 `00001_migration_meta.sql` 之后；集成测试用 `persist/persisttest` 的临时 schema 与键前缀。
- 完成标准里的基准阈值是工程初值，P1 首次实测后复核（ISS-046）。
- 集成测试连开发机的真实 PostgreSQL 和 Redis，用临时 schema 和键前缀，跑完删除。

## 任务

- [x] **P1-B01 账号与角色表迁移**（S；依赖 P1-S03）
  - 依据：`02_requirements/15`§2.1、§3.1、§15；`05_technology/02`§1.1；FR-ACC-001、FR-ROLE-001、NFR-MAINT-003
  - 测试先行：
    - [x] `persist/migrations`：从空库执行全部迁移成功；再执行一次无变化
    - [x] 归一化角色名唯一约束：并发插入两个相同归一化名，只有一个成功
    - [x] `accounts` 的实名状态默认值是“未验证”，不是“成年”
  - 实现：
    - [x] 迁移文件：`accounts`、`account_credentials`、`characters`、`character_names`、`character_world_state`
    - [x] 对应的仓储接口与 PostgreSQL 实现（按 ID 查、按账号列角色、创建、更新会话版本）
  - 完成标准：迁移测试通过；每张表的字段在 `persist/README.md` 里有一行说明

- [x] **P1-B02 注册与密码哈希**（S；依赖 P1-B01、P1-S01）
  - 依据：`02_requirements/01`§1；`02_requirements/02`§4；`05_technology/01`§8；FR-ACC-001、FR-ACC-002、NFR-SEC-001、NFR-SEC-002、NFR-OBS-004
  - 测试先行：
    - [x] `account`：注册后库里只有 Argon2id 哈希串（含参数与盐），没有明文
    - [x] 同一密码两次注册得到的哈希不同
    - [x] 账号名与密码的长度、字符集越界被拒，返回字段级错误码
    - [x] 重复账号名被拒；并发注册同名只有一个成功
    - [x] 日志捕获器里搜不到密码原文
    - [x] 实名直通：用正式（生产）环境配置装配时，进程拒绝启动或该模块拒绝装配（不能只靠一个配置项关掉）；dev、test 环境可装配并打出醒目启动日志；直通后账号的实名状态仍为“未验证”（DEC-2026-106⑤）
  - 实现：
    - [x] Argon2id 参数放运行配置，不写死；验证时按哈希串里的参数验证，便于以后升级参数
    - [x] 注册接口（HTTP）；实名校验留成接口，开发环境注入直通实现并打一条醒目的启动日志，仅 dev、test 环境可装配直通实现；直通实现只回答“允许（开发环境已跳过）”，不改写账号实名字段（DEC-2026-106⑤）
    - [x] 发 `account.session.authenticated`（`new_account=true`）
  - 完成标准：测试通过；新增的第三方依赖只有 Argon2 实现，提交说明写明理由
  - 跟进（ISS-150 裁决 2026-11-29）：
    - [x] 账号名 4–20 位 `[A-Za-z0-9_]`、按小写判重；密码 8–64 位可打印 ASCII（含空格）
    - [x] 新参数集 `ACCOUNT-PASSWORD-V1`（长度与 Argon2id 参数，Schema 逐键校验），正式值 m=19 MiB、t=2、p=1；`account.BindPasswordParams` 读取
    - [x] PHC 哈希串自带参数；登录成功时发现旧参数即按新参数重算并比较旧值后写回
    - [x] 全局哈希并发上限 `HashConcurrency` 与排队超时 `HashWait`（运行配置），超时返回 `UNAVAILABLE`，不计登录失败
    - [x] 退出登录会话版本加一（persist/README §6.3 已与 §5.2 对齐），集成测试断言版本递增

- [x] **P1-B03 登录、限流与错误码**（M；依赖 P1-B02）
  - 依据：`02_requirements/15`§2.2；`05_technology/01`§8、§8.2 首段；`04_ux/02`§4.1 的 UI-ACC-002；FR-ACC-001、FR-ACC-002、NFR-SEC-002
  - 测试先行：
    - [x] 正确密码登录成功，返回会话令牌；错误密码返回“账号或密码不正确”，不区分是账号不存在还是密码错
    - [x] 账号接口的 4xx/5xx 一律带 ErrorReply 体；ConfirmTakeover 只认消息体 `takeover_token`，不读 Authorization（DEC-2026-115，与 P1-C02 客户端对齐）
    - [x] 同一账号 15 分钟内登录失败 5 次：之后 15 分钟内该账号的请求（包括正确密码）返回“尝试过于频繁”，锁定期满恢复（ACCOUNT-AUTH-RATE-V1 初值；锁号骚扰风险 P1 接受，见 ISS-134）
    - [x] 同一 IP 登录加注册合计每分钟 30 次、突发 30，超过返回限流错误码；注册另限每 IP 每小时 10 次；不同 IP 互不影响；只限流，不产生任何处罚
    - [x] 同一设备标识认证请求每分钟 10 次、突发 10，超过返回限流错误码；换设备标识不绕过账号维度的限制（15§2.2“按账号、设备和 IP 限速”）
    - [x] 账号业务状态为冻结时返回独立错误码
    - [x] Redis 不可用时登录明确失败并返回“服务暂不可用”，不放行
    - [x] 响应时间不随“账号是否存在”明显变化（不存在的账号也做一次等价的哈希计算）
  - 实现：
    - [x] 登录接口；账号、设备、IP 三个维度的限流桶，阈值读账号基础域参数集 `ACCOUNT-AUTH-RATE-V1`（P1-D01 录入；初值见阶段 README 已裁决项，DEC-2026-106②）
    - [x] 错误码与 `account.proto` 的枚举一一对应
    - [x] 发 `account.session.authenticated`（带风险结果字段）
  - 完成标准：测试通过；试玩清单第 2 步的两种提示能区分

- [x] **P1-B04 会话、连接票据、退出与吊销**（M；依赖 P1-B03）
  - 依据：`02_requirements/15`§2.2；`05_technology/01`§1 表中“缓存/会话”一行、§5“在线资产权威”末句；FR-ACC-001、NFR-SEC-001
  - 测试先行：
    - [x] 登录生成会话（Redis，带过期时间）；用会话令牌能取到账号 ID 与会话版本
    - [x] 选择角色后签发一次性连接票据：用过一次即失效，过期即失效，换一个账号的令牌不能用
    - [x] 退出：会话与未用票据立即失效
    - [x] 吊销：账号的会话版本加一后，旧版本的令牌与票据全部被拒
    - [x] Redis 清空后：已有令牌失效，用户重新登录即可，账号与角色数据不受影响
  - 实现：
    - [x] 会话存储、票据签发与校验、退出、按账号吊销；会话、票据、顶号确认的有效期读 `ACCOUNT-SESSION-V1` 的 `session.ttl_ms`、`ticket.ttl_ms`、`takeover.ttl_ms`（DEC-2026-108，P1-D01 录入）
    - [x] 会话版本同时写 PostgreSQL（`accounts.session_version`），Redis 只是缓存
  - 完成标准：测试通过；令牌与票据的随机性来自密码学安全的随机源

- [x] **P1-B05 角色创建与名称校验**（M；依赖 P1-B04）
  - 依据：`02_requirements/15`§3.1；`02_requirements/14`§7.1；`02_requirements/06`§4.1；`06_data/03`§3；FR-ROLE-001、NFR-SEC-002
  - 测试先行：
    - [x] 名称 2 到 8 个汉字或等价字符通过；1 个或 9 个被拒
    - [x] 完整词表由环境变量 `SHJ_NAME_WORDLIST_PATH` 指向的文件注入；正式环境配置下变量缺失或文件读不到时拒绝启动（不得退回最小词表静默运行），dev/test 缺省时使用仓库内最小词表（DEC-2026-113）
    - [x] Unicode 归一化：全角半角、组合字符归一后相同的两个名字视为重复
    - [x] 禁用字符、敏感词、冒充官方的前缀被拒，各有独立错误码（词表读 `account/names` 配置；P1 只有最小词表，校验管线不假设词表来源，P8 可换成按环境注入的完整词表）
    - [x] 门派字段接受四个合法值；P1 配置里只开放剑修，其余三个返回“本阶段未开放”
    - [x] 角色槽已满时被拒
    - [x] 同一 `request_id` 重复提交返回第一次的结果，不创建第二个角色
    - [x] 创建成功后进入地图失败：再次进入不会重复创建同名角色（`04_ux/02`§6.1）
  - 实现：
    - [x] 名称归一化与校验管线（长度、字符、敏感词、冒充、唯一）
    - [x] 创建事务：占名与建角在同一事务
    - [x] 外观字段只存不参与任何战斗计算
    - [x] 发 `character.creation.completed`
  - 完成标准：测试通过；试玩清单第 3、4 步可完成

- [x] **P1-B06 角色列表与选择**（S；依赖 P1-B05）
  - 依据：`02_requirements/15`§3.2；`04_ux/02`§4.1 的 UI-ROLE-001；FR-ROLE-001
  - 测试先行：
    - [x] 列表返回门派、境界节点、最后所在地图、最近登录时间；不返回任何“综合评分”
    - [x] 只能列出和选择自己账号下的角色；用别人的角色 ID 选择被拒
    - [x] 角色已在线时选择：返回“角色在线”状态，交给顶号流程（P1-B10）
  - 实现：
    - [x] 列表与选择接口；选择成功后签发连接票据（P1-B04）
  - 完成标准：测试通过

- [x] **P1-B07 WebSocket 网关：握手、Origin、帧与编解码**（M；依赖 P1-B04、P1-S01）
  - 依据：`02_requirements/02`§4；`05_technology/01`§4.1 的 `net.*`、§8；FR-NET-001、NFR-SEC-002、NFR-SEC-003、NFR-COMPAT-001
  - 测试先行：
    - [x] Origin 不在白名单：握手被拒
    - [x] 没有票据、票据过期、票据已用：握手被拒，各有原因码
    - [x] 上行单帧超过 `net.ws_max_frame_bytes`：连接被断开
    - [x] 负载不是合法的 Protobuf 信封：断开并记一次安全日志
    - [x] 客户端构建版本不在兼容窗口：握手后立即下发“版本不兼容”并断开
    - [x] 连接归属：一条连接只能为票据里的那个角色提交命令
  - 实现：
    - [x] `gateway`：握手、票据校验、读写协程、有界发送队列（慢客户端队列满即断开）
    - [x] 信封编解码；连接上下文带账号 ID、角色 ID、会话版本
    - [x] 连接数、收发字节、断开原因指标
  - 完成标准：测试通过；`BenchmarkEnvelopeDecode` 单次不超过 1 微秒（工程初值，P1 首次实测后复核）
  - 跟进（主持人裁决 2026-11-29）：
    - [x] 手写的 RFC 6455 子集删除，协议层改用 `github.com/coder/websocket` v1.8.15（AGENTS.md §5 允许 WebSocket 依赖；原派工说明的“只准加 Argon2”是笔误）
    - [x] 保留原行为测试（Origin、票据、版本、帧上限、非法信封、ping、close、DisconnectNotice 先发帧再关）；读帧上限由网关自己执行以保证先发通知
    - [x] 新增运行配置 `WriteTimeout`（单次写超时即断开），`SendQueue`（建议 256）队列长度、写超时、读帧上限各有测试；`Gateway.Send` 供 B08 下发

- [x] **P1-B08 网关：序号、心跳、频率限制与命令投递**（M；依赖 P1-B07、P1-S04）
  - 依据：`05_technology/01`§4.1、§8.2、§8.3；`06_data/03`§11 的 `security.rate.limited`、`security.cheat.signal`；`06_data/04`§10 的 `anti_cheat_rules.rate_buckets`；FR-NET-001、FR-CBT-001、NFR-SEC-003
  - 测试先行：
    - [x] 上行序号必须递增：重复或倒退的序号被丢弃并计数
    - [x] 心跳：连续三个心跳间隔没有任何上行即判定断线，通知世界让角色离开
    - [x] 上行总速率超过 `net.ws_max_msgs_per_s`：断开
    - [x] 移动意图类超过持续速率与突发上限：超出部分丢弃；普攻与技能提交类超限：拒绝并回错误码（SEC-005 的两类）
    - [x] 60 秒内各类超限合计达到配置次数：发 `security.cheat.signal(signal_types=RATE)` 并断开，不做其他处罚（SEC-005）
    - [x] 每次限流命中发 `security.rate.limited`
    - [x] 命令按连接上的角色 ID 投递到其所在地图循环；角色不在任何地图时返回错误码
  - 实现：
    - [x] 每连接的序号窗口与心跳计时
    - [x] 每角色、每命令类的令牌桶，阈值读 `anti_cheat_rules`
    - [x] 通过 P1-S04 的接口投递命令
  - 完成标准：SEC-005 中移动与技能两类的测试通过；`BenchmarkRateLimit` 单次不超过 200 纳秒（工程初值，P1 首次实测后复核）
  - 完成说明：`Gateway.New(cfg, Deps)` 依赖 `CommandRouter`、`WorldSessions`、`telemetry.Emitter`；`Config.AntiCheat` 装配方填 `bind.BindAntiCheat`（缺 MOVE 或 CAST 桶、动作不是 DROP/REJECT、违规窗口为 0 时拒绝装配）；`Gateway` 取代原 `Conns` 空实现，实现 `port.Downlink`；`BenchmarkRateLimit` 实测约 4 纳秒、零分配。口径见 `server/internal/gateway/README.md`

- [x] **P1-B09 进入世界编排与世界态存档**（M；依赖 P1-B06、P1-B08、P1-S04）
  - 依据：`02_requirements/15`§4；`05_technology/02`§1.1“世界态”一行与失败回滚第 3 条；`05_technology/01`§4.1；`06_data/03`§3；FR-NET-001、FR-NET-002、NFR-REL-003
  - 测试先行：
    - [x] 进入顺序：鉴权、取角色在线租约、读世界态、加入地图、下发初始快照；任一步失败都释放租约并返回对应错误码
    - [x] 同一角色的租约同时只能被一条连接持有
    - [x] 存档接口实现：保存与读取位置、生命、灵力、冷却到期时间戳、所在地图；保存是整行覆盖且带存档时间，旧快照不会覆盖新快照
    - [x] 数据库暂时不可用时进入世界明确失败，不用空数据进入
    - [x] 地图不可用时返回“地图不可用”，角色留在选角页
  - 实现：
    - [x] `api` 或 `gateway` 里的进入世界编排（调用 A 线的加入地图接口）
    - [x] `persist` 里实现 A 线定义的世界态存取接口；写库在循环外的工作协程执行，失败重试并告警
    - [x] 租约带过期时间并由心跳续期；租约 TTL 复用 `WORLD-NET-V1` 的 `net.disconnect_timeout_ms`（DEC-2026-108）；断线重连不恢复战斗态（ISS-139）
  - 完成标准：测试通过；A 线 P1-A16 的集成测试能用这套实现跑通
  - 完成说明：编排在 `gateway`（`enter.go`）：`Deps` 新增 `Leases`（`authredis.Store`）与 `Characters`（`accountdb.Store`），`Config.NodeID` 必填；“读世界态”按 P1-S04 在 `WorldSessions.Join` 内由世界侧调用，编排不另读，数据库故障由 `Join` 回 `UNAVAILABLE`；`persist.WorldStateStore` 与 `persist.RetryingStateStore` 供 A16 的存档协程装配。A16 未完成，端到端集成测试 `TestEnterWorldOnDevStores` 用测试替身 `storeSessions`（在 `Join` 内经真实 `StateStore` 读档、`Leave` 存档）连开发机 PostgreSQL 与 Redis 跑通；A16 完成后改用 `world.Service`

- [x] **P1-B10 顶号**（S；依赖 P1-B09）
  - 依据：`02_requirements/15`§2.2 的五步；`04_ux/02`§4.1 的 UI-ACC-004；FR-NET-001
  - 测试先行：
    - [x] 旧会话在线时新设备登录：返回“旧设备仍在线”，未确认前旧会话不受影响
    - [x] 确认后：旧会话被吊销，旧连接收到“已在其他设备登录”并断开，旧连接之后的任何命令被拒
    - [x] 新会话在旧角色离开地图并完成存档后才进入，拿到的是最新世界态
    - [x] 取消确认：新会话不建立，旧会话继续
    - [x] 两台新设备同时确认顶号：只有一个成功
  - 实现：
    - [x] 登录时检查在线租约；确认接口；吊销旧会话并等待世界侧离开完成
    - [x] 文件头注释写明：战斗滞留 60 秒的规则在 P4 实现，P1 旧角色立即离开
  - 完成标准：测试通过；试玩清单第 16 步可完成
  - 完成说明：登录在 `lease:acct` 有值时回 `TAKEOVER_REQUIRED` 与一次性顶号令牌（`takeover:<h>`，TTL `takeover.ttl_ms`），不建会话、旧会话不动；没有在线角色时登录直接就绪，并以会话版本加一取代之前的会话（一个账号一个权威会话，15§2.2）。`ConfirmTakeover` 只认消息体令牌（DEC-2026-115），确认与取消都消费令牌；确认按令牌记下的版本比较加一（两台同时确认只有一个成功，另一个 `AUTH_TAKEOVER_EXPIRED`），删旧会话，经 `account.ConnectionEnder`（`gateway.Gateway.EndOlderSessions`，装配用 `account.ConnectionEnderFunc` 解开互相依赖）向旧连接发 `SessionTakenOver{OTHER_DEVICE}` 后关闭、此后不再处理它的任何帧，等旧角色以 `LeaveTakeover` 离开并存档、释放租约（至多 `net.request_timeout_ms`）后才签发新会话。选角：本会话自己的租约直接签票（接回，DEC-118⑤）；被取代的旧会话的租约先经网关清理，仍在则回 `AUTH_CHARACTER_SETTLING`；账号服务不再回 `CHARACTER_ONLINE`。没有协议改动。ISS-157④ 由 `TestConfirmTakeoverRevokesOldSession`、`TestTakeoverOnDevStores` 证明。A16 未合入，端到端用 `storeSessions` 替身

- [x] **P1-B11 断线重连**（M；依赖 P1-B09）
  - 依据：`02_requirements/15`§4；`05_technology/01`§3 第 7 条、§4.1 的 `net.disconnect_timeout_ms`；`04_ux/02`§4.2 的 UI-HUD-009；FR-NET-001、FR-NET-002、NFR-REL-006
  - 测试先行：
    - [x] 连接断开后会话仍有效：客户端用会话令牌换新票据并重连，按“认证、角色租约、场景是否仍在、权威快照、客户端确认”的顺序恢复
    - [x] 重连后拿到完整快照：位置、生命、灵力、冷却到期时间与断线前的权威状态一致
    - [x] 断线期间角色已离开地图：重连时重新加入，位置来自最近存档
    - [x] 旧连接还没被判定断线时新连接到达：旧连接被关闭，不出现一个角色两条连接
    - [x] 会话已过期或被吊销：重连被拒并要求重新登录
    - [x] 重连前已发出但没收到回应的上行命令：按上行序号判断是否已处理，不重复执行
  - 实现：
    - [x] 重连接口与恢复编排；每连接保存最后处理的上行序号
    - [x] 重连次数、耗时与失败原因写指标和结构化日志（NFR-OBS-002 的“重连”一项）；`world.session.entered` 由 A 线在加入地图时统一发，本任务不重复发
  - 完成标准：测试通过；试玩清单第 15 步可完成
  - 完成说明：协议只增（`published.txt` 追加）：`HandshakeRequest.resume_connection_id = 5`（上一条连接的 `connection_id`），`HandshakeResponse.resume_last_seq = 15`、`resume_seq_known = 16`。恢复顺序：票据鉴权 → 握手带上一连接 ID 时，若它仍开着（未判定断线）先以 `DisconnectNotice{CHARACTER_LEASE_HELD}` 关闭并等它离开存档、释放租约，再读它留下的记录（最后处理的上行 seq、断开前 `net.request_timeout_ms` 内投递过的 `request_id`，保留 `net.disconnect_timeout_ms`，只认同账号同角色）→ `EnterWorldRequest`：同账号其他连接（本会话旧连接、被取代会话的连接）先关闭等离开，再取租约、`Join` 从最近存档加入、下发快照（不恢复战斗态）→ 客户端 `ResumeAck` 由网关消费（记完成数与耗时、写日志，不投递世界）。新连接重发上一连接已投递的 `request_id` 时丢弃不执行（`Stats.ResumeDuplicates`）。指标：`Stats.Reconnects`、`ReconnectsCompleted`、`ReconnectMsTotal`、`ReconnectFailures()`（按错误码）。会话过期或吊销时换票（`SelectCharacter`）或握手（`RedeemTicket`）回 `AUTH_SESSION_INVALID`/`REVOKED`。A16 未合入，端到端 `TestReconnectOnDevStores` 用 `storeSessions` 替身

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-01 | C 线（P1-C14 e2e） | 选角卡“最近登录”进过世界后仍显示“尚未进入”：`ListCharacters` 的 `last_login_unix_ms` 始终为空，原因是没有任何代码写 `characters.last_login_at`（B06 只读、B09 漏写） | 已处理（B 线，ISS-176）：网关 `enterWorld` 在 `Join` 成功后经 `accountdb.Store.RecordLogin` 写 `last_login_at`（platform 时钟），重连恢复与失败进入不写 |
| 2026-12-01 | D 线（P1-D09） | 机器人埋点要带测试标记（D09“机器人账号带固定前缀，埋点里标记为测试来源”）：`shj-bot` 的账号名固定前缀 `bot_`、角色名前缀“傀儡”。服务端现在分不出机器人：埋点 `Event.TestMarked` 已有，但账号服务不导出账号名、网关与世界的 `port.Profile` 也没有测试来源标记。请 B 线在登录时按账号名前缀判定测试来源并随会话、票据带到网关连接与 `port.Profile`（A 线据此给该角色的世界埋点置 `TestMarked`），账号事件同样置标记；前缀是否进配置（账号基础域参数）请主持人定 | 已完成：总指挥 2026-12-30 改按账号测试标记判定（不按名字前缀，前缀是否进配置的问题关闭）。P2-B17 已实现：GM 批量建的 bot_ 号带 `accounts.is_test`，网关进入世界时经 `IsTestAccount` 填 `port.Profile.IsTest`，世界据此给该角色埋点置 `TestMarked`，正式账号不置（`gateway` `TestEnterWorldIsTestOnDevStores`，`world` `TestSessionEventsCarryTheTestMark`，`scene` `TestSceneTestAccountEventsAreTestMarked`、`TestSceneTestAccountDamageIsTestMarked`） |
| 2026-11-30 | D 线（P1-D11） | `api` 的 `SelectCharacter` 回包没填 `gateway_path`，客户端 `gatewayUrl("", "", origin)` 会连到站点根 `/` 而不是 `/ws`（客户端没有默认路径）。请填 `gateway_path = "/ws"`（与 `shj-gameserver` 挂载的网关路径一致；可做成 `api.NewAccountServer` 的选项或常量）。D11 临时兜底：玩家端口与 nginx 在 `/` 收到 WebSocket 升级请求也转给网关，填好后 D 线删掉兜底 | 待处理 |
| 2026-11-30 | 主持人（排在 P1-D12 之后） | 登录响应加 `request_timeout_ms`（协议增量、published.txt 追加、账号金样例 -update 与 gen-proto-enums）；客户端选角重试改读它并删掉镜像的 10000 毫秒（P1-C 跟进里的临时兜底） | 待处理 |
| 2026-11-29 | D 线（P1-D19） | `rules/item` 导出单件合法性校验（如 `item.ValidateInstance(p, inst, class)`：词条池、重复、互斥组与唯一件冷却组冲突、条数与档位在品阶权重范围内、数值与档位表一致、套装与唯一件的部位职业品阶下限，外加现有 `CheckInstanceRules` 与 `Recheck`），以及生成时的初始基础份额（现为私有 `initialShare`）。`sim` 的极端构筑扫描目前在 `server/internal/sim/extreme_check.go`、`extreme_gen.go` 按配置自行核对这几项，导出后改调 `rules/item`，删去 sim 里的副本 | 待处理 |
| 2026-11-29 | C 线（P1-C04，DEC-2026-118⑤） | 选角时角色在线要区分原因：同账号在别的设备在线 → 返回需顶号确认（走与登录 TAKEOVER_REQUIRED 相同的确认流程）；本账号刚断线、角色仍在在线租约内 → 直接接回（按重连处理，不要求确认、不等待）。B10 的返回需带能区分这两种情况的原因码（必要时走协议增量），C 线按原因分支 | 已处理（P1-B10，不改协议）：一个账号只有一个权威会话，同账号别的设备在线在登录时就回 `TAKEOVER_REQUIRED`，选角时不会遇到；选角遇到本会话自己的租约直接签票（接回）；被本会话取代、尚未离开完的旧会话回 `AUTH_CHARACTER_SETTLING`（稍后重试）。C 线口径登记在 C.md 他方请求 |
| 2026-11-29 | C 线（P1-C03，DEC-2026-117） | 实现同源 `GET /healthz`：200 正常、503 维护、其他视为不可用；与 P1-G02 健康检查合一，返回构建号与配置哈希，不返回主机名、内网地址、依赖服务细节与错误堆栈；版本校验只比协议版本号，`client_build` 只记日志不拒绝登录 | 待处理 |
| 2026-11-29 | C 线（P1-C01，c5a6e93） | 网关对接口径，B07/B08/B09 实现时按此写测试：① 版本窗口含 P1（协议版本 2）；② EnterWorldRequest、RespawnRequest 的应答回带同一 request_id；③ SkillSubmit 失败以带同一 request_id 的 ErrorReply 返回；④ DisconnectNotice 先作为一帧发出再关连接，“可重连”类断开后网关须立即接受新票据；⑤ 心跳应答由客户端网络层自己消费；⑥ AUTH_TICKET_* 不视为会话丢失（客户端换新票据重连），AUTH_SESSION_INVALID/REVOKED/TAKEOVER_EXPIRED 与 SessionTakenOver 视为会话丢失 | 待处理 |
| 2026-11-29 | C 线（P1-C09，ISS-156） | 目标框要显示怪物层级（普通、精英、首领），客户端不镜像配置表也不读 `data/config`：请在 `EntityAppearance` 下发 `rank`（取自怪物模板的层级字段，枚举或字符串由协议任务定），归 S04/S06 之后的协议任务；下发前目标框不显示层级，位置已留出 | 待处理 |
