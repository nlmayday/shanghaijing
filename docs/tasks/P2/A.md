# P2 A 线：世界与战斗（服务端）

本阶段目标：把战斗运行时从“剑修加三种普通怪”扩到四门派 32 个技能和完整的状态系统，加上精英、稀有怪、区域妖王、击杀结算、地面掉落与拾取、多地图和回城。

拥有目录：`server/internal/world/**`、`server/internal/rules/{attr,combat,skill,loot}/**`、`proto/shj/v1/world*.proto`。需要表结构时在 B 线文件末尾的“他方请求”登记。

共同约定：

- 技能、状态、怪物行为全部数据驱动。不按技能 ID 或怪物 ID 写分支；确需特例的写进 `server/internal/world/combat/SPECIAL_CASES.md`，说明原因和以后怎样消除。
- 世界循环内不访问数据库。凡是改变物品、灵石、修为的事，都通过 P2-S04 的接口交给 B 线提交，提交成功后才改内存视图。
- 随机数只从 `platform` 的三条随机流取，按 P2-S05 的派生规则。
- 玩家之间仍不结算伤害（P4 才开）。治疗、护盾、净化可以作用于其他玩家。

## 任务

> P2-A07、P2-A08 已移到 F 线，编号改为 P2-F03、P2-F04；P2-A06 里的技能部分拆到 P2-F02。技能、装备效果与神通的逐个实现归 F 线（`F.md`），本线只做引擎和上下文能力。

- [x] **P2-A01 状态容器与状态字典**（M；依赖 P2-S02）
  - 依据：`02_requirements/05`§7.0.1、§2.2；`05_technology/02`§1.1“世界态”一行；`06_data/04`§5.3“状态”字段组；`06_data/03`§4 的 `combat.effect.applied`；FR-CBT-004
  - 测试先行：
    - [x] `world/combat/status`：状态字典里每一类各一例，断言来源、持续时间、叠加方式与配置一致
    - [x] 叠加规则四种：同组取最高（减速、禁疗）、同源刷新不补跳（毒蚀）、同名同源刷新且同名异源取最高（属性增益）、按层数与持续时间（门派资源态）
    - [x] 到期：到时移除并通知；死亡时按状态各自的“死亡处理”清除；脱战时清除门派资源态
    - [x] 换图与离开世界：按状态各自的“换图处理”清除或保留
    - [x] 存档与恢复：状态保存绝对到期时间，离线后进入时已过期的不恢复，未过期的按剩余时间恢复
    - [x] 未在状态字典登记的状态 ID 出现在技能配置里时，加载失败
    - [x] 把 P1 的护盾、霸体、门派资源态、持续伤害迁到本容器后，P1 的全部战斗测试仍然通过
  - 实现：
    - [x] 每个实体一个状态容器；状态带来源实体、来源技能、创建事件 ID、层数、到期时刻
    - [x] 发 `combat.effect.applied`（层数前后、持续时间）
  - 完成标准：测试通过；`BenchmarkStatusTick` 一个实体带 20 个状态时单次更新不超过 2 微秒
  - 进展（2026-12-08）：
    - 状态字典沿用 `data/config/skill/status.yaml`（Schema `data/schema/skill/status.schema.yaml`，06_data/04§5.8：`status_id、category、stack_rule、dispel_level、end_rules、death_map_change{on_death,on_map_change}、dr_group、interrupt_power、super_armor_immune、knockback、max_stacks`），本任务没有改表。持续时间仍在 `skill/effects.duration_ms`。
    - 新包 `server/internal/world/combat/status`：`Container{Effects, Shields}` 嵌在 `entity.Combat` 里（`entity.Effect`、`entity.HitCount`、`entity.ID` 改为该包类型的别名）。`Add` 按字典叠加（调 `rules/combat.StackStatus`，同源刷新 DOT 保留排程与已跳数）；`Update` 是效果阶段的整次更新（DOT 到期跳、定时处理器跳、到期移除、护盾到期，零分配）；`ClearOnDeath`、`ClearOnMapChange` 按各行 `death_map_change`；`EndBy` 按 `end_rules`（脱战清除改为按 `OUT_OF_COMBAT` 结束规则，不再按分类）；`Export`、`Restore` 存取绝对到期时间。
    - 迁移：护盾（`Shields` 进容器，死亡、换图按字典 SHIELD 行处理）、霸体、门派资源态、持续伤害、处理器与被动实例全部走容器；场景的效果阶段、死亡、脱战、离开世界与进入恢复都改调容器。死亡清除的处理器实例照 P1 不发 `OnExpire`（`TestEffectHitHooks` 断言如此；`api.EndDeath` 已定义但未用，是否该发见待裁决④）。HIGHEST、同名异源取最高比较的量取效果行 `flat_value`（原来没传，恒为 0）。
    - 技能书加载（`cast.NewBook`）对 `skill/effects.status_id` 未登记的行报错。`combat.effect.applied` 已在 `telemetry/events.yaml` 登记并在施加时发出（层数前后、持续时间），本任务未改。
    - 存档：`port.CharacterState.Statuses`（`port.Status`，绝对到期时间、`FromSelf`）由 `StateOf` 填入、`Join` 恢复，跨实例移动在进程内带过去；首发状态全部 REMOVE（DEC-2026-072），所以现在实际为空。
    - 基准：`BenchmarkStatusTick` 约 290 ns/op、0 次分配（M4 Pro）。
    - 待接与待裁决：①持久化 `Statuses` 需要 B 线在 `character_world_state` 加列并在 `persist/worldstate.go` 读写（现在 persist 不存，进程重启或重新登录时丢失；首发全 REMOVE 不影响）；②换图保留的 DOT、处理器实例、护盾量怎样跨图，原文没写（首发没有 KEEP 行，暂不导出）；③`rules/combat.Shield` 不带状态 ID，护盾的死亡与换图处理暂按字典里全部 SHIELD 行一致处理（现在只有 `shield` 一行）；④死亡与换图清除时处理器实例要不要收到 `OnExpire(DEATH/MAP_CHANGE)`，原文没写，现按 P1 不发。

- [x] **P2-A02 控制、递减、霸体、击退与打断**（M；依赖 P2-A01）
  - 依据：`02_requirements/05`§7.0、§7.0.1、§7.1、§10.2“控制抗性”一行；FR-CBT-002、FR-CBT-004
  - 测试先行：
    - [x] 1.2 秒硬控、抗性 20%、连续四次：实际时长 0.96、0.48、0.24 秒，第四次免疫（TC-CC-001）
    - [x] 最后一次同组硬控结束后满规定时间，递减重置
    - [x] 硬控组、定身组各自独立递减；震慑算硬控组
    - [x] 霸体：免疫硬控与击退，不免疫定身、减速、伤害；霸体中受硬控时控制不生效但打断判定照常进行
    - [x] 击退：默认距离，不穿地形，撞墙即停；同一目标规定时间内只生效一次；不进入硬控递减
    - [x] 打断来源：硬控与击退能打断可打断的前摇；普通伤害、持续伤害、减速、定身不能
    - [x] 被硬控时不能移动和施放；被定身时不能移动但能攻击和施放
    - [x] 控制的最低有效时长不低于配置下限
  - 实现：
    - [x] 递减组状态机（按组记录次数与重置时刻）
    - [x] 强制位移走 P1 的位移校验（不穿墙）
  - 完成标准：TC-CC-001 在运行时路径上通过
  - 进展（2026-12-25）：
    - 配置原已齐全，本任务没有改表：`combat_rules.control_dr`（递减序列、`reset_ms` 8000）、`control_dr.min_effective_ms` 100、`cap.tenacity.*`、`status.knockback{default_distance_m 1.5, same_target_window_ms 2000}`、各状态的 `dr_group`、`interrupt_power`、`super_armor_immune`。
    - 公式：`rules/combat.ApplyControlTo`（原地更新调用方持有的递减状态，组已存在时零分配；`ApplyControl` 改为复制后调它）、`KnockbackGoal`（背离来源，来源与目标重合时按来源朝向）。
    - 递减状态在 `entity.Combat.CC.DR`（`entity.Control`，按组记次数与最后结束时刻、上次击退时刻），比控制实例活得久；`CC.Hard/Root/Silence/Disarm` 每次容器变化时由容器重新推导（`scene.controlLocks`）。
    - 运行时：`scene/control.go` 的 `applyControl` 接管全部控制状态（技能目标效果、`Context.ApplyEffect`、试验场 `ApplyStatus`），取代原来的 `errControlLater`。打断判定与控制是否生效分开：`interrupt_power>0` 就走 `Scene.Interrupt` 和读条打断，霸体不挡；递减免疫、击退窗口挡掉的控制不打断（ISS-324① 总指挥 2026-12-25 裁定）；`Scene.Interrupt` 去掉了 P1 的“霸体不打断”（05§7.0：霸体不自动免疫打断），`TestContextSuperArmor` 的断言随之改。
    - 击退走 `combat.Land`（P1 位移校验，撞墙停在墙前最后可站立点），玩家收到 `DISPLACEMENT` 纠正；`Scene.knockback` 留给 P2-A06 的上下文能力调用。
    - 锁定：硬控、定身都让 `Lock()` 为 `Locked`、`MoveLocks` 带 `HARD_CONTROL`（proto 注释已含定身，未改协议）；硬控拒绝一切施放，沉默拒绝技能、缴械拒绝普攻（ISS-324②），定身可以施放。怪物 AI 走同一套 `Lock()` 与 `Submit`。
    - 基准：`BenchmarkApplyControlTo` 约 131 ns/op、0 分配；`BenchmarkControlLanding`（运行时整条，含遥测）约 3.2 µs/op、2 次分配（来自 `combat.effect.applied` 的遥测与事件流，原有路径）。

- [x] **P2-A03 治疗、护盾容量、吸血与五秒恢复预算**（M；依赖 P2-A01）
  - 依据：`02_requirements/05`§6.1–§6.4、§10.3；`06_data/03`§4 的 `combat.heal.applied`；FR-CBT-001、FR-CBT-004
  - 测试先行：
    - [x] 治疗样例：理论治疗 166.32，目标只缺 100 生命时实际治疗 100（TC-HEAL-001，用测试场景夹具设场景系数）
    - [x] 五秒窗口内依次恢复 20% 与 15% 最大生命，第二次只生效 10%（TC-REC-001，夹具设窗口上限）
    - [x] 已有 35% 最大生命的异类护盾，再生成 12%：只生成 5%（TC-SHIELD-001）
    - [x] 护盾吸收后只损失 100 生命，吸血 10%、效率 0.5：吸血 5（TC-LS-001，夹具设效率）
    - [x] 同类护盾取较高剩余值；异类护盾按最早到期优先消耗
    - [x] 过量治疗不转护盾、不计贡献；治疗默认不暴击
    - [x] 同一目标 1 秒内收到多个不同施术者的范围治疗：按来源数递减，再过五秒预算
    - [x] 普通野外场景的治疗系数与恢复上限读 `combat_rules.scene_modifiers`
  - 实现：
    - [x] 调 `rules/combat` 的治疗、护盾、吸血函数；每个实体一个滚动五秒恢复窗口
    - [x] 发 `combat.heal.applied`（原始值、有效值、过量、被预算截掉的量）——2026-12-08 已在 `telemetry/events.yaml` 登记（原文四个字段必填，effect_id、source_entity、target_entity、map_id 可选并注明待设计补表；测试 `TestP2A03HealEvent`）
  - 完成标准：四条 TC 在运行时路径上通过；`BenchmarkHealResolve` 单次不超过 5 微秒
  - 进展（2026-12-08）：
    - 新文件 `world/scene/heal.go`：即时 HEAL 行走 `combat.ResolveHeal`（基数 = `flat_value` + floor(目标最大生命 × `max_hp_ratio_bps`)），结果写目标 HP 与 `entity.Combat.Recovery`（每实体一个滚动五秒窗口），发 `combat.heal.applied`（raw、effective、overheal、budget_clipped 及来源、目标、效果、地图）。范围治疗的来源序号按 `entity.Combat.AreaHealers`（`aoe_falloff.same_target_window_ms_ref` 内按到达顺序，同一施术者沿用原序号）。`applyEffect` 与 `kctx.Heal` 不再返回 ErrUnsupported。
    - 吸血接在 `strike` 的 `damaged` 之后：按 `HPDamage`（护盾吸收的部分不算），普攻用 `BASIC_LIFESTEAL`；衍生结算（触发深度 > 0）不吸；多目标按命中序号区分首目标；过五秒预算。
    - 为 P2-A16 铺路：按最大值比例、定时跳的 HEAL 行（`max_hp_ratio_bps` 或新读的 `max_mp_ratio_bps`，加 `duration_ms`、`tick_interval_ms`）施加时用 `PotionTotal` 定总量（`POTION_BONUS` 截到 0–100%），作为 `status.Regen` 实例进容器；`Container.Update` 把到期的跳放进新的 `Due.Regens`，每跳 `PotionTickAt` → `PotionGrant`，HP 跳再过 `SpendRecovery`，MP 跳不过。打断（新导出 `Scene.EndEffect`）或死亡（容器死亡清除）后剩余的跳作废。`Scene.ApplyEffect` 导出给 A16 与测试直接施加效果行；使用流程、冷却、`use_closed` 未动。
    - 护盾容量、同类取高、异类最早到期先耗沿用 `ResolveShield`/`ApplyDamage`，补了运行时路径测试。
    - 基准：`BenchmarkHealResolve` 约 520 ns/op（M4 Pro）。
    - 待接与待裁决：①`combat.heal.applied` 需要在 `telemetry/events.yaml` 登记（字段 effect_id、source_entity、target_entity、raw、effective、overheal、budget_clipped、map_id），否则线上入库会按未登记拒收；②治疗用哪一行场景系数：现按“地图战斗场景，否则目标在玩家战斗状态时 PVP、不在时 PVE”，原文 §6.1 没写给队友加血时怎样选行；③即时治疗的最大生命比例取整，现按 floor；④技能吸血要“授权的直接技能”，配置里没有授权字段，现在技能吸血一律为 0；怪物技能没有 route，怪物普攻也不算普攻吸血；⑤技能里的 HEAL 行（`bcd_a2_heal` 等）的目标选择（给谁加）要 F 线的模块或目标规则，通用行为仍不施加 HEAL 行；按系数定时跳的 HEAL（`bcd_h1_field` 区域持续治疗）仍返回 ErrUnsupported，归 P2-A04；⑥药品阶差折算需要物品境界，A16 传入前按 1 计；定时治疗实例换图时随容器按 REMOVE 清除。
    - 裁决落地（2026-12-08，ISS-271、ISS-272 总指挥裁决）：
      - ISS-271③：死亡清除（`deaths`）与离图（`Scene.Leave` 新调 `endOnLeave`：先导出，再清 on_map_change 为 REMOVE 的状态与全部处理器实例）时处理器收到 `OnExpire(DEATH / MAP_CHANGE)`。这两个原因只做清理：`OnExpire` 运行期间内核拒绝一切结算调用（`SettleDefault`、`Damage`、`Shield`、`Heal`、`ApplyEffect`、`SpawnZone`），返回新的 `api.ErrCleanupOnly`，嵌套钩子同样拒绝；`EffectHandler.OnExpire` 接口注释写明。测试 `TestCleanupExpireSettlesNothing`（两种原因下处理器尝试全部结算，均被拒、无任何结算）；`TestEffectHitHooks` 原“死亡时不发”的断言按裁决改为“发 OnExpire(DEATH)、无结算”。
      - ISS-271①：标为“换图保留”的持续伤害、护盾剩余量、处理器实例跨图随 P2-A14 实现；口径写进 `endOnLeave` 与接口注释，测试待办 `TestKeepAcrossMapsCarriesTimedState`（t.Skip，指向 P2-A14）。现在只导出普通状态，处理器实例离图一律按 MAP_CHANGE 到期。
      - ISS-272①：补 `TestAllyHealSceneByTarget`（治疗者在玩家战斗、队友不在→PVE 行；反之→PVP 行），实现原本一致，未改。
      - ISS-272③：技能表 schema 加 `lifesteal_authorized`（布尔，默认 false），绑定进 `skill.Contract.LifestealAuthorized`（JSON 为 false 时省略，金样不变），接进 `ResolveLifesteal` 的 `Authorised`；怪物发起的命中（怪物技能、怪物普攻）一律不吸。测试 `TestContractLifestealAuthorizedBinds`、`TestSkillLifestealNeedsAuthorization`、`TestMonsterNoLifesteal`。逐技能数据由 F 线填写（需在 F.md 他方请求登记，A 线未填数据）。

- [x] **P2-A04 持续伤害、区域效果与净化**（M；依赖 P2-A01、P2-A03）
  - 依据：`02_requirements/05`§7.0.1 末段、§8；`02_requirements/04`§7.2 的回春术与§7.3 毒经炼气一行；FR-CBT-004
  - 测试先行：
    - [x] 持续伤害在提交时锁定攻击与输出增幅；目标防御、易伤、场景在每跳读取当时的值
    - [x] 5 秒、每秒一跳的区域，目标 2.5 秒离开：命中 2 跳（TC-DOT-001）
    - [x] 首跳在一个完整间隔之后；同源刷新持续时间但不补发跳数
    - [x] 持续伤害不暴击、不吸血、不触发派生
    - [x] 区域类减速：离开区域立即移除；多个减速取最高不相乘
    - [x] 区域类治疗：同一技能多个施放者同阵取最高
    - [x] 普通净化每次只移除 1 个可净化状态，选择顺序固定：先过滤不可净化的，再取剩余时间最长的，再取创建事件 ID 最小的
    - [x] 净化不能移除硬控、定身、霸体、门派资源态
  - 实现：
    - [x] 把 P1 的地面持续区域通用化：伤害、治疗、减速、挂状态四种区域效果，目标上限按每跳计
    - [x] 净化效果原语
  - 完成标准：测试通过；TC-DOT-001 对伤害区域和治疗区域都成立
  - 进展（2026-12-25）：
    - 区域原语 `world/scene/zones.go`、`area.go`：`Scene.SpawnArea(t, owner, AreaSpec{Effect, Apply, Skill, Shape})`，施放的通用提交与 `Context.SpawnZone`（`api.ZoneSpec` 只增 `Apply` 字段）都走它。区域种类由效果行定：带跳、无状态的 DAMAGE 行打伤害，HEAL 行（非按最大值比例）治疗友方，带跳无状态的 TAG 行只跳、由 `Apply` 行每跳挂状态，状态结束规则含 LEAVE_AREA 的行（减速、`in_poison_field`）是区域减速：每个循环步移动后按区域内目标持有、离开当步移除。目标上限取技能 `max_targets`，每跳按距离再按实体 ID 选；敌对类跳过安全区与归位怪。施放带伤害或治疗区域时，同技能里结束规则含 LEAVE_AREA 的行改为同形区域，不再挂到施法者身上（`wly_f1_slow`、`e02_slow` 原来挂给自己）。同技能治疗区域按 `rules/combat.AreaHealPotency` 只取最高。怪物技能（E02）走同一条施放提交路径，P2-A10 直接用。
    - 净化 `world/scene/cleanse.go`：`handler_id: normal_cleanse` 是内核原语（`cast.HandlerNormalCleanse`，注册检查不要求内容模块提供），每次移除 `flat_value` 个，选择用 `rules/combat.Cleanse`，结束原因新 `api.EndCleanse`。与 HEAL 行一样，通用行为不从施放里施加，由模块选友方后 `Context.ApplyEffect`。
    - 配置：未新增。毒经炼气的 `TARGET_IN_POISON_FIELD` 要毒雾里的敌人带 `in_poison_field`（LEAVE_AREA），内核已支持（一行 status_id 为 `in_poison_field` 的效果行与 `bcd_a1_field` 同技能即成区域标记，`TestAreaPoisonFieldMark`），但正式配置里还没有这一行；加这一行会改变 `gamedata/bind` 的丹修时间轴金样（仿真口径），归 P2-F03 连同仿真复核一起加（待在 F.md 他方请求登记）。
    - 基准：`BenchmarkAreaTick`（8/32/128 目标约 87 µs / 368 µs / 1.9 ms，含测试桩的伤害明细复制），`BenchmarkAreaTargets` 选目标 0 分配（M4 Pro）。
    - 临时口径登记 ISS-328。

