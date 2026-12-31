# server/internal/gmapi

归属：D。

GM 与运营接口、数值工作台计算接口。

| 位置 | 内容 |
|---|---|
| `calc/` | 数值工作台计算接口（P0-D15，`gm_calc.proto` 的 CalcService） |
| `world.go` | `WorldDebugger`：GM 调试命令的 world 侧接口（P1-S04，`world.Service` 实现） |
| `debug*.go` | GM 调试接口第一版（P1-D07，`gm.proto` 的 GmDebugService） |
| `grant.go` | `GrantTestItems` 的形状校验与 `ItemGranter` 接口（P2-S06；实现在 `domain/gmgrant`，由游戏服装配） |
| `testrename*.go` | 测试角色改名 RenameTestCharacters（总指挥 2026-12-08） |
| `announce.go` | 登录页 GM 公告 PutAnnouncement、DeleteAnnouncement（撤回）、ListGmAnnouncements（P2-B18；实现在 `domain/announce`，表 `announcements`；每次写的 `ops.action.executed` 带前后内容摘要） |
| `realmnode.go` | 为测试账号的角色设置境界节点 SetTestRealmNode 的形状校验与 `RealmNodeSetter` 接口（P2-S06b；实现在 `domain/realm`，由游戏服装配） |
| `lootsample.go` | 掉落重复抽样 SampleLoot（P2-D09）：游戏服同一套击杀结算计划，只算不落库 |
| `queststate.go` | 任务跳转 SetTestQuestState 的形状校验与 `QuestStateSetter` 接口、只读查询 InspectCharacter 与 `CharacterInspector` 接口（P2-D09；实现在 `domain/quest` 与游戏服装配） |
| `profiles.go` | Go 运行时画像 `/gm/v1/pprof/<名>`（ISS-170）：`profile?seconds=N` 为 CPU 画像，其余为 heap、goroutine、allocs 等；只在开发与测试装配，GET、要 GM 键 |
| `assetmetrics.go` | 资产命令分阶段耗时 `GET /gm/v1/asset-metrics`（总指挥 2026-12-31）：提交池的逐阶段直方图（另列地面拾取 `LOOT_PICKUP`），只读、要 GM 键、不要会话头；见下文“资产命令分阶段耗时” |
| `equip.go` | 工坊页装备部分 EquipTestItem 的形状校验与 `TestEquipper` 接口（P2-D09；资产命令在 `domain/inventory/gmequip.go`，服务在游戏服 `gmequip.go`，面板在 `world/gmpanel.go`） |

## GM 调试接口（P1-D07）

