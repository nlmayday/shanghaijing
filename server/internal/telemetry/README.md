# server/internal/telemetry

归属：D。

埋点事件（P1-S04 接口，P1-D10 实现）。依据：`06_data/03`§1、§2、§3、§4、§9、§11、§13；`06_data/01`§3。

## 1. 组成

| 文件 | 内容 |
|---|---|
| `event.go` | `Event`、`Field`、`Envelope`、`Emitter`、`Nop`（S04 合同；D10 只增字段） |
| `events.yaml` | 事件登记清单（受版本控制，嵌入二进制）。字段名、类型、是否必填、枚举、生产者、主体 |
| `registry.go` | 登记清单的加载与校验：`DefaultRegistry`、`Registry.Validate`、`Forbidden` |
| `sink.go`、`disk.go` | `Sink`：补全信封、校验、排队、落盘 |
| `ingest.go` | 客户端上报接口 `IngestPath`（`POST /telemetry/v1/client-events`） |
| `fields.go` | `FieldsFromMap`：账号包 `map[string]any` 字段转成类型化字段（D11 装配适配用） |

## 2. 规则

- 事件名不在 `events.yaml` 里拒绝；字段多、缺、重复、类型或枚举不符拒绝；同一事件名的不同写法（如 `security.cheat.signal` 的 SPEED、LAG_COMP、RATE）靠可选字段并存，不另起事件名。
- 事件类别以登记的 `type` 为准，生产者填的 `Class` 被覆盖（生产者不能把业务或审计事件变成可丢弃的遥测）。
- `producer: world` 的事件必须带 `ServerTick`；`subject: character` 的必须带稳定角色 ID，`subject: account` 的必须带账号。
- 信封由 `Sink` 补全：事件 ID（`platform/id`）、环境、服务器、大区、构建版本、配置哈希（每次读当前值，热更新后跟着变）、入库时间、根事件 ID（为空时取本事件 ID）。账号只写 HMAC 匿名 ID（`SHJ_TELEMETRY_ANON_KEY`），不写原始账号 ID。缺事件名或发生时间的事件拒绝。所有拒绝按原因计数（`Stats().Rejected`）。
- 字段名含口令、令牌、实名、聊天正文、完整 IP 类词的，登记清单加载时就失败；客户端上报带这类字段的事件整条丢弃并计数。
- 改登记清单：先改这里（同步 `schema_version`，06_data/03 §13），再改生产者。

## 3. 落盘

- 路径 `<SHJ_TELEMETRY_DIR>/<UTC 日期>/<事件名>.jsonl`，追加写，每行一个事件，行首是 `occurred_at_utc`（定宽），按行文本排序即按时间排序。`make telemetry-tail`（`N=`、`EVENT=`）查看最近事件。
- 写盘只在 `Sink` 自己的协程里做。`Emit` 不阻塞（地图循环调用）：返回 nil 表示已入队；TELEMETRY 类队列满时丢弃并计 `Stats().Dropped`；BUSINESS、DOMAIN、AUDIT 有自己的队列，满了返回 `ReasonSaturated` 错误（不静默丢弃），生产者记告警。
- 持久保证：`EmitSync` 与 `Flush` 返回成功时事件已写进文件（单次 `write` 返回，进程被杀也在，测试 `TestP1D10KilledProcessKeepsAcked`）；`Emit` 的成功只表示入队。客户端上报接口在全部事件写完后才回 200。

## 4. 客户端上报

请求格式见 `ingest.go` 的 `IngestPath` 注释。必须带会话令牌（`Authorization: Bearer`，由装配方的 `SessionVerifier` 校验，令牌不落盘）；单次批量与请求体有上限；只接受 `producer: client` 的事件；信封里 `platform`（WEB_PC、WEB_MOBILE、ANDROID、IOS）、`device_tier`（LOW、MID、HIGH）、`input_type` 必填；JSON `null` 视为字段缺省。登录前的界面事件由客户端缓存，拿到会话后再报。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
