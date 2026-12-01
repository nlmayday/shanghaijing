# P1 能走能打

## 目标

把 P0 的公式库、配置加载器、客户端世界原型接成一个联网游戏：玩家注册、登录、创建剑修角色，进入青丘外围白盒地图，用摇杆或点地移动，放技能打怪，怪物会追击、攻击和回位，死亡后在营地复活。两个浏览器能互相看见。GM 试验场可以刷怪、放木桩、改属性、看逐次伤害明细。

本阶段不做任何资产：没有掉落、背包、货币和修为，角色固定在境界节点 1。

本阶段各文件里的“tick”指世界循环执行一次，初始为每秒 20 次。

## 范围

### 做什么

- 服务端世界循环（每秒 20 次、一张地图一个顺序执行的循环、命令队列）、米制移动与位移校验、地图阻挡与导航网格、可见范围、战斗运行时（普攻、技能施放状态机、预警、命中判定、伤害结算）、剑修 8 个主动技能与两条功法的炼气节点被动、三种青丘普通怪的模板、刷新和行为、死亡与基础复活。
- 账号注册登录、会话与票据、WebSocket 网关、角色创建与列表、进入世界、角色世界状态存档、顶号与断线重连。
- 登录、建角、选角界面；世界接入真实服务器；HUD；技能指向与预警；死亡复活界面；重连提示。
- P1 配置、地图烘焙工具、GM 试验场第一版及其服务端接口、机器人、埋点发送接口与本地落盘、部署到开发机。

需求编号：FR-ACC-001、FR-ACC-002、FR-ROLE-001、FR-NET-001、FR-NET-002、FR-WORLD-001、FR-MOVE-001、FR-MOVE-002、FR-AOI-001、FR-MAP-001、FR-CBT-001、FR-CBT-002、FR-CBT-003、FR-MOB-001、FR-MOB-002、FR-SPAWN-001；非功能需求 NFR-PERF-001、NFR-SEC-001、NFR-SEC-002、NFR-SEC-003、NFR-SEC-005、NFR-UX-001、NFR-UX-003。

### 明确不做

- 资产内核、背包、装备、掉落、货币、修为、境界成长、任务、商店（都在 P2）。角色创建时不发任何初始物品，CORE-001 里“初始资产”一项留到 P2 验收。
- 体修、丹修、御兽的技能（P2）。角色创建界面四个门派都展示，数据结构按四门派建，但只有剑修可以创建。
- 控制、递减、驱散、治疗、五秒恢复预算、派生触发上限（P2）。P1 的效果运行时只做剑修和三种青丘普通怪用得到的五种：护盾、霸体、门派资源态（破绽、剑气）、地面持续区域、挂在目标身上的持续伤害（幼蛇的毒）。
- 筑基及以上的功法节点被动（P2 及以后）。
- 精英、稀有怪、区域妖王（P2）。
- 玩家之间的伤害、攻击模式、罪恶、死亡损失、复活保护（P4）。P1 到 P3 玩家互相不能造成伤害。
- 分线、组队、聊天（P4 及以后）。P1 的青丘外围只有一条线。
- 断线后的战斗滞留（P4）。P1 断线后角色立即存档并离开世界。
- 实名与防沉迷（P8）。账号表按账号专项的字段建好，实名校验留成接口，开发环境注入直通实现。

### 依赖 P0 提供

以下按 P0 实际交付写明位置（P1-S00 于 2026-11-29 对照代码核对）：

- 公式库 `server/internal/rules/attr`、`rules/combat`、`rules/skill`：属性聚合（`attr.Aggregate`）、攻击采样、防御与暴击、最终伤害与结算顺序（`combat.ResolveHit`、`combat.OrderKey`）、护盾、受击窗口（`combat.InWindow`、`combat.Expired`）、冷却与普攻间隔底线（`skill.FinalCooldown`、`skill.CooldownEnd`、`skill.BasicInterval`）、技能合同校验（`skill.ValidateContract`）、灵力消耗，以及它们的 `TC-*` 回归测试；数值类型与取整合同 `rules/num`。参数由 `server/internal/gamedata/bind` 从正式配置生成。
- 战斗时间轴仿真内核 `server/internal/rules/combat/timeline`（`timeline.Run`、`timeline.Mechanics`；正式配置经 `gamedata/bind.Timeline` 绑定），矩阵装配 `rules/combat/matrix`。P1 的战斗运行时复用其中的技能合同解释与功法机制代码，不另写一份。仿真工具 `server/cmd/shj-sim` 与 `server/internal/sim`（`make sim-combat`、`sim-loot`、`sim-graduation` 等，报告写到 `reports/`）。
- `platform` 的时钟（`platform/clock`）、三条随机流（`platform/rng`）、ID（`platform/id`）、结构化日志（`platform/log`），以及禁用调用检查（`shj-check forbid`，`make check-forbid`）与导入方向检查（`shj-check imports`，`make check-imports`）。
- 26 个配置域的 Schema（`data/schema`）、配置加载器 `server/internal/gamedata`（全量校验后原子替换，记录配置哈希）、校验器 `gamedata/check`、命令行 `server/cmd/shj-cfg`、`make data-check`（含试验场用例与装配方案的 Schema 校验）。P0 已录入并校验了公式要用到的正式数据（门派、32 个技能的数值字段、境界节点、怪物数值模型等）。本阶段要用的域：`world/spawn_groups` 已有青丘三个池的刷新窗口与预算行（`map_id`、`points`、`alive_limit` 留空）；`world/maps`、`pk/respawn_rules`、`govern/anti_cheat_rules`、`account/names`、`account/slots` 只有 Schema 没有数据；`world_runtime`、`net` 没有 Schema（ISS-039）；`skills` 的 Schema 没有 `behavior_id`，`status`、`manuals` 的 Schema 没有 `icon_id`。
- `proto/shj/v1/common.proto` 的公共信封（`Envelope`、`ErrorCode`、`ErrorReply`）、握手与心跳消息，协议生成步骤 `make gen`（buf，Go 生成到 `server/internal/gen`，TypeScript 生成到 `web/src/gen`、`ops/src/gen`）；`gm_calc*.proto` 是数值工作台的接口。
- 仓库脚手架、`make check`、`make gen`、`make deploy`、`make e2e`、持续集成（`make ci`）、开发机端口分配（`deploy/PORTS.md`，18000–18999）。`make check` 的基准回退一步机制已在（`make bench`、`make bench-baseline`、`shj-check bench`，回退超过 20% 失败），但仓库里还没有 `tools/bench/baseline-<平台>.txt`，目前跳过（P1-D13 补基线）。P0 已有的基准：`rules/combat.BenchmarkResolveHit`、`rules/attr.BenchmarkAggregate`、`platform/rng.BenchmarkCombatDeriveAndDraw`、`timeline.BenchmarkDuel120s`、`timeline.BenchmarkManuals60s`、`gamedata.BenchmarkLoadAll`。
- 持久化骨架 `server/internal/persist`（迁移框架 `migrate.go`、连接 `conn.go`、集成测试用的临时 schema 与键前缀 `persisttest`）。迁移目录只有 `00001_migration_meta.sql`，P0 没有建任何业务表。
- 客户端脚手架、`tokens.css`、通用控件 `web/src/ui` 与样张页、资源清单与占位图管线（`tools/placeholder`、`tools/assetpack`、`make assets`）、PixiJS 世界原型 `web/src/world`（本地假数据：投影 `projection.ts`、镜头与场景镜头系数控制 `camera.ts`、`camera-zoom.ts`、白盒场景 `scene/`、摇杆与键盘输入 `input/`、0.5 米网格寻路 `movement/navgrid.ts`、画面常量 `render-config.json`）、网络层骨架 `web/src/net`（连接状态机、编解码、`request_id`、重连参数 `reconnect-policy.json`）、文案表 `web/src/i18n`、包体积预算检查（`web/budget.config.json`：首屏 120 KB、世界 350 KB、面板 40 KB，P0 世界模块实测 185.9 KB）。
- 数值工作台（`server/cmd/shj-workbench`、`server/internal/gmapi/calc`、`ops/` 的计算页，`make workbench`）与部署骨架（`deploy/deploy.sh`）。
- 本阶段新增的命令由任务提供：`make maps`（P1-D02）、`make run`（P1-D11）、`make range`（P1-D15）、`make load-p1`（P1-D13）、`make telemetry-tail`（P1-D10）。

如果 P0 实际交付与上面不一致，在 P1-S00 里调整本阶段任务。

## 合同任务

合同任务由主持人完成，全部勾完后四条线才开工。每条都要提交可编译的空实现和生成代码。

