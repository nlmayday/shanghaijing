# P0 阶段门禁报告（G01～G04、G06～G11）

执行日期 2026-11-29。G05 另见 [gate-G05.md](gate-G05.md)，本报告不重复。本报告只执行与报告：除 DEC-2026-102 指定的强化占比分母（单独提交，见 G07）外，不改玩法代码、配置或数值；门禁里“不满足的格子列入报告”的项交主持人裁决。判定口径读 `02_requirements/00`§5、§9 第 4 条、§11，`02_requirements/05`§12，`02_requirements/23`§3、§12，`07_qa/02`§4.3、§6、ITEM-015～017、ECO-B07～B08，`06_data/04`§14、§16，`reviews/2026-11-27_round4_fix_log.md` 第四节，以及 DEC-2026-088、090、093～102。

## 0. 复现

```sh
git switch --detach <本报告所在提交>
make design-link && pnpm install && make gen
make check
make data-check
make design-check
make sim-loot sim-ledger sim-repair-cap sim-economy
make sim-graduation SIM_SAMPLES=20000        # 基准报告；门禁全量另跑 SIM_SAMPLES=1000000，见 G07
make deploy && make e2e                      # 读主检出目录的 .env（SHJ_DEV_HOST）
```

| 项 | 值 |
|---|---|
| 基线 | 最终 origin/main `93e8eda`（含 DEC-2026-102 提交）。第二次 `make check` 在 `5dfda77`+DEC-102 上；data-check、sim 各报告、deploy、e2e 在 `6c17b91`+DEC-102 上执行，其间上游只改了对局（duel）代码与文档，不影响本报告所用的配置与子命令（配置哈希不变） |
| 配置版本 | `dev-0dca9435f243` |
| 配置哈希 | `0dca9435f243832d833157db0724f11775fd34123035008727cbd4ccbd0548c1`（data-check、sim-loot、sim-ledger、sim-repair-cap、sim-economy、sim-graduation 一致） |
| 种子 | 1（各 shj-sim 报告） |
| 参数覆盖 | 无 |

## 1. 结论一览

| 门禁 | 结论 | 一句话 |
|---|---|---|
| G01 全量检查 | **通过** | `make check` 全绿（6 分 35 秒）；rules 各包覆盖率 84.2%～100%，时间轴 89.1%；amd64 下期望文件结果一致；抽查无写死数值 |
| G02 §11 最低回归九项 | **通过** | 九项各对到测试，全部通过 |
| G03 编号回归 | **通过（附注一项）** | TC-* 21 条、BG-01～13、CBT/ITEM/ECO 公式用例全部有测试并通过；CBT-B03、B04 沿用 G05 仿真结论，B03 的极端构筑扫描未做 |
| G04 配置校验 | **待裁决** | 正式数据零阻塞；CFG-CHK-001 有 4 条“目标域尚无数据”的告警、013 有 1 条“开发快照无 release.yaml”告警，两项显示“告警”不是“通过”，发布模式下会变阻塞 |
| G06 概率与掉落 | **通过** | 157 项 Bonferroni 检验 0 项越界；装备 100 万件、兽魂资格 1000 万样本零非法；来源可达零不可达、零非法 |
| G07 经济与周期 | **子项全部完成，周期越线待裁决** | 套利无闭环；强化占比按 DEC-2026-102 七档全部在线内；G2 P50 41.04 / P90 74.03 超 30 / 60，G3 P50 130.67 / P90 284.67 超 120 / 240；奖励总账零超限；365 日账本每日闭合 |
| G08 四条待核项 | **有结论，交主持人** | G2 四件套不满足；凡品魂维修按价目最高 5.6 倍上限、封顶后零超限；碎片供需 12 组合 8 组不足（灵石补足）；G3 六件套满足 |
| G09 设计文档交叉核对 | **通过** | 设计校验脚本通过；三方 210 键差异 0、单方键 0 |
| G10 部署与试玩 | **自动化部分通过，试玩待主持人** | `make deploy` 端口 18000/18010/18020/18432/18379；`make e2e` 35/35 通过；人工试玩清单未走 |
| G11 公开仓库检查 | **通过（附两条提醒）** | origin/main 历史无 design/、art/、.env、内网地址、口令、Claude 署名；本机未装提交前钩子；本地未推送分支上有 63 个带 Claude 署名的提交 |