- [x] **P2-A05 派生触发上限、稳定事件序与随机流分流**（M；依赖 P2-A01）
  - 依据：`02_requirements/05`§3.3、§4.4、§8.1；`05_technology/01`§4 第 5 条；FR-CBT-005、FR-CBT-006
  - 测试先行：
    - [x] 一次暴击普攻同时满足两个触发源，其中一个的派生伤害再次暴击：两个触发源各结算 1 次，派生伤害不再触发任何效果（TC-TRIG-001）（`scene` `TestTriggersTCTRIG001Runtime`，强制暴击下普攻与两条派生都暴击；已有内核首跑即绿）
    - [x] 同一根事件、同一触发源对同一目标只触发 1 次；多目标技能对不同目标各触发 1 次（`TestTriggerOncePerTargetPerRoot`：破军斩打两个目标、每个目标两次结算，声明 1 秒间隔的触发源两个目标各 1 次；间隔只在根事件之间算，与规则层 `EvaluateTriggers` 一致）
    - [x] 触发源未声明间隔时用默认间隔；单角色每秒派生结算超过上限的部分丢弃并记日志，不排队（`TestTriggerDefaultInterval`：两名攻击者同一 tick 两个根事件只触发 1 次，过 `trigger.default_icd_ms` 后再触发；`TestDerivedRateCapLogged`：超出的丢弃、Warn 日志带实体、角色、根事件、触发源，不算行为失败，`Scene.DerivedDropped` 计数）
    - [x] 每个派生事件带根事件 ID；持续伤害、转移伤害、派生伤害本身不作为根事件（`TestDerivedEventsCarryRoot`：派生伤害用根事件 ID 和自己的命中序号取随机，派生状态实例带根事件；`TestPeriodicSettlementsAreNotRoots`：持续伤害与处理器跳动的结算不调命中类触发，带挂上它的施放的根事件；派生伤害不再触发见 `TestDerivedHitsLimited`。转移伤害要等 P2-A06 的伤害分担才有，届时同走本机制）
    - [x] 同一时刻的状态到期、治疗、致死伤害：按固定事件序结算，同一输入重放两次结果相同（TC-ORDER-001）（`TestEffectPhaseOrderTCORDER001`：同刻到期的状态先离开、致死的持续伤害先于药品跳动的治疗，玩家死亡不被治疗；重放两次事件相同）
    - [x] 同一死亡事件，战斗侧多消耗 10 次随机后重放掉落：掉落与实例生成结果不变（TC-RNG-001）（`TestLootUnmovedByCombatDrawsTCRNG001`：击杀前多打 10 次普攻，掉落抽取、发放、掉落物与实例生成逐项相同；首跑即绿）
    - [x] 客户端表现用的随机不读也不推进三条随机流（协议里没有下发种子）（`world/sync` `TestClientFramesCarryNoSeed`：从 Envelope 可达的全部消息没有 seed、rng、random 字段；首跑即绿）
  - 实现：
    - [x] 事件队列带根事件 ID 与派生深度；同刻事件按（时刻、类别序、实体 ID、事件序号）排序（`world/scene/effect_order.go`：效果阶段先推进全部容器，到期的状态与护盾当即离开，再把各实体到期的持续伤害、处理器跳动、药品跳动与处理器 OnExpire 排进同一队列，按到期时刻、类别（伤害 30 先于治疗 40，OnExpire 作派生 60，类别取 `rules/combat`）、来源实体、实例创建序号与跳数排序；队列项带实例的根事件与派生深度 `status.Instance.Depth`）
    - [x] 触发源登记表与间隔、频率计数（`cast.Book.TriggerSources`/`TriggerSource`：有触发事件或处理器的效果行都登记，间隔取声明的 `icd_ms`，没声明取 `trigger.default_icd_ms`，低于 `trigger.min_icd_ms` 拒绝建书；`TestTriggerSourceRegistry`、`TestTriggerIntervalBelowFloorRefused`。计数：持有者的触发记录（同根同目标、跨根间隔）与角色的派生窗口；钩子调用只有产生了派生效果才算一次触发，只计数或 `api.ErrNotFired` 或被频率上限丢弃的不算）
    - [x] 筑基节点被动里的触发类效果都通过本机制登记，不直接互相调用（`TestZhujiNodePassivesRegistered`；`world/combat/api` `TestContentNeverCallsHooksDirectly` 扫描 content/ 源码，没有模块直接调钩子）
    - [x] F04 御兽的派生触发受本机制约束（总指挥 2026-12-29 追加验收，`content/skill/wanling` `caps_test.go`）：契兽诀炼气的命中计数登记为默认间隔的触发源，计数的命中不算触发，成印那一击是唯一一次触发、带那一击的根事件（`TestQiLianqiTriggerCapped`）；御风诀筑基减冷却登记为声明间隔的触发源，灵弹命中不触发，缚灵术命中触发一次、带其根事件、在命中结算之后（`TestFengZhujiTriggerCapped`）；万灵同契三段打击同属施放的根事件，目标上的触发源只触发一次，打击不算派生结算（`TestStrikesShareOneRootForTriggers`）。三者原本就经内核钩子，没有绕开的；内容代码没改，只是计数调用不再占触发记录（内核按“产生派生效果才算触发”记）
  - 完成标准：TC-TRIG-001、TC-ORDER-001、TC-RNG-001 在运行时路径上通过；CBT-B10 的“派生触发不超过深度与频率上限”“表现事件不改变掉落结果”两项有测试证据
  - 对账 2026-12-29：没有按本任务交付的提交，各项均未勾。已有的相关部分：规则层的 TC-TRIG-001、TC-ORDER-001、TC-RNG-001（P0-A06，`rules/combat` `TestTriggersTCTRIG001`、`TestStableEventOrderTCORDER001`，`rules/loot` `TestReplayDeterministic`）；运行时 `world/scene/hooks.go` 已有触发深度上限、每秒派生上限（超出丢弃）、同根同目标只触发一次与 `icd_ms`（P1-A17 后续，`TestEffectHitHooks`、`TestDerivedHitsLimited`）。剩余：本任务的运行时测试（TC-TRIG-001 场景、多目标各触发 1 次、默认间隔与丢弃日志、根事件 ID、同刻事件序、战斗侧多耗随机后重放掉落、表现随机不读随机流）与事件队列排序、触发源登记表、筑基节点被动登记
  - 进展（2026-12-29）：测试先行与实现完成，完成标准满足：TC-TRIG-001、TC-ORDER-001、TC-RNG-001 的运行时测试见上；CBT-B10“派生触发不超过深度与频率上限”的证据是 `TestTriggersTCTRIG001Runtime`、`TestDerivedHitsLimited`、`TestDerivedRateCapLogged`，“表现事件不改变掉落结果”的证据是 `TestLootUnmovedByCombatDrawsTCRNG001` 与 `TestClientFramesCarryNoSeed`。基准（M4 Pro，负载高时）：`BenchmarkEffectPhaseOrder200` 约 30 µs/tick、0 次分配，`BenchmarkTriggerHooks` 约 160 ns/次、0 次分配（`TestEffectPhaseOrderAllocs`、`TestTriggerHooksAllocs` 守零分配）。
    - 剩余边界：同一时刻施放的命中（时间轴阶段）先于该时刻效果阶段的到期处理，阶段之间的顺序未改；地面区域的跳动仍在效果队列之后单独结算。
  - 总指挥裁定落实（2026-12-29，ISS-379–381，分支 `a/P2-A05-rulings`）：效果行 `trigger.acts_on`（SELF 每个根事件 1 次、TARGET 每个目标 1 次，省略按 TARGET）与 `trigger.counting`（计数每次命中都放行，只有 `Context.CountComplete` 兑现走间隔，间隔内计数保留）进 Schema 与配置，内核 `world/scene/hooks.go` 只按这两列判断；御风诀筑基、青元炼气写 SELF，杀伐炼气、契兽诀炼气写 TARGET，三条炼气计数行写 counting；同一时刻命中先于到期维持现状并写进 `docs/architecture/combat-and-items.md`。测试 `TestTriggerActsOnSelfOncePerRoot`、`TestCountingTriggerCountsEveryHit`、`TestCountingPayoffRespectsInterval`、`TestHitAtExpiryInstantKeepsBuff`、`TestCountingTriggerAllocs`（计数路径零分配）、`content/skill/wanling` `TestFengZhujiSelfOncePerRoot`。

- [x] **P2-A06 完整仇恨与战斗上下文增量**（M；依赖 P2-A02、P2-A03、P2-A05）
  - 依据：`02_requirements/10`§4 仇恨段落；`02_requirements/04`§6.1–§6.3；`docs/tasks/P1/README.md` 的 P1-S06；FR-MOB-002、FR-CBT-002
  - 测试先行：
    - [x] 仇恨：有效生命伤害、有效治疗的一半、有效承伤的四分之一、技能固定仇恨相加；体修技能命中产生的仇恨乘 3；镇岳击另加的固定仇恨不乘 3（`rules/combat` 的 `TestThreatOfHitFactor`、`TestThreatOfHealAndTaken`、`TestFixedThreat`、`TestThreatWeightsValidate`；`combattest` 的 `TestA06ThreatConfiguration`、`TestA06ThreatTankHitTripled`、`TestA06FixedThreatNotTripled`、`TestA06HealThreat`、`TestA06TakenThreat`）
    - [x] 同预算下体修正常循环的仇恨稳定高于剑修输出循环（`sim` 的 `TestTankRotationOutThreatsDamageRotation`：P0 仿真内核 G1 尺子身板 60 秒金刚 zyw_jin 对杀伐 qmj_sha，第 5 秒起每秒都高，60 秒时约 1.84 倍）
    - [x] 战斗上下文新增能力各一条测试：减伤增益（`TestA06DamageReductionBuff`，含玩家战斗中自身效果 50%）、格挡判定（`TestA06BlockOnlyBlockableDirectHits`）、伤害分担（`TestA06DamageSharing`、`TestA06DamageSharingBreaksOutOfRange`；`rules/combat` 的 `TestApplyDamageTransfers`、`TestTransferHitIsNotTransferredAgain`；`resolve` 的 `TestSharedHitAllocs`）、受击时机回调（`TestA06TakeHitTiming`）、击退（`TestA06KnockbackThroughContext`）
  - 实现：
    - [x] 仇恨表补上治疗与承伤来源：权重 `world_runtime.threat_heal_bps`（5000）、`threat_damage_taken_bps`（2500），职业系数 `classes.skill_hit_threat_factor_fp`（镇岳 30000，其余 10000），均带 Schema；`api.Context` 新增 `AddFixedThreat`、`Threat`
    - [x] 上述上下文能力，供 F 线的体修技能（P2-F02）使用；丹修、御兽技能（P2-F03、P2-F04）提出的上下文请求也在本任务里处理
      - 减伤、格挡：通用 BUFF_STAT 实例按行的 stat_id/flat_value 成为战斗层属性源（规则 D3 方式一），带 `pvp_self_effect_scale_ref` 的行自施且施放者在玩家战斗中时按 PVP 自身效果系数折算（`rules/combat.SelfScaledStat`，`TestSelfScaledStat`）
      - 伤害分担：TRANSFER 状态由内核在管线转移步读取（方式三），转移伤害走 `combat.TransferHit` 落到保护者，不暴击、不格挡、不再转移、不调命中类钩子；超出施放技能射程即中断
      - 受击时机：`api.HitEvent` 补 `Blocked`、`Final`、`Shielded`、`Transferred`；`api.Context` 新增 `HP`
      - 击退：经 `ApplyEffect` 落 KNOCKBACK 控制行，走既有控制管线
      - P2-F03 的四项：友方目标选择（ISS-352 已有）、条件施放（已有）已具备；按状态层数结算、提前结算剩余持续伤害需要扩展 D6 单次修正或改合同，未做，作为缺口报总指挥；总指挥 2026-12-30 裁定走合同变更，已由 P2-F03 加入（`api.ModStacks`、`Context.SettleDot`，见 `combat-and-items.md` 规则 D6 后的合同变更）
      - P2-F04：没有向 A 线提出上下文请求
  - 完成标准：测试通过；P2-F02 至 P2-F04 的“他方请求”全部关闭（P2-F03 两项需合同变更，见上）
  - 基准（Apple M4 Pro）：`BenchmarkThreatTerms` 307 ns/op 0 allocs（命中、承伤、60 只怪的治疗仇恨各一次）；`BenchmarkResolveSharedHit` 1628 ns/op、2 allocs（与 `BenchmarkResolveHit` 相同的 2 次是平台随机流派生，转移本身 0 次，`TestSharedHitAllocs` 证明）；`BenchmarkTriggerHooks` 149 ns/op 0 allocs；`BenchmarkEffectsInCombat` 31 ns/op 0 allocs
  - 数值变化：P0 决斗指纹与仿真金样不变；世界运行时的行为变化是：持续伤害跳动开始产生仇恨，治疗与承伤产生仇恨，原来不生效的 BUFF_STAT 行（金身诀减伤、不动壁格挡率与格挡减伤、还阳印受疗、玄武守护、套装与变异等通用 BUFF_STAT 行）开始生效

- [x] **P2-A09 技能解锁、装配与功法切换**（M；依赖 P2-A06、P2-S04；灵石扣费依赖 P2-B02）
  - 依据：`02_requirements/04`§2.2、§2.4；`02_requirements/06`§9、§11；`04_ux/02`§4.3 的 UI-ART-001；FR-ART-001、FR-ART-002、FR-CLASS-001
  - 测试先行：
    - [x] 解锁：节点 1、2、3、5 各自解锁的技能与技能槽与门派专项§2.2 的表一致；未解锁的技能不能装配、不能施放
    - [x] 装配规则：三个门派主动槽；当前功法专属技能最多 2 个；另一功法的浅层技能最多 1 个；终式只能在对应功法生效时装配
    - [x] 战斗中、不在安全区时，换技能与换功法被拒并返回各自的错误码
    - [x] 换技能、换功法、换装都不刷新任何冷却
    - [x] 功法切换：首次试修免费；大境界突破后的第一次免费；其余每次扣灵石（金额读配置公式）；切换后进入冷却，冷却期内再切被拒
    - [x] 切换扣费是资产命令：成功、同一 `request_id` 重复提交、灵石不足被拒、事务失败回滚四种情况；失败时功法不变
    - [x] 功法节点被动只有当前功法的生效
  - 实现：
    - [x] `world/loadout`（落在 `domain/loadout` 的两条资产命令 SKILL_LOADOUT_SET、MANUAL_SWITCH 与迁移 00053 `character_skill_loadouts`，世界侧在 `world/scene/loadout.go`、`world/loadout.go`）：装配校验与当前功法；通过 P2-S04 的接口提交“功法切换”事务（扣费、功法、冷却到期时间戳、免费次数在同一事务）
    - [x] 进入世界时从只读视图恢复装配与功法
  - 完成标准：测试通过；试玩清单“切换功法与装配技能”一步可完成
  - 交前端：SelfState 37、SelfSkillsChanged 6 新增 `ManualSwitchState`（冷却到期时刻、下次费用、是否免费、货币、试修节点）；新错误码 `WORLD_NOT_IN_SAFE_ZONE`（1067）、`REALM_MANUAL_SWITCH_COOLDOWN`（2223），文案键 `loc.err.world_not_in_safe_zone`、`loc.err.realm_manual_switch_cooldown`。试玩清单那一步等前端的功法与装配界面接上。
  - [x] P2-A09b 功法页与装配拒绝理由下发（总指挥 2026-12-26）：SkillDisplay 的 unlock_node、manual_id、is_finisher；SelfState 与 SelfSkillsChanged 的 manuals（本门派功法，配置顺序，被动带 `PassiveEffectDisplay` 显示数值）与 slot_unlock_nodes；SKILL_LOADOUT_SET 被拒时 AssetCommandResult.loadout_rejected（按槽位顺序第一处违反，rules/skill 返回带类别的 `*Violation`），同一 `request_id` 重发带同样的理由。

