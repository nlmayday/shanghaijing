# P2 刷怪、爆装、成长

## 目标

在 P1 的“能走能打”之上，做出完整的打宝循环：四门派八功法 32 个技能全部可用；怪物掉落灵石、修为、材料和带品阶、资质、词条的装备；玩家拾取、比较、穿戴、存仓、卖给 NPC；修为积累推动境界从炼气初期到筑基圆满；有精英、稀有怪和区域妖王；有主线第一章和新手引导；地图扩到山海城、完整的青丘外围和黑水泽。

本阶段把资产内核按正式合同一次做对：物品实例唯一位置、钱包、账本、`request_id` 幂等、每个资产命令一个数据库事务。后面所有阶段的资产功能都建在它上面。

## 范围

### 做什么

- 战斗：32 个主动技能与八条功法的炼气、筑基节点被动；完整的状态字典（硬控、定身、击退、减速、禁疗、持续伤害、标记、护盾、霸体、属性增益、门派资源态）；控制递减、打断、净化；治疗、护盾容量、吸血、五秒恢复预算；派生触发上限；三条随机流在运行时的分流。
- 怪物：精英（E01、E02）、稀有巡游与异种词缀、区域妖王（九尾狐王、黑水妖王）的阶段、贡献、归属；完整的仇恨公式。
- 掉落：击杀结算（资格、抽取、实例生成、灵石与修为入账）一次提交；地面掉落状态机、归属保护、拾取、到期销毁。
- 资产内核、背包、穿戴与属性聚合、角色仓库与账号仓库、奖励暂存。
- 成长：修为入账、境界节点 1–8、容量随突破扩展、技能与功法按节点解锁、功法切换与技能装配。
- NPC 服务：商店购买与限购、误购撤销、出售与 24 小时回购、界碑发现与区域传送、回城读条、药品与归营符。
- 任务：任务状态机、目标进度、奖励资格与发放、主线第一章 MQ101–MQ106、0–3 分钟强制教学与一键跳过、本阶段已有系统对应的可跳过教学。
- 基础功能：角色删除与恢复、设置存储。
- 地图：山海城、青丘外围（启用精英点、稀有巡线、妖王场地、地标、区域出口）、黑水泽（含深泽减速区）；多地图与跨图交接。
- 工具：P2 全部配置、GM 试验场 P2 能力、掉落抽样核对、会刷怪捡装的机器人、资产对账报告第一版。

需求编号：FR-CLASS-001、FR-ART-001、FR-ART-002、FR-CBT-004、FR-CBT-005、FR-CBT-006、FR-LOOT-001、FR-LOOT-002、FR-LOOT-003、FR-ASSET-001、FR-BAG-001、FR-WH-001、FR-EQP-001、FR-EQP-002、FR-REALM-001、FR-REALM-002、FR-NPC-001、FR-TELE-001、FR-BOSS-001、FR-BOSS-002、FR-QUEST-001、FR-TUTORIAL-001。本阶段还完成这些需求里属于自己的那一部分：FR-ROLE-001（建角初始资产，CORE-001）、FR-ROLE-002（删除与恢复）、FR-SET-001（设置存储与同步）、FR-MAP-001、FR-MOB-001、FR-MOB-002、FR-NET-002（重连恢复背包与未完成资产命令）、FR-ASSET-002、FR-ASSET-003（账本与来源分类的写入端）；非功能需求 NFR-REL-001、NFR-REL-002、NFR-REL-003、NFR-REL-006、NFR-LAT-001、NFR-OBS-005、NFR-OBS-006、NFR-MAINT-001、NFR-UX-002、NFR-UX-003。

### 明确不做

- 兽魂的一切：掉落、试契、本命、神通、契合（P3）。击杀结算里兽魂那一次抽取照常占用抽取序号，但不生成实例，P3 接入时不改变装备和材料的抽取结果。主线 MQ104“三魂试契”在本阶段只走对话和任务状态，本命魂这一项奖励只记奖励资格，P3 的兽魂系统上线后发放。
- 强化、打造、重铸、分解、继承（P3）。炼器 NPC 本阶段只有对话。
- 特殊被动词条、套装、唯一装备的战斗效果，带条件标签的词条（P3）。本阶段的属性聚合只计装备基础属性和直接加面板属性的普通词条；筑基及以下不会掉落套装和唯一。
- 境界试炼与野外渡劫（P3）。本阶段炼气到筑基的大境界突破用一个带配置开关的临时入口：修为圆满后在境界页直接突破。P3 把它换成正式的试炼资格。PROG-B07 留到 P3 验收。
- 自动战斗、离线静修、追赶、月契乘区（P3、P8）。修为入账的乘区结构按主数值表建好，本阶段各乘区都是 1。
- 组队共享、玩家互相攻击、攻击模式、罪恶、死亡损失、复活保护、洞天、撤离、分线（P4）。地图上的洞天入口、撤离点、渡劫台只标位置，不可交互。
- 市场、直接交易、邮件、转移税、区域税（P5）。奖励暂存到期“以系统邮件退回”这一步留到 P5；本阶段奖励暂存不过期。
- 动态世界事件（P7）。MQ106 只开放“个人调查替代目标”和“参与击败九尾狐王”两条推进路径。
- 图鉴、称号、外观（P7）。主线奖励里的这几项只记奖励资格。
- 帮助中心与规则中心页面（P7）。本阶段在商店、传送、突破这些界面里就地显示费用、限购和规则摘要。
- 支线、悬赏、主线第二章及以后（P7）。黑水泽本阶段只有怪物、营地服务 NPC 和传送。

### 依赖前面阶段

- P0：`rules/loot`（掉落次数、品阶池、模板选择）、`rules/item`（装备生成 `item.Generate`、词条抽取、预算复核）、`rules/realm`（节点与修为）、`rules/econ`（奖励向量、区域价格倍率）、`rules/combat` 的治疗、护盾、吸血、控制、持续效果、派生触发函数；全部 `TC-*` 的公式级回归；装备模板、品阶、资质、词条、掉落池、境界节点的正式配置与校验；掉落蒙特卡洛仿真工具及其基线报告。
- P1：地图循环与命令队列、移动与阻挡、可见范围、技能施放状态机、命中几何、伤害结算、怪物刷新与行为、死亡与基础复活、世界态快照；账号、会话、网关、角色创建与选择、顶号与重连；客户端网络层、世界渲染、HUD；地图烘焙工具、GM 试验场第一版、机器人第一版、埋点落盘、部署。

## 合同任务

合同任务由主持人完成，全部勾完后四条线才开工。每条都要提交可编译的空实现和生成代码。

