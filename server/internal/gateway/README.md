# server/internal/gateway

归属：B。

WebSocket 接入。协议层（RFC 6455 握手、掩码、分片、控制帧、关闭握手）用 `github.com/coder/websocket`，本包只加游戏自己的策略：

- Origin 精确白名单，不在名单里的请求在升级前拒绝（`AUTH_ORIGIN_REJECTED`）；
- 读帧上限 `WORLD-NET-V1` 的 `net.ws_max_frame_bytes` 由本包自己执行（库的上限关掉），超限时先下发 `DisconnectNotice` 再以 1009 关闭，最多缓冲上限加 1 字节；
- 下行有界队列（运行配置 `SendQueue`，建议 256），队列满即按慢客户端断开；单次写超过 `WriteTimeout` 也断开；
- 所有写和关闭只由写协程做，断开通知总在关闭帧之前；
- 握手响应下发心跳间隔、断线判定时长、单帧上限、请求超时（`net.request_timeout_ms`，DEC-2026-116）与纠偏阈值（`Config.CorrectionThreshold`，取 `bind.AntiCheat.ClientCorrection`，DEC-2026-120②）与折线路点上限（`Config.PathMaxPoints`，`anti_cheat_rules.path_max_points`，DEC-2026-129；0 表示未配置、不限制），装配方从配置填，`New` 拒绝请求超时不小于断线时长或纠偏阈值为 0 的配置。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