- [x] **P2-A10 精英、稀有巡游与异种词缀**（M；依赖 P2-A02、P2-A04、P2-D04）
  - 依据：`02_requirements/10`§2、§3.1、§3.2、§4 的 E01、E02 两行与仇恨段落、§6、§7；`03_content/10`§5.1；`02_requirements/09`§3.3；FR-MOB-001、FR-MOB-002、FR-SPAWN-001、FR-CBT-003
  - 测试先行：
    - [x] E01 扇形重击：前摇、角度、距离、目标上限等于配置；命中附眩晕；前摇期间侧移出扇形则不命中
    - [x] E02 毒域：每跳目标上限、域内减速；离开即停
    - [x] 精英的仇恨半径、追击距离、回巢半径用精英的值
    - [x] 精英点：存活上限 1，死亡后在精英刷新窗口内重生，候选点位里选合法空点
    - [x] 稀有怪沿巡线移动；出生时从合法池抽 1 个异种词缀；节点 1 的怪不会抽到被禁用的词缀
    - [x] 六种词缀各一条：效果等于配置；词缀不增加掉落次数
    - [x] 有效首攻归属：首个造成有效伤害的角色取得归属；归属方连续规定时间没有伤害、有效治疗、有效承伤或机制行为后释放
    - [x] 脱战回位后归属清空
  - 实现：
    - [x] 怪物技能选择：按冷却与使用条件从技能列表里选，不写死顺序
    - [x] 巡线移动与词缀修正（走属性来源与触发登记）
    - [x] 精英预警走 P1 的施法开始广播
  - 完成标准：测试通过；用 P0 仿真给出的标准构筑打精英，战斗时长落在怪物专项的目标区间内（GM 试验场实测 10 次取中位数）
  - 进展（2026-12-25）：测试与实现完成；完成标准里“标准构筑打精英 10 次取中位数”要在开发机 GM 试验场实测，未做，本条暂不勾。
    - 已有、本任务只核对：精英点刷新（`world/elite_spawn_test.go`）、精英仇恨与追击距离（模板值，`TestEliteDistances`）、E01 与 E02（P2-A02 控制与 P2-A04 区域，`combattest/elite_affix_test.go` 首跑即绿）、怪物选招（`ai/pick.go`，ISS-316）。
    - 巡游：`world/spawn_groups` 新字段 `patrol_route_id`（x-map-ref routes），qingqiu_rare 指向 w01 巡线 `rare_qh_m106`（启用，地图哈希更新），存活 1、离巡线 25 m 回巢。刷在巡线顶点上，`ai/patrol.go` 沿线往返；离线 25 m 内不放弃，放弃后走回离线点再巡游。`mapdata.Map.Route` 读烘焙产物的巡线。
    - 词缀：`world/affix`（表、合法池、均匀抽取、属性来源 `affix.Provider`），`spawn.Affixed` 在出生时挂上；触发按修正种类接在场景（`scene/affix.go`）：命中挂效果行（吸灵）、每第 n 次普攻追加一跳范围伤害（回响）、死亡后延时范围伤害（裂地）、AI 阶段刷新同词缀光环（共生）。公式 `rules/combat.ScaledInterval`、`AuraBonus`，`rules/geom.NearPolyline`。吸灵录为 ANTI_HEAL +10%（ISS-332③）。
    - 首攻归属：`loot.Fights.Acted`（归属方打断怪物前摇算机制行为）、`Scene.GaveUp`（AI 放弃战斗回位时清空归属）。
    - 基准（M4 Pro）：`BenchmarkPatrol60`（60 只巡游怪）约 10 µs/步，报的 1 次分配在基准自身的移动循环里（pprof：ai 包内无分配）；`BenchmarkAffixAuraTick200` 约 10 µs、0 分配。
    - 待补：完成标准里“试验场用标准构筑打精英 10 次取中位数”未跑，总指挥 2026-12-25 定为下次有空的检查位补跑，结果写进任务框。
    - 临时口径登记 ISS-332（词缀预警客户端看不到、普攻的认法、吸灵的属性、禁用码、同屏视觉标签）。
  - 进展（2026-12-29）：精英战斗时长实测。按 10§2.1 的 0.75 命中利用率重跑后四门派中位数都在 20–45 秒内（qmj 恰在下限 20.00），完成标准勾上（ISS-375，总指挥 2026-12-29）。
    - 测的地方（总指挥 2026-12-29 裁定）：不在开发机 GM 试验场测，改本机测，理由是同一份服务端代码和配置，只换测的地方，不碰 GM 钥匙。本机 `make range` 目前没有（Makefile 里无此目标，`make run` 要连开发机数据库；GM 接口也没有 TR-05 一键套标准构筑和 TR-24 自动循环），`combattest` 夹具不支持标准构筑（`CasterSpec.Band` 要到 P3 的 TR-05）。本机 `make range` 依赖 P1-D15（未做，按原排期）。所以退到仿真工具：P0 仿真 `internal/sim` 的时间轴内核，就是 `shj-sim ttk`“实际怪物击杀时长”那一节的同一格，这里逐次跑。和线上用的是同一套公式库 `rules/combat` 与同一份 `data/config`，怪物面板走 `matrix.MonsterPanel`（世界生成怪物用的也是它）。仿真不模拟走位，也不模拟 E01 扇形重击的眩晕与侧移。
    - 复现：`cd server && SHJ_A10_MEASURE=1 go test ./internal/sim -run TestA10EliteFightMeasure -v -count=1`（`sim/elite_fights.go`，默认跳过，不拖慢检查）。
    - 提交与配置：基于 `origin/main` 0b330c65（在开发机 build 9d061494 之后），配置哈希 `3cc2fe9c…02db`。
    - 对象：精英 m104 青丘妖卫，出生节点 2（`spawn_groups` qingqiu_elite）。标准构筑取 G1 标尺（`02_requirements/23`§6：八槽灵品、资质 1.00、+3，10§2 的校验口径），玩家节点 2，四门派各自的首功法，技能栏放节点 2 已解锁的技能。目标取 `02_requirements/10`§2 精英 20–45 秒（`COMBAT-MATRIX-V1` ttk.elite.*）。时长从玩家第一下造成伤害算到击杀，种子由 `runSeed(1, "a10/m104/2/2/<门派>", i)` 经平台随机源派生。
    - 参考：站桩打满（不计走位，第一轮，2026-12-29 bac52f10；秒，第 1–10 次，每格种子见测试输出）：
      - bcd（bcd_du）：22.95、22.95、22.95、23.95、23.95、22.95、22.95、21.95、22.95、22.95，中位数 22.95，在区间内
      - qmj（qmj_sha）：15.75、15.90、15.90、15.90、16.70、15.75、17.50、16.70、15.90、15.75，中位数 15.90，**低于 20 秒**
      - wly（wly_qi）：25.00、23.80、22.80、25.00、23.80、23.80、23.80、22.80、23.80、23.80，中位数 23.80，在区间内
      - zyw（zyw_jin）：20.85、22.65、22.65、21.75、21.75、22.65、22.65、22.65、22.65、22.65，中位数 22.65，在区间内
    - 第一轮 qmj 低于下限的原因（不改数值）：qmj_sha 是输出功法，轮转系数高于 10§2.1 静态反推假设的“标准玩家”；站桩打满没有计 10§2.1 对精英的 0.75 命中利用率。
    - 按 0.75 命中利用率重跑（ISS-375，总指挥 2026-12-29：实际重跑，不做事后折算）：
      - 利用率从配置读：`COMBAT-MATRIX-V1` 的 `monster.elite.util_bps` = 7500（10§2.1“稀有/精英0.75”），代码里没有写死。
      - 窗口切法：每 8 秒的前 6 秒照常出手，后 2 秒站住不起新招（`timeline.MoveIntent{MoveStop, HoldCasts}`），从开战 0 时刻起算。周期取该怪技能里最长的冷却：m104 的 `skill_ids` 是 N01 与 E01，E01 扇形重击冷却 8 秒（`skills.yaml` e01_m104 `cooldown_ms`），停手时长 = 周期 ×（1 − 利用率）= 2 秒。这样切的理由：10§2.1 的利用率折扣代表躲机制和走位造成的停手，精英的主要停手来自每 8 秒一次的 E01（前摇 0.9 秒、侧移出扇形再走回来），一个 E01 周期停一次最贴近真人打法；周期和停手时长都落在内核步长上，不用取整。
      - 停手只拦新起手：停手前已经起手的招照常打完，冷却在停手期间照常走，所以实际时长低于“站桩 ÷ 0.75”。
      - 做法：用时间轴内核的位置模式（近距开局，双方身体相贴，`2 × body_radius`），玩家的移动策略在停手窗口里返回站住加禁止起手。对照组“近距开局、不停手”的 40 次结果与站桩逐次完全相同，说明差别全部来自停手。
      - 种子与第一轮完全相同（种子只由怪物、节点、门派决定）。
      - 结果（秒，第 1–10 次）：
        - bcd（bcd_du）：26.95、26.55、26.55、26.95、25.95、26.55、26.55、26.55、27.55、26.95，中位数 26.55，在区间内
        - qmj（qmj_sha）：19.60、20.40、19.60、19.60、19.60、19.60、21.25、20.40、20.40、20.40，中位数 20.00（第 5、6 名 19.60 与 20.40 的平均），**恰在下限**；10 次里 5 次低于 20 秒，按最近秩取 P50（`shj-sim` 的口径）是 19.60
        - wly（wly_qi）：32.00、32.00、27.05、32.00、29.05、29.05、29.05、29.05、29.05、32.00，中位数 29.05，在区间内
        - zyw（zyw_jin）：26.95、27.85、27.85、26.05、27.85、27.85、28.75、27.85、27.85、27.85，中位数 27.85，在区间内
      - 提交与配置：基于 `origin/main` 71bc16e8，配置哈希 `3cc2fe9c…02db`（与第一轮相同）。
      - 复现同上一条命令，测试一次输出站桩、近距不停手、按利用率停手三组（`sim/elite_uptime.go`）。
    - [x] 标准构筑打精英 10 次取中位数落在 20–45 秒内（总指挥 2026-12-29 撤勾：本机试验场带走位 qmj 中位数 18.10 秒，低于下限；等数值决定，见 ISS-375。用户裁定 2026-12-30 精英生命 +12%（只改配置，07010370）后重跑本机试验场 TestRangeRecheckA10，同种子 375000–375009，qmj 中位数 20.75 秒，在区间内；仿真按 0.75 利用率四门派 21.40–33.55 秒；详见 ISS-375）
    - [x] 开发机试验场复核：本机试验场（P1-D15 `make range`）带走位复核已做（下一条，2026-12-29）；开发机复核 2026-12-30 做完，抽 3 场，中位数 22.50 秒，在 20–45 秒内，比本机 20.75 秒长 1.75 秒（约两个出手）；本机 10 场是 18.95–22.45 秒，开发机 21.40、22.50 在其中，22.68 高出 0.23 秒
      - 复现：`shj-bot provision -n 1 -label a10 -accounts <$TMPDIR 下 600 权限的账号文件>`，再 `cd server && SHJ_DEV_HOST=… SHJ_GM_KEY=… go run ./cmd/shj-bot elite -fights 3 -accounts <同一文件> -out a10.json`（`cmd/shj-bot/elite_*.go`，不进日常检查；口令只从环境变量读）。机器人策略与本机复核同一份代码：躲扇形、靠近点、出手选择、中位数抽到 `server/cmd/internal/botpolicy`（单测随包跑），本机复核的 `range_recheck_helpers_test.go` 改为调它。
      - 账号与角色：GM `ProvisionBotAccounts` 新建测试账号 `bot_a10_0`（带测试标记），qmj 角色；GM `SetTestRealmNode` 设节点 2；资产命令 `MANUAL_SWITCH`、`SKILL_LOADOUT_SET` 装 qmj_sha 与技能栏 [qmj_a1, qmj_a2]，普攻 qmj_a0（都取自 `sim.G1RangeSetup`）。
      - 属性：GM `SetAttributes` 挂 G1 标尺三条固定来源。开发机的 GM HTTP 入口只收面板属性（`gmapi` 按 `attr.AllStats` 校验），不收均攻 `ATK_AVG`（本机复核直接调世界服务，不经这道校验）；均攻来源按 `attr.StatAtkAverage` 的定义同值拆到 ATK_MIN 与 ATK_MAX 两条（`gmOverrides`）。核对：每场开打前开发机角色 31 项有效属性与仿真玩家面板逐项相等，差 0 项。31 项差 0 说明开发机角色身上（资产内核那边）没有带来额外的属性来源。
      - 精英：GM 刷怪按 `node_lo`（1）生成，开发机不能改配置，所以不用 GM 刷怪，改打 w01 精英点（`spawn_groups` qingqiu_elite，出生节点 2，EL-QH-1 三个点位）自然刷新的 m104：GM 传送到 (118, 56) 米等它进视野，打完再等下一只刷新（4–8 分钟）。三场精英生命上限都是 1590，与配置 07010370 后节点 2 的面板一致（怪物外观不带境界节点字段，按生命上限核对）。视野内没有其他玩家，没有别人碰过精英。
      - 与本机口径的差异：①在正式地图 w01 而非私有试验场，地形是真实地形；②随机没有固定种子（`SetRangeRandom` 只对试验场实例生效），本机是种子 375000–375009；③精英从自然刷新点出发，开打前先追近；④第 1 场开打时玩家生命 921/1461（标尺加生命上限后 90 秒内没回满），第 2、3 场满血开打；生命不影响击杀时长，三场最低 769、1172、1175，无死亡；⑤机器人读的灵力在第一次 ResourceSync 后变成 0/0（服务端把灵力放在 `resources` 字段），开打前“等灵力回满”这一步实际跳过，本机复核用同一段代码，两边一致。
      - 服务端：开发机 build bcf753f8（P2-D05 部署后），配置哈希 `1154b737…3d75`；与本地算标尺用的 `3ca44aed…5f05b` 只差 `WORLD-MAP-RULES-V1`（烘焙检查参数，23d86208），不涉及战斗。
      - 结果（带躲避，秒，从玩家第一下伤害到击杀）：22.68、21.40、22.50，**中位数 22.50**。E01 共 9 次（每场 3 次），全部躲开（0 次命中、0 次眩晕）。
  - 对账 2026-12-29：其余子项都已勾，代码与测试已完成，只差 ISS-375 的数值决定（标准构筑打精英中位数低于 20 秒）与开发机试验场复核（等 GM 钥匙授权）
  - 对账 2026-12-30：ISS-375 已由用户裁定（精英生命 +12%），本机试验场复测 20.75 秒，中位数子项已勾；本条仍不勾，只差开发机试验场复核（等 GM 钥匙授权）
  - 完成 2026-12-30：开发机试验场复核做完（3 场中位数 22.50 秒，本机 20.75 秒，同在 20–45 秒内），子项全部勾上，A10 完成。
    - 本机试验场带走位复核（2026-12-29，分支 `a/range-recheck`，总指挥裁定本机试验场替开发机试验场做这项检查；数值一个没改）：
      - 复现：`cd server && SHJ_RANGE_RECHECK=1 go test -tags shjrange ./cmd/shj-gameserver -run 'TestRangeRecheckA10' -v -count=1 -timeout 40m`（`range_recheck_a10_test.go`，默认跳过；`SHJ_RANGE_RECHECK_FIGHTS=n` 改场数，`SHJ_RANGE_RECHECK_NODODGE=1` 跑不躲对照）。无头机器人走免登录入口与 WebSocket，与 D15 的测试同一条路；GM 命令以角色自己的试验场会话（`range-local-<角色>`）直接调世界服务。
      - 角色：qmj，功法 qmj_sha，节点 2，技能栏 [qmj_a1, qmj_a2]、普攻 qmj_a0，全部取自仿真 `sim.G1RangeSetup`（与 `EliteFights` 同一格的 G1 标尺玩家）。试验场没有资产内核，节点与装配用试验场专用的 `SHJ_RANGE_NODE`/`SHJ_RANGE_MANUAL`/`SHJ_RANGE_BAR`（`range_loadout.go`，只在 `shjrange` 构建里，接世界的 Growth、Loadouts 读取口）；G1 标尺装备在仿真里本来就是三条固定永久属性来源（攻击、生命、防御的差值），用 GM `SetAttributes` 原样挂同样三条。核对：试验场角色 31 项属性与仿真玩家面板逐项相等，差 0 项。TR-05 一键标准构筑仍未实现，这里不需要它。
      - 精英：GM `SpawnMonster` m104。GM 刷怪按模板 `node_lo`（1）生成，测试在配置副本里把 m104 的 `node_lo` 改成 2（等同出生节点 2 的刷新池 `Template.At(2)`，仓库文件不动），生命上限 1420，与仿真出生节点 2 的精英面板一致。副本配置哈希 `7ba04360…08ce`（原配置 `dc508331…1e41`）。
      - 种子：每场前 `SetRangeRandom` 固定种子 375000+i（i=0..9），各不相同。试验场是实时跑的，同一种子两次运行时长会差一两个出手（实测同种子两轮最多差 1.35 秒）。
      - 机器人：照仿真的满节奏策略（技能栏按顺序先放就绪的，否则普攻），施放朝向对准精英；看到精英 E01 的施法开始预警且自己在扇形里，就按扇形几何（`rules/combat.Shape`，与服务端命中判定同一函数）横移或后撤出扇形 0.5 米（还在自己前摇里先取消），提交后 0.15 秒走回 1.8 米内继续打。自身位置按客户端预测，收服务端纠正，突进按预警落点。躲避、靠近点、出手选择与中位数的辅助函数有单测（`range_recheck_policy_test.go`，随 `make check-range` 跑）。
      - 结果（带躲避，秒，第 1–10 场，从第一下伤害到击杀）：16.00、20.50、17.30、18.10、18.90、16.00、18.90、19.70、17.30、18.10，**中位数 18.10**（中间两个都是 18.10），**低于 20 秒下限**；10 场里 9 场低于 20 秒。E01 共 28 次，全部躲开（0 次命中、0 次眩晕）；玩家生命最低 1265/1461，无死亡。
      - 对照（不躲，站在扇形里吃眩晕，同种子）：15.95、19.70、16.35、17.15、17.95、15.90、17.95、19.80、16.35、17.15，中位数 17.15；E01 施放 24 次、命中 22 次、眩晕 22 次。
      - 解读（只记录，不改数值）：qmj 的普攻和两个技能前摇 0.1–0.25 秒、后摇 0–0.15 秒，躲一次 E01 只损失约 1 秒出手，所以真实走位的折损远小于 10§2.1 的 0.75 利用率（仿真按利用率停手是 20.00 秒、站桩 15.90 秒，本机实测落在两者之间）。带走位实测下 qmj_sha 打出生节点 2 的 m104 低于 20–45 秒区间；按 ISS-375 的口径交总指挥裁定（是否调 qmj_sha 或精英数值，或改判定口径），本复核不改 A10 的勾选。

- [x] **P2-A11 区域妖王：阶段、贡献与归属**（M；依赖 P2-A10）
  - 依据：`02_requirements/10`§4 的 P01 一行、§5 的 W01 与 W02 两行、§7 末两段；`02_requirements/09`§3.3、§6 第 5 条；FR-BOSS-001、FR-BOSS-002
  - 附加（P2-D04 b882c089 交来，总指挥 2026-12-14）：怪物按 `skill_ids` 多技能冷却轮换（现只放第一个）、按 `ai_tags` 的 `boss_phase.N` 切阶段；W01 幻影 `w01_phantoms` 的生成与可见表现；新增属性减益状态分类（如 STAT_DEBUFF，可净化）并把 `atk_down` 从 MARK 迁过去，使 ATK -10% 真正算进属性（ISS-302）；精英与妖王普攻按主数值表另算层级乘区
  - 测试先行：
    - [x] 生命到 70% 与 35% 各进入一次新阶段；治疗回升后再次跌破不重复触发；阶段切换不锁血
    - [x] W01 三个阶段的技能、W02 三个阶段的技能各自等于配置；幻影不造成伤害
    - [x] 贡献：伤害、治疗、承伤、机制四个分项先除以全体合格玩家的分项总量再乘权重；某分项不存在时权重按比例分给其余分项
    - [x] 纯尾刀：只打最后一下的角色总贡献低于门槛，不进入稀有共享池
    - [x] 无效治疗、对自己召唤物的承伤不计贡献
    - [x] 首领不被首刀垄断：两名角色先后参战，贡献都达标时都有资格
    - [x] 全员离开追击范围：首领脱战回位并回满生命，贡献清零
    - [x] 妖王刷新窗口与候选出生点；精确点位只在出现后才对客户端可见
  - 实现：
    - [x] 阶段框架：按生命阈值切换技能组，数据驱动
    - [x] 贡献账：按战斗会话记录每个角色的四个分项
    - [x] 死亡时冻结贡献快照，交给 P2-A12
    - [x] 阶段切换与归属提示的下行消息
  - 完成标准：测试通过；试玩清单“两人打九尾狐王”一步里补刀者看不到稀有共享池奖励
  - 进度（P2-A11，2026-12-26）：上面各项已做，测试全绿；完成标准里的试玩一步要等 P2-A12b 接上 CONTRIBUTION 归属与稀有共享池再走，所以本任务暂不勾。阶段：AI 按 `boss_phase.enter_hp_bps` 只升不降，每进一阶段经 `ai.Host.PhaseEntered` 通知一次，场景对带阶段技能的怪下发 `BossPhaseChanged`（combattest TestRegionBossPhaseSkills、TestRegionBossPhaseThresholds；ai TestPhaseEnteredOncePerThreshold）。幻影：内核原语 `phantom_decoys`（`scene/phantom.go`），实体种类 PHANTOM（TestW01Phantoms）。STAT_DEBUFF 第 14 分类，`atk_down` 迁入（TestW02PounceAttackDown，ISS-302 结案）。妖王普攻 100% N01、阶层乘区在攻击（1.05 A）里（TestBossBasicAttackUsesRankAttack）。贡献：公式在 `rules/loot` Contributions（四分项各除以合格者总量乘权重，缺项权重按比例分给其余，floor），账本是 `world/loot` 的战斗会话记录，死亡时冻结进 `Engagement.Participants`（ContributionBPS、Qualified），A12b 通过 `Planner.WithAttributors` 注册 `loot.ContributionAttributor` 即可；基准 BenchmarkContributions（30 人）约 1.6 µs/0 分配，BenchmarkContributionLedger30 约 3.5 µs/0 分配。刷新：w01 `sc_boss_qh_a/b/c`、w02 `sc_boss_bs_a/b/c`，存活 1，回巢 49 m；窗口 `RegionBossWindow` 全图公开、不带坐标（TestRegionBossWindowPublic、TestRegionBossPools、TestW02RegionBossPool）。临时做法登记 ISS-337，前端字段见 `P2/C.md` 他方请求 2026-12-26
  - 完成（P2-A12b，2026-12-26）：游戏服接上 CONTRIBUTION 与共享池后，完成标准一步用场景测试走通：`scene` TestTwoPlayersW01BossLastHitterGetsNoSharedPool（两人打 m108，一人打掉血、另一人只补最后一下：补刀者是参与者但不达标，计划里没有他的灵石修为、地面实例和抽取），任务勾掉