- [x] **P2-S00 复核本阶段任务**（S）
  - 依据：`docs/tasks/README.md`§3、§9；P1 阶段门禁的实际结果
  - 实现：
    - [x] 对照 P0、P1 实际交付的包名与接口，修正本阶段各任务里的包路径与依赖
    - [x] 确认“范围”一节列出的需求编号都落在至少一条任务的“依据”里
    - [x] 对下面“待裁决项”逐条给出结论，需要改设计文档的登记到 `docs/tasks/ISSUES.md`，结论回写到受影响的任务
    - [x] 复核性能阈值，按 P1 基线调整（总指挥 2026-12-29 裁定：已转出，随 ISS-170 按 DEC-2026-142② 另开小任务，不算 S00 未完成）
  - 待裁决项（写任务时发现）：
    - 炼气到筑基的突破按设计必须通过筑基试炼（`02_requirements/06`§2、`02_requirements/25`§4.1），试炼排在 P3。本阶段用带开关的临时入口（P2-B09），P3 替换。
    - MQ104 的本命魂、MQ105 的图鉴、MQ106 的外观，对应系统都在后面的阶段。本阶段只记奖励资格（P2-B14），需要确认“资格先记、系统上线后发放”符合 `02_requirements/25`§1.2 的奖励合同。
    - `classes.starting_bundle_id`（`06_data/04`§5.2）指向的建角初始包内容，设计文档没有写。本阶段按“只建容器与钱包，初始包为空”处理（P2-B05）。
    - 回城键与归营符的关系没有写明：`02_requirements/09`§7 写了回城读条与冷却，`02_requirements/24`§3.1 把归营符列为消耗品。本阶段按“回城键免费、有冷却；归营符是另一条同规则的读条，读条完成时才消耗”实现（P2-A15、P2-A16）。
    - HUD 任务追踪条数：`02_requirements/14`§3 写 8 条，`04_ux/02`§5.1 写 3 条（P2-C08）。
    - 奖励暂存（UI-MAIL-002）的入口在邮件页，而邮件在 P5。本阶段入口临时放在背包页（P2-C03）。
    - 普通词条里哪些直接加面板属性、哪些带条件标签，需要按 `02_requirements/07`§7 的词条表逐条标注，才能确定本阶段属性快照的范围（P2-B07）。
  - P1 结转项（P1-S00 写入，落到本阶段任务或登记 ISSUE）：
    - combattest 夹具按装备造施法者（TR-07）、强制暴击、治疗期望（DEC-2026-139，P1-A18⑤）：落到本阶段试验场与装备任务（参考 P2-D 中引用 TR-07 的任务），夹具对应能力随之放开。
    - 治疗（Context.Heal，P1-A17 返回 ErrUnsupported）：随本阶段治疗类技能实现。
    - ISS-155、ISS-156 的 UX 定值（头顶名字与生命条样式、HUD 临时处理），P1 试玩后由 UX 定。
    - 账号级测试标记（DEC-2026-151①）：账号加 `is_test` 字段（迁移），市场、交易、邮件对测试账号与测试资产一律拒绝；必须排在本阶段任何资产流转功能之前完成。P1 的 `bot_` 前缀账号迁移时标为测试。草稿已落成 P2-B17（P2-B01、P2-B02 依赖它），P5-B02、B03、B04、B07、B12 的依赖与测试已补；见 `S00-draft-notes.md`。
    - PC 优先（DEC-2026-146、152）：P2–P9 任务文件里以 844×390 为验收尺寸、摇杆相关的条目统一改为 PC 尺寸（1920×1080、最小 1280×720），手机相关项标“移到 P9”。草稿已改完，清单见 `S00-draft-notes.md`；P9 的汇总任务是 P9-C16。
    - 怪物回位反馈（ISS-179，总指挥 2026-12-02）：A 线可见实体加“回位中”状态位（协议增量），C 线显示“回位”飘字、血条变灰、对其出招显示“免疫”。
    - P1 门禁报告 §6.1 结转（2026-12-02 主持人转抄）：
      - 回春 PVP 群体治疗超时（矩阵 3 格）列为本阶段门禁回归项。
      - 体修、丹修、御兽技能的团队与站位机制、毒经金丹节点写进 P2-F02～F04 的测试先行。
      - 门派技能与神通补 `telegraph_asset`（DEC-2026-145）并进阶段范围清单，消除 CFG-X-SKILL-TELEGRAPH 的 21 条警告并升回阻塞（DEC-2026-153①）。
      - ISS-146：黄级灵品魂维修 5 格封顶前仍超上限。
      - 待设计给值或确认：ISS-164 `cancel_rule` 含义、ISS-167 位移遇敌停位、ISS-169 实体碰撞半径、ISS-171 手感参数、ISS-173 追击站位参数、ISS-180 射程按中心或表面距离。
      - CBT-B03 口径（ISS-158）与资质尾部压缩（P1-D23）的裁决与回写，必要时由本阶段装备数值任务承接。
      - 基准基线与 `check-bench`（ISS-170）：开工前定方案，执行须上开发机并经用户授权；`BenchmarkWalletPost`（P2-B02）随之测。
      - CBT-B05 后续（DEC-2026-154）：判定口径改连续指标（ISS-182）；策略接口补“扣住技能、读冷却”与导出施放距离和瞄准区域（P1/A.md 他方请求②）；ISS-175 地形几何与目标争夺计分、ISS-178 近身距离与风筝、躲预警范围；编号偏置三格另找场景复核；之后再做数值复核。
      - 只记录、P2 复核时一起看（DEC-2026-154③）：软克制两条候选（青元→金刚、金刚→血煞）、跨档胜率高于 23§9.2 参考线、御风→杀伐远距离 P90 超 45 秒、开局距离无影响。
      - DEC-2026-166：GM 与 TEST 来源货币不得进入正式钱包，补测试“入账正式钱包被拒、余额与分录不变”；GM 补发只走 COMPENSATION 并带工单号与审计（随 P2-B03）。
    - 其余 P1 门禁遗留以 `docs/tasks/P1/gate-report.md` §6.1 为准。
  - 完成标准：“合同变更”表记录了所有调整；待裁决项都有结论
  - 结论表（2026-12-29，待总指挥审；只读核对，未勾任何项，未改 ISSUES.md）：证据来自 `docs/tasks/ISSUES.md`、各任务文件与 git 记录；“任务框未勾”指子项已合入但父级复选框仍空。
    - 一、七个待裁决项

      | 项 | 结论 | 证据 | 状态 |
      |---|---|---|---|
      | 临时突破入口 | 带开关临时入口，P3 换试炼 | ISS-044；P2-B09 [x]（a65153c2）；ISS-308、ISS-311 追加裁决；P3-B14 接替 | 落地 |
      | 本命魂、图鉴、外观只记资格 | 只生成“待系统上线”的奖励资格记录，不丢弃 | P2-B14 [x]（8aeb8a20，B.md“本阶段没有对应系统的奖励项”一行）；设计 25§1.2 的符合性没有单独确认记录 | 落地（实现已做；设计确认缺记录） → 确认记录见下 |
      | `starting_bundle_id` 内容 | 先空包；12-14 发临时出生装，12-25 教学上线后撤回为 null，武器由教学发 | ISS-008、ISS-091、ISS-305（dc5f333e 等）；`data/config/class/classes.yaml` 各门派均为 null；P2-B15 `TUTORIAL_GRANT`；P2-B05 任务框未勾 | 落地 |
      | 回城键与归营符 | 回城键免费有冷却；归营符读条完成才消耗；打断进冷却、读条被打断回 `CHANNEL_INTERRUPTED` | ISS-009（状态栏空）、ISS-197（DEC-2026-158）、ISS-274、ISS-275、ISS-277、ISS-284；P2-A15、P2-A16 子项合入（任务框未勾） | 落地 |
      | HUD 任务追踪条数 | 数据层最多 8 条，HUD 默认展开 3 条其余折叠 | ISS-183（DEC-2026-156）；P2-C08 [x]；ISS-010 本身没回写关闭 | 落地 |
      | 奖励暂存入口 | 本阶段入口放背包页 | P2-C03 [x]（“奖励暂存区已接”）；没有对应 ISS 或 DEC | 落地 |
      | 普通词条面板属性与条件标签的逐条标注 | 没有标注表；代码按词条的 `Condition` 标签区分（`rules/item/affix.go`），P2 快照只计装备基础属性与直接加面板的普通词条（P2-B07 [x]） | ISS-045 仍开着（“P2-S00 标注”）；ISS-103（词条表缺条件字段） | 无结论 → 去处：ISS-045、ISS-103 维持占位（P3 随条件标签字段一并标注） |

    - 二、P1 结转项

      | 项 | 结论 | 证据 | 状态 |
      |---|---|---|---|
      | combattest 夹具 TR-07、强制暴击、治疗期望 | 强制暴击已有（`combattest/runcase.go` 的 `force_crit`）；TR-07 按装备造施法者落到 P2-D15，D15 未做；治疗期望没找到对应用例 | `test-range.md` TR-07；P2-D15 [ ] | 已裁决未落地 → 已在 P2-D15 补未勾项 |
      | 治疗 `Context.Heal` | 已实现；按系数持续治疗仍返回 `ErrUnsupported` | `world/scene/kctx.go`、`scene/heal.go`；P2-A03 | 落地 |
      | ISS-155、ISS-156 的 UX 定值 | 临时值按占位接受，“P1 试玩后由 UX 统一定”，之后没有 UX 结论 | ISS-155、ISS-156 裁决（2026-11-29） | 无结论 → 去处：ISS-155、ISS-156 维持占位（P1 试玩后由 UX 定） |
      | 账号级测试标记 | `accounts.is_test` 与 `IsTestAccount` | P2-B17 [x]；草稿 fd95e851、2a783c91；DEC-2026-151① | 落地 |
      | PC 优先 | P2–P9 验收尺寸改 PC，手机项收进 P9-C16 | fd95e851、2a783c91；`S00-draft-notes.md`；P9-C16 已存在（未勾，P9） | 落地 |
      | 怪物回位反馈（ISS-179） | `ENTITY_FLAG_RETURNING`，目标框显示“回位中” | ISS-179；P2-C 回位状态位 [x]（2026-12-08） | 落地 |
      | 回春 PVP 群体治疗超时（矩阵 3 格）列为门禁回归 | P2 阶段门禁 G01–G04 没有这一项；回春在 P2-F03，未勾 | P2/README.md 阶段门禁；P2-F03 | 无结论 → 去处：ISS-382；门禁项补在 P2-G03 |
      | 体修、丹修、御兽的团队与站位机制、毒经金丹节点进 F02–F04 测试先行 | 已写进 F02（不动壁、承山护、血战印）、F03（封脉术、毒经筑基节点）、F04（金丹节点注册为“挂上即失败”） | P2-F02、F03 [ ]，F04 [ ] 但子项 [x] | 已裁决未落地 → F02、F03 已有未勾测试项（核对） |
      | `telegraph_asset` 补齐与 CFG-X-SKILL-TELEGRAPH 升回阻塞 | 技能表 70 行都有 `telegraph_asset`；校验在阶段范围清单内的技能上是阻塞项；范围清单更新为 P2 在 D08，未勾 | `check/skill_telegraph.go`；DEC-2026-145、153①；P2-D08 [ ] | 已裁决未落地 → 已在 P2-D08 补未勾项 |
      | ISS-146 黄级灵品魂维修 5 格 | DEC-2026-112② 指定 P2 处理，可选方向交主持人，没有裁决；P2 任务文件没有承接 | ISS-146 | 无结论 → 去处：ISS-146 维持待裁决 |
      | ISS-164 `cancel_rule` 含义 | 暂定实现，“待处理” | ISS-164 | 无结论 → 去处：ISS-164 维持待设计 |
      | ISS-167 位移遇敌停位 | 暂按停在身前，“待设计确认” | ISS-167 | 无结论 → 去处：ISS-167 维持待设计 |
      | ISS-169 实体碰撞半径 | 占位 0.5 米，“待设计给值” | ISS-169 | 无结论 → 去处：ISS-169 维持待设计 |
      | ISS-171 手感参数 | 占位值，“待设计给值” | ISS-171 | 无结论 → 去处：ISS-171 维持待设计 |
      | ISS-173 追击站位 | 占位参数，“待设计给值” | ISS-173 | 无结论 → 去处：ISS-173 维持待设计 |
      | ISS-180 射程按中心还是表面 | 暂按中心距离，“待设计给值” | ISS-180 | 无结论 → 去处：ISS-180 维持待设计 |
      | CBT-B03 口径（ISS-158）与资质尾部压缩（P1-D23） | 口径已裁决（常规范围判定）；DEC-2026-137 定压缩尾部，拟定值由 P1-D23 出，P1-D23 未勾，P2 没有任务承接；最迟 P7 数值复核前 | ISS-158；P1/D.md P1-D23 [ ]；P1/README.md 关闭记录 | 转后续阶段（P7） |
      | 基准基线与 `check-bench`（ISS-170） | 方向有（DEC-2026-142②：开发机空闲时跑、门槛 30%），方案与上开发机授权都没有；`tools/bench/` 不存在，`check-bench` 仍跳过；`BenchmarkWalletPost` 没测过数值 | ISS-170 “待裁决”；`Makefile`；P2-B02 对账行 | 无结论 → 去处：ISS-170；单列，另开小任务（见下）。2026-12-29 本机部分完成（阈值 30%、5 次取最小、无基线跳过、ZoneTick P99 ≤15 ms 断言），开发机基线、`BenchmarkWalletPost` 实测与 `check-bench` 进 `check-main` 待用户授权 |
      | CBT-B05：判定改连续指标（ISS-182） | DEC-2026-154② 定 P2 修订口径；P2 没有任务承接，P3 README 只引用 CBT-B05 | ISS-182；P3/README.md | 已裁决未落地 → 已在 P2-F01 补未勾项（总指挥 2026-12-29） |
      | CBT-B05：策略接口、ISS-175 地形、ISS-178 近身与风筝、编号偏置三格复核 | 占位实现，设计没给值 | ISS-175、ISS-178 “待设计给值” | 无结论 → 去处：ISS-175、ISS-178 维持待设计给值 |
      | 只记录项（软克制两条、跨档胜率、御风→杀伐 P90、开局距离） | “P2 复核时一起看”，没有任务承接，没有复核记录 | DEC-2026-154③ | 无结论 → 去处：ISS-383 |
      | DEC-2026-166 GM 与 TEST 货币不进正式钱包 | 应用与数据库两层约束与测试都已写 | P2-B03 [x]（B.md“补充（DEC-2026-166）”）；迁移 00017 | 落地 |

    - 统计：共 29 行。落地 11、已裁决未落地 4、转后续阶段 1、无结论 13。总指挥 2026-12-29 裁定：S00 的完成条件是“每条都有去处”。13 条无结论项的去处见各行末尾（新开 ISS-382、ISS-383；ISS-045、ISS-103 等维持占位）；4 条已裁决未落地的都已有未勾任务项；奖励资格的确认记录见下一条。
    - 无结论清单（13）：①词条逐条标注（ISS-045）；②ISS-155、ISS-156 UX 定值；③回春矩阵 3 格门禁回归；④ISS-146；⑤ISS-164；⑥ISS-167；⑦ISS-169；⑧ISS-171；⑨ISS-173；⑩ISS-180；⑪`check-bench` 基线方案与授权（ISS-170）；⑫CBT-B05 的 ISS-175、ISS-178；⑬DEC-2026-154③ 只记录项。
    - 奖励资格先记的确认记录（2026-12-29，对照 `02_requirements/25`§1.2）：§1.2 只规定奖励包发布必填字段（包号、预算号、`source_id` 规则、周期、预期人数与领取率）和主线每角色只发一次，没有写“系统未上线先记资格、上线后发放”。P2-B14 的实现（迁移 00043，状态 `AWAITING_SYSTEM`，`source_id` 与每角色一次的约束）与 §1.2 的字段和一次性约束相符、不冲突；“先记后发”本身是设计缺口，登记为 ISS-384，实现照临时做法。
    - ① 包路径与依赖：P2 各任务文件里写出的 `server/internal/...` 路径和 `world/`、`domain/` 一类简写共 160 余条，对照现有目录，只有这些对不上。`domain/equip`、`domain/warehouse` 不存在，实现放在 `domain/inventory`（B.md 已在 B07、B08 注明）；`domain/mail`、`domain/market`、`domain/trade` 是 P5 才建的包，只在 B17 文字里作为将来的调用方；`server/internal/content/skill/zhenyue/` 要等 F02 才建（现只有 `qingming/`、`wanling/`）；`world/combat/SPECIAL_CASES.md` 不存在（A.md 开头只是规定“确需特例才写”，目前没有特例）。依赖方向的已知不符是 P2-S04 对账行里记的：`domain/reward`、`domain/transport` 导入了 `world/port`。其余路径都在。
    - ② 需求编号：范围一节的 41 个编号（FR、NFR）全部至少出现在一条任务的“依据”行里，没有漏的。
    - ④ 性能阈值（只查存在与变化，未跑任何基准或压测）：

      | 阈值 | 当前值 | 自 P1 起有无变化 |
      |---|---|---|
      | `BenchmarkZoneTick`（200 角色加 60 怪）P99 ≤15 毫秒 | `bench_zone_test.go` 里只报告，不断言；本机约 1.1 毫秒/tick、P99 约 1.7 毫秒（P1 门禁 G04）；开发机实测延后到大版本 | 无变化（P1 之后只有 ISS-366 一次改动，不涉及阈值） |
      | 零分配守卫（`testing.AllocsPerRun`，移动、命中、结算、状态、可见范围、触发等） | 仍是“等于 0”或原值；自 12-02 起只新增断言（触发、效果顺序等），没有放宽的 | 无放宽 |
      | `BenchmarkWalletPost` 单事务 ≤2 毫秒（开发机库） | 基准存在（`persist/walletdb/bench_test.go`），从未在开发机测出数值 | 未测 |
      | `check-bench` 回退门槛 | `Makefile` 里 `BENCH_MAX_SLOWDOWN := 20`，`tools/bench/` 没有基线，一直跳过 | 无变化；DEC-2026-142② 的 30%、5 次取最小与 Makefile 现值不一致，ISS-170 未定。2026-12-29 本机部分已落地：`BENCH_MAX_SLOWDOWN` 改 30、5 次取最小、没有基线时跳过，与 DEC-2026-142② 一致；开发机基线待用户授权 |
      | 机器人 100 人 10 分钟，受理 P95 ≤250 毫秒 | 延后到大版本 | 无变化 |
      | 基准数量 | 67 个 `Benchmark*`，分布在 `world`、`rules`、`persist` | P2 新增 `scene` 下多个（触发、效果顺序、区域视图、地标进入等） |

      结论：阈值没有被调整，也没有按 P1 基线重新核定。总指挥 2026-12-29 裁定：④ 单列，随 ISS-170（按 DEC-2026-142②：门槛 30%、5 次取最小值）另开小任务，不在 S00 做；④ 已转出，不算 S00 未完成。
  - 对账 2026-12-29：找不到 P2-S00 复核完成的提交（只有草稿 fd95e851、2a783c91 与结转转抄 aad68068，`S00-draft-notes.md` 写明“门禁通过后由主持人合入、复核并勾”）；待裁决项多数已在各任务里按 ISS 裁决落地，但没有逐条回写的记录。证据不足，四项都不勾，交主持人确认

- [x] **P2-S01 协议增量：资产侧与世界侧**（M；依赖 P2-S00）
  - 依据：`05_technology/02`§2、§5、§8、§10、§17；`02_requirements/15`§5–§7；`02_requirements/24`§9；`06_data/03`§2 的结果映射；FR-ASSET-001、FR-LOOT-003、NFR-REL-006
  - 实现：
    - [x] `proto/shj/v1/asset.proto`：资产命令的统一请求信封（`request_id`、操作、目标 ID、期望版本、客户端看到的配置哈希）与统一结果（`SUCCESS`、`REJECTED`、`FAILED_RETRYABLE`、`FAILED_FINAL`、`UNKNOWN`）、按 `request_id` 查询结果
    - [x] 资产视图消息：背包与仓库容器、物品实例详情（字段照装备专项§15.1）、堆叠、钱包余额、待处理标记
    - [x] 各命令消息：移动、拆分、合并、整理、锁定与解锁、使用、丢弃、穿戴与卸下、仓库存取、商店购买（带商品版本与期望价格）、误购撤销、出售、回购、传送、领取奖励暂存、接取、放弃与提交任务、对话选择、突破、功法切换、技能装配、设置读写、角色删除与恢复
    - [x] `proto/shj/v1/world.proto` 增量（消息体在 `world_loot.proto`、`world_progress.proto`、`world_combat.proto`）：状态获得、刷新与移除（层数、到期时间、来源）、治疗、护盾变化、地面掉落出现与消失（归属、保护到期时间、总到期时间）、拾取请求、首领阶段切换、归属与贡献提示、读条开始与中断（带原因）、跨图切换、修为与节点变化、任务追踪更新、教学步骤更新
    - [x] 错误码增量与对应文案键清单；每个错误码注明“资产是否变化”
  - 完成标准：`make gen` 两端编译通过；`UNKNOWN` 之外没有“未知但可重发”的结果码（`server/internal/gen/protocontract/p2_contract_test.go` 锁定）

- [x] **P2-S02 配置 Schema 增量**（M；依赖 P2-S00）
  - 依据：`06_data/04`§5.1、§5.3、§6.1–§6.3、§8、§9、§10.1 的 `currencies` 与 `inventory_rules`；`02_requirements/14`§15；`02_requirements/24`§11；`02_requirements/25`§8；NFR-MAINT-002
  - 测试先行：`server/internal/gamedata/schema/p2s02_test.go`（各表错误样例被拒、目标判别联合、地图源 `slow_zones`、审阅过的表字段齐全）与 `server/internal/gamedata/check/p2s02_test.go`（六条跨表规则）
  - 实现：
    - [x] 核对并补齐本阶段要用的表与字段：`effects` 与 `status`（状态字典的分类、叠加、净化级别、递减组、到期与死亡处理）、`manuals`（功法节点被动）**（核对结论：字段已齐，不改，测试锁定）**、`item_templates`（材料、消耗品、任务物，新填）、`loot_profiles` 的归属与地面存续字段（加 `protection_ms_ref`、`after_protection`、`expiry_warning_lead_ms_ref`）、`npcs`（改站位为 `map_id`＋`stand_marker_id`）、`shops`（服务类型与状态清单、误购撤销窗口）、`offers`（版本、限购维度与重置的联动、药品阶）、`transport`（界碑要求、倍率来源、禁止状态与免费情形）、`buyback`（核对：规则不变，回购上限与挤出规则在 `inventory_rules`）、`quests`（类型清单、`repeat`）、`objectives`（十种目标的判别联合）、`reward_bundles`（物品、装备、资格、选择组结构）、对白（`dialogue_refs`）与教学（新表 `tutorial_flows`、`tutorial_steps`）、`inventory_rules`（加回购挤出规则 `buyback_overflow_policy`）、`currencies`（核对：不改）、设置项（`ux/settings`，含自动拾取默认值占位）、新表 `npc/recall_rules`（回城）、`maps` 增量（区域出口 `world/portals`、减速区 `world/hazard_zones`＋地图源 `slow_zones`、地标与界碑 `world/landmarks`、NPC 站位 `npcs.stand_marker_id`）
    - [x] `realm_nodes.unlock_ids` 的取值清单（技能槽、技能、功法试修、终式、容量）：`check_targets.unlock_ids` 七项＋技能 ID，`CFG-X-UNLOCK-IDS` 核对
    - [x] 临时突破入口的开关键，默认只在开发与测试环境为真：新表 `realm/temp_breakthrough`（`enabled=true` 的行只允许 dev、test 环境）
  - 完成标准：`make data-check` 通过（本任务不加正式数据，样例由 Go 测试对 Schema 逐表校验）；各表的错误样例被拒

