# 击杀结算与掉落合同（P2-S05）

依据：`02_requirements/10`§7、§8、§9、§12、§13.3；`02_requirements/05`§3.3；`02_requirements/07`§15；`05_technology/02`§1.1、§5；`06_data/03`§5；`02_requirements/00`§3 表下说明；`02_requirements/15`§6.4。引用只写节号，原文以设计文档为准。

使用方：P2-A12a（普通、稀有、精英的结算计划）、P2-A12b（精英以上的贡献归属，随 P2-A11）、P2-A13（地面掉落状态机与拾取）、P2-B06（结算提交、拾取、到期销毁三个事务）。本合同改动走合同变更，不由单条线自改。

## 0. 代码位置与选址理由

| 内容 | 位置 | 谁改 |
|---|---|---|
| 计划、请求、结果的值类型；死亡事件 ID 格式；抽取序号表；结构校验 `Plan.Validate`；计划哈希 `Plan.Hash` | `server/internal/asset/lootplan` | 合同任务 |
| 抽取序号常量（公式库原值导出） | `server/internal/rules/loot/seq.go` | 合同任务 |
| 世界使用的接口 `KillSettler`、`GroundLoot` | `server/internal/world/port/loot.go` | 合同任务 |
| 归属策略扩展点 `Attributor`、`Attributors`、`Engagement`；B 线未接线前的空实现 `Unavailable` | `server/internal/world/loot/loot.go` | 扩展点归合同；计划生成与状态机归 A 线 |

选址理由：计划要被 A 线生成、被 B 线的资产处理函数（`asset/loot`，P2-B06）直接读写。`asset`、`domain` 不能导入 `world`（AGENTS.md §5），而 `world` 可以导入 `asset`，所以值类型放在 `asset` 下的一个只含类型、不做 IO 的叶子包 `asset/lootplan`，两边都直接用，B 线不必在 `cmd` 里再转换一份。接口仍按“使用方定义”放在 `world/port`，与 `assets.go`、`relocate.go`、`refund.go` 同一做法；B 线在 `persist` 或 `cmd/shj-gameserver` 里实现并接线。计划里要创建的实例直接用 `asset/instance.Item` 与 `instance.Equipment`（装备专项§15.1 的字段已全部在这两个类型和 `items`、`equipment_instances` 两张表里），不另造一套字段。

## 1. 死亡事件 ID 与随机流

- 怪物死亡的那个 tick，地图循环从 `platform/id` 的生成器取一个 ID 作为死亡事件 ID（`lootplan.DeathEventID`）。同一怪物实体的同一次死亡只取一次：致死伤害结算后实体立即进入死亡态，同刻后到的致死伤害不再触发（A12a 的测试项）。
- 存储与传输用十进制字符串（`DeathEventID.String()`，`kill_settlements.death_event_id`），规范形式：无符号、无前导零、1 ≤ 值 ≤ int64 上限；解析用 `ParseDeathEventID`。
- 实例根事件 ID（技术合同§3 不变量 6，ISS-231）：`drop:<死亡事件 ID 十进制>`（`DeathEventID.RootEvent()`）。实例的 `source_event_id` 写死亡事件 ID 十进制本身。
- `RNG_LOOT`：`platform/rng.NewLoot(死亡事件 ID, 抽取序号)`，序号见 §2。重试沿用同一死亡事件 ID（05§3.3）。
- `RNG_GEN`：`platform/rng.NewGen(实例生成事件 ID, 步骤序号)`。生成事件 ID 在死亡时从 `platform/id` 预取，按抽取顺序消耗（`rules/loot.DeathEvent.GenEventIDs`），随计划保存（`Plan.GenEventIDs`），重试不重取。步骤序号照 `rules/item`（品阶 `GenStepGrade`，其后从 `GenStepFirstAfterGrade` 起）。
- 种子版本：`lootplan.CurrentSeedVersion()`（`platform/rng` 的算法名与版本号），写 `kill_settlements.seed_version`。
- 掉落 ID、实例 ID 同样在生成计划时从 `platform/id` 取并写进计划。死亡快照（含上面这些预取 ID）固定后，重新生成计划必须逐字节相同（A12a“重放 100 次”）。

## 2. 一次死亡的抽取序号分配表

各资产类型占固定区间，互不重叠；某一类抽取次数增减或整类跳过，不移动其他类的序号。数值即 `rules/loot` 的原值，导出为 `rules/loot.Seq*`、`lootplan.Seq*`，并有常量断言测试。

