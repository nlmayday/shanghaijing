# server/internal/world

归属：A。

世界运行时：zone、移动、可见范围、战斗、AI、刷新。每张地图单写者。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 0. 包

| 包 | 内容 |
|---|---|
| `zone` | 地图循环（P1-A01）：每个地图实例一个 `Zone`，有界命令队列（满了回 `WORLD_BUSY`，不阻塞投递方），按 `world_runtime.tick_hz` 推进；tick 内顺序固定为命令、移动、技能时间轴、效果到期、AI、死亡、同步，由 `Stepper` 实现；只经 `platform/clock` 取时间 |
| `scene` | 一张图的世界状态（P1-A03 起）：实现 `zone.Stepper`，命令阶段处理移动意图，移动阶段推进全部实体；后续阶段（时间轴、效果、AI、死亡、同步）在这里接入 |
| `entity` | 实体表（P1-A03）：玩家、怪物、木桩共用，ID 递增、按 ID 顺序遍历；移动锁定由存活与动作状态得出（DEC-2026-120①） |
| `move` | 移动意图与权威位置（P1-A03）：方向、折线、停步；序号去重；整数毫米、距离按微米精确累计，不漂移；移速只取 `attr.EffectiveMoveSpeed`。上报位置检查（P1-A04）：位移预算桶 `Budget`、每玩家 `Guard`（预算、偏差、转向点采纳、两档违规窗口），参数 `GuardRulesFrom(anti_cheat_rules)` |
| `aoi` | 可见范围（P1-A06）：均匀网格（边长取离开半径），进入、离开半径滞回，整数毫米；每个观察者一份有序可见集合，`Update` 返回进入与离开事件 |
| `mapdata`、`mapdata/nav` | 地图烘焙产物加载、站立与线段判定、安全区与点位查询、寻路（P1-A02） |
| `sync` | 下行汇总（P1-A07）：首帧完整快照，之后每 tick 按观察者合并进入、离开、变化实体的移动、战斗事件与位置纠正成一帧，经 `port.Downlink` 发出；单连接单 tick 字节预算只截移动（由近到远），截掉的下一 tick 补发 |
| `attrs` | 属性聚合接入（P1-A08）：实体来源变化时整体重算（先永久层后战斗层），当前生命灵力经 `attr.FollowMax` 跟随；提供者 `Realm`（裸装加基础暴击与灵力恢复）、`GM`；怪物面板 `Monster`（`matrix.MonsterPanel`）；`Calls()` 计数供“来源不变不聚合”断言 |
| `spawn` | 怪物刷新池（P1-A13）：`PoolsFrom`（`spawn_groups`）、`TemplatesFrom`（`monster_templates`）；`Spawner.Step` 补到存活上限、死亡后按 `RNG_GEN` 在刷新窗口内重生、每小时预算用尽延到下一整点、出生点取刷新圆内合法空点；`Factory` 按模板层级、节点、移速建怪物（`attrs.Monster`）与木桩 |
| `world`（本包） | 正式装配与门面（P1-A16）：`Assemble` 从配置装出每张图的 `scene.Config`（施放机、结算、战斗状态、AI 加寻路、刷新、复活、移动检查、视野与同步、周期快照），`Service` 每张图一个实例，`Join`/`Leave`/`ForceLeave` 经 `zone.Exec` 进循环，存档工作者写 `port.StateStore`。私有试验场（P1-A19，`range.go`、`transfer.go`）：`OpenRange` 为 GM 会话开一个独立地图循环（默认平地 `test_range`，或复制一张在跑地图的几何、不带刷新池），只归开它的会话，空闲 `Options.RangeIdle` 后、`CloseRange` 或会话结束时销毁；跨实例 `Teleport` 与离开实例的规则见 `transfer.go` 文件头与阶段 README 合同变更 |
| `port` | 跨线值类型与接口（P1-S04） |
| `combat`、`combat/api` | 内容接口与拒绝码映射（P1-S06） |
| `combat/hit` | 命中几何与目标合法性（P1-A10）：`Hostile`（玩家对玩家 P1 不可攻击）、施法开始定下 `WarningShape`、提交时用同一形状（`ShapeOf` → `rules/combat.Shape`）按权威位置判定、按距离再实体 ID 选目标 |
| `combat/resolve` | 伤害结算（P1-A11）：从双方面板、目标节点锚点与技能合同组装 `combat.ResolveHit`，`combat.ApplyDamageInto` 护盾先扣再扣生命并写回；`Detail` 带逐步明细、随机记录、面板与公式版本、配置哈希；随机种子为（施法根事件 ID、命中序、用途标签）；自身零分配 |
| `combat/session` | 玩家战斗状态（P1-A11，05§2.2）：`combat_rules.out_of_combat_ms` 的 5 秒与 10 秒窗口，`Engage`、`Expire`、`In` |
| `combat/cast` | 技能施放状态机（P1-A09）：`Book` 取 `bind.TimelineKit` 的合同与功法机制（与时间轴内核同一份），`Machine` 玩家怪物共用，校验、前摇、提交（扣灵力、记冷却绝对到期）、后摇、取消、打断（`combat.Interrupt`）、中止；调试解锁只在会话内存、需构建开关且 GM 会话或试验场（DEC-2026-106①）；技能显示数据 `SkillDisplay` |

