# P2 · F 线：技能与装备内容

本阶段目标：其余三个门派的 24 个技能、剑修筑基节点、状态字典和功法节点。

本线目录：`server/internal/content/**`（技能行为、装备效果、兽魂神通的行为模块）、`data/config/` 下的技能域与装备效果域、`web/src/world/fx/content/**`（技能与效果的专属表现）。

本线可以写代码，但只通过合同里的接口接入（`docs/tasks/P1/README.md` 的 P1-S06）：

- 行为模块实现 `SkillBehavior` 或 `EffectHandler`，只通过战斗上下文操作世界，拿不到世界循环的内部类型。
- 每个行为的测试用 `combattest` 夹具写，不需要数据库和网络，`go test ./internal/content/...` 离线可跑。
- 数值照旧只放配置，行为代码里不写数字。
- 实际释放用 `make range` 在本机试验场里看，或在开发机的“工坊”页里看（P1-D15、P1-D16）。
- 上下文缺能力（新的取目标方式、新的结算时机等）时，在 A 线文件的“他方请求”里登记，不改 `server/internal/world/**`。

部分任务是从 A、D 线移来的，编号已改；正文里若还写着 `world/combat` 下的实现位置，行为代码一律放 `content/`。

## 任务

- [x] **P2-F01 技能与状态配置：32 个技能、状态字典、功法节点**（M；依赖 P2-S02）
  - 依据：`02_requirements/04`§2.2、§5–§8、§9.2、§11；`02_requirements/05`§7.0、§7.0.1、§8.1；`06_data/04`§5.3；FR-CLASS-001、FR-ART-001、FR-CBT-004、NFR-MAINT-001
  - 测试先行：
    - [x] 四门派各 8 个主动技能、各 2 条功法都存在；每个技能的解锁节点与门派专项§2.2 的表一致（CFG-CHK-002 的技能与功法部分）（P2-F01a：`TestP2F01aSkillsAndUnlockNodes`，四门派逐技能逐字段对设计表）
    - [x] 32 个技能的运行时字段齐全：命中几何、时间轴、指向方式、可打断标记、预警资源引用、挂的状态、位移规则；数值字段与 P0 已录的一致（逐字段比对）（P2-F01a：`TestP2F01aRuntimeFields`；qmj_s1 施放距离与 P0 夹具 skills.json 不一致，该格 ISS-pending 跳过）
    - [x] 灵力消耗等于按门派专项§9.2 公式算出的值（调 P0 的公式函数）（P2-F01a：`TestP2F01aManaCostAllClasses`）
    - [x] 状态字典每一类都有条目，分类、叠加、净化级别、递减组、到期与死亡处理齐全；技能引用的状态都已登记（对账 2026-12-29：P2-A01 / `world/combat/status` `TestDictionaryOnePerCategory`（正式配置）、`world/combat/cast` `TestBookRefusesUnregisteredStatus`；字段必填由 P2-S02 的 Schema 管）
    - [x] 八条功法的炼气、筑基节点被动各一条；触发类被动声明了触发间隔且不低于默认下限（P2-F01a：`TestP2F01aManualPassives`；设计只给了两条的间隔，其余未声明的取默认 500 毫秒）
    - [x] 任何触发链能回到自身的配置被校验器拒绝（`02_requirements/05`§8.1 末句）（对账 2026-12-29：`gamedata/check/rules.go` 调 `combat.ValidateTriggerGraph` / `TestTriggerCycle`）
    - [x] 预算例外：偏离门派专项§4.1 建议区间的技能都在例外登记表里，未登记的偏离校验失败（P2-F01a：`TestP2F01aBudgetExceptions`；登记表即参数集 SKILL-SKILLS-V1 的 `budget.exceptions`，理由存 P0 catalog.json）
  - 实现：
    - [x] 技能与状态域：`skills` 补运行时字段、`effects`、`status`、`manuals`（对账 2026-12-30：P2-F01a 8a6369bc、0bfe43cf 的逐字段测试全过，配置已在 main；F02、F03 在此配置上实现）
    - [x] CBT-B05 判定口径改连续指标（ISS-182，DEC-2026-154②；总指挥 2026-12-29 裁定补入本任务，因本任务完成标准要求仿真内核读这份配置跑八条功法）：胜方剩余生命比例、双向击杀用时比的定义与目标区间由设计给出；策略接口补“扣住技能、读冷却”并导出施放距离与瞄准区域；用连续指标重跑 CBT-B05，并一并复核 ISS-383 的只记录项
      - 2026-12-30（f/P2-F01-cbtb05）：按 ISS-182 总指挥暂定口径实现，设计给定后只换配置。门槛 `COMBAT-MATRIX-V1` `b05.continuous.*`（胜方剩余生命 1000–6000 bps、击杀用时比 8500–11500 bps，两端含；`bind.B05Continuous`，绑定时校验顺序与范围，`TestB05ContinuousLines*`）。指标在 `server/internal/sim/b05_continuous*.go`（评估工具，不进 `rules`），命令 `shj-sim b05-continuous`，`make sim-combat` 最后一步；越界只报告、退出码 0。策略接口：`timeline.MoveIntent.HoldSkills`、`View.Ready`/`CooldownLeft`（只给自己的冷却）、导出 `timeline.CastRange`/`Geometric`/`AimArea`（`TestPolicyHoldsOneSkill`、`TestViewShowsOwnCooldowns`、`TestExported*`），`Breakdown.FinalHP/HPMax`；高水平策略改为扣住打断技能、冷却好才走进打断距离（`TestHighPolicySavesInterrupt`），并删去 sim 里重复的施放距离与瞄准区域。同种子同结果：`TestB05ContinuousDeterministic`。
      - 重跑（配置哈希 `4ed566caf904…`，种子 1，每有序对局 1000 场、每门派 1000 次）：①252 组（9 档端 × 28 对）区间内 211、低于 10% 30、高于 60% 11；低于下限集中在 青元/杀伐–金刚/血煞、金刚–血煞、杀伐–青元攻端，高于上限是 回春–杀伐、御风–杀伐。②m104（节点 2）对 G1 标尺站桩：bcd_du 1.0065、qmj_sha 0.7324（低于 0.85）、wly_qi 1.0964、zyw_jin 0.9934（四门派中位数的中位数 22.8 秒；已开放门派＝有新手套装与功法的 4 门派，各取第一功法）。
      - ISS-393① 改按功法（f/P2-F01-killratio-manual，总指挥裁定 2026-12-30）：8 条功法各算，分母为各功法中位数的中位数，种子按功法分流。重跑（配置哈希 `91ea6d612e45…`，每功法 1000 次，分母 23.4 秒）：bcd_du 0.9818、bcd_hui 1.3775（高于 1.15）、qmj_sha 0.7144、qmj_qing 0.7294（都低于 0.85）、wly_qi 1.0181、wly_feng 1.1572（高于 1.15）、zyw_jin 0.9689、zyw_xue 1.0780；①不变（252 组：211/30/11）。只报告。
      - ISS-383 复核（`duel -b05 -seeds 50`，同 P1 口径）：软克制两条候选（青元→金刚 G1 中 71%/45%、金刚→血煞 G2 防 67%/47%）与 P1 相同，连续指标胜方剩余生命 2.49%、2.03%，都低于 10%（近似掷硬币）；跨档高档方平均胜率 G2>G1 近固定 91.8%/近高 88.9%/远固定 92.2%/远高 82.2%，G3>G1 100%/96.9%/100%/88.6%，仍普遍高于 23§9.2 参考线；御风→杀伐远距离单向 P90 47.4/48.5（G1）、47.4/48.6（G2）、49.5/50.6（G3）秒，仍超 45 秒；开局距离 6/10/14 米越出 35%–65% 的对数 27–28/28，仍无影响。都只记录，交 P2 门禁与 P3 数值复核。
    - [x] 技能、状态、功法节点的名称与描述文案键（对账 2026-12-30：c08f4938 desc_key 与 Schema、`TestP2F01LocKeys`；客户端文案 17794a31 与 skill-desc.test，怪物与神通说明 450b60c7）
  - 完成标准：`make data-check` 通过；P0 仿真内核能读这份配置跑八条功法的 60 秒木桩
  - 完成 2026-12-30：CBT-B05 连续指标 3064be24（完整 make check 通过，ISS-182 暂定口径、ISS-393），整条勾上。
  - 对账 2026-12-30：测试先行七项与两项实现已完成（总指挥验收 F01a 与文案）；整条仍不勾，只差 CBT-B05 连续指标（ISS-182，等设计给定义与目标区间）。
  - 对账 2026-12-29：没有按本任务交付的提交。剩余：32 个技能与 8 条功法逐个对照门派专项§2.2 的测试（现有逐字段测试只有剑修，`TestP1F01SwordSkillsMatchDesign`；CFG-CHK-002 只报“范围内通过”）、运行时字段齐全、灵力消耗按§9.2 公式（只有剑修 `TestP1F01SwordManaCost`）、八条功法节点被动与触发间隔、预算例外登记表、两项实现。`make data-check` 本次通过，CFG-X-SKILL-BUDGET 仍有 6 条“字段在效果里”的告警（ISS-105）