- [x] **P2-A12 击杀结算计划：资格、抽取与提交**（M；依赖 P2-A11、P2-S05；提交依赖 P2-B06）
  - 依据：`02_requirements/10`§8、§9、§10、§13.2；`02_requirements/11`§4；`02_requirements/06`§5、§7；`02_requirements/07`§15；`06_data/03`§5 的 `loot.roll.started`、`loot.roll.resolved`；FR-LOOT-001、FR-LOOT-002、FR-BOSS-002、FR-CBT-006
  - 拆分：P2-A12a（普通、稀有、精英，2b1d0bdd）已完成；区域妖王的共享池、贡献归属与抽取留给 P2-A12b，下面未勾的项归 A12b。
  - 测试先行：
    - [x] 一次怪物死亡只生成一个死亡事件和一份结算计划；同刻两次致死伤害不产生第二份（A12a，2b1d0bdd）
    - [x] 普通、稀有、精英、区域妖王四个层级：装备、材料的抽取次数与成功率等于配置（固定种子下逐次断言）（普通、稀有、精英已在 A12a 2b1d0bdd 覆盖；区域妖王 A12b：world/loot TestRegionBossDrawsMatchConfig）
    - [x] 任一步没有合法候选时该次抽取为空，不回退到别的资产类型，不重抽（A12a，2b1d0bdd）
    - [x] 品阶池读怪物所属来源那一行；非法品阶权重移除后重新归一（A12a，2b1d0bdd）
    - [x] 装备等级落在怪物节点对应的五级区间；部位等权；武器按四门派等权（A12a，2b1d0bdd）
    - [x] 灵石：基础值在规定区间取整，乘大境界倍率与层级系数后向下取整，至少 1；倍率取怪物节点所属大境界，不取击杀者境界（A12a，2b1d0bdd）
    - [x] 普通怪产出装备的那次击杀，灵石基础值减 1（A12a，2b1d0bdd）
    - [x] 修为：普通怪基础修为乘层级系数；各乘区结构存在但本阶段都是 1（A12a，2b1d0bdd）
    - [x] 归属：普通、稀有、精英归有效首攻方；妖王的共享池只在贡献达标者之间分配，装备抽取次数不随人数复制（有效首攻部分 A12a 2b1d0bdd 已覆盖；妖王共享池 A12b：TestRegionBossOnlyQualifiedShare、TestRegionBossPoolNotMultiplied、TestRegionBossLastHitGetsNothing）
    - [x] 兽魂抽取序号被占用但不生成实例；去掉这一步前后，装备与材料的抽取结果不变（A12a，2b1d0bdd）
    - [x] 同一死亡事件重放 100 次，计划逐字节相同（A12a，2b1d0bdd）
  - 实现：
    - [x] `world/loot`：调 `rules/loot` 完成资格、次数、模板、品阶；把生成请求交给 `rules/item` 得到实例字段；组装计划（A12a，2b1d0bdd；妖王贡献归属策略归 A12b）
    - [x] 通过 P2-S04 的接口提交；提交成功后才生成地面掉落实体并通知灵石、修为变化（A12a 2b1d0bdd：经 port.KillSettler 提交，成功后刷新钱包并调 `scene.Config.OnKillSettled`；地面实体由 P2-A13 在该挂接点生成；游戏服在 b97a5aae 接到 P2-B06 的 lootPort；未接线时用 loot.Unavailable）
    - [x] 提交失败或超时：按技术合同§1.1 的失败回滚处理，重试用同一死亡事件 ID（A12a，2b1d0bdd）
    - [x] 发 `loot.roll.started`、`loot.roll.resolved`（A12a，2b1d0bdd）
  - 完成标准：测试通过；P2-D10 的抽样核对工具对本任务产出的 100 万次固定种子抽取给出“与基线一致”
  - 进度（P2-A12b，2026-12-26）：区域妖王的共享池、贡献归属与抽取已做，上面的测试项全勾。游戏服装配（`world/lootbind.go`）经 `Planner.WithAttributors(DefaultAttributors().With(ContributionAttributor{}))` 注册 CONTRIBUTION，`DefaultAttributors` 不变。共享池只给达标者：灵石、修为等分取整、余数按贡献高低每人加 1（`rules/loot.SplitShared`）；每件装备与合并材料堆按贡献加权抽一名达标者（`rules/loot.PickRecipient`，种子见 CONTRACT.md §2），地面保护归抽中者；结算测试标记取任一达标者账号。临时口径登记 ISS-339。测试：`rules/loot` TestSplitShared、TestSplitSharedKeepsTotal、TestPickRecipient、TestRecipientSeqs；`world/loot` TestRegionBossDrawsMatchConfig、TestRegionBossPoolNotMultiplied、TestRegionBossOnlyQualifiedShare、TestRegionBossLastHitGetsNothing、TestRegionBossRecipientsWeighted、TestRegionBossReplay100、TestRegionBossNobodyQualified、TestRegionBossRollEvents、TestBookBossTestMarkAndRetry、TestAttributorsWith；`world` TestLootBookPlansRegionBoss；`scene` TestTwoPlayersW01BossLastHitterGetsNoSharedPool。**完成标准未满足**：P2-D10 的 `tools/lootcheck` 还不存在（D 线未做），已在 `D.md` 他方请求登记要覆盖首领层级与共享池获得者。替代核对：`shj-sim loot -samples 1000000 -seed 1`（P0 基线，164 项同时 99% 区间全部落在区间内，含 REGION_BOSS 装备 2×100%、兽魂 30%、材料 100%、品阶 10/85/5、灵石均值）；临时脚本经本任务的 planner 跑 100 万次固定种子妖王死亡（两名达标者 75%/25%）：装备 200 万件、材料 800 万份、品阶 灵 0.100348 / 宝 0.849652 / 仙 0.050001、75% 贡献者得 0.749876 的实例，均在 Bonferroni 同时 99% 区间（z = 4.009）内。所以本任务暂不勾
  - 完成（P2-D10，2026-12-26）：完成标准满足。`shj-lootcheck offline`（`make loot-check`）经游戏服同一装配的 planner 对普通、稀有、精英、区域妖王各跑 100 万次固定种子死亡（种子 1，尾部扩样后普通 1020 万次、妖王 500 万次），报告“与基线一致”：105 格不一致 0、样本不足 3（三个首攻层级的资质档 natural_limit），妖王共享池获得者份额、达标资格与单人总额比对全部一致（详见 `D.md` P2-D10），任务勾掉

- [x] **P2-A13 地面掉落状态机与拾取**（M；依赖 P2-A12；拾取事务依赖 P2-B06）
  - 依据：`05_technology/02`§5；`02_requirements/15`§6.4；`02_requirements/10`§12 末段；`06_data/03`§5 的 `loot.instance.spawned`、`loot.instance.picked`；FR-LOOT-002、FR-LOOT-003
  - 测试先行：
    - [x] 状态迁移只走 `PLANNED → CREATED → PROTECTED → PUBLIC → PICKED | EXPIRED | CANCELLED` 里的边；其他迁移被拒
    - [x] 归属保护期内非归属者拾取被拒；保护到期后任何合法角色可拾取
    - [x] 两人同一 tick 拾取同一实例：只有一人成功（ITEM-001）
    - [x] 拾取校验状态、距离、归属、背包空位、角色状态（死亡、读条中不可拾取）
    - [x] 背包满：拾取被拒并提示，掉落保持在地面直到正常到期，不寄邮件、不转待领取
    - [x] 响应丢失后用同一 `request_id` 重试：返回“已拾取”及所有者摘要，不重复入包
    - [x] 装备与材料各按自己的地面存续时间到期；到期与被拾取只能成功一个分支
    - [x] 地图循环重启：未到期的地面掉落从数据库恢复，已到期的走到期处理
    - [x] 结算事务整体回滚时掉落进入 `CANCELLED`，客户端从未看到它
  - 实现：
    - [x] 地面掉落实体进可见范围同步（归属、保护到期时间、总到期时间）
    - [x] 拾取命令：循环内前置检查后提交 B 线的拾取事务；到期由循环提交销毁事务
    - [x] 发 `loot.instance.spawned`；`loot.instance.picked` 由 B 线在事务提交时发
    - [x] 拾取距离照设计取值，写进 `data/config`，代码里不写死；随快照或世界配置下发给客户端，客户端列表和自动拾取的半径就用下发值，没下发时才用前端的 3 米兜底（ISS-215；总指挥 2026-12-10）。设计里没有明确数值就登记 ISS，不自己编
  - 完成标准：ITEM-001 通过；一张地图同时存在 200 件地面掉落时循环耗时在预算内（基准测试）
  - 完成（9f93fb4d）：ITEM-001 见 `world/scene` 的 TestTwoPickupsSameTick；200 件地面掉落整 tick 约 8.9 µs（BenchmarkGroundTick200 8851 ns/op、2 allocs/op，-race 约 74 µs），TestTwoHundredDropsWithinTickBudget 要求低于 tick 间隔的十分之一。拾取距离 LOOT-GROUND-V1 `ground.pickup_range_m`=3（ISS-287），随 `WorldSnapshot.pickup_range_mm` 下发；高价值规则表 `loot/high_value_rules`（ISS-286），只影响显示与到期前 30 秒提示（`ground.high_value_warning_lead_ms`）；消耗品与任务道具地面存续暂 60 秒（ISS-294）。重试返回“已拾取”及所有者摘要由 B 线内核按已存结果回答，世界侧把墓碑期内的重试转交内核

- [x] **P2-A14 多地图、区域出口与跨图交接；山海城与黑水泽**（M；依赖 P2-S04、P2-D05）
  - 依据：`03_content/10`§2.1、§3.2、§3.6；`02_requirements/09`§2.1、§3.1、§4.2、§7 末条；`05_technology/02`§1.1 失败回滚第 4、5 条；FR-MAP-001、FR-WORLD-001、FR-MOVE-002
  - 测试先行：
    - [x] 三张地图各一个循环，互不共享内存
    - [x] 走进区域出口圆：在对端出口落地；成对出口两端都存在
    - [x] 跨图前先等该角色全部待处理的资产命令出结果（有超时上限），再离开源地图
    - [x] 目标地图从数据库加载资产视图，不接收源地图内存里的视图
    - [x] 跨图不刷新冷却；状态按各自的“换图处理”保留或清除
    - [x] 山海城全图安全区：不能提交攻击技能，不刷怪；投射物与持续区域进入即失效
    - [x] 黑水泽深泽区：进入后减速，离开恢复；与技能减速取更高值，不相乘
    - [x] 进入从未到过的地图时记录“已到达”，供界碑发现与地图迷雾使用
    - [x] 目标地图循环不可用：跨图失败，角色留在源地图并提示
  - 实现：
    - [x] 地图管理器：按配置启动多个循环，网关按角色所在地图路由
    - [x] 跨图交接编排（通过 P2-S04 的位置类事务）
    - [x] 减速区多边形的进入与离开检测
  - 完成标准：测试通过；试玩清单“走进山海城”“步行进入黑水泽”两步可完成
  - 对账 2026-12-29：代码与测试已完成（子项全勾；`world` 的交接与回滚测试本次离线复跑通过；正式地图 w02、town01 与 `world/portals` 已入库，B 线位置类事务 c2d4e8e8 已合），只差试玩清单“走进山海城”“步行进入黑水泽”两步在开发机走通
  - 进展（2026-12-08，世界侧完成，任务框待 P2-D05 正式地图与 B 线位置类事务后勾）：
    - 测试在 `world/handoff_test.go`，用测试夹具 `world/testdata/handoff`（`test_city` 代山海城、`test_marsh` 代黑水泽，叠加的 portals、hazard_zones、效果行只在测试里用）；正式地图源 P2-D05 未交付，仓库只有 w01，未画正式图。试玩清单两步要等 D05 地图与 D06 的 portals、hazard_zones 数据。
    - 多地图：沿用每图一个 `zone` 循环与 `scene`，`Deliver` 按角色路由。出口读 `world/portals`（源图 GATE 标记的圆；落点是目的图 `arrival_point_id` 出生点），目的图不在本进程运行时出口保留、走入回 `WORLD_MAP_UNAVAILABLE`。
    - 交接：循环检测走入（每次进入只触发一次），按出口 `blocked_states` 预检（现只查 `IN_COMBAT`，其余状态对应的系统未建），通过后标记交接中、交给循环外的协程：查目的图 → 每 tick 查一次待处理资产命令，等到 0，上限 `asset_tx.commit_timeout_ms`（超时 `WORLD_BUSY`，角色留下）→ 调 `port.Relocator`（世界侧定义的位置类事务接口，B 线实现；被拒按其错误码提示）→ 源循环发 `MapTransferNotice(REGION_EXIT)` 并离图 → 目的循环在落点加入、发 `MAP_CHANGE` 快照、改路由 → 目的循环向内核重新加载资产视图。加入失败放回源图。
    - 换图状态：ISS-271① 落地（`TestKeepAcrossMapsCarriesTimedState` 由 t.Skip 改为真测试）：换图保留的普通状态、持续伤害（含已跳次数与快照）、护盾剩余量按绝对到期带走；处理器实例实现 `api.Carrier` 才带走（离图不发 OnExpire），否则按 MAP_CHANGE 到期。冷却（含药品冷却组键）本来按绝对时间戳导出，跨图不变。
    - 减速区：mapbake 烘焙出 `slow_zones`（ISS-224③），`mapdata.SlowZoneAt` 判点；循环在移动后检测进入与离开，进入时以自己为来源放 hazard 的减速效果（无到期），离开以 LEAVE_AREA 移除；`slow` 状态按字典 HIGHEST 叠加，不相乘；更强的技能减速到期后若仍在区内补回区域减速。通用（无处理器）SLOW 类 STAT 效果此前不产生属性来源，本任务补上（`effects.stat_id` 的负 `flat_value` 作战斗层来源），STAT 效果的比较值取绝对值。
    - 安全区：山海城全图安全区沿用已有规则（施法拒绝 `SKILL_IN_SAFE_ZONE`、命中与持续区域跳过安全区内目标，见 `TestSceneSafeZone`、`TestContextGroundZone`）；引擎没有飞行投射物，命中即时判定。
    - 留给他方：B 线实现 `port.Relocator`（见 `B.md` 他方请求）；在那之前 `Deps.Relocator` 为空、跳过事务，到达状态照常经 `Store` 保存。
    - ISS-273②⑤ 落地（2026-12-08，总指挥裁决）：
      - ②HIGHEST 按来源分开保留（`world/combat/status/held.go`）：通用（无处理器、非持续伤害）的 HIGHEST 实例每个来源一份；仍在生效的最强者留在 `Effects`（属性来源、标签、客户端照旧只看它），其余来源进 `Container.Held`，各自按绝对到期计时；最强者到期、被移除时次强者接上。来源 = 施放实体 + 技能 + 效果（`Source`、`Skill`、`Effect`），区域减速的来源是持有者自身、无技能、hazard 的效果。离开减速区只移除区域那份（`removeWhere` 经 `Unhold` 同时清 `Held` 并接替），技能减速保留原到期；净化（全来源移除）、死亡、换图、`EndBy` 对 `Held` 同样生效，`Held` 里的实例从未生效，结束时不发结束钩子。区域在内时，区域那份被别的途径移除会补回。没有新增或改动 `port.Status` 字段：`Held` 不随换图导出（现有 HIGHEST 状态 slow、anti_heal、shield 换图都 REMOVE）。测试 `status/highest_test.go`、`world/hazard_slow_test.go`；原 `TestStackHighestInGroup`、`TestDeepMarshSlowsAndTakesTheHigherSlow` 断言不变。
      - ⑤`CFG-X-PORTAL` 加一条：区域出口的落点（`arrival_point_id` 出生点的中心）与对端出口（目的图上通回源图的出口）触发圈的距离必须大于 0（圈边界算圈内，同 `scene.exitAt`），不满足时报出口、落点、对端出口与 GATE 标记 ID（`gamedata/check/portal_landing.go`，测试 `portal_landing_test.go`）。正式配置还没有 `world/portals` 行，现有数据通过；夹具 `world/testdata/handoff` 两个落点离对端出口圈 6 m、7.8 m（半径 2 m），也满足。
      - 补充（总指挥 2026-12-08 对缺口的裁决）：⑤扩大为落点不能在目的图任何出口的触发圈里（圈边算圈内），报错带出口、落点、所在出口与 GATE 标记 ID；现有数据与夹具仍通过。较弱实例暂不随换图和存档带走：`port.Status` 注释加待办；`CFG-X-STATUS-STACKS` 加一条，HIGHEST 状态标 `on_map_change: KEEP` 即报错，直到较弱实例随换图带走为止（不新增检查编号）。测试 `gamedata/check/highest_keep_test.go`、`portal_landing_test.go`。
      - 事件（总指挥 2026-12-08）：放进 `Held` 的实例不发 `combat.effect.applied`；它接上成为生效实例时才发（`duration_ms` 为它自己到期的剩余时间，到期时间不变），同源刷新照旧。容器 `Holds`、`TakePromoted`，场景 `scene/held.go`。测试 `status/highest_test.go` `TestHighestPromotionIsReportedOnce`、`scene/held_test.go`。服务端目前没有任何“效果结束”事件（遥测、战斗事件流、`EffectRemoved` 下行都没有发送方），“强者结束”这一条无处可发，已报总指挥。
    - ISS-273①③④ 落地（2026-12-09，总指挥裁决）：
      - ①出口阻挡状态注册表 `scene.ExitBlocks`（`scene/exitblocks.go`）：每个状态登记 `ExitBlock{State, Code, Holds(*Scene, *Entity) bool}`，空名、缺判定或错误码、重复登记都拒绝；`DefaultExitBlocks` 现只登记 `IN_COMBAT`（`WORLD_IN_COMBAT`，原“战斗中”分支改为经注册表）。装配时 `Options.ExitBlocks`（空则默认表）解析每行 `blocked_states`，出现未登记的状态名装配失败（与 NPC 状态要求未知值同样在启动时报错；本进程不运行的源图的行也校验）。引擎遍历解析好的列表，不按状态名写分支。各系统建好时在装配前向注册表登记，每接入一个配一个测试。
      - ④交接中锁定：交接开始时停下当前移动（发 `ACTION_LOCKED` 位置纠正）、关自动攻击；交接结束前 `MoveIntent`、`SkillSubmit`、开自动攻击一律回 `WORLD_BUSY`（与交接中传送、NPC `NOT_MAP_TRANSFER` 用的同一个码；移动另发 `ACTION_LOCKED` 纠正）。回城读条完成后等位置事务的那段同样锁定，但不因受伤取消。等待期间受到他方有效伤害（含护盾吸收）或任何战斗事件（`engage`，含被怪物仇恨）取消交接、告知 `WORLD_IN_COMBAT`，交接标记保留（仍锁定）到世界结束它，防止回滚未完时又发起一次交接。交接带编号（`entity.HandoffID`、`ExitRequest.ID`），世界在循环里的每一步都核对编号，`EndHandoff` 只结束同编号的交接。资产命令全部出结果时、提交位置事务后真正离图前，各在地图循环里重做一遍出口预检（`Scene.HandoffCheck`）。超时仍回 `WORLD_BUSY`。
      - ③补偿事务（`world/handoff_rollback.go`）：位置已提交（区域出口的位置事务，或传送扣费与位置的事务）后角色死亡、交接被取消、离图前预检失败、目的图加入失败时，先提交反向位置事务，成功后才留在或放回源图。派生规则：请求号 = 原请求号 + `:rollback`（区域出口原请求号 `handoff:<源实例>:<角色>:<tick>`，传送为资产命令的 `request_id`）；原因同原事务，From/To 对调，`portal_id` 空，落点是交接开始时角色所在处（交接中不能移动），内容全由交接请求决定，重发得同一请求。补偿失败：把角色从源图移出、不存世界态（以数据库已提交位置为准，下次登录照数据库位置加载）、释放在线占位、按 `Downlink.Disconnect`（错误码取补偿失败的码）断开，网关随后的离开找不到地图，玩家可重新进入。位置事务被拒（未提交）照旧不补偿；登出或已被别的途径移走的角色不补偿（它自己的存档与位置为准，补偿可能覆盖更新的移动）。“位置事务不推进 snapshot_at”保留。ISS-274⑤ 一并按此处理：传送提交时角色已死，场景交出 `Undo` 请求，世界只补偿位置（本图与跨图路线都是），扣费退还不在本次。
      - 测试：`scene/handoff_lock_test.go`（注册表登记与解析、`IN_COMBAT` 经注册表判定、交接请求字段、移动施法自动攻击被拒、受伤与进战取消、回城等待不取消、`HandoffCheck` 重做预检、死后传送提交交出 `Undo`），`world/handoff_rollback_test.go`（登记状态拦截、未登记状态装配失败、提交后死亡补偿并留下、派生请求确定、补偿失败不进任何图并断开且不存档、加入失败补偿后放回、等待中进战补偿、提交前取消不提交、离图前预检失败补偿、传送提交后死亡补偿位置）。原有断言未改；`fakeRelocator` 加了 `hook`、`failWhen`，测试 `frames` 记录断开。
      - 待裁决：补偿事务的原因沿用原事务（TELEPORT/REGION_EXIT），`MapTransferReason` 没有“回滚”值；B 线若将来在位置事务里按 TELEPORT 收费（`relocdb.Fees`），需按请求号后缀 `:rollback` 跳过，或另加原因值（改 proto，未做）。正式 `world/portals` 若列出尚未登记的状态（GRAY_NAME 等 24§6.2 的禁止状态），服务启动会失败：D05 录出口时先只填已登记的状态，或请总指挥定是否改为“未登记的状态暂不拦截、只告警”。
  - 对账 2026-12-30（勾选）：试玩清单“走进山海城”“步行进入黑水泽”已在开发机 build 34d6c87f 实跑通过（5651b6dd，e2e/p2/4-playtest.spec.ts 第 16、17 步，2026-12-29；第 17 步经山海城东门进黑水泽，青丘东侧出口只有离线可达性测试 TestNewMapsPointsAndGatesReachable）；ISS-395 交接卡在传送中已修（a2bbd858、5b7ebb42，已部署）

