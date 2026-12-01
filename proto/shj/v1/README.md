# proto/shj/v1

归属：共享（合同任务）；`world*.proto` 归 A，`account/asset/social/econ*.proto` 归 B，`gm/config*.proto` 归 D；`common.proto`、`errors.proto`、`common_types.proto`、`published.txt` 共享。

协议定义。Go 与 TypeScript 代码由 `make gen` 生成（接线由 P0-D01 完成），生成物不进 git。`common.proto` 只在合同任务里改。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 文件

| 文件 | 内容 | 首版 |
|---|---|---|
| `common.proto` | 消息信封 `Envelope`（含服务端 tick 与负载分类 `PayloadClass`）、握手与心跳、断开通知 | P0-S06；P1-S01 扩充 |
| `errors.proto` | 错误码 `ErrorCode`、错误应答 `ErrorReply`；不导入任何文件，只要错误码的代码不连带引入信封与世界消息 | DEC-2026-118② 从 `common.proto` 拆出，编号不变 |
| `common_types.proto` | 坐标 `Vec2`（整数毫米）、朝向 `Direction`（千分之一度）、实体引用 `EntityRef` 与 `EntityKind`（共享） | P1-S01 |
| `account.proto` | 账号服务 `AccountService`（HTTP）：注册、登录、退出、角色列表、创建角色、选择角色换连接票据、顶号确认 | P1-S01 |
| `world.proto` | 进入世界与快照、重连确认、移动意图与停步、位置纠正、实体进入离开视野（含怪物层级）、移动批量与每 tick 汇总、移动锁定、复活、被顶号通知 | P1-S01；DEC-2026-128 协议任务 b 扩充 |
| `world_combat.proto` | 技能提交与取消、技能显示数据（`SkillDisplay`）、施法开始与预警形状、技能结算、伤害、效果获得与移除、冷却、资源、属性、死亡与复活事件 | P1-S01 |
| `world_loot.proto` | 地面掉落出现、更新与消失（归属、保护到期、总到期）、拾取请求、首领阶段、归属与贡献提示（归 A） | P2-S01 |
| `world_progress.proto` | 回城开始与取消、读条开始中断与完成、跨图切换通知、修为与境界节点变化、任务追踪、教学步骤（含本步可见 HUD 元素、世界标记、跳过的获得清单）（归 A） | P2-S01 |
| `asset.proto` | 资产命令信封 `AssetCommand`、统一结果 `AssetResult`/`AssetCommandResult`、按 `request_id` 查询、资产视图（容器、装备实例详情、堆叠、钱包、待处理标记、回购、奖励暂存、设置）（归 B） | P2-S01 |
| `asset_commands.proto` | 各资产命令体：移动、拆分、合并、整理、锁定、使用、丢弃、穿戴、仓库存取、商店购买与撤销、出售、回购、传送、领取暂存、任务接取放弃提交、对话选择、突破、功法切换、技能装配、设置写、教学跳过（归 B） | P2-S01 |
| `asset_types.proto` | 资产公共枚举：操作种类、物品位置（技术合同§3 全量）、容器、绑定、来源分类、设置值（归 B） | P2-S01 |
| `asset_views.proto` | 只读视图查询与回复：商店视图（商品、限购、回购、可撤销购买）、出售预览（单价、合计、将挤掉回购条数）、传送目的地视图（发现、费用、禁止原因）、物品对比（服务端算差值与推荐）、自动拾取设置键名（归 B） | P2-S07 |
| `world_range.proto` | 试验场观测与控制的消息（归 A）：结算明细 `SettlementDetail`（逐步因子与加项）、属性来源查询、事件流、时间控制、随机控制、重放记录的导出与重放；路由由 D 线挂到 `GmDebugService` | P1-A20 |
| `gm.proto` | GM 调试服务 `GmDebugService`（HTTP）：刷怪、木桩、改属性、传送、清冷却、无敌、调试解锁与切功法、战斗日志订阅、每秒伤害 | P1-S01 |
| `gm_calc.proto` | 数值工作台服务 `CalcService`、覆盖重算、异步任务、待核项 | P0-S06 |
| `gm_calc_types.proto` | 工作台公共类型（`CalcContext`、`CalcMeta`、`ParamOverride` 等）、配置状态与目录；单位约定与 ID 写法 | P0-S06 |
| `gm_calc_combat.proto` | 伤害、治疗与护盾、控制、属性面板、技能 | P0-S06 |
| `gm_calc_item.proto` | 装备生成、强化与生产、兽魂、掉落模拟 | P0-S06 |
| `gm_calc_sim.proto` | 对局时长、战斗矩阵、成长时间、毕业周期、奖励总账、罪恶与抵押 | P0-S06 |
| `published.txt` | 已发布字段与枚举值台账，由 `server/internal/gen/protocontract` 测试读取（见“演进”） | P1-S01 |

