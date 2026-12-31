# P2 D 线：工具、配置与运营台

本阶段目标：补齐并录入 P2 用到的全部配置和三张地图，给 GM 试验场加上发装备、设境界、给修为、掉落抽样、任务跳转，做出掉落抽样核对工具、会刷怪捡装的机器人和资产对账报告第一版，并更新部署。

拥有目录：`data/**`、`server/internal/{gamedata,gmapi,telemetry}/**`、`server/cmd/**`、`ops/**`、`tools/**`、`deploy/**`、`Makefile`、`proto/shj/v1/{gm,config}*.proto`。

共同约定：

- 数值一律取自设计文档写明的章节，配置文件头注释写出处；不抄整张表进任务或提交说明。
- P0 已录入并校验过的数据（32 个技能的数值字段、境界节点、装备模板、品阶与资质、词条、掉落池）不重录，本阶段只补运行时字段并核对。
- 目录名与表名按 `data/README.md`；“某某域”指 `06_data/04`§2 的配置域。
- GM 发出的一切资产来源分类写 `TEST` 并带测试标记，走资产内核的正式命令（P2-S06）。
- Go 代码部分先写测试。

## 任务

> P2-D01 已移到 F 线，编号改为 P2-F01。技能、装备效果与神通的逐个实现归 F 线（`F.md`），本线只做引擎和上下文能力。

- [x] **P2-D02 成长与账号基础配置：节点解锁、容量、货币**（S；依赖 P2-S02）
  - 依据：`02_requirements/06`§6、§9、§11；`02_requirements/15`§6.1、§7；`06_data/04`§5.1、§10.1；FR-REALM-001、FR-BAG-001、FR-WH-001
  - 测试先行：
    - [x] 节点 1 到 8 的 `unlock_ids` 与成长专项§9 的解锁表、门派专项§2.2 一致（对账 2026-12-29：TestP2D02RealmNodeUnlocksMatchDesign；只含有清单项的解锁，其余解锁类别无配置对象，见缺口）；ISS-385 裁定后（总指挥 2026-12-29）P2 只补有配置对象的 `map.enter`、`shop.npc`，已补；新增 TestP2D02UnlockVocabularyHasNoFutureKinds 断言清单恰为节点 1–8 用到的类别、不提前造后续阶段的类别（首跑即绿），其余类别由 ISS-385 表中的承接任务补
    - [x] 背包与角色仓库的基础容量、突破加成、加成节点等于基础功能专项的值；免费容量、突破加成与付费扩展不重叠（CFG-CHK-022）（对账 2026-12-29：TestP2D02InventoryCapacityMatchesDesign；首跑即绿，数据本已一致）
    - [x] 功法切换的费用公式、冷却、免费条件有配置条目（对账 2026-12-29：TestP2D02ManualSwitchRuleMatchesDesign；首跑即绿，条目已在 `skill/manuals` 与 SKILL-MANUALS-V1）
    - [x] `currencies`：灵石与玄玉互不可兑换；金额类型为 64 位整数（对账 2026-12-29：TestP2D02CurrenciesNotConvertibleAndInt64；首跑即绿）
    - [x] 临时突破入口的开关在生产环境范围下为假（对账 2026-12-29：`realm/temp_breakthrough` 唯一一行 `environment_scope: [dev, test]` / `gamedata/schema` `p2s02_test.go` 的 “switch enabled in production” 样例被拒）
  - 实现：
    - [x] 境界成长域的 `realm_nodes.unlock_ids`；账号基础域的 `inventory_rules`；经济市场域的 `currencies`（对账 2026-12-29：`realm_nodes.unlock_ids` 节点 1/2/3/5 补槽位、容量、功法试修与终式项；`inventory_rules`、`currencies` 本已录入）
  - 完成标准：`make data-check` 通过；CFG-CHK-022 对正式数据通过
  - 完成 2026-12-30：五项测试先行全部勾上，`make data-check` 通过、CFG-CHK-022 对正式数据通过；解锁类别按 ISS-385 的“类别 → 承接任务”表分到后续任务。
  - 对账 2026-12-29：本任务没有交付提交。`make data-check` 本次通过、CFG-CHK-022 对正式数据通过，但这只证明“不重叠”。剩余：节点 1–8 的 `unlock_ids` 与成长专项§9 一致（现配置注释写明只列了技能解锁，其余解锁项没有配置对象）、容量值等于设计值的测试、功法切换费用条目的测试、货币互不可兑换的测试、三域配置的实现项

- [x] **P2-D03 物品配置：材料、消耗品、任务物与图标引用**（S；依赖 P2-S02）
  - 进展（2026-12-08，总指挥提前）：物品模板部分已录入并有“存在且等于设计值”的测试（`server/internal/gamedata/formal/p2d03_test.go`）：青石砂、玄水铁、归血散与回灵散各五阶、归营符、求援烟标、任务物行路玉牌，共 15 个；配套录入参数集 `ITEM-CONSUMABLES-V1`、`NPC-RECALL-V1`（只含归营符读条）和两个药品效果 `potion_hp_regen`、`potion_mp_regen`。名称键约定 `loc.item.<template_id>.name`，中文文案登记在 `C.md` 他方请求。设计没有给堆叠物品品阶，所以没有 `quality_id`。**未完成**：两个大境界教学过渡装模板与装备图标引用核对（设计里过渡装是奖励包按 G0 教学模板生成实例，没有独立的模板表，随 P2-D07 奖励包录入）
  - 依据：`02_requirements/24`§3；`02_requirements/21`§2.1、§2.2、§4；`02_requirements/25`§1.1；`02_requirements/15`§6.1；`06_data/04`§6.1、§12；FR-EQP-001、FR-NPC-001
  - 测试先行：
    - [x] 炼气、筑基两个系列各 11 个装备模板的图标资源 ID 都已登记（模板本身 P0 已录，只核对与补引用）（2026-12-30：`TestP2D03EquipmentIconsRegistered`，首跑即绿。22 个模板各有自己的 EQP ICON 资源 ID，且都在阶段资源清单 `stage_scope.resources` 里。资源包按配置自动收集资源 ID，见 `data/assets/registry.yaml` 头注释；P2-D13 已保证清单全部进包，所以对账说的“不在 registry.yaml”不是缺口）
    - [x] 物品模板存在：青石砂、玄水铁、归血散与回灵散（带境界阶）、归营符、求援烟标；堆叠上限、绑定策略等于设计值（对账 2026-12-29：0be3a047 / `gamedata/formal` `TestP2D03ItemTemplatesMatchDesign`、`TestP2D03ConsumableTimingAndEffects`）
    - [x] 两个大境界的教学过渡装模板：品阶表现、资质、固定词条、进度授权标记符合任务奖励目录§1.1；出售与分解价值为 0（2026-12-30：`TestP2D03TransitionGearMatchesContract`，首跑即绿。过渡装没有独立模板表，由奖励包 `equipment_grants.tutorial_gen` 按 G0 模板生成，P2-D07 已录：灵品、资质 1.00、1 条 T1 词条、角色绑定，奖励包装备价值与预算分量为 0。出售、分解、祭品价值为 0 由 `progression_entitlement` 与 CFG-CHK-021 保证。P2 只到第一章，QR-E 是 MQ101 门派武器节点 1、MQ103 道袍节点 2；筑基件从第二章 MQ202 起，随承接阶段的主线录入）
    - [x] 主线第一章用到的任务物品进任务容器（对账 2026-12-29：0be3a047 / `TestP2D03QuestItemsInQuestContainer`）
  - 实现：
    - [x] 物品装备域：`item_templates` 的材料、消耗品、任务物；过渡装模板（2026-12-30：15 个物品模板已录；过渡装走奖励包生成，没有模板行，见上）
    - [x] 物品名称与描述文案键（2026-12-30：`desc_key` 改为必填，15 个模板按 `loc.item.<id>.desc` 补齐；测试 `TestP2D03ItemLocKeys` 先红后绿；中文文案由前端加）
  - 完成标准：`make data-check` 通过；CFG-CHK-003 仍然通过；CFG-CHK-021 中“教学装分解与祭品价值为 0”一项通过
  - 完成 2026-12-30：四项测试先行与两项实现全部勾上，`make data-check` 通过（含 CFG-CHK-003、CFG-CHK-021）。
  - 对账 2026-12-29：剩余四项。装备图标：55 个装备模板都填了 `icon_asset_id`，但这些 ID 不在 `data/assets/registry.yaml`；教学过渡装模板；实现项里的过渡装；物品描述文案键（`item_templates` 只有名称键）