- [x] **P2-A15 回城读条、界碑发现与传送落点**（S；依赖 P2-A14；扣费依赖 P2-B12）
  - 依据：`02_requirements/09`§7；`02_requirements/24`§6；`04_ux/02`§4.2 的 UI-HUD-007；FR-TELE-001
  - 测试先行：
    - [x] 回城读条时长读配置；受到有效敌对伤害、移动、施法任一发生即中断并返回原因；中断后进入冷却
    - [x] 战斗状态下不能开始回城
    - [x] 读条完成：角色出现在本区域营地的指定落点；重连后查询到的是已完成或已中断的确定结果
    - [x] 第一次徒步走进区域营地的界碑范围：记录界碑已激活（通过 B 线事务），再次进入不重复记录
    - [x] 传送的世界态前置检查：战斗中、读条中、死亡时被拒，不发起扣费
    - [x] 传送事务成功后落在目的地的指定安全出生点；事务失败时角色不动
  - 实现：
    - [x] 读条组件（可被 P4 的撤离复用）：开始、中断原因、完成
    - [x] 界碑范围检测与领域事件（领域事件由 B 线激活事务提交时发，见下）
  - 完成标准：测试通过；试玩清单“回城”“传送”两步可完成
  - 对账 2026-12-29：代码与测试已完成（子项全勾；回城、界碑、传送测试本次离线复跑通过；P2-B12 已勾，`npc/transport` 路线与 `world/landmarks` 界碑已录），只差试玩清单“回城”“传送”两步在开发机走通
  - 进展（2026-12-08，世界侧完成；任务框待 B 线 P2-B12 实现界碑激活与传送扣费、D 线录入界碑与传送路线后勾）：
    - 配置：新表数据 `npc/recall_rules`（回城键、归营符两行），`NPC-RECALL-V1` 加 `hotkey_channel_ms` 10 秒、`interrupt_cooldown_ms` 30 秒（09§7）；成功冷却 null（ISS-196）。`world/travel` 读回城规则与 `npc/transport` 路线；装配读 `world/landmarks` 里 `is_waystone` 的行（标记取地图 LANDMARK 点，半径 `discover_radius_m`）与从各图出发的路线（落点取目的图 `spawn_id` 出生点；目的图不在本进程的保留、扣费前拒绝）。
    - 读条组件 `scene/channel.go`：实体 `Channel`（ID、种类、规则、开始与到期绝对时刻、物品与请求 ID）；开始发 `ChannelStarted`，中断发 `ChannelInterrupted`（本人那份带冷却到期），到期在时间线阶段完成发 `ChannelCompleted`；`SelfState.channel`、`recall_ready_at_unix_ms` 填上。读条不存档，离图即清（DEC-2026-108）。
    - 回城 `scene/recall.go`：`RecallStart`/`RecallCancel`。拒绝：死亡 `WORLD_ENTITY_DEAD`、交接中或已有读条 `RECALL_NOT_ALLOWED`、冷却中 `RECALL_ON_COOLDOWN`、战斗中 `RECALL_IN_COMBAT`、本图没有营地落点 `RECALL_NOT_ALLOWED`。打断按规则 `interrupt_on`：移动（MoveIntent）、施法（任一施法开始）、受到他人伤害（HP 与护盾吸收合计大于 0）、Esc、再按回城键；这些都进 30 秒冷却（冷却表键 `recall:HOTKEY`，绝对到期、随存档与跨图）；死亡、离图结束读条不进冷却。读完交 `Relocator`（原因 RECALL，源图与目的图同为本图），提交后放到营地落点并发 TELEPORT 纠正，失败角色不动并收错误码，等待期间按交接中处理。
    - 界碑 `scene/waystone.go`：移动后检测走进发现圈，活着的玩家每张图每个界碑只交一次激活（`world.Deps.Waystones`，B 线 `port.WaystoneActivator`，幂等键 `waystone:<角色>:<界碑>`）；加入地图或被服务器放进圈内（传送、回城、复活）不算徒步，走出再走进才算；激活失败可再次走进重试。
    - 传送 `scene/teleport.go`：前置检查先世界态（死亡、战斗、读条 `WORLD_CHANNELING`、交接中 `WORLD_BUSY`），再 NPC，再路线（不存在 `INVALID_ARGUMENT`、目的图不在本进程 `WORLD_MAP_UNAVAILABLE`），被拒只交内核记拒绝、不打标记。资产网关加“已提交”钩子（`Gate.SetCommitted`，与 `SetUsed` 同一套防重放判定）：提交成功后同图放到落点，跨图交给交接（`ExitRequest.Committed`，不再调 `Relocator`，`MapTransferNotice` 原因 TELEPORT）；失败不动。
    - P2-A17 待接⑥接上：`NOT_CHANNELING` 看实体读条，`NOT_MAP_TRANSFER` 看交接标记（拒绝码仍 `WORLD_BUSY`）。
    - 测试：`world/travel` 3 项；`scene` `TestRecallChannelCompletesAtCamp`、`TestRecallInterruptions`（移动、施法、受击、Esc、再按）、`TestRecallRefused`、`TestRecallInterruptedByDeath`、`TestRecallResultAfterReconnect`、`TestRecallLandsAfterPositionCommit`、`TestRecallNeedsACamp`、`TestWaystoneFirstWalkInActivates`、`TestWaystoneNotByPlacement`、`TestWaystoneRetryAfterFailure`、`TestTeleportWorldPrecheck`、`TestTeleportLandsOnlyAfterCommit`、`TestTeleportToAnotherMapHandsOff`、`TestNPCStateRequirementsSeeChannelAndHandoff`；`assets` `TestGateCommittedHookOncePerCommittedCommand`；`world` `TestAssembleBindsTravel`、`TestRecallCommitsThroughTheRelocator`、`TestWaystoneActivatedThroughTheBLine`、`TestTeleportHandsOffAfterItsTransaction`（夹具 `testdata/handoff` 加了界碑、传送 NPC 与路线）。
    - 待裁决（原文没写，先按保守口径实现，代码注释已标）：①营地落点没有配置字段，取本图离角色最近的复活点（P2 一个区域一张图；山海城没有复活点，回城被拒）；②Esc 与再按回城键算中断、进 30 秒冷却（ISS-197 把它们与移动并列）；③护盾全额吸收的伤害也算“有效敌对伤害”；④无伤害的控制不打断（09§7 未列）；⑤提交与回调之间角色死亡时传送不移动角色（B 线已写目的地）；⑥归营符被打断后的冷却按“与回城相同的中断规则”取同一参数。
    - 留给他方：B 线实现 `WaystoneActivator`、`Teleport` 扣费与位置同一事务（B.md 他方请求）；D 线录入正式 `world/landmarks` 界碑与 `npc/transport` 路线（现为空，试玩清单两步要等数据）；客户端回城按钮与读条条（P2-C10）。
  - 进展（2026-12-09，ISS-274、ISS-275 裁决落地的世界侧，外加补偿事务收尾）：
    - 错误码（92df1772）：`ERROR_CODE_CHANNEL_INTERRUPTED = 14`（通用码无前缀，契约测试要求落在公共段 1–999）、`ERROR_CODE_RECALL_ALREADY_IN_TOWN = 1054`。归营符被打断（含死亡）交内核的拒绝码改为 `CHANNEL_INTERRUPTED`；回城键被打断仍只发 `ChannelInterrupted` 事件、不另回错误帧。
    - ISS-274②（含补充）：只有伤害（含护盾吸收）与硬控打断进打断冷却（`scene.coolsDown`）；自己走动、施法、Esc、再按回城键都不进冷却，可立刻再回城或再用符；归营符自己走动或取消不扣符、不进冷却。死亡、离图照旧不进冷却。
    - ISS-274④：状态字典新字段 `interrupts_channel`（布尔，省略为 false；`skill/status` schema、`combat.StatusDef.InterruptsChannel`、绑定）。填 true：stun、knockup、fear、daze、knockback（05§7.0 的打断来源）、silence（裁决列入）；root、slow 不填；disarm 设计与裁决都没列，未填（已报总指挥）。状态落到读条者身上（`addInstance` 统一入口，处理器效果与以后的控制管线都经过它）时按该标记打断，原因 `CONTROL`。回城规则的 `interrupt_on` 没有控制项，硬控对所有读条一律生效。注意：通用控制管线尚未建（`errControlLater`），目前只有处理器效果能把硬控落到角色身上。
    - ISS-274①：`world/maps` 加可选字段 `camp_point_id`（本图任意 marker_type 的标记点）；`CFG-X-MAP-REFS` 加校验：必须是标记点、圆心在安全区内（圈边算圈内，`mapsrc` 新索引安全区形状）；世界装配同样校验（不在安全区或找不到标记装配失败）。落点：配置了营地 → 营地；没配且地图 `scene_type` 为 `SAFE`（山海城）→ `RECALL_ALREADY_IN_TOWN`；其余 → 最近复活点，没有复活点 → `RECALL_NOT_ALLOWED`。归营符同样。正式数据由 D05 录（D.md 他方请求）。
    - 回城 `blocked_states` 改用出口阻挡注册表（`scene.ResolveRecallBlocks`，装配时解析，未登记状态名装配失败，引擎不按状态名比较）；`ExitBlock` 加可选 `RecallCode`（`IN_COMBAT` 给 `RECALL_IN_COMBAT`）。按 ISS-276 裁决 A，`npc/recall_rules` 去掉未登记的 `GRAY_NAME`、`RED_NAME`（行为不变：原来就不拦截），待 P4-A04、P4-A05 登记时补回（灰名两行都要，红名只归营符一行）。
    - 补偿标记：`port.Relocation.Compensation`，世界的回滚请求置 true，原因沿用原事务；relocdb 不收费与幂等比较登记在 B.md 他方请求。
    - 结果未知重发（`world/relocate_retry.go`）：非 `*port.Error` 的错误视为结果未知，用同一请求号、同一内容重发，次数与间隔读 `ASSET-TX-V1` 的 `asset_tx.unknown_query_attempts_count`（3）、`unknown_query_backoff_ms`（500）；区域出口、回滚、回城三处都走它，均在循环外协程。重发用完仍未知：区域出口与传送按“可能已提交”提交补偿（补偿同样重发），告知 `WORLD_BUSY`；回城不动、告知 `WORLD_BUSY`（同图，世界存档仍是最后写入者）。
    - 测试：`scene` `TestRecallInterruptions`（改为只有伤害、硬控进冷却，加 stun）、`TestRecallOwnCancelRestartsAtOnce`、`TestRecallSoftControlDoesNotInterrupt`、`TestRecallCampAndTown`、`TestRecallBlockedThroughTheRegistry`、`TestTalismanInterruptedConsumesNothing`（加 stun，走动与 Esc 不进冷却、可再用，拒绝码 `CHANNEL_INTERRUPTED`）；`TestRecallResultAfterReconnect` 的中断改为受击（Esc 不再进冷却，断言不变）；`world` `TestRecallLandsOnTheConfiguredCamp`、`TestRecallInTownRefused`、`TestCampPointMustBeASafeMarker`、`TestRecallBlockedStatesResolveAtAssembly`、`TestUnknownRelocationIsResentUntilDefinite`、`TestUnknownRelocationExhaustedRollsBack`、`TestUnknownRollbackIsResent`、`TestRefusedRelocationIsNotResent`、`TestUnknownRecallRelocationIsResent`，回滚相关期望加 `Compensation: true`；`gamedata/check` `TestMapCampPointInSafeZone`；`gamedata/bind` 正式状态字典的 `interrupts_channel`。夹具 `testdata/handoff/test_marsh.yaml` 加两个 INTERACT 标记。
    - 未做：ISS-275① 退还 1 张符的世界侧接线（B 线接口 ad4afa6e 已合入，另派）。（2026-12-09 已做，见 P2-A16 “ISS-275① 世界侧接线”）
  - 进展（2026-12-09，ISS-279 裁决落地）：
    - `world/maps.recall_mode`（CAMP、IN_CITY、FORBIDDEN）：schema 加字段；`CFG-X-MAP-REFS` 加 CAMP 必须填 `camp_point_id`；世界装配同样校验（取值不认识、CAMP 没营地装配失败）。IN_CITY 回城与归营符回 `RECALL_ALREADY_IN_TOWN`，FORBIDDEN 回 `RECALL_NOT_ALLOWED`（不改 proto），两者只认显式配置，配了营地也拒绝（`scene.Config.Town`、`RecallForbidden`）。去掉 988f6b99 的“SAFE 且无营地”推断。
    - 过渡做法（后端协调定，总指挥同意）：字段暂可省略，省略时按 CAMP 语义（营地或最近复活点），不看场景类型；`world.NewService` 对每张没填的图记一条告警（带 `map_id`）。正式 w01 未填（数据不动），D05 全部填好后改必填（D.md 他方请求）。
    - ISS-279②：缴械不打断读条（状态字典 disarm 原本就没填 `interrupts_channel`，行为不变）；“硬控打断所有读条”处（`scene.channelOnStatus`）已有注释：出现不可打断的读条时回来重审（f1313dcf）。
    - 测试：`world` `TestRecallModeOmittedIsCamp`、`TestRecallModeForbidden`、`TestRecallModeChecksAtAssembly`、`TestRecallModeOmittedWarnsPerMap`；`scene` `TestRecallForbidden`，`TestRecallCampAndTown` 末段期望改为 IN_CITY 配了营地也拒绝；`gamedata/check` `TestMapRecallMode`。夹具 `testdata/handoff/config.yaml` 的 test_city 填 `recall_mode: IN_CITY`（`TestRecallInTownRefused` 断言不变）。
  - 对账 2026-12-30（勾选）：试玩清单“回城”“传送”已在开发机实跑通过（5651b6dd，e2e 第 15–17 步，build 34d6c87f，2026-12-29；回城读条、走动中断、传送扣 71 灵石与“未发现”分支都覆盖）；ISS-395 回城卡在传送中已修（a2bbd858、5b7ebb42）