## 2. P0-G01 全量检查

| 子项 | 命令 | 结果 | 证据 |
|---|---|---|---|
| `make check` 全绿 | `make check` | 通过 | 末行“make check: 全部通过”，用时 6 分 35 秒（12 核）。含 gofmt、vet、staticcheck、`-race` 单测、非 race 大样本、覆盖率、导入方向、禁用调用、TS 类型与 vitest、包体积（首屏、世界 185.9 KB / 350 KB、各面板）、公开仓库检查、脚本测试。基准回退一步因没有 `tools/bench/baseline-darwin-arm64.txt` 跳过（不在本子项列举的检查内） |
| 十个公式包与时间轴覆盖率 ≥ 80% | `make check`（`shj-check cover -min 80`） | 通过 | attr 89.3、combat 89.7、skill 90.3、item 84.7、soul 86.2、loot 89.4、realm 84.7、econ 84.2、forge 85.0、pk 89.9；build 100、num 97.7、contract 100、band 91.6、arb 89.4、matrix 85.3；timeline 89.1 |
| arm64 与 amd64 期望文件一致 | 本机 `GOARCH=amd64 go test ./internal/rules/...`（Rosetta 执行 amd64 二进制） | 通过 | rules 全部 20 个包在 amd64 下读同一份期望文件全部通过；持续集成（ubuntu-24.04，`make ci`）的运行结果本机读不到（没有 `gh`），未逐次核对 |
| 无写死玩法数值 | 抽查十个公式包非测试文件里的两位以上数字字面量 | 通过 | 命中的都是注释里的出处与示例、`10000` 基点刻度、事件序号段（`loot/death.go` 的 `seqSoul` 等是 RNG 事件编号偏移，不是玩法数值）；伤害、概率、价格、上限、时长都来自 `Params`，由 `gamedata/bind` 从配置生成（P0-D10，正式配置下十个包 `Validate()` 通过） |

## 3. P0-G02 主数值表§11 最低回归九项

全部在 `make check` 的 `-race` 与非 race 两步中通过。

| 项 | 任务 | 测试 |
|---|---|---|
| 150 杀手算 | A09、D12 | `rules/loot.TestExpectedYield150Kills`、`sim.TestHand150FormalConfig`；sim-loot“150 杀手算”节五个境界灵石 597 / 795 / 1194 / 1641 / 2388 均不超 600r 折算上限 |
| 五境界修为闭合 | B02 | `rules/realm.TestCultivationClosure` |
| 800r 来源合计 | B13 | `rules/econ.TestStoneSourcesTotal800r` |
| 普通掉落期望 | A10、D12 | `rules/loot.TestNormalFieldTable`（BG-07）；sim-loot 常规池 157 项全部落在同时 99% 区间内 |
| G1 与境界停留时间 | B15 | `rules/econ.TestGraduationTargets` |
| G2、G3 来源可达 | A11、D06 | `rules/loot.TestEnumerateSourcesBothVariants`、`TestUniqueOnSecondSourceRowReachable`；CFG-CHK-003 通过 |
| 跨境界当量 | B08 | `rules/forge.TestInheritRetention`、`TestInheritGraduationOffset`、`TestInheritChainProperty` |
| 绑定传播 | B09 | `rules/forge.TestBindingPropagationCraftReforgeEnhance`、`TestBindingPropagationUpgradeSalvageInherit`、`TestInheritBinding` |
| 奖励总账 | B13、D13 | `sim.TestLedgerReportMatchesB13`、`gmapi/calc.TestCalcRewardLedgerFormal`；sim-ledger 五境界 0 个账户超限 |

## 4. P0-G03 编号回归

全部在 `make check` 中通过。测试名按包列（`包.测试`）。