- [ ] **P2-F02 剑修筑基节点与体修技能**（M；依赖 P2-A02、P2-A03、P2-A05、P2-A06、P2-F01）
  - 依据：`02_requirements/04`§5.3 筑基一行、§6.1–§6.3 炼气与筑基两行、§9.2；FR-CLASS-001、FR-ART-001
  - 测试先行（全部用 `combattest` 夹具）：
    - [ ] 剑修筑基节点：破军斩命中破绽目标时消耗破绽并增伤；万剑横扫消耗全部剑气并按层增伤
    - [ ] 体修 8 个技能逐个：数值字段等于配置；镇岳击的震慑进入硬控递减；金身诀期间受击不打断；破阵冲不穿墙，终点获得霸体
    - [ ] 不动壁：自身护盾与格挡率、范围内队友护盾；队友护盾不叠加；格挡只对可格挡的直接命中判定
    - [ ] 承山护：分担规定比例的最终伤害，超距中断，转移来的伤害不再转移
    - [ ] 血战印与震脉反击：规定时间内首次承受有效伤害形成反击状态；没有反击状态时震脉反击按低系数；反击状态不叠层
    - [ ] 金刚诀、血煞诀的炼气与筑基节点被动各一条测试
  - 实现：
    - [ ] 行为模块放 `server/internal/content/skill/zhenyue/` 与 `qingming/`；减伤、格挡、伤害分担、受击触发、击退用 P2-A06 提供的上下文能力
  - 完成标准：测试通过；60 秒木桩上金刚、血煞两套循环的系数每秒与 P0 仿真内核在同一配置下的结果偏差不超过 3%