- [x] **P2-A16 消耗品使用：药品与归营符**（S；依赖 P2-A03、P2-A15；消耗事务依赖 P2-B05）
  - 依据：`02_requirements/24`§3.1；`02_requirements/05`§6.4、§10.2“药品恢复增幅”一行；FR-NPC-001、FR-BAG-001
  - 测试先行：
    - [x] 归血散：规定时间内按每秒比例恢复生命，计入五秒恢复预算；回灵散恢复灵力
    - [x] 两种药共享冷却；冷却中使用被拒且不消耗物品
    - [x] 低阶药给高境界角色使用：恢复量按药品与角色的境界倍率之比折算（NS-02 后半句，用夹具角色）
    - [x] 使用是资产命令：先提交消耗事务，成功后才生效；同一 `request_id` 重复提交只消耗一份、只生效一次
    - [x] 归营符：触发与回城相同的读条与中断规则；消耗事务在读条完成时与位置转移一起提交，读条被中断时不消耗（按 FR-TELE-001“失败不扣费”处理；符的消耗时点与回城键的关系原文没有单独写明，见 P2-S00 待裁决项）
  - 实现：
    - [x] 消耗品效果表（数据驱动）；循环内前置检查后提交 B 线的消耗事务（对账 2026-12-29：af6074cc、0cf47920 / `world/itemuse` `TestFormalPotionRules`，`scene` `TestPotionUseAppliesAfterCommit`、`TestTalismanConsumedWhenChannelCompletes`）
    - [x] 落地时去掉 `item/item_templates` 里各消耗品的 `use_closed: true` 标记（总指挥 2026-12-08 裁决：P2-A16 前 ITEM_USE 拒绝读条类与带冷却组的消耗品，B 线 P2-B05 已按此标记拒绝）；求援烟标按 ISS-263⑤ 暂时保持关闭（条文 2026-12-29 补，总指挥裁定；药品 af6074cc、归营符 662142e2 已去掉）
    - [x] 药品冷却组接通时，归营符同时查模板上的 CONSUMABLE 冷却组（ISS-275③，现只有归营符自己的打断冷却）
    - [x] ISS-274②④、ISS-275② 裁决落地：自己取消不进冷却；硬控按状态字典“打断施法”标记打断；读条被打断统一回 `CHANNEL_INTERRUPTED`（进展见 P2-A15 “ISS-274、ISS-275 裁决落地”）
    - [x] ISS-275① 位置失败退还 1 张符（派生 request_id、原绑定、账本记退还）：B 线退还接口（ad4afa6e、02208396）由世界侧接上（进展见下“ISS-275① 世界侧接线”）
  - 完成标准：测试通过；NS-02 的恢复折算部分通过
  - 完成 2026-12-30：测试先行五项、实现五项全部勾上。归营符查 CONSUMABLE 冷却组（ISS-275③）由 8d10a4a4 落地。求援烟标按 ISS-263⑤ 裁定继续 `use_closed`，标记位置 60 秒的效果没有字段，随后续任务开放，不挡本任务。NS-02 恢复折算部分由 `TestFormalPotionRules` 与夹具角色测试覆盖。
  - 对账 2026-12-29：剩余两项。`use_closed`：药品（af6074cc）与归营符（662142e2）已去掉，求援烟标仍是 `use_closed: true`（ISS-263⑤，标记位置效果没有字段），所以这项未勾；归营符查 CONSUMABLE 冷却组（ISS-275③）未做
  - 进展（2026-12-08，药品部分；归营符留到 P2-A15 之后，`use_closed` 保持）：
    - 规则：`world/itemuse` 读 `item/item_templates` 里 `use_kind` 为 RECOVER_HP、RECOVER_MP 的模板（效果 `use_effect_id`、冷却组 `cooldown_group`、冷却 `cooldown_ms_ref`、阶数 `realm_tier`）；`rules/realm.TierMultiplier` 把阶数换成境界倍率。
    - 流程：资产网关（`world/assets`）从经手的视图记下每件物品的模板（`TemplateOf`）。ITEM_USE 进地图循环时，场景前置检查（`scene/itemuse.go`）：有使用规则的物品，角色须存活、一次只用一个（在途使用回 `ASSET_PENDING`）、冷却组未在冷却（回 `BAG_ITEM_ON_COOLDOWN`），被拒的命令照常交内核存档、不消耗、不打待处理标记。内核提交消耗成功后，网关对本循环提交的那条只回调一次（`SetUsed`；重发同一 `request_id` 得到的旧结果按“提交时刻早于这次收到时刻”识别，不回调），场景设冷却、发 `CooldownSync`、按物品境界施加效果（`PotionTotal` 传 r_item 与 r_角色）。
    - 冷却存在角色冷却表里，键为 `group:<冷却组>`（常量 `scene.CooldownGroupPrefix`，如 `group:CONSUMABLE`），绝对到期时间，随技能冷却存档与跨图；前端按前缀显示药品冷却。
    - 配置：去掉归血散、回灵散 10 个模板的 `use_closed`；归营符、求援烟标仍关闭。
    - 测试：`world/assets` `TestGateKnowsTemplatesFromViews`、`TestGateUsedHookOncePerCommittedUse`；`world/itemuse` `TestFormalPotionRules`；`rules/realm` `TestTierMultiplier`；`scene` `TestPotionUseAppliesAfterCommit`、`TestPotionsShareCooldownAndRefuseWithoutConsuming`、`TestPotionResendAppliesOnce`、`TestLowTierPotionScaledByRealm`；`domain/inventory` `TestFormalConsumablesUseClosed` 改为药品开放。
    - 网关的模板表来自经手视图：没有任何视图提到过的物品，使用一律回 `BAG_ITEM_NOT_USABLE`、不交内核消耗（`TestUnknownItemUseRefused`），所以客户端进图后要先拉整份背包视图。
  - 进展（2026-12-30，ISS-275③ 归营符查 CONSUMABLE 冷却组）：
    - 流程：`world/itemuse` 新增 `Rules.GroupCooldown(template)`，凡模板同时写了 `cooldown_group` 与 `cooldown_ms_ref` 的都有组冷却（归营符 `item_return_talisman` 读到 `CONSUMABLE`、`potion_cooldown_ms` 30 秒，与药品同组同长，时长走配置解析，不写死；没写组或引用的模板不查不设）。`scene/talisman.go` 的 `talismanDefer` 在读条前查组冷却，冷却中回 `BAG_ITEM_ON_COOLDOWN`，与药品被拒同一处理（命令交内核存档为拒绝，不开读条、不消耗）；消耗提交成功且角色落到营地时（`talismanUsed` 的落地分支）才设组冷却（绝对到期，时间取场景时钟，发 `CooldownSync`，与药品共用 `startGroupCooldown`）。读条被打断、被拒、以及落地失败退还的符不设组冷却。
    - 取舍：配置核对后“只查不设”的备选不成立（模板引用指向 `ITEM-CONSUMABLES-V1/potion_cooldown_ms`，非空），所以查也设。死亡、离图时符退还，同样不设组冷却。
    - 测试：`itemuse` `TestFormalGroupCooldowns`；`scene` `TestTalismanChecksConsumableGroupCooldown`、`TestTalismanStartsConsumableGroupCooldownOnCommit`。
  - 进展（2026-12-09，ISS-275① 世界侧接线）：
    - 接口：`port.TalismanRefunder`（`RefundTalisman(ctx, character, useRequestID) (*pb.AssetCommandResult, error)`，`world.Deps.Refunds`）；`cmd/shj-gameserver` 的 `talismanRefunds` 由角色查账号（itemdb `AccountOf`）后调 `inventory.Refunder.RefundChannelledUse`。查账号失败视为结果未知；Refunder 的错误（请求格式错）视为确定失败。
    - 流程：场景把归营符那条使用的 request_id 放进位置事务请求（`scene.RecallRequest.UseRequestID`，回城键为空）。位置事务被拒或重发用完仍未知（人没动）时，世界在回城自己的协程里退还（`world/talisman_refund.go`），每次发送受资产提交超时约束；结果未知（非 `*port.Error` 的错误、无结果或 `UNKNOWN`）用同一请求按 `asset_tx.unknown_query_attempts_count`、`unknown_query_backoff_ms` 重发；结果投递回地图循环 `Scene.TalismanRefunded`：重新拉背包视图（`CONTAINERS`），退还回 `BAG_FULL` 时给玩家发 `BAG_FULL` 错误帧（审计事件由内核写，世界只记告警日志），其他失败只记错误日志（玩家已收到位置失败的错误码）。未装配退还接口时只记日志。
    - 测试：`scene` `TestTalismanRecallCarriesTheUse`、`TestTalismanRefundedRefreshesTheBag`；`world` `TestRefusedTalismanPositionRefundsOnce`、`TestTalismanRefundOnlyForAFailedTalisman`、`TestUnknownTalismanRefundIsResent`、`TestTalismanRefundBagFullTellsThePlayer`、`TestTalismanRefundWithoutRefunderLogs`；`cmd/shj-gameserver` `TestTalismanRefundsAdapter`。
    - 未覆盖：消耗提交后、发位置事务前角色死亡、离图或营地落点不可用（`campFor` 拒绝）时不发位置事务，符照旧不退（原注释“the talisman stays spent”，裁决只写了位置事务失败）。
    - 待接：角色在提交与回调之间死亡或离图时，物品已消耗、效果不施加（原文没写）。
  - 进展（2026-12-09，归营符世界侧；`use_closed` 未去，见下）：
    - 流程（`scene/talisman.go`）：资产网关新增“先交场景”钩子（`assets.SetDefer`，`assets/hold.go`）。ITEM_USE 的物品模板是某条回城规则的 `consume_item_id`（`npc/recall_rules` 的 recall_talisman 行）时，场景接管这条命令：先过物品前置检查与回城键同一套开始条件（死亡、交接中、已在读条、冷却、战斗、本图无营地），被拒照常交内核存档；通过则开 CAMP_TALISMAN 读条，`ChannelStarted` 带物品 ID 与 `request_id`，命令留在读条里、内核看不到。读条中同一 `request_id` 重发不另起读条。
    - 中断：与回城相同（规则 `interrupt_on`：移动、施法、有效敌对伤害、Esc；不含再按回城键），进入归营符的打断冷却（`recall:RETURN_TALISMAN`，绝对到期）；被打断（含死亡）时把命令以 `BAG_ITEM_NOT_USABLE` 拒绝交内核，不消耗，重发得到同一答复。离图时读条丢弃、命令不答复。
    - 完成：读条完成的 tick 把命令交内核（`assets.Release`，收到时刻记为完成时刻，仍过世界前置检查）；内核提交消耗后（`SetUsed` 回调）按回城键的落地走：装了位置事务时经 `Relocator`（原因 RECALL），否则直接落营地。消耗提交前回城键与再一张符都被拒（`RECALL_NOT_ALLOWED`），同一时间只有一次位置转移。
    - 测试：`world/assets` `TestGateDeferTakesCommandBeforeKernel`、`TestGateReleaseAndDropTakenCommands`；`scene` `TestTalismanConsumedWhenChannelCompletes`、`TestTalismanLandsThroughThePositionTransaction`、`TestTalismanInterruptedConsumesNothing`、`TestTalismanRefused`。
    - 待裁决：①消耗与位置是两个事务（内核 ITEM_USE 先、位置事务后），位置事务在消耗之后失败时符已消耗、人不动；②打断的拒绝码借用 `BAG_ITEM_NOT_USABLE`（没有专用码，原因看 `ChannelInterrupted`）；③模板上的 CONSUMABLE 冷却组是占位，`world/itemuse` 不给归营符使用规则，所以不设也不查冷却组，只有归营符打断冷却。
    - `use_closed` 未去：`domain/inventory` 的 `TestFormalConsumablesUseClosed` 断言归营符仍关闭，A 线不改 B 线目录，已在 `B.md` 他方请求登记；测试改好后去掉 `item_return_talisman` 的 `use_closed` 即开放。求援烟标保持 `use_closed`（ISS-263⑤：标记位置 60 秒的使用效果本表无字段，随后续任务）。

- [x] **P2-A17 NPC 实体与服务交互：刷出、可见、可选中，打开服务与距离前置检查**（M；依赖 P2-S04、P2-B04；青丘驿 6 名 NPC 的站位与服务数据依赖 P2-D06 的青丘驿部分，之前用测试夹具配置；总指挥 2026-12-08 补入，排在 P2-S06 之后、P2-B10 其余与 P2-B11 之前）
  - 起因：任务清单漏了 NPC 实体与交互。P2-D06 只有配置，P2-A14 管多地图与交接，P2-S04 只写了“距离某类 NPC”的前置检查表，P2-C14 是客户端。现在 `EntityKind` 只有玩家、怪、木桩，服务端不看 `npc_entity_id`，等于仓库、商店可以远程存取，与 `02_requirements/24`§1 不符。
  - 依据：`02_requirements/24`§1、§4、§9、§11（`npc_definition`、`npc_service` 两表）；`05_technology/02`§1.1 前置检查表；`02_requirements/15`§8；`04_ux/02` 的 NPC 交互与服务菜单；FR-NPC-001
  - 协议增量（只增不改；编号落地时在 `README.md` 合同变更登记）：`EntityKind` 加 NPC；实体外观带 `npc_id` 与 `art_id`（已有字段 18）；上行“对 NPC 打开服务”意图（`npc_entity_id`）；下行服务菜单（`npc_entity_id`、`npc_id`、每项服务的 `service_id`、类型、是否开放与不开放原因）。距离不够、状态不允许都用已有错误码（`ERROR_CODE_WORLD_NPC_OUT_OF_RANGE` 1060 等），不新增错误码。
  - 测试先行：
    - [x] 地图加载时按 `npc_definition` 在规定站位刷出 NPC，不移动、不可攻击、不进仇恨与目标资格；进入可见范围的玩家收到 NPC 实体与外观
    - [x] 打开服务：距离在该服务的 `distance` 以内、满足 `state_requirements`（不在战斗、未死亡、不在读条、不在地图迁移、没有未完成的资产事务）时返回服务菜单；距离不够返回 1060；本阶段未开放的服务标“未开放”
    - [x] 需要 NPC 的资产命令（仓库存取、商店购买、撤销、出售、回购、传送、任务交付）在地图循环前置检查里校验 `npc_entity_id`：必须是本图里提供该类服务的 NPC 且在距离内。`npc_entity_id` 为 0、不存在、不是 NPC、服务不符、距离不够，一律按 1060 拒绝，不提交事务、不打待处理标记（**不做远程存取**，总指挥 2026-12-08）
    - [x] 已有的仓库、商店集成测试改为先在角色旁放一个夹具 NPC，再走同一条路径（核对后没有要改的：经地图循环发资产命令的已有测试只发 ITEM_MOVE、拾取等不需要 NPC 的命令；仓库的数据库测试直接调领域服务，不经地图循环。新的经循环测试一律先放夹具 NPC）
  - 实现：
    - [x] NPC 是地图循环里的实体种类，行为只有站立与朝向；交互距离、状态要求全部读 `npc_service` 配置，代码不写距离
    - [x] 前置检查表（P2-S04）里“距离某类 NPC”一列按本任务实现
  - 进展（2026-12-08）：`world/npc` 读 `npc/npcs`（npc_definition）、`npc/shops`（npc_service），服务引用必须存在、类型与状态要求取 Schema 的封闭清单、距离按米（可 .5）换毫米；地图装配时站位取该图 `marker_type=NPC` 的标记，不在图内或在阻挡里装配失败。场景建好时放入 NPC 实体（`entity.NPC`，外观带 `npc_id` 与 `art_id`=visual_id，不进人口统计），`hit.Hostile` 对 NPC 一律为假（技能、自动攻击、冲刺、区域效果都不选它，怪物不打它）。`NpcServiceOpen` 逐项判定：本阶段未开放（市场、炼器、兽魂维修）标 `NOT_OPEN`；距离不够或状态不满足标 `BLOCKED` 与已有错误码；一项都够不着回 1060，够得着的已开放服务全被状态挡住回该状态码。资产网关的 `Precheck` 由场景接上：带 `npc_entity_id` 的命令（仓库存取、商店买与撤销、出售与回购、传送、任务接取与交付、对话选择）不合法一律 1060，经内核记拒绝、不打待处理标记。`data/config/npc/` 放了 `npcs`、`shops` 空表（正式数据 P2-D06）；测试夹具 `server/internal/world/npc/testdata/fixture.yaml`。测试：`world/npc` 4 项、`scene` `TestNPCStandsStillVisibleAndNeverATarget`、`TestOpenServicesChecksDistanceAndPhase`、`TestOpenServicesChecksStateRequirements`、`TestAssetCommandsNeedTheirNPCInRange`、`world` `TestMapLoadSpawnsConfiguredNPCs`、`TestWarehouseCommandNeedsTheNPCThroughTheLoop`。待裁决与未做见下方“待接”第③–⑥条。完成标准里“w01 可见、可点”等 P2-D06 录入青丘驿数据后成立。
  - 裁决与后续（总指挥 2026-12-08）：①资产命令也套用该服务的 `state_requirements`（战斗中不能存取仓库，15§7），被挡回该状态的错误码、不打待处理标记；`NO_OPEN_ASSET_TRANSACTION` 只用于打开服务，不用于资产命令（命令之间靠待处理标记串行）——已做，`TestAssetCommandsMeetTheServicesStateRequirements`；②站位标记 `enabled: false` 的 NPC 不刷出——已做，`TestDisabledStandMarkerSpawnsNoNPC`；③`ShopSell` 归 BUYBACK、任务与对话归 QUEST、地图迁移中暂用 `WORLD_BUSY` 1003，按暂定执行；④“未开放”改为配置开关，D 线在 `npc_service` 加列，落地后 A 线改读该列
  - 完成标准：测试通过；青丘驿 6 名 NPC 在开发机 w01 可见、可点；前端据此打开 P2-C03 仓库开关与 P2-C07 商店入口（P2-C14 的 NPC 显示与交互）
  - 对账 2026-12-29：代码与测试已完成（子项全勾；`world/npc`、`scene` 的 NPC 测试本次离线复跑通过；青丘驿 NPC 数据由 P2-D06 录入），只差开发机 w01 上“可见、可点”的实机核对与前端入口确认
  - 对账 2026-12-30（勾选）：青丘驿 NPC 在开发机 w01 可见、可点，由 e2e 在 build 34d6c87f 上实跑（陆沉舟、顾长林、鹿青崖三处站位点开服务菜单；4-playtest、1-asset-once）；商店入口走 P2-C07。青丘驿另外 6 名 NPC（白砚、程鹤、程掌柜、祁小锤、阿绫、闻溪照）由前端 2026-12-30 用 e2e 号 p2-two-jia 在开发机逐个点开服务菜单，全部能打开（截图在前端会话的 scratchpad live/npc-a17/jia/，不进 git）；从南侧点程掌柜被帐篷挡住的寻路问题前端另查