## 1. 跨线接口（P1-S04）

接口定义在使用方（`AGENTS.md`§5）。参数与返回的值类型都在 `world/port`，所以 `world` 不导入 `gateway`、`api`、`gmapi`。

| 接口 | 定义在 | 实现方 | 方法 | 用途 |
|---|---|---|---|---|
| `gateway.CommandRouter` | `gateway` | `world.Service` | `Deliver(port.Command) error` | 已鉴权的上行命令按角色投递到所在地图循环；不阻塞，队列满回 `WORLD_BUSY`，不在地图回 `WORLD_NOT_IN_MAP`（P1-B08、P1-A01） |
| `gateway.WorldSessions` | `gateway` | `world.Service` | `Join(ctx, port.JoinRequest) (port.JoinResult, error)`；`Leave(ctx, CharacterID, ConnID, LeaveReason) (LeaveResult, error)`；`ForceLeave(ctx, CharacterID, LeaveReason) (LeaveResult, error)` | 进入、离开、被顶号强制离开的编排（B 调 A；P1-B09–B11、P1-A16）。三者都阻塞调用方的连接协程，不阻塞循环；`Leave` 只在连接仍绑定该角色时生效，`ForceLeave` 不看连接；离开都先快照、存档完成再返回 |
| `port.Downlink` | `world/port` | `gateway.Conns` | `Send(ConnID, Outbound) error`；`Disconnect(ConnID, pb.ErrorCode, detail)` | 循环向连接下发；不得阻塞，慢客户端队列满即断开（P1-B07）；违规断开会话（P1-A04） |
| `port.StateStore` | `world/port` | `persist.WorldStateStore` | `Load(ctx, CharacterID) (CharacterState, found bool, error)`；`Save(ctx, CharacterState) (applied bool, error)` | 角色世界态读写（`persist/README.md`§5.6）。只在循环外调用：`Load` 在 `Join` 的调用方协程，`Save` 在存档工作协程；无行与数据库错误区分；旧快照不覆盖新快照 |
| `gmapi.WorldDebugger` | `gmapi` | `world.Service` | `SpawnMonster`、`PlaceDummy`、`SetAttributes`、`Teleport`、`ClearCooldowns`、`SetInvincible`、`UnlockSkills`、`SwitchManual`，以及开关私有试验场的 `OpenRange`、`CloseRange`（DEC-2026-110）：`(ctx, port.GMCaller, *pb.XxxRequest) (*pb.XxxResponse, error)`；`SubscribeCombatLog(ctx, GMCaller, req, sink func(*pb.SubscribeCombatLogResponse) error) error` | GM 调试命令，`world` 一律转成调试命令投递到目标地图循环（P1-D07）；每秒伤害由 `gmapi` 从日志算，不进本接口 |
| 试验场观测与控制（P1-A20，待 D 线并入 `gmapi.WorldDebugger` 并接路由） | `gmapi` | `world.Service` | `GetSettlementDetails`、`GetAttributeSources`、`SetRangeTime`、`SetRangeRandom`、`ExportRangeRecord`、`ReplayRangeRecord`：`(ctx, port.GMCaller, *pb.XxxRequest) (*pb.XxxResponse, error)`；`SubscribeCombatEvents(ctx, GMCaller, req, sink func(*pb.SubscribeCombatEventsResponse) error) error`（消息在 `world_range.proto`） | 结算明细（逐步因子与加项、面板版本、公式版本、配置哈希、种子，TR-14）、属性来源（TR-15）、事件流（TR-19）、暂停单步倍速（TR-20）、固定种子与强制暴击（TR-21）、重放记录的导出与离线重放。都要 GM 会话；控制、明细、事件流、导出只对本会话的试验场，普通地图回 `GM_RANGE_ONLY`；`SubscribeCombatLog` 也要 GM 会话 |
| `telemetry.Emitter` | `telemetry` | `telemetry.Nop`（P1-D10 换成正式实现） | `Emit(telemetry.Event) error` | 埋点发送，不阻塞。`Event` 由产生方填，`Envelope` 由 D 线补全事件 ID、环境、构建、配置哈希 |