**`02_requirements/05`§12 的 21 条**

| 编号 | 测试 |
|---|---|
| TC-DMG-001 | `rules/combat.TestResolveHitTCDMG001`、`gmapi/calc.TestCalcDamageStandardSample` |
| TC-PEN-001 | `rules/combat.TestEffectiveDefenseTCPEN001`、`gmapi/calc.TestCalcDamageDefenseProcessing` |
| TC-CRIT-001 | `rules/combat.TestCritTerms` |
| TC-HEAL-001 | `rules/combat.TestS61HealFormulaTCHEAL001` |
| TC-LS-001 | `rules/combat.TestS63LifestealTCLS001` |
| TC-CC-001 | `rules/combat.TestControlDRTCCC001` |
| TC-HP-001 | `rules/attr.TestFollowMaxTCHP001` |
| TC-DOT-001 | `rules/combat.TestDotTicksTCDOT001` |
| TC-ORDER-001 | `rules/combat.TestStableEventOrderTCORDER001` |
| TC-CAP-001 | `rules/combat.TestCritTerms`、`gmapi/calc.TestCalcDamageCritCap` |
| TC-CAP-002 | `rules/attr.TestCapTCCAP002` |
| TC-CAP-003 | `rules/skill.TestFinalCooldownTCCAP003` |
| TC-CAP-004 | `rules/skill.TestBasicIntervalTCCAP004` |
| TC-CAP-005 | `rules/attr.TestCapTCCAP005PermanentFirst` |
| TC-REC-001 | `rules/combat.TestS64RecoveryBudgetTCREC001` |
| TC-SHIELD-001 | `rules/combat.TestS62ShieldTotalCapTCSHIELD001` |
| TC-STAT-001 | `rules/attr.TestCapTCSTAT001` |
| TC-INT-001 | `rules/combat.TestInterruptDamageThresholdTCINT001` |
| TC-SELF-001 | `rules/combat.TestS65SelfScaleTCSELF001` |
| TC-TRIG-001 | `rules/combat.TestTriggersTCTRIG001` |
| TC-RNG-001 | `platform/rng.TestStreamsAreIndependent`、`rules/loot.TestReplayDeterministic`、`rules/item.TestGenerateReplayAndStreamIsolation` |

**`02_requirements/23`§12 的 BG-01～BG-13**

| 编号 | 测试 |
|---|---|
| BG-01 / 02 / 03 | `rules/item/band.TestBG01G1Ruler`、`TestBG02WrongWeapon`、`TestBG03NoQualifiedAffixes` |
| BG-04 | `rules/item.TestSixPieceWithUniqueBG04` |
| BG-05 / 06 / 12 | `rules/combat/timeline.TestPVEAffixZeroInPVPBG05`、`TestMetricRecoveryBG06`、`TestRoleSwitchBG12` |
| BG-07 | `rules/loot.TestNormalFieldTable` |
| BG-08 | `gamedata/formal.TestD09ProdFormulaOnly`、`gmapi/calc.TestCalcProductionCostEnhanceBG08` |
| BG-09 | `rules/item/band.TestBG09G3WithoutNaturalLimit` |
| BG-10 | `gmapi/calc.TestRecomputeWithOverridesFormal`、`sim.TestGraduationEquipDrawDiff` |
| BG-11 | `rules/forge.TestInheritMovesInvestment` |
| BG-13 | `rules/item/band.TestBG13ThreeLingFiveFan` |

**`07_qa/02` 只依赖公式的用例**