- [x] **贴墙滑（总指挥 2026-12-08 裁决，用户反馈）**（S）
  - 起因：客户端预测（`web/src/world/predict/step.ts` 的 `walkDirection`）斜撞阻挡时贴墙滑，服务端在第一个被挡的步就停住，长时间斜推墙两边分叉、出现拉回。
  - 第一版（32dc99d9）照搬客户端的按轴滑；总指挥随后裁决改为**沿墙投影（方案 B）**：w01 的山崖、石块多斜边，按轴滑在斜墙上会停住或丢速度（开发机实测西崖东面缓斜墙出两次 8–9 米 DRIFT）。两边同时改成下面的规则，过同一份向量 `server/internal/rules/geom/testdata/slide_vectors.json` 后一起合入。
  - 规则（`rules/geom.Slide(from, to, size, walls)`；`world/move` 方向行走每步调用它，不另写一份）。位置用微米整数，阻挡边与地图尺寸用整毫米，全程整数：
    1. **墙的保护带**：每条阻挡边与地图四条边界各有一个开矩形保护带。边 A→B（先按 x、再按 y 把较小端点当 A），e = B − A，M = max(|e.x|, |e.y|)，W = 1500·M；对点 X：v = e.x·(X.y − 1000·A.y) − e.y·(X.x − 1000·A.x)，u = e.x·(X.x − 1000·A.x) + e.y·(X.y − 1000·A.y)；带内 = −W < v < W 且 −W < u < 1000·|e|² + W。四个面值 g0 = v − W、g1 = −v − W、g2 = −u − W、g3 = u − 1000·|e|² − W，带内全部小于 0；|g| ≤ 4·M 的面值一律当 0（贴面）。行走者始终在所有保护带外（离墙至少 1.5/√2 毫米），取整到毫米后的点与两点间线段都不会碰墙。
    2. **已在带内**（四个面值都小于 0，只会出现在起点）：把这条边的侧面收窄到 W = |v|，可以沿墙或离墙走，不能更近。
    3. **一步**：剩余位移 R = to − from。对每个保护带用 Liang–Barsky 求 X(t) = P + t·R 进入开带的时刻：面值 ≥ 0 且不减的面使这一带整步不挡；进入时刻 t = g/(−dg)，定点 tf = ⌊g·2³⁰/(−dg)⌋（128 位或 BigInt），等时取面号小的；离开时刻同样取下整，进入时刻 ≥ 离开时刻或 ≥ 1 即不挡。取所有带里最早的接触，等时取 A、再 B 字典序较小的边。没有接触就走完整个 R。
    4. **接触**：走到 P + trunc(R·tf/2³⁰)（每轴向零截断），剩余 R 减去这一段，按碰到的面投影：侧面沿 f = e，端面沿 f = (−e.y, e.x)；q = f·R，n2 = |f|²；|f.x| ≥ |f.y| 时 x = trunc(q·f.x/n2)，y = f.y·x/f.x 按该面梯度的 y 分量取整（> 0 向上取整、< 0 向下、= 0 向零），否则对调 x、y。投影后的位移不会进入刚碰到的面（dg ≥ 0），在**同一步**里继续走（撞墙那一步的剩余距离按切向投影用完，不丢）。
    5. **内角**：投影后的位移若进入本步早先碰过、且现在仍贴着（该面值为 0、其余 ≤ 0）的面，停在接触点。直角、锐角内角就此停住、不抖动；钝角内弯（> 90°）投影后离开第一面墙，沿第二面墙继续滑。（总指挥 2026-12-08 确认：只有直角、锐角内角停住，钝角沿第二面墙继续滑；向量含 135° 钝角用例）
    6. **上限**：一步最多处理 4 次接触，第 4 次接触停在接触点。
    7. 恰好垂直撞墙：切向分量为 0，原地不动；贴墙平行走：面值为 0 且 dg = 0，不挡；凸角：沿墙滑过端点后保护带结束，下一步的整步方向绕过去；同时碰到多条边按第 3 条的等时规则；地图边界与阻挡边一样处理。
    - 乘积范围：面值约 10¹⁴，乘 2³⁰ 要 128 位（TypeScript 用 BigInt）；一步不超过 20 米。
  - 服务端：方向行走在微米里推进，位置仍从行走段起点重算，滑动偏移另存不累积；一步完全走不动（垂直撞墙、内角）时运动结束。墙边取自 `mapdata.WallsNear`（步的包围盒外扩 3 毫米），没有边几何的测试地形保持撞墙即停。转向采纳与 DRIFT 用的近期路径记录滑动后的逐 tick 位置。
  - 测试：`rules/geom` `TestSlideAxisWallKeepsTangent`、`TestSlideApproachUsesRestOfStep`、`TestSlideHeadOnStops`、`TestSlideSlantedWalls`（30°、45°、60°，入射 −60°…60°）、`TestSlideInnerCornersStopWithoutJitter`、`TestSlideObtuseBendContinues`、`TestSlideRoundsConvexCorner`、`TestSlideMapBoundary`、`TestSlideVectors`（读向量文件逐帧精确断言；`-update` 重新生成）；`world/move` `TestDirectionSlidesAlongWall`、`TestDirectionStopsInInnerCorner`、`TestDirectionSlidesDownGentleSlope`、`TestSlideStepDoesNotAllocate`；`world/mapdata` `TestWallsNearW01WestCliff`；`world/scene` `TestWallSlideLongPushNoDrift`（客户端模型按新规则每帧调用同一个 `geom.Slide`，推墙 35 秒，含 20°/45°/80° 直墙、交替转向、外角、内角、30° 与 60° 斜墙、w01 西崖东面缓斜墙，没有任何纠正，两边相距不超过 0.4 米）。

### 青丘支线事件源（ISS-343，总指挥 2026-12-26 裁定提前到 P2：三道门槛期要有事可做）

> 排期：四条都排在随机流核对（另一路登记的 ISS-345 起的那项核对任务）之后，按 A18 → A21 顺序做。分类见 ISSUES.md ISS-343：SQ103、SQ104 只用现有目标来源，D 线先录（P2-D17）；下面四条是 SQ101、SQ102、SQ105、SQ106、SQ107 缺的世界侧来源。录数据的部分在 P2-D17 的后续里补。

- [x] **P2-A18 护送目标的世界事件源（ESCORT）**（M；依赖随机流核对、P2-A17、P2-B13；SQ101 用）
  - 待改（ISS-364②，总指挥 2026-12-27）：A18 落地、SQ101 录入后，把 SQ102 的前置从临时的 [mq102] 改成 [sq101]。
  - 依据：`02_requirements/14`§5 护送行（NPC 到达检查点、在护送半径内计贡献时间、卡住自动回最近检查点）；`03_content/08`§2 SQ101；`data/schema/quest/objectives.schema.yaml` 的 ESCORT 分支（`npc_id`、`checkpoint_count`）
  - 测试先行：
    - [x] `scene`：接了护送目标的角色在护送 NPC 旁触发后，NPC 沿配置路线逐点移动，每到一个检查点交出一条 ESCORT 世界事实（根事件为该次护送 ID + 检查点序号），同一检查点重复到达只交一次
    - [x] 护送者离开护送半径超过配置时长，NPC 停下等待；回到半径内继续；离线或离图则护送结束、NPC 回出发点，已到的检查点保留
    - [x] NPC 卡住（配置时长内位移不足）自动回最近已到检查点，不计失败
    - [x] 护送 NPC 不可被玩家攻击、不进仇恨；同一 NPC 同时只为一名角色护送，其他角色看到的是站位原处的 NPC
  - 实现：
    - [x] 护送状态只在地图循环内，路线点取地图标记；数值（半径、等待、卡住判定时长）走配置
    - [x] B 线 `quest.Apply` 已有的根事件去重照用，世界只交事实
  - 完成标准：测试通过；SQ101 第三段在开发机 w01 可从顾长林护送到旧祠外
  - 完成（2026-12-26）：表 `quest/escorts`（`escort_id`、`map_id`、`npc_id`、按顺序的 `checkpoint_marker_ids`（x-map-ref markers/EVENT，最后一个是终点）、`mechanic_event_id`、`move_speed_mm_s`、`escort_radius_m`、`start_radius_m`、`wait_after_ms`、`abandon_after_ms`、`stuck_window_ms`、`stuck_min_move_m`），运行时 `world/escort`（纯状态 `Run`）与 `scene/escort.go`。服务端任务域没有实现 ESCORT 目标类型（`domain/quest` implemented 不含它），照 P2-A19 走 MECHANIC：每到一个检查点交出一条 MECHANIC 事实（ref 为该行 `mechanic_event_id`，根事件 `escort:<角色>:<地图>:<护送>:<检查点序号>`），由 count 等于检查点数的 MECHANIC 目标计数；每次到达把已到的检查点一并重交（同根只计一次，补记失败的那条）。触发：有等待该事件目标的角色在 `start_radius_m` 内打开护送 NPC 的菜单。分身 NPC（kind NPC，不可攻击、不进仇恨）只有护送者看得见（`entity.OnlyFor`，AOI `Only`），站位 NPC 只对护送者隐藏（`HiddenFrom`/`Hide`），其他角色照常看到站位原处的 NPC；同一 NPC、同一角色同时只一场。离半径 `wait_after_ms` 停下、回来继续、`abandon_after_ms` 结束；离图、断线、死亡、目标不再等待该事件都结束（分身消失、已到检查点保留，可重新开始，从出发点走）；卡住回最近已到检查点。data-check `CFG-X-ESCORT`（NPC 站在本图、一名 NPC 一行、机制事件不与别的护送或交互组共用、放弃不早于等待、计数目标 count = 检查点数）。协议（只增，前端需接，字段见 C.md 他方请求）：`ENTITY_FLAG_ESCORT = 4` 标在分身上；`WorldEvent.escort_state_changed = 32`（`EscortStateChanged`：状态 FOLLOWING、WAITING、RECOVERING、ENDED，放弃时刻 `abandon_at_unix_ms`，结束原因 SUCCESS、ABANDONED_TOO_FAR、ESCORTER_DIED、OBJECTIVE_GONE，已到 / 总检查点数），只发给护送者、只在变化时发。正式 SQ101 数据（顾长林、旧祠外检查点 EVENT 标记、MECHANIC 目标）由 D 线录，口径见 ISS-343

- [x] **P2-A19 按顺序交互组与错序重置**（S；依赖随机流核对、P2-A18；SQ102 点灯、SQ107 转镜用）
  - 依据：`03_content/08`§2 SQ102（按月牙由缺至圆点亮 4 盏灯）、SQ107（旋转 3 面铜镜，错序只重置镜面不刷怪）；`02_requirements/14`§5 交互行、机制行（必须记录机制事件 ID）
  - 测试先行：
    - [x] `scene`：交互组按配置顺序全部完成时交出一条 MECHANIC 事实（机制事件 ID 取配置），中途的单步不交任务事实
    - [x] 错序交互：本组已完成的步骤全部重置并通知客户端（交互物外观回初始），不刷怪、不扣任何东西；重试按正确顺序仍可完成
    - [x] 组状态只属于该角色，两名角色同时做互不干扰；离图、断线后组状态清空
  - 实现：
    - [x] 交互组配置（组 ID、有序交互标记列表、完成时的机制事件 ID）由 D 线录入，Schema 与跨表校验（标记存在、属于同一张图）本任务加
  - 完成标准：测试通过；`make data-check` 对缺标记、跨图的组报错
  - 完成（2026-12-26）：表 `quest/interact_groups`（`group_id`、`map_id`、有序 `marker_ids`、`mechanic_event_id`、`wrong_order` RESET/REFUSE；`marker_ids` 走 x-map-ref 由 CFG-X-MAP-REFS 校验，CFG-X-INTERACT-GROUP 查一个交互点只属一组、两组不共用机制事件），运行时 `world/igroup`。组内步骤只在地图循环（`entity.Ordered`），只有角色有等待该组机制事件的目标时按组处理；最后一步提交 MECHANIC 事实（根事件 `igroup:<角色>:<地图>:<组>`，重放与失败重试只计一次）后才回执。协议：`InteractReceipt.group`（`InteractGroupProgress`：已完成交互点、`order_reset`、`completed`），前端据此显示交互物外观。正式组数据（SQ102、SQ107）由 D 线录

- [x] **P2-A20 个人任务单位**（M；依赖随机流核对、P2-A12b；SQ105 狐灵异种残像、SQ106 弱化妖卫用）
  - 依据：`03_content/08`§2 SQ105（任务生成的个人任务单位，无掉落，不占 M106 刷新）、SQ106（弱化妖卫战）；`02_requirements/14`§5 击败行（无奖励怪不计击败，但个人任务单位按任务目标计）；`02_requirements/10`§7（野外刷新池与预算）
  - 测试先行：
    - [x] `scene`：任务目标进行中、角色进入配置的触发圈时为该角色生成个人单位，只有该角色可见、可选中、可攻击；其他角色看不到也打不到
    - [x] 个人单位不进刷新池与刷新预算，不掉落、不给修为与灵石、不产生击杀结算；按配置交出 KILL 或交互事实给任务
    - [x] 角色离开触发圈超过配置距离、离图或任务完成时单位消失；同一角色同时最多一个
    - [x] 弱化变体的属性按怪物模板与层级公式整体重算（不在代码里打折扣）
  - 实现：
    - [x] 个人单位用独立的模板行（D 线录，标 `quest_personal`），不复用野外模板 ID
  - 完成标准：测试通过；开发机 w01 断尾石旁接 SQ105 后只本人看到残像
  - 完成（2026-12-27，机制）：表 `quest/personal_units`（`unit_id`、`map_id`、`monster_id`（模板须带 `quest_personal`）、`trigger_marker_id`（x-map-ref markers/EVENT，圆心即出生点）、`trigger_radius_m`、`leave_radius_m`（不小于触发半径）、`objective_event_type` KILL/MECHANIC、`objective_ref`（KILL 须等于 `monster_id`）），配置解析 `world/personal`，运行时 `scene/personal.go`。角色有等待（类型, ref）的未完成目标、活着且站在触发圈内时，在圆心按模板生成怪物（`spawn.Factory` 按层级与节点整体生成，弱化变体是自己的模板行），`entity.OnlyFor` = 该角色：视野只给本人（AOI `Only`），`entity.Apart` 进 `hit.Enemies`/`FriendlyBy` 与怪物 AI 索敌、受击仇恨，其他角色打不到、选不中（施放校验、范围、冲锋、区域、内容模块都走它），它也不打、不拉别人，不与野怪互为友方。不属于任何刷新池（`Home.Pool` 为空，回位圈取 `leave_radius_m`），死亡不进击杀结算（没有掉落、修为、灵石、归属），给主人交一条 KILL 事实（ref 为模板，根为致死结算根事件，只有等待它的目标计数）。主人离圆心超过 `leave_radius_m`、离图（含断线、换图）或不再有等待该事件的目标时单位消失（DESPAWNED，施放中止、自动攻击停止）；同一角色同时最多一只；被击败后主人离开触发圈或任务记录版本变化（计数提交）之前不再生成；主人死亡不移除（怪按 AI 脱战回位，主人复活点在离开半径外即消失）。状态只在地图循环。装配时模板须为 active 的 `quest_personal` 模板、触发点须是本图 EVENT 标记、刷新池不得抽 `quest_personal` 模板。data-check 新增 `CFG-X-PERSONAL-UNIT`；CFG-CHK-005 的 40 种区域怪不计 `quest_personal` 模板。协议（只增）：`ENTITY_FLAG_PERSONAL = 5`。正式 SQ105、SQ106 的模板行与单位行由 D 线录；SQ105 的持续观察由 P2-A21 接在 MECHANIC 单位上