错误：玩家可见的失败返回 `*port.Error{Code, Detail}`，调用方用 `port.CodeOf(err)` 取错误码；没有码的错误一律按 `INTERNAL`。空实现返回包着 `errors.ErrUnsupported` 的错误。

编译期断言：`world.Service` 满足 `gateway`、`gmapi` 接口的断言放在 `gateway/contract_test.go`、`gmapi/contract_test.go`（`world` 不能导入它们）；`persist`、`gateway`、`telemetry` 的断言在各自实现文件里。

## 2. 公式库调用面（P1-S04）

世界运行时只通过下表的函数用 P0 公式库，不另写公式（`AGENTS.md`§4）。参数结构由 `gamedata/bind` 从正式配置生成：`bind.Bind(src)` 得 `Bundle`（含 `attr.Params`、`combat.Params`、`skill.Params`），`bind.Timeline(src, b)` 得时间轴机制，`bind.BindWorldRuntime`、`BindWorldNet`、`BindAntiCheat` 得世界参数集。随机一律经 `contract.Streams`（线上传 `contract.PlatformStreams{}`），时间一律是 `num.Millis`（服务端毫秒）。

数值类型（`rules/num`）：`Millis`（毫秒）、`Millimetres`（毫米）、`BPS`（万分比）、`RatioFP`（定点倍率）、`Rounding`（取整方式）。表中未列出的类型都在所列包内。

### 2.1 属性（`rules/attr`）