- [x] **P2-S03 数据库表与迁移编号**（M；依赖 P2-S00）
  - 依据：`05_technology/02`§1.1、§2、§3、§4、§5、§8、§10；`02_requirements/07`§15.1；`02_requirements/15`§5、§15；`02_requirements/10`§13.3；FR-ASSET-001、FR-ASSET-002、NFR-REL-001
  - 测试先行：
    - [x] 约束测试（连开发机 PostgreSQL 临时 schema）：实例写第二个位置、两件占一格、余额为负与并发扣穿、重复分录、重复 `request_id` 结果、重复死亡结算、`is_test` 回填（`server/internal/persist/schema_p2_*_test.go`）
  - 实现：
    - [x] 分配迁移编号并写出表结构草案交 B 线落地：物品实例（位置枚举照技术合同§3 全量建，不只建本阶段用到的）、堆叠批次、容器、钱包、钱包分录、实例事件账本、资产请求（幂等与结果）、击杀结算与掉落审计、地面掉落、修为分录与角色成长、任务实例与目标进度、奖励资格、待领取条目、商店订单与限购计数、回购条目、界碑发现、技能装配与功法、设置、角色生命周期字段
    - [x] `accounts.is_test` 的迁移（P2-B17）排在本阶段所有资产表迁移之前，编号在草案里先分配
    - [x] 写明每张表的唯一约束：实例只有一个当前位置；同一 `business_type + business_id + leg` 的分录唯一；同一 `request_id` 只有一条结果；同一死亡事件只有一条结算
    - [x] 写明哪些列是绝对到期时间戳
  - 完成标准：草案写入 `server/internal/persist/README.md`；数据库层面的约束能独立挡住“实例两个位置”和“余额为负”

- [x] **P2-S04 A 线与 B 线之间的 Go 接口**（M；依赖 P2-S01、P2-S03）
  - 依据：`05_technology/02`§1.1 全节；`AGENTS.md`§4“资产”、§5 依赖方向；FR-ASSET-001、FR-LOOT-003、FR-EQP-002、NFR-REL-002
  - 实现：
    - [x] 资产命令流：客户端命令经网关进入角色所在地图循环；循环做世界态前置检查，给涉及的实例打待处理标记、给涉及的余额记预留，然后通过 `world` 里定义的“提交资产命令”接口交给 B 线异步执行；结果作为一条命令投回循环（对账 2026-12-29：028bdd04 `world/assets.Gate` + `port.AssetKernel`（`asset/commitpool` 实现）；P2-B04 子项全勾）
    - [x] 资产只读视图：`world` 里定义加载与刷新接口（背包、穿戴、钱包、修为与节点、技能装配、界碑发现、进行中任务的摘要），由 B 线实现；换图时目标地图从数据库加载，不接收源地图内存里的视图（对账 2026-12-29：`world/port` 的 `AssetKernel` 视图、`Equipment`、`Growth`、`Loadouts`、`WaystoneReader`、`Quests`，B 线适配在 `cmd/shj-gameserver`；换图从库重读见 P2-A14 `world` 交接测试）
    - [x] 装备属性快照：B 线在穿戴结果里返回穿戴件的生成输入加装配版本号，由世界按 `rules/item` 重算；同一版本重复送达不重复加成（条文 2026-12-29 改，总指挥裁定：原写“带版本号的属性来源列表”，按 `combat-and-items.md` 规则 I1 改为生成输入加版本号；实现 `port.Equipment.Gear`）
    - [x] 击杀结算提交：A 线生成“击杀结算计划”（含掉落计划），B 线在一个事务里提交，幂等键是死亡事件 ID
    - [x] 领域事件：A 线发布击杀资格、交互完成、进入区域、发现地标、机制完成；B 线任务域订阅。击杀类进度随击杀结算事务提交，其他类型各自一个事务，幂等键是根事件 ID 加目标 ID（对账 2026-12-29：`port.QuestEvent`（`RootEventID` 幂等）与 P2-B13、P2-S07e 4de1e449；击杀进度随 `asset/loot` 结算事务提交）
    - [x] 位置类事务：传送与跨图由 B 线在一个事务里提交扣费和角色所在地图与落点，再由 A 线执行交接（对账 2026-12-29：c2d4e8e8 `persist/relocdb` 实现 `port.Relocator`，扣费随 P2-B12）
    - [x] 前置检查清单：每个资产命令需要的世界态条件（距离某类 NPC、不在战斗、未死亡、不在读条）写成一张表，A 线按表实现（对账 2026-12-29：`world/npc/need.go`（命令到 NPC 服务类型的表）+ `npc/shops` 的 `state_requirements`，`scene/npc.go` `assetPrecheck`；cea9d26e、a33970ae）
  - [x] 完成标准：各接口有空实现，`go build ./...` 通过；`asset` 与 `domain` 不导入 `world`（2026-12-29 达成：`domain` 见下一条进展；`asset` 生产代码本来就没有 `world` 导入，`asset/loot`、`asset/lootplan` 里出现的 `internal/world` 只是注释里的文档路径，上一条进展把它们当成导入是误读；`make check-imports` 的 `domain-import`、`asset-import` 两条规则守住，各有夹具测试，真实代码树通过）
  - 对账 2026-12-29：剩“装备属性快照”一项和完成标准未勾。①实现与条文不同：B 线不回“带版本号的属性来源列表”，而是 `port.Equipment.Gear` 回穿戴件的生成输入加装配版本号，由世界按 `rules/item` 重算（同一版本不重复加成）；这是 `combat-and-items.md` 规则 I1 的口径，条文是否改写请主持人定。②完成标准“`domain` 不导入 `world`”现不成立：`domain/reward/reward.go`、`domain/transport/teleport.go` 导入了 `world/port`（`port.CultivationGrantKey`、`port.Relocation`、`port.Error`）
  - 进展 2026-12-29（总指挥裁定）：`domain` 已不导入 `world`（生产代码）：`domain/reward` 的修为行键移到叶子包 `domain/reward/grantkey`（`port.CultivationGrantKey` 改为它的别名常量），`domain/transport` 自己定义 `Mover` 接口（`persist/relocdb.Mover` 实现），导入检查 `make check-imports` 加规则 `domain-import`（`_test.go` 豁免）防回退。`asset` 一侧原本就不导入 `world`（只在注释里写了文档路径），已由 `asset-import` 规则守住，完成标准已勾

- [x] **P2-S05 击杀结算与掉落合同**（M；依赖 P2-S04）
  - 依据：`02_requirements/10`§7、§8、§9、§12、§13.3；`02_requirements/05`§3.3；`02_requirements/07`§15；`05_technology/02`§5；`06_data/03`§5；FR-LOOT-001、FR-LOOT-002、FR-CBT-006
  - 实现：
    - [x] 死亡事件 ID 的生成规则；`RNG_LOOT` 与 `RNG_GEN` 的种子派生沿用 P0 的随机流接口
    - [x] 一次死亡的抽取序号分配表：装备、兽魂、材料、灵石各占固定序号；兽魂序号本阶段占位不生成
    - [x] 击杀结算计划的结构：死亡事件、来源地图与强度节点、归属与贡献快照、每个获得者的灵石与修为、要创建的实例（字段照装备专项§15.1）、掉落审计字段（照怪物专项§13.3）
    - [x] 地面掉落状态机的归属：状态名照技术合同§5.1；状态与到期时间存数据库，计时由地图循环驱动
    - [x] 普通怪产出装备的那次击杀灵石基础值减 1 的规则写进计划生成步骤（主数值表§3 表下说明）
  - 完成标准：合同写入 `server/internal/world/loot/CONTRACT.md`；A、B 两线确认
  - 进展（2026-12-10）：合同、类型、接口与空实现已合入，待 A、B 两线确认后勾任务
  - 对账 2026-12-29（后端协调确认）：合同 776588b4 写在 `server/internal/world/loot/CONTRACT.md`；A 线 P2-A12（结算计划）与 B 线 P2-B06（结算提交与拾取）都按合同实现并已勾，相当于两线确认；`world/loot`、`asset/lootplan` 测试本次离线复跑通过。任务框勾上

- [ ] **P2-S06 GM 接口增量与测试资产标记**（S；依赖 P2-S01、P2-S03）
  - 依据：`docs/tasks/README.md`§7 的 P2 一行；`AGENTS.md`§4“产品红线”末条；`05_technology/02`§14 末段；`06_data/03`§2 的 `source_class`；FR-ASSET-003
  - 实现：
    - [ ] `proto/shj/v1/gm.proto` 增量：发指定模板、品阶、资质、词条的装备；设境界节点；给修为；给灵石；掉落重复抽样；任务跳转
    - [x] GM 发放必须走资产内核的正式命令，来源分类写 `TEST`，实例带测试标记；不得调用击杀结算伪装成自然掉落（对账 2026-12-29：4a70c671 `ASSET_OPERATION_GM_GRANT`、来源 `TEST`、`items.test_marked`；`domain/gmgrant` 离线测试通过（发放事务本身的测试连库，本次未跑））
    - [x] 测试标记的约束：带标记的实例不能卖给 NPC，后续阶段不能进市场、交易和合成（对账 2026-12-29：`domain/shop/sellable.go` 带标记拒卖 `SELL_BLOCK_REASON_TEST_MARKED`（`sellable_test.go`）；市场、交易、合成的判定函数在 `asset/eligibility`（P2-B17 84aa513c））
    - [ ] 账号级测试标记（P2-B17，DEC-2026-151①）：错误码清单加 `TEST_ACCOUNT`；GM 接口增加置位与清除账号 `is_test`（D 线实现）
  - 完成标准：接口空实现可编译；测试标记列在 P2-S03 的实例表草案里
  - 进展（2026-12-08，总指挥排期“先发堆叠、发装备”，供前端给测试角色发物品截背包图）：
    - [x] 发放接口 `GrantTestItems`（GM 调试端口 `POST /shj.v1.GmDebugService/GrantTestItems`，`SHJ_GM_KEY` 鉴权，写 `ops.action.executed`；玩家端口无此路由，404；正式环境与 GM 调试关闭时不装配）
    - [x] 发堆叠：`item/item_templates` 模板 + 数量，按单格上限拆格，可指定首格；任务道具（`container: QUEST`）拒绝；模板 `bound_policy: CHARACTER_ON_ACQUIRE` 或请求 `bound` 时绑定角色
    - [x] 发装备：`item/equipment_templates` 模板 + 品阶（按配置校验），可选物品等级、资质、词条、格子；不给时用 `RNG_GEN` 按生成规则抽，给了按工作台同一路径重建并重跑超预算处理；只存生成输入；品质配置 `natural_source_rule: DROP_ONLY` 的品质（仙品、神品）一律拒绝 `GM_VALUE_OUT_OF_RANGE`（总指挥 2026-12-08 裁决，测试资产同样不能产出）
    - [x] 走资产内核正式命令 `ASSET_OPERATION_GM_GRANT`（仅服务端构造，客户端提交按非法参数拒绝）：一个请求一个事务，`request_id` 幂等，每件写 `CREATED` 台账与 `asset.instance.created`；来源分类 `TEST`，`items.test_marked` 置位；不经击杀结算
    - [x] 只发给 `is_test` 账号的角色，否则 `GM_NOT_TEST_ACCOUNT`（3007，HTTP 403）；背包放不下整单拒绝 `BAG_FULL`，指定格被占或越界 `BAG_SLOT_INVALID`
    - [x] 发放后对在线角色推一次背包视图刷新（`RefreshAssets`），回执 `view_refreshed`
    - [ ] 未做：设境界节点、给修为、给灵石、掉落重复抽样、任务跳转；账号 `is_test` 置位与清除的 GM 接口（D 线）
  - 对账 2026-12-29：剩余两项。`gm.proto` 已有发装备（`GrantTestItems`）与设境界节点（`SetTestRealmNode`，P2-S06b 10b24fa0），给修为、给灵石、掉落重复抽样、任务跳转仍没有；错误码 `TEST_ACCOUNT`（2300）已登记，GM 置位与清除账号 `is_test` 的接口没有

- [x] **P2-S07 协议增量补充：商店、传送目的地、物品对比、教学单项、自动拾取设置**（M；依赖 P2-S01；总指挥 2026-12-02）
  - 依据：`04_ux/02` UI-SHOP-001、UI-MAP-003、UI-EQP 对比一节、UI-SET-001；`02_requirements/15`§6.4；`02_requirements/24`§6.2；DEC-2026-155、157、158、160；P2-S01 交付说明里“本次未覆盖”一节
  - 测试先行：
    - [x] 契约测试：新消息与字段号存在、只增不改、`published.txt` 只追加（`server/internal/gen/protocontract/p2_s07_contract_test.go`）
  - 实现：
    - [x] 商店视图：商品列表（商品版本、价格、限购与已购、重置时间）、回购列表（DEC-2026-155 的先进先出与将被挤掉条数）
    - [x] 传送目的地视图：已发现与未发现、费用、禁止原因（DEC-2026-158⑥，“目的地未发现”优先）
    - [x] 物品对比：服务端给出与已穿戴物品的差值与推荐（客户端不算公式）
    - [x] 教学单项跳过、重看与帮助列表的命令与回执
    - [x] 自动拾取设置的键名（总开关、装备、兽魂、材料、最低品阶；DEC-2026-160①②）
  - 完成标准：`make gen` 两端编译通过；字段一览登记到 `docs/tasks/P2/C.md` 他方请求；不改 `web/` 业务代码