- [x] **P2-D04 怪物与掉落配置：青丘完整、黑水泽**（M；依赖 P2-S02、P2-D05）
  - 进展（2026-12-14）：第一步 6f783bcc：青丘普通怪 m101–m103 从空占位 `loot_profile_p1_none` 改用正式档案 `normal`，实机打怪能出结算计划（`gamedata/formal/p2d04_test.go` 用 A12a 的 planner 验证），CFG-CHK-005 占位告警消失；掉落绑定改为活动行之外始终读草稿行。第二步：新表 `monster/contribution_rules`（Schema、样例、配置，参数在 `MONSTER-MONSTER-TEMPLATES-V1` 的 `contribution.*`），`monster_templates.contribution_rule_id` 加目标表；十四个怪物模板标 `soul_pool_p3`，草稿行 collision 填占位 BODY（同 ISS-148）。**未完成**：①怪物技能（E01 后摇、E02 与 P01 前摇、W01 与 W02 阶段技能的几何与时间轴设计缺口，待总指挥登记 ISS）；②六种异种词缀（`06_data/04` 没有词缀配置表的结构，效果的数值形式也未定，待登记 ISS）；③刷新池（精英点、稀有巡线、妖王场地的点位依赖 P2-D05）。因技能未录，M104–M106、M108、M201–M206、M208 仍是草稿
  - 进展（2026-12-14，第三步，按 ISS-295–298 裁决）：录入 13 个怪物技能（技能 id 后缀为怪物 id：`n01_bite_m106`、`n02_bolt_m201`、`n01_bite_m202`、`n01_slash_m203`、`n02_bolt_m206`、`e01_m104`、`e01_m204`、`e02_m105`、`e02_m205`、`w01_fan_m108`、`w02_miasma_m208`、`w02_pounce_m208`、`w02_tide_m208`）与效果 `e01_stun`、`e02_field`、`e02_slow`、`w02_pounce_weaken`；总指挥补的值在配置注释标“总指挥定，待设计复核（ISS-295）”。直线预警 `fx_telegraph_line` 对应的命中形状由 `LINE` 改为协议与公式库的 `RECT`（CFG-X-SKILL-TELEGRAPH）；STAT 效果的 `coefficient_fp` 允许为负（攻击-10%）。新表 `monster/variant_affixes`（Schema、样例、六行；禁用对象码按 ISS-296；同屏视觉词缀校验只在 Schema 注释里，随稀有怪刷新池实现）。稀有、妖王仇恨 12/30 米（ISS-297），碰撞占位并入 ISS-148（ISS-298）。转 active：M104、M106、M201–M204、M206（不在 w01 刷新组里，游戏里暂不出现）。仍为草稿：M105、M205、M208（E02 施放距离设计未给）；M108（W01 第二阶段幻影缺前摇，第三阶段灵域缺半径与前摇）。测试 `formal/p2d04_skills_test.go`。还缺：E02 施放距离、W01 幻影前摇、灵域半径与前摇、P01 冲锋固定位移、回响“小范围”半径、精英与妖王的普攻技能、“攻击-10%”的状态分类
  - 进展（2026-12-14，第四步，按 ISS-299 裁决，配置注释标“总指挥定，待设计复核（ISS-299）”）：E02 施放距离 6 米（`e02_m105`、`e02_m205`、`w02_miasma_m208`）；W01 第二阶段 `w01_phantom_m108`（前摇 0.6 秒、不造成伤害、无命中区域与预警；效果 `w01_phantoms` 2 个、4 秒，无处理器，幻影生成待 A/F 线）与第三阶段 `w01_field_m108`（半径 3 米、前摇 0.9 秒、圆形预警、每秒 40% 共 4 跳、每跳 8 目标；以妖王自身为圆心）；P01 扑袭 `displacement_m` 6 米、遇墙停下（`TestISS118SkillDisplacement` 的有据表加入本行，依据 ISS-299③）；回响词缀半径 2 米；精英与妖王普攻 `n01_slash_m104`、`n02_bolt_m105`、`n01_bite_m108`、`n01_bite_m204`、`n02_bolt_m205`、`n02_bolt_m208`（E01/W01 近战取 N01，E02/W02 远程取 N02；放在 `skill_ids` 第一位，因运行时 AI 只施放第一个技能）；扑袭降攻走状态字典新行 `atk_down`（可普通净化、同源刷新不叠层；13 个分类里没有属性减益，暂归 MARK，待设计复核）。M105、M108、M205、M208 转 active；M107、M207 仍为草稿。怪物技能的“测试先行”除刷新池外都已覆盖
  - 依据：`02_requirements/10`§3.1、§3.2、§4、§5 的 W01 与 W02、§6、§7、§9、§10；`03_content/10`§5.1；`06_data/04`§6.2 的 `quality_pools`、§8.1、§8.3；FR-MOB-001、FR-SPAWN-001、FR-BOSS-001、FR-LOOT-002
  - 测试先行：
    - [x] 青丘 M101–M106、M108 与黑水 M201–M206、M208 的运行时字段齐全；M107、M207（洞天首领原型）本阶段不启用（层级、行为、节点、仇恨与追击、碰撞、贡献、掉落已测；技能缺，见进展①）（对账 2026-12-29：技能已由第三、四步补齐，18e51aa1、b882c089 / `TestP2D04TemplatesLootAndRuntime`、`TestP2D04TemplateSkillLists`、`TestP2D04TemplateStatus`）
    - [x] 怪物技能 E01、E02、P01 与 W01、W02 各阶段技能的几何、时间轴、冷却、目标上限等于怪物专项的值；前摇不低于 0.6 秒的都带预警资源（启用的怪已测；M107、M207 随 P4 洞天。总指挥 2026-12-29）
    - [x] 六种异种词缀的效果与禁用对象；节点 1 的怪不在“吸灵”的合法池里
    - [x] 刷新池：精英点、稀有巡线、妖王场地的存活上限、刷新窗口、候选点位、回巢半径、预算（CFG-CHK-025）（2026-12-29：a126ccb9 青丘 EL-QH-2、a5ac3689 黑水泽 EL-BS-1/2 与 m206 巡线 / `mapbake` `TestW01FiveMonstersHaveSpawnGroups`、`TestW02MonstersHaveSpawnGroups`、`TestD10SpawnWindows`；M107、M207 洞天首领不进野外，等 P4）
    - [x] 每个怪物的掉落档案引用正确的品阶池行；过滤后每个池权重合计 100%（CFG-CHK-006、CFG-CHK-020）
    - [x] 掉落档案的归属方式（首攻或贡献）、保护时长、地面存续时间有值（地面存续读 `account/inventory_rules`，装备与兽魂 120 秒、材料 60 秒）
    - [x] 贡献规则：四个分项的权重与最低门槛
    - [x] 兽魂物种池字段本阶段保留但标记“P3 启用”
  - 实现：
    - [x] 怪物 AI 域、掉落域、世界地图域的 `spawn_groups` 增量（2026-12-29：青丘 `qingqiu_el2_elite`，黑水泽 `heishui_el1_elite`、`heishui_el2_elite`、`heishui_rare` 接上 w02；w01 哈希 931df628、w02 哈希 4a09e683，后端协调批准；之后铺板路 103faed0 改为 660215ff）
  - 完成标准：`make data-check` 通过；CFG-CHK-005、CFG-CHK-006、CFG-CHK-020、CFG-CHK-025 通过
  - 对账 2026-12-29：剩余刷新池与 `spawn_groups` 两项。青丘精英只开了 EL-QH-1 的 m104（m105 的 EL-QH-2 未开），`heishui_elite`、`heishui_rare` 的 `map_id` 仍为 null（w02 地图里已有 `el_bs_1/2` 与 `rare_bs_m206`，刷新组没接上）；`make data-check` 与 CFG-CHK-025 本次通过。2026-12-29 青丘补齐（a126ccb9，总指挥认可）：EL-QH-2 开 m105（`qingqiu_el2_elite`，出生节点 3），w01 哈希 931df628；m107 是洞天首领，不进野外，等 P4 洞天。黑水泽待做

- [x] **P2-D05 地图数据：青丘外围完整、黑水泽、山海城**（M；依赖 P2-S02、P1-D02）
  - 依据：`03_content/10`§2.1、§3.1、§3.2、§3.6、§6、§7；`02_requirements/09`§3.1、§4.1、§4.2；FR-MAP-001、FR-WORLD-001
  - 测试先行：
    - [x] 烘焙工具增量检查：成对区域出口两端都存在且坐标在本图范围内；出口圆距怪物出生圆、精英点、妖王场地边缘不小于规定距离；每个出口可从本图营地步行到达（对账 2026-12-30：27a97b52 MAP-GATE-PAIR（shj-mapbake 全量烘焙后按 world/portals）、MAP-GATE-GAP（`map_rules.gate_spawn_gap_m` 8 米）、MAP-CAMP-PATH 扩到出口 / `mapbake` `TestGatePairs`、`TestP2D05GatePairsOnFormalData`、`TestLevelRules`、`shj-mapbake` `TestGatePairIssuesSkipForeignMaps`）
    - [x] 减速区多边形可通行、不属于阻挡；不覆盖出口与地标（对账 2026-12-30：27a97b52 MAP-SLOW-ZONE / `TestLevelRules` 的 slow zone 四例）
    - [x] 精英点、妖王场地距安全区边缘不小于规定距离；两个精英点的直线距离不低于规定值（对账 2026-12-30：27a97b52 MAP-ELITE-SAFE 35 米、MAP-ELITE-SPREAD 60 米 / `TestLevelRules`）
    - [x] 山海城：160 米见方，全图安全区，场景类型为“安全”，没有刷新池（对账 2026-12-29：`world/maps` town01 `scene_type: SAFE`、160×160 / `gamedata/mapbake` `TestW02AndTown01BakeWithDistanceRules`、`TestTown01HasTheWhiteBoxObjects`）
    - [x] NPC 站位之间的间距不小于规定值，都不在阻挡多边形内（对账 2026-12-30：27a97b52 MAP-NPC-STAND 4 米 / `TestLevelRules`）
    - [x] 三张地图各自从营地到每个刷新池、精英点、妖王场地、区域出口都可达（对账 2026-12-30：27a97b52 MAP-CAMP-PATH（刷新池原有，精英点、妖王场地、出口新增）/ `TestLevelRules`、`TestP2D05MapsPassLevelRules`）
    - [x] 洞天入口、撤离点、渡劫台只录位置并标记“未启用”（对账 2026-12-30：27a97b52 MAP-STAGE-OFF / `TestStageInactiveMarkers`、`TestP2D05StageInactiveOnFormalData`）
  - 实现：
    - [x] 青丘外围：启用精英点、稀有巡线、妖王场地、地标、界碑、区域出口、主线交互点（对账 2026-12-30：249a5b35 界碑标记 `lm_qh_waystone`（原摆件驿路界台改录）、黑水裂隙启用，其余已启用 / `TestP2D05W01OuterObjects`；w01 哈希 931df628 → 56d72565。`world/landmarks` 的 is_waystone 行、`npc/transport` 去青丘要求界碑、教学第 1 步改指界碑（ISS-327）待前端先加文案键 `loc.world.landmark.qh_waystone`）
    - [x] 黑水泽：营地、三环路、三个普通池、两个精英点、稀有巡线、妖王场地、深泽区、地标、区域出口、阻挡（对账 2026-12-29：28e13e4f、366dd12f、a08f5439 / `TestW02HasTheWhiteBoxObjects`、`TestNewMapsPointsAndGatesReachable`）
    - [x] 山海城：城门、功能点、街道、阻挡、服务 NPC 站位、驿站传送台落点（对账 2026-12-29：947871b8 / `TestTown01HasTheWhiteBoxObjects`、`TestTown01BakeLayout`、`TestTown01NPCStands`）
    - [x] 三张地图的调试图（对账 2026-12-29：`make maps` 为每张图写 `map.debug.svg`，`gamedata/mapbake` `debug_test.go`）
  - 完成标准：`make maps` 通过；CFG-CHK-009 对三张地图已启用的对象通过；调试图经主持人走查
  - 完成 2026-12-30：烘焙检查合入 bcf753f8（开发机 build bcf753f8 已部署），`make maps` 通过，四张图（w01、w02、town01、w03）对新检查全部通过。调试图走查由总指挥做（2026-12-30，四张图：出口成对、精英与妖王离营地和出口够远、山海城三门与路线对应、赤炎山预备对象均未启用；调试图补画减速区 25836438）。走查提出的疑问“刷怪点、精英点、NPC 站位、出生与复活点是否落在深水上”原有检查不覆盖（地表材质只供客户端），按测试先行补 MAP-POINT-WALKABLE（9e4d4634，`TestPointWalkable`、`TestPointWalkablePaintOrder`），四张图通过、无数据改动，总指挥同意据此勾主框。w01 地图 hash 56d72565…（总指挥认可）。后续：青丘驿界碑接入地标表、去青丘路线要求激活界碑、教学第 1 步指向界碑（de811eaa，ISS-327 关闭）。低优先级待办：调试图加半透明地表材质层（区分深水、浅水、沼泽，总指挥 2026-12-30）
  - 对账 2026-12-29：剩余。测试先行七项里只有山海城一项有证据；成对出口、出口与刷怪圈距离、减速区不压出口地标、精英点与安全区距离、NPC 站位间距、到精英点与妖王场地的可达性、洞天入口等“未启用”这些烘焙检查在 `gamedata/mapbake` 里没找到（现有的是出生点与复活点可达、刷怪圈离安全区、出口落点不在出口圈内）。实现项里青丘外围未勾：w01 还没有界碑标记（`npc/transport` 注释写明）。调试图走查要主持人