| 编号 | 测试或依据 |
|---|---|
| CBT-B03 | 无单元测试；G05 仿真判定（gate-G05.md§5：硬上限内）。07_qa/02 写的“八功法极端合法构筑扫描”未做（ISS-118⑥），见待裁决 |
| CBT-B04 | 无单元测试；G05 仿真判定（gate-G05.md§6：三轴不越界） |
| CBT-B07 | `rules/econ.TestEnhanceShare`、`sim.TestGraduationEnhanceShareMatchesRules`、`sim.TestEnhanceShareDenominatorIsLarger`（DEC-2026-102） |
| CBT-B08 | `rules/attr.TestCapSafetyThreshold`；data-check 附加项 CFG-X-SAFETY 通过 |
| CBT-B09 | `rules/item/band.TestJudgeIgnoresNumbers`，以及 BG-01～03、09、13 |
| CBT-B10 | 上表 TC-* 21 条全部通过；派生触发深度与频率 `TestTriggersTCTRIG001`；表现事件不改掉落 TC-RNG-001 三个测试 |
| ITEM-015 | `rules/item.TestBudgetUniqueJadeDropsAffix` |
| ITEM-016 | `rules/forge.TestInheritDirection` |
| ITEM-017 | `rules/forge.TestCraftProductNodeAndCost`、`TestArbCraftNodeNeverRises` |
| ECO-B07 | `rules/econ.TestVendorPriceAndLiability` |
| ECO-B08 | `rules/loot.TestSoulYieldECOB08` |

## 5. P0-G04 配置校验

命令：`make data-check`（`shj-cfg check`，开发模式，草稿对象 44）。结果“通过”，退出码 0。

| 子项 | 结果 | 证据 |
|---|---|---|
| 正式数据零错误、零阻塞级告警 | 通过 | 阻塞 0；告警 11 条：CFG-CHK-001 4 条（引用 `social/vein_tax_rules`、`pk/extraction_rules`、`pk/respawn_rules`、`world/regions`，这些域尚无数据）、CFG-CHK-013 1 条（开发快照无 `release.yaml`）、CFG-X-SKILL-BUDGET 6 条（技能行缺位移、控制、治疗占比字段，ISS-105） |
| CFG-CHK-001～007、013、016、020、021、023、024 生效并通过 | **待裁决** | 002～007、016、020、021、023、024 为“生效 / 通过”；**001 为“告警 4”、013 为“告警 1”**。`TestRefsEmptyTargetTableWarnsInDevBlocksInRelease`、`TestIdentityRelease` 表明这两类告警在发布模式下是阻塞。单列（门禁允许延后打开的项）：005 的行为引用、地图引用（P1、P2）；001 的任务循环（随任务域）；007 的商店、回购、税费边（后续阶段经 `arb.EdgeSource`）。另：003 的套装与唯一效果定价待分量字段（ISS-083、103） |
| 008～012、015、017～019、022、025、026 各有通过与失败两组夹具；无正式数据的域显示“该域尚无数据” | 通过 | 夹具测试（`gamedata/check`）：008 `TestQuestsPass` / `TestQuestCycle`、`TestQuestMainCount`、`TestQuestSharedReward`；009 `TestWorldPointsPass` / `TestWorldPointOutsideBounds`、`TestWorldExtractionOverlapsSpawn`；010 `TestOffersPass` / `TestOfferItemMissing`、`TestOfferLimitWithoutReset`、`TestNPCCount`；011 `TestTextKeysAndResources` / `TestTextWaitsForCatalog`；012 `TestSKUPass` / `TestSKUMissingParts`；015 `TestBundlesPass` / `TestBundleMissingBudget`、`TestBundleTribulationVectorNotZero`；017 `TestTypedRequiredFields`、`TestStateMachineRefResolves`；018 `TestPaidContentPass` / `TestPaidContentForbiddenFields`；019 `TestAntiCheat`；022 `TestCapacityPass` / `TestCapacityOverlap`、`TestListingCapOverMax`；025 `TestSpawnAndInstanceRules`；026 `TestGovernPass` / `TestGovernFrontlineAboveMax`、`TestCompPolicyComponents`；`TestDomainWithoutDataShowsNoData`。正式数据上：008、010、015、019、022、026 显示“该域尚无数据”；009、012、017、018、025 有数据且通过；011 显示“未启用”（需客户端文案表与资源清单），也不显示通过 |
| CFG-CHK-014 只登记 | 通过 | 状态“未启用”，说明“需要运行库” |
| 改坏一张表后整体拒绝、保留上一份快照 | 通过 | 把正式配置复制到临时目录，`loot/loot_profiles.yaml` 改成 `rows: not-a-list`：`shj-cfg check` 退出码 1，“有阻塞级失败”（Schema 两条，连带 CFG-CHK-001 / 003 / 005 阻塞）；热更新保留旧快照由 `gamedata.TestReloadKeepsLastGoodSnapshot`、`TestValidatorsRunBeforeSnapshot` 覆盖 |