- 路由 `POST /shj.v1.GmDebugService/<方法>`，请求体与响应体为 protojson；出错时 4xx/5xx 加 `ErrorReply`；`SubscribeCombatLog` 按行输出 `SubscribeCombatLogResponse`。
- 请求头：`X-Shj-Gm-Key`（内网口令，环境变量 `SHJ_GM_KEY`，至少 16 字符）、`X-Shj-Gm-Session`（GM 页面会话）、`X-Shj-Gm-Operator`（操作者）、可选 `X-Request-Id`。同一会话不能换操作者。
- 只能内网访问：装配时用 `gmapi.Listen(addr)`，地址只接受回环、RFC 1918、IPv6 ULA 与 `localhost`；`0.0.0.0`、`::`、空主机和公网地址拒绝启动（NFR-SEC-004、P1-G02）。
- 每个调试命令只转成一次 `WorldDebugger` 调用，由 world 投递到地图循环执行；gmapi 不碰世界内存。输入先按属性字典与工程安全界校验，不合格的不进 world。
- `SetAttributes` 只收基础属性（`attr.AllStats()`）。派生属性不可设（总指挥 2026-12-30）：均攻 `ATK_AVG` 由 `ATK_MIN`、`ATK_MAX` 派生，要设均攻就给 `ATK_MIN`、`ATK_MAX` 同一个值，免得面板出现平均值与上下限对不上。设派生或未知属性回 `GM_STAT_UNKNOWN`，`detail` 写明原因并列出可设的基础属性。
- `SetAttributes` 每个属性加一条固定值来源，不是设值：结果是原值加 `value`，属性整体重算。角色的 GM 来源在常驻层；怪物、木桩以基础面板生成，只接受战斗层来源，GM 来源进战斗层（总指挥 2026-12-31 ②），所以对怪物、木桩同样可用。
- 放木桩 `PlaceDummy` 可选 `templateId`（总指挥 2026-12-31 ②）：设了就是该怪物模板的实体（技能、AI 行为、首领阶段表照模板），只有生命上限与防御取请求的 `hpMax`、`defense`；首领阶段阈值是生命上限的比例，所以按新的 `hpMax` 算。`fightsBack=false` 去掉全部技能，`moves=false` 移速置 0；不带 `templateId` 时照旧（还手或移动按 m101，都不选是静止木桩）。它是 GM 刷出的实体，规则同 `SpawnMonster`（ISS-411：击杀结算带测试标记、不占刷怪组名额、`DespawnEntity` 可删）。模板不存在或是草稿回 `GM_CONFIG_ID_UNKNOWN`；超过 64 字符的 `templateId` 在 gmapi 即回 `GM_CONFIG_ID_UNKNOWN`，不进 world。审计 target 为 `instance:<实例> template:<模板>`。例：`{"mapInstanceId":"<实例>","position":{"xMm":79000,"yMm":60000},"hpMax":"6000","defense":"0","fightsBack":true,"moves":true,"templateId":"m208"}`。
- 调试解锁、切功法等状态挂在 GM 会话上：会话空闲 `SessionIdle` 后 `Sweep`（装配时 `go Run(ctx, 间隔)`）调用 world 的 `SessionEnder.EndGMSession` 清掉，有日志流的会话不过期（DEC-2026-106①）。
- 每次调用、每次会话结束写一条 `ops.action.executed`（带测试标记）。
- 每秒伤害由 gmapi 从订阅过的战斗日志计算（按 `event_id` 去重），与日志逐条相加一致；按角色查询需要 world 实现 `TargetResolver`。
- 本版没有权限分级与审批，持有口令即全部权限；正式的权限分级与审批在 P8。
- 删怪 `DespawnEntity`（ISS-411①，总指挥 2026-12-31）：请求 `{"mapInstanceId":"<地图实例>","entityId":"<实体 ID>"}`，返回 `entityId` 与被删实体的 `templateId`。只删 `SpawnMonster`、`PlaceDummy` 刷出的实体（实体上的“GM 刷出”标志，结束 GM 会话也不清）；自然刷新的怪、玩家、NPC 回 403 `PERMISSION_DENIED`，实体不在该实例（含已死）回 404 `WORLD_NOT_IN_MAP`，别的 GM 会话的私有试验场回 403。删除在地图循环里执行：不结算、不掉落、不给经验，清掉它的首击归属与贡献，视野内按 `DESPAWNED` 离开；不计入任何刷怪组的存活数，也不启动首领重生计时。审计照常一条 `ops.action.executed`，target 为 `entity:<实例>/<实体>`。GM 刷出的怪若被打死，不论击杀者是不是测试号，掉落一律带测试标记，灵石、修为与击杀任务进度只给测试账号的角色（ISS-411②，`asset/loot/gmspawn.go`）。
- 测试物品发放 `GrantTestItems`（P2-S06）：只做形状校验（角色 ID、`request_id` ≤ 128 字符、每次 1–64 项、数量为正、模板与品阶非空），规则由资产命令 `ASSET_OPERATION_GM_GRANT` 判定。只在 dev、test 环境且 GM 调试开启时装配（与机器人建号一样，`Grants` 与 `Disabled` 同时设置拒绝启动）。`GM_NOT_TEST_ACCOUNT` 回 403，`CHARACTER_NOT_FOUND` 回 404，`TIMEOUT`、`ASSET_LOCK_TIMEOUT` 回 503。

## 测试角色改名（总指挥 2026-12-08）

- `POST /shj.v1.GmDebugService/RenameTestCharacters`，纯 JSON（不在 `gm.proto`），只在开发与测试环境装配，只在运维端口；玩家端口 404。
- 对象：`accounts.is_test = true` 账号下、名字不以 `liveops/test_character_rename.readable_prefixes` 任一前缀开头的角色（SQL 条件与代码各查一次）。只改名，不删除，不加状态。
- 新名：`name_prefix` 加 `name_suffix_chars_count` 个 `name_char_pool` 里的字，按 SHA-256(`<角色ID>:<尝试序号>`) 选字；被占用或已分给本清单前面的角色就取下一个序号；名字须过 `account/names`（不过就整次调用以该错误码失败，含数字为 2051）。跨表校验 `CFG-X-TEST-RENAME`。
- 请求 `{"execute":false}` 或空体为演练，返回清单与 `plan_hash`；`{"execute":true,"plan_hash":"<演练返回的哈希>"}` 执行，哈希与当前清单不符回 409。在线角色（Redis 租约）标 `SKIPPED_ONLINE` 跳过，执行时逐个再查一次。
- 每个角色一个事务（`accountdb.RenameTestCharacter`）：改 `characters.display_name`、删掉旧名行（旧名立即释放）、插入新名行；新名被占即整笔回滚。
- 审计：每次调用一条 `ops.action.executed`（target 写模式、确认哈希与计数，before_hash 为当前清单哈希，执行时 after_hash 为执行后清单哈希）；每改一个角色再写一条（target 写角色、账号、旧名、新名）。