- [x] **P2-D06 NPC、商店与传送配置**（M；依赖 P2-D03、P2-D05）
  - 依据：`02_requirements/24`§2、§3、§4、§6、§7、§8、§11；`03_content/10`§3.1、§3.2、§3.6；`06_data/04`§9.3；FR-NPC-001、FR-TELE-001
  - 测试先行：
    - [x] 青丘驿 6 个、泽畔寨 4 个、山海城 12 个服务 NPC 逐个存在，服务权限与 NPC 专项§4 的表一致；本阶段未实现的服务（炼器、市场、兽魂维修、宗门、赛事）标记“未开放”，客户端不显示入口（59c190bb：`TestP2D06ServiceNPCsPerCamp`、`TestP2D06RosterServicesOnFormalData`，CFG-X-STAGE-SCOPE；宗门、赛事没有服务类型，见 ISS-400）
    - [x] 第一章的任务 NPC（阿绫、鹿青崖、闻溪照）存在且站位在安全区内（对账 2026-12-29：`gamedata/formal` `TestP2D06QingqiuNPCsExist`、`TestP2D06QingqiuStandMarkers`）
    - [x] 商品：价格、限购、绑定、重置时间等于 NPC 专项§3 的值；药品带境界阶，价格倍率来源为药品自身境界；每家补给店的最高阶等于本区域境界对应阶（59c190bb：`TestP2D06OfferPricesAndLimits`（27 条，价格经 econ.ShopUnitPrice）、`TestP2D06SupplyShopTopTier`；补泽畔寨墨铆玄水铁补差 svc_bs_05_shop / offer_bs_ref_zj）
    - [x] 山海城不出售补差材料、归营符、求援烟标（对账 2026-12-29：def7546d，山海城的商品只有城中药铺 10 条药品 / `TestISS313cCityPharmacy`）
    - [x] 传送路线：目的地费用按公式；回山海城取最低倍率（59c190bb：`TestP2D06TransportFees`，8 条正式路线经 econ.TeleportFee 等于 24§6.1 价目表；数据原已正确，测试首跑即绿）
    - [x] 回购规则：列表上限、有效期、不收购的物品过滤（59c190bb：`TestP2D06BuybackRules`；上限 30、24 小时仍只在 ACCOUNT-INVENTORY-RULES-V1；新表 npc/buyback 七类过滤，占位见 ISS-401）
    - [x] 无正收益闭环：商店买入价高于同物品的 NPC 出售价（CFG-CHK-007 的商店与回购部分）（59c190bb：`TestP2D06ShopArbitragePasses`、`TestP2D06ShopArbitrageRejected`（三种反例）、checkbind `TestP2D06ShopAndBuybackEdges`、`TestP2D06CheapBuybackIsACycle`）
    - [x] 名单校验（ISS-398⑥，总指挥 2026-12-30 并入）：CFG-X-STAGE-SCOPE 对 `planned_service_npcs` 改为“NPC 存在且 `service_ids` 与 24§4 表一致”；山海城 npc_sh_01、02、05、06、12 按 24§4 补服务（未开放的 `open: false`；无对应服务类型的先只配招呼语并登 ISS 注明归属任务）；D06 完成时现有 5 条名单告警清掉（59c190bb：`TestP2D06RosterServiceTypesMatch24`、`TestP2D06ClosedServiceTypesNotOpen`、`TestP2D06RosterListsAgree`；npc_sh_01、02、05、06、12 的 24§4 服务都没有服务类型，按裁定只配招呼语、告警保留，归属任务见 ISS-400）
    - [x] 测试配置夹具：含昆仑驿的一个商品和一条传送路线，只在测试环境范围生效，供 NS-01、NS-05、NS-06、NS-13 使用（59c190bb：`server/internal/gamedata/nsfixture`，`nsfixture.Assemble` 把正式配置与夹具拷进临时目录再加载；`TestNS01KunlunRefineSupplement`、`TestNS05NS06NS13KunlunRoutes`、`TestFixtureRowsAreTestOnly`）
  - 实现：
    - [x] NPC 服务域：`npcs`、`shops`、`offers`、`transport`、`buyback`（59c190bb 补 buyback）
    - [x] NPC 名称、服务菜单、拒绝原因的文案键（对账 2026-12-29：`npc/npcs` 的 `display_name_key`、`npc/shops` 的 `display_name_key` 与 `error_text`；`make data-check` 的 CFG-CHK-011 本次没有文案缺失告警）
  - 完成标准：`make data-check` 通过；CFG-CHK-010 对本阶段范围通过，报告里未录入的区域显示“尚无数据”
  - 对账 2026-12-29：剩余。泽畔寨、山海城 NPC 已入库（4 名、12 名）但没有按 NPC 专项§4 逐个核对服务权限的测试；商品价格与限购的测试只覆盖青丘驿与山海城药铺；传送路线已录但没有对正式数据的费用测试；回购规则、无正收益闭环（CFG-CHK-007 现只看配方，不含商店与回购）、昆仑驿测试夹具、`buyback` 表都未见。CFG-CHK-010 本次告警 1 条（服务 NPC 34 个，目标 35）
  - 进展（2026-12-08，青丘驿部分）：已录青丘驿 6 名服务 NPC（`npcs`）、10 项服务（`shops`）、5 个商品（`offers`：顾长林的一阶归血散、回灵散、归营符、求援烟标，祁小锤的青石砂补差）、参数集 `NPC-SHOP-V1`（误购撤销窗口 5 分钟，24§8.1），w01 地图源加 6 个 `marker_type=NPC` 站位（坐标取 `03_content/10`§3.1 原文；站位按原文摆放，半径 1 米占位，待美术与地图复核）。`npc/shops` 加了可选布尔列 `open`（缺省 true），市场、炼器、兽魂维修三项标 false。测试 `formal/p2d06_test.go`。距离按 15§8 默认 3 米。设计缺口：①“帮助、本命试用入口、本命选择、图鉴、路线说明”没有服务类型，未录；②任务、传送的 state_requirements、permission、faction、risk_state 无取值，占位；③visual_id 暂用半身立绘 `CHR_NPC_QHnn_BUST_V001`（没有世界小人图）；④站位半径无原文。**未完成**：泽畔寨、山海城 NPC、传送路线、回购规则、测试夹具（随 P2-D06 其余部分）
  - 进展（2026-12-10，青丘驿部分上线）：按用户批准更新 w01 烘焙哈希（加 NPC 站位标记，不是几何，navmesh_version 不变）。驿卒程鹤的区域传送服务 `svc_qh_05_transport` **暂不上**：P2-B12 起 TRANSPORT 服务必须带非空 `route_ids`（ISS-280⑤），而正式路线的目的地图山海城、黑水泽还没进地图数据。待 P2-A14 把两张图和正式 `npc/transport` 路线做好后，把这项服务加回 `npc_qh_05.service_ids` 并填 `route_ids`，同时恢复 `p2d06_test.go` 里这一项期望。青丘驿现为 6 名 NPC、9 项服务
  - 进展（2026-12-30，d/P2-D06，59c190bb）：剩余项全部做完。CFG-X-STAGE-SCOPE 按 `stage_scope.yaml` 的 `planned_npc_services` 逐个核对服务类型、`closed_service_types`（炼器、市场、兽魂维修）必须 `open: false`；CFG-CHK-010 有名单时不再拿 npc/npcs 34 行比 35（35 是全游戏五区 23＋山海城 12，记尚无数据），原告警清掉；CFG-CHK-007 加商店行规则与套利图的商店、回购边。`make data-check` 通过，剩余告警：CFG-X-STAGE-SCOPE 5 条（山海城 5 名 NPC 服务类型待建，ISS-400）、CFG-X-SKILL-BUDGET 6 条（ISS-105）、CFG-CHK-013 1 条（开发快照）。地图未动。web `npc-names.test.ts` 要等前端录 `loc.npc.svc.svc_bs_05_shop` 后同合

- [x] **P2-D07 主线第一章、奖励包、对白与教学步骤配置**（M；依赖 P2-D06）
  - 依据：`02_requirements/14`§7.2、§7.3、§8.1、§15；`02_requirements/25`§1、§1.2、§3 中 MQ101–MQ106 六行；`03_content/09`§1、§2、§7；`06_data/04`§9.1、§9.2；FR-QUEST-001、FR-TUTORIAL-001
  - 测试先行：
    - [x] MQ101–MQ106 六条任务：前置链、目标、节点、奖励包类型、固定附加内容与设计表一致
    - [x] 任务前置图无环；每个目标引用的地图、NPC、怪物、交互点都存在（CFG-CHK-001、CFG-CHK-008 的引用与无环部分）
    - [x] MQ106 配了“个人调查替代目标”，并有对应的系统提示对白键
    - [x] 每个奖励包的预算账户、任务子账、来源标识、周期、预计资格账号数、预计领取率、预算向量齐全（CFG-CHK-015）
    - [x] 第一章六条任务的奖励合计不超过章节预算（调 P0 的奖励总账函数校验）
    - [x] 第一章 24 个对白键全部存在且唯一；每条任务至少有接取、过程或系统、完成三类对白；单句不超过 70 个汉字
    - [x] 强制教学五步与三项可跳过教学的步骤条目：触发、输入限制、提示、超时、恢复、埋点
    - [x] 本阶段没有对应系统的奖励项（本命魂、图鉴、外观）在奖励包里标记为“待系统上线”
  - 实现：
    - [x] 任务内容域：`quests`、`reward_bundles`、对白表、教学步骤表
    - [x] 对白与系统提示的文案（中文正式文本放文案资源，不进任务文件）（对账 2026-12-29：前端 20e1f503 录入；`d07-dialogue-keys.md` 列的 51 个键在 `web/src/i18n` 里都有）
  - 完成标准：`make data-check` 通过；CFG-CHK-015 对正式数据通过；CFG-CHK-008 对本阶段范围通过
  - 合入说明（d/P2-D07）：`data/config/quest` 新增 `quests`（MQ101–MQ106 成链）、`objectives`（13 个）、`dialogue_refs`（14 屏）与六个奖励包 `bundle_mq101`–`bundle_mq106`（QR-E/L/E/L/S/F，节点 1/1/2/2/3/4；修为灵石由 rules/econ 包公式核对；本命魂、图鉴、外观记 entitlements）。第一章合计修为 239、灵石 95、材料额度 3.75 份（到账 3 份），章节预算 1.5R_i 为 375/150/7.5，六包逐个过 `econ.CheckBundle`。Schema 加 `objectives.hint_key`、`objectives.alternative_for`、`quests.submit_dialogue_id`（服务端暂不读）。阶段范围清单加 `quests`，CFG-CHK-008 有任务清单时只核对清单、30/35 总数报“尚无数据”。w01 加 6 个交互点（`enabled: false`，坐标占位）并更新烘焙哈希，`world/landmarks` 加断尾石。中文文案清单 `docs/tasks/P2/d07-dialogue-keys.md`（前端照录，故“文案”一项为 [~]）。教学步骤表 B15 已齐，本任务未改。**跑不起来的目标见 ISS-333**：交互、普通地标发现、躲重击三类没有世界事件源，新角色目前只能做完 MQ101。测试 `gamedata/formal/p2d07_test.go`、`gamedata/check/p2d07_test.go`。

- [x] **P2-D08 配置校验增量与阶段范围清单**（S；依赖 P2-F01、P2-D04、P2-D06、P2-D07）
  - 依据：`06_data/04`§14、§16、§17；`02_requirements/14`§16 的自动验证 1、2、4、7；NFR-MAINT-002、NFR-REL-005
  - 测试先行：
    - [x] 每条新增校验各有一个故意出错的样例被拒：状态未登记、触发链成环、出口不成对、NPC 服务引用不存在、奖励包缺预算字段、任务目标类型本阶段未实现
    - [x] 主线不生成神品装备或仙神兽魂（对第一章奖励包做资格检查）
    - [x] 资格表达式：商店与任务来源不能产出宝品以上装备
    - [x] 阶段范围清单更新为 P2：三张地图、14 个启用的怪物、门派主动技能 32 个与怪物技能（按实际，现 19 个）分开计数、22 个启用的服务 NPC、6 条主线（技能口径总指挥 2026-12-30 裁定：`stage_targets` 拆成 `class_skills`、`monster_skills`；2026-12-30 P2-D13（2c6a2b36）把其余三门派 24 个技能加进清单，门派技能 32/32、怪物技能 19/19，`make data-check` 通过；地图 4/3、怪物 20/14、服务 NPC 34/22 按裁定只告警）；2026-12-30 ISS-398⑤ 总指挥裁定：服务 NPC 与怪物改按设计名单比（`planned_service_npcs` 22 个、`planned_monsters` 14 个，出处 `02_requirements/24`§4、`03_content/10`§3），名单有而数据没有的告警，多出的只列说明；怪物只算计划地图上真实刷出的，不再数范围清单的 monsters 长度
    - [x] 预警豁免（ISS-303，总指挥 2026-12-14）：没有命中区域、不造成伤害、不施加控制的技能不要求地面预警（如 W01 幻影，但须有可见的生成表现）；其余前摇达到阈值的技能照旧必须带预警，重型技能红线不受影响。各有一个被拒与一个豁免的样例
    - [x] CFG-X-SKILL-TELEGRAPH 升回阻塞：阶段范围清单覆盖 P2 的门派主动技能 32 个与怪物技能（分开计数，总指挥 2026-12-30），范围内每个有前摇的技能都带 `telegraph_asset`，缺一条校验失败（DEC-2026-145、153①；总指挥 2026-12-29 对账确认补入未勾项，技能表 70 行现已都带 `telegraph_asset`）（2026-12-30：清单覆盖 32 个门派技能与 19 个怪物技能后，清单内缺 `telegraph_asset` 与旧 `VFX_` 写法都阻塞，D13 完整检查与 data-check 均通过）
  - 实现：
    - [x] 在校验框架里登记上述检查
  - 完成标准：`make data-check` 全绿；CFG-CHK-001 全量通过
  - 对账 2026-12-30（D08 代理）：新增 CFG-X-PORTAL-PAIR、CFG-X-OBJECTIVE-TYPE、CFG-X-MAIN-REDLINE、CFG-X-SOURCE-QUALITY，预警豁免进 CFG-X-SKILL-TELEGRAPH，阶段范围清单改 P2 并加 objective_types 与 stage_targets。未勾两项：范围清单实际数与任务书不符（地图 4/3、怪物 20/14、技能 27/32、服务 NPC 34/22，主线 6/6，只告警不改数据）；CFG-X-SKILL-TELEGRAPH 对清单内 27 个技能阻塞，其余三门派 24 个技能未进清单（D13 前）。回购表、烘焙层成对出口坐标检查（D05/D06）未做。

