# server/internal/gateway

归属：B。

WebSocket 接入。协议层（RFC 6455 握手、掩码、分片、控制帧、关闭握手）用 `github.com/coder/websocket`，本包只加游戏自己的策略：

- Origin 精确白名单，不在名单里的请求在升级前拒绝（`AUTH_ORIGIN_REJECTED`）；
- 读帧上限 `WORLD-NET-V1` 的 `net.ws_max_frame_bytes` 由本包自己执行（库的上限关掉），超限时先下发 `DisconnectNotice` 再以 1009 关闭，最多缓冲上限加 1 字节；
- 下行有界队列（运行配置 `SendQueue`，建议 256），队列满即按慢客户端断开；单次写超过 `WriteTimeout` 也断开；
- 所有写和关闭只由写协程做，断开通知总在关闭帧之前；
- 握手响应下发心跳间隔、断线判定时长、单帧上限、请求超时（`net.request_timeout_ms`，DEC-2026-116）与纠偏阈值（`Config.CorrectionThreshold`，取 `bind.AntiCheat.ClientCorrection`，DEC-2026-120②）与折线路点上限（`Config.PathMaxPoints`，`anti_cheat_rules.path_max_points`，DEC-2026-129；0 表示未配置、不限制），装配方从配置填，`New` 拒绝请求超时不小于断线时长或纠偏阈值为 0 的配置。

上行（P1-B08），握手后每帧按此顺序处理：

1. 总速率：每连接令牌桶，速率与突发都取 `net.ws_max_msgs_per_s`，超出以 `RATE_ABUSE_DISCONNECTED` 断开；
2. 序号：`seq` 必须大于已受理的最大值，重复或倒退的帧丢弃并计入 `Stats.SeqDropped`；下行信封的 `ack` 填已受理的最大上行序号；
3. 心跳：回 `HeartbeatAck`（原样带回客户端时间、附服务端时间），不投递世界；连续 `net.disconnect_timeout_ms` 没有任何上行即按 `heartbeat_lost` 断开；
4. 负载分类：从负载类型的描述符读 `(payload_class)`，上行只接受 MOVE、SKILL、WORLD_COMMAND，其余（下行负载、控制负载）按协议违规断开；
5. 命令类令牌桶：MOVE → `anti_cheat_rules.rate_buckets` 的 `MOVE`，SKILL → `CAST`，参数与超限处理（`DROP` 静默丢弃、`REJECT` 回带同一 `request_id` 的 `RATE_LIMITED`）都读配置；每次命中发 `security.rate.limited`（`command_class`、`window_count` = 60 秒窗口内命中数、`limit` = 突发上限、`action`）；各类命中在 `rate_violation_window` 内合计达到 `count` 时发 `security.cheat.signal`（`signal_types=RATE`、`model_version`、`action=DISCONNECT`）并断开，不做其他处罚；
6. 投递：`CommandRouter.Deliver`（不阻塞），拒绝时回带同一 `request_id` 的错误码（`WORLD_NOT_IN_MAP`、`WORLD_BUSY`），移动意图不回、只计数。

桶按连接建立：一条连接只绑定一个角色，在线租约保证一个角色只有一条连接，所以等同 §8.2 的“按角色”。绑定了角色的连接无论因何关闭，都另起协程调用 `WorldSessions.Leave(角色, 连接, LeaveDisconnect)`（离开要等最后一次存档，不能占用地图循环或写协程）。`Gateway` 实现 `port.Downlink`（`Send`、`Disconnect`）。

进入世界（P1-B09）：`EnterWorldRequest` 不进地图循环，由连接的读协程编排——连接已由票据鉴权；取在线租约（`LeaseStore.AcquireLease`，持有者 `<Config.NodeID>:<连接 ID>:<会话版本>`，TTL 取 `net.disconnect_timeout_ms`）→ 读角色行（`CharacterReader`，组 `port.Profile`）→ `WorldSessions.Join`（世界态由世界侧在 `Join` 内读，P1-S04）→ 下发初始 `WorldSnapshot`（带同一 `request_id`）。任一步失败释放租约并回该步的错误码（Redis 或数据库不可用 `UNAVAILABLE`、租约被占 `CHARACTER_LEASE_HELD`、角色不属于本账号 `CHARACTER_NOT_FOUND`、`Join` 的码原样），连接保持，玩家留在选角页；重复进入回 `WORLD_ALREADY_ENTERED`。每个心跳续期租约，续期发现租约归了别人即以 `CHARACTER_LEASE_HELD` 断开；连接关闭时等读协程退出，先 `Leave`（最后一次存档），再释放租约。断线重连不恢复战斗态（ISS-139），重连编排见 P1-B11。

顶号（P1-B10）：`Gateway.EndOlderSessions(账号, 版本, 原因)` 实现 `account.ConnectionEnder`，由账号服务在确认顶号（或登录取代选角页上的旧会话）后调用。本节点该账号会话版本低于给定值的连接（含已关闭、角色还在离开中的）先置“已吊销”——此后读到的任何帧都不处理——再下发 `SessionTakenOver{reason, at_unix_ms}` 作为最后一帧并关闭；角色以 `LeaveTakeover`（原因为 `SESSION_REVOKED` 时 `LeaveRevoked`）离开地图、最后存档、释放租约后，调用才返回，至多等 `net.request_timeout_ms`。别的节点上的连接够不着，P1 单服。战斗滞留 60 秒在 P4，P1 旧角色立即离开。

断线重连（P1-B11，`reconnect.go`）：客户端用会话令牌换新票据，新连接的 `HandshakeRequest.resume_connection_id` 填上一条连接的 ID。握手时若上一连接仍开着（尚未判定断线）先以 `DisconnectNotice{CHARACTER_LEASE_HELD}` 关闭、等它离开存档；然后读它留下的记录（同账号同角色才认）：`HandshakeResponse.resume_last_seq`/`resume_seq_known` 告诉客户端上一连接处理到哪个上行 seq，上一连接断开前 `net.request_timeout_ms` 内投递过的 `request_id` 被新连接重发时丢弃不执行；资产命令与拾取（`ASSET_COMMAND`、`PICKUP` 类）例外，照常投递，由资产内核按 `request_id` 返回已存结果（P2-B04 联调缺陷：丢弃后客户端收不到任何回复）。记录保留 `net.disconnect_timeout_ms`，只在本进程内存。`EnterWorldRequest` 先关闭同账号的其他连接（本会话的旧连接、被取代会话的连接）并等其离开，再取租约、`Join`（从最近存档加入，不恢复战斗态）。`ResumeAck` 由网关消费，记重连完成数与耗时（`Stats.Reconnects`、`ReconnectsCompleted`、`ReconnectMsTotal`、`ReconnectFailures()`、`ResumeDuplicates`）并写结构化日志，不投递世界。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