## 为测试角色设置境界节点（P2-S06b，总指挥 2026-12-25）

用来在开发机冒烟第一章的节点门槛（MQ103 节点 2、MQ105 节点 3、MQ106 节点 4），不必刷怪。

- `POST /shj.v1.GmDebugService/SetTestRealmNode`，protojson，消息 `SetTestRealmNodeRequest`/`SetTestRealmNodeResponse`（`gm.proto`）。只在 dev、test 环境且 GM 调试开启时装配，只在运维端口；正式环境与玩家端口 404。鉴权与其他 GM 命令相同（上面三个请求头，口令 `SHJ_GM_KEY`）。
- 请求体：`{"characterId":"<角色 ID>","requestId":"<本次请求 ID，≤128 字符>","node":<目标节点>}`。
- 只认 `accounts.is_test = true` 账号的角色，否则 403 `GM_NOT_TEST_ACCOUNT`；节点不在 1 到 `realm/realm_nodes` 最后一个节点之间为 400 `GM_VALUE_OUT_OF_RANGE`；角色不存在 404 `CHARACTER_NOT_FOUND`。拒绝时状态不变。允许降低节点（重测门槛的拒绝分支）。
- 走资产内核正式命令 `ASSET_OPERATION_GM_SET_REALM_NODE`（`domain/realm` 的 `RegisterGMNode`）：角色锁下一个事务，节点设为目标、当前节点内修为清零、进度版本加一，同一事务写一行 `gm_realm_node_sets`（操作者、时刻、角色、账号、节点从几到几，`persist/README.md`§8.16）。不发突破奖励（不加背包与仓库容量）、不记到达、不写修为流水、不动钱包与背包、不写资产账本。
- 幂等：`(characterId, requestId)` 相同的重发返回原结果（含原来的 `fromNode`、`toNode`）；同一 `requestId` 换节点或换操作者为 400 `REQUEST_ID_REUSED`。
- 审计：本次调用的 `ops.action.executed` 的 target 为 `character:<ID> node:<从>-><到>`（拒绝时为 `character:<ID>`），另写一行结构化日志（操作者、角色、请求 ID、节点从、到）。
- 在线：角色在地图里时服务端通知世界重读成长进度（`world.Service.RefreshProgress`，与突破提交后同一条路），玩家马上收到 `RealmNodeChanged` 与新面板，响应 `progressRefreshed = true`；不在地图里时为 `false`，下次进入世界按新节点进入。任务接取的节点门槛在资产事务里读库，设完立即生效。

示例（开发机运维端口 18010 转发到 GM 接口；口令只从环境变量取）：

```sh
curl -sS -X POST "http://$SHJ_DEV_HOST:18010/shj.v1.GmDebugService/SetTestRealmNode" \
  -H "X-Shj-Gm-Key: $SHJ_GM_KEY" -H "X-Shj-Gm-Session: smoke-$(date +%s)" -H "X-Shj-Gm-Operator: <操作者>" \
  -H "Content-Type: application/json" \
  -d '{"characterId":"123456","requestId":"node-123456-3","node":3}'
# 成功：{"result":{...,"result":"ASSET_RESULT_SUCCESS"},"fromNode":2,"toNode":3,"progressRefreshed":true}
```

## GM 试验场 P2 能力（P2-D09）

全部只在 dev、test 环境且 GM 调试开启时装配，只在运维端口；`Loot`、`Quests`、`Inspector`、`Equips` 与 `Disabled` 同时设置拒绝启动。每次调用照常写一条带测试标记的 `ops.action.executed`（拒绝时 result 为 `REJECTED`、带 `reason_code`）。