## 约定

- 每个 `.proto` 文件不超过 800 行，超了按领域拆分。
- 包名 `shj.v1`，全部文件共用一个 Go 包：`go_package = "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1;pb"`。
- `buf lint` 用 STANDARD 规则（仓库根目录 `buf.yaml`），`buf breaking` 用 FILE 规则。
- 演进（`05_technology/01` §3 第 6 条）：见下面“演进规则”一节。
- 枚举第 0 个值一律是 `<枚举名>_UNSPECIFIED`，表示“未填”，服务端按参数非法处理。
- `Envelope.payload` 的编号分段：10–99 公共，100–999 世界与战斗（A；100–199 上行、200–299 下行），1000–1999 账号、资产、经济、社会（B），2000–2999 GM（D）。`ErrorCode` 的分段：1–999 公共，1000–1999 A（`WORLD_`、`SKILL_`、`RESPAWN_`、`LOOT_`、`RECALL_` 前缀），2000–2999 B（`AUTH_`、`ACCOUNT_`、`CHARACTER_`、`ASSET_`、`BAG_`、`EQUIP_`、`WAREHOUSE_`、`WALLET_`、`SHOP_`、`TELEPORT_`、`QUEST_`、`REALM_`、`SETTINGS_`、`TEST_`），3000–3999 D（`GM_`）。每个错误码的注释以“资产：不变/已变/未知”结尾，“资产：未知”的码不得标“可重发”（P2-S01，契约测试检查）。
- 资产命令（P2-S01）：上行 `AssetCommand`（信封 1000），结果一律 `AssetCommandResult`（1100），不回 `ErrorReply`；结果只有 `AssetResult` 的五个值，“未知”只有 `UNKNOWN`，客户端对它只查询（`AssetResultQuery`，1001）不重发；可以直接重发的只有 `FAILED_RETRYABLE` 与查询得到的 `NOT_FOUND`。`AssetOperation` 与 `AssetCommand.body` 一一对应（拾取除外，走 `PickupRequest`）。
- 负载分类：`Envelope.payload` 的每个字段带 `(payload_class)` 选项（`PayloadClass`），网关按它选 `05_technology/01` §8.2 的限流桶，客户端按它选下行处理路径。分类写在描述符里、不上线传输，接收方从负载类型查得，不信任也不需要发送方填写。
- 服务端 tick：`Envelope.server_tick` 下行是产生该帧的地图循环 tick（同一地图实例内单调递增），上行是客户端已收到的最大 tick（只供排查）。
- 每条线上传输的消息（信封负载、HTTP 接口的请求与响应）在注释第一句写“发送方 → 接收方：触发时机”。
- 账号（`AccountService`）与 GM 调试（`GmDebugService`）在 P1 走 HTTP + JSON，路由 `POST /shj.v1.<服务>/<方法名>`，与工作台同一约定；会话令牌放 `Authorization` 请求头。世界消息走 WebSocket 信封。
- 序号与确认号按连接、按方向各自计数，从 1 开始；请求 ID 由客户端生成，重连重发时不变，服务端回复原样带回。重连握手带上一连接 ID，握手响应回上一连接已处理的最大上行序号（P1-B11）。
- 心跳间隔、断线判定时长、单帧上限、请求超时（DEC-2026-116）、本地预测纠偏阈值（DEC-2026-120②）、折线路点上限（DEC-2026-129）由握手响应下发，取自配置，客户端不写死。

## 演进规则

字段只增不改，已发布的字段编号不复用（`05_technology/01` §3 第 6 条）。具体是：