## 6. P0-G06 概率与掉落

命令：`make sim-loot`（33 秒）。报告 `reports/sim-loot.md`。

| 子项 | 结果 | 证据 |
|---|---|---|
| 条件池过滤后整数权重合计正确 | 通过 | CFG-CHK-006 正式数据“通过”；`gamedata/check.TestLootPoolsPass`、`TestLootPoolZeroAfterFilter`、`TestLootPoolAllZero`、`TestLootWeightNotInteger`；`rules/loot.TestNormalFieldTable` |
| 常规池一百万次，Bonferroni 同时 99% 区间；尾部池期望命中 ≥ 1000 | 通过 | m = 157，z = 3.9987，越界 0 项；尾部池 9 项（期望命中最少 20000）全部在区间内 |
| 装备一百万件、兽魂一千万资格样本零非法 | 通过 | `equipment.generate` 1000000 / 0 非法 / 0 错误；`soul.grade_eligibility` 10000000 / 0 / 0；`soul.generate` 276687 / 0 / 0 |
| 八唯一、七套装、五品阶装备、五品阶兽魂、六类神通来源可达 | 通过 | unique 8/8、set 7/7、equipment_grade 5/5、soul_grade 5/5、soul_species 6/6，unreachable 0、illegal 0；宝、仙、神品兽魂只从场景池可达（`scene_pool_only`），符合仙神只来自野外掉落的红线 |

## 7. P0-G07 经济与周期

| 子项 | 命令 | 结果 | 证据 |
|---|---|---|---|
| 配方静态套利无正收益闭环 | `make data-check`（CFG-CHK-007）；`make check`（`rules/econ/arb`） | 通过 | CFG-CHK-007“配方/商店/回购/税费无正收益闭环 通过”；商店、回购、税费边在各自阶段补（报告单列） |
| 强化有效时间占比在§9 第 4 条区间内（CBT-B07） | `make sim-graduation` | 通过 | DEC-2026-102 口径（分母 max(仿真 P50, §5 目标 P50)）：炼气 0.3000、筑基 0.2083、金丹 0.1125、元婴 0.0906、化神 0.1219（红线 5%～30%）；G2 0.1675（15%～30%）；G3 0.2070（10%～25%）；七档全部 within。原 DEC-2026-100 后炼气 1.0000、筑基 0.3554 越线的待裁决项按新口径消除 |
| 毕业周期 P10 / P50 / P90 与§5 目标并列 | `make sim-graduation`（2 万）与 `SIM_SAMPLES=1000000` | 报告已生成，越线列入 | 见下表。G2、G3 P50 超目标，交主持人 |
| 奖励总账各账户与任务子账不超上限 | `make sim-ledger` | 通过（附注） | 五境界“over”均为 0；任务子账实际占用炼气 42.75r。任务子账读 B 线期望文件 `rules/econ/testdata/quest_occupancy.txt`，不是正式任务配置（ISS-128，任务内容 P2、P7 录入） |
| 365 日经济骨架、账本每日闭合 | `make sim-economy` | 通过 | `ledger_closed_days` 365 / 365；全程回收率 0.0861、最后 30 天 0（骨架只有强化与市场税两类消耗，报告已写明不据此调参） |

毕业周期（有效小时，种子 1）：