- **货币与修为**：并在 `GrantTestItems`（同一资产命令 `ASSET_OPERATION_GM_GRANT`、同一事务）。`currencies` 每行写一条钱包分录、`cultivation` 写一条修为分录，来源分类都是 `TEST`、business_type `GM_GRANT`；修为经境界入账路径（`domain/realm` 的 `CreditTest`），照常受节点边界截断，到达小节点照常记到达，并发 `progress.cultivation.changed`（来源 `GM_TEST`，带测试标记；ISS-403，总指挥 2026-12-30）。设境界节点只写审计、不写分录（S06b；ISS-402）。给了修为且角色在图里时通知世界重读成长进度（响应 `progressRefreshed`）。没有任何“设余额”的方法（TX-015 无入口，`TestD09NoDirectBalanceEntry` 守着路由表）。
- **红线**：写方法（发物品与装备、货币、修为、设节点、任务跳转、穿戴）只认测试账号的角色，正式账号回 403 `GM_NOT_TEST_ACCOUNT`、库里不变；品阶 `natural_source_rule = DROP_ONLY`（仙、神）与兽魂种类（`soul/soul_species` 的 id）作为模板一律 `GM_VALUE_OUT_OF_RANGE`。
- **任务跳转边界**：`SetTestQuestState` 只走 可接→进行中、进行中→可交、→放弃 三条边，每条一个资产命令 `GM_SET_QUEST_STATE`；领奖、失败、迁移三条边不支持，回 `GM_VALUE_OUT_OF_RANGE`（总指挥 2026-12-30 接受）。产生的 `quest.*` 事件带测试标记（`tx.Work.MarkTest`，ISS-404）。
- **SampleLoot**：对 `monsterId` 抽 `count` 次（1–200000），第 i 次死亡事件 ID 为 `seedFrom + i`；击杀者是虚拟角色，独占首击（首领为唯一达标贡献者）；节点不给取该怪第一个刷新池的节点。返回按维度（`ROLL`、`ROLL_HIT`、`GRADE`、`SLOT`、`APTITUDE`、`TEMPLATE`）的计数与灵石、修为合计。抽样器不持有数据库连接；计划器与 `world/lootbind.go` 的 `lootPlanner` 逐字相同（`TestD09SamplerPlannerMatchesGameServer`）。
- **SetTestQuestState**：资产命令 `ASSET_OPERATION_GM_SET_QUEST_STATE`（`domain/quest` 的 `RegisterGM`，迁移 00056 放宽请求表取值），一次走一条状态机的边：`AVAILABLE→ACTIVE`（等同接取）、`ACTIVE→COMPLETABLE`（补满目标，每条一行进度事件，根事件 `gm:<request_id>`；有未选的对话选择目标时拒绝）、`ACTIVE/COMPLETABLE→ABANDONED`（主线不能放弃）。不是边为 `QUEST_NOT_AVAILABLE`，领奖、失败等其余边为 `GM_VALUE_OUT_OF_RANGE`。
- **EquipTestItem**（工坊页装备部分，P2-D09）：请求 `{"characterId","requestId","itemId","equipSlot"}`，`itemId` 是角色背包里已有的装备实例（先用 `GrantTestItems` 按模板、品阶、等级、资质、词条发一件），`equipSlot` 可不填（按正式穿戴的规则选位：部位的第一个空位，都占着时第一个位，原装备与新装备原地交换）。走资产命令 `ASSET_OPERATION_GM_EQUIP_ITEM`（`domain/inventory` 的 `RegisterGMEquip`，迁移 00057 放宽请求表取值）：查完测试账号后调用 `ITEM_EQUIP` 的同一个处理器，规则、交换、拒绝码与事件和正式穿戴相同，事件全部带测试标记（`tx.Work.MarkTest`）。地图循环的战斗状态预检（`WORLD_IN_COMBAT`）不适用：GM 命令不经过地图循环。正式账号 403 `GM_NOT_TEST_ACCOUNT`；物品不在背包（仓库、别人的、不存在）400 `ASSET_NOT_FOUND`；不是装备或穿戴位不属于该部位 400 `EQUIP_SLOT_MISMATCH`；职业或境界不够 400 `EQUIP_REQUIREMENT_UNMET`；角色不存在 404 `CHARACTER_NOT_FOUND`。幂等：同一 `requestId` 重发返回原结果，`replayed = true`、`panelBefore` 为空。返回 `result`、`equipSlot`（实际穿上的位）、`panelBefore`、`panelAfter`（有效属性，与 `AttributesSync` 同口径，服务端整体重算）、`inWorld`、`budget`（按库里的生成输入做 `item.Recheck`，与工作台 `GenerateEquipment` 同一份换算，只报告不调整）。面板：角色在地图里时（`inWorld = true`）前后都从角色所在循环读，穿上后服务端同步重读身上装备并在该循环应用（玩家同时收到 `AttributesSync` 与背包视图）；不在地图里时（`inWorld = false`）按库里的职业、境界节点与穿戴用世界同一个聚合器重算，不含状态、功法被动与 GM 改属性（这些只在循环里）。审计 target `character:<ID> item:<物品> slot:<位>`。
- **InspectCharacter**：只读，返回全部容器与物品、钱包、节点与修为、进行中与已完成的任务，供端到端测试核对；不要求测试账号（返回 `testAccount` 供页面判断）。`characterId` 与 `name` 二选一：`name` 按角色当前显示名精确匹配（ops 发放面板按角色名查角色 ID 与是否测试账号，总指挥 2026-12-31），查不到回 `CHARACTER_NOT_FOUND`。