1. 已发布的字段与枚举值不改编号、不改名字、不改类型、不改 `repeated`/单值、不挪进或挪出 `oneof`，也不改语义。要换语义就加新字段。
2. 新字段、新枚举值、新消息只能追加，编号落在所属分段内。
3. 不再使用的字段不删编号：删掉字段定义时，同时用 `reserved <编号>;` 和 `reserved "<名字>";` 封住，编号和名字都不能再用。
4. 将来要启用的编号段只在注释里写分段，不写 `reserved`（`reserved` 发布后不能删除）。
5. 不兼容的改动只能通过升 `ProtocolVersion` 并由服务端兼容窗口强制升级，不能悄悄改已有字段。
6. 坐标、距离一律整数毫米（`_mm`），时长毫秒（`_ms`），时间点服务端 Unix 毫秒（`_unix_ms`），朝向千分之一度（`_mdeg`）；不传浮点位置。

“已发布”以 `published.txt` 为准：`server/internal/gen/protocontract` 的 `TestPublishedLedger` 逐行检查台账里的每个字段与枚举值在当前描述符中原样存在，否则必须被 `reserved` 封住；`TestLedgerCoversCurrent` 要求新加的元素也登记进台账。合同任务或线内追加字段后执行：

```sh
make gen
go -C server test ./internal/gen/protocontract -run TestPublishedLedger -update
```

台账只追加：`-update` 保留已有的每一行 `F`、`E`、补上新元素，不会删行；改了已发布字段时旧行仍在，`TestPublishedLedger` 照样失败。`T` 行记录每个顶层消息与枚举声明在哪个文件（DEC-2026-118②）：类型在同一 package 内换文件不改线上格式，`F`、`E` 行不变，但生成代码的导入路径会变，所以 `TestTypeFilesLedger` 要求换文件后执行 `-update`，`-update` 改写该类型的 `T` 行，换文件在评审里可见。同一个包里还检查信封负载的分段与分类、错误码分段、登录失败原因各有独立错误码、线上消息带发送方注释。

## 数值与单位

金额和概率不用浮点（`AGENTS.md` §4）。字段名后缀表明单位：

| 后缀 | 含义 |
|---|---|
| `_bps` | 万分比，10000 = 100% |
| `_fp` | 定点倍率，10000 = 1.0 |
| `_micro` | 百万分之一，1000000 = 1 个所述单位；用于设计要求不取整的值和统计量 |
| `_ms` / `_mm` | 毫秒 / 毫米 |
| `_unix_ms` | 服务端 Unix 毫秒时间点；到期类计时一律传绝对到期时刻 |
| `_mdeg` | 千分之一度，`[0, 360000)`，0 指向 +x（东），逆时针 |
| `_amount` | 灵石或材料的整数数量 |
| `realm_radicand` | 境界倍率的被开方数（1、2、4、8、16） |

`double` 只用于战斗公式的浮点中间值（`02_requirements/05` §3.2），旁边同时给出取整后的整数结果。

## 工作台计算接口

- HTTP + JSON，只监听开发机内网端口（`deploy/PORTS.md`）。路由 `POST /shj.v1.CalcService/<方法名>`，请求体与响应体是对应消息的 protojson（字段名 lowerCamelCase，64 位整数编码为字符串）；出错时返回 HTTP 4xx/5xx 和 `ErrorReply`。不用 `google.api.http` 注解，避免引入外部依赖。
- 每个响应带 `CalcMeta`：配置版本与哈希、公式版本、实际使用的种子、随机流版本、生效的覆盖项。
- 参数覆盖放在 `CalcContext.overrides`，只在本次请求内生效，不写回 `data/config`，不改变已加载快照的哈希。键是参数引用串 `param:<参数集ID>/<参数键>`（`data/README.md` §6），值是与该参数 `value` 同形状的 JSON 字面量。
- 耗时长的计算（掉落模拟、对局仿真、战斗矩阵、毕业周期、覆盖重算）可以先返回 `JobInfo`，再用 `GetJob` 取进度与结果；同样的输入与种子命中已有任务。
- 以 `_id` 结尾的字符串字段取配置表某行 `id` 的原值（小写，`data/README.md` §4）；`scene_type`、`dr_group`、`stage`、`stat_id` 等枚举值照设计文档原样大小写（`data/README.md` §3）。字段到表的对照写在 `gm_calc_types.proto` 文件头；可选值由 `GetCatalog` 列出。