| 类型 | 区间 | 第 k 次抽取 | `kill_loot_audit.roll_kind` | P2 |
|---|---|---|---|---|
| 装备 | [1 000, 100 000) | `1000 + k×100`，次内步骤再加步骤号（部位、门派、等级、品阶池、套装、唯一） | `EQUIPMENT` | 生成 |
| 兽魂 | [100 000, 200 000) | `100000 + k×100` 加步骤号 | `SOUL` | **占位**：可以有判定与审计行，但不生成实例；计划里出现兽魂掉落一律被 `Validate` 拒（`ErrSoulReserved`） |
| 材料 | [200 000, 300 000) | `200000 + k` | `MATERIAL` | 生成；各次成功合并为一份，地面掉落的 `draw_seq` 取 200 000 |
| 灵石基础值 | 300 000 | 单次 | `SPIRIT_STONE` | 只入钱包，不落地 |
| 洞天灵粹 | [400 000, 500 000) | 单次 | 无（审计表还没有这一类） | 不出现，`Validate` 拒 |

首领共享池的归属抽取（P2-A12b，ISS-339 临时口径）不占新的审计行，只当随机种子，抽取步骤 `LOOT_RECIPIENT` 记进所属那次抽取的 `roll_path`：第 k 次装备抽取的获得者用 `1000 + k×100 + 8`（`rules/loot.SeqRecipientStep`，排在唯一件选择步骤 7 之后）；合并后的材料堆的获得者用 `200000 + 90000`（`rules/loot.SeqMaterialRecipient`，在材料区间内、远离各次材料抽取）。首攻归属不抽，不用这两个种子。

`lootplan.KindOfSeq` 按上表把序号映射到类型；计划里每个掉落与审计行的序号必须落在自己类型的区间里。

## 3. 结算计划结构（`lootplan.Plan`）

| 字段 | 内容 | 对应 |
|---|---|---|
| `DeathEvent`、`KilledAtUnixMs` | 死亡事件 ID；死亡时刻（绝对毫秒） | 10§8 第 1 步；`kill_settlements.killed_at` |
| `Source` | 地图、地图实例（分线或私有实例）、区域、怪物模板与运行时实体、层级、掉落配置行、强度节点、死亡坐标 | 10§13.3 `source` |
| `SeedVersion`、`ConfigHash`、`FormulaVersion`、`GenEventIDs` | 随机流版本、配置哈希、公式版本、预取的生成事件 ID | 10§13.3 `seed_version` |
| `Attribution` | 归属规则、归属者（`NONE`/`CHARACTER`/`PARTY`）、参与者快照（行动时刻、伤害/治疗/承伤/机制四个分项、标准化贡献、关键机制资格、是否合格）、合格角色集合 | 10§8 第 1–2 步；10§13.3 `participants`、`qualification`、`owner` |
| `Grants` | 每个获得者的灵石（带币种）与修为 | 10§8 第 3 步；P2-B06 灵石分录与修为分录 |
| `Drops` | 每件地面实例：掉落 ID、抽取序号、类型、完整的 `instance.Item`（位置为地面、引用为掉落 ID、无所有者、根事件为本次死亡、来源分类）、装备的 `instance.Equipment`（07§15.1 生成输入，含 `rule_version`、`seed_branch`）、坐标、归属、保护到期与地面到期（绝对毫秒）、高价值标记、出售负债 | 07§15.1；技术合同§5；15§6.4 |
| `Rolls` | 每次抽取的审计：序号、类型、`rules/loot.Roll`（`Path` 即 `roll_path`，`EligibleRule` 与 `FilteredPoolHash` 即 `filters`）、结果实例、获得者、掉落 ID | 10§13.3 `roll_path`、`filters`、`result_instance_id` |
| `PlanHash` | `Plan.Hash()`：清空本字段后 JSON 编码的 SHA-256；世界提交前填，B 线存 `kill_settlements.plan_hash` | 重放比对 |

`Plan.Validate()` 只做结构校验（必填、归属形状、序号区间、实例形状、掉落与审计互相引用、时间先后）。配置层面的合法性（模板存在、品阶在来源允许范围内、来源合法）由 B 线在结算事务里对照配置快照再查一遍，不合法整份拒绝、什么都不写（P2-B06）。

时间：保护到期 = 死亡时刻 + `loot_profiles` 的 `protection_ms_ref`（10§12 默认 10 秒）；地面到期 = 死亡时刻 + `account/inventory_rules.ground_ttl_ms_ref` 按类别取值（15§6.4）。都从死亡时刻算，不从提交时刻算，重放才能逐字节相同。没有归属者的掉落不带保护（`ProtectedUntilUnixMs = 0`）。

## 4. 计划生成步骤（A12a）