- [x] **P1-S00 复核本阶段任务**（S）
  - 依据：`docs/tasks/README.md`§3；P0 阶段门禁的实际结果
  - 实现：
    - [x] 对照 P0 实际交付的包名、接口和命令，修正本阶段各任务里的包路径与依赖
    - [x] 确认“范围”一节列出的需求编号都落在至少一条任务的“依据”里
    - [x] 复核各任务完成标准里的性能阈值（世界循环、可见范围、移动校验、伤害结算），按开发机实测改成可达到的初始值
    - [x] 对下面“待裁决项”逐条给出结论，需要改设计文档的登记到 `docs/tasks/ISSUES.md`，结论回写到受影响的任务
  - 复核结果（2026-11-29）：
    - 范围一节 16 个功能需求与 7 个非功能需求都已落在至少一条任务的“依据”里，没有遗漏；`tools/task_coverage.py` 第 3、4 项检查通过。
    - 性能阈值：P0 只有公式层基准（Apple M4 Pro 12 核本机实测：`rules/combat.BenchmarkResolveHit` 约 0.27 微秒、零分配；`platform/rng.BenchmarkCombatDeriveAndDraw` 约 0.18 微秒、1 次分配 112 字节；`rules/attr.BenchmarkAggregate` 约 36 微秒、10 次分配；`timeline.BenchmarkDuel120s` 约 2.6 毫秒），没有世界循环、可见范围、移动校验的实测，也没有开发机上的基准。有实测依据的两处改了：P1-A11 的零分配放宽为“不超过随机流派生的 1 次”，P1-A08 加“属性聚合只在来源变化时重算，不进 tick 热路径”。其余阈值保留原值，各任务里注明“P1 首次实测后复核”（ISS-046）；P1-D13 生成基准基线并把实测值写进负载报告，复核结果记入下面的合同变更表。
  - 已裁决项（写任务时发现的待裁决项，总指挥已裁决，DEC-2026-106，用户可否决；任务按裁决写）：
    - 境界节点 1 只解锁普攻和第一个核心技能（`02_requirements/04`§2.2），而本阶段要验证剑修全部 8 个技能和两条功法的炼气被动。任务按“解锁检查照常实现，GM 试验场提供调试用的解锁全部技能与切功法”来写（P1-A09、P1-D07）；P2 起严格按节点解锁。**已裁决（DEC-2026-106①）**：采纳。调试解锁只在带 GM 权限的会话与试验场实例里生效，正式构建配置可整体关闭；解锁后装配规则（3 个主动槽、最多 2 个当前功法专属主动、终式只在对应功法下装配，04§2.2）照常校验，不因调试解锁放开；解锁状态不写入角色持久数据，GM 会话结束即失效；带解锁状态产生的战斗记录与资产打测试标记（P1-A09、P1-D07 测试先行；ISS-006）。
    - 登录限流只有“按账号、设备和 IP 限速”的要求（`02_requirements/15`§2.2、FR-ACC-002），没有给窗口与次数。P1-D01 需要主持人定初始值并登记为可调参数。**已裁决（DEC-2026-106②）**（全部是可调参数，放账号基础域参数集 `ACCOUNT-AUTH-RATE-V1`，P1-D01 录入、P1-B03 读取）：账号维度 15 分钟滑动窗口内登录失败 5 次，之后 15 分钟内该账号的登录请求（含正确密码）都返回“尝试过于频繁”；设备维度（客户端设备标识）认证请求每分钟 10 次、突发 10；IP 维度认证请求（登录与注册合计）每分钟 30 次、突发 30，注册另限每 IP 每小时 10 次。IP 阈值有意宽于账号，避免同一出口的多名玩家互相误伤；任何一维只限流不处罚（技术基线§8“不以单 IP 直接处罚”）。另把 B03 原来缺的设备维度补上（ISS-007）。锁号骚扰（锁定期间正确密码也拒）P1 接受，登记风险项 ISS-134，P8 安全复核决定是否按设备区分锁定。
    - 角色名的敏感词与冒充官方词表没有出处。P1-D01 先放一份最小词表，完整词表随内容治理在 P8 提供。**已裁决（DEC-2026-106③）**：采纳。最小词表只放冒充官方类（官方、客服、管理员、系统、GM 等及其常见变体）与禁用字符，放 `account/names` 配置；完整敏感词表按环境注入、不进公开仓库，P8 由运营后台提供，名称校验管线对词表来源不做假设（ISS-007）。
    - 复活的恢复比例与 8 秒保护写在 `02_requirements/12`§10。本阶段只做复活位置与恢复比例，保护状态及其解除条件留到 P4（FR-RESPAWN-001）。**已裁决（DEC-2026-106④）**：采纳。`pk/respawn_rules` 的 Schema 把 `protection_ms_ref`、`protection_break_actions`、`anti_harassment` 定为必填，P1-D01 按 12§10 照录，运行时 P1 不读，P4 启用；FR-RESPAWN-001 在 P4 验收（P4-B、P4-C、P4-D 已列）。
    - 中国大陆服务要求实名后才能建角（`02_requirements/15`§2.1、FR-MINOR-001），实名在 P8。本阶段开发环境用直通实现（P1-B02），生产环境配置下禁止启用。**已裁决（DEC-2026-106⑤）**：采纳。直通实现只回答“允许建角（开发环境已跳过）”，不改写账号实名字段，`accounts` 的实名状态保持“未验证”（P1-B01 已有测试），P8 换真实现时不需要数据迁移，也不会有账号被误标为成年；直通实现只在配置环境为 dev、test 时可装配；用正式环境配置装配时必须拒绝启动或拒绝装配该模块，不能只靠配置项关闭，并有测试（P1-B02）。
    - 只有一个区服，UI-ACC-003（服务器选择）本阶段不做。**已裁决（DEC-2026-106⑥）**：采纳。首发单服，多服功能已后置（DEC-2026-017），UI-ACC-003 归后置的多服功能，在 COVERAGE 里改标后置（ISS-133）。
    - （复核时新增）对局“远距离开局”的距离没有数值（ISS-118③），P1-A21、P1-D18 要用。**已裁决（DEC-2026-106⑦）**：10 米，为 `COMBAT-MATRIX-V1` 的可调参数；P1-D18 报告附 6、10、14 米的敏感性对比：比全部门派最远施放距离（7 米）远，双方都得先接近或拉开才能出手，又远在可见范围（40 米）内。
  - P0 结转项（P0 门禁附条件关闭，DEC-2026-098、103、104、105；逐条落到任务或登记 ISSUE）：
    - CBT-B05 验收口径按 DEC-2026-105：软克制定义、25%–75% 硬上限、每功法最多 2 条例外、例外登记在 P1 门禁报告附表、跨档只记录；远距离开局、三种地形与移动进内核（ISS-118）前只出报告不判定。高水平策略（风筝与贴身、打断前摇、躲预警）由 D 线在 shj-sim 实现，需新增或改写一条 D 线任务。→ 新增 P1-A21（时间轴内核加位置、移动、开局距离与地形）与 P1-D18（shj-sim 高水平策略、跨档对局与 B05 报告）；P1-G03 加 B05 报告一项。
    - G2 周期与 G2 四件套（DEC-2026-104①）：D 线新增数据调参任务，提高精英及以上宝品来源，不加暗保底；验收 G2 P50、P90 各不超过主数值表§5 目标 10%，G3 同轮复测。同一任务下调低级洞天凡品魂维修价目，使封顶前价格基本不超过上限（DEC-2026-104③）。→ 新增 P1-D20；改的数值要回写设计文档（10§10.1、21§6、24§5），登记 ISS-130。
    - CBT-B03 极端构筑扫描转本阶段（DEC-2026-104⑤），归 D 线。→ 新增 P1-D19。
    - G07 毕业周期 100 万角色全量单独复测，超 30 分钟则开 D 线性能任务（DEC-2026-104⑤）。→ 并入 P1-D20 的测试先行与完成标准；超 30 分钟时主持人在本表登记并开性能任务。
    - 5v5 判定标准（G05 矩阵 5v5 格目前只记录）。→ **已裁决（DEC-2026-106⑧）**：23§9.2 只要求 5v5 重新计算、不能用 1v1 证明，没有给线。P1 只记录不判定，P1-D18 的报告给出 5v5 格的首杀用时、团灭用时、队伍胜率三列；以下为拟定标准，团队机制进内核后由门禁报告确认再生效：首杀用时 P50 不低于 12 秒（与 DEC-2026-012 短区间的阻塞下限同理，防瞬杀）、团灭用时 P90 不高于 180 秒（长区间阻塞线 120 秒的 1.5 倍，防僵持）、同档队伍胜率按 DEC-2026-105 同一框架。无设计出处，登记 ISS-131。
    - 地图合同（P1-S05）加场景镜头系数字段（world-projection.md，系数不低于 0.6）。→ 已写进 P1-S05；P1-D02 校验，P1-D03 录 W01，P1-C08 读取。
    - 状态与功法手册的 `icon_id` 按 `SKL_<编号去下划线>_DEFAULT_ICON_V001` 规则（docs/tasks/README.md 资源 ID 一节）。→ P1-S02 给 `status`、`manuals` 的 Schema 加 `icon_id`；P1-F01 录入；P1-E03 的资源 ID 改按此规则。
    - 团队与站位机制、御风距离带与远距离开局（4 格重跑）、毒经金丹节点：已登记在 F.md 他方请求，F 线相应任务的“测试先行”要写进去。→ 剑修用得到的部分（位移技能按真实站位生效、多目标按真实几何命中）写进 P1-F02；御风 4 格在 P1-D18 重跑（距离带已在时间轴内核，缺的是开局距离与移动，由 P1-A21 补）；其余机制属于体修、丹修、御兽和神通的技能，本次只能改 P1 文件，转 P2-S00 写进 P2-F02、P2-F03、P2-F04 与 P3-S00 写进 P3-F03 的测试先行（F.md 他方请求的状态栏已注明）。
    - 回春 PVP 群体超时（矩阵 3 格阻塞，随团队治疗机制进内核后重跑）。→ 群体治疗属丹修技能（P2-F03），转 P2-S00 列为 P2 门禁回归项；P1 不重跑。
    - G04 两项开发模式告警（CFG-CHK-001、013）：对应域录入时清零（DEC-2026-104④）。→ CFG-CHK-001 的 4 条里 `pk/respawn_rules` 由 P1-D01、`world/regions` 由 P1-D03 清零，写进两条任务的完成标准；`pk/extraction_rules`（P4）、`social/vein_tax_rules`（P6）随对应阶段；CFG-CHK-013 的 `release.yaml` 最迟首次发布前清零（P8 配置发布）。
  - 完成标准：本文件“合同变更”表记录了所有调整；待裁决项都有结论；四条线文件里的依赖编号都存在

- [x] **P1-S01 协议消息：公共信封、账号、世界、GM**（M；依赖 P1-S00）
  - 依据：`05_technology/01`§3 第 6 条、§4、§8.2；`05_technology/02`§2；`02_requirements/15`§2.2、§4；FR-NET-001、FR-NET-002、FR-CBT-001、NFR-SEC-003
  - 实现：
    - [ ] `proto/shj/v1/common.proto`：在 P0 的公共信封上增加服务端 tick 与负载分类；扩充错误码枚举；增加坐标与方向类型（建议用毫米整数，与 `MOVE_SPEED` 的单位一致）、实体 ID 类型
    - [ ] `proto/shj/v1/account.proto`：注册、登录、退出、角色列表、创建角色、选择角色并换取连接票据、顶号确认。登录失败的每种原因有独立错误码（`02_requirements/15`§2.2）
    - [ ] `proto/shj/v1/world.proto`：进入世界与初始快照、移动意图与停止、位置纠正（带原因）、实体进入与离开视野、移动批量广播、技能提交与取消、施法开始（带前摇时长和预警形状）、技能结算、伤害、效果获得与移除、冷却与资源同步、属性同步、死亡、复活请求与结果、心跳、被顶号通知、重连恢复
    - [ ] `proto/shj/v1/gm.proto`：刷怪、放木桩、改属性、传送、清冷却、无敌、解锁技能与切功法（调试用）、战斗日志订阅、每秒伤害统计
    - [ ] 写明协议演进规则：字段只增不改，已发布的字段编号不复用
  - 完成标准：`make gen` 生成 Go 与 TypeScript 代码且两端编译通过；每条消息在 proto 注释里写明发送方和触发时机

- [x] **P1-S02 配置 Schema：世界运行、网络、反作弊、地图、怪物、技能、门派**（M；依赖 P1-S00）
  - 依据：`06_data/04`§3、§4、§5.2、§5.3、§8.1、§8.2、§10 的 `anti_cheat_rules`；`05_technology/01`§4.1、§8.1、§8.2；`02_requirements/04`§11；`02_requirements/10`§13.3；FR-SPAWN-001、NFR-MAINT-002
  - 实现：
    - [ ] 核对 P0 已建的 Schema 是否覆盖本阶段要用的表与字段：`world_runtime`、`net`、`anti_cheat_rules`、`maps`（范围、场景类型、阻挡、安全区、出生点、复活点、刷新池引用、导航网格版本）、`spawn_groups`、`monster_templates`（行为、仇恨与追击距离、移速、碰撞）、`respawn_rules`（本阶段只用复活位置与恢复比例）；缺的表和字段在这里补上，目录名按 `data/README.md`
    - [ ] 确认 `skills`、`classes`、`combat_rules` 的 Schema 覆盖技能合同全部运行时字段（几何、时间轴、打断、预警资源、状态引用）；缺的字段在这里补上
    - [ ] P0 已知的缺口（P1-S00 核对）：`world_runtime`、`net` 没有 Schema，按 ISS-039 的建议建成世界地图域的参数集；`skills` 加 `behavior_id`（可空，P1-S06）；`status`、`manuals` 加 `icon_id`（按 `docs/tasks/README.md`§8 的资源 ID 规则）；账号基础域加登录限流参数集 `ACCOUNT-AUTH-RATE-V1`（窗口、次数、突发，按账号、设备、IP 三维）
    - [ ] 每个字段写单位后缀与取整方式（`06_data/04`§4）
  - 完成标准：`make data-check` 对空数据和一份最小样例通过；故意写错单位或缺字段的样例被拒绝

- [x] **P1-S03 数据库表与 Redis 键**（S；依赖 P1-S00）
  - 依据：`02_requirements/15`§2.1、§3.1、§15；`05_technology/02`§1.1 表中“世界态”“会话与限流”两行；FR-ACC-001、FR-ROLE-001、NFR-SEC-005
  - 实现：
    - [x] 分配迁移编号并写出表结构草案交 B 线落地：`accounts`（含认证状态、实名状态、年龄段、业务状态、会话版本、删除状态字段）、`account_credentials`、`characters`（稳定角色 ID、门派、外观、角色槽、生命周期状态）、`character_names`（归一化名称唯一）、`character_world_state`（位置、生命、灵力、冷却到期时间戳、所在地图、存档时间）
    - [x] Redis 键约定：会话、连接票据、角色在线租约、限流计数；写明每类键的过期时间来源和“丢失后如何重建”
    - [x] 冷却等计时一律存绝对到期时间戳
  - 完成标准：表结构草案与键约定写入 `server/internal/persist/README.md`；B 线据此写迁移

- [x] **P1-S04 跨线 Go 接口**（M；依赖 P1-S01）
  - 依据：`AGENTS.md`§5 的依赖方向；`05_technology/01`§3 第 2 条；`05_technology/02`§1.1“命令投递”
  - 实现：
    - [x] 网关到世界：`gateway` 里定义“把一条已鉴权的上行命令投递到角色所在地图循环”的接口，由 `world` 实现；`world` 里定义“向某个连接下发消息”的接口，由 `gateway` 实现
    - [x] 世界到存档：`world` 里定义角色世界状态的读取与保存接口，由 B 线在 `persist` 实现；保存只允许在循环外执行
    - [x] 进入与离开世界的编排接口（B 线调用 A 线）：角色加入地图、离开地图、被顶号时强制离开
    - [x] GM 到世界：`gmapi` 里定义调试命令接口，由 `world` 实现；调试命令同样走命令队列
    - [x] 埋点：事件信封结构与发送接口（空实现），由 D 线在 `telemetry` 实现
    - [x] 写一份 P0 公式库调用面清单：世界运行时允许调用哪些函数、输入输出类型
  - 完成标准：各接口有空实现，`go build ./...` 通过；`go vet` 的导入检查确认没有包依赖 `gateway`、`api`、`gmapi`

- [x] **P1-S05 地图数据格式与烘焙产物格式**（S；依赖 P1-S02）
  - 依据：`02_requirements/09`§9；`03_content/10`§1、§2；`05_technology/01`§8.1“路径”一行；`docs/architecture/world-projection.md`§1、§2；FR-MAP-001、FR-MOVE-001
  - 实现：
    - [ ] 地图源文件格式 `data/maps/<地图ID>/map.yaml`：米制坐标，西南角为原点；阻挡多边形、安全区、出生点、复活点、刷新池圆、路线折线
    - [ ] 场景镜头系数：地图级 `camera_zoom`（默认 1，不低于 0.6），以及可选的场地区域 `camera_zones[]`（圆或多边形加系数，供首领场地等使用）；只影响画面，服务端不读；同一场地所有玩家、所有设备用同一个系数（world-projection.md §2）
    - [ ] 烘焙产物格式：0.5 米导航网格（可走位图）、阻挡多边形的边表、镜头系数原样带出、内容哈希；服务端与客户端读同一份产物
    - [ ] 规定服务端与客户端阻挡轮廓差异不超过 0.25 米的检查方法
  - 完成标准：格式说明写入 `data/maps/README.md`；附一张 20 米见方的手写样例地图及其期望烘焙结果，供 A 线和 D 线写测试