- [x] **P2-D09 GM 试验场 P2 能力与接口**（M；依赖 P2-S06、P2-B06、P2-B09、P2-B13）
  - 依据：`docs/tasks/README.md`§7 的 P2 一行；`AGENTS.md`§4“产品红线”末条；`05_technology/02`§14 末段；`06_data/03`§2、§11 的 `ops.action.executed`；FR-ASSET-003、NFR-SEC-004
  - 测试先行：
    - [x] `gmapi`：发指定模板、品阶、资质、词条的装备：实例经资产内核创建，来源分类 `TEST`、带测试标记；非法组合（词条不属于该部位、档位越出品阶允许范围）被拒；超预算时重跑生成（条文 2026-12-29 改，总指挥裁定：原写“超预算被拒”，按实现改为重跑生成）
    - [x] GM 发的实例不能卖给 NPC；对账报告把它们单列
    - [x] 设境界节点写审计（依据 S06b，节点不是资产；ISS-402 总指挥 2026-12-30 裁定，原条文为“都写分录”）；给修为、给灵石写分录，来源分类 `TEST`，GM 修为发 `progress.cultivation.changed`（来源 GM_TEST，带测试标记，ISS-403）；不能直接改余额（TX-015 的“无入口”部分）
    - [x] 掉落重复抽样：对指定怪物用指定种子范围抽 N 次，只算不落库，返回分布
    - [x] 任务跳转：把指定任务设到指定状态，走任务状态机允许的边并留审计
    - [x] 只读查询：按角色查背包、钱包、修为、任务（供端到端测试核对）
    - [x] 每次调用写 `ops.action.executed`
  - 实现：
    - [x] 工坊页（P1-D16）加装备部分：按模板、品质、资质、词条拼一件装备并穿上，显示面板变化和装备预算检查结果
    - [x] `server/internal/gmapi` 增量接口
    - [x] `ops/arena/` 增加：装备生成器（选模板、品阶、资质、词条）、成长面板（节点、修为、灵石）、掉落抽样面板（分布图与基线对比）、任务面板
    - [x] 测试物品发放入口（总指挥 2026-12-08 并入）：`ops/arena/` 加发放面板，按角色名查角色 ID 与是否测试账号，选堆叠（模板、数量、格位、绑定）与装备（模板、品质、格位），调 P2-S06 的 `GmDebugService/GrantTestItems`；显示发放结果与错误码（非测试账号 3007、仙品神品被拒）；口令只走 GM 页面现有的登录方式，不进仓库
    - [x] 测试角色改名面板（总指挥 2026-12-08 并入）：调 `GmDebugService/RenameTestCharacters`，先显示演练清单（账号、角色、旧名、新名、在线、状态与计数），操作人确认后带清单哈希执行，显示执行结果；清单变化（409）时提示重新演练。开发机上现存的乱码测试角色名届时用它一并处理
  - 完成（2026-12-31，开发机 build 02200c3b）：工坊装备部分由 GM 穿戴 EquipTestItem 完成（02200c3b，资产命令 GM_EQUIP_ITEM、迁移 00057，走正式穿戴同一个处理器，只对测试号，返回面板前后对比、预算重查与面板来源 inWorld），页面在 ops-web `#/arena` 发放页签“穿上装备”（前端 d6516bd7、e2802189）。总指挥裁定：GM 战斗中换装只限测试号可以；离线面板不含状态、功法被动、GM 改属性，页面按 inWorld 明示。开发机实拍：给验收甲发灵品头冠并穿上，面板 HP_MAX +92、DEF +3、DAMAGE_REDUCTION +100，预算 201.333/288.15 在预算内；同一请求 ID 重发返回原结果
  - 进展（2026-12-31）：ops 页面部分由前端完成（0cd9d76c、d8cdc6c4、6b7ddbac、e541f2e3，入口 ops-web `#/arena`“GM 测试”），总指挥看过开发机 build 7d0a21a8 的四张验收截图后通过；InspectCharacter 加按角色名查（d541dbe3）。剩工坊装备部分（GM 穿戴方法，服务端进行中），主框未勾
  - 进展（2026-12-30，服务端部分；ops 页面与工坊装备部分未做，主框不勾）：分支 `d/P2-D09`。货币与修为并进 `GrantTestItems`（同一 GM_GRANT 事务，钱包分录与修为分录都是 `TEST`/`GM_GRANT`，修为走 `domain/realm` 新增的 `CreditTest`）；兽魂种类与仙、神品阶在发放入口一律拒绝；新增 `SampleLoot`（游戏服同一计划器，只算不落库）、`SetTestQuestState`（新资产命令 `GM_SET_QUEST_STATE`，迁移 00056，只走状态机边）、`InspectCharacter`（只读）。总指挥 2026-12-30 三条红线各有测试：正式账号写方法全拒且库里不变并审计 REJECTED、GM 不产仙神与兽魂、抽样前后资产表行数与内容不变。SetTestRealmNode 只写审计行 `gm_realm_node_sets`，不写钱包或修为分录（S06b 合同原样）；GM 物品不能卖 NPC 由 shop `TestSellBlock`、不能挂市场/交易/邮寄由 `TestTR32GrantedAssetsRefusedAtTransferEntries` 证明，对账单列由 shj-reconcile `TestSourcesCountedApart`、`TestCurrencyByBusinessType` 证明；合成在资产内核没有通用测试标记拦截点（P2 无合成系统）。
  - 完成标准：测试通过；试玩清单里用到 GM 的步骤都能在页面上完成

- [x] **P2-D10 掉落抽样核对工具**（M；依赖 P2-A12、P2-B06）
  - 依据：`07_qa/02`§6；`02_requirements/10`§13.2；`02_requirements/07`§16.1；`02_requirements/05`§3.3；FR-LOOT-002、FR-CBT-006；`docs/architecture/test-range.md` 的 TR-28
  - 测试先行：
    - [x] `tools/lootcheck`：读线上掉落审计表，按怪物、层级、品阶、部位、资质档统计，与 P0 蒙特卡洛基线逐格比较，给出 99% 置信区间内是否一致
    - [x] 人为把某一格概率改偏的夹具数据能被判为“不一致”
    - [x] 样本不足的格标为“样本不足”，不标为通过
    - [x] 同一死亡事件出现两份结算时报错
    - [x] 自然掉落只统计来源分类 `NATURAL`，测试与任务来源被排除
  - 实现：
    - [x] 命令行工具与 Markdown 报告；`make loot-check`
    - [x] 离线模式：直接驱动 A 线的结算计划生成函数跑 100 万次固定种子，不经过数据库
  - 完成标准：测试通过；P2-G04 的掉落核对用本工具出报告
  - 完成（2026-12-26）：工具放在 `server/cmd/shj-lootcheck`（仓库的 Go 工具都在 `server/cmd/shj-*`，`tools/` 只有 Python、Shell 和 TS，且 Go 工具要在 `server` 模块里才能导入 `world/loot`、`internal/sim`；任务里写的 `tools/lootcheck` 即指它）。两种模式：`db` 读 `kill_settlements`、`kill_loot_audit` 及其引用的 `items`、`equipment_instances`、钱包与修为分录（默认只算当前配置哈希的结算，`-since`、可重复的 `-url`）；`offline` 经 `loot.Freeze` 驱动游戏服同一装配的 planner（`gameServerPlanner` 与 `world/lootbind.go` 的 `lootPlanner` 逐字相同，TestPlannerMatchesGameServer 守着），普通、稀有、精英、区域妖王各 100 万次固定种子死亡，尾部格不足期望 1000 命中时在本层继续扩样（上限每层 2000 万次）。按怪物×节点×地图分层，逐格对照 P0 `shj-sim loot` 所用的同一组基线值（层级成功率、`GradePool`、部位权重、自然资质档、`ExpectedYield`），统计格用 Bonferroni 同时 99% 区间（z = Φ⁻¹(1 − 0.01/(2M))，与 `shj-sim loot` 同口径），期望命中或未命中不足 1000 的格标“样本不足”不判定；精确格：每次死亡各类抽取次数、修为总额、无达标者不抽取、获得者必须达标、首领共享池不随人数复制。首领另有“共享池获得者”格：每件实例归贡献最高达标者的频率对照 max(贡献,1)/Σ。只统计来源分类恰为 `NATURAL` 的结算，其余单列排除；同一死亡事件两份结算报错。`make loot-check`（`LOOT_CHECK=db` 读数据库），报告 `reports/loot-check.md`。测试：TestCleanFixtureConsistent、TestSkewedCellInconsistent、TestUnderSampledCellNotPassed、TestTwoSettlementsOneDeathIsError、TestOnlyNaturalCounts、TestIneligibleRecipientInconsistent、TestReadDB（开发机临时 schema）、TestOfflineStrataCoverFourTiers、TestOfflineBossEngagement、TestOfflineSmallRunConsistent、TestOfflineDeterministic、TestPlannerMatchesGameServer、TestUsage、TestOfflineCommand。离线 100 万次（种子 1）：**与基线一致**，105 格中一致 102、不一致 0、样本不足 3（普通、稀有、精英的资质档 natural_limit，万分之一，2000 万次内达不到期望 1000 命中），统计格 73 项 z = 3.8135；妖王扩到 500 万次：装备 2×100%、兽魂 0.300011、品阶 灵 0.0999641 / 宝 0.849985 / 仙 0.0500514、灵石均值 159.984（基线 160）、贡献最高者（74.7475%）得 0.747307 的实例、不达标的补刀者 0 件、共享池与单人总额逐次相同。P2-G04 跑 `make loot-check` 出离线报告，开发机数据用 `LOOT_CHECK=db`