- [x] **P2-S07b 资产视图补充**（S；依赖 P2-S01、P2-S07；总指挥 2026-12-02）
  - 依据：`02_requirements/15`§6.1、§7（背包与仓库容量及扩容来源）；`data/schema/account/inventory_rules.schema.yaml`；`data/schema/item/item_templates.schema.yaml`（`category`，ISS-222）；`05_technology/02`§2、§17（结果查询、响应未知、待处理标记）；DEC-2026-024；前端对 P2-S01、P2-S07 的缺口报告
  - 测试先行：
    - [x] 契约测试：新字段与枚举存在且字段号固定、整份视图的必含容器与种类写在 `AssetViewSync` 注释里、`ASSET_REQUEST_UNKNOWN` 与 `NOT_FOUND` 的关系写在注释里（`server/internal/gen/protocontract/p2_s07b_contract_test.go`）；错误码资产标记与 `published.txt` 只追加仍由已有契约测试覆盖
  - 实现：
    - [x] `StackView` 加品阶 ID 与品类；`ItemInstanceView` 加大类（装备、兽魂）
    - [x] `ContainerView` 加容量来源拆分（基础、境界突破、付费便利）、下一次扩容节点、含付费的总上限
    - [x] `AssetViewSync` 加 `kinds_included`（整份视图替换的种类）与 `pending_cleared`（清除待处理标记）；注释写明整份视图每种类必含的内容
    - [x] `AssetResultQueryReply.error_code`：状态 NOT_FOUND 时为新码 `ASSET_REQUEST_UNKNOWN`（资产：不变），状态仍是唯一分支，不造第二套语义
  - 完成标准：`make gen` 两端编译通过；`published.txt` 用 `-update` 追加；字段一览与前端待办登记到 `docs/tasks/P2/C.md` 他方请求；不改 `web/`（生成物除外）

- [x] **P2-S07c 协议增量：仓库不可存入原因、属性明细视图与商店补充**（S；依赖 P2-S07b；DEC-2026-165）
  - 依据：`04_ux/02` UI-WH-001、UI-WH-002、UI-CHAR-001；`02_requirements/05`§10（属性上限）；ISS-228、ISS-229
  - 测试先行：
    - [x] 契约测试：新字段与消息存在、只增不改、`published.txt` 只追加（`server/internal/gen/protocontract/p2_s07c_contract_test.go`）
  - 实现：
    - [x] 资产视图里每个实例或堆叠带“不可存入原因”枚举（穿戴中、托管、任务占用、风险锁定、冻结、角色绑定不能进账号仓库），按目标仓库区分
    - [x] 属性明细视图：每项当前值、上限、来源拆分（基础、装备、功法、兽魂、境界等），本人请求与变化时下发
    - [x] 商店补充（ISS-240–243）：回购条目的阻止原因与“列表将满”标记；限购周期字段（日、周、永久等）；商品的购买后去向（背包、奖励暂存等）；货币字段可表达多币种（P2 只有灵石时注释写明，未知币种客户端显示“暂不支持”）
    - [x] 明确并用契约测试锁定：任何终态结果（含不带视图的 REJECTED、FAILED_FINAL）都清除对应待处理标记（ISS-244）
  - 完成标准：`make gen` 两端编译通过；字段一览登记到 `docs/tasks/P2/C.md` 他方请求；不改 `web/` 业务代码

- [x] **P2-S07d 协议增量：非技能伤害区域的只读地面预警与实体词缀字段**（S；依赖 P2-A10；总指挥 2026-12-25，ISS-332①⑤；排在 P2-A11 之前，A11 的首领机制也用它）
  - 依据：AGENTS.md §4 红线“重型神通必须有前摇和可见预警”的可见预警原则；`02_requirements/10`§6、§7（异种词缀）；ISS-332
  - 测试先行：
    - [x] 契约测试：新消息与字段存在、只增不改、`published.txt` 只追加
    - [x] 回响的额外一击、裂隙的死亡区域：生效前先向可见范围内的客户端发只读地面预警（形状、位置、生效时刻，绝对时间戳），预警时长取配置；没发预警的非技能伤害区域不得生效（服务端测试锁住）
    - [x] 实体快照与可见范围进入时带怪物的异种词缀（词缀 ID 与名称文案键），没有词缀为空
  - 实现：
    - [x] 只读地面预警事件（世界状态类，只下发不接收），以后所有“非技能来源的伤害区域”统一走它
    - [x] 实体视图只增词缀字段；同屏视觉标签规则设计未写，本任务只给词缀名，标签规则登 ISS 等设计
  - 完成标准：`make gen` 两端编译通过；字段一览登记到 `docs/tasks/P2/C.md` 他方请求
  - 完成（2026-12-25）：`WorldEvent.ground_warning = 29`（`GroundWarning`：warning_id、shape（复用 WarningShape，资源键在 cue_id）、source_entity_id、reason（AFFIX_ECHO、AFFIX_RIFT、MECHANIC）、starts_at_unix_ms、lands_at_unix_ms）；`EntityAppearance.affix_id = 20`、`affix_name_key = 21`。服务端所有区域都经 `scene.startArea`：没有施法帧、没有书里技能的伤害区域必须带 `GroundWarning`（Reason 非空、Lead > 0），否则 `ErrUnwarnedArea`；带预警的区域第一跳正好落在 lands_at。预警时长取 `monster/variant_affixes`（回响 warning_ms 600、裂地 delay_ms 1000），名称键取已有 name_key。字段一览见 `P2/C.md` 他方请求；同屏视觉标签规则登 ISS-334

- [ ] **P2-S07e 任务世界事件源：交互、普通地标发现、躲开重击、节点门槛、交付对白与目标提示**（M；依赖 P2-D07、P2-S07d；总指挥 2026-12-25 批准，ISS-333①–⑤、ISS-329；排在 P2-A11 之前）
  - 依据：`02_requirements/14`§7、§8.1、§15；`02_requirements/25`§3 MQ101–MQ106；`03_content/09`§1、§2；ISS-329、ISS-333
  - 测试先行：
    - [x] 交互：上行交互请求（只增协议，带 request_id）；世界交互点按地图数据启用，距离与条件由服务端判定；成功即向任务域报 INTERACT 事实；超距、未启用、条件不满足回错误码
    - [x] 普通地标：进入地标半径即记发现并报 VISIT 事实（不只路标石）；重复进入不重复计
    - [x] 躲开重击（ISS-329）：heavy 技能起手时目标站在预警范围内、结算时已离开，向该玩家报 `mech_heavy_hit_dodged` 机制事实；起手时不在范围内或结算时仍在范围内都不算
    - [x] 节点门槛：任务带所需节点时接取校验，不足回错误码，资产不变
    - [x] 交付对白与目标提示：任务的 `submit_dialogue_id`、目标的 `hint_key` 经现有任务视图下发（只增字段）
    - [x] 端到端：新角色从出生走完 MQ101–MQ106（服务端集成测试，用机器人或场景夹具）
  - 实现：
    - [x] w01 六个交互点启用（坐标按 ISS-333⑧ 总指挥裁定：剧情位置附近、离路线 3–8 m、不压刷怪带中心）
    - [x] MQ103 击杀数 6、MQ105 击杀数 1（ISS-333 临时口径）
  - 完成标准：测试通过；后端用新号在开发机走完第一章冒烟，前端同时验 B15 客户端与对白，一起报总指挥
  - 对账 2026-12-29：代码与测试已完成（子项全勾，4de1e449；交互、地标、躲重击、节点门槛相关的 `world`、`scene`、`domain/quest` 离线测试本次复跑通过），只差开发机第一章冒烟；端到端的 `cmd/shj-gameserver` `TestP2S07eChapterOneOnDevStores` 是连库测试，开发机库停，本次跳过
  - 合入说明（2026-12-25，a/P2-S07e）：测试与实现已完成，开发机冒烟待部署后由后端走一遍，走完再勾任务。协议只增：上行 `Envelope.interact_request = 116`（`InteractRequest.marker_id`，WORLD_COMMAND）、下行 `interact_receipt = 209`（`InteractReceipt{marker_id, accepted, error_code}`）；错误码 `WORLD_INTERACT_OUT_OF_RANGE` 1063、`WORLD_INTERACT_DISABLED` 1064、`WORLD_INTERACT_CONDITION_UNMET` 1065、`QUEST_NODE_INSUFFICIENT` 2208；`QuestObjective.hint_key = 9`、`NpcQuestEntry.required_node = 6`，可交付条目的 `NpcQuestEntry.dialogue` 带交付对白。迁移 00048 `landmark_discoveries.waystone`（普通地标发现与界碑分开，见 `persist/README.md`§8.14）。w01 六个交互点启用、五个移位，断尾石启用，烘焙哈希 e05c7052…→76eb2e5d…，navmesh 不变。E01 加 `feel.hit_heavy`（ISS-335）。

- [ ] **P2-S06b GM 调试命令：为测试账号设置境界节点**（S；依赖 P2-S06、P2-B17、P2-S07e；总指挥 2026-12-25）
  - 依据：P2-S07e 合入说明（第一章节点门槛 1,1,2,2,3,4，开发机冒烟无法调境界）；DEC-2026-151①（测试账号）；`gmapi/README.md` 现有 GM 鉴权
  - 测试先行：
    - [x] 只认 `is_test` 账号的角色，非测试账号一律拒绝（错误码），状态不变
    - [x] 走正式的状态命令，带 request_id 幂等：同 request_id 重发返回原结果，不同内容回 REQUEST_ID_REUSED
    - [x] 写审计日志：调用者、时刻、角色、节点从几到几
    - [x] 不发任何资产：不补突破奖励、不改钱包与背包、不写资产账本
    - [x] 鉴权照现有 GM 接口，口令不进代码与配置
  - 完成标准：测试通过；后端用测试新号在开发机走完第一章冒烟
  - 对账 2026-12-29：代码与测试已完成（子项全勾，10b24fa0；`gmapi` 离线测试本次复跑通过），只差开发机第一章冒烟；`TestP2S06bChapterGatesOpenWithTheGMRealmNode` 是连库测试，本次跳过
  - 合入说明（2026-12-25，s/P2-S06b）：测试已通过，开发机冒烟待部署后由后端走一遍。GM 调试接口 `POST /shj.v1.GmDebugService/SetTestRealmNode`（`{"characterId","requestId","node"}`，鉴权同其他 GM 命令），用法见 `server/internal/gmapi/README.md`。协议只增：`GmDebugService.SetTestRealmNode`、`SetTestRealmNodeRequest{character_id, request_id, node}`、`SetTestRealmNodeResponse{result, from_node, to_node, progress_refreshed}`、服务端内部载荷 `GmRealmNodeSet{node, operator}`、`AssetOperation.ASSET_OPERATION_GM_SET_REALM_NODE = 35`。资产命令在 `domain/realm`（角色锁、一个事务；节点设为目标、节点内修为清零；允许降低；节点范围取 `realm/realm_nodes`）。迁移 00049 `gm_realm_node_sets` 审计表（只追加）并放宽两张请求结果表的 operation 取值（`persist/README.md`§8.16）。在线角色经 `world.Service.RefreshProgress` 立即收到新节点，离线角色下次进入按新节点。

- [x] **P2-S07f 协议增量：本人战斗状态与脱战时刻；任务目标的交互点与目标位置**（S；依赖 P2-S01；总指挥 2026-12-25，教学第 3 步“先脱战再穿戴”要求玩家看得到何时脱战）
  - 依据：P2-B15 第 3 步（战斗中不能换装，`pk/scene_rules` equip_change_in_combat）；总指挥 2026-12-25 选 A 并要求 HUD 显示战斗中与脱战倒计时
  - 测试先行：
    - [x] 契约测试：新消息与字段存在、只增不改、`published.txt` 只追加
    - [x] 进入战斗时向本人发一次私有事件（in_combat=true，带脱战时刻，绝对时间戳）；脱战时发一次（in_combat=false）
    - [x] 脱战时刻因再次受击或出手而推后时再发，按配置的节流阈值（推后不足阈值不发）；节流阈值取配置
    - [x] `SelfState` 带脱战时刻，重连快照能接着倒计时
    - [x] 世界循环热路径不分配内存（基准）
    - [x] 任务目标补充（前端 2026-12-25，P2-S07e 遗漏）：`QuestObjective` 带所等交互点的标记 ID（非交互目标为空）；`target_map_id`、`target_position` 由服务端填写（交互目标填标记位置，击杀目标填刷怪带中心，没有位置的留空）
    - [x] NPC 菜单列出进行中的对话选择（总指挥 2026-12-25 追加，P2-S07e 遗漏）：进行中任务有未完成的 CHOICE 目标、其对白说话 NPC 是本 NPC 时，以 `QUEST_STATE_ACTIVE` 列出并带该对白与选项；DialogueChoose 提交后改以 COMPLETABLE 列出
  - 完成标准：`make gen` 两端编译通过；字段一览登记到 `docs/tasks/P2/C.md` 他方请求
  - 合入说明（2026-12-25，a/P2-S07f）：协议只增：`WorldEvent.self_combat_state = 30`（`SelfCombatState{in_combat 1, leaves_combat_at_unix_ms 2}`，私有事件，随 WorldTickUpdate.events）、`SelfState.leaves_combat_at_unix_ms = 36`（`in_combat = 25` 现在由服务端填）、`QuestObjective.interact_marker_id = 10`；`target_map_id`、`target_position` 在绑定任务配置时按地图数据解析一次（交互点、地标标记、刷怪池中心，规则见 `world_progress.proto` 注释）；`NpcQuestEntry` 新增 ACTIVE 条目（枚举不变）。重发节流阈值 `COMBAT-COMBAT-RULES-V1/out_of_combat_ms.resend_threshold` = 1000 ms（占位，ISS-336），`combat_rules.out_of_combat_ms.resend_threshold_ref`（schema 可选字段）。

- [x] **P2-S07g 状态效果下发：效果挂上、刷新与移除，快照效果列表，状态分类**（M；依赖 P2-S01、P2-A11；前端 P2-C15 请求，2026-12-26）
  - 依据：`world_combat.proto` 已有 `EffectState`、`EffectApplied`、`EffectRemoved`，`SelfState.effects`（23）、`EntityAppearance.effects`（13）；`02_requirements/05`§7.0.1 状态字典；`06_data/04`§5.8 status.category
  - 现状：服务端从未填写这些消息与字段（只在战斗事件流和埋点里有），客户端看不到任何增益、减益、控制、护盾
  - 测试先行：
    - [x] 契约测试：`EffectState` 只增状态分类字段（枚举取 status.category 全集，含 STAT_DEBUFF），`published.txt` 只追加
    - [x] 效果挂上、叠层、刷新时长时，向目标及其可见者发 `EffectApplied`（change 区分新获得、刷新、叠层）；移除（到期、净化、驱散、死亡）发 `EffectRemoved`
    - [x] 本人快照 `SelfState.effects`、可见实体 `EntityAppearance.effects` 带当前效果；进入视野时带上
    - [x] 绝对到期时间戳、总时长、护盾剩余量正确；无时限为 0
    - [x] 下发节流（总指挥 2026-12-26）：只在挂上、叠层变化、刷新到期时间、移除时发；DOT 每跳不单独发
    - [x] 首领阶段（前端 P2-C15 请求）：`EntityAppearance` 只增 `phase_thresholds_bps`（repeated，取 `boss_phase.enter_hp_bps`）与 `phase_index`（当前阶段，从 1 起），进视野即带；无阶段的怪物为空与 0
    - [x] 世界循环热路径不为每 tick 分配（基准）
  - 完成标准：`make gen` 两端编译通过；字段一览登记到 `docs/tasks/P2/C.md` 他方请求