| 函数 | 输入 | 输出 | 何时调用 |
|---|---|---|---|
| `Collect(providers []SourceProvider)` | 实体的全部来源提供者 | `[]Source, error` | 属性待重算的实体，每步最多一次（规则 A1） |
| `Aggregate(p Params, layer Layer, sources []Source, ctx Context)` | 参数、层（永久/战斗）、来源、境界与场景上下文 | `Aggregated, error`（带来源明细的 `Panel` 与定长 `Snapshot`） | 同上；先永久层后战斗层（规则 A2） |
| `WithCombatSources(p, s Snapshot, extra []Source, ctx)` | 永久层快照、战斗来源 | `Snapshot, error` | 只有战斗来源变化时 |
| `ApplyConditions(p, s Snapshot, ctx)` | 快照与本次结算的条件标签 | `Snapshot, error` | 每次结算前，条件来源按当时标签计入（规则 A4） |
| `FollowMax(current, newMax int64)` | 当前值、新上限 | `int64` | 面板替换时当前生命、灵力跟随上限，只此一处（规则 A3） |
| `EffectiveMoveSpeed(s Snapshot)` | 快照 | `int64`（毫米/秒） | 移动预算与路径校验（P1-A04、A05） |
| `RestoreShare(full int64, bps BPS)` | 上限、恢复比例 | `int64`（向下取整，至少 1） | 复活恢复生命与灵力（P1-A15） |
| `RegenMP(mp, mpMax, regenBPS, elapsed, carry)` | 当前与上限灵力、`MP_REGEN`、经过毫秒、余数 | 新灵力、新余数 | 每 tick 效果阶段（P1-A08） |
| `realm.Anchors(p, node)`、`realm.NakedSources(p, node, class)` | 境界参数、节点、门派 | 锚点；裸装来源 | 角色进图、突破时换 `attrs.Realm`（P1-A08） |
| `realm.CharacterSources(p, node, class, base)` | 境界参数、节点、门派、基础暴击与灵力恢复 | 裸装加三条基础来源 | `attrs.Realm` 与 `sim` 同调（P1-A09 收拢） |
| `matrix.MonsterPanel(p, tier, anchors)` | 怪物层级与节点锚点 | 生命、防御、攻击上下限、普攻周期 | 怪物生成（P1-A08、A13） |

### 2.2 伤害、护盾、持续伤害（`rules/combat`）

| 函数 | 输入 | 输出 | 何时调用 |
|---|---|---|---|
| `StepOrder()` | — | `[]Step` | 装配时与 `Params.StepOrder` 核对 |
| `ResolveHit(p Params, in HitInput, s contract.Streams)` | 攻防快照、技能系数与固定值、伤害类型、场景、可格挡、可暴击、步骤顺序、可复用缓冲 | `HitResult, error`（逐步明细、随机记录、面板与公式版本、配置哈希） | 一切直接命中（规则 D1） |
| `ApplyDamage(p, hit HitResult, target TargetState)`、`ApplyDamageInto(…, buf *ApplyBuf)` | 命中结果、目标生命与护盾（可复用缓冲） | `DamageApplied, error` | 紧接 `ResolveHit`；世界运行时用带缓冲的版本（P1-A11） |
| `ResolveShield(p, in ShieldInput, target TargetState)` | 施放者与目标快照、系数、固定值、最大生命比例、种类、到期时间 | `ShieldResult, TargetState, error` | 护盾（P1 护盾、单盾上限） |
| `HitTerms(p, in HitInput, hit HitResult)`、`ShieldTerms(p, in ShieldInput, res ShieldResult)`、`Reconstruct(terms)` | 一次结算的输入与结果（持续伤害用 `DotInstance.HitInput`） | `[]Term`（每步 `value = 上一步 × Factor + Add`） | 结算明细的逐步因子（规则 D2，P1-A20）：按需生成，不在命中热路径上 |
| `ExpireShields(target TargetState, at Millis)` | 目标状态、当前时间 | `TargetState` | 每步效果到期阶段 |
| `NewDot(source, statusID, attacker Snapshot, coef RatioFP, flat, appliedAt, duration, interval Millis)` | 挂上时快照的攻击方 | `DotInstance` | 挂持续伤害（幼蛇毒、剑阵区域） |
| `RefreshDot(old, fresh DotInstance)` | — | `DotInstance, error` | 同源重复挂上 |
| `DotInstance.TicksUntil(t)`、`TotalTicks()` | — | `int64` | 跳数按 `floor` 计（TC-DOT-001） |
| `DotTick(p, d DotInstance, in DotTickInput, s Streams)` | 本跳目标快照与场景 | `HitResult, error` | 每跳，随后 `ApplyDamage` |
| `ThreatOfDamage(hpDamage)`、`DecayThreat(p ThreatParams, h, n)`、`TakesOver(p, cur, cand)` | 有效生命伤害、衰减间隔数、当前与候选仇恨 | `int64`、`bool` | 怪物仇恨（10§4，P1-A14；治疗、承伤、固定仇恨项 P2） |
| `CompareOrder(a, b OrderKey)`、`SortEvents([]OrderKey)` | 同刻事件键 | 顺序 | 同一步内事件稳定排序（可重放） |
| `InWindow(start, length, t)`、`Expired(end, t)` | 毫秒 | `bool` | 受击窗口与到期判定 |
| `Shape.Contains(p)` | 单体、圆形、扇形、矩形（整数毫米、千分之一度） | `bool`（边界算内） | 提交时命中判定（P1-A10）；时间轴内核 P1-A21 同调 |