| 档位 | 2 万角色 P10 / P50 / P90 | 100 万角色 P10 / P50 / P90 | 目标 P50 / P90（00§5） | 判定 |
|---|---|---|---|---|
| G1 炼气 | 0.60 / 0.60 / 1.60 | 0.60 / 0.60 / 1.61 | 2 / 4 | PASS |
| G1 筑基 | 0.71 / 1.76 / 3.60 | 0.71 / 1.76 / 3.60 | 3 / 6 | PASS |
| G1 金丹 | 1.34 / 3.31 / 9.05 | 1.34 / 3.31 / 9.12 | 6 / 12 | PASS |
| G1 元婴 | 1.33 / 3.32 / 9.13 | 1.33 / 3.32 / 9.14 | 8 / 16 | PASS |
| G1 化神 | 1.34 / 3.36 / 9.10 | 1.33 / 3.32 / 9.12 | 8 / 16 | PASS |
| G2 金丹 | 21.59 / 41.04 / 74.03 | 21.46 / 41.06 / 73.63 | 30 / 60 | **P50_OVER**（P90 也超） |
| G3 化神 | 68.18 / 130.67 / 284.67 | 68.43 / 130.67 / 286.56 | 120 / 240 | **P50_OVER**（P90 也超） |

100 万角色全量：`shj-sim graduation -samples 1000000`，用时 32 分 21 秒（与 `make check` 并行跑；2026-11-29 单独复测 27 分 3 秒，在 P0-D14 的 30 分钟内，结果与并行跑一致，不开性能任务，DEC-2026-104⑤）；强化占比七档与 2 万角色一致（G2 0.1674）。g2-four-set 基准 P50 34.21 / P90 69.70，g3-six-set 79.33 / 148.50。

P1-D20 复测（2026-11-29，DEC-2026-112 方案 K 与维修 R-B 落地后）：G2 P50 / P90 32.64 / 58.18（2 万）、32.66 / 58.36（100 万），在§5 目标 +10%（33 / 66）内；G3 114.18 / 261.33（2 万）、114.12 / 260.10（100 万）；四条约束与 P0 回归全过，黄、玄级凡品魂封顶前 0 格超上限。G07 周期项按 DEC-2026-112 转正式通过；100 万全量单独用时 38 分 26 秒，超 30 分钟线，交主持人（见 `docs/tasks/P1/proposal-d20.md`“第二步正式复测”）。

## 8. P0-G08 四条待核项

| 待核项 | 口径 | 输入 | 结果 | 是否满足设计目标 | 建议 |
|---|---|---|---|---|---|
| G2 四件套 30 有效小时可达性 | `shj-sim graduation` 的 g2-four-set 复核，只判套装条件（含等效散件，DEC-2026-093、095、097），精英频次 × 交易参与率网格 | 基准：每天 2 有效小时、固定队、交易 40%、精英 1 只/小时；网格精英 1/2/4 × 交易 0/40/80%，每格 2000 角色 | 基准 P50 34.26 / P90 70.10（目标 30 / 60）；网格 9 格中 4 格达标（精英 ≥ 4 或交易 80%）；替换率提到 10000 bps 时 P50 仍 45.55 | **不满足** | 瓶颈是精英及以上宝品条件概率与遭遇频次，单靠替换率不够。由主持人在“提高精英及以上套装来源数或替换率 / 调整目标周期 / 接受 23§3 区间 25–40”中选；不得用暗保底（23§10） |
| 野生凡品魂维修成本是否超上限 | `shj-sim repair-cap`：单次维修单位成本 ÷（上限比例 × 洞天野生魂掉落率 × ceil(估值 × r_soul)），系统最低估值口径；DEC-2026-088 每档封顶 | 4 品阶 × 5 洞天级 × 5 境界 = 100 格（凡品 20 格） | 按价目：凡品 17 格超上限，最高 5.6 倍（黄级炼气）；全部 22 格超。封顶后实收：0 格超。市价 ≥ 6 倍系统最低估值时价目本身也不超 | **满足**（封顶后实收不超上限） | 维持 DEC-2026-088 封顶；超出部分免收会让低级洞天凡品魂维修几乎只收上限，请主持人确认这一体验可接受 |
| 兽魂碎片供需 | `shj-sim loot` 碎片供需：每有效小时普通怪掉魂分解为供给，需求只算维修（DEC-2026-090），大境界组合 0.7 野外 + 0.3 对应洞天，死亡率 ×0.5 / ×1 / ×1.5 | SIM-FRAGMENT-V1（死亡率、分解比例、组合占比为行为假设） | 12 组合中 8 组供不应求：金丹玄级 ×1 缺 0.015 份/小时；元婴地级 ×1 缺 0.858、化神天级 ×1 缺 1.587 份/小时，灵石补足 34.3、63.5 灵石/小时 | 筑基满足；金丹起不满足，按 DEC-2026-090 以灵石补足，魂不会修不了 | 请主持人判断元婴、化神每小时 34～63 灵石的补足是否可接受；若不可接受，方向是提高仙品魂的分解比例（现 0.3）或洞天碎片产出，不改维修价目 |
| G3 六件套周期 | g3-six-set 复核，只判套装条件 | 同 G2；团队首领按每周合格次数上限 | 基准 P50 79.33 / P90 146.75（目标 120 / 240）；网格 9 格全部达标；团队首领每周 0 次时 P50 110.84 | **满足** | 维持现有参数 |