- [x] **P2-F03 丹修技能**（M；依赖 P2-A04、P2-A05、P2-F01）
  - 依据：`02_requirements/04`§7.1–§7.3 炼气与筑基两行、§9.2；`02_requirements/05`§6、§7.0.1；FR-CLASS-001、FR-ART-001、FR-CBT-004
  - 测试先行：
    - [x] 8 个技能逐个：数值字段等于配置（`server/internal/content/skill/baicao/contract_test.go` `TestSkillContracts`：提交点、耗蓝、冷却、结算系数或区域首跳、施放距离外 0.1 米被拒；`TestCombinedRows` 守住合成行与配置一致）
    - [x] 腐灵毒雾：区域持续伤害；丹火命中毒雾内目标叠毒蚀，层数有上限，叠层刷新持续时间（`TestFogPoisonStacksWithBasicAttacks`、`TestPoisonTicksPerLayer`、`TestDuLianqiOnlyBasicInFog`）
    - [x] 回春术：对友方或自身治疗并净化 1 个普通减益；受禁疗与恢复预算约束（`TestRejuvenationHealsWithinAntiHealAndBudget`、`TestRejuvenationCleansesOneDebuff`；先治疗后净化）
    - [x] 封脉术：禁疗状态同组取最高，可被普通净化；毒经筑基节点对有毒蚀目标提高禁疗（`TestSealAntiHeal`、`TestSealDuZhuji`、`TestSealBelowZhujiPlain`；提高后的禁疗是合计行 `bcd_du_zhuji_anti_heal`，持续时间不延长）
    - [x] 蚀骨引：没有毒蚀时不能使用；按层数结算后清空（`TestDetonateByLayers`；按层数修正与只清自己的层见 `combattest` `TestF03ModStacksScalesByLayers`、`TestF03RemoveOwnStatus`。总指挥 2026-12-30：有 1 层自己的毒蚀即可用，内核施放校验与时间轴同为最少 1 层；只计、只清施放者自己的层）
    - [x] 百毒归炉：范围内目标的毒蚀剩余伤害按比例立即结算并移除对应层（`TestFurnaceSettlesRemainingPoison`；提前结算见 `combattest` `TestF03SettleDotEarly`；只结算施放者自己的毒蚀，别人的不动）
    - [x] 生息阵：区域治疗，目标上限生效；还阳印：护盾与受疗提升（`TestLifeArrayTargetCap`、`TestRevivalSealShieldAndHealBoost`）
    - [x] 回春经筑基节点：治疗低血目标时额外护盾，规定时间内只触发一次（P2-F03b，按总指挥 2026-12-30 裁定加“治疗结算后的回调”，见 `docs/architecture/combat-and-items.md` 规则 D6 后的第二段合同变更：`content/skill/baicao` `TestHuiZhujiShieldOnLowTarget`，治疗前生命低于 `bcd_hui_zhuji` 条件 `TARGET_HP_BELOW_30` 时给目标 4% 最大生命的盾，恰在 30% 不给、不占冷却，`icd_ms` 10 秒内只一次；回春经炼气 `TestHuiLianqiVitalityAfterEffectiveHeal`：回春术有效治疗后自己得 1 层生息 8 秒，治满血目标或回春术以外的治疗不给；回调本身见 `combattest` `TestF03bPostHealEvent`、`TestF03bPostHealReadOnlyFollowUp`、`TestF03bPostHealConditionAndInterval`、`TestF03bHealAreaTicksCallNothing`；两节点已从“挂上即报错”名单移出，`TestUnopenedNodesFail` 改为只守金丹及以上）
    - [x] 用正式配置真实施放腐灵毒雾（bcd_a1）和生息阵（bcd_h1）：分别下发 GroundArea（DAMAGE 和 HEAL），形状、持续时间、跳动间隔取自配置，敌我按施放者判定（总指挥 2026-12-29：现在只有风缚场有这种测试 `TestGroundAreaWindFieldTwoAreasOneRoot`，bcd_h1 的现有测试用的是测试夹具的效果行）（`server/internal/world/scene/f03_ground_area_test.go` `TestGroundAreaPoisonFog`、`TestGroundAreaLifeArray`）
  - 实现：
    - [x] 行为模块里实现（`server/internal/content/skill/baicao/`；按状态层数结算、提前结算剩余持续伤害两项按合同变更加进战斗上下文，见 `docs/architecture/combat-and-items.md` 规则 D6 后的合同变更）（放 `server/internal/content/skill/`，测试用 `combattest` 夹具；需要新的上下文能力时向 A 线提他方请求）：友方目标选择、条件施放（要求目标带某状态）、按状态层数结算、提前结算剩余持续伤害
  - 完成标准：测试通过；毒经、回春两套循环的系数每秒与 P0 仿真内核结果偏差不超过 3%
  - 对账 2026-12-30（P2-F03b 后）：测试先行与实现全部完成；整条待依赖 P2-F01 完成（只差 CBT-B05，ISS-182）后勾（总指挥 2026-12-30）。`content/skill/baicao` `TestRotationMatchesTimeline` 毒经 1.6183 对仿真 1.6023（+1.00%）、回春 0.9500 对 0.9500（+0.00%），回春经两节点不改输出伤害，仿真不受影响
  - 完成 2026-12-30：依赖 P2-F01 已勾（CBT-B05 3064be24），整条勾上。