- [x] **P2-A21 持续观察交互（坚持 N 秒）**（S；依赖 P2-A20；SQ105 用）
  - 依据：`03_content/08`§2 SQ105（对残像或野外 M106 使用观察交互并坚持 15 秒）；`03_content/11`§2 SQ105 M01（坚持观察，别攻击）；`02_requirements/14`§5 交互行（中断后保留已提交步骤）
  - 测试先行：
    - [x] `scene`：对配置的目标（个人单位或指定模板的野外怪）发起观察，持续时长取配置，期间移动出距离、施放技能或攻击、受控、死亡都中断，中断不计进度；坚持满时交出一条 MECHANIC 事实
    - [x] 野外 M106 也能作为观察目标：不影响它的归属、刷新与掉落
  - 完成标准：测试通过；观察时长、距离走配置，代码不写数值
  - 完成（2026-12-28，机制）：新表 `quest/observations`（`observation_id`、`mechanic_event_id`、`monster_ids`（个人单位模板或野外怪模板）、`duration_ms`、`range_m`），配置解析 `world/observe`，装配 `world/observebind.go`（怪物须是 active 模板），运行时 `scene/observe.go` 复用读条组件（`ChannelKind` OBSERVE）。`InteractRequest.target_entity_id` 非 0 即对实体发起观察：目标须是活着、对本人可见（别人的个人单位不算）的怪物，模板在某行 `monster_ids` 里且本人有等待该行机制事件的目标，距离不超过 `range_m`，本人活着、没有读条、不在交接；受理立即回 `InteractReceipt`（accepted、`channel_id`）并发 `ChannelStarted`（绝对开始与结束时刻，本人那份带 `target_entity_id`）。中断：每 tick 读条阶段判目标死亡或消失（TARGET_LOST）、距离超出（OUT_OF_RANGE，本人或目标走开；距离内走动不断）；施放技能或普攻（CAST）、硬控（CONTROL，同 ISS-274④）、死亡（DEATH）；受伤不断；中断不计进度、无冷却；离图静默清除。坚持满发 `ChannelCompleted` 并经任务端口交一条 MECHANIC 事实（ref 为 `mechanic_event_id`，根含读条 ID 与完成时刻）。观察只读目标，不动仇恨、首击、归属、刷新与掉落。data-check 新增 `CFG-X-OBSERVATION`（机制事件不重复、怪物是模板、MECHANIC 个人单位须有列出其模板的同事件观察）。协议（只增）：`InteractRequest.target_entity_id = 2`、`InteractReceipt.target_entity_id = 5`/`channel_id = 6`、`ChannelKind.OBSERVE = 4`、`ChannelInterruptReason.OUT_OF_RANGE = 8`/`TARGET_LOST = 9`、`ChannelStarted.target_entity_id = 8`。正式 SQ105 的观察行由 D 线录

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-02 | B 线（P2-B17） | 请在 `world/port.Profile` 加 `IsTest bool`（账号级测试标记，DEC-2026-151①），实体据此给世界埋点置测试来源（`telemetry.Event.TestMarked`）。B 线在网关进入世界时经 `IsTestAccount` 填入（字段落地后由 B 线接线并补“登录与进入世界带 is_test”一项测试） | 已完成（2026-12-10，91115896，B 线代做 A 线部分：`port.Profile.IsTest`、`entity.Profile.TestAccount`，世界埋点与补偿传送 `transport.trip.completed` 置测试标记）。原批注：总指挥 2026-12-10：排在 P2-A12a 之前，掉落与拾取上线前测试标记要贯通；`transport.trip.completed` 顺带补测试标记 |
| 2026-12-02 | 合同任务（技能详情显示数据，试玩反馈） | **按当前属性算预计伤害范围并下发**：`SkillDisplay` 新增 15–20（`description_key`、`damage_type`、`windup_ms`、`effect_summary_key`、`damage_min`、`damage_max`）。请 A 线：①`rules` 里提供“按当前属性与技能配置算单次命中预计伤害范围（最小、最大，整数，未计目标防御）”的纯函数，走唯一伤害管线的同一口径，不另写公式；不造成直接伤害的技能给 0、0；②下发 `SelfState.skills` 与 `SelfSkillsChanged` 时带 `damage_min/max` 当前值，属性整体重算（同一 tick 的 `AttributesSync`）、技能装配或升级后，用新事件 `WorldEvent.skill_damage_sync = 28`（`SkillDamageSync{ranges, panel_version}`，只列范围变化的技能，`panel_version` 同 `AttributesSync`）更新；③`description_key`、`effect_summary_key` 取技能配置，配置里目前没有这两列（`data/schema/skill/skills.schema.yaml` 只有 `name_key`），需 D 线或 F 线补 Schema 与录入，缺省为空串；`windup_ms`、`damage_type` 取现有配置列；④基准与热路径：重算只在属性变化时做，不在每 tick 做 | 已完成（2026-12-02）：`rules/combat.SkillDamageRange` 直接跑 `ResolveHit`（口径与临时处理见 ISS-248）；`cast.Machine.Displays` 按本人面板填 15–20，`DamageSync` 只列变化的技能；属性重算的 tick 在 `AttributesSync` 之后发 `skill_damage_sync`（只发本人），同时更新技能视图；`description_key` 取配置 `desc_key`，`effect_summary_key` 取新列（剑修 8 个已录） |
| 2026-12-08 | F 线（ISS-263④ 回灵散） | **战斗上下文补“按最大值比例的持续恢复”能力**，供 `content/` 写回灵散处理器（现在写不了）：①`api.Context` 没有读写灵力的方法（无最大 MP、当前 MP、加 MP），`Heal` 在内核里仍返回 `ErrUnsupported`，HEAL 类效果无处理器时 `scene.applyEffect` 也直接报不支持，所以归血散（`potion_hp_regen`）同样还不能真的回血；②`api.EffectDef` 没有 `max_hp_ratio_bps`、`max_mp_ratio_bps`，`cast.EffectDef` 有前者、没有后者。总指挥 2026-12-08 定做法：**内核按效果配置通用处理比例定时 HEAL**（带 `max_hp_ratio_bps` 或 `max_mp_ratio_bps` 的定时 HEAL 行），每跳调 `rules/combat` 的药品公式（`PotionTotal` 算整瓶、`PotionTickAt` 取第 k 跳、`PotionGrant` 截缺额，取整口径见 ISS-266），HP 再过 `SpendRecovery` 五秒预算，MP 不过；打断或死亡后剩余跳作废。并进 P2-A16，排在 P2-A17 之后。配置与校验已就位（`skill/effects.potion_mp_regen.max_mp_ratio_bps`、`CFG-X-POTION-EFFECT`） | 待处理（并入 P2-A16） |
| 2026-12-09 | B 线（P2-B12） | **传送扣费已接通，世界侧请接两处**：①TELEPORT 资产命令已注册（`domain/transport`，装配在 `cmd/shj-gameserver`）：一个资产事务里判界碑（未激活回 `TELEPORT_NOT_DISCOVERED`）、算费（`econ.TeleportFee`）、比对 `expected_price` 与 `currency_id`（不同回 `TELEPORT_PRICE_CHANGED`）、扣费（余额减去 `AssetRequest.Reserved` 不足回 `WALLET_INSUFFICIENT`）并写角色地图与落点（`relocdb.RelocateIn`，原因 TELEPORT，请求号即资产命令 `request_id`，源图取路线 `origin`）；成功结果带钱包视图。世界现有的提交后移动与 `:rollback` 补偿不用改。②目的地列表（`TeleportDestinationsRequest`，1005 → 1105）：请在世界侧处理请求（NPC 实体与距离校验在世界），按该 NPC 的 TRANSPORT 服务调 `transport.NewLister(routes, pool).Destinations(ctx, character, serviceID)`（ISS-280⑤：列表只列 `npc/shops` 该服务行 `route_ids` 里的路线、按其顺序，不按地图列全部；服务 ID 不是 TRANSPORT 服务时返回 `transport.ErrUnknownService`；`routes` 为 `bind.BindTransport(snap)`，cmd 已有 `prepared.transport`），得到每条的 destination_id、name_key、region_id、discovered、cost、currency_id、risk_id、block_reason（只给 NOT_DISCOVERED 或 NONE）；已发现的条目请由世界按 proto 顺序叠加 24§6.2 的世界状态原因（现在能判的只有 IN_COMBAT），未发现的保持 NOT_DISCOVERED。ISS-281（总指挥 2026-12-09）：传送只能从营地和驿站发起，没有世界地图远程入口，`npc_entity_id = 0` 一律拒绝、回 1060（世界侧判）；营地的传送入口可以是驿站 NPC 也可以是界碑实体，都按 NPC 服务建模、配 `route_ids`，世界按该实体的服务 ID 调列表；未激活的路线服务端照列（`discovered = false`、NOT_DISCOVERED），显示与否由前端定。接口请在使用方（世界）定义，装配在 `cmd/shj-gameserver`。③埋点 `transport.trip.completed`（ISS-280④，DOMAIN，已登记 `telemetry/events.yaml`）：正向传送由资产命令提交后发；**世界回滚已提交的传送（`:rollback` 补偿位置事务提交成功）后请由世界发一条**：`route_id` 为原路线、`from_map`/`to_map` 为补偿的源图与目的图、`fee = 0`、`risk_id` 取原路线、`request_id` 为补偿请求号、`compensated = true`；relocdb 不知道路线，B 侧发不了 | 已完成（2026-12-10，b6caee36）：②世界判 NPC 与 TRANSPORT 服务距离（`npc_entity_id = 0`、非本图 NPC、无 TRANSPORT 服务、距离外都回 1060），循环外经 `port.TeleportLister`（cmd 适配 `transport.NewLister(prepared.transport, pool)`；`ErrUnknownService` 映射 `INTERNAL`，其他错误回 `UNAVAILABLE`）取列表，回循环在已发现且为 NONE 的条目上叠加 `IN_COMBAT`，以 1105 下发（带回 request_id、`npc_entity_id`、`config_hash`）；服务的 state_requirements 不拒列表。传送命令 `npc_entity_id = 0` 原已回 1060，补了测试。③`:rollback` 补偿提交成功且原因为 TELEPORT 时世界发该事件（字段如上；`risk_id` 由世界读 `npc/transport.risk_id`），正向与区域出口回滚不发 |
| 2026-12-14 | B 线（P2-B10） | **NPC 商店已接通，世界侧请接两处**：①SHOP_BUY、SHOP_BUY_UNDO 资产命令已注册（`domain/shop`，装配在 `cmd/shj-gameserver`），一个事务里判商品与阶、版本（`SHOP_OFFER_CHANGED`）、总价与币种（`SHOP_PRICE_CHANGED`）、限购与库存（`SHOP_LIMIT_REACHED`）、余额（减 `Reserved`，`WALLET_INSUFFICIENT`）、背包（`BAG_FULL`）。内核不读世界内存，**无法判断 `ShopBuy.shop_id` 是不是 `npc_entity_id` 那名 NPC 的商店**；现在 `npcPrecheck` 只查“附近有某个 SHOP 服务”，玩家站在青丘商人旁就能提交别家商店（如昆仑）的 `shop_id` 远程购买。请在前置检查里要求 `shop_id` 等于该 NPC 在距离内的某个 SHOP 服务 ID，否则 `WORLD_NPC_OUT_OF_RANGE`（`ShopBuyUndo` 不带 shop_id，不需要）。②`ShopViewRequest`（1003）→ `ShopView`（1103）现在没有处理：B 线已提供 `shop.Viewer.View(ctx, character, account int64, shopID string) (*pb.ShopView, error)`（`shop.NewViewer(deps, pool, clock, configHash)`，读库，须在循环外调用；未知商店回 `shop.ErrUnknownShop`）。请仿照传送列表：循环内查 NPC 与距离、确认 `shop_id` 是该 NPC 的 SHOP 服务，交给循环外调用，回复带原 request_id；`access` 现在恒为 OK、`sin_value` 0，红名灰名与 NPC 状态由世界覆盖。需要 port 接口时在 `world/port` 声明，B 线照传送列表的做法在 `cmd/shj-gameserver` 装配适配器 | 已完成（2026-12-14）：①3ca41c0f：`ShopBuy.shop_id` 必须是 `npc_entity_id` 那名 NPC 在距离内的 SHOP 服务 ID（空 shop_id 同样拒绝），否则 1060、不打待处理标记；撤销不变。②dd5aa41f：世界判 NPC、距离与 shop_id 归属（`npc_entity_id = 0`、非本图 NPC、别家商店、空 shop_id、距离外都回 1060；服务的 state_requirements 不拒视图，购买照常按它判），循环外经 `port.ShopViewer`（cmd 适配 `shop.Viewer`，按角色查账号；`ErrUnknownShop` 映射 `INTERNAL`，其他错误或空视图回 `UNAVAILABLE`；没接时 `port.UnavailableShops` 回 `UNAVAILABLE`）取视图，回循环复制后填 `npc_entity_id`，以 1103 带原 request_id 下发。`access`、`sin_value` 暂照 B 线原值：红名灰名待 PK 罪恶值系统、NPC 自身状态待可停业的 NPC，世界现在判不了 |
| 2026-12-14 | B 线（P2-B11） | **NPC 出售与回购已接通，世界侧请接出售预览**：SHOP_SELL、SHOP_BUYBACK 资产命令已注册（`domain/shop`，装配在 `cmd/shj-gameserver`），现有“出售、回购归 BUYBACK 服务 NPC”的前置检查照用，世界不需要改命令路径。`ShopSellPreviewRequest`（1004）→ `ShopSellPreview`（1104）现在没有处理：B 线已提供 `shop.Viewer.SellPreview(ctx, character, account int64, items []*pb.ItemAmount) (*pb.ShopSellPreview, error)`（读库，须在循环外调用；未知或不属于本角色的物品回 NOT_BUYABLE 行，不报错）。请仿照 `ShopViewRequest`：循环内查 NPC、距离与 BUYBACK 服务，循环外经 port 取预览，回 1104 带原 request_id。预览的 `evict_count` 是这次出售会挤掉的最旧回购条目数（DEC-2026-155），客户端据此先提示 | 已完成（2026-12-14，43c098fd）：世界判 NPC、距离与 BUYBACK 服务（`npc_entity_id = 0`、非本图 NPC、该 NPC 没有回购服务、距离外都回 1060；服务的 state_requirements 不拒预览，出售照常按它判），循环外经 `port.SellPreviewer`（cmd 适配 `shop.Viewer.SellPreview`，按角色查账号，与商店视图共用同一 Viewer；没接时 `port.UnavailableSellPreviews` 回 `UNAVAILABLE`）取预览；`*port.Error` 回其码，其他错误或空预览回 `UNAVAILABLE`；以 1104 带原 request_id 原样下发（含 `evict_count`）。预览不带 `npc_entity_id` 字段，客户端按自己的 request_id 对应 |
| 2026-12-09 | B 线（ISS-275① 补充） | **归营符退还带原因**：B 线的退还已改签名为 `inventory.Refunder.RefundChannelledUse(ctx, character, account int64, useRequestID string, reason pb.RefundReason) (*pb.AssetCommandResult, error)`。`pb.RefundReason`（`asset_commands.proto`）：`REFUND_REASON_DEATH = 1`（消耗后、位置事务前死亡）、`REFUND_REASON_LEFT_MAP = 2`（离图，含断线；角色不在线照样退进背包）、`REFUND_REASON_CAMP_UNAVAILABLE = 3`（营地落点不可用）、`REFUND_REASON_RELOCATE_FAILED = 4`（位置事务失败）；`UNSPECIFIED` 是请求不合法（返回 `tx.ErrInvalid`，不提交）。原因写进退还的账本行（`item_events.reason`）与背包满时的 `asset.refund.failed`。幂等以派生 request_id 为准：同一次使用换原因重发，返回第一次的结果，账本保留第一次的原因。请 A 线：①`world/port.TalismanRefunder.RefundTalisman` 加 `reason pb.RefundReason` 参数；②`cmd/shj-gameserver/refund.go` 的 `talismanRefunds` 把它透传（B 线为编译暂时固定传 `RELOCATE_FAILED`，保持现行为）；③按 ISS-275① 补充把死亡、离图、营地落点不可用三处也接上退还 | 已完成（2026-12-10，b6caee36）：①②接口加 `reason`，cmd 原样透传，位置事务失败传 `RELOCATE_FAILED`；③循环出口 `scene.Config.RefundTalisman`：消耗提交时已死亡 `DEATH`、已离图或正在跨图交接 `LEFT_MAP`、营地落点不可用 `CAMP_UNAVAILABLE`（不交位置事务）；离图（含断线）时消耗仍在提交：离图前 `Gate.Watch` 登记，答复为 SUCCESS 或 UNKNOWN 时退 `LEFT_MAP`，被拒不退；读条中离图什么都没扣、不退。每次使用至多交出一次 |
| 2026-12-15 | B 线（P2-B13） | **任务目标的世界事件来源**：交互、机制、进入区域三类目标目前没有世界侧事件来源。`world/port.Quests.RecordQuestEvent` 已备好（同一根事件对同一目标只计一次，根事件 ID 用触发它的世界事件或请求 ID）。请 A 线在交互物交互完成、机制达成、进入区域（区域判定）三处调用它；探索（地标发现）与击败已接。 | 待办 |
| 2026-12-15 | B 线（P2-B14，总指挥裁决：排在 P2-B15 之前完成） | **服务端自动交付后推视图**：没有交付 NPC 的任务完成时，B 线的 `reward.Deliverer` 在服务端代发 QUEST_SUBMIT（request_id `quest-submit:<实例>`），奖励进背包、钱包或奖励暂存，但客户端要到下一次读取才看到。请 A 线在这类服务端发起的资产命令提交后，立刻向该角色推送背包、钱包、奖励暂存和任务追踪的视图（与玩家自己发起的命令回执同一套视图），否则主线第一章交付后玩家看不到奖励。 | 已完成（2026-12-26，分支 a/ttk-cult-sq 的 fix(reward) 提交）：`reward.Deliverer.OnCommitted` 交出每次提交成功的自动交付结果，`world.Service.RewardDelivered` 投递到角色所在地图，`scene.RewardDelivered` 推 CultivationChanged、重载背包/钱包/奖励暂存视图、重读任务日志。不发 AssetCommandResult（客户端没有发过这个请求） |
| 2026-12-25 | B 线（P2-B13c） | **任务手动置顶提交后重读任务日志**：新资产命令 `ASSET_OPERATION_QUEST_PIN_SET`（34，载荷 `QuestPinSet`）已注册（`domain/quest`，随 `quest.Register` 装配）。它提交后任务日志版本会上升（置顶行的 version 计入 `Log.Version`），但 `world/scene/quest.go` 的 `questOps` 里没有它，世界不会重读日志，HUD 要等下一次任务事件才更新。请在 `questOps` 加一行 `pb.AssetOperation_ASSET_OPERATION_QUEST_PIN_SET: true`（B 线因 P2-A10 正在改 `world/scene` 未动） | 已办（合入时一并加进 questOps，TestCommittedQuestCommandsReloadTheLog 覆盖） |
| 2026-12-26 | C 线（P2-C12，总指挥 2026-12-26 排队） | **技能指向数据**：①`SkillDisplay.aim_kind` 现在把 ENEMY、ALLY、ALLY_OR_SELF 都归成 TARGET，客户端分不出友方目标技能，做不了“没选中友方时默认对自己”；请下发原始目标规则（target_rule）或“友方、可对自己”标记。②二段释放：哪些技能有第二段、第二段窗口时长与指向方式；窗口随施放结果给绝对到期时刻。③条件技能：所需目标状态 ID 列表（或状态分类），客户端据此在条件不满足时禁用并说明，最终仍由服务端判定（`SKILL_CONDITION_UNMET`）。 | 已完成（2026-12-26，分支 worktree-agent-a3359322fdbcbf1c5，合同任务 P2-C12 服务端数据）：①`SkillDisplay.target_rule`（24，`SkillTargetRule` 与配置一一对应），`aim_kind` 不变；②`SkillDisplay.recast`（25，`SkillRecast`：目前只有 wly_f2，第二段为同一技能，`window_ms` 取 return_point 效果行 duration_ms），窗口事件 `WorldEvent.skill_recast_window`（36）与 `SelfState.recast_windows`（40）已定义、由 P2-F04 产生（冷却在窗口结束时开始，ISS-353）；③`SkillDisplay.conditions`（26，`SkillCondition`：持有者、状态 ID、最少层数、分类，取本人当前功法与境界的门派机制，如 qmj_s2 = 目标 1 层破绽），只用于显示，服务端照判 `SKILL_CONDITION_UNMET`。另：安全区内友方与自身技能只能对安全区内目标施放，否则新错误码 `SKILL_TARGET_NOT_IN_SAFE_ZONE` = 1023（ISS-356）；装备实例视图加 `realm_tier`（32）、`required_realm_node`（33）（ISS-357） |
| 2026-12-26 | C 线（P2-C12，总指挥 2026-12-26 排队） | **持续地面区域状态**（毒雾、生息阵、风缚场、青冥剑阵）：区域实例 ID、来源实体、技能 ID、中心、形状与尺寸、绝对到期时刻、敌我（危险区或友方治疗区）；开始与结束事件，进视野与重连时随快照给出。范围取服务端数值，剑阵改走它（现在按施放事件加客户端配置时长画）。 | 已完成（2026-12-26，同上分支）：`GroundArea`（area_id 与 GroundWarning.warning_id 同一编号空间、来源、技能、效果、形状、生成与到期绝对时刻、种类、相对观察者的敌我、根事件、跳动间隔），`WorldEvent.ground_area_upsert`（34）/`ground_area_removed`（35，EXPIRED、CANCELLED、OUT_OF_RANGE），`WorldSnapshot.ground_areas`（14）；每个引擎区域一条（风缚场两条共用根事件），只发给能看见区域中心（离开半径内）的玩家。来源离开地图或下线时提前结束、死亡不结束，效果行可配 `end_on_caster_leave`/`end_on_caster_death`（ISS-354）。实体敌我 `EntityAppearance.stance`（25）与区域同一规则、按观察者算，关系变化时在 entered 重发外观（ISS-355） |
| 2026-12-27 | B 线（P2-B20） | **进入地标的接取触发需要“每次走进”都报**：任务可配接取触发 `quests.accept_trigger_landmark_id`（SQ107 断尾石）。触发走的仍是现有的 `activate` → `RecordQuestEvent(VISIT_LANDMARK)`，B 侧在 `quest.Book.Record` 里接取（重复走进不重复接取、前置不满足时什么也不存）。但 `world/scene/waystone.go` 同一次在图上对同一地标只发一次 `Discover`（`e.Waystones[id]`），所以“前置未满足时先走过断尾石、同一次在图上完成 MQ103 后再走回去”不会触发（MQ103 的第一个目标正是走到断尾石，这是 SQ107 的常见路径），要换图或重登才触发。请 A 线让玩家每次走进普通地标（或至少有任务以它为接取触发的地标）都调一次 `activate`（地标事务按请求号幂等，重复调用不重复写；也可只对已发现的地标跳过事务、直接报 `RecordQuestEvent`，根事件仍用 `landmark:<角色>:<地标>`）。区域进入（`VISIT_REGION`）的世界来源仍是 P2-B13 那一行的待办，`accept_trigger_region_id` 等它接上才生效 | 已完成（ISS-362，9e97f893、33188f81，总指挥裁定 2026-12-27）：发现仍只第一次请求；此后每次从半径外走进（边沿）且内存任务日志 `QuestLog.Triggers` 列出该地标时，或有未完成的“走到该地标”目标时，才在循环外报 `RecordQuestEvent(VISIT_LANDMARK)`（目标在人已站在圈内时接取或激活，日志到达时直接计数一次）（根事件仍为发现的请求号），否则不做任何事；站着不重复，在里面放弃后需走出再走进 |

- 待接（P2-B04 留，总指挥 2026-12-08：随对应任务做）：①`world/assets.Gate` 的 `Precheck` 接世界状态前置校验表（2026-12-08 P2-A17 接上“距离某类 NPC”一列；战斗、死亡、读条等列对资产命令尚未接，见③）；②有在途资产命令时离图、换图等待（`05_technology/02`§1.1-4），现在离图直接清空待处理标记。P2-A17 留（③–⑤已由总指挥 2026-12-08 裁决，见 A17 进展“裁决与后续”；⑥仍待回城与 P2-A14）：③资产命令的前置检查只做了 NPC 与距离；是否也按该服务的 `state_requirements` 拒绝（如战斗中存取仓库，15§7）没有写明，未做——若照搬，`NO_OPEN_ASSET_TRANSACTION` 会挡住同一 NPC 处连续的第二笔命令；④命令到服务类型的对应是 A 线暂定：出售 `ShopSell` 归 `BUYBACK`（24§4 出售与回购同一 NPC，Schema 没有 SELL 类型），`DialogueChoose`、`QuestAccept` 归 `QUEST`（“仅对话/帮助”的 NPC 没有服务类型可对应）；⑤“本阶段未开放”按服务类型在代码里定（市场、炼器、兽魂维修未开放，同 P2-D06 那一条），`npc_service` 没有开放开关字段，若要配置化需 D 线加列；⑥状态 `NOT_CHANNELING`、`NOT_MAP_TRANSFER` 已按配置读入（2026-12-08 P2-A15 已接上：读条看实体读条，迁移中看交接标记）；地图迁移中的拒绝码暂用 `WORLD_BUSY`。另：`data/config/npc/npcs.yaml` 空表使 CFG-CHK-010 出一条告警（0/35），P2-D06 录入后消失。