注：G2、G3 的六条件档位周期（G07 表）与上面只判套装的复核不是同一口径；六条件 G2 P50 41.04 超目标，见待裁决。

## 9. P0-G09 设计文档交叉核对

| 子项 | 命令 | 结果 | 证据 |
|---|---|---|---|
| `make design-check` 通过 | `make design-check` | 通过 | “设计文档校验脚本：通过” |
| 三方一致，差异清单为空 | 同上，`reports/design-check.md` | 通过 | 三方都有的键 210，差异 0，只有一两方的键 0 |

附注：第一次运行时 `make check` 正在并行执行，`tools/crosscheck/design_check_test.sh` 的用例把同一个 `reports/design-check.md` 改写成了“无设计文档”的结果（三方 0、单方 210）；单独重跑即恢复。不影响结论，但测试脚本写真实报告目录是个小隐患，建议 D 线让它写临时目录。

## 10. P0-G10 部署与试玩

| 子项 | 命令 | 结果 | 证据 |
|---|---|---|---|
| 部署到开发机，端口在 18000–18999 | `make deploy` | 通过 | 工作台接口 18000、工作台网页 18010、样张页 18020、PostgreSQL 18432、Redis 18379；部署的是本报告所在提交（含 DEC-2026-102） |
| 主持人按试玩清单走一遍 | — | **未做** | 需要主持人人工操作；e2e 已按清单 20 步自动走查 |
| `make e2e` 通过 | `make e2e` | 通过 | 35 / 35（客户端冒烟 5 条、工作台第 1～20 步与配置哈希一致 30 条），2.0 分钟 |

## 11. P0-G11 公开仓库检查

| 子项 | 方法 | 结果 | 证据 |
|---|---|---|---|
| 历史无设计文档；提交前与 CI 能拦住 | `git log --all --name-only` 查 `design/`、`art/`；`make check` 的 `check-guard` 与 `tools/checks/guard_test.sh` | 通过（附提醒） | 全部引用的历史里没有 `design/`、`art/` 下的文件；guard 测试 6 条通过（提交前拒绝 design/、CI 拒绝已提交与历史里的设计文档、内网地址与口令被拦）。**提醒**：本机仓库 `core.hooksPath` 未设置、`.git/hooks` 无钩子，即 `make hooks` 没装，提交前检查在本机并未生效（CI 与 `make check` 仍会拦）。未代为安装 |
| 无密钥、口令、内网地址；`.env.example` 只有变量名 | origin/main 全部历史补丁扫描私有网段地址、`password/secret/token/api_key = 值`、私钥头与常见令牌格式；读 `.env.example` | 通过 | 0 命中；`.env` 未入库；`.env.example` 只有变量名与说明 |
| 任务文件与代码注释无成段抄录的设计原文或整张数值表 | 设计文档切成 ≥ 30 字的句子（6978 句），在全部跟踪文件里找原样出现 | 通过 | 6 个文件各 1 句（状态流转串、唯一键写法、一句红线说明等），无成段或整表抄录 |
| Claude 署名（本次加查） | `git log` 作者、提交者与说明 | origin/main 通过；本地有残留 | origin/main 199 个提交作者与提交者都是 `nlmayday <…@users.noreply.github.com>`，无 Co-Authored-By。**本地未推送分支**（如 `c/P0-C09-scale`）有 63 个带 `Co-Authored-By: Claude` 的提交；另有 7 个以本机主机名邮箱署名的提交（`feat(art): P0-E05～E08`，在 `b/P0-B11`、`c/P0-C06`～`C11` 等本地分支上）。只报告、未改写；这些分支不要推送，确认无用后可删 |