- [ ] **P2-D11 机器人第二版：刷怪、拾取、买卖、存取**（M；依赖 P1-D09、P2-A13、P2-B11）
  - 依据：`07_qa/02`§5、§12；`05_technology/02`§18 的 TX-001；NFR-PERF-001、NFR-LAT-001、NFR-REL-006
  - 测试先行：
    - [x] 行为脚本“刷怪捡装”：循环找怪、攻击、拾取、背包满时回营地出售凡品并存仓，跑 10 分钟无卡死。`shj-bot run -behavior loot`（`loot_bot.go`、`loot_policy.go`）；卡死判定：`-stall` 窗口（默认 60 秒）内位置格、目标、背包、钱包、脚本步骤都没变化记一次 `stall`（`TestStallWatch`、`TestProgressSignature`）；营地与商店 NPC、凡品品质、灵石钱包取自配置（`TestLootDataW01`）；出售与存仓分拣（`TestPlanCampSplitsSalesAndDeposits`、`TestBagFull`、`TestPickableDrop`）。2026-12-31 开发机（构建 7d0a21a85336）1 个机器人 10 分钟：卡死 0、异常退出 0、拾取 13 次全部成功、资产命令 P50 98 ms / P95 108 ms。实跑发现并修了两处：出生点旁的教学狐灵（`tutorial_only` 刷怪组）不掉装备，改为不打教学与开发专用组的怪（`TestEnvLootlessTemplates`、`TestNearestMonsterSkipsLootless`）；可穿判定按装备成长节点比角色节点（`TestWearableSkipsPieceAboveNode`）。本轮背包没满，回营地出售与存仓只有单测，没在开发机走到。出售被拒（结果被拒或预览不可卖，例如 ISS-407 合入后测试账号的物品带测试标记、NPC 不收）按错误码记 `camp.sale_refused.<错误码>`，本次运行改为只存仓（原本要卖的也存），不算营地拒绝、不算卡死（`TestSaleRefusalTurnsToDepositOnly`、`TestWithoutSales`、`TestPreviewCode`）
    - [x] “重复提交”套件：对购买、出售、穿戴、拾取各用同一 `request_id` 并发重放，断言只生效一次（TX-001）。`shj-bot assets -suite dup`：同一信封发 100 次（先突发 40 次，其余按网关总上行令牌桶的余量发），收齐结果后查询并比对资产变化；判定 `judgeReplay`（`TestJudgeReplay` 先红后绿）。2026-12-31 开发机：购买、出售、穿戴各至少一轮通过（100 次提交只生效一次，重放拿到同一结果）；拾取的资产变化与重放结果都对，但按 `request_id` 查询总是 NOT_FOUND，判为不通过（服务端缺口，见 ISSUES 待登记：拾取结果按掉落 ID 作 sub_key 存，查询不带 sub_key）。穿戴、出售要背包里正好有可用装备，掉落少时会超时。ISS-409 修好后 2026-12-31 开发机（构建 7f778315）重跑：拾取通过（掉落 mat_ref_lq，提交 100 次只生效一次，重放结果一致，按 `request_id` 可查到）；这一轮穿戴、出售因 4 分钟内没刷到合适装备、购买因整体时限用尽未跑到，三者以同日早先的通过轮为准
    - [x] “抢拾取”套件：两个机器人同 tick 拾取同一掉落，断言只有一人得到（ITEM-001）。`shj-bot assets -suite race`：A 打出掉落、B 跟随，保护期过后两人同一时刻发拾取；判定 `judgeRace`（`TestJudgeRace`）。2026-12-31 开发机 2 轮都通过：一人成功，另一人得到 `FAILED_RETRYABLE ASSET_PENDING`（掉落被对方的在途拾取锁住），物品只进一人背包
    - [x] “断线重连”套件：资产命令发出后立即断线再重连，断言查询到确定结果。`shj-bot assets -suite reconnect`：命令写到套接字后立刻断开，重连后查询，查不到就用同一 `request_id` 重发；判定 `judgeReconnect`（`TestJudgeReconnect`）。2026-12-31 开发机存仓、取仓、购买 3 例都通过：断线前那条命令服务端都没处理（查询 NOT_FOUND），重发后成功，资产状态与结果一致
    - [x] 四个门派各有一套基础出手策略。`botpolicy.ClassPlan`（`classplan.go`）：按门派排已装备技能的施法顺序（qmj 先突进后按伤害、zyw 按冷却长短、bcd 先治疗、wly 按伤害并上全部增益），耗灵、冷却、射程全取自服务端下发的 `SkillDisplay`，不写死数值（`TestClassPlansDiffer`、`TestPlanNextOrder`、`TestPlanNextRespectsCostAndRange`、`TestEveryConfiguredClassHasAPlan` 等 7 条先红后绿）。本阶段只能建 qmj，其余三派只有单测
  - 实现：
    - [x] “标准玩家”机器人策略（ISS-399，总指挥 2026-12-30 并入，低优先级）：击杀速率控制在约 150 只普通怪/小时（`02_requirements/06`§5 标准有效小时口径），以后成长节奏回归用它与节点表比。`shj-bot run -behavior loot -pace standard`：开打新目标前按 `ECO-CYCLE-V1` 的 `kills_per_hour` 限速，超了就停下休息（休息不算卡死，计 `pace.rest`）（`TestKillPace`、`TestRunPaceFlag`、`TestEnvKillsPerHour`）。只做了限速，没加走位与路径损耗；还没在开发机跑过节奏对比
    - [x] 灵力读取（P2-A10 开发机复核发现，总指挥 2026-12-30 挂到本任务）：机器人在第一次 ResourceSync 后读到灵力 0/0，服务端把灵力放在 `resources` 字段，机器人没读；“等灵力回满再开打”因此被跳过（本机与开发机复核同一段代码）。改为从 `resources` 读灵力，加单测。2026-12-30 完成，原因与当初判断不同：服务端把灵力放在 ResourceSync 的 `mp`/`mp_max`，只在发给本人的私有同步里带；发给可见者的血条同步只有生命与护盾（灵力为 0），也会发到机器人自己身上，`shj-bot elite` 与本机试验场复核把它整条照抄，灵力被清成 0/0。改为只在 `mp_max > 0` 时更新灵力（`TestEliteClientKeepsMPOnBarUpdate` 先红后绿）
    - [x] `server/cmd/bot` 增加资产命令客户端与行为脚本；输出资产命令延迟分位。`shj-bot`（`asset_client.go`）：拾取、NPC 购买、出售、穿戴、存仓、取仓，各带 `request_id`；结果 JSON 的 `latency` 里有 `asset` 与 `asset.<操作>` 的 P50/P95/P99/最大，计数 `asset.<操作>.<结果>`、`asset_code.<错误码>`，重放的结果不重复计（`TestAssetTrackerLatencyPerOperation`、`TestAssetTrackerExpire`、`TestAssetCommandBuilders`）
    - [x] `make load-p2`：100 个机器人跑 2 小时并生成报告。`make load-p2`（`N`、`DURATION`、`STALL` 可调）跑 `shj-bot run -behavior loot` 后用 `shj-bot report-p2` 出 `reports/load-p2.md` 与 `load-p2.json`：异常退出、卡死次数、错误码分布、资产命令延迟分位（`TestRenderP2Report`、`TestRunAcceptsLootBehavior`）。三个资产套件用 `shj-bot assets -suite dup|race|reconnect|all` 直接跑（Makefile 本任务只加 `load-p2`）。只实现，2 小时 100 机器人没有跑。2026-12-31 在开发机实跑（构建 9f537f60，09:54–11:54，7200 秒，100 个机器人都在 w01）：异常退出 0、卡死 0、错误计数 0；资产命令 1120 次，P50 147 ms、P99 227 ms、最长 810 ms（穿戴 P99 810 ms，样本 32 次）；w01 稳态 134022 个 tick：P50 ≤10 ms、P95 ≤14 ms、P99 在 15–25 ms 桶（97.4% 不超过 15 ms，0.07% 在 25–50 ms，最长 32.0 ms，0 次超过 50 ms 预算），扣掉抓 CPU 画像那 30 秒所在的采样段后分布不变；游戏服容器 CPU 最高 35%、内存 76–115 MiB（上限 512 MiB）；开发机与 slots-staging 共用，开跑前 1 分钟负载基线约 4.3，期间 3.4–8.6；过载守护（负载 ≥24、磁盘 ≥90%、游戏服内存 ≥435 MiB）未触发；结束后机器人全部下线。画像结论见 ISS-412
  - 完成标准：测试通过；P2-G04、P2-G06 用本工具的报告

- [x] **P2-D12 资产对账报告第一版**（M；依赖 P2-B02、P2-B06）
  - 依据：`07_qa/02`§5 末段、§5.1 的 BASE-B01、§13；`05_technology/02`§3 不变量、§4；`02_requirements/02`§6；FR-ASSET-001、FR-ASSET-002、FR-ASSET-003、NFR-OBS-002、NFR-OBS-003
  - 测试先行：
    - [x] `tools/reconcile`：对一个干净的夹具库报告零差异
    - [x] 逐项人为造错的夹具库都能被发现：实例出现在两个位置；实例没有位置；钱包余额不等于分录累计；余额为负；实例没有生成根事件；堆叠数量与账本不符；地面掉落已到期未销毁；回购条目已到期未清理
    - [x] 来源分类分开统计：自然、任务、商店、测试；测试来源不计入自然产出
    - [x] 灵石新增与回收按业务类型汇总；NPC 出售所得不计系统新增
    - [x] 报告带构建版本、配置哈希、对账时间范围
  - 实现：
    - [x] 命令行工具与 Markdown 报告；`make reconcile`；任何差异时退出码非零
    - [x] 部署后每日定时运行一次，差异写告警日志
  - 完成标准：测试通过；P2-G04 的对账用本工具出报告
  - 完成（2026-12-30，7039d59a，开发机 build 7039d59a）：工具在 `server/cmd/shj-reconcile`（Go 工具按惯例放 server/cmd），`make reconcile` 退出码 0 无差异、1 跑不成、2 用法错、3 有差异；连库测试 `make test-reconcile` 用临时 schema；全程只读事务（REPEATABLE READ + READ ONLY，回滚）。部署侧 compose `reconcile` 服务启动跑一次后每日一次，差异或失败写 `alerts.log`。开发机库首次只读对账 0 差异（实例 1370、钱包 636、分录 5545）。总指挥验收通过；三处口径的后续见 ISS-396（来源逐类归类、兽魂红线差异、独立宽限键 `reconcile.expiry_grace_ms`），进行中

- [x] **P2-D13 部署更新、埋点登记增量与资源清单增量**（M；依赖 P2-D08、P2-D12）
  - 依据：`06_data/03`§3–§7、§9、§13；`06_data/04`§12、§14；`docs/tasks/README.md`§8；`AGENTS.md`§11；NFR-MAINT-003、NFR-OBS-001、NFR-OBS-005
  - 测试先行：
    - [x] 事件登记清单增加本阶段事件：状态、治疗、掉落抽取、实例创建与移动、拾取、穿戴、钱包分录、商店购买与出售与回购、修为与节点、任务与奖励、教学、对白、导航、确认框
    - [x] 产生或消耗资产、货币、修为的事件缺来源分类时被拒
    - [x] 资源清单校验：本阶段配置引用的图标、精灵、预警资源都在清单里并有占位（CFG-CHK-011）
    - [x] 部署冒烟：迁移从 P1 的库前向执行；三张地图循环都在健康检查里；GM 端口仍然只在内网
  - 实现：
    - [x] 部署脚本支持多地图循环与新迁移；`make deploy` 后自动跑一次 `make reconcile`
    - [x] 资源清单登记：其余三门派 24 个技能图标、状态图标、22 个装备模板图标、材料与消耗品图标、青丘与黑水怪物精灵、服务 NPC 精灵与服务图标；缺图的用占位生成
    - [x] 三个新门派的角色精灵映射到 Flare 素材并登记许可
  - 完成标准：冒烟通过；`make assets-report` 列出本阶段资源的占位状态；试玩一遍后落盘文件里能查到 `wallet.entry.posted`、`loot.instance.picked`、`quest.reward.claimed`
  - 完成 2026-12-30：部署 2a5ae07a 冒烟 11/11（含“本阶段地图都在 running”），部署后对账无差异；`make assets-report` 共 1073 项、占位 299 项；开发机构建 b760a25b 上 `shj-bot chapter1 -potion-first` 走完 MQ101–MQ106（81:40）后，游戏服落盘目录 2026-12-30 当天 `wallet.entry.posted` 431 行、`loot.instance.picked` 1 行、`quest.reward.claimed` 12 行
  - 进展 2026-12-30（d/P2-D13，提交 18d401ec；整条不勾，待“试玩后落盘文件能查到三种事件”由总指挥验收）：
    - 事件登记：本阶段全部事件（状态、治疗、掉落抽取、实例创建与移动、拾取、穿戴、钱包分录、商店三种、修为与节点、任务与奖励、教学、对白、导航、确认框）此前已随 A、B、C 线登记，含 `combat.heal.applied`；补两条守卫测试：`TestP2D13PhaseEventsRegistered`（清单逐条在册）、`TestP2D13EmittedEventsAreRegistered`（扫服务端代码里全部事件名字面量，未登记的失败）。没有新增事件、没有新增字段，也就没有需前端同步的 `CLIENT_EVENT_NAMES` 改动。
    - 来源分类：新规则 `CFG-X-EVENT-SOURCE`（`gamedata/check/events_source.go`，`shj-cfg check` 读 `server/internal/telemetry/events.yaml`）；反例 `TestP2D13EventSourceMissingRejected`（六种）、正例 `TestP2D13EventSourcePresentPasses`、真实登记表 `TestP2D13RepositoryEventsHaveSourceClass`、未载入时说明原因 `TestP2D13EventSourceDisabledWithoutRegistry`。字段口径见 ISS-398①。
    - 资源清单（CFG-CHK-011）：范围清单加 `equipment_templates`（炼气、筑基 22 个）、`item_templates`（15 个）、NPC 按范围内地图覆盖；`resources` 登记 NPC 半身像 34、装备模板图标 22、材料与消耗品图标 6、区域妖王与精英怪精灵与图鉴 14、技能图标 6、三门派技能图标 24；`TestP2D13ScopeReachesEquipItemsNPCs`、`TestP2D13OutOfScopeRowsNotChecked`、`TestP2D13RepositoryScopeListsEquipItemsNPCs`（Go），`p2d13.test.ts`（清单登记表覆盖范围清单的每个资源）。`ASSETS_STRICT=1 make assets` 通过，缺图的由占位图工具生成（生成物不进 git）；`make assets-report` 列出占位状态。
    - 角色精灵：`data/assets/registry.yaml` 加 `CHR_ZYW/BCD/WLY_DEFAULT_SPRITE_V001` 映射 Flare 基础身体层，`ASSET_LICENSES.csv` 各一行（CC-BY-SA 3.0）；测试 `p2d13.test.ts` 的“three new classes”。
    - 部署：多地图循环与新迁移本就由游戏服按配置起、`persist` 的 `TestMigrationsForwardFromP1` 与冒烟的 P2 表检查已覆盖，不重做，补断言。新增 `deploy/smoke_maps.sh`（健康接口里范围清单的每张地图都在 running）、`deploy/post_reconcile.sh`（部署后对账：0 无差异、3 打印有差异不失败、其余失败不回滚）；`deploy.sh` 步骤加 `reconcile` 并打印 `expect_map`，`smoke.sh` 调地图检查；`deploy_test.sh` 加相应断言，原“部署步骤”期望由 `…up smoke` 改为 `…up smoke reconcile`。GM 端口不对外沿用原冒烟探测并加断言。
    - 阶段范围清单：其余三门派 24 个技能进 `skills`、`classes` 加 zyw、bcd、wly，门派技能 32/32；`CFG-X-SKILL-TELEGRAPH`、其余检查无阻塞。`stage_targets` 未动（地图 4/3、怪物 20/14、服务 NPC 34/22 仍告警）。