- [x] **P1-S06 技能与装备内容接口**（M；依赖 P1-S04）
  - 依据：`05_technology/01`§3 第 3、4 条；`02_requirements/04`§11；`06_data/04`§5.3；`AGENTS.md`§4、§5；FR-CBT-002；`docs/architecture/combat-and-items.md`；`docs/architecture/test-range.md`
  - 目的：让技能、装备效果、兽魂神通可以交给独立的一条线（F 线）去做，不与世界和战斗的引擎代码互相改。
  - 实现（只写接口、类型和空实现）：
    - [x] `server/internal/world/combat/api`：`SkillBehavior`（施放前校验、提交、命中、周期、结束几个时机）和 `EffectHandler`（状态与被动：挂上、到期、命中、受击、击杀等时机）
    - [x] `Context`：行为模块操作世界的唯一入口。只提供按几何取目标、经公式库结算伤害治疗护盾、挂与移除状态、位移请求、生成地面区域、增减门派资源、加仇恨、发事件；不暴露世界循环的内部类型
    - [x] 注册表：技能配置的 `behavior_id` 留空走通用行为；效果配置的 `handler_id` 留空走通用处理（`handler_id` 已在 `06_data/04` 的 `effects` 表，DEC-2026-055 起的一批裁决；`behavior_id` 补进 §5.3 `skills`）
    - [x] F 线目录：`server/internal/content/{skill,equip,soul}/**`、`web/src/world/fx/content/**`，各放一份说明归属的 `README.md`
    - [x] 导入方向：`content` 只导入 `combat/api`、`rules`、`platform`；`world` 只通过注册表使用它；具体行为在 `server/cmd/shj-gameserver` 装配（P0 的程序都用 `shj-` 前缀）；导入方向规则加进 `shj-check imports`
    - [x] `combattest` 夹具的接口：搭场景、推进时间、断言
    - [x] 客户端表现注册接口：按配置里的表现键找表现模块，找不到用默认表现
  - 完成标准：空实现可编译；导入方向检查覆盖 `content`；A、C、D、F 四条线确认接口够用

## 阶段门禁

- [ ] **P1-G01 全量检查**
  - `make check` 通过：格式、静态检查、全部单元测试（带 `-race`）、`rules` 包覆盖率不低于 80%、客户端 vitest、包体积预算（登录与选角首屏脚本 gzip 后不超过 120 KB；世界模块不超过 350 KB）。
  - `make data-check` 通过：CFG-CHK-001 对新增数据仍然通过；CFG-CHK-019、CFG-CHK-025 从“该域尚无数据”变为对正式数据通过；CFG-CHK-009、CFG-CHK-011 对本阶段已录入的地图和资源引用通过（五区八洞天的全量数量检查留到内容铺满的阶段）。
  - 集成测试连开发机的 PostgreSQL 和 Redis 通过，跑完后临时 schema 和键前缀已删除。

- [ ] **P1-G02 部署到开发机**
  - `make deploy` 完成；迁移已执行；健康检查接口返回构建版本和配置哈希。
  - 从开发机以外的一台电脑和一部手机的浏览器都能打开登录页并进入世界（走 nginx，WebSocket 用 `wss`）。
  - GM 试验场只能从内网访问（NFR-SEC-004 的最小要求）。

- [ ] **P1-G03 验收用例逐条对上**
  - 非法移动：SEC-001、SEC-002、SEC-003、SEC-004、SEC-007 全部通过，测试名里带编号。
  - 频率限制：SEC-005 中“移动意图”“普攻与技能提交”两类通过（其余命令类在后续阶段）。
  - 战斗：世界运行时用 TC-DMG-001、TC-PEN-001、TC-CRIT-001 的输入结算，结果与 P0 公式库逐项相同；TC-DOT-001（青冥剑阵提前离开只吃到对应跳数）、TC-CAP-003、TC-CAP-004 在运行时路径上通过。
  - 追踪矩阵里 FR-ACC-001、FR-ACC-002、FR-AOI-001、FR-CBT-003、FR-MOB-001、FR-MOB-002、FR-SPAWN-001 目前没有编号用例：以 A、B 两线任务“测试先行”里写明的行为测试为准，门禁时列出测试名清单。
  - `make e2e` 通过“试玩清单”对应的 Playwright 脚本（P1-C14），其中包含两个浏览器互相看见、合力打死同一只怪。
  - P0 结转（DEC-2026-104、105）：CBT-B05 报告按 DEC-2026-105 出具（P1-D18），软克制例外登记在本阶段门禁报告附表，远距离开局、三种地形与移动进内核（P1-A21）之前只出报告不判定，跨档只记录；CBT-B03 极端合法构筑扫描结果（P1-D19）在硬上限内；G2 周期与凡品魂维修价目按 P1-D20 验收（G2 P50、P90 各不超过主数值表§5 目标 10%，G3 同轮复测）；5v5 格只记录（ISS-131）。

- [ ] **P1-G04 性能与安全基线**
  - `BenchmarkZoneTick`：一张地图 200 名持续移动并攻击的角色加 60 只怪，单次循环 P99 不超过 15 毫秒（预算是 50 毫秒）；连续运行 10 分钟循环无积压（NFR-PERF-001）。15 毫秒是工程初值，P1 首次实测后复核（ISS-046），实测值与复核结论写进 P1-D13 的负载报告。
  - 用机器人（P1-D09）在开发机上跑 100 个角色 10 分钟：移动与技能意图受理延迟 P95 不超过 250 毫秒（NFR-LAT-001 的移动与技能部分），服务端无错误日志。
  - 抓包确认密码不以明文落库或落日志；Origin 不在白名单的连接被拒；超过 16384 字节的帧导致断开。

## 试玩清单

在开发机部署的版本上，用两台设备（下面叫甲、乙）走一遍。Playwright 脚本 P1-C14 覆盖同样的步骤。

1. 甲打开登录页，点“注册”，输入账号和密码，提交。应看到注册成功并进入角色选择页，角色列表为空。
2. 甲退出后故意连续输错密码登录，直到超过配置的限流次数。前几次应看到“账号或密码不正确”，超限后应看到“尝试过于频繁，请稍后再试”，两种提示不同。
3. 甲点空角色槽进入创建页。应看到四个门派的定位、攻击距离和操作复杂度说明；体修、丹修、御兽显示“本阶段未开放”，不可选。
4. 甲输入一个 1 个字的名字。应看到“名称长度不合法”；改成 2 到 8 个字的名字后提交成功，回到角色选择页并看到角色卡（门派、境界“炼气初期”）。
5. 甲点“进入世界”。应在 5 秒内出现青丘外围白盒地图，角色站在青丘驿出生点，左上角有生命条、灵力条和境界，右下角有普攻和技能按钮，右上角有小地图和连接状态。
6. 甲用摇杆（手机）或 WASD（电脑）走出营地。角色移动流畅，没有被拉回；走到西崖阻挡边时被挡住，不能穿过去。
7. 甲在电脑上左键点地。角色沿可走路径走到该点；途中按 WASD 立即取消点地移动。
8. 乙用另一个账号注册、建角、进入世界，走到甲附近。两人在 40 米内互相看见对方的角色和名字，移动平滑；乙走远超过 44 米后从甲的画面消失。
9. 甲走到草谷刷怪带。应看到青丘狐灵和山魈；点一只怪，上方出现目标框（名称、层级、生命、距离）。
10. 甲再点一次这只怪或按普攻键。角色自动走近到普攻距离后出手，怪头上冒出伤害数字，怪的生命条下降；怪转身追击甲并攻击，甲的生命条下降。
11. 甲按破军斩。技能进入冷却并显示倒计时，灵力减少；按住技能键拖出再松手可以指定方向，拖进取消区松手则不释放、不进冷却。
12. 甲远离怪物到追击距离之外。怪物停止追击，走回出生位置并回满生命，回位途中打不动它。
13. 乙和甲一起打同一只怪。两人画面上怪的生命同步下降，怪死亡后在两人画面上同时消失；8 到 12 秒后同一刷怪带补出新怪。
14. 甲站着不动让怪打死。应弹出死亡界面，说明“本阶段没有死亡损失”和复活点；点“复活”后回到青丘驿复活点，生命和灵力按规则恢复。
15. 甲关闭网络 5 秒再恢复。应看到“重新连接中”的提示，恢复后角色位置、生命和技能冷却与断线前一致，没有回到出生点。
16. 甲在另一个浏览器用同一账号登录。应看到“旧设备仍在线”的确认；确认后旧浏览器提示“已在其他设备登录”并回到登录页，新浏览器进入世界。
17. 在内网打开 GM 试验场，选中甲的角色，放一个木桩并打开逐次伤害明细。甲攻击木桩时，页面逐条显示每次伤害的攻击采样、技能系数、是否暴击、防御倍率和最终伤害。
18. 在 GM 试验场给甲“解锁全部剑修技能”并切到杀伐剑诀。甲对木桩连续命中三次后目标身上出现“破绽”标记；放断岳时地面出现扇形预警，0.65 秒后结算。
19. 在 GM 试验场刷 20 只怪并打开每秒伤害统计。甲放万剑横扫，最多命中 5 只；只命中 1 只时伤害明显变低。
20. 在 GM 试验场把甲传送到阻挡多边形内部。传送被拒绝并提示目的地不可站立。

## 合同变更