- [ ] **P2-F04 御兽技能**（M；依赖 P2-A04、P2-A05、P2-F01）
  - 依据：`02_requirements/04`§8.1–§8.3 炼气与筑基两行、§9.2；`02_requirements/05`§7.0.1、§10.3“单次位移”一行；FR-CLASS-001、FR-ART-001
  - 测试先行：
    - [x] 8 个技能逐个：数值字段等于配置
    - [x] 灵兽扑袭：兽灵是技能表现，不生成可被攻击的实体；要求目标在 4 米内
    - [x] 缚灵术：落点范围定身，进入定身递减组，不打断目标施法
    - [x] 御风步：指定方向位移，不穿墙，被定身时不可用
    - [x] 兽印追猎：附标记，可被普通净化，目标死亡不转移
    - [x] 万灵同契：对带兽印目标连续三击，目标死亡或失去目标即停止；每一击不作为根事件
    - [x] 风缚场：区域减速与持续伤害；减速取最高不叠加
    - [x] 乘风返影：记录位置，规定时间内再次释放返回；被硬控、超距、返回点不可达时返回失败，冷却照常
    - [x] 契兽诀、御风诀的炼气与筑基节点被动各一条测试
  - 实现：
    - [x] 行为模块里实现（放 `server/internal/content/skill/`，测试用 `combattest` 夹具；需要新的上下文能力时向 A 线提他方请求）：标记、多段连击、二段释放、落点范围控制
  - 完成标准：测试通过；契兽、御风两套循环的系数每秒与 P0 仿真内核结果偏差不超过 3%；SEC-003 对御风步、破阵冲、乘风返影都通过
  - 对账 2026-12-29：代码与测试已完成（子项全勾；bd9d86b7、9de62b07 已合入 main；`content/skill/wanling` 本次离线复跑通过；3% 对照与 SEC-003 有测试），只差开发机实机验收（等 GM 钥匙授权；本机试验场复核已做，见下）。另：本任务依赖的 P2-A05、P2-F01 仍未勾
  - 进展（2026-12-29，分支 f/P2-F04-yushou）：`content/skill/wanling` 完成，测试全绿；筑基顶节点 8 上契兽 1.3935 对仿真 1.3965（−0.21%）、御风 1.0967 对 1.0965（+0.02%）；SEC-003 三个技能通过（`sec003_test.go`）。万灵同契按总指挥裁定 ISS-374：无兽印起手拒绝（新错误码 `ERROR_CODE_SKILL_TARGET_NOT_MARKED` = 1024，文案待前端），三击间隔 300 毫秒暂定。新增上下文能力 `HasEffect`、`RefreshStatus`、`ReduceCooldown`、`FollowUp` 与 `api.ErrNotFired`。实机验收等 GM 钥匙授权。
  - 本机试验场复核（2026-12-29，分支 `a/range-recheck`，总指挥裁定本机试验场替开发机试验场做这几项；开发机试验场复核仍等 GM 钥匙授权）：
    - 复现：`cd server && SHJ_RANGE_RECHECK=1 go test -tags shjrange ./cmd/shj-gameserver -run 'TestRangeRecheckF04' -v -count=1`（`range_recheck_f04_test.go`，默认跳过）。无头客户端走免登录入口与 WebSocket，对试验场木桩（生命 1000000、防御 0）施放。
    - 设置：wly 角色，节点 8（筑基顶；任务原话写金丹节点，wly_q2 的 `unlock_node` 是 5，属筑基，金丹节点被动在 F04 里注册为“挂上即失败”，所以取 F04 系数核对用的节点 8），功法 wly_qi，技能栏 [wly_a1, wly_q1, wly_q2]（仿真 G1 技能栏）；风缚场另起一个试验场用 wly_feng、技能栏 [wly_f1]。节点与装配用试验场专用的 `SHJ_RANGE_NODE`/`SHJ_RANGE_MANUAL`/`SHJ_RANGE_BAR`；wly 本阶段不可建角，测试在配置副本里把 wly 的 `creatable_this_phase` 改为 true（仓库文件不动）。
    - 万灵同契打无兽印目标：通过。回 `ERROR_CODE_SKILL_TARGET_NOT_MARKED`（1024），灵力 110→110，没有 wly_q2 的冷却同步，也没有施法开始。
    - 带兽印三击：通过。先放兽印追猎再放万灵同契，8 次施放每次 3 条独立的 `DamageDealt`（事件 ID 各不相同），落在施法开始后 +650、+950、+1250 毫秒（1 次因循环抖动晚一个 tick，为 +699/+999/+1299），即前摇结束打第 1 击、之后每 300 毫秒一击；每击伤害各不相同（如 65、62、73）。裸节点 8 面板 24 击无暴击，所以再用 GM `SetAttributes` 给测试角色加 CRIT_CHANCE +5000：24 击里 8 击暴击，8 次施放里 7 次同一施放的三击有的暴击有的不暴击，说明每击单独判暴击。
    - 风缚场首跳：通过。两次施放都是提交（前摇 500 毫秒）后 +1000、+2000、+3000、+4000 毫秒各一跳，提交时刻没有伤害。
    - SkillDisplay：通过。wly_q2 的 conditions 为 `{holder: TARGET, status_id: "mark", min_stacks: 1, category: MARK}`。