1. 冻结：死亡事件 ID、来源、`Engagement`（归属与贡献快照）、预取 ID。
2. 归属：按怪物掉落配置行的 `ownership` 取策略（§6），得出 `Attribution`；没有合格参与者时只生成空计划（只记一次死亡，不抽取）。
3. 抽取与生成：调 `rules/loot.ResolveDeath`（次数、成功、模板、等级、品阶、替换、灵石、修为），再把生成请求交给 `rules/item.Generate` 得到实例字段；`world/loot` 只组装，不另写公式。
4. **普通怪产出装备的那次击杀，灵石基础值减 1**（主数值表§3 表下说明）：在这一步完成，由 `rules/loot` 的 `rollStone` 在本次死亡有装备产出时减掉掉落配置行的 `vendor_discount`（普通怪配置值 1，其他层级 0），再乘大境界倍率与层级系数、向下取整、至少 1。世界侧不再自己减。
5. 组装 `Grants`、`Drops`、`Rolls`，填 `PlanHash`，`Validate` 通过后提交。

## 5. 地面掉落状态机的归属

状态名照技术合同§5.1：`PLANNED → CREATED → PROTECTED → PUBLIC → PICKED | EXPIRED | CANCELLED`（`lootplan.State*`）。

- **地图循环**持有内存状态机并驱动全部计时：计划生成后为 `PLANNED`；结算提交成功后进 `CREATED` 并在同一 tick 进 `PROTECTED`（无归属者直接 `PUBLIC`），此时才生成地面实体、下发 `GroundDrop`；保护到期的 tick 转 `PUBLIC` 并下发更新；到期的 tick 调 `GroundLoot.Expire`。结算被明确拒绝时 `PLANNED → CANCELLED`，客户端从没看到它。
- **数据库**保存状态与绝对到期时间（`ground_drops.state`、`protected_until`、`expires_at`，持久化 README §8.10.3）：结算事务写入 `PROTECTED`（有保护）或 `PUBLIC`（无保护）；`PLANNED`、`CANCELLED` 只在内存（未提交就没有行）。`PROTECTED → PUBLIC` 不单独开事务：库里仍是 `PROTECTED` 时，拾取与到期事务以提交时刻对照 `protected_until` 判断是否已公开。终态 `PICKED`、`EXPIRED` 由拾取、到期事务写入并带 `closed_at`。
- 循环重启：从 `GroundLoot.LiveDrops` 按地图实例加载未终结的掉落恢复实体；已过到期的立即走 `Expire`。

## 6. 归属者种类与归属策略的扩展点

- 归属者种类 `lootplan.OwnerKind`：`NONE`、`CHARACTER`、`PARTY`（队伍 P4 开放，形状现在就有）。与 `kill_settlements`、`ground_drops` 的 `owner_kind` 及协议 `GroundDropOwnerKind` 一一对应（协议的 `ENTITY` 由世界把角色 ID 换成运行时实体 ID 下发）。
- 归属规则 `lootplan.AttributionRule` 取掉落配置 `loot/loot_profiles.ownership` 的值：`FIRST_HIT`（普通、稀有、精英，10§7 有效首攻与 12 秒释放）、`CONTRIBUTION`（首领，10§7 贡献资格）。
- 扩展点 `world/loot.Attributor`：输入 `Engagement`（死亡时冻结的首攻归属与参与者分项），输出 `Attribution`；不碰随机流，不影响抽取次数。`Attributors` 按规则查策略，计划生成不按层级或怪物编号写分支。
- **`DefaultAttributors` 只有 `FIRST_HIT`**。游戏服装配（`world/lootbind.go` 的 `lootPlanner`）经 `Planner.WithAttributors(DefaultAttributors().With(ContributionAttributor{}))` 加上 `CONTRIBUTION`（P2-A12b）：读死亡时冻结的贡献快照，归属者 `NONE`，`Eligible` 为达标者（含关键机制标记）。共享池只在 `Eligible` 之间分配（ISS-339 临时口径）：灵石、修为各自等分取整，余数按贡献高低每人加 1（`Grants` 一人一行）；每件地面实例按贡献加权抽一名达标者（种子见 §2），`Drop.Owner` 与该次抽取的 `RecipientCharacterID` 为抽中者，保护期归他；装备、兽魂、材料的抽取次数不随人数复制；没有达标者只记死亡。结算的测试标记取归属者或任一达标者的账号标记。新增策略不改 `Plan`、`port` 接口、P2-B06 的事务与 P2-A13 的状态机。

## 7. 三条命令的 A/B 分工