| 日期 | 变更 | 原因 | 影响任务 |
|---|---|---|---|
| 2026-11-29 | “依赖 P0 提供”改写为 P0 实际交付的包、函数、命令与数据状态 | P1-S00 对照代码核对：时间轴内核在 `rules/combat/timeline`、仿真在 `cmd/shj-sim` 与 `internal/sim`、`spawn_groups` 已有部分数据、`world_runtime`/`net` 无 Schema、基准没有基线文件等 | 全阶段 |
| 2026-11-29 | P1-S02 列出 P0 已知缺口：`world_runtime`、`net` 参数集，`skills.behavior_id`，`status`/`manuals` 的 `icon_id`，登录限流参数集 `ACCOUNT-AUTH-RATE-V1` | 核对 Schema；P0 结转项（icon_id 规则）；待裁决项（登录限流） | P1-S02、P1-D01、P1-F01、P1-B03 |
| 2026-11-29 | P1-S05 地图格式加场景镜头系数 `camera_zoom` 与 `camera_zones`（不低于 0.6，默认 1），烘焙产物带出；P1-D02 校验、P1-D03 录 W01 为 1、P1-C08 读取并交给 P0 的 `camera-zoom.ts` | P0 结转项；world-projection.md §2 | P1-S05、P1-D02、P1-D03、P1-C08 |
| 2026-11-29 | 新程序按 P0 惯例用 `shj-` 前缀：`shj-gameserver`、`shj-bot`（含 `report` 子命令，替代 `tools/loadreport`）、`shj-mapbake`（替代 `tools/mapbake`）；GM 页面放 `ops/src/arena/`；配置校验包名改为 `gamedata/check` | P0 实际的目录与命名 | P1-S06、P1-D02、P1-D08、P1-D09、P1-D11、P1-D13、P1-D06；ISS-132 |
| 2026-11-29 | D 线拥有目录补 `server/internal/sim/**` | P0-D11 起由 D 线维护，总纲 §2 未列 | P1-D18、P1-D19、P1-D20；ISS-132 |
| 2026-11-29 | 依赖修正：P1-D09 加 P1-D11，集成测试另依赖 P1-A05、P1-A14、P1-A15、P1-D12；P1-D11 加 P1-A17、P1-B10；P1-C14 加 P1-C04、P1-C11 与服务端 P1-A14、P1-A15、P1-B10；P1-A05 的完成标准不再等 P1-D09 | 机器人要连已装配并部署的服务、要打怪与复活；主程序要装配行为注册表与顶号；端到端脚本覆盖试玩第 1–16 步 | P1-A05、P1-C14、P1-D09、P1-D11 |
| 2026-11-29 | 性能阈值：P1-A11 分配上限由零改为 1 次（随机流派生）；P1-A08 加“聚合只在来源变化时重算”的计数断言；其余阈值保留并注明“P1 首次实测后复核”；P1-D13 生成 `tools/bench/` 基线并在负载报告里逐项对照；P1-G04 注明 15 毫秒为工程初值 | P0 实测：`platform/rng` 派生 1 次分配、`attr.Aggregate` 约 36 微秒；没有世界层与开发机实测（ISS-046） | P1-A01、A02、A04、A06、A07、A08、A10、A11、A14、B07、B08、C08、C15、D13、G04 |
| 2026-11-29 | 形状判定纯函数放 `rules/combat`，运行时命中（P1-A10）与时间轴内核（P1-A21）共用；P1-A09 写明复用的 `rules/skill` 函数与 `timeline.Mechanics` | 一个规则只有一份实现（AGENTS.md§4） | P1-A09、P1-A10、P1-A21 |
| 2026-11-29 | P1-B03 补设备维度限流；登录限流初值按 DEC-2026-106②（可调参数） | 15§2.2 要求按账号、设备和 IP 限速，原任务只有两维 | P1-B03、P1-D01 |
| 2026-11-29 | P1-D01 的 `respawn_rules` 按 Schema 必填项照录保护时长等字段（运行时 P4 才读）；P1-D01、P1-D03 完成标准加 CFG-CHK-001 两条告警清零 | Schema 必填；P0-G04 结转（DEC-2026-104④） | P1-D01、P1-D03 |
| 2026-11-29 | 客户端任务写明在 P0 已有模块上扩展（`web/src/net`、`state/store.ts`、`world/input`、`world/movement/navgrid.ts`、`scene/`、`budget.config.json`），重连参数取 `net.reconnect_*` | P0 实际交付；DEC-2026-076 | P1-C01、C05、C06、C07、C08、C14、C15 |
| 2026-11-29 | 新增 P1-A21 时间轴内核：位置、移动、开局距离与地形 | CBT-B05 判定、御风 4 格重跑、高水平策略都要内核有位置与移动（DEC-2026-098、105⑥；ISS-118） | P1-A21、P1-D18 |
| 2026-11-29 | 新增 P1-D18 shj-sim 高水平策略、远距离开局、地形与跨档，CBT-B05 报告（含 5v5 只记录、御风 4 格重跑、矩阵位移列重跑） | P0 结转（DEC-2026-098、105） | P1-D18、P1-G03 |
| 2026-11-29 | 新增 P1-D19 CBT-B03 八功法极端合法构筑扫描 | P0 结转（DEC-2026-104⑤） | P1-D19、P1-G03 |
| 2026-11-29 | 新增 P1-D20 G2 周期调参、低级洞天凡品魂维修价目、毕业周期全量单独复测；新数值先经主持人裁决并回写设计文档 | P0 结转（DEC-2026-104①③⑤）；ISS-130 | P1-D20、P1-G03 |
| 2026-11-29 | P1-G03 加 P0 结转验收一项（B05 报告与例外附表、B03 扫描、G2 周期、5v5 只记录） | DEC-2026-104、105 | P1-G03 |
| 2026-11-29 | P1-F01 加御剑突进 `displacement_m`、四个状态与两条功法手册的 `icon_id`；P1-F02 加剑修站位与位移的测试；两条任务的期望值来源写成 `shj-sim rotation` | P0 结转（DEC-2026-091、098；icon_id 规则） | P1-F01、P1-F02 |
| 2026-11-29 | F.md 他方请求两条注明分落：剑修部分在 P1，体修、丹修、御兽技能的团队机制与毒经金丹节点由 P2-S00 写进 P2-F02～F04 测试先行，神通增益由 P3-S00 写进 P3-F03；回春 PVP 群体 3 格列为 P2 门禁回归项 | 本次复核只改 P1 文件，那些技能在 P2、P3 | P2-S00、P3-S00（提示） |
| 2026-11-29 | P1-E03 清单缩为 9 张（8 个 HUD 图标由 C 线用 CSS/SVG 画），资源 ID 与 P1-C09、P1-F01 统一；E01、E02、E04 的 ID 示例改为已交付的写法 | 总纲 §8 资源 ID 规则；P1-C09 已定 | P1-E01～E04、P1-C09 |
| 2026-11-29 | 待裁决项逐条给出建议，另加“远距离开局距离”一条（建议 10 米）；ISSUES 登记 ISS-130～133，并在 ISS-006、007、008、039、046、118 写复核意见 | P1-S00 实现清单 | 见各 ISSUE |
| 2026-11-29 | DEC-2026-106 回写：待裁决项的“建议”改为“已裁决”；补充条件落到测试先行（GM 解锁不持久且带测试标记、实名直通正式配置拒绝装配、登录限流参数值、远距离开局 6/10/14 米敏感性对比、5v5 拟定标准）；ISSUES 新登记 ISS-134 | DEC-2026-106 | P1-A09、P1-A21、P1-B02、P1-B03、P1-D01、P1-D07、P1-D18；ISS-006、007、039、118、131、133、134 |
| 2026-11-29 | 新增参数集 Schema 机制：`data/schema/<域>/params/<参数集ID>.schema.yaml`，按键引用 `_common/param_entry.schema.yaml`，加载时逐键校验（缺键、多键、类型或单位不符拒绝）；规则写入 data/README.md §1、§6（5a74d2a） | P0 参数集只按通用形状校验，代码直读的参数集缺键也能加载 | P1-D01 及以后所有新增参数集；ISS-135 |
| 2026-11-29 | P1-S01 协议（48cd168）：账号与 GM 走 HTTP + JSON（AccountService、GmDebugService，照 CalcService 惯例），信封 B 段与 GM 段 P1 不用；负载分类用 `(payload_class)` 选项按负载类型查，不上线传；公共类型拆到 `common_types.proto`、战斗消息拆到 `world_combat.proto`（避免循环引用）；坐标 `Vec2{x_mm,y_mm}`、朝向 `angle_mdeg`；已发布字段台账 `proto/shj/v1/published.txt` 由测试锁定；为编译新增错误码文案进 `web/src/i18n`（69 条，C 线复核措辞） | 协议循环引用、与 P1-B02/D07 的 HTTP 接口一致 | P1-B02、P1-B03、P1-D07、P1-C 线界面文案、P1-S04 |
| 2026-11-29 | P1-S03 表结构草案与 Redis 键约定写入 `server/internal/persist/README.md`§5、§6：迁移编号 `00002`–`00006` 一表一个；状态列用草案码；`character_world_state` 不由建角事务建行（无行 = 首次进入，用出生点）；冷却存到期 Unix 毫秒；限流账号维按登录标识哈希计数；会话、票据有效期缺参数，在线租约 TTL 建议取 `net.disconnect_timeout_ms` | 设计缺状态机器码、`age_band` 值域、会话与票据有效期参数，境界与红名、曾用名、状态快照无表 | P1-B01、P1-B03、P1-B04、P1-B05、P1-B06、P1-B09、P1-B10、P1-D01；ISS-138、ISS-139 |
| 2026-11-29 | DEC-2026-108 落地：新参数集 `ACCOUNT-SESSION-V1`（会话、票据、顶号确认有效期，已有正式行）；账号 `status` 改为 `NORMAL/RESTRICTED/FROZEN/BANNED`，删除只由 `deletion_state`（`NONE/PENDING/DELETED`）表达；`age_band` P1 只允许空；ISS-138、139 关闭，P8 项登记 ISS-141 |
| 2026-11-30 | D 线数据批次（DEC-2026-131②、135、A07 请求）：①地图源 `respawn_points[]` 加可选 `name_key`（文案键，Schema、`data/maps/README.md` §2.3 与烘焙产物同步；产物里没写则没有该键，所以 `test_s05_square` 期望文件不变）；data-check 在有文案表时核对键存在（CFG-X-MAP-REFS）；w01 的 `respawn_qh` 录 `loc.world.respawn.respawn_qh`（文案“青丘驿”，取 09 的区域营地名，设计没有单列复活点叫法，占位），w01 `content_hash` 变为 bf9730b9…，阶段范围清单同步，几何未动故 `navmesh_version` 仍为 1；②`monster_templates` m101–m103 转 active，`loot_profile_id` 指向新行 `loot_profile_p1_none`（`death_roll_count` 0，P2 填写）；CFG-CHK-005 对引用该占位的怪物开发告警、发布阻塞；掉落绑定（`gamedata/bind`）跳过该行与这三只怪（不进掉落层级与来源可达性输入，`p.Monsters` 43 → 40）；③`WORLD-RUNTIME-V1` 新增 `world_runtime.spawn_clearance_m`（1）、`spawn_safe_zone_margin_m`（5）、`spawn_max_attempts`（32）、`downlink_tick_budget_bytes`（2048），均占位，设计未给；`bind.WorldRuntime` 加 `SpawnClearance`、`SpawnSafeZoneMargin`、`SpawnMaxAttempts`、`DownlinkTickBudgetBytes`；④（DEC-2026-136①）怪物 AI 六个键同放 `WORLD-RUNTIME-V1`（怪物 AI 在世界循环里跑，该参数集有 Schema 与 bind 结构，A 线已按它读运行参数）：`world_runtime.aggro_decay_per_s_bps`（200）、`aggro_hysteresis_bps`（1000）、`leash_return_ms`（3000）三个是设计值（02_requirements/10§4），`stuck_detect_ms`（3000）、`repath_interval_ms`（500）、`ai_decision_budget_per_tick`（64）占位，设计未给；`bind.WorldRuntime` 加 `AggroDecayPerSec`、`AggroHysteresis`、`LeashReturn`、`StuckDetect`、`RepathInterval`、`AIDecisionBudget` | DEC-2026-131②、135、136① | P1-A07（`sync.PlaceholderBudgetBytes`）、P1-A13（出生点常量）、P1-A14（怪物 AI 常量改读配置）、P1-A15（读 `name_key`）、P1-A16 |
| 2026-11-29 | P1-S05（22e381f）：地图目录与 `map_id` 按 DEC-2026-081 小写，W01 的源文件为 `data/maps/w01/map.yaml`（原文写 `W01/`）；烘焙产物 `dist/maps/<id>/map.bake.json`，最终判定用边表、网格只用于寻路（对角线最大约 0.354 米误差）；0.25 米检查按 data/maps/README.md §5 的探针文件；样例地图 `test_s05_square`，D02 的出生距离类阈值需能对 `test_` 地图关闭；配置不得引用 `test_` 地图 | DEC-2026-081 ID 小写规则；样例地图尺寸小于正式地图阈值 | P1-D02、P1-D03、P1-A 线移动与可见范围任务、P1-C08 |
| 2026-11-29 | DEC-2026-111：地图源文件加可选 `probe_segments[]`（名称、两端点），`expected.probes.json` 改为由它生成的期望结果；可达性检查改为所有出生点、复活点两两可达（0.5 米网格八邻接、不切角）；营地＝含玩家出生点的安全区；`enabled:false` 只做边界检查 | P1-D02 实现中发现源文件无处放手选探针线段；只查第一个出生点不足 | P1-S05 格式（data/maps/README.md）、P1-D02 跟进、P1-D03 |
| 2026-11-29 | 地图格式增占地检查（总指挥走查 w01 后指示，39b6e64 等）：启用的占地对象（LANDMARK、TRIBULATION、BOSS_ARENA）不得与刷新圆、撤离圈、NPC 站位、出生点、复活点重叠，两个占地对象之间不得重叠；步行时间规则 35 秒/55 秒进 WORLD-MAP-RULES-V1（09§3.1）；`source_hash` 覆盖整个源文件，加 probe_segments 后 test_s05_square 的期望文件只有两个哈希变化 | world-projection.md §4 玩法空间不被建筑主体占住；w01 两处（实为三处）潜在重叠 | data/maps/README.md §2.5、P1-D03、启用地标的后续任务 |
| 2026-11-29 | DEC-2026-116：WORLD-NET-V1 新增 `net.request_timeout_ms`（初值 10000，须小于 `net.disconnect_timeout_ms`，data-check 校验），握手响应下发该值，客户端网络层改读它、不再以断线时长兜底；协议字段只增，published.txt 追加 | P1-C01 发现参数缺口 | P1-S01 协议增量、P1-D01 数据、P1-B07 网关握手、P1-C01 跟进 |
| 2026-11-29 | 兽魂维修价目按品阶的灵石系数（DEC-2026-112② 方案 R-B）：参数集 `SOUL-REPAIR-V1` 新键 `spirit_stone_base.fan`（24），`quality_fragment_cost.fan` 1→0；`soul/soul_repair_rules` 加可选字段 `quality_spirit_stone_base`（品阶→参数引用，未列出的品阶用 `spirit_stone_base`），Schema 与样例同步；`gamedata/bind` 读入 `soul.RepairParams.StoneBaseByGrade`；`rules/soul.RepairCost` 与维修上限核对（`RepairCapCheck`）按品阶取系数；B 线期望文件 `rules/soul/testdata/craft.txt` 加 `repair_stone_base_grade` 行 | 24§5 价目只按品阶与兽魂境界计，原参数集只有全品阶共用的灵石系数，只降凡品必须加键 | P1-D20；B 线维修调用方（`rules/soul`）；ISS-146 |
| 2026-11-29 | DEC-2026-118①③④ 落地：账号客户端改为手写 protojson 编解码（`web/src/protocol`，生成类型只 `import type`；枚举常量表 `enums.ts` 由 `web/scripts/gen-proto-enums.ts` 从金样例生成，成员类型取生成枚举）；金样例 `proto/shj/v1/testdata/account_golden.json` 由 `server/internal/gen/protogolden` 用 `protojson.Marshal` 生成并由测试锁定，改 proto 使样例变化时 Go 测试失败，按提示 `-update` 后 TS 端逐条双向对照；protobuf 运行时只留在世界侧（`src/net`、`src/state/world`），eslint 禁止登录前代码值导入生成代码与运行时；`budget.config.json` session 上限 7885 字节（实测 6267 ×1.25，取整到 7.7 KB），新增 `preLogin`：首屏 + session 合计 ≤ 80 KB 且不含运行时与生成代码，实测 57.2 + 6.1 = 63.3 KB（原 57.2 + 40.0 = 97.2 KB）；建角门派说明去掉“攻击距离”“操作复杂度”两项及其文案键（ISS-147） | DEC-2026-117⑥ 首屏目标；DEC-2026-118 | P1-C02、P1-C03、P1-C04；B 线账号接口（P1-B02–B06、B10）按 protojson 默认选项输出；ErrorCode 拆文件（118②）排在 P1-S04/S06 后 |
| 2026-11-29 | 新增 P1-C16 进入世界装配（选角 → 票据 → WebSocket → `EnterWorldRequest` → `createNetFeed`），排在 P1-C09 之前；模拟数据源只在开发开关下可用 | P1-C08 发现账号分包没有把 `NetClient` 交给世界模块（ISS-155①），原任务清单里没有这一步 | P1-C08、P1-C09、P1-C14 |
| 2026-11-29 | 新建 `server/internal/rules/geom`（无依赖纯几何包，归共享合同），统一 `mapbake` 与 `world/mapdata` 的站立和线段判定，两边删掉各自的副本；安全区边界算在区内（data/maps/README.md §4.5） | P1-A02 发现重复实现 | P1-D02、P1-A02、P1-A05、P1-A10 |
| 2026-11-29 | P1-S04 跨线接口：参数与返回的值类型集中在 `world/port`（`gateway`、`gmapi`、`persist` 引用它，`world` 不导入任何边缘包）；进入与离开编排接口 `WorldSessions` 放 `gateway`（`api` 不能被导入，B 线若把编排放 `api` 就在 `api` 里声明同形接口）；`Leave` 只在连接仍绑定时生效，顶号用 `ForceLeave`；世界态 `Load` 在 `Join` 内由世界侧调用（B 线不另读）；GM 接口按 gm.proto 逐方法、带 `port.GMCaller`，每秒伤害由 `gmapi` 从日志算，不进接口；`telemetry.Emitter` 放 `telemetry`（全体共用同一 `Event`，不按使用方各抄一份）；空实现返回 `errors.ErrUnsupported`；公式库调用面写在 `server/internal/world/README.md`§2 | 避免 world 依赖边缘包；B09 写法二选一；DEC-2026-106① | P1-A01、A04、A16、A19、B07–B11、D07、D10、D11 |
| 2026-11-29 | P1-S06 内容接口：结算规格只带 `SettleRef`（技能行或效果行），模块不传数字；`SkillBehavior.OnHit` 取代该目标的通用结算（`ctx.SettleDefault` 保留），`api.BaseSkill`/`BaseEffect` 供嵌入；`EffectHandler` 加 `OnTick` 与 `Sources`（规则 D3 第 1 种）；注册表在 `api` 里直接实现（空键、空值、重复键报错，无全局注册、不在 `init` 注册，各内容包导出 `Register(*api.Registry) error`），P1-A17 只做通用行为与上下文；`content` 可导入 `content` 内的包，测试另可导入 `combattest`，`cmd/**` 都能导入 `content`（不限于 `shj-gameserver`，试验场与仿真程序也要装配）；`shj-check forbid` 加 `content`；拒绝原因 `CONDITION_UNMET` 暂无错误码，先报 `SKILL_INVALID_TARGET`；`combattest.New` 在 P1-A18 前直接让测试失败；客户端表现接口 `web/src/world/fx/{types,registry}.ts`，表现模块按 `Stage` 泛型接收画布 | 规则 D3；内容测试不能对空夹具通过 | P1-A17、A18、C15、F02、F03、D11 |
| 2026-11-29 | DEC-2026-110：新错误码 `ERROR_CODE_SKILL_CONDITION_UNMET = 1022`（目标或自身的机制条件不满足），`api.RejectConditionUnmet` 经 `world/combat.RejectCode` 映射到它，不再报 `SKILL_INVALID_TARGET`；文案 `loc.err.skill_condition_unmet`（C 线复核措辞）；`gm.proto` 加 `OpenRange`、`CloseRange` 两个 RPC 与请求响应（实例归属发起的 GM 会话，空闲超时销毁，按 DEC-2026-106① 带测试标记），`gmapi.WorldDebugger` 加对应方法，`world.Service` 空实现；`published.txt` 只追加 | P1-S06 拒绝原因缺码；P1-A19 开关试验场缺接口 | P1-A17、A19、C 线错误文案、D07、D08 |
| 2026-11-30 | P1-A01 地图循环与 S04 接口的落地选择：`world/zone` 的命令队列容量是工程常量 `DefaultQueueCap = 1024`（`WORLD-RUNTIME-V1` 没有队列键，压测需要可调时再加参数键，D 线配合）；`Service.Deliver` 按角色路由表投递，未绑定回 `WORLD_NOT_IN_MAP`、队列满回 `WORLD_BUSY`，路由由 P1-A16 的 `Join`/`Leave` 绑定与解绑（`Leave` 只解绑仍指向本循环的路由）；每个 tick 只处理开始时已入队的命令；`Tick.At` 取循环起点加序号乘间隔，不取执行时刻 | S04 未定队列容量来源与 tick 时间口径 | P1-A03、A16、B08、D13 |
| 2026-11-30 | P1-A03 移动意图的落地选择：折线路点数上限设计说“由配置给出”但现有配置没有该键，本任务不限（上行单帧 `net.ws_max_frame_bytes` 间接封顶），待 D 线在 `anti_cheat_rules` 或 `WORLD-RUNTIME-V1` 加键后接入；没有模式的 `MoveIntent` 丢弃、不占序号；被拒意图占序号但不推进 `last_accepted_seq`；停步在锁定和死亡时也受理；方向向量与朝向由浮点三角函数在受理意图时换算一次成整数，不累加；地面移速 8 米/秒上限目前只作用在 `MOVE_SPEED` 属性上（`cap.move_speed.*`），`attr.EffectiveMoveSpeed` 不再对乘上加成后的结果封顶（基础 5000 × 最高 160% 恰为 8000，基础超过 5000 时会越过），是否在 `EffectiveMoveSpeed` 里加最终封顶待主持人裁定 | 设计与配置缺口；A03 实现发现 | P1-A04、A05、A08、C06、D 线配置 |
| 2026-11-30 | DEC-2026-128 协议任务 a（DEC-2026-116、118②、120②、110 文案）：①WORLD-NET-V1 加 `net.request_timeout_ms`＝10000（Schema、样例、正式值；`bind.WorldNet.RequestTimeout`），新校验 CFG-X-NET-TIMEOUTS 要求它小于 `net.disconnect_timeout_ms`（等于或大于即阻塞）；②`HandshakeResponse` 只增三个字段：`request_timeout_ms = 12`、`correction_threshold_mm = 13`（取 `anti_cheat_rules.client_correction_m`）、`path_max_points = 14`（uint32，DEC-2026-129 补充，取 `anti_cheat_rules.path_max_points`；该键由 A 线在补，未到 main 前网关 `Config.PathMaxPoints` 为 0，下发 0 表示“未配置、不限制”，客户端存进 `ConnectionParams.pathMaxPoints` 供 C 线路径分段），网关 `Config.CorrectionThreshold` 由装配方填 `bind.AntiCheat.ClientCorrection`，`gateway.New` 拒绝请求超时不小于断线时长或阈值为 0；客户端网络层只读握手的请求超时（删去 `requestTimeoutMs` 注入与断线时长兜底），握手缺这两个值或请求超时不小于断线时长视为握手失败；本地预测的纠偏阈值改取握手值（`WorldFeed.correctionThresholdMm()`，没有握手时一律直接回位），删去 `predict-config.json` 的 `correctionThresholdMm` 副本，D 线 `formal` 的 `TestISS151PredictCorrectionThresholdMatches` 随副本删除（`client_correction_m` 仍由 `TestP1D01AntiCheatRules` 锁 1000 毫米，下发由网关测试锁）；③`ErrorCode`、`ErrorReply` 原样拆到 `errors.proto`（不导入任何文件，同一 package，编号不变），`published.txt` 的 F、E 行一行未改，新增 T 行登记每个顶层类型所在文件（`TestTypeFilesLedger`；T 行不涉及线上格式，换文件后 `-update` 改写，F、E 仍只增），TS 端 `ErrorCode`/`ErrorReply` 改从 `errors_pb` 导入，`enums.ts` 重新生成；金样例不变；包体积（gzip）首屏 57.4 → 57.4 KB、session 6.6 → 6.6 KB、首屏加登录前 64.0 → 64.0 KB（登录前代码原本就不值导入生成代码，DEC-2026-118①），网络层 33.9 → 34.2 KB、进入装配 39.3 → 39.6 KB（握手校验与阈值读取）；④`SKILL_CONDITION_UNMET` 文案（`loc.err.skill_condition_unmet`“施放条件未满足。”）已在错误码文案表，与 C 线 `skill-failure` 测试一致 | DEC-2026-128、129 | P1-B07（装配时填 `CorrectionThreshold`、`PathMaxPoints`）、A 线（`anti_cheat_rules.path_max_points` 与 `bind.AntiCheat` 字段）、P1-C01、P1-C06、P1-D01；C.md P1-C10 完成说明③关于“码还没进生成代码”的描述已过时 |
| 2026-11-30 | DEC-2026-129①：`attr.EffectiveMoveSpeed` 先乘加成再按所在层的 `MOVE_SPEED` 上限（`cap.move_speed.*`）封顶，属性级封顶保留；上限由聚合写进 `attr.Snapshot.MoveSpeedCap`（无上限表的裸面板为 0，不封顶）。基础 5000 × 160% = 8000 不变，6000 × 160% 封到 8000，减速不受影响 | 总指挥裁决（P1-A03 提出） | P1-A04、A05、A08、C06、G05 |
| 2026-11-30 | DEC-2026-129②（A 线代 D 线录入）：`govern/anti_cheat_rules` 加 `path_max_points`（占位 32，`x-unit: count`）、`WORLD-RUNTIME-V1` 加 `world_runtime.zone_queue_cap`（占位 1024，`_count`，`x-unit: commands`），Schema、样例、正式数据与 `bind` 同步，注释“占位，设计未给”；`zone.DefaultQueueCap` 删除，`zone.ConfigFrom` 读配置。折线路点超上限：整条意图拒绝、不移动，回发送方 `PROTOCOL_VIOLATION`，不归 `BLOCKED`，暂不计反作弊信号（C 线路径简化与分段提交上线后改为计信号，代码处有注释）。w01 营地出生点到最远刷新池（`sp_qh_c`）按 0.5 米网格寻路、拉直、去共线后只有 1 个路点（直线可达），远低于 32 | 总指挥裁决 | P1-A03、A04、D 线配置、C06（路径简化） |
| 2026-11-30 | P1-A04 位移预算桶的落地选择：①预算桶走客户端自己的上报轨迹（相邻两个受理的上报点成段，按服务端时间补充），权威位置仍只由意图推进，上报从不直接改权威位置；②偏差按权威近 2×`lag_threshold_ms` 的轨迹折线量（上行、下行各至多一个 `lag_threshold_ms` 视为网络），超 `client_correction_m` 发 `DRIFT`；③改变运动的意图若上报点落在权威轨迹上、回溯不超过 `lag_threshold_ms`，新一段从该点起并补跑回溯时长（滞后补偿；风险：作弊端可把转向点回溯至多 1 秒，ISS-162 待总指挥裁决）；④纠正后最近 4 个纠正点可作上报段起点；⑤权威移速取实体 `EffectiveMoveSpeed`，`move_speed_source_ref`（指向 `cap.move_speed.combat`）只作上限来源说明，不另读；⑥`security.movement.rejected` 的 `reason` 按事件目录四值：`BUDGET`→`SPEED`、`OUT_OF_BOUNDS`→`BLOCKED`，坐标与米数按字符串（P1-D10 登记字段时按此）；⑦60 秒窗口断开暂用 `ERROR_CODE_RATE_ABUSE_DISCONNECTED`（“只断开，不处罚”），请协议任务定是否加专用码 | 设计按“客户端提交坐标”写，协议是意图加上报位置；弱网测试暴露纠正后路径平行漂移 | P1-A05、A07、C06、D10、协议任务 |
| 2026-11-30 | P1-B08 网关上行的落地选择：①命令类令牌桶按连接建（一条连接绑定一个角色、在线租约保证一角色一连接，等同 §8.2“按角色”），不进 Redis；②`security.rate.limited` 的 `window_count` 取 60 秒违规窗口内的命中数、`limit` 取该类突发上限，`security.cheat.signal` 只带 `signal_types=RATE`、`model_version`、`action=DISCONNECT`（P1 没有风险评分，`score_before/after` 不填，事件以审计类发出）；③上行只接受 MOVE、SKILL、WORLD_COMMAND 三类负载，下行负载或控制负载（除握手、心跳）按协议违规断开；④投递被拒（`WORLD_NOT_IN_MAP`、`WORLD_BUSY`）回带同一 `request_id` 的 ErrorReply，移动意图不回只计数；⑤绑定角色的连接无论因何关闭都调用 `WorldSessions.Leave(…, LeaveDisconnect)`（独立协程），未绑定的离开由世界侧按 `WORLD_NOT_IN_MAP` 忽略；⑥原 `gateway.Conns` 空实现删去，`*Gateway` 实现 `port.Downlink`，`Send` 签名改为 `(port.ConnID, port.Outbound)`；`gateway.New` 改为 `New(Config, Deps)` | S04 未定桶的归属与事件字段取值 | P1-A04（违规断开走 `Downlink.Disconnect`）、P1-A16、P1-D10（事件字段登记）、P1-D11（装配） |
| 2026-11-30 | P1-A06 可见范围的落地选择：进入与离开都含边界（≤ 进入半径进入，> 离开半径离开）；只有玩家是观察者；视野变化由 `scene.ViewChanges()` 交 A07 组下行（`entered`/`entities_left`），A06 不直接发消息；`scene.New` 返回错误。另：`make check` 的非 race 步骤（`check-go-norace`）只跑 rules、sim、shj-sim、mapbake，`world` 下按 `//go:build !race` 放的大样本（A06 网格比对 1000 tick、A04 弱网 8 个种子）目前只在普通 `go test` 里跑，已在 D 线登记把 `./internal/world/aoi/... ./internal/world/scene/...` 加进该步骤 | 任务要求大样本只放非 race 步骤 | P1-A07、D 线（Makefile） |
| 2026-11-30 | P1-A05 路径校验与纠正的落地选择：上报段的阻挡检查放在预算之后，起点取上一个受理的上报点或权威轨迹最近点，任一可达即不算穿越（拐角弦不误判）；`BLOCKED`、`OUT_OF_BOUNDS` 计入速度窗口（§8.1“非 LAG 原因被拒绝”）；纠正消息由 `scene.Correction` 组好交 A07，原因优先取上报检查，其次取意图被拒或部分受理的原因 | §8.1 只写“每段线段与阻挡相交检测” | P1-A07、C06 |
| 2026-11-30 | P1-B09 进入世界与世界态存档的落地选择：①编排放 `gateway`（读协程内执行，不进地图循环），网关新增使用方接口 `LeaseStore`（`AcquireLease`/`RenewLease`/`ReleaseLease`，`authredis.Store` 实现）与 `CharacterReader`（`accountdb.Store`），`Config.NodeID` 必填且不含冒号；②进入顺序：票据鉴权（握手时已完成）→ 取租约 → 读角色行 → `Join`（世界态在 `Join` 内读，B 线不另读，与 S04 一致）→ 下发快照；任一步失败释放租约、回该步错误码，连接不断开；③每个心跳续期一次租约；连接关闭时等读协程退出后先 `Leave` 再释放租约（防止进入中途关闭漏掉离开）；④`persist.NewWorldStateStore(pool, clk)` 增加时钟参数（写 `updated_at`）；“失败重试并告警”做成装饰器 `persist.RetryingStateStore`，由 A16 的存档协程装配；⑤`NEW-CHARACTER-SPAWN-V1`：因 `Load` 在 `Join` 内、`JoinRequest` 没有出生点字段，首次进图读出生点只能在世界侧（A16“新角色落在出生点”），B09 不读它——D.md 他方请求里“P1-B09 首次进图读它”待 A 线确认改由 A16 读 | S04 把读档放进 `Join`，与 B09 原文“编排读世界态”“B09 读出生点”不一致 | P1-A16（出生点、存档协程装配 `RetryingStateStore`）、P1-B10、P1-B11、P1-D11（装配 `NodeID`、`Leases`、`Characters`） |
| 2026-11-30 | P1-A07 状态同步与下行预算的落地选择：①下行预算按单连接单 tick `WorldTickUpdate` 的编码字节计，只截 `moves`（由近到远、同距按 ID），截掉的进该观察者待发表、下一 tick 以当时状态补发；配置没有该键，暂用 `sync.PlaceholderBudgetBytes = 2048`（占位，设计未给），已在 D 线登记加键；②同一 tick 的多帧共享同一实体的 `EntityMove`/`EntityAppearance`，接收方（网关）只编码、不得修改；③玩家第一次同步发 `WorldSnapshot` 且该 tick 不发增量，之后每 tick 至多一帧，`server_tick` 取 tick 序号；④战斗与死亡事件经 `scene.Emit` 进入，看得见主体或本 tick 看着它离开的观察者与主体收到，`Private` 只给主体；⑤`scene.Snapshot` 供 A16 进图回包（快照经 `JoinResult` 还是 Downlink 发由 A16 定，二选一）；⑥非存活的 `life_state` 暂发 `DEATH_COMMITTED`，A15 细化 | 配置缺键；C05 下行口径 | P1-A15、A16、B07（网关不改共享子消息）、C05、D 线配置 |
| 2026-11-30 | DEC-2026-130① 落地（A 线在 P1-A07 顺带）：延迟补偿每用一次（`Verdict.Adopt` 且回挪 > 0）发 `security.cheat.signal`，字段 `signal_types=LAG_COMP`、`rewind_ms`（回挪毫秒）、`model_version`、`action=OBSERVE`、`map_id`，不计速度窗口、不断开；上限仍为 `lag_threshold_ms`。SEC-004 弱网测试的“不产生信号”改为“除 `LAG_COMP` 记录外不产生信号”。A04 弱网回归（10 分钟、单程 300 毫秒、8% 丢包，非 race 8 个种子）随 `check-go-norace` 加 `world/scene` 进 `make check` | 总指挥裁决 | P1-D10（事件字段登记 `LAG_COMP`、`rewind_ms`）、C06 |
| 2026-11-30 | DEC-2026-128 协议任务 b（DEC-2026-120①、121、124③、130，ISS-157、159）：只增字段，`published.txt` 追加，金样例不变。①`SelfState` 新增 `skills = 27`（`repeated SkillDisplay`：普攻、已装配与已解锁技能各一条）、`move_locks = 28`（`repeated MoveLockReason`）、`respawn_point_name_key = 29`；新消息 `SkillDisplay`（`world_combat.proto`：`skill_id` 1、`name_key` 2、`icon_id` 3、`aim_kind` 4、`movement` 5、`range_mm` 6、`shape` 7、`radius_mm` 8、`length_mm` 9、`width_mm` 10、`angle_mdeg` 11、`resource_id` 12、`cost` 13、`cooldown_ms` 14），新枚举 `SkillAimKind`（由 `target_rule` 归并为目标、方向、落点、自身）、`SkillMovement`（`movement_rule`），`ShapeKind` 追加 `SHAPE_KIND_NONE = 5`（配置 `shape: NONE`，只用于显示数据）；`range_mm` 为 0 对指向类技能表示“未知”（`qmj_s1` 的 `range_m` 仍为 null，ISS-101），客户端不做超距提示、普攻不追击直接提交，交服务端判定；②`EntityAppearance.rank = 16`，新枚举 `MonsterRank` 按 `monster_templates.rank` 现有八个取值（`NORMAL_MELEE`、`NORMAL_RANGED`、`NORMAL_HEAVY`、`RARE`、`ELITE`、`CAVE_BOSS`、`REGION_BOSS`、`TEAM_BOSS`；`06_data/04` DEC-2026-082 补充段只列了一个 `NORMAL`，数据与 `02_requirements/10`§2 用三种普通），玩家与木桩不填；目标框三种普通都显示“普通”；③复活点名称：`EntityDied.respawn_point_name_key = 6`（只填发给死者本人的那份）与 `SelfState.respawn_point_name_key`（断线重连时仍倒地）；地图源 `respawn_points` 目前没有显示名字段，名称键的来源由 A15 与 D 线定，空串时客户端显示通用的“就近复活点”；④`PositionCorrection.server_tick = 5`（位置所在的权威 tick），状态层存为 `lastCorrection.positionTick`，外推由 C 线随后跟进；⑤移动锁定：新枚举 `MoveLockReason`（施法、非存活、硬控），新消息 `MoveLockSync`（`WorldEvent.move_lock_sync = 11`，只发给本人，原因集合变化时发，空表示解除）；客户端预测在施法、非存活之外，服务端给了任一锁定原因也停止预测；⑥服务端只加协议字段，网关不需要填空值（proto3 缺省即空）；填值：`skills` 与硬控锁定归 P1-A09；P1-A07（131c2e7）先于本任务合入、未带新字段，`rank`、施法与非存活的 `move_locks`/`MoveLockSync`、纠正的 `server_tick` 由 A 线在 `world/sync` 与纠正生成处补填（建议随 P1-A09 一并，A 线在 A.md 登记）；复活点名称归 P1-A15；技能装配或解锁在世界内变化（GM 解锁、切功法）时目前没有下行把新的 `skills` 推给客户端，A 线需要时在合同变更里加；⑦客户端删去占位：`web/src/world/skill-display.json`（剑修 8 个技能的同值副本）、`combat-config.json` 的 `placeholderAttackRangeMm`（2000 毫米）、目标框层级留空、复活点固定文案（保留为空键时的兜底）；新增 HUD 文案键 `loc.ui.hud.target.rank.*`、`loc.ui.hud.death.point_named`；包体积（gzip）首屏 57.4 → 57.4 KB、session 6.6 → 6.6 KB、首屏加登录前 64.0 → 64.0 KB，HUD 分包 7.7 → 7.9 KB，世界分包 236.9 → 237.9 KB，进入装配 39.6 → 40.5 KB，状态层 23.7 → 24.4 KB、网络层 34.2 → 34.8 KB（生成代码变大） | DEC-2026-128 | P1-A07、P1-A09、P1-A15（填值）、P1-C06（按 `positionTick` 外推）、P1-C07（门派技能超距走近改读下发射程）、P1-C10、P1-C12、P1-D（复活点显示名来源）；ISS-151②已关闭，ISS-152、156②、157②、159① 的协议部分完成 |
| 2026-11-30 | P1-A08 属性聚合接入的落地选择：①每 tick 只在移动阶段开头重算一次待重算的实体（同 tick 生效于移动；效果阶段挂上或到期的来源下一 tick 生效，至多晚 1 个 tick）；②怪物以 `matrix.MonsterPanel` 的结果作基础面板，不经 `attr.Aggregate`（玩家的攻击区间成形按 `combat_rules.attack_spread_bps`，怪物按 `monster.spread_bps` 四舍五入，混用会改变 10§2 的值），战斗来源经 `attr.WithCombatSources` 叠加；③角色基础暴击、暴击倍率与灵力恢复作为 `realm` 提供者的固定来源，取值与 `sim.bodyKit.Naked` 相同（两份代码，建议 D 线把这三条移进 `rules/realm` 的公共函数后两边同调）；④`rules/attr` 新增 `RegenMP`（灵力恢复余数精确结转，与 `rules/combat/timeline` 同口径，时间轴暂未改调它）；⑤重算后只给本人发 `AttributesSync`；⑥GM 改属性是 `effect/gm` 提供者，`SetAttributes` 的落地在 P1-D07 | 设计未写重算时点；怪物模型与玩家聚合口径不同 | P1-A09–A11、A13、A16、D07、D 线（sim 基础来源） |
| 2026-11-30 | P1-B10 顶号的落地选择：①“旧会话在线”按 `lease:acct`（账号有角色持在线租约）判断；没有在线角色时登录直接就绪并取代之前的会话（会话版本加一、删旧会话、结束旧会话已握手的连接），保证一个账号只有一个权威会话（15§2.2）；②`ConfirmTakeover` 先按令牌里的版本比较加一，再经 `account.ConnectionEnder`（账号包定义，`gateway.Gateway.EndOlderSessions` 实现，`account.Deps.Connections` 必填，装配用 `account.ConnectionEnderFunc`）向旧连接发 `SessionTakenOver{OTHER_DEVICE}` 并关闭，等旧角色离开（`Leave(…, LeaveTakeover)`，连接仍绑定所以不用 `ForceLeave`）并存档、释放租约后才签发新会话，等待上限 `net.request_timeout_ms`，超时只记告警、选角回 `AUTH_CHARACTER_SETTLING` 直到旧租约过期；③选角：本会话的租约（含同账号另一角色）直接签票，被取代会话的租约先清理、仍在回 `AUTH_CHARACTER_SETTLING`，`CHARACTER_ONLINE` 不再由账号服务返回（C04 两种情况的区分不需要协议增量）；④`account.LeaseReader` 加 `AccountLease`，`SessionStore` 加 `PutTakeover`/`TakeTakeover`（`authredis` 实现）；⑤只在本节点结束旧连接，P1 单服；多节点时旧租约靠 TTL 失效 | 设计只写“旧会话在线”，未说选角页的旧会话与选角时的在线判断 | P1-B11、P1-C02、P1-C04、P1-D11（装配 `Connections`） |
| 2026-11-30 | P1-B11 断线重连（协议增量，只增不改，`published.txt` 追加）：①`HandshakeRequest.resume_connection_id = 5`、`HandshakeResponse.resume_last_seq = 15`、`resume_seq_known = 16`——序号按连接计数，跨连接判断“是否已处理”需要上一连接的最后处理序号；②网关为每条关闭的连接保留最后处理的上行 seq 与断开前 `net.request_timeout_ms` 内投递过的 `request_id`（保留 `net.disconnect_timeout_ms`，内存，单服），新连接重发其中的 `request_id` 丢弃不执行；③`EnterWorldRequest` 先关闭同账号的其他连接（本会话旧连接回 `DisconnectNotice{CHARACTER_LEASE_HELD}`，被取代会话的回 `SessionTakenOver`）并等其离开存档，一个账号同一时间只有一条在世界里的连接；④`ResumeAck` 由网关消费（重连完成数与耗时），不投递世界，A16 不用处理；⑤15§4 的“未完成事务查询”P1 没有资产事务，为空步 | 序号按连接计数，原协议没有跨连接的已处理序号 | P1-A16（`ResumeAck` 不再到世界）、P1-C01、P1-C12、P1-D11 |
| 2026-11-30 | P1-A09 技能施放状态机的落地选择：①施放机 `world/combat/cast` 的技能合同取 `bind.TimelineKit` 的 `ManualKit.Skills`（与时间轴内核同一份，普攻冷却即门派基础普攻间隔），功法机制取 `kit.MechanicsAt`；②拒绝顺序：存活、`cast_seq`、技能存在、解锁、装配、动作、冷却、灵力、机制条件、目标、距离，各回各的码，拒绝不改状态；距离按中心距含边界，`range_m` 为 null 的指向类技能不校验（ISS-163）；③`cancel_rule`：`DEFAULT`/`BEFORE_COMMIT` 前摇可取消、`NONE` 不可（ISS-163）；④前摇加后摇为 0 的瞬发（普攻）不锁移动，其余施法期间锁移动（`MOVE_LOCK_REASON_CASTING`）；⑤灵力恢复从效果阶段移到每个 tick 开头（命令之前），与时间轴内核同序，60 秒木桩事件时刻因此逐条一致；⑥调试解锁只在会话内存（`entity.Loadout.Debug`），需构建开关 `cast.Config.DebugUnlock` 且会话有 GM 权限或在试验场实例，GM 会话结束（`scene.EndGMSession`）立即失效，带解锁或在试验场的施法埋点打 `TestMarked`；⑦新增 `WorldEvent.self_skills_changed = 12`（`SelfSkillsChanged` 五个字段，`published.txt` 只追加），协议任务 b 的 `skills`、`move_locks`/`move_lock_sync`、`rank`、`PositionCorrection.server_tick` 由本任务填值；⑧客户端删去 `range_mm`=0 即未知的分支；⑨基础暴击、暴击倍率、灵力恢复收进 `rules/realm.CharacterSources`，world 与 sim 同调（D 线同意由 A 线代做） | DEC-2026-106①、110、120①、128b、131；P1-A08 合同变更③ | P1-A10、A11、A14、A16、A17、C10、C 线技能栏、D07、F 线（断岳距离） |
| 2026-11-30 | P1-A10 命中几何的落地选择：①形状纯函数 `rules/combat.Shape` 用整数毫米而非米（与协议、地图同单位，避免浮点坐标），P1-A21 同调；②施法开始定下的 `WarningShape` 就是提交时判定的形状（`hit.ShapeOf`），顶点或圆心在开始时固定；③单体技能的预警半径取 `range_m`，配置为 null 时不限（ISS-163）；④目标按距离再按实体 ID 选取，命中不计体积（点目标）；⑤`combat.counter.performed` 的服务端部分只记“开始时在预警内、提交时已离开且存活”的目标，`counter_type=DODGE`，字段另加 `entity_id`（D 线登记事件字段时按此）；⑥安全区内施放有命中区域或指向目标的技能回 `SKILL_IN_SAFE_ZONE`，指向安全区内的目标回 `SKILL_INVALID_TARGET`，安全区内的目标提交时不被命中 | 设计未写形状坐标单位、预警与判定的对应、躲避的判定口径 | P1-A11、A14、A17、A21、C11、D10 |
| 2026-11-30 | P1-D10、P1-D07 的落地选择：①`telemetry.Event` 只增字段（`RootEventID`、`SchemaVersion`、会话四字段），`Field` 增 `KindFloat`（只给客户端测量值），`Class` 增 `ClassDomain`；事件类别以登记清单 `server/internal/telemetry/events.yaml` 的 `type` 为准，生产者填的 `Class` 被覆盖（A09 的 `combat.skill.*` 以 TELEMETRY 发出，按 DOMAIN 落盘、不丢）；②`Emit` 的成功只表示入队，`EmitSync`/`Flush` 返回才保证在文件里；TELEMETRY 队列满丢弃计数，BUSINESS/DOMAIN/AUDIT 满了返回 `ReasonSaturated`；③账号只落 HMAC 匿名 ID，新环境变量 `SHJ_TELEMETRY_DIR`、`SHJ_TELEMETRY_ANON_KEY`；客户端上报 `POST /telemetry/v1/client-events`（会话令牌 Bearer，`SessionVerifier` 由 D11 用账号服务实现，登录前事件由客户端缓存到拿到会话）；`combat.skill.resolved` 主体为 none（怪物也施法）；`security.cheat.signal` 三种来源靠可选字段并存；④GM 调试接口请求头 `X-Shj-Gm-Key`/`X-Shj-Gm-Session`/`X-Shj-Gm-Operator`，口令 `SHJ_GM_KEY`；gm.proto 没有“结束会话”RPC，会话以空闲超时结束，world 侧的会话清理与角色→实体解析用 gmapi 里的可选接口 `SessionEnder`、`TargetResolver`（不改 `WorldDebugger`，world 未实现时不影响编译）；GM 输入的工程安全界（属性 0..10^12、一次刷怪至多 50、每秒伤害时间窗至多 1 小时）不是玩法数值，写在 `gmapi/debug_routes.go` | S04 未定落盘保证、类别归属与 GM 会话结束方式 | P1-A（world 实现 GM 调试命令、`EndGMSession`、`ResolveTarget`）、P1-C13、P1-D08、P1-D11 |
| 2026-11-30 | P1-A11 伤害结算的落地选择：①战斗随机的战斗事件 ID 取施法根事件 ID（地图内递增），命中序号取该施法命中序（从 1 起，按 A10 选取顺序），用途标签 `atk`、`crit`、`block`；根事件 ID 目前只在地图实例内唯一，不同地图同号施法的随机序列相同（确定性不受影响），需要全局唯一时由 P1-A16/A20 给根事件 ID 加实例前缀；②`rules/combat` 新增 `ApplyDamageInto`（带复用缓冲，结果与 `ApplyDamage` 相同，后者改调它）；③可暴击恒为真，与时间轴内核一致（技能表没有可暴击列）；④场景修正行：两名玩家之间 PVP，其余取 `scene.Config.CombatScene`（空为 PVE，洞天等场景由 A16 装配时给）；⑤玩家战斗状态只给玩家（怪物脱战回位归 P1-A14），存 `entity.Combat.State`，指向敌对目标的施放受理时与每次命中时进入，窗口半开；⑥**分配阈值待主持人确认**：结算器自身零分配，但 `combat.ResolveHit` 每次命中派生三条 `RNG_COMBAT` 流，`platform/rng` 每次派生分配 1 次，故每次命中 3 次分配（`BenchmarkResolveHit` 约 0.6 微秒、336 字节）；原阈值“不超过 1 次”按一条流估算。建议：阈值改为“不超过随机流派生次数（3 次）”，或走合同任务给 `platform/rng` 加不分配的派生入口（如 `(*Source).Reset(purpose, eventID, seq, tag)`）后降到 0；⑦`combat.session.started`/`ended` 尚未登记，已在 D 线他方请求登记字段 | 任务未写种子取值、场景修正行与战斗状态的进入时点；P1-A11 原阈值与公式库的流数不符 | P1-A14（仇恨进入战斗调 `session.Rules.Engage`）、A15（`Lethal` 后死亡判定）、A16（装配 `Resolver`、`Session`、`CombatScene`）、A17（`SettleDefault` 调 `resolve`）、A20（明细留存）、D07（`DamageLog`）、D10（事件登记） |
| 2026-11-30 | P1-A13 刷新池的落地选择：①怪物强度节点取模板 `node_lo`（10§2“出生时由配置确定强度节点”，模板只给区间）；②刷新随机走 `RNG_GEN`（05§3.3 只列三条流，刷新属于“生成”），生成事件 ID 为（地图实例种子 ⊕ 池序号<<40）+ 池内事件计数，刷新延迟在 `[下限, 上限]` 闭区间均匀取整毫秒；③预算按时钟整点小时分桶（`PER_HOUR_PER_LINE`），用尽后延到下一整点（DEFER），首步补满也计入预算；④出生点约束配置里没有键，先用占位常量 `spawn.DefaultPlacement`：与存活实体间距 1 米、离安全区 5 米、每步最多试 32 个点（09§6 第 2 条；已在 D 线他方请求登记参数键，“玩家视野中央不直接生成”未实现，待 P1-A14/A16 有视野数据后补）；⑤池内怪物死亡后由刷新器从实体表移除（尸体保留时长与死亡表现归 P1-A15，A15 若要保留尸体则改为 A15 移除、刷新器只看 `Alive`）；⑥`monster_templates` 的 m101–m103 仍是 draft（P1-D04 为过 CFG-CHK-003 保留），`ActiveRows` 里没有它们，`TemplatesFrom` 由调用方传行集合，测试用 `Rows`；正式装配（A16）需要 D 线把三行转为 active 或主持人裁定 P1 运行时可用 draft 模板；⑦`entity.Home`（池、出生点、回位半径）供 P1-A14 回位；⑧新增 `mapdata.Map.NearSafeZone` | 设计未给出生点间距与安全区距离、节点取值、刷新流 | P1-A14、A15、A16（装配 `spawn.New`、`Factory`、行集合）、A19（`Factory.Dummy`）、D 线（参数键、模板状态） |
| 2026-11-30 | 检查流程提速（DEC-2026-134，用户已确认改 AGENTS.md）：①`make check` 的 Go 静态检查、Go 测试、前端、其余脚本四组并行，日志按步骤分文件写到 `reports/check-logs/`，失败时汇总列出失败步骤；离线 Go 单测与非 race 大样本检验用 Go 测试缓存（去掉 `-count=1`），测试读的 `data/`、`proto/`、`.env.example` 与 web 两份公用数据在 `server/` 之外、Go 不跟踪，改用这些文件的内容哈希（`tools/checks/data_stamp.sh`）作链接参数进缓存键，连开发机的 `make test` 仍 `-count=1`；缓存安全检查 `tools/checks/cache_safety.sh` 并入 `check-scripts`；②新增 `make check-quick`（相对 `origin/main`，`SINCE=` 指定起点；Go 包＝改动包及依赖它们的包，`web/`、`proto/` 等有改动才跑前端，gofmt、导入方向、禁用调用、guard 总跑；范围由 `shj-check scope` 计算，有测试）与 `make check-main`（在 `main` 上跑全量）；③AGENTS.md §3 第 5 步与 §10：推送前跑一次完整 `make check`，变基后只跑 `check-quick`（范围＝自己的改动＋新进来的改动），仅当新进来的提交动了 `proto/`、`server/internal/platform/`、`server/internal/rules/`、`server/go.mod`、`Makefile`、`web/budget.config.json` 时重跑完整检查；`make check-main` 由主持人约每合入 5 个提交安排一次，失败停合入先修 | 完整检查太慢，每条任务变基后重跑全量，并行 agent 排队 | 全阶段；P1-D22 |
| 2026-11-30 | P1-A14 怪物行为的落地选择：①仇恨衰减 2%/秒、迟滞 10%、离开合法战区 3 秒取 10§4 原值，但配置没有键，与卡住时长（3 秒）、重算路径间隔（0.5 秒）、每 tick 决策预算（64 只）一起放占位 `ai.DefaultRules`，已在 D 线登记参数键；②“超出追击距离”按目标离怪物出生点超过 `leash_m` 判定（从仇恨表剔除，表空回位），“合法战区”取池的 `return_radius_m` 圆（怪物在圈外满 3 秒回位）；③进入仇恨半径的玩家以仇恨 0 入表；仇恨以千分之一点为单位，P1 只有有效生命伤害一项（治疗、承伤、固定仇恨 P2）；④回位开始即回满生命、清护盾与持续伤害，途中免伤不加仇恨；寻路失败或卡住直接放回出生点；⑤怪物出手间隔取模型普攻周期（施放机对怪物按 `Combat.Interval` 设 `BasicReady`，怪物技能 `cooldown_ms` 为 0，ISS-148）；⑥弹道在提交点发射，飞行时间按距离 ÷ 弹速向上取整，发射与落地两次检查连线阻挡；持续伤害（幼蛇毒）的种子为施法根事件、命中序 << 16 + 跳序，挂上时快照攻击方面板（`snapshot_on_commit`） | 设计只给数值未给配置键；“追击距离”“合法战区”的量法与回满时点设计未写 | P1-A15、A16（装配 `ai.New`、`Pather`）、A17（效果容器接管 `entity.Dot`）、D 线（参数键） |
| 2026-11-30 | P1-A15 死亡与复活的落地选择：①怪物尸体不保留：死亡阶段由场景把死亡怪物移出实体表（A13 合同变更⑤的“刷新器移除”改为场景移除，刷新器照旧按“不在表中”安排重生），可见者收 `EntityDied` 后收原因为 `LEAVE_REASON_DIED` 的离开；木桩死亡留在表中（`DEATH_COMMITTED`），重置方式由 P1-A19 定；②P1 没有复活等待，`respawnable_at` 取死亡时刻，P1 的死亡在同一个死亡阶段内走完 `DYING_LOCKED`→`DEATH_COMPUTED`→`DEATH_COMMITTED`→`RESPAWNABLE`（无事务，状态只在内存）；③复活恢复量按上限 × `restore_bps` ÷ 10000 向下取整（设计未写取整），至少 1；④“最近的复活点”按离死亡位置的直线距离，同距取地图源顺序第一个，地图的全部复活点都算已激活（P1 没有营地激活）；⑤复活点名称键读地图源 `respawn_points[].name_key`（D 线待加），为空时客户端显示“就近复活点”；⑥复活在视野外时可见者只收 `entities_left`、不收 `EntityRespawned`（`wsync.Event.SeenOnly`） | 设计未给尸体保留、复活等待与取整；C05 ④⑤ | P1-A13、A16（装配 `death.RulesFrom`）、A19（木桩）、C 线死亡界面、D 线（`name_key`） |
| 2026-11-30 | P1-A16 进入与离开世界的落地选择：①`zone.Exec` 循环任务队列（与命令队列同容量、不阻塞、满了 `WORLD_BUSY`），tick 开头、命令之前按到达顺序执行，`Join`/`Leave`/GM 调试命令都经它进循环；②P1 不存境界、功法与技能栏：进图取初始节点（最低节点，DEC-2026-108）、门派 `manual_ids` 第一个功法、能装配的已解锁技能（`skill.ValidateBar` 接受的最长前缀）；③进图回包快照取上一 tick 同步时的状态（`server_tick` 早于下一帧增量，C05②），同步阶段不再发快照（A07⑤ 二选一定为经 `JoinResult`）；④存档生命为 0（死着离开）进图落最近复活点并按复活比例恢复，存档位置不可站立同样落最近复活点；⑤周期快照在同步阶段按每名玩家上次导出起满 `snapshot_interval_ms` 导出，存档队列满时丢弃计数，下一间隔再导；离开在循环里导出最终快照并移除实体，在调用方协程存档后返回；⑥`world.session.entered` 的 `spawn_id` 恢复存档位置时为空、`queue_ms` 恒 0；`world.session.ended` 的 `effective_s` P1 无活跃采样取全程，`exit_reason` 取 `LOGOUT`/`DISCONNECT`/`TAKEOVER`/`REVOKED`/`VIOLATION`；⑦正式装配 `world.Assemble`：刷新模板默认读 active 行（DEC-2026-135②），`CombatScene` 为 PVE；`world.Deps.Downlink` 必填（网关与世界互相依赖，装配时先建转发再填）；⑧世界侧对 `RetryingStateStore` 重试后仍失败的存档记错误日志并计入 `Service.Metrics().SaveFailures` | 设计未写进图装配、快照与增量的 tick 衔接、离线死亡的进图处理与埋点取值 | P1-B09–B11、C05、D10（埋点取值）、D11（装配 `Assemble`、`NewService`、`Run`、`Downlink`） |
| 2026-11-30 | P1-C 跟进批（DEC-2026-129 补充、132、131，P1-B10、B11）的客户端落地选择：①点地路径提交前先拉直（整段不被边表挡才跳过中间点）再去共线点（偏离不超过 `predict-config.json` 的 `collinearEpsMm` = 10 毫米），分段由预测器做：握手 `path_max_points` > 0 且剩余路点超限时只发前 N 点，走到该段最后一点的同一帧发下一段、不发 stop，最后一段走完才发 stop；0 或没有握手视为不限；②选角遇到 `AUTH_CHARACTER_SETTLING` 的自动重试放在账号状态层（`settling-config.json`：间隔 500 毫秒起、每次翻倍、封顶 4 秒，总等待 = `request_timeout_ms` × 2，最后一次间隔截到剩余额度），超时报新失败类 `settling-timeout`（文案键 `loc.err.auth_character_settling_timeout`“角色正在退出，请稍后再试。”）；账号接口发生在第一次握手之前，`request_timeout_ms` 取最近一次握手下发值（进入世界后每次握手成功都交给账号层），还没握过手时用配置里的 10000 毫秒（与 `WORLD-NET-V1.yaml` 的 `net.request_timeout_ms` 同值）；顶号确认本来只走登录返回的 `TAKEOVER_REQUIRED`，选角没有顶号路径，确认请求不设客户端超时，期间按钮保持处理中；③重连握手带 `resume_connection_id`（最近一次握手成功的连接，连不上的中间尝试不改它）；握手响应 `resume_seq_known` 为真时，上一连接上“结果未知”的命令按发出时的 seq 对账：不大于 `resume_last_seq` 的标新状态 `processed`（不可重发，结果看快照与后续下行），更大的标 `queried`（允许上层用原 request_id 重发，不自动重发）；不知道则全部保持 `unknown`；`ResumeAck` 照旧在应用快照后发；④`DisconnectNotice{CHARACTER_LEASE_HELD}` 归入 `session-lost`（不自动重连），HUD 失效框新增 `other-window`“已在另一个窗口连接”；⑤`SelfSkillsChanged` 整体替换自身的 `skills`、`equippedSkillIds`、`basicAttackSkillId`、`unlockedSkillIds`、`manualId`；⑥进入世界失败（地图不可用、租约被占、UNAVAILABLE）由 `enterWorld` 主动断开并释放数据源，已有逻辑，补了回归测试；⑦包体积（gzip）首屏 57.4 → 57.4 KB，首屏加登录前 64.0 → 64.3 KB（session 分包 6.6 → 6.9 KB，余量 0.8 KB），世界分包 238.0 → 238.5 KB，进入装配 40.7 → 40.9 KB | DEC-2026-129 补充、131、132；P1-B10、B11、B09 | P1-C 他方请求表 5 项已完成 |
| 2026-11-30 | DEC-2026-135① 与 136① 在 A 线落地：①暴击流、格挡流按需派生做在世界侧结算器（`world/combat/resolve` 的 `lazyStreams`），公式库 `ResolveHit` 不改：概率为 0 或技能不可格挡时该抽取直接为假、不派生；结果与总是派生三条逐次相同，`Rolls` 仍三项，未派生的一项流审计无算法、抽取数 0；每次命中分配次数等于派生次数（1–3），测试锁住；②`spawn.DefaultPlacement`、`sync.PlaceholderBudgetBytes`、`ai.DefaultRules` 删除，改读 `WORLD-RUNTIME-V1`（`spawn.PlacementFrom`、`downlink_tick_budget_bytes`、`ai.RulesFrom`，仇恨衰减按 `_per_s` 取 1 秒间隔），三处构造在缺值时报错不再有代码默认值 | 公式库按需派生会让数值工作台的强制分支（`gmapi/calc`）在暴击率 0 时失效 | P1-A11、A13、A14、A07、D 线（工作台不受影响） |
| 2026-11-30 | P1-D07 世界侧的落地选择（A 线随 P1-A16）：①`SetAttributes` 每个覆盖项是该属性的一条固定值 GM 来源（`attrs.GM`，永久层，与其他来源一起整体重算并受上限截断，不做逆运算），`replace_all` 先清掉之前的 GM 来源；②无敌时伤害照常结算、发事件、记明细，结算后目标生命恢复为结算前、不致死；③`Entity.GMSession` 在 GM 会话首次对该角色解锁或切功法时置真（`JoinRequest` 无 GM 权限字段），`GM_RANGE_ONLY` 用于没有 GM 会话 ID 的调用，构建开关关时 `GM_DEBUG_DISABLED`；④GM 刷怪的回位圈取模板 `leash_m`、出生点为刷出点，散开摆放按半径四分点逐个找可站立点；GM 木桩取初始节点锚点，`fights_back`、`moves` 归 P1-A19；⑤战斗日志 `event_id` 为实例内递增、`root_event_id` 为施法根事件、`seed` 为（根事件 ID << 16 \| 命中序），`factor_fp` 为本步值与上一步之比；⑥跨实例传送与 `OpenRange`/`CloseRange` 归 P1-A19 | D07 未定属性覆盖口径、无敌的结算方式与 GM 权限来源 | P1-D07、P1-A19、P1-A20 |
| 2026-12-01 | P1-A17 战斗上下文的落地选择：①通用行为的效果放置同时间轴绑定（护盾、霸体、增益、门派资源落施法者，提交点施加一次；持续伤害、印记、控制与无状态的处理器效果落每个命中目标；无状态的持续伤害效果是提交点以预警形状为区域的地面区域），内核在调 `OnCommit` 之前施加施法者侧效果与地面区域，`OnHit` 只取代目标侧（`SettleDefault`）；②控制类状态（硬控、定身、击退、行为限制）P1 不施加，需 `combat.ApplyControl` 的递减与动作锁，随第一个带控制的门派（P2）；③条件来源的标签为 `TARGET_HAS_<状态 ID 大写>`（目标带该状态时成立，与时间轴绑定的 `TARGET_HAS_FLAW` 同写法）；④模块发起的结算（`Damage`、`ApplyEffect` 的直接伤害、`SpawnZone`）命中序为 `1<<15 \| 弹道命中序<<8 \| 序号`，地面区域第 k 跳第 i 个目标为 `区域命中序<<16 + k<<8 + i`，与选取命中、持续伤害跳互不相交；⑤`AddSchoolResource` 的实例无到期时间（消耗、死亡清除；脱战结束 P1 未做），需要按节点持续时间的层数用 `ApplyEffect` 带持续时间的效果行；⑥钩子失败的施放结果为 `ABORTED`、`interrupt_reason=BEHAVIOR_FAILED`，`OnEnd` 收 `CastFailed`；死亡或离图中止的施放 `OnEnd` 收 `CastInterrupted`；⑦施放结束前已提交的消耗与冷却不退还；⑧`Heal` 返回 `ErrUnsupported`（P2）；⑨`cast.CheckRegistry` 已实现并有测试，但不接进启动与 data-check：正式效果行的 `consume_target_status_bonus` 等处理器键尚未注册，F02 注册剑修的键后（其余门派随各自任务）接入（F 线他方请求已登记）；⑩怪物回位清空效果容器时，处理器效果提供的属性来源到下一次容器变化才撤下（P1 怪物不带处理器效果） | P1-S06 未定通用行为的效果放置、条件标签写法与模块结算的种子 | P1-F02、F03、A18、A20、D11（接入检查） |
| 2026-12-01 | P1-A18 `combattest` 的落地选择：①S06 的 `Options` 加 `Behaviors map[SkillID]BehaviorID`（在配置之上设 `behavior_id`，键进配置前就能用夹具测模块），`Hit` 加未导出的日志序号（`AssertFormula` 据此取记录的输入），其余接口不变；②`resolve.Detail` 新增 `In`（直接命中的完整公式输入：带条件折算后的双方面板、行数值、种子，缓冲清空）与持续伤害的 `Periodic`/`Tick`/`Dot`，“等于公式库结果”与 A20 重放都从它重算；③`Options.Seed` 异或进战斗事件 ID，0 与线上一致；④`Cast` 在当前时刻生效、`Advance` 按 tick 推进，与地图循环“命令在下一 tick 处理”差最多一个 tick，结算相同（`TestFixtureMatchesLoop` 用真实 `zone.Zone` 对照）；⑤一行建施法者里的装备、兽魂与标准构筑（TR-07、TR-08、TR-05）按 `test-range.md`§5 在 P2、P3 交付，夹具与 `RunCase` 遇到时让测试失败并写明归属；玩家镜像（TR-03，P4）、出手策略（TR-24）、强制暴击（TR-21，P1-A20）、治疗类期望（P2）同样处理；⑥会动或还手的木桩用怪物模板 `m101` 的普攻与移速，回位圈放大；⑦新增 `Scene.ApplyStatus` 供 TR-09 与用例的 `apply_status`、装配 `statuses` | S06 只定了夹具接口；任务要求的装备、兽魂、标准构筑所依赖的试验场功能排在 P2、P3 | P1-F02、F03、A19、A20，P2/P3 的 TR-05、07、08 |
| 2026-12-01 | P1-A17 跟进（F 线他方请求 2026-12-01 ①②④⑤与 `CheckRegistry` 范围）：①**功法节点被动**：`cast.Book.Passives(功法, 节点)` 读 `manuals.passive_nodes`，按境界顺序累计到角色所在境界（与时间轴绑定的 `Mechanics[i]` 同口径）；玩家的有效功法（含 GM 切功法）与节点决定应挂集合，`handler_id` 已注册的节点效果作为常驻实例（`entity.Effect.Passive`、无到期、**不带 `status_id`**——节点行的状态是处理器施加给别人的，如破绽）放进容器并调 `OnApply`；装配、切功法、换节点、GM 会话结束时（`SetLoadout` 与 `skillsChanged`）整体比对替换，撤下的收 `OnExpire(REMOVED)`；死亡照旧清空容器（不调 `OnExpire`），复活时重新挂上；未注册处理器的节点不挂（由配置检查报出）。②**命中钩子**：每次直接命中（通用结算、模块 `Damage`、`ApplyEffect` 的直接伤害）在伤害、事件与仇恨之后，按此顺序调用：目标容器里处理器实例的 `OnTakeHit` → 攻击方的 `OnHit` → 致死时攻击方的 `OnKill`，各按容器顺序（先复制实例表，钩子改容器不影响本轮）；`HitEvent.Ref` 为结算的技能行或效果行，`Root` 为施放根事件，`Depth` 为触发深度：施放内的结算为 0，钩子里发起的结算为派生（深度 +1）；深度 ≥ `trigger.max_depth`（现为 1）的事件不调钩子；持续伤害跳与地面区域跳按 05§8.1 不作为根事件，不调钩子；效果行有 `trigger.event` 时内核先过滤：只放行对应时机（`HIT`→`OnHit`，`CRIT`→暴击的 `OnHit`，`TAKE_HIT`、`KILL`），`trigger.condition` 为 `TARGET_HAS_<S>`/`TARGET_<S>` 时要求另一方带状态 `<s>`（小写，与时间轴绑定的 `conditionStatus` 一致），同一效果对同一目标同一根事件只放行一次，有 `icd_ms` 时按持有者与效果计内置冷却（记录在 `entity.Combat.Fires`，死亡不重置）；没有 `trigger.event` 的行每个时机都调用、不计冷却；未声明 `icd_ms` 的行不套 `trigger.default_icd_ms`（节点被动是逐击计数的机制，套默认冷却会与时间轴不符），派生结算另受 `trigger.rate_per_second` 限制：钩子里发起的 `Damage`、`Shield`、`ApplyEffect` 每角色每秒超过上限的被拒（`errRateCap`，不排队）；钩子上下文没有施放帧，派生结算的种子取根事件 0（A17 ④已有的限制，A20 明细留存时一并处理）。④**脱战清除**：`combat.session.ended` 时清掉该玩家持有的全部 `SCHOOL_RESOURCE` 实例与他施加在任何实体上的同类实例（别的来源施加的保留），处理器实例收 `OnExpire(OUT_OF_COMBAT)`；A17 合同变更⑤的“脱战结束 P1 未做”由此完成。⑤**`combattest` 地形**：`Options.Terrain{Walls, NoStand}`（多边形顶点，任意绕向）：墙阻挡与其边界相交的线段、墙内与边界不可站立；`NoStand` 只是不可站立、线段可越过；移动、位移、视线与弹道都读它，夹具里怪物寻路仍是直线。⑥**`cast.CheckRegistryCreatable`**：只校验 `classes.creatable_this_phase` 门派的技能与怪物技能（`monster_owner` 非空）的 `behavior_id`、这些技能 `apply_effect_ids` 的效果与可创建门派功法节点效果的 `handler_id`，兽魂技能与未开放门派不报；`CheckRegistry` 保留为全量校验；两者都未接入启动与 data-check，由 F02 注册剑修键后接入 | F 线开工核对（6851f19）：处理器时机内核未调用、节点被动未挂、脱战未清、夹具无地形、全量检查必然失败 | P1-F02（接入 `CheckRegistryCreatable`）、F03、A20（派生结算种子） |