- [ ] **P2-D14 试验场：对象浏览器**（M；依赖 P1-D16、P2-D08）
  - 依据：`docs/architecture/test-range.md` 的 TR-11、TR-12、TR-13；`06_data/04`§2；FR-GM-002
  - 测试先行：
    - [ ] 目录接口列出本阶段已有的全部对象类型：技能、状态、装备模板、词条、材料、消耗品、任务物、怪物、掉落表、商店商品；支持按名称、编号、类型、境界筛选
    - [ ] 引用关系由配置加载器的引用图生成：任选 20 个对象，页面显示的“引用了谁”“被谁引用”与配置文件一致
    - [ ] “装上”“发给测试角色”“刷出来”只在试验场实例里生效，产物带测试标记
  - 实现：
    - [ ] 对象详情页：配置字段、预算检查结果、图标与表现预览、引用关系
    - [ ] 新增一种对象类型只需要登记它的目录定义，不改页面代码
  - 完成标准：从浏览器里搜到任意一件装备模板或一只怪物，两次点击内让它出现在试验场里

- [ ] **P2-D15 试验场：装备装配器、装配方案与仿真对比**（M；依赖 P2-D14、P2-B07）
  - 依据：`docs/architecture/test-range.md` 的 TR-07、TR-10、TR-18；`docs/architecture/combat-and-items.md`§3、§4；`02_requirements/07`§6、§15；FR-EQP-001、FR-EQP-002
  - 测试先行：
    - [ ] 按模板、品阶、资质、词条、强化等级拼出的装备通过与正式生成相同的预算复核；不合法的组合被拒并说明原因
    - [ ] 穿上、脱下后，属性来源页签（TR-15）显示的来源随之增减，面板与从未穿过时一致
    - [ ] 装配方案存取往返后逐字段相同；可导出、导入
    - [ ] `combattest` 夹具按装备造施法者（TR-07）并放开强制暴击与治疗期望（P1 结转，DEC-2026-139；强制暴击已有 `force_crit`，余下按装备造施法者与治疗期望；总指挥 2026-12-29 对账确认补入未勾项）
    - [ ] 仿真对比：同一装配与配置下，页面统计的每秒伤害与公式库仿真的偏差显示出来，超过门槛标红
  - 实现：
    - [ ] “装配”页签加装备：逐槽拼装、随机生成一批后挑选、一键穿满
    - [ ] 装配方案的保存、载入、导出、导入
    - [ ] 观测页签加“与仿真对比”
  - 完成标准：拼一套八槽装备穿上，属性来源明细里每一条都能对到具体的装备和词条

- [x] **P2-D16 资源包管线：序列帧帧表、WebP 与内容哈希文件名、皮肤覆盖、对象存储发布**（M；用户 2026-12-16 要求，暂停令例外）
  - 依据：`docs/architecture/assets.md` 全文（§3 目录、§4 帧表、§5 发布、§6 换皮）；`03_content/13`§2、§12、§13
  - 测试先行：
    - [x] `art/sprites/<ID>.png` 加同名 `<ID>.json` 打进资源包：清单条目 `type: "atlas"`、`file` 指图片、可选字段 `frames` 指帧表；清单 `version` 仍为 1（对账 2026-12-29：13231116 / `tools/placeholder` `atlas.test.ts`）
    - [x] 帧表校验：格子、锚点在格内、方向 8 个且按 S、SW、W、NW、N、NE、E、SE 排、动作列不越出图集宽度、图集尺寸是格子整数倍；任一不合格构建失败并指出 ID 与原因（对账 2026-12-29：13231116、07562dca / `atlas.test.ts`）
    - [x] 有 atlas 定稿的 ID 优先用定稿，没有的照旧用 Flare 或占位；只有 png 没有 json 的序列帧不当作正式图（对账 2026-12-29：13231116、dcabf9cf / `atlas.test.ts`、`p1d14.test.ts`）
    - [x] PNG 转无损带透明 WebP；文件名 `<ID>.<哈希8>.webp/json`，内容不变哈希不变；`manifest.json` 文件名不带哈希（对账 2026-12-29：13231116 / `webp.test.ts`）
    - [x] 皮肤：`art/_skins/<皮肤名>/` 打出 `packs/skins/<皮肤名>/manifest.json`，只含覆盖的 ID；规格（格子、锚点、方向、动作名）与基础资源不一致时报错；用测试数据里的皮肤目录证明（对账 2026-12-29：13231116、07562dca / `skins.test.ts`（测试数据皮肤 `fixtures/skins/xue`））
    - [x] 发布脚本 dry-run 列出上传顺序：先图片与帧表，最后 `manifest.json`；没配对象存储时照旧同域部署（对账 2026-12-29：13231116、cbe1255e / `publish.test.ts`、`deploy/deploy_test.sh`）
  - 实现：
    - [x] `tools/placeholder` 认帧表、转 WebP、带哈希文件名、皮肤清单（对账 2026-12-29：13231116）
    - [x] 部署脚本可选上传对象存储，地址与密钥只走环境变量，`.env.example` 写示例（对账 2026-12-29：cbe1255e / `deploy/deploy_test.sh`；`.env.example` 只写空占位）
  - 完成标准：狐灵定稿移入 `art/sprites/` 后 `make assets` 产出带帧表的 atlas 条目，游戏里不会被当成 Flare 格式的精灵；清单字段与帧表格式发给前端
  - 对账 2026-12-29：`atlas`、`publish`、`skins`、`webp` 四个 vitest 文件 63 条与 `deploy/deploy_test.sh` 本次复跑通过；主检出 `web/public/packs/manifest.json` 里狐灵 `MON_M101_DEFAULT_SPRITE_V001` 是 `type: atlas` 条目、带 `frames` 帧表；清单与帧表格式前端已对齐（P2-C21，07562dca）。任务框勾上

- [x] **P2-D17 青丘支线第一批：SQ103、SQ104 录入（只用现有目标来源）**（M；依赖 P2-D07；ISS-343，总指挥 2026-12-26 裁定提前到 P2：三道门槛期要有事可做；现在就做，不等事件源）
  - 依据：`03_content/08`§1、§2 SQ103、SQ104 两行；`03_content/11`§1、§2 两行、§7.1 SQ103 行（O01、O02 与 R01、R02）；`03_content/10`§3.1（任务 NPC 站位、叙事点 NP-QH-2、狐火迁徙三点）；`02_requirements/14`§5、§9；`02_requirements/25`§3.1（SQ103 QS-C、SQ104 QS-A）；`00`§3.4 QUEST-SIDE
  - 分类（ISS-343）：SQ103 = 交互 ×3（信纸）+ 交互（月祠界碑 NP-QH-2）+ 对话选择（程鹤，O01/O02）；SQ104 = 交互 ×3（狐火三点，静态交互点，不做动态迁徙事件）+ 击败 M102 ×4 + 交互（标出兽道）。目标都只用 KILL、INTERACT、CHOICE。SQ104 的接取前置“发现狐火林”是地标前置，`quest/quests.prerequisites` 只能写任务 ID，由 P2-B20 补；B20 之前 SQ104 临时只挂鹿青崖接取、不设地标前置（临时口径，待总指挥确认，B20 落地后补上前置）。SQ104 的“只用于导航的短路径标记”与 SQ103 的称号进度、SQ104 的万灵声望与图鉴记待发资格（同主线 AWAITING_SYSTEM 做法），不做表现
  - 测试先行：
    - [x] 两条任务的前置（SQ103 = MQ103 后；SQ104 见上，临时无前置）、kind SIDE、目标链与设计表一致，每条至少两种目标类型（`02_requirements/14`§9）
    - [x] 每个目标引用的地图、交互点、NPC、怪物存在（CFG-CHK-001、CFG-CHK-008）；交互点在 w01 可走到、不在阻挡里
    - [x] 两个奖励包取 QS-C、QS-A 档（数值取 `25`§3.1，按 `rules/econ` 核对），预算账户为 QUEST-SIDE 子账，至少 50% 价值绑定（`03_content/08`§1）
    - [x] 对白键 A01、M01、C01、P01 与 SQ103 的 O01/O02、R01/R02 齐全，全局唯一（`03_content/11`§7.1 自动检查的子集）
  - 实现：
    - [x] `quest/quests`、`objectives`、`dialogue_refs`、两个奖励包；w01 地图源加交互点（信纸三处、狐火三点、兽道标记点；改 w01 哈希按 `docs/architecture/world-projection.md` 走）
    - [x] 文案键请前端补中文（只登记键名，`docs/tasks/P2/C.md` 他方请求）
  - 完成标准：`make data-check` 通过；开发机 w01 能从程鹤、鹿青崖接取并完成两条支线，交付后背包、钱包、修为条都更新
  - 进度（2026-12-26）：两条支线录入 `quest/quests`（SIDE）、`objectives`、`dialogue_refs`、`reward_bundles`（`bundle_sq103` QS-C 20/8、`bundle_sq104` QS-A 30/12，QUEST-SIDE，按 `rules/econ` 绑定时核对；`ECO-REWARD-LEDGER-V1` 加 `quest_package.qs_a/qs_b/qs_c`，材料份额 0；Schema `package_id` 加 QS-A/B/C、待发资格加 `REPUTATION`）。待发资格：SQ103 `TITLE`（守信之人进度），SQ104 `REPUTATION`（万灵 QS-A 档）、`CODEX`（狐火图鉴）。w01 加 8 个交互点（信纸 3、月祠界碑、狐火 3、兽道），按 ISS-333⑧ 同一套摆放规则并从出生点可达（`mapbake` `w01_sidequest_test`），标记不是几何，navmesh_version 不变，哈希已更新。阶段范围清单 `quests` 加 sq103、sq104。SQ104 临时无前置（待总指挥确认，B20 补地标前置）。测试：`formal/p2d17_test.go`、`mapbake/w01_sidequest_test.go`、`cmd/shj-gameserver/sidequest_test.go`（开发库端到端两条走通，修为、灵石入账有 QUEST 分录，待发资格记 AWAITING_SYSTEM）。文案键已登记 `C.md` 他方请求
  - 后续（事件源落地后另起任务录入）：SQ101（等 P2-A18 护送）、SQ102（等 P2-A19 顺序交互）、SQ105（等 P2-A20、P2-A21）、SQ106（等 P2-A20 弱化妖卫、P2-B19 门派解释句；侧移避开扇形重击用现有 `mech_heavy_hit_dodged`）、SQ107（等 P2-A19、P2-B20）