- [x] **P2-S07h 地图视图与界碑可见实体**（S；依赖 P2-S01、P2-A15；排在 P2-A09 之后；总指挥 2026-12-26 裁定进 P2，proto 只增）
  - 依据：`04_ux/02` UI-MAP-001、UI-MAP-002；`02_requirements/24`§6（界碑与传送）；P2-A15（界碑发现已完成）、P2-S07 `TeleportDestinationsView`
  - 现状：界碑不是可见实体，客户端世界里画不出；没有地图视图消息，世界地图与小地图的界碑、任务目标只能空着（前端 P2-C10、C.md 地图窗口两行）
  - 测试先行：
    - [x] 契约测试：新增实体种类“界碑”（或复用交互物实体加类型）与地图视图消息（已发现区域、已到达营地、已激活界碑、区域地点、当前任务目标标记），`published.txt` 只追加
    - [x] 界碑进入视野时下发，带是否已激活（对本人）；激活后本人收到更新
    - [x] 地图视图只给本人已发现、已到达、已激活的内容；未发现区域只给“未知”占位；进入世界与激活、发现、任务变化时更新
  - 完成标准：`make gen` 两端编译通过；字段一览登记到 `docs/tasks/P2/C.md` 他方请求
  - 实现（2026-12-27）：`EntityKind.WAYSTONE = 6`，`EntityAppearance.landmark_id 26`、`landmark_name_key 27`、`waystone_active 28`（按观察者）；新文件 `world_map.proto`（`MapView`、`MapRegionView`、`MapWaystone`、`MapSite`/`MapSiteKind`、`MapQuestMark`），`WorldSnapshot.map_view = 15`、`WorldEvent.map_view = 37`。世界：场景把 is_waystone 的地标放成不可攻击的实体；进世界前经 `port.WaystoneReader`（cmd 适配 `landmarkdb.Activated`）读已激活界碑进装配，激活事务提交后回循环（`Scene.WaystoneActivated`）重发该界碑外观给本人（`Syncer.Reshow`）并发地图视图；任务追踪变化同一 tick 发地图视图。纯函数 `world/mapview` 组视图。“已到达营地”按 24§6.1 取该区域已激活的界碑（同一事实）；风险、关闭、容量没有按地图或区域的配置与数据，本合同不带（见 C.md 他方请求）。字段一览见 `C.md` 他方请求
- [x] **P2-S07i 物品获得时间（客户端判断“新获得”）**（S；依赖 P2-S01；总指挥 2026-12-26：做轻，不做服务端已读状态）
  - 依据：P2-C02“新获得”角标；总指挥 2026-12-26 裁定
  - 测试先行：
    - [x] 契约测试：`ItemInstanceView` 只增获得时间（Unix 毫秒，实例进入本角色名下的时刻），`published.txt` 只追加
    - [x] 掉落拾取、任务奖励、购买、交易与邮件领取等进入背包的路径都写获得时间；同一实例在本人仓库、背包间移动不改；换所有者时更新
  - 说明：“新”由客户端判断（获得时间晚于本机记录的上次打开背包时间），跨设备不一致可接受
  - 完成标准：`make gen` 两端编译通过；前端接角标
  - 实现（2026-12-29）：`ItemInstanceView.acquired_at_unix_ms = 34`（契约测试 `p2_s07i_contract_test.go`）。迁移 00054 给 `items` 加 `acquired_at timestamptz NULL`，与位置、所有者在同一条 UPDATE、同一个资产事务里写，时间取命令时钟（执行器的 platform 时钟）。规则在 `asset/instance.AcquiredAfter`：进入本人持有（背包、穿戴、角色仓库、账号仓库）时，若来自持有之外（新建、地面、托管、待领取、宗门仓库）或另一个角色，记为当前时刻；持有内移动与移出持有不变。覆盖的路径全部经 `instance` 原语：新建进背包（商店购买、任务奖励落地、出生装、GM 测试发放、使用退款）、拾取（地面 → 背包，含并入已有堆叠）、待领取领取（含教学武器）、回购（回购托管 → 背包）、商店与退款的并入（MergeIn）；邮件、交易、市场、炼器产出等后续阶段的边经同一规则自动覆盖（规则表测试）。账号仓库算本账号的持有，同一账号的角色之间经账号仓库转手不算新获得（总指挥 2026-12-29 裁定）。从别的角色那里经交易、邮件、市场得到的物品都算新获得（总指挥 2026-12-29）：P2 还没有这几条位置迁移的边，由规则表 `TestAcquiredAfterRule` 逐行断言（对方背包、穿戴、角色仓库与交易托管 → 本人为交易；邮件托管与附件待领取 → 本人为邮件；市场托管与购买待领取 → 本人为市场）。旧行回填为空（视图 0＝未知、不算新），理由见迁移注释。测试：`instance/acquired_test.go`（离线）、`assetview/acquired_test.go`（离线）、`itemdb/acquired_db_test.go`（要开发机数据库）。字段登记到 `C.md` 他方请求

- [x] **P2-S07j 控制被抵抗事件 ControlResisted**（S；依赖 P2-S07g；排在 P2-A09 之前；总指挥 2026-12-26，前端霸体“免控”飘字用）
  - 依据：`02_requirements/05`§7.1（霸体、递减免疫、击退窗口）；`rules/combat/control.go` `ApplyControl` 已返回原因 SUPER_ARMOR、DR_IMMUNE、KNOCKBACK_WINDOW
  - 测试先行：
    - [x] 契约测试：只增事件 `ControlResisted {target_entity_id, source_entity_id, effect_id, reason}`，reason 枚举 SUPER_ARMOR / DR_IMMUNE / KNOCKBACK_WINDOW，`published.txt` 只追加
    - [x] 控制被抵抗的那一下发一次，发给目标与可见者；没被抵抗不发；热路径不为每 tick 分配
  - 完成标准：`make gen` 两端编译通过；字段登记到 `docs/tasks/P2/C.md` 他方请求，通知前端接“免控”飘字
  - 实现：与前端约定把 `effect_id` 换成 `status_id` 加 `category`（StatusCategory），`WorldEvent.control_resisted = 33`，`ControlResistReason` 带 UNSPECIFIED 0；字段一览见 `C.md` 他方请求

## 阶段门禁

- [ ] **P2-G01 全量检查**
  - `make check` 通过；`rules`、`asset`、`domain` 三类包行覆盖率不低于 80%；全部测试带 `-race`。
  - `make data-check` 通过：CFG-CHK-001、CFG-CHK-002、CFG-CHK-006、CFG-CHK-020 仍然通过；CFG-CHK-010、CFG-CHK-015、CFG-CHK-022 从“该域尚无数据”变为对本阶段数据通过；CFG-CHK-008、CFG-CHK-009、CFG-CHK-011 对本阶段已录入范围通过。
  - 客户端：vitest 通过；每个系统面板分包 gzip 后不超过 40 KB；首屏与世界模块仍在预算内。

- [ ] **P2-G02 部署到开发机**
  - 迁移从 P1 的库前向执行成功；P1 已有的账号与角色仍能登录，并在首次进入时补建容器与钱包。
  - `make deploy` 完成，冒烟脚本通过；三张地图各有一个循环在运行。

- [ ] **P2-G03 验收用例逐条对上**
  - 核心旅程：CORE-001、CORE-002、CORE-003、CORE-004、CORE-009。
  - 资产：ITEM-001、ITEM-013；BASE-B01、BASE-B02、BASE-B04、BASE-B05（本阶段已有的消耗入口：出售、丢弃）、BASE-B06（角色仓库与账号仓库两条路径）、BASE-B12（炼气到筑基这一次）。
  - 事务：TX-001、TX-009、TX-013、TX-014、TX-016、TX-017。
  - 商店与传送：NS-01、NS-02、NS-05、NS-06、NS-07、NS-08、NS-09、NS-12、NS-13（涉及昆仑的用测试配置夹具）。NS-03、NS-11 依赖红名与玩家对战，留到 P4；NS-04、NS-10 依赖炼器，留到 P3。
  - 战斗：TC-CC-001、TC-DOT-001、TC-ORDER-001、TC-TRIG-001、TC-RNG-001、TC-HEAL-001、TC-LS-001、TC-REC-001、TC-SHIELD-001 在运行时路径上通过；CBT-B10 中“派生触发不超上限”“表现事件不改变掉落结果”两项通过。
    - [ ] 回春 PVP 群体治疗超时（P1 门禁矩阵 3 格）：在运行时路径上复测，不再超时（ISS-382，总指挥 2026-12-29 裁定补入；随 P2-F03 回春落地）
  - 任务：QUEST-B02 中 MQ106 的部分。
  - 频率限制：SEC-005 中“拾取”“背包、仓库、穿戴”两类。
  - 追踪矩阵里目前没有编号用例的条目（FR-ART-001、FR-ART-002、FR-BOSS-002 的尾刀与蹭取、FR-LOOT-002 的拾取超时与归属变化、FR-REALM-001 的节点修为与解锁、FR-QUEST-001 的状态机与放弃重接、FR-TELE-001 的回城读条、FR-BAG-001 的排序拆分、FR-WH-001 的容量与并发）：以各线任务“测试先行”写明的行为测试为准，门禁时列出测试名清单。

- [ ] **P2-G04 资产对账与掉落核对**
  - 100 个机器人（P2-D11）连续刷怪、拾取、买卖、存取 2 小时后，资产对账报告（P2-D12）零差异：实例位置唯一、钱包余额等于分录累计且不为负、每个实例都能追到合法来源、堆叠数量守恒。
  - 掉落抽样核对工具（P2-D10）：线上实际掉落的装备次数、品阶、部位、资质档分布与 P0 蒙特卡洛基线在 99% 置信区间内一致；每个品阶池权重合计 100%。
  - 同一死亡事件重放 100 次只有一份结果、一次入账（`02_requirements/10`§13.2）。
  - 故障注入：在资产事务提交前、提交后回执前分别杀掉地图循环所在进程，重启后无半边资产（TX-016、TX-017）。

- [ ] **P2-G05 旅程与试玩**
  - 四个门派各建一个新角色，按“试玩清单”走到筑基初期；其中至少一个不使用 GM 给修为，由机器人按正常刷怪走完炼气四个节点，记录每个节点的到达时间并与成长专项的标准小时对照。
  - `make e2e` 通过 P2 的 Playwright 脚本（P2-C16）。
  - 强制教学实测中位时长不超过 3 分钟（`02_requirements/14`§16 第 8 条）。

- [ ] **P2-G06 性能回归**
  - 世界循环基准：200 名角色加 60 只怪，各带状态与持续效果时，单次循环 P99 相对 P1 基线回退不超过 20%。
  - 背包与商店等资产命令 P95 不超过 500 毫秒（NFR-LAT-001）。
  - 一张地图 200 件地面掉落同时存在时可见范围与同步耗时仍在预算内。

## 试玩清单

在开发机部署的版本上，用两台设备（甲、乙）走一遍。Playwright 脚本 P2-C16 覆盖同样的步骤；需要加速的地方用 GM 试验场。

1. 甲注册新账号，创建一个丹修角色并进入世界。应进入强制教学：屏幕上只有键鼠操作提示（WASD 移动、左键点地或点怪、数字键放技能）和目标光圈，走到界碑 3 米内后进入下一步。
2. 甲按提示锁定并击败教学狐灵。地上出现一件绑定的门派武器；甲拾取后背包自动打开并出现对比面板，点“穿戴”后角色面板的攻击上升，上升量与对比面板预告的一致。
3. 甲按提示用核心技能击败第二只怪，再与陆沉舟对话。MQ101 完成，获得修为和灵石；整个教学不超过 3 分钟。
4. 甲接取 MQ102，调查三处狐火痕迹后回报。获得修为、灵石和两份绑定的归血散，背包里能看到。
5. 甲在草谷刷怪。每只怪死后修为和灵石增加；偶尔有装备或材料掉在地上，掉落物旁显示归属保护倒计时。
6. 乙走过来点甲的掉落。保护期内乙被提示“归属保护中”；保护到期后甲、乙同时点同一件掉落，只有一人得到，另一人看到“已被拾取”。
7. 甲打开一件装备的详情。应看到品阶（颜色加边框纹样加文字）、资质档、词条及数值、来源怪物与地图、绑定状态，以及与身上同部位装备的逐项差值。
8. 甲把背包塞满后走到一件属于自己的掉落旁。提示“背包已满”，掉落留在地上并继续倒计时，没有消失。
9. 甲修为到达阈值。弹出“炼气中期”，面板属性上升，第二个技能槽和第二个核心技能解锁。
10. 甲找顾长林买归血散。商店页显示价格、持有灵石、限购剩余、购买后绑定；甲快速连点购买按钮，只扣一次灵石、只到一份货。使用后生命在数秒内逐步恢复，药品进入共享冷却。
11. 甲把一件凡品装备卖给程掌柜，得到灵石；打开回购页原价买回，装备的词条和资质与卖出前完全相同；再把它存进角色仓库。
12. 用 GM 把甲设到炼气后期。第三个技能槽和两条功法的浅层技能解锁；甲在营地里切到另一条功法（第一次免费）并装配技能。走出营地进入战斗后再切换，被提示“战斗中不能切换”。
13. 甲去打精英青丘妖卫。妖卫抬手时地面出现扇形预警，甲侧移躲开；故意吃一次，被眩晕。妖卫死后 MQ105 的两个目标（击败、躲避一次重击）都完成。
14. 甲、乙一起打九尾狐王。生命到 70% 和 35% 时各有一次阶段提示和新技能；乙只在最后补一下。结算时甲获得稀有共享池资格，乙因贡献不足没有，两人各自看到原因。
15. 甲在野外点“回城”。出现读条，走动一步读条中断并提示原因；站着读完后回到青丘驿。
16. 甲从青丘驿西北驿路口走进山海城。城里技能键全部禁用并提示“安全区”。甲在驿站传送台选“传送黑水泽（落点泽畔寨）”，显示“未发现：先徒步到达这个营地并激活界碑”，灵石没有减少。
17. 甲回青丘，经东侧区域出口步行进入黑水泽，走到泽畔寨激活界碑；回山海城再传送黑水泽（落点泽畔寨），确认框显示费用 71 灵石，确认后扣费并到达。在深泽区移动明显变慢；被玄蛇统领的毒域罩住时持续掉血，走出范围后停止。
18. 用 GM 把甲的修为加到炼气圆满。境界页出现“突破”入口（标注为本阶段临时入口）；突破后变为筑基初期，背包多 10 格、角色仓库多 20 格，两条功法的终式解锁。
19. 甲断网 5 秒后恢复。背包、装备、灵石、修为、任务进度与断线前一致，没有任何物品显示为 0 或重复。
20. 甲退到角色选择页再建一个角色，创建后出现“一键跳过教学”；跳过后背包里有与教学等同的绑定基础装备，没有额外资源。甲再删除这个角色（需输入角色名），角色卡显示 7 日回收期倒计时；点“恢复”后角色回到原槽位。最后甲在设置里打开“选中后自动普攻”，换一台设备登录，这项设置仍是打开的。