| 命令 | A 线（地图循环） | B 线（资产内核） | 幂等键 |
|---|---|---|---|
| 提交击杀结算 `KillSettler.SettleKill` | 生成计划；按技术合同§1.1 第 4 条，先等归属者等相关角色的待处理资产命令出结果再冻结；在循环外调用；成功后生成地面实体、通知灵石与修为变化，发 `loot.roll.started`、`loot.roll.resolved`、`loot.instance.spawned`；结果未知时用同一计划重发 | 一个事务：`kill_settlements` 一行、全部实例（`instance.Create`，位置地面）、`ground_drops`、灵石分录、修为分录、`kill_loot_audit`；击杀类任务进度的挂接点（P2-B13）；发 `progress.cultivation.changed` 等提交后事件 | 死亡事件 ID（`kill_settlements` 主键）；重复提交返回已存结果，`Replayed=true`，哈希不同置 `PlanMismatch` 并告警 |
| 拾取 `GroundLoot.Pickup` | 前置检查：距离（§8）、未死亡、不在读条、掉落在本循环可见且未终结；同一掉落同一时刻只放行一个在途拾取；一个 `PickupRequest` 的多件逐件调用，合并成一条 `AssetCommandResult`（`pickups` 逐件）下发；按结果移除或保留实体 | 一件一个事务，与该角色其他资产命令串行：锁行，校验状态、提交时刻对照到期与保护、归属、背包空位；实例从地面进背包（新格 `instance.Move`；叠进已有堆叠见 B06 注意点）、写 `PICKED`、拾取者与请求号；发 `loot.instance.picked`。背包满拒 `BAG_FULL`，掉落留在地面 | `(角色, request_id, 掉落 ID)`（`asset_requests.sub_key` = 掉落 ID） |
| 到期销毁 `GroundLoot.Expire` | 计时器到 `expires_at` 时在循环外调用；按结果移除实体（`EXPIRED` 或 `PICKED`），仍未到期则重排计时 | 锁行：已终结返回当前终态；提交时刻未到期返回当前状态；否则实例 `instance.Destroy` 到 `DESTROYED`、写 `EXPIRED` 与 `closed_at` | 掉落 ID；与拾取竞争同一行，只成功一个分支 |

错误语义同 `port` 里其他接口：`*port.Error` 是明确失败（不改资产）；其他错误或 `UNKNOWN` 结果是结果未知，世界保持待处理并用同一幂等键重发或查询。

结果送回循环（`zone.Exec`）可能因任务队列满被拒而丢失（ISS-394）。循环不无限等待：击杀计划、拾取、到期询问和在地掉落加载交出后，超过 `asset_tx.loop_outcome_timeout_ms` 仍未收到结果，就用同一幂等键重新交出；先回来的结果只应用一次，迟到的重复结果不再结算、不再应答玩家、不重复计任务。该值须大于一次提交连同重发的最坏耗时（data-check CFG-X-ASSET-TX）。

## 8. 拾取距离

拾取距离由服务端判定（ISS-215，DEC-2026-160④）：数值写进 `data/config`，世界前置检查用它，并随快照或世界配置下发客户端；客户端列表与自动拾取半径用下发值，没下发时才用前端 3 米兜底。具体数值由 P2-A13 按设计取；设计文档没有明确数值就登记 ISS，不自己编。超距拒 `LOOT_OUT_OF_RANGE`。

## 9. 待定与已知缺口

- 高价值掉落（`GroundDrop.high_value`）按 `data/config/loot/high_value_rules.yaml` 判定（ISS-286，总指挥 2026-12-10：宝品及以上装备、所有兽魂、套装件、唯一件），代码不写死；生成计划时算好存进 `Drop.HighValue`（`world/loot/highvalue.go`，P2-A13）。只影响显示与到期前提示（提前量 `LOOT-GROUND-V1` 的 `ground.high_value_warning_lead_ms`），不改到期时间。
- `ground_drops` 草案只有 `map_id`，没有地图实例（分线）；B06 落迁移时加地图实例列（`LiveDrops` 按地图实例查），在合同变更表登记草案差别。
- 测试账号（P2-B17）打自然怪的掉落来源分类取 `NATURAL` 还是 `TEST`，设计没写，待登记 ISS；裁决前按 `NATURAL`。
- 自然掉落装备的 `original_owner`（07§15.1）何时写入设计没写，待登记 ISS；建议首个拾取者在拾取事务里写入。
- 装备出售负债的存放列不在 `equipment_instances` 草案里，B06 落迁移时决定并登记。
- 归属规则有两处配置：`loot/loot_profiles.ownership`（`FIRST_HIT`/`CONTRIBUTION`）与 `monster/monster_templates.contribution_rule_id`（现值 `first_hit`，没有对应的规则表）。本合同按前者选策略；两者以谁为准、后者指向什么表，待登记 ISS（A12a 开工前）。
- 有效首攻 12 秒释放（10§7）在 `data/config` 里还没有参数，A12a 需经 D 线补配置，不写死。
- 洞天灵粹的审计类型（`kill_loot_audit.roll_kind`）待洞天阶段补。