- [x] **P2-D18 青丘支线第二批：SQ102、SQ107 的按顺序交互组与任务录入**（M；依赖 P2-A19（已合入）；SQ107 的自动接取还依赖 P2-B20；ISS-343，总指挥 2026-12-26）
  - 依据：`03_content/08`§2 SQ102、SQ107 两行；`03_content/11`§2、§7.1 对应行；`03_content/10`§3.1；`02_requirements/25`§3.1（SQ102、SQ107 均 QS-B）
  - 测试先行：
    - [x] 两条任务的前置、目标链、奖励档与设计表一致；交互组（`quest/interact_groups`）的交互点存在于 w01、属于且只属于一组，顺序错误按设计取 RESET 或 REFUSE
    - [x] 开发库端到端：按顺序完成交互组推进 MECHANIC 目标，顺序错误按组配置处理
  - 实现：
    - [x] `quest/interact_groups` 正式行、两条任务与奖励包；w01 地图加所需交互点（改哈希按 `docs/architecture/world-projection.md`）
    - [x] 新文案键先发前端，与前端文案提交同批合入（前端 84af5e72、0e0e4939）
    - [x] SQ107 的断尾石自动触发等 P2-B20；B20 之前可先录任务本体，接取方式按临时口径登 ISSUES
  - 完成标准：`make data-check` 通过；开发机 w01 能完成 SQ102（SQ107 在 B20 落地后）
  - 进度（2026-12-27）：`quest/interact_groups` 两组正式行 `grp_sq102_lamps`（4 盏灯，`mech_sq102_lamps_lit`）、`grp_sq107_mirrors`（3 面铜镜，`mech_sq107_mirrors_aligned`），都 RESET（SQ107 照 08§2“错序只重置镜面”；SQ102 设计没写错序处理，取同样的 RESET，待总指挥确认）。两条任务录入 `quest/quests`（SIDE）、`objectives`（目标链按 P2-B21 门控：SQ102 松脂 ×3 → 灯座 → 点灯 MECHANIC；SQ107 水面月影 → 铜镜 MECHANIC → 旧路标）、`dialogue_refs`（SQ102 阿绫 A01、C01；SQ107 没有 NPC 屏，A01/M01/C01 是目标提示）、奖励包 `bundle_sq102`、`bundle_sq107`（QS-B 25/10，按 `rules/econ` 绑定时核对；08 号写明青石砂，按 25§3.1 给 1 份炼气炼器材料 `mat_ref_lq` 绑定；壁画图鉴、旧路图鉴记 AWAITING_SYSTEM）。SQ107 照 P2-B20：无接取 NPC、`accept_trigger_landmark_id: lm_qh_duanwei`、前置 MQ103、完成即交。SQ102 设计前置 SQ101（未录），临时取 MQ102（SQ101 的前置），待 SQ101 录入改为 `[sq101]`。w01 加 13 个交互点（松脂 3 在 SP-QH-A 外沿，灯座与 4 盏灯在月照古祠外沿，SQ107 五点在断尾石旁；设计没给坐标，摆放规则见 `mapbake/w01_sidequest2_test.go`），标记不是几何，navmesh_version 3 不变，哈希已更新。阶段范围清单加 sq102、sq107。测试：`formal/p2d18_test.go`、`mapbake/w01_sidequest2_test.go`、`cmd/shj-gameserver/sidequest2_test.go`（开发库：SQ102 错序重置后按序点灯交付；MQ103 完成后走进断尾石自动接到 SQ107，错序重置、按序完成后自动交付）。文案键已登记 `C.md` 他方请求。SQ104 的“发现狐火林”地标前置按 ISS-364（总指挥 2026-12-27）补上：狐火林标记 `lm_qh_huohuolin` 启用、占地半径 8→0.4 米（树冠无实体占地，发现半径仍是 `world/landmarks` 的 8 米），加 `world/landmarks` 行，SQ104 `prerequisite_landmark_ids: [lm_qh_huohuolin]`，ISS-343 临时口径取消。SQ102 灯位按 ISS-364②（总指挥 2026-12-28）：灯座与 4 盏灯挪到古祠东侧，灯座 (186,148)，灯 1–4 按月相由缺至圆往东北排开 (192,146)、(192,134)、(191.5,128)、(197.5,127)；只这一组离古祠上限放宽到 25 米（其余交互点仍 20 米），其余规则不变，并加了逐条规则的距离测试 `mapbake/w01_sq102_lamps_test.go`（离刷怪点按点半径 + 怪池最大仇恨半径 + 5 米，离妖王场地边界 ≥5 米）。w01 哈希已更新，navmesh_version 3 不变