## 合同变更

| 日期 | 变更 | 原因 | 影响任务 |
|---|---|---|---|
| 2026-12-02（草稿，P1 门禁后合入） | 新增 P2-B17 账号级测试标记（`accounts.is_test` 迁移、`IsTestAccount`、原因码 `TEST_ACCOUNT`），排在所有资产流转功能之前；P2-B01、P2-B02 加依赖；P2-S03、P2-S06 各加一条；P5-B02、B03、B04、B07、B12 补依赖与拒绝测试 | DEC-2026-151①：市场、交易、邮件对测试账号一律拒绝 | P2-B01、P2-B02、P2-B17、P2-S03、P2-S06；P5-B02、P5-B03、P5-B04、P5-B07、P5-B12 |
| 2026-12-02 | P2-S01 协议增量落地：新文件 `asset.proto`、`asset_commands.proto`、`asset_types.proto`、`world_loot.proto`、`world_progress.proto`；`world.proto`、`world_combat.proto`、`common.proto`（信封 108–110、204、1000–1002、1100–1102，负载分类 PICKUP、ASSET_COMMAND、ASSET_STATE，协议版本 P2）、`common_types.proto`（`RewardGrant`）、`account.proto`（删除与恢复五个接口）追加；错误码追加 66 个，每个码注明“资产：不变/已变/未知”。DEC-2026-160 掉落项：`GroundDrop` 带归属（实体或队伍）、高价值、风险魂标记与可选的到期强提示提前量，`PickupRequest.drop_ids` 支持一个 request_id 全取、逐件结果 `AssetCommandResult.pickups`，`LOOT_EXPIRED` 与 `LOOT_ALREADY_PICKED` 区分。客户端 `web/src/i18n/errors.ts` 改为按错误码名得出文案键，避免登录前 session 分包随错误码增长超预算。一并带上前端五项合同待办（ISS-189 `TutorialStep.hud_elements`、ISS-192 `RewardGrant{name_key,amount,bound}`、ISS-195 `TutorialWorldMarker.position` 毫米与 `TutorialHudHighlight` 屏幕偏移、ISS-197 `RecallStart`/`RecallCancel` 与读条事件、ISS-209 `ReverifyIdentity` 与 `DeleteCharacterRequest.reverify_token`）、ISS-179 `EntityFlag.RETURNING`、P2-B17 `TEST_ACCOUNT`/`TEST_ASSET`。角色生命周期单独成 `ListCharacterLifecycles` 接口，不加在 P1 的 `CharacterSummary` 上（避免改动已发布、有手写编解码的账号消息）；`AssetCommand` 带 `request_id` 并要求与信封一致 | P2-S01；DEC-2026-151①、155、156、157、158、159、160；ISS-179、ISS-214–218 | P2-S04、P2-S06；A、B、C 线全部资产、掉落、成长、任务、教学、回城、删除角色任务；字段一览见 `C.md` 他方请求 |
| 2026-12-02 | P2-S07 协议增量补充落地（只增不改，不加错误码）：新文件 `asset_views.proto`（归 B）：商店视图 `ShopViewRequest`/`ShopView`（商品 `ShopOffer`、回购 `BuybackView` 加条目详情、5 分钟内可撤销购买 `ShopPurchaseRecord`）、出售预览 `ShopSellPreviewRequest`/`ShopSellPreview`（逐件单价与阻止原因、合计、回购将被挤掉条数，DEC-2026-155）、传送目的地 `TeleportDestinationsRequest`/`TeleportDestinationsView`（发现、费用、禁止原因按“未发现优先”合并，DEC-2026-158⑥）、物品对比 `ItemCompareRequest`/`ItemCompareReply`（每个穿戴位的属性差值与推荐 `CompareVerdict`，服务端算）、自动拾取设置键名枚举 `AutoPickupSettingKey`（走 `SettingsWrite`，DEC-2026-160①②）。`world_progress.proto` 追加教学单项跳过 `TutorialSkipItem`、重看 `TutorialReplay`、帮助列表 `TutorialHelpRequest`/`TutorialHelpList` 与回执 `TutorialCommandReceipt`（不发放物品，不走资产信封）。`Envelope` 追加 111–113、205–206、1003–1006、1103–1106；`published.txt` 追加 | P2-S07；总指挥 2026-12-02；P2-S01 交付说明“本次未覆盖”一节 | P2-C07、P2-C02、P2-C09、P2-C10、P2-C13；A、B 线对应服务任务；字段一览见 `C.md` 他方请求 |
| 2026-12-02 | P2-S07b 资产视图补充落地（只增不改）：`StackView.quality_id/category`（`StackCategory` 对齐 `item_templates.category`）、`ItemInstanceView.item_class`（`ItemClass`）、`ContainerView.capacity_sources/next_expansion/capacity_limit`（来源取 `inventory_rules`：基础、突破、付费）、`AssetViewSync.kinds_included/pending_cleared`（整份视图必含的容器与种类写进注释；pending 只加不删，清除走 `pending_cleared`）、`AssetResultQueryReply.error_code` 与新错误码 `ASSET_REQUEST_UNKNOWN`（2110，资产：不变；状态 `NOT_FOUND` 仍是唯一状态分支，码只供文案，二者当且仅当同时出现）。`published.txt` 追加，账号金样例随错误码枚举更新 | 前端对 P2-S01、S07 的缺口报告；总指挥 2026-12-02 | P2-C01、P2-C04、P2-C07；P2-B01、P2-B02、P2-B05（填这些字段）；新错误码文案键见 `C.md` 他方请求 |
| 2026-12-02 | P2-S03 落地：表结构草案与迁移编号写入 `server/internal/persist/README.md`§8（00007–00031）。关键约束由本任务直接落迁移：00007 `accounts.is_test`（代 P2-B17，排在全部资产表之前）、00008 `asset_requests`（主键 `(character_id, request_id, sub_key)`，拾取逐件一条；只存 `SUCCESS`/`REJECTED`/`FAILED_FINAL`）、00009 `containers`、00010 `items`（实例与堆叠批次共表，位置只在这一行；CHECK 与组合外键挡住“两个位置”“别人的容器”“一格两件”；`test_marked` 由来源分类生成）、00011 `wallets`（`balance >= 0`）、00012 `wallet_entries`（`(business_type, business_id, leg)` 唯一，只追加）、00013 `kill_settlements`（`death_event_id` 主键，只追加）。其余 18 张表为草案，由 B 线按编号落地；编号按依赖排，先合入者取下一个空号并顺延 | P2-S03；`05_technology/02`§2–§5；`request_id` 作用域取角色（不同角色同名互不影响） | P2-B01、B02、B03、B06、B09–B17；P2-A09（技能装配表由 B 线代建）；P2-S06（测试标记列） |
| 2026-12-02 | P2-S02 配置 Schema 增量落地（不加正式数据）：新表 `item/item_templates`（填骨架）、`npc/recall_rules`、`quest/tutorial_flows`、`quest/tutorial_steps`、`realm/temp_breakthrough`、`world/landmarks`、`world/hazard_zones`，`world/portals`、`quest/objectives`、`quest/dialogue_refs`、`ux/settings` 由骨架填成；`npcs`（站位改 `map_id`＋`stand_marker_id`，删 `position`）、`shops`（`type`、`state_requirements` 改封闭清单，SHOP 必带 `purchase_undo_window_ms_ref`）、`offers`（加 `offer_version`、`limit_scope`、`buyback_eligible`，`binding`、`reset` 改枚举，限购与重置联动）、`transport`（加 `requires_landmark_id`、`r_source`、`fee_waived_for`，`spawn_id` 改点位 ID）、`quests`（`type` 改枚举、加 `repeat`）、`reward_bundles`（`item_grants`、`choice_groups` 定结构，加 `equipment_grants`、`entitlements`）、`inventory_rules`（加必填 `buyback_overflow_policy=EVICT_OLDEST`）、`loot_profiles`（加三个可选字段）、地图源 `slow_zones`；`check_targets.yaml` 加 `unlock_ids`、`counts.dialogue_max_screens`；新校验 `CFG-X-UNLOCK-IDS`、`CFG-X-DIALOGUE`、`CFG-X-TUTORIAL`、`CFG-X-SETTINGS`、`CFG-X-HAZARD`、`CFG-X-PORTAL`。字段名与取值码多为草案，登记 ISS-222–224；`data/README.md` 加“P2 增量”一节。地图烘焙尚不带出 `slow_zones`（见 ISS-224，D 线 P2 地图任务） | P2-S02；DEC-2026-155、157、158、160；ISS-181、189、193、196、212 | P2-D（录入）、P2-A（商店、传送、回城、教学服务读这些字段）、P2-B（任务、奖励）、P2-C（HUD 元素表同步，见 `C.md`） || 2026-12-02（草稿，P1 门禁后合入） | PC 尺寸结转：P2-C 的设置页摇杆选项与移动端抽屉标“移到 P9”，验收尺寸改 1920×1080 与最小 1280×720；P9 新增 P9-C16 汇总手机专属项 | DEC-2026-146、DEC-2026-152 | P2-C（装备详情、设置）；P9-C16 |
| 2026-12-02 | P2-B03 落地迁移 00016 `account_asset_requests`（账号级命令按 `(account_id, request_id, sub_key)` 唯一，DEC-2026-163①；不改 `asset_requests` 主键，部署冒烟仍查 `asset_requests_pkey`）、00017 `wallet_entries` 加 `ticket_id`、`audit_ref` 与约束 `wallet_entries_compensation_audit`（COMPENSATION 必带工单号与审计记录，DEC-2026-166）。草案编号 00016–00031 顺延为 00018–00033（`persist/README.md`§8.2），表名与归属任务不变。网关起把 `PickupRequest`、`AssetCommand` 收进上行并按 `PICKUP`、`INVENTORY` 令牌桶限流（重复 request_id 不计），与 `AssetResultQuery`、`AssetViewRequest` 一起投递到角色所在地图循环；地图循环处理它们归 P2-B04 | DEC-2026-163①、166；SEC-005 | P2-B04、B06、B09–B16（迁移编号）；P2-C 线（资产命令不再被断开连接） |
| 2026-12-02 | P2-B01 落地迁移 00014 `equipment_instances`、00015 `item_events`，与 `persist/README.md`§8.10.1–§8.10.2 草案的差别：`equipment_instances` 加 `kind` 列与组合外键 `(item_id, kind) → items`（`items` 加唯一 `(item_id, kind)`），堆叠挂不上装备行；`item_events` 加“CREATED 恰无来处”等 CHECK；`items` 加终态守卫触发器（已消耗、已销毁的行不能再 UPDATE）。实例根事件 ID 暂定 `<kind>:<ref>`，kind 取 drop、quest、reward、shop、craft、activity、compensation、migration、gm、test（ISS-231） | 数据库层独立保证“装备行只属于装备实例”与 §3 不变量 2；根事件格式待 P2-S05 定死亡事件 ID | P2-B03、B05、B06、B10、B14 |
| 2026-12-02 | P2-S07c 协议增量落地（只增不改，不加错误码）：①ISS-228 `ItemInstanceView.store_blocks = 28`、`StackView.store_blocks = 14`（`StoreBlock{target, reason}`，`StoreBlockReason`：穿戴中、托管、任务占用、风险锁定、冻结、角色绑定不能进账号仓库，按目标仓库各一条，没有条目就是可存）；②ISS-229 属性明细：`Envelope.attribute_detail_request = 114`、`attribute_detail_view = 207`（`AttributeDetail` 含有效值、可选永久上限与战斗上限、溢出、来源拆分 `AttributeSource`，分组 `AttributeSourceGroup`；订阅后每次属性重算随 `AttributesSync` 推送整份）；③ISS-240–243 商店：`BuybackEntry.buyable/block_error_code`、`BuybackView.near_full`、`ShopOffer.limit_period`（`LimitPeriod`）、`ShopOffer.destination`（`PurchaseDestination`）、币种口径写进 `ShopOffer` 注释（`currency_id` 字符串可表达多币种，P2 只有灵石，未知币种显示“暂不支持”）；④ISS-244 清除待处理标记：终态结果（SUCCESS、REJECTED、FAILED_RETRYABLE、FAILED_FINAL）的 `views` 必带，`views.pending_cleared` 必含本 request_id（无其他视图时也给只含它的 views），UNKNOWN 不清除；客户端只按 `pending_cleared` 清除，前端兜底可去掉；契约测试锁定注释。`published.txt` 追加 | P2-S07c；DEC-2026-165④；ISS-228、229、240–244 | P2-C03、P2-C05、P2-C07；P2-B01、B02、B05、B03（结果必带 views）、A 线属性重算（属性明细）；字段一览见 `C.md` 他方请求 |
| 2026-12-02 | 技能详情显示数据协议增量（试玩反馈，只增不改，不加错误码）：`SkillDisplay.description_key/damage_type/windup_ms/effect_summary_key/damage_min/damage_max`（15–20）、`WorldEvent.skill_damage_sync = 28`（`SkillDamageSync`、`SkillDamageRange`，属性变化后更新预计伤害范围）。服务端计算由 A 线实现（`A.md` 他方请求），字段一览见 `C.md`。`published.txt` 追加 | 用户试玩反馈：技能提示太简单 | P2-C12；A 线属性重算与技能下发；D、F 线技能配置补描述与效果摘要文案键 |
| 2026-12-08 | 地图源合同 `data/maps/README.md`§2.3、§4.2 增量（只加可选字段）：标记加可选 `art_id`（资源 ID，校验在资源清单里），烘焙产物 `map.bake.json` 的 `markers[]` 原样带出 `art_id`，没有美术的标记不输出该键（已有地图哈希不变）；`make assets` 也从 `data/maps` 收资源 ID。w01 的 `lm_qh_guci`、`lm_qh_lieying` 填地标图并启用（f71bdb1a）。同批：怪物模板加可选 `art_id`（图鉴原画，同对象 ART 资源），`EntityAppearance.art_id = 18`（60138f70），`published.txt` 追加 | 总指挥 2026-12-08（地标没有美术 ID、真地图上不画地标；怪物图鉴图随外观下发） | P2-C（`bake-map.ts` 读 `art_id`，已接 9b058686；怪物图鉴显示）；P2-D（其余地标、怪物补图后填 `art_id`） |
| 2026-12-08 | 补 A 线任务 P2-A17“NPC 实体与服务交互”及协议增量（`EntityKind` 加 NPC、外观带 `npc_id`、上行打开服务意图、下行服务菜单；只增不改，不加错误码）；需要 NPC 的资产命令 `npc_entity_id` 为 0 或不合法一律按 1060 拒绝，不做远程存取 | 清单漏项：P2-D06 只有配置，P2-A14、P2-S04 都没覆盖 NPC 实体与交互，仓库、商店没有正式入口，服务端也不校验 `npc_entity_id`（总指挥 2026-12-08） | P2-A17（新）、P2-B10、P2-B11、P2-B08 的距离检查、P2-D06、P2-C03、P2-C07、P2-C14 |
| 2026-12-08 | P2-A17 协议增量落地（只增不改，不加错误码）：`EntityKind.ENTITY_KIND_NPC = 4`；`EntityAppearance.npc_id = 19`（NPC 的 `art_id` 18 填 `visual_id`）；新文件 `world_npc.proto`：上行 `Envelope.npc_service_open = 115`（`NpcServiceOpen{npc_entity_id = 1}`），下行 `Envelope.npc_service_menu = 208`（`NpcServiceMenu{npc_entity_id = 1, npc_id = 2, services = 3}`，`NpcServiceEntry{service_id = 1, type = 2, open = 3, closed_reason = 4, block_code = 5, name_key = 6, error_text_key = 7}`），枚举 `NpcServiceType`（与 `npc_service.type` 八类一一对应）、`NpcServiceClosedReason`（`NOT_OPEN` 本阶段未开放、`BLOCKED` 距离或状态不满足，原因用已有错误码放 `block_code`）。打开失败回 `ErrorReply`：不是 NPC 1006，一项服务都够不着 1060，够得着的已开放服务全被状态挡住时回该状态码。需要 NPC 的资产命令 `npc_entity_id` 不合法一律 1060。`published.txt` 追加 | P2-A17 | P2-C14（NPC 显示与交互）、P2-C03、P2-C07；P2-D06（`npcs`、`shops` 两表正式数据） |
| 2026-12-08 | `world.proto` 增量（只增不改，不加错误码）：`EntityFlag.ENTITY_FLAG_IN_SAFE_ZONE = 2`。服务端在快照与进入视野时填 `SelfState.in_safe_zone`（26）、`EntityAppearance.in_safe_zone`（15）与 `flags`（17），进出安全区时随现有的 `EntityFlagsChanged` 发给可见者和本人（`flags` 为变化后的全集，`ENTITY_FLAG_RETURNING` 同时开始下发）；判定同施放校验的地图安全区。`published.txt` 追加 | 服务端从未填 `in_safe_zone`，也没有进出安全区的增量载体（总指挥 2026-12-08 选方案 1） | P2-C14（安全区显示）、P2-C 技能键安全区禁用 |
| 2026-12-08 | `asset.proto` 增量（只增不改，不加错误码）：`StackView.cooldown_group = 17`（string，取 `item_templates.cooldown_group` 原值，药品现为 `CONSUMABLE`；没有冷却组为空串），服务端在组装视图时填（`inventory/decorate.go`，同 `realm_tier`、`locked`）。客户端按 `"group:" + cooldown_group` 在冷却列表里取剩余时间。`published.txt` 追加 | 前端显示药品冷却需要知道堆叠属于哪个冷却组（总指挥 2026-12-08） | P2-C（背包与快捷栏的药品冷却显示） |
| 2026-12-08 | `persist/README.md` §8.10 迁移草案编号顺延两位：新增 `00019_character_world_state_statuses`（`character_world_state.statuses`、`shields` 两列 jsonb，绝对到期毫秒，持久层原样存取）与 `00020_character_relocations`（`character_relocations` 幂等主键 `(character_id, request_id)`、`character_map_arrivals`，均只追加）；原 00019 起的 P2 草案（`ground_drops` 起至 `settings`）改为 00021–00036，§8.11–§8.13 同步。位置类事务 `persist/relocdb` 实现 `port.Relocator`，扣费钩子留给 P2-B12。提交 c2d4e8e8 | P2-A01 状态持久化、P2-A14 Relocator 两条他方请求 | P2-B12（扣费接入 `relocdb.Fees`）；后续各迁移按新编号 |
| 2026-12-09 | `persist/README.md` §8 迁移编号再顺延：`00021_landmark_discoveries`（原草案 00029，P2-B12 的界碑发现表提前落地；主键 `(character_id, landmark_id)`，加唯一约束 `(character_id, request_id)` 与 `map_id` 列，`root_event_id` 写本次 request_id，只追加）；原 00021–00028 八个草案（`ground_drops` 至 `buyback_entries`）改为 00022–00029，00030 起不变。`persist/landmarkdb` 实现 `port.WaystoneActivator`。界碑激活不发领域事件（`06_data/03` 未定义）。归营符开放使用（去掉 `use_closed`）。提交 041aa9a7、662142e2 | P2-A15、P2-A16 他方请求 | P2-B12（界碑表已存在，按新编号）；后续各迁移 |
| 2026-12-09 | 错误码增量（只增不改）：`ERROR_CODE_CHANNEL_INTERRUPTED = 14`（公共段，所有读条被打断通用：回城、归营符，以后的采集与读条技能）；`ERROR_CODE_RECALL_ALREADY_IN_TOWN = 1054`（在城中回城被拒）。文案键 `loc.err.channel_interrupted`、`loc.err.recall_already_in_town`。`published.txt` 追加。提交 92df1772 | ISS-275②、ISS-274①（总指挥 2026-12-09） | P2-C10（回城条打断与拒绝文案） |
| 2026-12-09 | `asset_types.proto` `AssetOperation` 加服务端内部操作 `ASSET_OPERATION_ITEM_USE_REFUND = 30`（同 GM_GRANT，没有 `AssetCommand.body`，契约测试 serverOnlyOperations 例外清单加上它）；`asset_commands.proto` 新增 `ItemUseRefund{use_request_id = 1}` 作为载荷；`published.txt` 追加。迁移 00022 `asset_requests_item_use_refund` 放宽两张请求结果表的 `operation` 取值，原草案 00022–00036 顺延为 00023–00037（`persist/README.md`§8.2、§8.11 已同步）。退还 request_id = `refund:` + sha256(原 request_id) 十六进制前 32 位。只增不改，客户端无须改动。提交 ad4afa6e | ISS-275①（后端协调授权 B 线做合同改动） | 世界侧归营符退还接线（A 线，待派） |
| 2026-12-09 | 实例账本步骤加 `MERGED_IN`（迁移 00023 `item_events_merged_in`，原草案 00023–00037 顺延为 00024–00038，`persist/README.md` 同步）；新审计事件 `asset.refund.failed`（character_id、template_id、use_request_id；AUDIT）登记进 `telemetry/events.yaml`；`asset/tx` 新增通用 `Work.EmitOnRefusal`（拒绝结果存好后写告警并发事件）。提交 02208396 | ISS-277（总指挥 2026-12-09） | 后续各迁移按新编号 |
| 2026-12-14 | P2-B07“同部位已有装备时原子替换：旧件回背包；背包没有空位时整条命令被拒”改为就地交换：新件从背包某格穿上，换下的旧件放回那一格，两步同一事务（新原语 `instance.SwapIn`，两件按 ID 加锁，各记一条 MOVED）。只有新件不是从背包来、背包又没有空格时才拒绝 `BAG_FULL`；P2 的穿戴只收背包里的件，替换实际不再回 `BAG_FULL`。随 P2-B11b 合入 | 总指挥 2026-12-14 裁决：背包满时换装被拒不合理，新件离开本来就空出一格 | P2-B07；P2-C（背包满时换装不再报错，旧件出现在新件原来的格子） |
| 2026-12-09 | P2-A12 拆为 **A12a 普通怪击杀结算**（现在做）与 **A12b 精英、妖王归属**（随 P2-A11，依赖不变）（总指挥裁决：打怪、掉落、拾取主循环尽早上开发机）。A12a 的结算计划接口按完整归属设计（归属者种类、资格集合、抽取、提交），精英与妖王以后只是多接一种归属策略，不改接口，也不改 P2-B06、P2-A13；普通怪部分照常测试先行，资产走 B06 一个事务，request_id 幂等，账本记来源。P2-A13 与 P2-B06 改为依赖 A12a。顺序：P2-B12 → 退还原因批 → DropKind 加 SOUL（ISS-283）→ A12a、B06、A13；用户若批准 D06 烘焙哈希，D06 插在 A12a 之前 |
| 2026-12-09 | P2-B12 落地（1f3b1d85）：迁移 `00024_character_relocations_compensation`（加 `compensation`、`voided`，`CHECK (NOT (compensation AND voided))`；补偿提交时原请求号无记录就在同一事务记作废行，迟到的原请求回 `REQUEST_ID_REUSED`、不写位置）与 `00025_wallet_entries_sink`（`source_class` 加 `SINK`，新列 `sink_subclass` 现只有 `SERVICE_FEE`；约束 `wallet_entries_sink`：SINK 与子类非空互为充要、只能扣款，NOT VALID），`persist/README.md` 草案顺延为 00026–00040。新领域事件 `transport.trip.completed`（DOMAIN，producer service，subject character；route_id、from_map、to_map、fee、risk_id、request_id，可选 compensated；提交后发、重放不发，补偿回滚那条由世界侧发）。配置：`npc/shops` 加 `route_ids`（TRANSPORT 必填非空、其他类型禁填，列表只按它列、按其顺序，不回退为全部路线）；`world/regions.region_realm` 必填（启动绑定也全表检查）；`npc/transport` 加必填 `currency_id`、`risk_id`（取目的地图场景风险）；新表 `world/risk_levels`（六档）。接口：`domain/transport.Routes.From(origin)` 换为 `Service(serviceID)`；`Lister.Destinations` 按服务 ID 列，未知服务回 `transport.ErrUnknownService`，未激活路线照列只标 `discovered=false` |
| 2026-12-09 | `asset_commands.proto` 新增枚举 `RefundReason`（`REFUND_REASON_UNSPECIFIED = 0`、`DEATH = 1`、`LEFT_MAP = 2`、`CAMP_UNAVAILABLE = 3`、`RELOCATE_FAILED = 4`），`ItemUseRefund` 加 `reason = 2`，`published.txt` 追加。迁移 `00026_item_events_reason` 给 `item_events` 加 `reason text NULL CHECK (reason <> '')`，草案顺延为 00027–00041（`persist/README.md` §8.2、§8.11 已同步）。原因不进请求哈希：同一次使用换原因重发，返回第一次的结果。新增 BUSINESS 事件 `asset.instance.merged_in`；退还时新建的实例，`asset.instance.created` 的 source_type 写 COMPENSATION，实例 source_class 保持原值；`events.yaml` 登记 `wallet.entry.posted`（BUSINESS，subject account）。只增不改，客户端无须改动。提交 12f3eb72（ISS-275① 补充、ISS-278；世界侧接三种原因归 A 线） |
| 2026-12-10 | ISS-283（总指挥 2026-12-09 裁决，7c791b47）：`proto/shj/v1/world_loot.proto` 的 `enum DropKind` 末尾追加 `DROP_KIND_SOUL = 5`（兽魂掉落；自动拾取按品类过滤时兽魂单独一类），旧值 0–4 不变；`published.txt` 追加 `E shj.v1.DropKind 5 DROP_KIND_SOUL`。服务端暂无兽魂掉落。另：连库测试夹具（`persisttest`）改为每夹具一个上限 4 的池，并用本机 8 个测试槽限制同时持有夹具的进程数（开发机 max_connections 60）；新增 `make test-persist`（54bdc472） |
| 2026-12-10 | `asset/tx` 新增 `Retry(code)`：处理器可回 FAILED_RETRYABLE，业务事务回滚、不存结果、不发拒绝事件；`Work.ResultOf` 供处理器读另一请求已存的结果（经 `Store.Lookup`，不新增 SQL）。ITEM_USE_REFUND 在本角色名下查不到原使用的结果时回 FAILED_RETRYABLE `ASSET_REQUEST_UNKNOWN`（原为存下的 REJECTED ASSET_NOT_FOUND），原使用已结束而没扣东西时仍是存下的 REJECTED ASSET_NOT_FOUND（无需退还）。`events.yaml` 的 `asset.refund.failed`：`template_id` 改为可选（世界侧不知道模板），新增可选字段 `failure`（枚举 BAG_FULL、UNRESOLVED）；世界侧重试用尽发 UNRESOLVED。不改 proto、不改迁移 | ISS-284（总指挥 2026-12-10，选①） | P2-A16、P2-B；ISS-282（06_data/03 补 `failure` 字段） |
| 2026-12-10 | P2-B17 他方请求落地（91115896）：`gateway.Deps` 新增必填 `TestAccounts eligibility.TestAccounts`（cmd 装配 accountdb）；进入世界时经 `IsTestAccount` 填 `world/port.Profile.IsTest`，账号不存在回 CHARACTER_NOT_FOUND 不进世界，读库失败回 UNAVAILABLE；`entity.Profile.TestAccount` 随换图带过去，世界埋点（施法、伤害、治疗、护盾、效果、安全审计、`world.session.entered`/`ended`、补偿 `transport.trip.completed`、退还审计）置 `TestMarked`。已知遗留：角色离开世界后才发的退还审计取不到测试标记；account 包的账号事件测试来源未做 |
| 2026-12-10 | P2-S05 击杀结算与掉落合同落地（`server/internal/world/loot/CONTRACT.md`）。新包 `asset/lootplan`（只有类型与结构校验，A、B 两线共用；放在 asset 下是因为 asset 不能导入 world）：`DeathEventID`（platform/id 取号，十进制存储，根事件 `drop:<ID>`，`ParseDeathEventID`）、`CurrentSeedVersion`、`RollKind` 与抽取序号表 `Seq*`/`KindOfSeq`（装备 1000 起、兽魂 100000 起占位、材料 200000、灵石 300000、灵粹 400000，取 `rules/loot` 原值，新文件 `rules/loot/seq.go` 导出）、`Plan`（来源、归属与贡献快照 `Attribution`/`Participant`/`Owner`、`Grant`、`Drop` 直接用 `instance.Item`/`instance.Equipment`、`RollAudit` 用 `rules/loot.Roll`、`PlanHash`）、`Plan.Validate`、`Plan.Hash`、`DropState`（技术合同§5.1 七个状态）、`SettleResult`、`PickupRequest`、`ExpireRequest`/`ExpireResult`、`GroundDropRecord`。`world/port/loot.go`：`KillSettler.SettleKill`（幂等键死亡事件 ID）、`GroundLoot.Pickup`（幂等键角色+request_id+掉落 ID，返回单件 `AssetCommandResult`）、`Expire`（幂等键掉落 ID）、`LiveDrops`（按地图实例恢复）。`world/loot`：归属策略扩展点 `Attributor`/`Attributors`/`Engagement`（A12a 只注册 FIRST_HIT，A12b 加 CONTRIBUTION 不改接口），B06 接线前的空实现 `Unavailable`。B06 落迁移时 `ground_drops` 加地图实例列 | P2-S05；P2-S04“击杀结算提交” | P2-A12a、P2-A12b、P2-A13、P2-B06、P2-B13 |
| 2026-12-10 | P2-B06 落地：迁移 00027 `ground_drops`、00028 `kill_loot_audit`、00029 `character_progress`、00030 `cultivation_entries`、00031 `equipment_instances.vendor_liability`；原 00031–00041 草案顺延为 00032–00042（`persist/README.md`§8.2 顺延记录）。与 §8.10 草案的差别：`ground_drops` 加 `map_instance`（S05 要求）、`item_id` 唯一外键、`roll_kind`、`monster_entity_id`、`created_at`，`draw_seq` 改 `integer`，加保护期与关闭列的 CHECK、终结行冻结与禁删触发器，索引改按地图实例与到期扫描；`kill_loot_audit` 的 `draw_seq` 改 `integer`、`ground_drop_id` 外键；`cultivation_entries` 的 `multipliers` 限 JSON 对象、节点 ≥ 1、加 `(character_id, entry_id)` 索引。`character_progress`、`cultivation_entries` 原归 P2-B09，因击杀结算要在同一事务写修为分录随 B06 提前建表，B06 只累加修为、不推进节点，P2-B09 不再建表。`equipment_instances.vendor_liability bigint NOT NULL DEFAULT 0 >= 0`（ISS-292）：结算时写入计划带来的 `Drop.VendorLiability`，出售按存值结清；当前配置没有出售价参数（`econ.VendorPrice` 基值为 0），值由世界按 rules 计算后随计划带来，B06 不重算。`asset/instance.Merge` 放宽：无主的地面堆叠可以并入拾取者的堆叠（ISS-293，替代 B06 原约束里 ISS-278 的 `MergeIn` 路径，不发 `merged_in`）。新事件 `loot.instance.picked`（含 `into_instance_id`）、`progress.cultivation.changed` 登记进 `telemetry/events.yaml`。`cmd/shj-gameserver` 建好 `lootPort`（实现 `port.KillSettler`、`port.GroundLoot`），`world.Deps` 还没有掉落字段，交给 P2-A12a 接入循环时取用。测试标记按账号取（ISS-285）留到 A13 之后 | P2-B06；ISS-288、ISS-289、ISS-292、ISS-293 | P2-A12a、P2-A13、P2-B09、P2-B11、P2-B13 |
| 2026-12-14 | 临时出生装（只增不改，不加错误码）：`AssetOperation` 加服务端内部操作 `ASSET_OPERATION_STARTER_GRANT = 31`（没有 `AssetCommand.body`，契约测试 serverOnlyOperations 加上它）；`SourceClass` 加 `SOURCE_CLASS_STARTER = 13`（不是测试标记）；`asset_commands.proto` 新增载荷 `StarterGrant{class_id = 1, bundle_id = 2}`；`published.txt` 追加。迁移 `00036_starter_grant` 放宽两张请求结果表的 `operation` 与 `items.source_class`，加 `item_events` 部分索引；原草案 00036–00043 顺延为 00037–00044（`persist/README.md` 顺延记录）。`asset/instance` 根事件种类加 `starter`。新包 `domain/starter`：角色首次进入世界前（commitpool 的 Ensurer，接在初始容器回填之后）按门派发 QR-E 门派武器进背包，request_id `starter:<character_id>:qr_e`；账本里有这条发放记录或四处位置已有本门派武器就不发 | ISS-305①（总指挥 2026-12-14） | P2-B07（穿戴）、P2-B13/B14（任务奖励接管后撤掉本包） |
| 2026-12-15 | 新增 P2-C17 物品快捷栏：背包里的消耗品可拖进技能栏格子，按格子的键使用（走现有 `ItemUse` 资产命令，带 request_id，服务端判定）；格子显示剩余数量与冷却（按 `StackView.cooldown_group` 联动），数量为 0 时变灰但保留。快捷栏布局按角色存服务端、随设置走（B16 加字段）；B16 上线前存本地，接口按服务端的形状设计 | 总指挥 2026-12-15：PC MMO 的基本操作，用户试玩必用；带药连打测续航时发现缺 | P2-C17（新增，排在拾取提示截图之后、其他 C 线任务之前）；P2-B16 加快捷栏布局字段；服务端：P2-B16 |
| 2026-12-16 | 新增 P2-C20 聊天框调尺寸（窗口规格第 9 条），总指挥 2026-12-16 补登 | 窗口规格第 9 条要求，原任务清单没有对应条目；8334a9cf 已按此编号提交 | P2-C20 |
| 2026-12-16 | 新增 P2-D16 资源包管线：序列帧帧表 `<ID>.json` 进清单（`type: "atlas"`、可选 `frames` 字段，清单 version 仍为 1）、PNG 转无损 WebP、内容哈希文件名、皮肤清单 `packs/skins/<皮肤名>/`、对象存储发布（先图后清单） | 用户 2026-12-16 要求“现在就做，以后也要注意”，规范见 `docs/architecture/assets.md`；暂停令例外 | P2-D16；前端按帧表播放与资源根地址另立任务 |
| 2026-12-16 | 新增 P2-C21 资源发布的客户端部分：资源包根地址可配（index.html meta，默认同域 packs/）、按序列帧帧表播放（docs/architecture/assets.md §4）、皮肤清单覆盖 | 用户 2026-12-16 要求“现在就做，以后也要注意”，暂停令例外，总指挥派 | P2-C21；管线部分（帧表进清单、WebP、带哈希文件名、皮肤清单、上传脚本）归后端 |
| 2026-12-25 | 新增 P2-B13c 任务手动置顶（服务端）与对应的 C 线任务日志置顶按钮：上行命令设置角色的置顶顺序；存储按角色、只存置顶顺序（任务实例 ID 列表）；置顶上限仍为 QUEST-LIMITS-V1 `hud_pin_max`；手动置顶的条目排在自动规则（ISS-325①：引导、主线优先，其余按接取顺序）之前或之后按设计口径，设计未写的登 ISS；协议只增 | `02_requirements/14`§3 表下“玩家可手动置顶”已有设计，缺协议命令与存储；总指挥 2026-12-25 批准，排在 P2-B15 之后 | P2-B13c（后端）；C 线任务日志置顶按钮由前端在 C.md 登记 |
| 2026-12-25 | 新增 P2-S07d：非技能伤害区域的只读地面预警事件、实体快照的异种词缀字段（只增） | ISS-332①⑤：回响额外一击、裂隙死亡区域客户端看不到预警，违反可见预警原则；精英铭牌要显示词缀；总指挥 2026-12-25 裁定合成一个合同任务，排在 P2-A11 前 | P2-S07d（后端）；前端接预警绘制与铭牌词缀，在 C.md 登记 |
| 2026-12-25 | 新增 P2-S07e 任务世界事件源（交互上行请求与世界交互点、普通地标发现、躲开重击事件、节点门槛、交付对白与目标提示下发；协议只增） | P2-D07 录完后第一章 MQ102 起走不通（ISS-333）；总指挥 2026-12-25 批准，⑥二选一目标组、⑦导航解锁留到对应系统 | P2-S07e（后端）；前端接交互操作与对白、提示显示，在 C.md 登记 |
| 2026-12-25 | 新增 P2-S06b GM 调试命令：为测试账号设置境界节点 | P2-S07e 落地后第一章 MQ103、105、106 有节点门槛，新号每道门槛约 30 分钟刷怪，开发机冒烟无法调境界；总指挥 2026-12-25 选定只对测试账号的 GM 命令（不发资产、写审计）；另找空闲时段用机器人真刷测节奏，不挡合入 | P2-S06b（后端） |