## GM 公告（P2-B18）

- `POST /shj.v1.GmDebugService/PutAnnouncement`、`DeleteAnnouncement`、`ListGmAnnouncements`，protojson（`gm.proto`）。游戏服总是装配，GM 调试关闭（正式环境）时与其他方法一样拒绝；只在运维端口。正式运营后台的审批与预览在 P8（ISS-341）。
- 新建不带 `announcementId`；修改带 `announcementId` 与 `expectedVersion`（不是当前版本为 `INVALID_ARGUMENT`）；撤回后不能再改，记录保留。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 运行时画像（ISS-170）

画像接口 `/gm/v1/pprof/<名>` 只在 GM 端口上，GM 端口只绑开发机回环（`deploy/PORTS.md` 的 18040）。运维端口 18010 的 nginx 不转发它（总指挥 2026-12-31），冒烟检查也会确认运维端口取不到画像。取法是 ssh 到开发机，在回环上取；GM 键从 ssh 的标准输入传，不出现在命令行：

```sh
ssh "$SHJ_DEV_HOST" 'k=$(cat); curl -s -H "X-Shj-Gm-Key: $k" "http://127.0.0.1:18040/gm/v1/pprof/profile?seconds=30"' < deploy/.gm-key > cpu.pprof
go tool pprof -top cpu.pprof
```

`heap`、`goroutine`、`allocs` 等同理，把路径换成 `/gm/v1/pprof/heap`。

验证接口时不能只看状态码：路径没被转发时，nginx 回的工作台页面也是 200。要同时看 `Content-Type` 和内容开头：画像是 gzip 的 protobuf，开头两字节是 `1f 8b`；JSON 接口是 `application/json`。2026-12-31 曾因只看状态码误判画像可取。

## 资产命令分阶段耗时（总指挥 2026-12-31）

`GET /gm/v1/asset-metrics` 回资产提交池（`asset/commitpool`）自进程启动以来的逐阶段耗时直方图。GM 键、只读、不要会话头，调试命令关闭的正式构建照样可读（同 `loop-metrics`）。它只在 GM 端口上，不经 nginx 转发；取法同上节画像，从开发机回环取：

```sh
ssh "$SHJ_DEV_HOST" 'k=$(cat); curl -s -H "X-Shj-Gm-Key: $k" http://127.0.0.1:18040/gm/v1/asset-metrics' < deploy/.gm-key | jq .stages.total
```

JSON：`{bucket_bounds_us, stages:{queue,begin,lock,db,commit,exec,total}, operations:[{operation, stages}]}`。每个阶段是 `{count, sum_us, max_us, p50_us, p95_us, p99_us, hist}`，时长为微秒整数；`hist[i]` 计 `bucket_bounds_us[i]` 以内（且大于前一界）的次数，最后一格是开放桶（超过 2 秒）。桶界是工程尺寸：0.5、1、2、5、10、20、50、100、150、200、300、500、1000、2000 毫秒。分位取最近秩所在桶的上界，落在开放桶时取 `max_us`。`operations` 只列跑过的操作（`ITEM_MOVE` 这类去掉前缀的枚举名）和提交池以外的路径（`LOOT_PICKUP`，见下文），按名排序。只统计资产命令；结果查询和视图加载不计。

各阶段的起止点（`commitpool/serve.go`、`pool.go`，`asset/tx/run.go`；时间取平台时钟）：