- [x] **P2-D19 青丘支线第三批：SQ105、SQ106 的个人任务单位、持续观察与门派视角录入**（M；依赖 P2-A20、P2-A21、P2-B19（均已合入）；ISS-343、ISS-365、ISS-367，总指挥 2026-12-27 排期）
  - 依据：`03_content/08`§2 SQ105、SQ106 两行；`03_content/11`§2、§7.1–§7.2 对应行（SQ106 的 V01–V04）；`03_content/10`§3.1、§6；`02_requirements/25`§3.1（奖励档按设计表）
  - 测试先行：
    - [x] 两条任务的前置、目标链、奖励档与设计表一致；`quest/personal_units` 两行（SQ105 残像 MECHANIC、SQ106 弱化妖卫 KILL）、`quest/observations` 一行与 SQ105 同一 mechanic_event_id；个人单位模板带 `quest_personal`、不在任何刷新池；SQ106 门派视角屏四句齐全
    - [x] 开发库端到端：SQ105 走进触发圈生成残像、持续观察满时长交 MECHANIC 完成，出手或走出距离中断不计；SQ106 生成弱化妖卫、击败计 KILL，听取本门派一句计 CHOICE，四个门派都能完成
  - 实现：
    - [x] 个人单位模板、`personal_units`、`observations`、两条任务与奖励包、SQ106 的 `faction_views`；w01 需要的 EVENT 触发标记（改哈希按 `docs/architecture/world-projection.md`，后端自行批准后报总指挥）
    - [x] 新文案键（含 `loc.dialogue.sq106.v01`–`v04`）先发前端，与前端文案提交同批合入
  - 完成标准：`make data-check` 通过；开发机 w01 能完成 SQ105、SQ106
  - 进度（2026-12-28）：两条任务录入 `quest/quests`（SIDE；SQ105 白砚接交、前置 MQ104，SQ106 闻溪照接交、前置 MQ105）、`objectives`（P2-B21 门控：SQ105 刻痕 INTERACT → 观察 MECHANIC `mech_sq105_echo_watched`；SQ106 三处破坏 INTERACT → 顾长林、阿绫各一屏 CHOICE → 门派视角 CHOICE → 避开重击 MECHANIC `mech_heavy_hit_dodged` 与击败 KILL `m104_sq106`）、`dialogue_refs`（A01、C01；SQ106 顾长林 T01、阿绫 T02 两屏与门派视角屏 `dlg_sq106_v`，按 ISS-368 挂在阿绫处，四句 V01–V04 按门派下发，确认按钮 `loc.dialogue.ch1.nod`）、奖励包 `bundle_sq105`、`bundle_sq106`（QS-A 30/12，按 `rules/econ` 绑定时核对，材料 0；兽魂碎片 ×1 记新增待发种类 `SOUL_FRAGMENT`，图鉴修订 CODEX、剑穗外观 COSMETIC 记 AWAITING_SYSTEM）。个人单位模板 `m106_sq105`（RARE、节点 3、仇恨 0）、`m104_sq106`（ELITE、节点 1，技能照 m104 复制一份 `n01_slash_m104_sq106`、`e01_m104_sq106`，重击带 `feel.hit_heavy`）带 `quest_personal`、不进刷新池；`quest/personal_units` 两行（触发 6 米、离开 20 米）；`quest/observations` 一行（`m106_sq105`、野外 `m106`，15 秒，8 米）。w01 加交互点 `int_qh_sq105_scar` (69,84)、`int_qh_sq106_damage_1..3` (150,79)、(157,74)、(164,70) 与 EVENT 触发标记 `ev_qh_sq105_echo` (57,93)、`ev_qh_sq106_guard` (160,62)，距离测试 `mapbake/w01_sq105_sq106_test.go`（触发圈边、要打的弱化妖卫连离开圈边离刷怪点 ≥ 点半径 + 怪池最大仇恨半径 + 5 米，离妖王场地边 ≥5 米，离精英点圆心 ≥16 米，残像离断尾石 ≤20 米）；标记不是几何，navmesh_version 3 不变，哈希已更新。顾长林补一条 QUEST 服务 `svc_qh_03_quest`（世界只在够得着 QUEST 服务时受理对话选项）。schema：CHOICE `options` 至少 1 项（原 2，门派视角屏只有一个确认）；`entitlement_kind` 加 `SOUL_FRAGMENT`。阶段范围清单加 sq105、sq106 与两个模板。测试：`formal/p2d19_test.go`、`mapbake/w01_sq105_sq106_test.go`、`cmd/shj-gameserver/sidequest3_test.go`（开发库：SQ105；SQ106 四个门派各建角色完成、各看到本门派一句）、`sidequest3_world_test.go`（整进程：进圈生成残像，出手中断 CAST、走出 8 米中断 OUT_OF_RANGE 均不计，观察满 15 秒完成；听取解释后进圈生成弱化妖卫，击败计 KILL）。待总指挥确认：①坐标与触发、离开、观察半径设计都没给；②“弱化”幅度没给，只取节点 1（野外 EL-QH-1 为节点 2）；③残像是否主动攻击没写，取仇恨 0；④设计“先侧移再击败”服务端不强制：锁定的目标不进世界等待列表，击败若以避开为前置弱化妖卫就不会出现，两者都只以听取解释为前置（P2-A20 与 P2-B21 的组合缺口；ISS-369 总指挥 2026-12-28 裁定不强制顺序。先击败后躲避不会卡死：躲避事实 `mech_heavy_hit_dodged` 不带施放者，玩家躲开任何怪物的重击（`feel.hit_heavy`，含野外 m104 的 E01）都算，玩家技能的重击不算（ISS-369④ 选 B），见开发库测试 `TestP2D19SQ106KillBeforeDodgeOnDevStores`）；⑤顾长林、阿绫两屏台词 11§2 没有，T01、T02 键待补文案；⑥顾长林 24§4 只列商店，补的 QUEST 服务待确认；⑦新模板的精灵图集暂无，客户端走占位图

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-02 | C 线（经总指挥） | 教学 HUD 元素枚举已加 `loot`（拾取列表，共 13 个，`data/schema/quest/tutorial_steps.schema.yaml`、`world_progress.proto` 注释同步）。录入强制教学正式数据时，第 3 步“拾取并穿戴”的 `hud_elements` 要放出 `loot` | 待处理（随教学数据录入） |
| 2026-12-08 | 后端（经总指挥） | 教学 HUD 元素枚举再加 `chat`（聊天框）、`exp`（经验条），共 15 个（schema 与 `world_progress.proto` 注释同步）。录入强制教学正式数据时，各强制步骤的 `hud_elements` 默认都放出 `chat` 与 `exp` | 待处理（随教学数据录入） |
| 2026-12-09 | 后端（ISS-276，总指挥裁决） | 录正式 `world/portals`（P2-D05）时，`blocked_states` 只填已在出口阻挡注册表登记的状态（现只有 `IN_COMBAT`），填未登记的状态服务启动即失败。其余禁止状态（`02_requirements/24`§6.2）由各系统建好时在同一笔提交里登记并补配置，见下方“待补出口阻挡状态”清单 | 待处理（随 D05 地图录入） |
| 2026-12-09 | 后端（ISS-274①、ISS-279，总指挥裁决） | 地图配置将加回城方式 `recall_mode`（CAMP、IN_CITY、FORBIDDEN，每张图必填：营地图 CAMP 并填 `camp_point_id`，山海城 IN_CITY，洞天与赛场 FORBIDDEN）与营地落点字段 `camp_point_id`（A 线加 schema 与跨表校验：必须在安全区内）。录地图（P2-D05）时，每张有营地的图都填上营地落点；山海城不填（在城里回城被拒）。字段落地前回城暂用离角色最近的复活点 | 待处理（字段落地后随 D05 录入） |
| 2026-12-09 | 后端 A 线（ISS-279① 落地） | `world/maps.recall_mode` 已加（schema 与跨表校验：CAMP 必须填 `camp_point_id`）。过渡做法（后端协调定，总指挥同意）：字段暂可省略，省略时一律按 CAMP 语义（配了营地落营地，没配落最近的复活点），不看 `scene_type`，世界加载时每张没填的图记一条带 `map_id` 的告警；IN_CITY、FORBIDDEN 只认显式配置。请 D05 录地图时给每张正式地图填 `recall_mode`（山海城 IN_CITY；营地图 CAMP 并填 `camp_point_id`；洞天、赛场 FORBIDDEN）。**全部正式地图填好以后，把 `recall_mode` 改为必填（ISS-279）**，并去掉世界的缺省与告警 | 待处理（随 D05 地图录入） |
| 2026-12-08 | 后端（ISS-273⑤，总指挥裁决） | 录地图（P2-D05）时，每个区域出口的落点 `arrival_point_id` 放在对端出口旁、对端出口触发圈之外，防止落地后马上被传回去。A 线会加跨表校验：落点与对端出口触发圈的距离必须大于 0，不满足 `make data-check` 失败 | 待处理（随 D05 地图录入） |
| 2026-12-02 | B 线（P2-B17） | 请在 `gmapi` 加置位与清除账号 `is_test` 的接口（运营口令下，写审计日志），须在任何资产发放之前接上。读取一律经 `IsTestAccount`（`persist/accountdb.Store`，接口 `asset/eligibility.TestAccounts`），不要另写查询；写入需要的仓储方法由 B 线提供，请在 `B.md` 他方请求说明签名。机器人建号路径（`account.ProvisionBot`）已由 B17 置位，不需要再做 | 待处理 |
| 2026-12-02 | B 线（P2-B17，**下次部署前必须处理**） | P2-B17（84aa513c）起玩家注册拒绝 `bot_` 前缀（回 `ACCOUNT_NAME_TAKEN`）。`shj-bot` 仍有两处走玩家注册接口建 `bot_` 账号：`provision.go` 的 `provisionOne`（会把 `ACCOUNT_NAME_TAKEN` 当作“已注册”，接着登录失败）与 `suites.go` 的 `scriptRegister`（`TestBotFullScript` 等连开发机套件第一步注册）。开发机部署含 B17 的服务端后这两处会失败。请改为只走 GM 批量建号（`gmprovision.go` 的 `fillViaGM`，`ProvisionBot` 已置 `is_test`），或在脚本里把“注册”一步换成从账号池取已建好的账号 | 已完成（2026-12-02）：`shj-bot provision` 只走 GM 批量建号（去掉 `-gm`、`-share-pct` 与注册路径，没有 `SHJ_GM_KEY` 报错退出，不回退到玩家注册）；`fullScript` 不再注册；连开发机套件的账号由 `fresh` 经 GM 建号（也需 `SHJ_GM_KEY`）。`shj-bot run -register` 已去掉玩家注册路径：带 `-register` 报错并提示用 `provision`，账号池不够时同样提示先 `provision` |
| 2026-12-02 | B 线（P2-B01） | 请在 `telemetry/events.yaml` 登记 `asset.instance.created`（instance_id、template、quality、binding、lineage、source_ref、source_type、map_id、vein_tax_right）、`asset.instance.moved`（instance_id、from_location、to_location、quantity、owner_before、owner_after）、`asset.instance.destroyed`（instance_id、reason、outputs、case_id），类型 BUSINESS，生产者 B 线资产内核（`06_data/03`§5）。`asset/instance` 已按这些字段名生成事件并在提交后由调用方发出（P2-B03 接 Sink）；字段名或类型有出入请在 `B.md` 他方请求说明 | 待处理 |
| 2026-12-02 | B 线（P2-B02） | 请在 `server/internal/telemetry/events.yaml` 登记 `wallet.entry.posted`（`06_data/03`§6；type business，producer server，subject character 或 account）。`asset/wallet` 已按下列字段发出：`entry_id`、`wallet_owner_id`、`amount`、`balance_before`、`balance_after`（int）；`wallet_owner_type`（CHARACTER/ACCOUNT/GUILD/ESCROW/SYSTEM）、`sub_account`、`currency`、`direction`（CREDIT/DEBIT）、`business_type`、`business_id`、`leg`、`counterparty`、`map_id`、`source_class`（string，后四个与 `sub_account` 可为空串）；信封带 `request_id`、`root_event_id`、角色 ID（角色钱包）、账号 ID，测试账号与 `GM`/`TEST` 来源置测试标记。未登记前 Sink 会拒绝，钱包只记告警、账本不受影响 | 已完成（12f3eb72，2026-12-09，B 线代登记，与 ISS-275① 补充、ISS-278 同一提交）：BUSINESS、producer service、subject account（角色钱包与账号钱包的分录都带账号），字段照 `entryEvent` 实际发出的 15 个，测试 `wallet.TestEntryPostedRegistered`。P2-B12 的 SINK 分录与 `sink_subclass` 推到 main 时由 B12 补登记 |
| 2026-12-02 | B 线（P2-B03） | 请把资产事务的两个工程参数录入配置并给 B 线一个绑定（与其他 `asset_tx.*` 同一参数集，ISS-039 的做法）：`asset_tx.commit_timeout_ms` = 5000（`05_technology/01`§4.1 有值）；结果保留期 `asset_tx.result_retain_ms`（设计无值，ISS-245 待裁决，建议 7 天 = 604800000）。执行器 `asset/tx.NewExecutor` 把两者作为必填 `tx.Config`，代码不写值；装配（P2-B04）从绑定读。另：GM 给正式账号补发灵石只能走 `COMPENSATION` 来源并带工单号与审计记录引用（`wallet.Posting.TicketID`、`AuditRef`，缺任一被拒，DEC-2026-166），`GM` 来源只能给测试账号；GM 发放接口请按此传参 | 待处理 |
| 2026-12-09 | B 线（P2-B12） | 正式区域传送数据：①录 `npc/transport` 正式行（24§6.1：营地间与山海城驿站的路线；回山海城 `r_source: FIXED_ONE`、`discovery_required: false`，山海城默认可达；去营地 `DESTINATION_REGION`、`requires_landmark_id` 填该营地界碑）。P2-B12 新增必填 `currency_id`（`spirit_stone`）与 `risk_id`（指向新表 `world/risk_levels`，六档 `safe`、`field`、`huang`、`xuan`、`di`、`tian`，已录）；`risk_id` 取目的地图的场景风险（ISS-280②）：去营地的路线填 `field`（营地所在图是普通野外），回山海城填 `safe`；`cost` 引用参数集（如 `param:NPC-TRANSPORT-V1/base_cost`，`_amount` 50，24§6.1）。②`world/regions` 新增字段 `region_realm`（指向 `realm/realms`），ISS-280① 起**每个区域必填**（Schema 必填，服务启动绑定时也查）；B 线已按 24§6.1 的价目填入 `data/config/world/regions.yaml`：青丘 `lianqi`、黑水 `zhuji`、赤炎 `jindan`、赤炎深境 `yuanying`、昆仑 `huashen`，请 D06 复核。③`spawn_id` 是目的地图的出生点，落点即它的坐标。④`npc/shops` 的 TRANSPORT 服务行新增 `route_ids`（ISS-280⑤）：TRANSPORT 必填且非空、其他类型不得有，列表只列这些路线、按其顺序，不回退成全部路线；D06 录正式 TRANSPORT 服务行时请填（青丘驿的 `route_ids` 由总指挥补）；营地的界碑实体若作传送入口，同样录成 TRANSPORT 服务行（ISS-281），传回山海城的固定费用是单独一行路线（`FIXED_ONE`，见 `npc/transport` 样例）。现有正式 `npc/shops` 没有 TRANSPORT 行，不受影响 | 待处理（随 P2 传送数据录入） |
| 2026-12-16 | 后端（w01 布局 v3，总指挥裁定） | **程鹤 `npc_qh_05` 区域传送挪进 W02/TOWN-01 白盒任务**：按 NPC 服务专项 §4 给程鹤加 TRANSPORT 服务，目标只开山海城 TOWN-01 与黑水泽 W02；需要两张图的 `world/maps` 行与地图源、`npc/transport` 路线、NPC-TRANSPORT-V1 参数，以及“另一端未建好”时的“未开放”状态与拒绝原因码（现在没有）。w01 v3 不带，哈希不受影响（传送是 NPC 配置，不进烘焙） | 待做（随 W02/TOWN-01 白盒） |
| 2026-12-26 | A 线（P2-A12b） | P2-D10 `tools/lootcheck` 的离线模式请覆盖区域妖王（及以后的洞天、团队首领）：用游戏服同一组归属策略（`world/lootbind.go` 的 `lootPlanner`，含 CONTRIBUTION）驱动 `world/loot.Planner`，跑 100 万次固定种子死亡；除装备、兽魂、材料成功率与品阶池外，加一格“共享池获得者”：给定冻结贡献（如两名达标者 75%/25%），每件实例归各达标者的频率应等于贡献权重 max(贡献,1)/Σ（ISS-339 临时口径），灵石修为总额等于单人时的总额（不随人数复制）。A12b 的完成标准等本工具出“与基线一致”；在工具做好前 A 线用 `shj-sim loot` 和临时脚本核对过（见 `A.md` P2-A12 进度） | 已完成（2026-12-26，P2-D10：离线模式含区域妖王、共享池获得者格与单人总额比对，100 万次给出“与基线一致”） |
| 2026-12-26 | 后端（ISS-343，总指挥 2026-12-26 要求登记） | **青丘 7 条支线 SQ101–SQ107 提前录入（待总指挥排期，现排在 P7-D06）**。第一章机器人实测三段境界门槛之间没有内容可做（`docs/reports/chapter1-pacing-2026-12-26.md`）。设计里的青丘支线（`03_content/08`§2 目标链与前置、`03_content/11`§2 与 §7.1、§7.2 对白与选项、`02_requirements/25`§3.1 奖励档）前置挂在 MQ102、MQ103、MQ104、MQ105 之后，正好填三段门槛：SQ101 猎户与狐祠（顾长林，MQ102 后，QS-A）、SQ102 祠灯不燃（阿绫，SQ101 后，QS-B）、SQ103 驿卒的第二封信（程鹤，MQ103 后，QS-C）、SQ104 狐火迁路（鹿青崖，发现狐火林，QS-A）、SQ105 断尾并非祭品（白砚，MQ104 后，QS-A）、SQ106 一剑之前（闻溪照，MQ105 后，QS-A）、SQ107 月影照错门（断尾石自动触发，MQ103 后，QS-B）。请录 `quest/quests`（kind SIDE）、`objectives`、`dialogue_refs`、七个支线奖励包（QUEST-SIDE 子账；青丘 QS-A 修为 30 灵石 12、QS-B 25/10、QS-C 20/8，合计修为 190，按 `rules/econ` 核对），图鉴、称号进度、声望、外观、兽魂碎片记待发资格；任务 NPC 阿绫、鹿青崖、闻溪照站位按 `03_content/10`§3.1。需要 A/B 线补事件源的目标（护送、按顺序交互与错序重置、个人任务单位与持续观察、按门派显示一句、弱化妖卫战）先录可做的部分，缺的在 ISS-343 下登记 | 已排期（总指挥 2026-12-26 裁定提前到 P2）：不需要新事件源的 SQ103、SQ104 现在录，见 P2-D17；其余五条等 A 线 P2-A18–A21、B 线 P2-B19、P2-B20 的事件源，落地后另起录入任务 |

## 待补出口阻挡状态（ISS-276）

正式出口配置先只填已登记的状态。下列状态由所属任务在登记注册表的同一笔提交里补进 `world/portals` 的 `blocked_states` 并勾掉（`docs/tasks/README.md` §6 第 6 条）。

- [x] 战斗中 `IN_COMBAT`：P2-A14（67c1e51c 已登记）
- [ ] 灰名：P4-A04 灰名、正当防卫与罪恶生成（同时补回 `npc/recall_rules.yaml` 两行的 GRAY_NAME，988f6b99 暂删）
- [ ] 红名：P4-A05 红名档位的世界侧效果（同时补回 `npc/recall_rules.yaml` 归营符行的 RED_NAME）
- [ ] 洞天内：P4-A12 洞天入场与会话的世界侧
- [ ] 撤离读条：P4-A13 撤离读条
- [ ] 携带待结算战利品：P4-A12（洞天会话；归属待该任务开工时确认）
- [ ] 赛事中：P6-A01 战场实例生命周期（约战 P6-A08 同用）
- [ ] 护送关键 NPC：P6-B14 游侠委托（正式护送内容 P7）
- [ ] 交易事务中：P5-A01 直接交易的世界侧判定
- [ ] 地图关闭迁移中：P9-B16 维护窗口与优雅停服