| 2026-12-25 | 新增 P2-S07f 本人战斗状态事件与脱战时刻（协议只增） | 教学第 3 步战斗中不能换装，总指挥选 A（改引导、不开规则口子）并要求 HUD 显示“战斗中 · Ns”；现有只有快照里的 SelfState.in_combat，没有实时变化也没有脱战时刻 | P2-S07f（后端）；前端接头像框战斗指示，在 C.md 登记 |
| 2026-12-25 | P2-S07f 追加：NPC 菜单列出进行中的对话选择（`NpcQuestEntry` 以 QUEST_STATE_ACTIVE 列出，带对白与选项；协议只改注释） | 前端发现 MQ101、MQ104 接取后 CHOICE 目标的对白没有入口，真实客户端发不出 DialogueChoose，第一章走不通（S07e 的章节测试绕过了菜单）；总指挥 2026-12-25 并入 P2-S07f | P2-S07f（后端）；前端接 ACTIVE 条目，在 C.md 登记 |

| 2026-12-26 | 新增 P2-S07g 状态效果下发与状态分类 | 前端做 P2-C15 时发现：协议里的 EffectState、EffectApplied、EffectRemoved 与快照效果列表服务端从未填写，客户端看不到任何状态；另需状态分类区分增益减益（STAT_DEBUFF 等） | P2-S07g（后端）；前端 P2-C15 接状态条 |
| 2026-12-26 | P2-S07f 补：QuestTrack 交付人字段（前端 C17 发现） | 前端 P2-C17 验收时发现：任务可提交后目标都已完成，追踪导航没有目标；QuestTrack 不带交付 NPC（如 MQ102 交给 w01 营地的 npc_wl_02，不是接取人）。加 `submit_npc_id = 9`、`submit_map_id = 10`、`submit_position = 11`（协议只增） | P2-S07f 补（后端）；前端 C17 追踪导航接交付人，在 C.md 登记 |
| 2026-12-26 | 青丘支线 SQ101–SQ107 从 P7-D06 提前到 P2（ISS-343）：新增 P2-D17（SQ103、SQ104 现在录），事件源 P2-A18–A21、P2-B19、P2-B20（排在随机流核对之后），其余五条事件源落地后另起录入任务；范围一节“支线（P7）”对青丘这七条不再适用 | 总指挥 2026-12-26：三道门槛期要有事可做 | P2-D17、P2-A18–A21、P2-B19、P2-B20；P7-D06 去掉青丘七条 |
| 2026-12-26 | 协议只增：`RewardGrant.capped = 6`（修为行被封顶截断；整笔被截时修为行 amount 为 0、capped 为 true） | 任务奖励修为被截断时服务端要推 capped 的 CultivationChanged，结果里没有现成字段（831cc506 后续） | 后端 fix(reward)；前端：capped 且 amount 为 0 的修为行不显示“×0” |
| 2026-12-26 | 候选（未排期，待总指挥定）：界碑的世界实体与地图视图合同。传送目的地已有（P2-S07 `TeleportDestinationsView`），但①界碑不是可见实体，客户端世界里画不出；②没有“地图视图”消息（已发现区域、已到达营地、已激活界碑、区域地点与任务目标标记），世界地图与小地图的界碑、任务目标只能空着 | 前端 P2-C10、地图窗口（C.md 第 198、203 行）缺数据；P2-A15 世界侧界碑发现已完成 | 建议 P2 内做一个 S 级合同任务（proto 只增）+ A/B 线下发；排在 P2-A09 之后 |
| 2026-12-26 | 候选（未排期，待总指挥定）：物品“新获得”标记。物品视图没有字段，P2-C02 的“新获得”角标接不上。建议 `ItemView` 只增一个服务端下发的新获得标志（或获得时间），查看后由客户端发一条已读命令清除（服务端存，跨设备一致） | 前端 P2-C02 角标已画好、缺数据 | 建议 P2 内 S 级（proto 只增 + B 线存储与已读命令）；优先级低于地图视图 |
| 2026-12-26 | 合同任务 P2-C12b（协议只增，字段与前端商定）：`asset.proto` 新增 `WalletEntryView`（1–12）、`WalletDirection`、`WalletEntryReason`（0–12），`AssetViewSync.wallet_entries = 15`（一行账本一条、不合并、按账本顺序，只在增量里出现，整体同步不重放历史）；`asset_types.proto` `SourceClass` 补 `SINK = 14`、`VENDOR_SALE = 15`（服务端早已写入账本）；`world_progress.proto` `CultivationState.next_node = 9`（最后节点为 0）。客户端合同：聊天框货币行一律读 `wallet_entries`（本人命令结果与推送相同），按 entry_id 去重；物品行仍读 grants/costs。`published.txt` 追加 | 前端聊天框要逐笔显示灵石进出（击杀、任务奖励、商店、传送费等），grants/costs 只覆盖本人命令、击杀与自动交付的推送没有货币明细；境界页要显示下一节点 | 后端已实现（本分支）：命令结果、击杀结算推送、B14 自动交付推送都带账本行；前端 C 线接聊天框与境界页 |
| 2026-12-29 | P2-S00 复核收口（总指挥裁定：完成条件是“每条都有去处”）：新开 ISS-382（回春矩阵 3 格门禁回归）、ISS-383（CBT-B05 只记录项）、ISS-384（奖励资格先记后发的设计缺口）；补未勾任务项：P2-G03 回春复测、P2-D08 CFG-X-SKILL-TELEGRAPH 升回阻塞、P2-D15 combattest 夹具按装备造施法者、P2-F01 CBT-B05 连续指标（ISS-182）；性能阈值转出，随 ISS-170 另开小任务 | 对账 2026-12-29 的结论表经总指挥审定 | P2-S00、P2-G03、P2-D08、P2-D15、P2-F01 |
| 2026-12-29 | S02 合同补充：`check_targets.unlock_ids` 清单加 `map.enter`（地图与普通野外进入，06§9 节点 1，对象 `world/maps`）、`shop.npc`（NPC 商店，06§9 节点 2，对象 `npc/shops` 的 SHOP 服务）；其余解锁类别（组队、本命兽魂试用、市场、洞天、构筑、重铸、悬赏、风险说明、宗门与游侠介绍）不现在造，由 ISS-385 行的“类别 → 承接任务”表里的 P3–P6 任务落地时补进清单与节点 | ISS-385（总指挥 2026-12-29 裁定） | P2-D02；P3-A16、P3-B02、P3-B03、P3-B09、P4-A12、P4-B11、P4-B15、P4-C14、P5-A02、P5-B03、P6-B03、P6-B14 |