## 12. 待裁决

| # | 门禁 | 事项 | 建议方向 |
|---|---|---|---|
| 1 | G07 / G08 | 六条件口径 G2 金丹 P50 41.04 / P90 74.03 超§5 目标 30 / 60（也超 23§3 区间上限 40 约 1 小时）；G3 化神 P50 130.67 / P90 284.67 超 120 / 240（在 23§3 区间 100–150 / 200–300 内）。§5 与 23§3 两份目标口径不同 | 先裁定以哪份目标为准；若用§5，G2 需提高精英及以上宝品来源（与 G08 g2-four-set 同一瓶颈），G3 可接受；若用 23§3，G2 只差约 1 小时、G3 通过 |
| 2 | G08 | G2 四件套（只判套装）基准 P50 34.26 不满足 30 | 同上；不加暗保底 |
| 3 | G08 | 碎片供需金丹起不足，元婴、化神每小时灵石补足 34～63 | 确认是否接受；不接受时调分解比例或洞天碎片产出 |
| 4 | G08 | 凡品魂维修价目最高 5.6 倍上限，靠封顶兜底 | 确认封顶体验；或下调低级洞天凡品魂维修价目 |
| 5 | G07 | ISS-125 来源占比结构偏差：G2 洞天/精英/妖王 55.8%（高于 23§7.4 路径约 5.8 点）、团队首领 0；G3 洞天/精英/妖王 54.5%（高约 9.5 点） | 维持 ISS-125 归 P7-S00；本门禁只记录 |
| 6 | G04 | CFG-CHK-001 的 4 条“目标域尚无数据”与 013 的“开发快照无 release.yaml”是告警不是通过；发布模式下阻塞 | P0 接受开发模式告警，子项附条件通过；对应域（灵脉税、撤离、复活、世界区域）录入或首次发布前必须清零 |
| 7 | G04 / G06 | ISS-129：`world/caves.map_id` 应引用 `world/maps`，但洞天地图尚未录入（P4、P7） | 维持登记，不影响 P0；地图录入时打开引用校验 |
| 8 | G03 | CBT-B03 的“八功法极端合法构筑扫描”未做（合法实例生成缺字段，ISS-118⑥），只按标尺口径判定 | 与 gate-G05.md 第 9 条一致，转 P1 |
| 9 | G10 | 主持人人工试玩未做 | 主持人按试玩清单走一遍，工作台在开发机 18010 |
| 10 | G11 | 本机未装提交前钩子；本地分支残留 Claude 署名与主机名邮箱的提交 | 主持人决定是否 `make hooks`；这些分支不推送 |

## 13. 本次修改

- `93e8eda fix(sim): P0-D14 DEC-2026-102 强化占比分母取目标与仿真较大者`（已推送 main）：`sim.EnhanceShare` 一处计算，毕业报告的 `share_sim_verdict` 与工作台 `CalcGraduationCycle` 的 `enhancement_share_bps` 都读它。测试先行：`sim.TestEnhanceShareDenominatorIsLarger` 在旧口径下失败于断言（炼气 1.0000、筑基 0.3500），改后通过；工作台 `TestCalcGraduationCycleFormal` 加炼气 3000 bps 断言。G2、G3 数值不变。
- 本报告与 P0 README 门禁勾选。没有修改测试期望、配置或其他代码。