| 阶段 | 起 | 止 | 记录条件 |
|---|---|---|---|
| `queue` | 地图循环把请求放进提交池队列（`enqueue`） | 工人协程取出它（`serve` 开始） | 每条命令 |
| `begin` | 调 `Store.Begin` 前 | 它返回后（取连接池连接加 `BEGIN`） | 执行器开了业务事务 |
| `lock` | 第一条业务锁语句前 | 最后一条返回后。业务锁是按全局顺序逐条执行的 `SELECT … FOR UPDATE`/`FOR NO KEY UPDATE`（`requestdb.Tx.Lock`），等别人放锁的时间算在内；某条锁失败时止于它 | 开了事务 |
| `db` | 锁全部拿到后 | `COMMIT` 发出前：处理器的语句、生成并写入结果行。处理器自己的语句顺带锁住的行算在这里，不算 `lock`。处理器拒绝或出错时止于处理器返回（回滚不计） | 处理器跑了 |
| `commit` | `Tx.Commit` 前 | 它返回后 | 发出了 `COMMIT` |
| `exec` | 调执行器 `Execute` 前 | 它返回后：上面四段，加角色车道等待、按 `request_id` 查重放、拒绝结果的单独事务、提交结果丢失时的回查 | 交给了执行器 |
| `total` | `enqueue` | 结果（填好配置字段后）交回地图循环的回调前；含 `queue`、账号解析、首次补建初始资产、`exec` 与 UNKNOWN 的再查询 | 每条命令 |

所以 `count` 上 `queue` = `total` ≥ `exec` ≥ `begin` ≥ `lock` ≥ `db` ≥ `commit`：重放、地图循环的拒绝、未注册的操作不开业务事务，只计 `queue`、`exec`、`total`。`total` 减去其余各段之和，是车道等待、重放查询、账号解析等没单列的部分。

### 地面拾取 `LOOT_PICKUP`

地面拾取不经提交池（P2-A13）：地图循环预检后交出 `PickupRequest`（`world/groundloot.go` 的 `pickupHandOff`），世界为每个请求开一个协程（`pickup` → `pickupAll`），按请求里的顺序逐个掉落调 `port.GroundLoot.Pickup`（游戏服 `lootPort` → `asset/loot.Service.Pickup`），每个掉落是一条独立的 `PICKUP` 资产命令、一个业务事务（DEC-2026-160②），走同一个执行器。**不批量**：一个事务只拾一个掉落；一帧拾几个就有几个事务，串行跑在同一个协程上。

它的直方图在 `operations` 里单列一项 `"operation":"LOOT_PICKUP"`（`commitpool.StageRecorder`，游戏服装配时作为提交池的 `Paths` 挂上），**不计入**顶层 `stages`（顶层仍只是提交池的命令），JSON 形状不变。记录在拾取协程上，不在地图循环里；地图循环只在交出时读一次平台时钟。以每次 `Service.Pickup` 调用（即每个掉落的一次尝试）为单位：

| 阶段 | 起 | 止 | 记录条件 |
|---|---|---|---|
| `queue` | 地图循环交出请求（`pickupHandOff` 打的 `HandedAt`） | 这个掉落的 `Service.Pickup` 开始。同一帧的第 n 个掉落含前 n−1 个掉落的事务时间（它们在同一协程上串行），相当于提交池里排在同一工人前面的命令 | 每次调用（请求带 `HandedAt`） |
| `begin`、`lock`、`db`、`commit` | 同上表（执行器的 `tx.Stages`） | 同上表 | 同上表 |
| `exec` | 调执行器 `Execute` 前 | 它返回后 | 交给了执行器 |
| `total` | `HandedAt` | `Service.Pickup` 返回前（结果填好配置字段后），含 `queue`、账号解析、`exec` | 每次调用（请求带 `HandedAt`） |

注意：

- `PICKUP` 的业务锁只有角色锁，所以 `lock` 是等角色锁；掉落行的 `FOR UPDATE`（`lootdb.LockDrop`）是处理器自己的语句，算在 `db`，与拾取、到期抢同一行时的等待也在 `db` 里。
- 结果未知（超时等）时世界用同一键重发（`resend`），每次重发是一次新的调用，各记一次；重发的 `queue`、`total` 从同一个 `HandedAt` 算，含此前的尝试与退避。所以 `count` 是尝试次数，正常情况下等于拾取的掉落数。
- 拾取前就失败的（参数不合法、角色无账号、读账号失败）只计 `queue`、`total`，与提交池对读账号失败的处理一致；重放只计 `queue`、`exec`、`total`。
- 新手掉落到期认领（`claimOwnerOnly`，同样是 `PICKUP` 命令）不经 `Service.Pickup`，不计入。