### 2.3 状态与打断（`rules/combat`）

| 函数 | 输入 | 输出 | 何时调用 |
|---|---|---|---|
| `LookupStatus(p, id string)` | 状态 ID | `StatusDef, error` | 挂状态前查定义 |
| `StackStatus(p, cur []ActiveStatus, in ActiveStatus)` | 现有状态、新状态 | `[]ActiveStatus, error` | 挂上、叠层、刷新（护盾、霸体、破绽、剑气） |
| `ConsumeStatus(p, cur, statusID, source string)` | — | `out, gone, ok, error` | 消耗门派资源态（断岳消耗破绽） |
| `EndStatuses(p, cur, ev EndEvent)` | 结束事件（到期、脱战等） | `[]ActiveStatus, error` | 每步效果到期、脱战 |
| `ClearOnDeath(p, cur)`、`ClearOnMapChange(p, cur)` | — | `[]ActiveStatus, error` | 死亡、换图 |
| `DefaultInterruptible(p, windup Millis, basic, notInterruptedByHits bool)` | 前摇 | `bool` | 施放开始判可否打断 |
| `InterruptPowerOf(p, statusID)`、`Interrupt(p, in InterruptInput)` | — | `int`；`InterruptResult, error` | 前摇段受到打断 |

P2 起才用（P1 不调用）：`ResolveHeal`、`SpendRecovery`、`ResolveLifesteal`、`ApplyControl`、`Cleanse`、`EvaluateTriggers`、`ValidateTriggers`、`ValidateTriggerGraph`。

### 2.4 技能（`rules/skill`）

| 函数 | 输入 | 输出 | 何时调用 |
|---|---|---|---|
| `ValidateContract(p Params, c Contract)` | 技能合同 | `error` | 配置装载时 |
| `ValidateBar(p, lo build.Loadout)` | 技能栏 | `error` | 进入世界、GM 解锁或切功法后 |
| `StartCast(c Contract, at Millis)`、`StepCast(c, st CastState, now Millis)`、`InterruptCast(st, now)` | 合同、施放状态 | `CastState`；`CastStep`；`CastState, bool` | 施放状态机的阶段推进（P1-A09） |
| `ManaCost(p, c)` | — | `int64, error` | 提交点扣灵力 |
| `FinalCooldown(p, c, reduction BPS)`、`CooldownEnd(p, c, reduction, commitAt Millis)`、`CooldownReady(end, now)` | — | `Millis`；`Millis`；`bool` | 提交点开冷却；冷却存绝对到期 |
| `BasicInterval(p, base Millis, attackSpeed BPS, animationFloor Millis)` | — | `Millis` | 普攻间隔底线 |

### 2.5 功法机制（`rules/combat/timeline`）

运行时复用 `timeline.Mechanics`（由 `bind.Timeline` 绑定）描述的门派资源、技能修正与触发效果，按同样的数据解释破绽、剑气等机制（P1-A09、P1-A21），不另写一份。`timeline.Run`、`Metrics` 是仿真入口，运行时不调用。