- [ ] **P2-F05 体修、丹修、御兽技能的图标与表现绑定**（M；依赖 P2-F02、P2-F03、P2-F04、P1-C15）
  - 依据：`06_data/04`§5.3“表现”字段组；`02_requirements/04`§4.2；`03_content/13`§6.1；FR-CBT-003
  - 测试先行：
    - [ ] 配置校验：24 个技能都有图标引用；前摇不低于设计下限的技能有不可关闭的预警，预警形状与命中几何一致
    - [ ] vitest：每个表现键能加载到模块；未登记的键回退默认表现
  - 实现：
    - [ ] 24 个技能的图标、预警、施放与命中表现键；专属表现模块按门派分目录、分包
  - 完成标准：在工坊页把三个门派的技能逐个放一遍，预警范围与实际命中范围一致；每个门派的表现分包在预算内

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-08 | 总指挥（ISS-272③） | 技能表新增布尔字段 `lifesteal_authorized`（默认 false，A 线随 ISS-272 后续加 schema 与读取）。请 F 线按设计逐个技能核对“授权的直接技能”并填写；怪物技能不填，一律不吸血。御兽 8 个技能核对结果：无（04§8.2 与 05§6.3 都没有授权任何御兽技能吸血），全部不填、保持默认 false（P2-F04，2026-12-29） | 御兽已核（无）；剑修、体修、丹修待 F 线 |
| 2026-12-25 | A 线（P2-A04） | 毒经炼气 `TARGET_IN_POISON_FIELD` 要腐灵毒雾里的敌人带 `in_poison_field`：请在 `bcd_a1` 的 `apply_effect_ids` 加一行 TAG 效果（`status_id: in_poison_field`，`duration_ms` 同 `bcd_a1_field` 4000，04§7.2 BCD-A1）。内核在施放带伤害区域时把结束规则含 LEAVE_AREA 的行做成同形区域标记，离开即除（`TestAreaPoisonFieldMark`）。加这一行会改 `gamedata/bind` 的丹修时间轴金样（`formal_manuals.json`：毒经多一条同技能获得、回春多一个 `in_poison_field` 资源与 AssumeTarget），需随 P2-F03 复核仿真后一起改 | 已完成（P2-F03：`bcd_a1_poison_field`，金样与仿真复核过，毒经 1.6139、回春 0.9500 不变） |