### 2.6 不在调用面内

`combat.ExpectedHit`、`skill.ComputeEfficiency`、`ManaSustain`、`SkillStatic`、`BudgetCheck`、`BudgetCoefficient` 与 `rules/combat/matrix`、`rules/{loot,item,forge,soul,econ,realm,pk}`：工作台、仿真与 P2 以后的业务域用。运行时需要新的公式时，先在 `rules` 加（A 线），再加进本表。

## 3. 内容接口（P1-S06）

`world/combat/api` 是 F 线行为模块接入内核的唯一接口（`docs/architecture/combat-and-items.md`§5–§7）。它只导入 `rules`，不含世界循环的任何类型。

| 名字 | 说明 | 实现方 |
|---|---|---|
| `SkillBehavior` | `Validate`（施放前，返回 `*Rejection` 拒绝；原因经 `world/combat.RejectCode` 映射成 `SKILL_*` 错误码，条件不满足为 `SKILL_CONDITION_UNMET`，DEC-2026-110）、`OnCommit`、`OnHit(target)`（取代该目标的通用结算，调 `ctx.SettleDefault` 保留）、`OnTick(tick)`、`OnEnd(outcome)` | F 线 `content/`；`api.BaseSkill` 是只做通用结算的基座 |
| `EffectHandler` | `OnApply`、`OnTick`、`OnExpire(reason)`、`OnHit`、`OnTakeHit`、`OnKill`、`Sources(inst, buf) []attr.Source`（规则 D3 第 1 种） | F 线；`api.BaseEffect` 为空基座 |
| `Context` | 读：`Now`、`Self`、`Position`、`Alive`、`Stacks`、`HasTag`、`Skill`、`Effect`；取目标：`Targets(TargetQuery, buf)`；结算：`SettleDefault`、`Damage`、`Shield`、`Heal`（P2）；状态：`ApplyEffect`、`RemoveStatus`、`AddSchoolResource`；`Displace`（`ErrDestinationBlocked`，SEC-003）、`SpawnZone`、`AddThreat`、`Emit` | A 线内核（P1-A17）；`combattest` 用同一实现 |
| `Registry` | `RegisterSkill(BehaviorID, …)`、`RegisterEffect(HandlerID, …)`（空键、空值、重复键报错）、`Skill`、`Effect`（空键不命中 = 走通用）、`SkillKeys`、`EffectKeys`（配置校验用） | 本任务已实现；`cmd/shj-gameserver` 装配后交给 `world.Deps.Behaviors` |
| `combattest.Fixture` | 搭场景（`Caster`、`Dummy`、`Monster`）、推进时间（`Cast`、`Move`、`Advance`）、观察（`HP`、`MP`、`Position`、`Stacks`、`CooldownEnd`、`Hits`、`Events`）、断言（`AssertFormula`、`AssertStacks`、`AssertPosition`、`RunCase`） | A 线 P1-A18；目前 `New` 直接让测试失败 |

结算规格只带 `SettleRef`（技能行或效果行），系数、固定值、伤害类型、可否暴击都由内核从配置读；结果是副本，改了不影响世界（规则 D3）。`Context` 与传入钩子的值只在调用期间有效。

导入方向（`shj-check imports`，`platform/importcheck` 的真实目录测试）：`content` 只导入标准库、`world/combat/api`、`rules`、`platform` 与 `content` 内的包，测试另可导入 `combattest`；`internal/` 下 `content` 以外的包都不能导入 `content`，只有 `cmd` 能。`shj-check forbid` 覆盖 `content`。

客户端表现注册接口在 `web/src/world/fx/`：`types.ts`（`FxCue`、`FxModule<Stage>`、`FxLoader`、`FxRegistry`）、`registry.ts`（`createFxRegistry(loaders, fallback, onLoadError)`：按表现键懒加载，找不到或加载失败用默认表现，每个键只加载一次）。
