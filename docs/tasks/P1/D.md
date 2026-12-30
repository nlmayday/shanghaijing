# P1 D 线：工具、配置与运营台

本阶段目标：录入 P1 的全部配置和青丘外围白盒地图，做出地图烘焙工具、GM 试验场第一版、机器人和埋点落盘，把游戏部署到开发机并能从别的设备访问。

拥有目录：`data/**`、`server/internal/{gamedata,gmapi,telemetry}/**`、`server/internal/sim/**`（P0-D11 起由 D 线维护，`docs/tasks/README.md`§2 的表还没列，见 ISS-132）、`server/cmd/**`、`ops/**`、`tools/**`、`deploy/**`、`Makefile`、`proto/shj/v1/{gm,config}*.proto`。

共同约定：

- 配置里的数值一律取自设计文档写明的章节，录入时在配置文件头注释写出处（文档名与节号），不写推测值。
- 配置文件的目录名与表名按 P0 定下的 `data/README.md`；下面写的“某某域”指 `06_data/04`§2 的配置域。P0 已经录入并校验过的数据（门派、技能的数值字段、怪物数值模型等）不重录，本阶段只补运行时才用到的字段。
- 配置加载沿用 P0 的规则：全量校验通过才生效，任何一张表失败则整次失败。
- GM 试验场页面放 `ops/`，不打进玩家包；服务端接口只监听内网地址。
- Go 代码部分（`gmapi`、`telemetry`、`sim`、`server/cmd`）同样先写测试。Go 写的命令行工具沿用 P0 的做法放 `server/cmd/shj-<名称>`（P0 已有 `shj-cfg`、`shj-check`、`shj-sim`、`shj-workbench`），可复用的逻辑放 `server/internal/` 下自己线的包；`tools/` 放 Python、TypeScript 工具与脚本。
- 新增的 `make` 目标照 P0 `Makefile` 的写法带 `## 说明`，`make help` 能列出。
- 完成标准里的基准与耗时阈值是工程初值，P1 首次实测后复核（ISS-046）。

## 任务

> P1-D05 已移到 F 线，编号改为 P1-F01。技能、装备效果与神通的逐个实现归 F 线（`F.md`），本线只做引擎和上下文能力。

- [x] **P1-D01 运行参数配置：世界、网络、反作弊、复活、角色名**（S；依赖 P1-S02）
  - 依据：`05_technology/01`§4.1、§8.1、§8.2；`06_data/04`§10 的 `anti_cheat_rules`；`02_requirements/12`§10；`02_requirements/15`§2.2、§3.1；FR-MOVE-001、FR-ACC-002、FR-ROLE-001；DEC-2026-104④
  - 测试先行：
    - [x] `gamedata`：加载后 `world_runtime.tick_hz`、可见范围进入与离开半径、心跳与断线超时、帧大小与消息速率上限等于技术基线§4.1 的初始值（测试逐键断言）
    - [x] `anti_cheat_rules` 至少有“记信号”“断开会话”两档速度窗口，`auto_punish` 为假（CFG-CHK-019）
    - [x] 命令类令牌桶只配了本阶段用到的类别时校验通过；出现未定义的命令类时失败
    - [x] 登录限流参数集 `ACCOUNT-AUTH-RATE-V1` 三个维度都有窗口、次数与突发；缺任一维校验失败；初值逐键断言（DEC-2026-106②）：账号 15 分钟内失败 5 次、锁定 15 分钟；设备每分钟 10 次、突发 10；IP 登录加注册每分钟 30 次、突发 30；注册另限每 IP 每小时 10 次；各维均无处罚字段
    - [x] 角色名最小词表只含冒充官方类词与禁用字符；完整词表不在仓库里，由环境注入（DEC-2026-106③）
  - 实现：
    - [x] 世界地图域的 `world_runtime`、`net` 参数集（形式按 ISS-039 的裁决，P1-S02 建 Schema；P0 的重连参数 `net.reconnect_*` 一并收进来，客户端 `reconnect-policy.json` 改为由它生成或与它核对）、举报处罚与反作弊域的 `anti_cheat_rules`
    - [x] PK 死亡域的 `respawn_rules`：复活位置规则与恢复比例本阶段使用；Schema 必填的保护时长、解除动作、防骚扰字段按 12§10 照录，运行时 P4 才读
    - [x] 账号基础域的角色名规则（`account/names`：长度、禁用字符、冒充官方的最小词表）、角色槽数（`account/slots`）、登录限流参数集 `ACCOUNT-AUTH-RATE-V1`（账号、设备、IP 三维，初值见阶段 README 已裁决项）、Argon2id 参数
  - 完成标准：`make data-check` 通过；CFG-CHK-019 对正式数据通过；CFG-CHK-001 指向 `pk/respawn_rules` 的“目标域尚无数据”告警清零（P0-G04 结转，DEC-2026-104④）

- [x] **P1-D02 地图烘焙工具**（M；依赖 P1-S05）
  - 依据：`03_content/10`§1、§2、§6、§7；`02_requirements/09`§9、§10.1；`05_technology/01`§8.1“路径”一行；`docs/architecture/world-projection.md`§2；FR-MAP-001、FR-MOVE-001
  - 测试先行：
    - [x] `server/cmd/shj-mapbake`（烘焙逻辑放 `server/internal/gamedata/mapbake`）：对 P1-S05 的样例地图烘焙，输出与期望结果逐字节相同；同一输入烘焙两次结果相同
    - [x] 场景镜头系数低于 0.6 或场地区域越出地图范围：报错；未写时按 1 写入产物（P1-S05、world-projection.md §2）
    - [x] 阻挡多边形自相交、顶点越出地图范围、未闭合：报错并指出对象 ID
    - [x] 出生点、复活点、刷新池圆心落在阻挡内或不可达区域：报错
    - [x] 怪物出生圆边缘距安全区边缘小于规定距离：报错
    - [x] 每个刷新池到营地安全区至少有一条可走路径；否则报错
    - [x] 阻挡多边形离主环路小于规定距离：报错
  - 实现：
    - [x] 命令行工具：读 `data/maps/<地图ID>/map.yaml`，写导航网格、阻挡边表和内容哈希
    - [x] `make maps` 烘焙全部地图；烘焙产物不进 git
    - [x] 输出一张调试图（阻挡、安全区、刷新池、路线叠加），供白盒走查
  - 完成标准：测试通过；`make maps` 在干净检出上可重复执行
  - 交付说明：距离类阈值放参数集 `world/params/WORLD-MAP-RULES-V1`（出生圆到安全区边缘 18 米、阻挡到主环路 4 米，`03_content/10`§6），`-distance auto` 对 `test_` 地图关闭；可达性用 0.5 米网格八邻接、斜走不切角，起点为第一个出生点，“营地”指含出生点的安全区；探针线段（README §5.1“手挑”）源文件格式里没有位置，烘焙时取该地图目录下 `expected.probes.json` 的线段名与端点、重算 `blocked`，没有该文件时为空列表；调试图为 `dist/maps/<id>/map.debug.svg`
  - 跟进（DEC-2026-111）：探针线段写在源文件 `probe_segments[]`（名称、两端点 a/b，米），烘焙工具从它算 `blocked`，`expected.probes.json` 只作比对的期望结果、不再读；可达性改为所有出生点、复活点两两可达，失败报两个点 ID；`enabled: false` 的对象只做边界检查；新增步行时间规则 `MAP-CAMP-WALK`、`MAP-EXTRACT-WALK`（参数 `map_rules.camp_to_pool_walk_max_ms`、`map_rules.pool_to_extraction_walk_max_ms`，`02_requirements/09`§3.1，按 `CLASS-BASE-STATS-V1.base_move_speed_mm_s` 换算）

- [x] **P1-D03 青丘外围白盒地图数据**（M；依赖 P1-D02）
  - 依据：`03_content/10`§3.1、§5.1；`02_requirements/09`§3.1、§4.1；FR-MAP-001、FR-WORLD-001
  - 测试先行：
    - [x] 烘焙通过，P1-D02 的全部检查无报错
    - [x] 地图范围 220 米见方；场景类型为“普通”；营地安全区、出生点、复活点、三个普通刷新池、五块阻挡多边形都存在（测试按对象 ID 断言存在，坐标以白盒表为准）
    - [x] 从出生点到三个普通刷新池都可达；营地到最近刷新池的步行时间不超过世界专项规定的上限
  - 实现：
    - [x] `data/maps/W01/map.yaml`：按白盒坐标表录入营地、出生与复活点、三环路、三个普通池、阻挡多边形、区域出口的位置（出口本阶段只标位置，不可通行）
    - [x] 精英点、稀有巡线、妖王场地、洞天入口、撤离点、渡劫台、地标本阶段只录位置并标记“未启用”，P2 及以后启用
    - [x] 世界地图域 `maps` 表里 W01 的条目，以及它引用的 `world/regions` 里青丘的区域条目
    - [x] W01 的场景镜头系数写 1（白盒阶段没有大场地）
  - 完成标准：测试通过；CFG-CHK-009 对 W01 已启用的对象通过；CFG-CHK-001 指向 `world/regions` 的“目标域尚无数据”告警清零（P0-G04 结转，DEC-2026-104④）；调试图经主持人走查（调试图已经主持人走查通过，2026-11-29；三处潜在重叠：lm_qh_huohuolin 与刷新池 sp_qh_b、渡劫台 dj_qh 与 lm_qh_dujietai 同坐标、lm_qh_lieying 与撤离点 ex_qh_1 同坐标，均为 enabled:false，留到启用地标的任务调整，占地重叠检查由 P1-D02 跟进加上；白盒占位值见 ISS-142）

- [x] **P1-D04 怪物模板与刷新池配置**（S；依赖 P1-S02、P1-D03）
  - 依据：`02_requirements/10`§2、§3.1、§4 的 N01 与 N02 两行、§7；`03_content/10`§5.1；`06_data/04`§8.1、§8.2；FR-MOB-001、FR-SPAWN-001
  - 测试先行：
    - [x] M101、M102、M103 三个模板的运行时字段齐全（行为引用、仇恨半径、追击距离、移速、碰撞、资源引用）；属性仍然引用层级公式而不是手抄数值
    - [x] 仇恨半径、追击距离、普攻周期等于怪物专项的值（测试逐字段断言）
    - [x] 三个刷新池各有预算标识，预算不随人数缩放（CFG-CHK-025）
    - [x] 刷新池引用的怪物、地图、点位都存在（CFG-CHK-001）
  - 实现：
    - [x] 怪物 AI 域：给 P0 已录入的三个模板补运行时字段；怪物技能 N01 与 N02 的技能条目（几何、时间轴、弹速、幼蛇的毒）
    - [x] 世界地图域的 `spawn_groups`：P0 已录青丘三个池的刷新窗口与预算（`WORLD-SPAWN-GROUPS-V1`），本任务补 `map_id`、`points`、`alive_limit`、回巢半径，并核对 P0 已录的值不变
    - [x] 掉落引用字段本阶段留空并标记“P2 填写”，校验器对此放行
  - 完成标准：`make data-check` 通过；CFG-CHK-025 对正式数据通过；CFG-CHK-005 仍然通过（已完成；移速、碰撞、技能周期与毒的叠加规则为占位，见 ISS-148；M101–M103 保持 draft，掉落留 P2）

- [x] **P1-D06 配置校验增量**（S；依赖 P1-D01、P1-D04、P1-F01）
  - 依据：`06_data/04`§14、§16、§17；NFR-MAINT-002、NFR-REL-005
  - 测试先行：
    - [x] `gamedata/check`（P0 的 CFG-CHK 校验器包）：每条新增校验各有一个故意出错的样例，加载器明确拒绝并指出表、对象 ID 和原因
    - [x] 技能预警形状与命中几何不一致时失败
    - [x] 地图的导航网格版本与烘焙产物哈希不一致时失败
    - [x] 数量类校验（门派数、技能数、怪物数）按“本阶段已录入范围”运行，范围清单本身是一份受版本控制的文件
  - 实现：
    - [x] 在 P0 的校验框架里登记本阶段新增的跨表引用与产品规则检查
    - [x] 阶段范围清单（一份受版本控制的文件，列出本阶段已启用的地图、怪物、技能、资源）；P0 的校验器如果不支持按范围运行，在本任务里加上
  - 完成标准：CFG-CHK-001 全量通过；CFG-CHK-009、CFG-CHK-011 对范围清单内的对象通过，报告里对未录入的区域显示“尚无数据”而不是通过
  - 交付说明：阶段范围清单是 `data/schema/_common/stage_scope.yaml`（门派、地图、怪物、技能、资源；地图条目带 `navmesh_version` 与烘焙产物 `bake_content_hash`，成对固定）。新增三条校验：CFG-X-STAGE-SCOPE（清单里的对象在配置里存在、不重复、技能归属与刷新池怪物都在清单内、资源 ID 合法）、CFG-X-SKILL-TELEGRAPH（预警条目 fx_telegraph_circle/sector/line 与 shape 一致并带齐几何字段，`VFX_…` 旧写法告警并标“待 P1-F03”，缺口见 ISS-160）、CFG-X-MAP-BAKE（范围内地图烘焙无问题，含出生点、复活点两两可达，版本与产物哈希同清单一致；几何一改哈希就变，须同时升 `navmesh_version` 并更新清单）。数量类校验（CFG-CHK-002、005、009）与 CFG-CHK-011 按清单运行：报告里“结果”显示“范围内通过”，范围外对象逐条列“尚无数据”；CFG-CHK-001 指向空表的两条告警也移到“尚无数据”。CFG-CHK-011 在没有 `-text` 时用清单的资源表，文案键等客户端文案表导出后再检查（该行仍标待启用）。DEC-2026-107 的“弹速必填”已由 CFG-CHK-017 的 x-when 覆盖（dec107_test），本任务不重复

- [x] **P1-D07 GM 调试接口第一版**（M；依赖 P1-S01、P1-S04）
  - 依据：`docs/tasks/README.md`§7 的 P1 一行；`02_requirements/02`§4；`06_data/03`§11 的 `ops.action.executed`；NFR-SEC-004
  - 测试先行：
    - [x] `gmapi`：刷怪、放木桩、改属性、传送、清冷却、无敌、解锁技能与切功法，每个接口都转成调试命令投递到地图循环，不直接改世界内存
    - [x] 传送目的地不可站立时被拒
    - [x] 改属性只接受属性字典里的属性 ID，数值越出安全范围被拒
    - [x] 解锁技能与切功法：解锁状态只存在于 GM 会话与试验场实例，不写入角色持久数据，GM 会话结束即失效；带解锁状态产生的战斗记录与资产带测试标记（DEC-2026-106①，与 P1-A09 同一规则）
    - [x] 没带内网口令的请求被拒；监听地址是公网地址时进程拒绝启动
    - [x] 每次调用写一条 `ops.action.executed`（操作、目标、结果）
    - [x] 战斗日志订阅：按角色过滤，逐条给出攻击采样、技能系数、暴击、各乘区、防御倍率、护盾吸收、最终伤害
    - [x] 每秒伤害统计：给定时间窗内的伤害总和除以时长，与日志逐条相加一致
  - 实现：
    - [x] `server/internal/gmapi`：HTTP 接口与日志的流式推送
    - [x] 口令从环境变量读，示例写在 `.env.example`
  - 完成标准：测试通过；正式的权限分级与审批在 P8 实现，本任务文件头注释写明
  - 交付说明：`gmapi.DebugServer`（`POST /shj.v1.GmDebugService/<方法>`，protojson；日志流按行输出）。请求头 `X-Shj-Gm-Key`（口令，`SHJ_GM_KEY`，至少 16 字符，常数时间比较）、`X-Shj-Gm-Session`、`X-Shj-Gm-Operator`（同一会话换操作者回 PERMISSION_DENIED）、可选 `X-Request-Id`；`gmapi.Listen`/`CheckListenAddr` 只接受回环、RFC 1918、IPv6 ULA 与 `localhost`，`0.0.0.0`、`::`、空主机、公网地址与其他主机名一律拒绝启动；`DebugConfig.Disabled` 正式构建整体关闭（GM_DEBUG_DISABLED）。调试状态挂在 GM 会话上，会话空闲 `SessionIdle` 后 `Sweep` 通知 world 清掉（`SessionEnder`，有日志流的会话不过期）；每次调用与每次会话结束写一条带测试标记的 `ops.action.executed`（request、operator、operation、target、result、reason_code）。每秒伤害由 gmapi 从订阅过的日志算（按 event_id 去重，保留 `LogRetention` 条），时间窗左闭右开、最长 1 小时，逐秒桶之和等于总和。world 侧实现与 `EndGMSession`、`ResolveTarget` 已登记 A 线他方请求；本任务测试用 world 替身。装配（D11）：`KeyFromEnv(os.Getenv)`、`Listen(GM 地址)`、`go srv.Run(ctx, 间隔)`

- [ ] **P1-D08 GM 试验场页面第一版**（M；依赖 P1-D07）
  - 依据：`docs/tasks/README.md`§7；`AGENTS.md`§7 末条
  - 测试先行（vitest）：
    - [ ] 接口客户端：每个调试命令的请求与错误处理
    - [ ] 每秒伤害统计的窗口计算（纯函数）
  - 实现：
    - [ ] `ops/src/arena/`（P0 的 `ops/` 是 Vite 单页，页面在 `ops/src/app/pages.ts` 登记，接口客户端在 `ops/src/api/`）：在线角色列表与选中；刷怪（模板、数量、位置）、放木桩（生命、防御可设）、改属性、传送、清冷却、无敌开关、解锁技能与切功法
    - [ ] 逐次伤害明细表与每秒伤害曲线；可导出当前窗口的明细为文件
    - [ ] 用同一套 `tokens.css`，不做手机适配
  - 完成标准：试玩清单第 17 到 20 步可完成；页面构建产物不在玩家包里

- [x] **P1-D09 机器人第一版**（M；依赖 P1-S01、P1-B09、P1-D11；集成测试依赖 P1-A05、P1-A14、P1-A15、P1-D12）
  - 依据：`07_qa/02`§12、§12.1；`05_technology/01`§8.1；NFR-PERF-001、NFR-PERF-005、FR-MOVE-002
  - 测试先行：
    - [x] `server/cmd/shj-bot`：单个机器人完成注册、登录、建角、进入世界、沿路线移动、选最近的怪攻击、死亡后复活的完整脚本（集成测试连开发机）
    - [x] “非法移动”套件：超速、攒包大位移、坐标跳变、穿墙、穿角、每段叠加余量，逐项断言服务端拒绝并回拉（对应 SEC-001、SEC-002、SEC-007）
    - [x] “弱网”套件：注入 300 毫秒延迟与 8% 丢包正常移动，断言非 `LAG` 拒绝为 0（SEC-004）
    - [x] “超频”套件：移动与技能命令超限发送，断言被丢弃或拒绝并最终被断开（SEC-005 的两类）
  - 实现：
    - [x] 可并发启动 N 个机器人，行为脚本可选；输出每个机器人的延迟分位和错误计数
    - [x] 机器人账号带固定前缀，埋点里标记为测试来源，不进入正式统计（前缀已有；埋点标记要账号与世界侧配合，已登记 B.md 他方请求）；2026-12-30：按账号测试标记判定（总指挥），P2-B17 已接通，正式账号不带标记有测试
  - 完成标准：测试通过；100 个机器人在开发机运行 10 分钟无异常退出（测试已通过；100 个账号受注册限流所限尚未攒齐，见 ISS-166；已用 9 个机器人在开发机跑 10 分钟无异常退出、无错误）
  - 完成 2026-12-30：开发机 build 5bd4fb44 上 100 个机器人跑满 10 分钟（600 s）。账号由 GM 批量建（bot_p1d09_0–99，带测试标记，跑完下线、账号保留），只在 w01 跑 hunt 脚本。结果：异常退出 0，错误 0；客户端侧计数里技能目标无效被拒 915 次（目标已死或出界，不是错误）、死亡并复活 7 次；移动往返 P99 40 ms、技能 P99 120 ms。服务端 w01 循环（100 人在图）ZoneTick P99 落在 10–15 ms 桶，最长 33 ms，无超时拍。开发机每分钟采样：1 分钟负载最高 6.6（12 核），CPU 空闲最低 64%，内存空闲最低 46%，磁盘 55–57%。跑后只读对账 0 条差异。条件按总指挥 2026-12-30：拿重锁、每分钟采样、超限即停（未触发）、只在 w01、不碰交易 NPC
  - 进度说明（2026-12-01 续，DEC-2026-142①）：批量建号 GM 接口已实现：`GmDebugService.ProvisionBotAccounts`（一次最多 200 个，账号名必须 `bot_` 开头，已存在算成功，遇第一个失败即停）。只在 dev、test 装配（`botProvisionerFor`）：正式环境不装配，`gmapi.NewDebugServer` 对“GM 关闭加建号”拒绝启动，账号服务 `ProvisionBot` 对 staging、production 自己也拒绝（GM_DEBUG_DISABLED）；GM 口令与内网限制同其他 GM 命令。绕过的只是按 IP 的注册限流，口令规则、Argon2id 存储照旧。账号级测试标记目前只有 `bot_` 前缀（账号模型没有测试字段，也没有市场与资产侧的账号标记机制，沿用 B.md 他方请求），建号接口不新增迁移。`shj-bot provision -gm`：GM 口令只读环境变量 `SHJ_GM_KEY`，地址 `-gm-url`/`SHJ_GM_URL`，默认 `http://$SHJ_DEV_HOST:18010`（经 18010 内网入口转发）；每 50 个一批，口令先落账号池再调接口，随后逐个登录建角；不带 `-gm` 仍走注册接口。部署后用它攒满 100 个账号，勾选完成标准；埋点测试标记仍待 B.md 请求。
  - 进度说明（2026-12-01）：`shj-bot run|provision|report`（report 随 P1-D13）。走真实接口：账号 protojson POST（Bearer 会话、顶号直接确认）→ 选角换票据 → `/ws`（Origin 取站点地址）握手（重连带 `resume_connection_id`）→ `EnterWorldRequest` → 快照后回 `ResumeAck`；快照前到达的增量缓存后应用（同 7c4db85）。移动按 C 线口径：`nav` 寻路后先拉直再去共线（10 毫米），按握手 `path_max_points` 分段，每段走完的同一帧发下一段、最后才发 `MoveStop`，每条意图带预测位置；`-move direction` 走摇杆方式（变向即发、走动中每 tick 重发）；收到纠正按权威位置重规划。只发意图：普攻按 `classes.base_attack_interval_ms` 与下发冷却节流，冷却拒绝退避 200 毫秒；死亡后到时发复活请求。断线按 `net.reconnect_*` 退避重连，会话失效重新登录，`RATE_ABUSE_DISCONNECTED`、`MAINTENANCE`、`CHARACTER_LEASE_HELD`、`PROTOCOL_VIOLATION` 与被顶号不自动重连（计为异常退出）。账号名固定前缀 `bot_`、角色名前缀“傀儡”；注册每 IP 每小时 10 次，账号存主检出目录 `var/bot/accounts.json`（0600、不进 git、合并写加锁），`provision` 默认只用一半额度。输出：每个机器人与合计的移动受理（发出到网关 ack 覆盖该 seq，意图后补一个心跳探针使 ack 立即回来）、技能受理（到 `CastStarted` 或带同一 `request_id` 的拒绝）、心跳往返的 P50/P95/P99/最大值，纠正与拒绝按原因计数，`error.*` 计错误、技能的玩法拒绝（`SKILL_*` 等）另计 `refused.*`；世界帧到达偏移的趋势（`tick_rate_ppm`）与去趋势后的 `tick_late` 分位作为客户端侧的循环观察。集成测试只在 `make test`（`SHJ_TEST_REQUIRE_STORES=1`）或给了 `SHJ_BOT_BASE_URL` 时运行，四个套件并行约 2 分钟；`make test` 的包超时放宽到 20 分钟。`server/cmd/internal/worldload` 抽出游戏服的配置加载与进程内烘焙，机器人与游戏服共用。实测发现：开发机世界时钟（tick 时间）比网关墙钟快约 2 分 43 秒且仍在扩大（10 分钟内约 3.5 秒），已登记 A.md 他方请求；机器人改用快照时间。9 机器人 10 分钟（hunt、路径移动）：移动受理 P95 24.5 毫秒、技能受理 P95 78.4 毫秒、心跳往返 P95 25.6 毫秒，死亡 17 次全部复活，错误 0

- [x] **P1-D10 埋点发送接口与本地落盘**（M；依赖 P1-S04）
  - 依据：`06_data/03`§1、§2、§3、§4、§9、§11、§13；`06_data/01`§3；NFR-OBS-001、NFR-OBS-004、NFR-OBS-005
  - 测试先行：
    - [x] `telemetry`：服务端事件自动补全信封（事件 ID、环境、构建版本、配置哈希、发生时间、服务端 tick）；缺少“全体必填”字段的事件被拒并计数
    - [x] 世界进程产生的事件必须带服务端 tick；有角色主体的事件必须带稳定角色 ID
    - [x] 事件名不在已登记清单里时拒绝；同一事件名的字段集合与登记不一致时拒绝
    - [x] 落盘：按日期与事件类型分文件追加写，每行一个事件；进程被杀后已返回成功的事件都在文件里
    - [x] 写盘在世界循环之外；队列满时丢弃遥测类事件并计数，业务与审计类事件不丢
    - [x] 客户端上报接口：校验会话，限制单次批量大小，丢弃含禁用字段的事件
  - 实现：
    - [x] 事件登记清单（一份受版本控制的文件）：本阶段登记账号会话、角色创建、世界会话、战斗、UI、网络、安全、后台操作各事件
    - [x] `server/internal/telemetry`：发送接口实现、落盘、客户端上报接口
    - [x] `make telemetry-tail` 查看最近事件
  - 完成标准：测试通过；试玩一遍后落盘文件里能查到 `world.session.entered`、`combat.damage.applied`、`security.movement.rejected`、`ui.screen.loaded`
  - 交付说明：登记清单 `server/internal/telemetry/events.yaml`（22 个事件，含 A10 请求的 `combat.counter.performed`，字段按 P1-A04⑥、P1-B08②、DEC-2026-130①、C03/C04 现有写法登记，`security.cheat.signal` 的 SPEED/LAG_COMP/RATE 靠可选字段并存）；`telemetry.Sink`（`Emit` 不阻塞只入队，`EmitSync`/`Flush` 返回时已写进文件；TELEMETRY 队列满丢弃计数，其余三类独立队列、满了返回 `ReasonSaturated` 不静默丢）；账号只落 HMAC 匿名 ID（`SHJ_TELEMETRY_ANON_KEY`）；客户端上报 `POST /telemetry/v1/client-events`（Bearer 会话、批量上限、禁用字段整条丢弃，格式见 `ingest.go`），`SessionVerifier` 由 D11 装配账号服务实现；账号包 `map[string]any` 事件经 `telemetry.FieldsFromMap` 适配（D11），`account_id`/`character_id` 字段由适配层提到 `Event.Account`/`Character`。完成标准里“试玩一遍后落盘文件能查到”待 D11 装配后验证

- [x] **P1-D11 游戏服务主程序装配**（S；依赖 P1-A16、P1-A17、P1-B10、P1-B11、P1-D07、P1-D10）
  - 依据：`05_technology/01`§2、§6；`06_data/04`§14；NFR-MAINT-005、NFR-OBS-001、NFR-SEC-005
  - 测试先行：
    - [x] `server/cmd/shj-gameserver`：启动时配置校验失败则进程退出并打印原因，不带病启动
    - [x] 必需的环境变量（数据库、Redis、Origin 白名单、GM 口令）缺失时启动失败并指出缺哪个
    - [x] 健康检查接口返回构建版本、配置哈希、各地图循环状态
    - [x] 收到终止信号：停止接新连接，让在线角色离开并存档，再退出
  - 实现：
    - [x] 装配账号接口、网关、世界、GM 接口、埋点，以及 `content` 的行为注册（P1-S06、P1-A17）；玩家端口与 GM 端口分开监听，端口按 `deploy/PORTS.md` 分配
    - [x] 结构化日志带构建版本与配置哈希
  - 完成标准：测试通过；本机 `make run` 能连开发机的数据库与 Redis 启动（已通过：`make run` 先迁移再起服，`/healthz` 200，Ctrl-C 后依次 draining、stopped）
  - 交付说明：`shj-gameserver [serve|migrate|version]`，只读环境变量（`.env.example` 列全）。必需：`SHJ_ENV`、`SHJ_DATABASE_URL`、`SHJ_REDIS_URL`、`SHJ_ALLOWED_ORIGINS`、`SHJ_GM_KEY`、`SHJ_TELEMETRY_ANON_KEY`、`SHJ_GAME_ADDR`、`SHJ_GM_ADDR`、`SHJ_CONFIG_DIR`，缺几个一次列全；GM 地址只许回环与内网（`gmapi.CheckListenAddr`），正式环境 Origin 不得含 localhost。启动分三段：准备（词表与实名直通的环境策略、配置加载校验、参数绑定、地图进程内烘焙（与 `make maps` 同规则，内容哈希一致）、`world.Assemble`）→ 连库（迁移落后拒绝启动，部署先跑 `migrate`）→ 服务。玩家端口挂账号接口、`/ws`（`/` 的升级请求临时也转网关，见 B.md 他方请求 gateway_path）、`POST /telemetry/v1/client-events`（批量 64、请求体 32 KiB，覆盖 C13 的 50 / 16384）、`GET /healthz`（200 ok；503 maintenance 停机中、degraded 循环停止；只回 status、build、config_hash、maps，不回主机名、地址、依赖、堆栈；逐图循环指标见 A.md 他方请求）；GM 端口单独监听 `gmapi.DebugServer`，`go Run(ctx, 1 分钟)`，正式环境 `Disabled`、world `DebugUnlock` 关。网关与世界互相依赖用转发下行（`laterDownlink`）先建后填；账号顶号 `account.ConnectionEnderFunc` 包 `gateway.EndOlderSessions`；世界存档 `persist.RetryingStateStore`（3 次、线性 200 ms）；账号事件经适配层（`account_id`/`character_id` 提到事件主体，其余 `telemetry.FieldsFromMap`）；客户端上报会话由账号服务 `Authenticate` 验证，`SessionID` 取“账号.会话版本”，不含令牌及其哈希；内容行为注册表 `api.NewRegistry()`（内容包尚无 `Register`，到位后加进 `behaviors()`）。停机：`/healthz` 转 503 → 停止接新连接 → 对在世界里的每条连接发 `MAINTENANCE` 断开、等角色离开存档并释放租约（宽限 15 秒，超时的强制离开并存档）→ 停世界循环 → 停 GM → 埋点 Flush。`make run`：本机连开发机库，节点 `local`、ID 节点 2，GM 口令与匿名密钥没写在 .env 时生成到 `var/run/`。顺手修了 Makefile `CONFIG_HASH`（原用不存在的 `-dir` 参数，构建戳里一直是用法文本）

- [x] **P1-D12 部署到开发机**（M；依赖 P1-D11、P1-C12）
  - 依据：`05_technology/01`§1、§2；`AGENTS.md`§9、§11；NFR-SEC-003、NFR-SEC-004、NFR-SEC-005
  - 测试先行：
    - [x] `deploy/` 的冒烟脚本：部署后依次检查健康接口、登录页可取、WebSocket 握手成功、GM 端口从外网地址不可达
    - [x] 迁移脚本先于服务启动执行；迁移失败则不切换版本
  - 实现：
    - [x] 容器镜像（服务端、nginx 带玩家包静态文件）；nginx 配置 `wss` 转发与静态资源缓存（转发与升级头已配；DEC-2026-138 起同时提供 https/wss，见下“TLS 补充”）
    - [x] `make deploy`：在 P0 的 `deploy/deploy.sh` 上扩展（P0 已部署 PostgreSQL、Redis、样张页、工作台）：构建、推到 `SHJ_DEV_HOST`、执行迁移、滚动重启、跑冒烟脚本；新端口登记在 `deploy/PORTS.md`，`deploy/deploy_test.sh` 的端口演练同步更新
    - [x] 部署产物带构建版本；不把任何密钥写进镜像或仓库
    - [x] `ops/` 的 GM 试验场单独构建并只挂在内网入口
  - 完成标准：冒烟脚本通过；从开发机以外的一台电脑和一部手机能进入世界；`make e2e` 能指向开发机运行（冒烟通过；开发机以外的电脑用无头 Chrome 走通注册、建角、进入世界、移动，844×390 触屏模拟也进入世界，真机手机待人工走；`make e2e` 指向开发机可运行，17 过 3 失败，失败的是 P0 本地模拟世界页的两条移动用例与工作台第 12 步，与本任务无关，见交付说明）
  - 交付说明：部署步骤 `build → sync → stores → migrate → up → smoke`（演练模式打印 `step` 行，`deploy_test.sh` 核对顺序）。构建：`shj-workbench`、`shj-gameserver` 交叉编译带构建戳（提交、时间、配置哈希）；`make maps`（C08 他方请求）与 `make assets`（资源清单，缺了客户端进不了登录页）后再构建 web 与 ops。迁移用新镜像 `docker compose run --rm --no-deps gameserver migrate`，失败即退出、不 up，旧版本照常运行。游戏服容器只读根、去全部能力、非 root，`stop_grace_period` 45 秒供停机存档；8030、8040 只绑开发机回环，玩家经 18020 的 nginx 同源访问 `/shj.v1.AccountService/`、`/ws`、`/telemetry/`、`/healthz`（带 `X-Real-IP`，游戏服 `SHJ_TRUSTED_PROXIES=private`），GM 经 18010 内网入口转到 8040（容器入口脚本取本容器私有地址监听，`gmapi.Listen` 不接受 0.0.0.0）。GM 口令与埋点匿名密钥同数据库口令，存在主检出目录 `deploy/.gm-key`、`deploy/.telemetry-anon-key`（不进 git），经 ssh 标准输入写进开发机 `.env`；`SHJ_ALLOWED_ORIGINS` 取 `http://<开发机>:18020`，`SHJ_DEPLOY_EXTRA_ORIGINS` 可追加。`nginx.conf` 是单文件挂载，up 后重启 web 使新配置生效。遗留：①（已由 DEC-2026-138 解决，见下“TLS 补充”）；②真机手机待人工；③后进入的玩家看不见先在线的玩家（甲看得见乙，乙看不见甲，截图核对），待 A/C 线排查
  - TLS 补充（DEC-2026-138）：nginx 在 18021（`player-web-tls`，PORTS.md 已登记；`SHJ_STACK` 偏移同其他端口）同时提供 https/wss，原 18020 http/ws 不变，P1 试玩仍走 http/ws、不要求设备装根证书。证书由开发机上的内网 CA（openssl）签发：`deploy.sh` 的 `tls` 步骤幂等（没有 CA 或证书、证书不覆盖当前开发机地址、不足 30 天到期才生成，否则跳过），CA 私钥与证书私钥只放开发机用户目录下的 `.shj-tls/`（`ca/` 与 `site/`，目录名可用 `SHJ_TLS_DIR_REMOTE` 改），不进仓库、不拷回本机、不挂进容器（nginx 只挂 `site/`）。`SHJ_ALLOWED_ORIGINS` 加入 https 入口。`smoke.sh` 增加 https 健康接口与 wss 握手 101 检查（默认 `curl -k`，设 `SHJ_DEV_CA_CERT` 指向 CA 公钥则按它校验）。P1-G02 的 wss 项按“内网 CA 方案已配置、wss 可用”勾选。

- [ ] **P1-D13 负载观察与循环耗时基准**（S；依赖 P1-D09、P1-D12）
  - 延后说明（DEC-2026-152，用户决定，2026-12-01）：100 人压测与 w01 容量 150 复核延后到大版本，届时测试账号由总指挥自行注册；P1 门禁注明此项延后、不阻塞。循环指标已可经运维端口只读读取（DEC-2026-151②）；基准基线仍待上开发机。
  - 依据：`07_qa/02`§12；`02_requirements/02`§2；NFR-PERF-001、NFR-LAT-001、NFR-CAP-001
  - 测试先行：
    - [x] `shj-bot report` 子命令：从机器人输出与服务端指标生成一份报告，字段含硬件、构建版本、配置哈希、人数、怪物数、持续时间、循环耗时与受理延迟的 P50、P95、P99
    - [x] 报告缺任何一个必填字段时工具失败
  - 实现：
    - [x] `make load-p1`：启动 100 个机器人跑 10 分钟并生成报告
    - [ ] 基准回退：P0 的 `make check` 已有这一步（`make bench` 与 `shj-check bench`），但没有基线文件而跳过。本任务在空闲机器上用 `make bench-baseline` 生成本机平台与持续集成平台的 `tools/bench/baseline-<平台>.txt` 并提交，使 A 线的 `BenchmarkZoneTick` 等基准回退超过 20% 即失败
    - [x] 报告附“阈值复核”一节：A、B 线各基准的实测值与任务里的工程初值并列，标出建议调整的项交主持人（ISS-046）
  - 完成标准：报告生成；P1-G04 的两项阈值在报告里可读；`make check` 的基准回退一步不再跳过；w01 地图容量 150（ISS-142 白盒占位值）按机器人压测结果复核，报告写明是否需要调整；P1-A07 同步阶段 BenchmarkSync200（200 人 40 米内全移动、含逐帧编码）在负载下约 3.7–4.7 ms/tick，阈值 5 ms 余量小，在开发机空闲时复测并写进报告
  - 进度说明（2026-12-01 续，DEC-2026-142④）：账号受限（ISS-166）的阻塞已解除：批量建号 GM 接口随 39b3e36 部署到开发机（冒烟全过），`shj-bot provision -gm` 可用（见 D09 进度说明）。100 人补测待用户提供 GM 口令 `SHJ_GM_KEY`（建号、`SetSpawnTuning` 把 w01 调到 60 只、`make load-p1` 100 人 10 分钟都要它），拿到后另派。待办：①服务端循环指标 `GET /gm/v1/loop-metrics` 没经 18010 的 nginx 转发，GM 端口 8040 只在开发机回环监听，本机读不到，需上开发机读取（或另议加转发）；②基准基线（DEC-2026-142②）要在开发机生成，需要 ssh，未做；③G04 两项、w01 容量 150、下行预算 2048/4096 是否出现 moves_truncated，都要等 100 人压测结果。本任务各项仍未勾选。
  - 进度说明（2026-12-01）：`shj-bot report -run <run.json> [-server <循环指标.json>] [-bench reports/bench.txt] [-hardware …|SHJ_LOAD_HARDWARE] [-notes] -out … -json …`：必填字段缺任一即退出码 1 并列出缺项（报告照写，顶部标“不完整”，缺的分位写“缺”，G04 不判定）；G04 两项按 15 毫秒、250 毫秒原值判定，不放宽；附客户端侧循环观察（世界帧到达偏移的趋势 ppm 与去趋势迟到分位）与阈值复核表（11 个带工程初值的 A、B 线基准，取 6 次中位数，超 80% 标“余量小”）。`make load-p1`：N（默认 100）个机器人 DURATION（默认 10m）后出 `reports/load-p1.md`，服务端循环指标给 `LOAD_SERVER_METRICS`。未完成项与原因：①服务端循环耗时分位、超时 tick 数、在场怪物数没有导出口（`world.Service` 不给逐图循环指标，`zone.Metrics` 只有最近一次与最大 tick 耗时），已登记 A.md 他方请求，A 线导出后 D 线在 GM 内网端口加只读接口；G04 点名的 `BenchmarkZoneTick`（200 角色加 60 怪）仓库里没有，一并请 A 线补；w01 刷新池上限合计 36 只怪，要 60 只需 GM 加刷。②账号：注册限流下账号池现有 10 个（ISS-166），100、200 人压测与 w01 容量 150 的复核都做不了。③基线文件没有提交：本机（12 核，另有多个 agent 与会话）上相隔 8 分钟的两次 `make bench`，6 次中位数仍相差到 6 倍（负载均值 4–12 时 30 个基准里 15 个超过 20%），按 20% 门槛提交基线会让所有人的 `make check` 随机失败；持续集成平台（linux-amd64）的基线要在开发机上跑，需要 ssh，未获授权；见 ISS-170。④BenchmarkSync200 在开发机空闲时复测同样要上开发机，未做；本机低负载（均值约 4–9）复测 3.00–3.18 毫秒/次（中位 3.04 毫秒，每帧约 2052 字节、1603 次分配），阈值 5 毫秒余量约 39%，比 A07 交付时（3.7–4.7 毫秒，负载 12–17）宽。实测（开发机构建 373bd34，本机发起）：10 个机器人 10 分钟、hunt、路径移动，无异常退出、错误 0，移动受理 P50/P95/P99 11.5/18.6/32.1 毫秒，技能受理 40.9/65.1/124.3 毫秒（G04 第二项的机器人侧在 10 人下远低于 250 毫秒，100 人未测）；世界帧偏移趋势 −6822 ppm（服务端循环时钟比本机快约 0.68%，与 D09 记录的世界时钟快于墙钟一致），去趋势迟到 P95 446 毫秒，被时钟漂移主导，这台开发机上不能当循环耗时的代理。阈值复核（本机低负载，中位数）：ZoneTickEmpty 26 纳秒/20 微秒、SegmentBlocked 14 纳秒/1 微秒、Path40m 103.8 微秒/200 微秒、MoveValidate 195 纳秒/2 微秒、AOI200 27.9 微秒/2 毫秒、Sync200 3.04 毫秒/5 毫秒、HitFan5 126 纳秒/3 微秒、ResolveHit 687 纳秒/5 微秒、Chase60 2.44 微秒/2 毫秒、EnvelopeDecode 294 纳秒/1 微秒、RateLimit 4 纳秒/200 纳秒，全部达标，暂无建议调整的项；高负载那次 EnvelopeDecode 到 691 纳秒（69%），是唯一接近门槛的

- [x] **P1-D14 资源清单增量与占位**（S；依赖 P0 的资源清单与占位管线）
  - 依据：`docs/tasks/README.md`§8；`03_content/13`§2、§13；`06_data/04`§12；NFR-PERF-006
  - 测试先行：
    - [x] 资源清单校验：配置里引用的每个图标、精灵、预警资源 ID 都在清单里；清单里每条都有占位标记与许可来源
    - [x] 缺图的技能图标由占位图工具按资源 ID 生成
  - 实现：
    - [x] 登记剑修 8 个技能图标、HUD 用图标、三种青丘普通怪与木桩的精灵、剑修角色精灵（预警形状贴图按 DEC-2026-114 不出图，不登记）
    - [x] 角色与怪物精灵映射到 Flare 素材并在 `ASSET_LICENSES.csv` 登记
    - [x] E 线交付的图片放进 `art/` 后，`make assets` 自动替换占位，代码不用改
  - 完成标准：`make assets-report` 列出本阶段全部资源及其占位状态；CFG-CHK-011 对本阶段资源通过
（已完成；木桩 ID 与 Flare 映射、CFG-CHK-011 剩余的掉落光柱与图集告警见 ISS-149）
- [x] **P1-D15 本机试验场模式 `make range`**（M；依赖 P1-D11、P1-A19）
  - 依据：`docs/tasks/README.md`§7；`AGENTS.md`§11；NFR-MAINT-003；`docs/architecture/test-range.md`§2、TR-23
  - 测试先行：
    - [x] 启动冒烟：一条命令在本机起单进程游戏服、`web` 和 `ops` 的开发服务，自动建一个测试角色并进入私有试验场
    - [x] 这个模式用内存存储实现持久化接口，不连数据库和 Redis；正式构建里打开内存存储会启动失败
    - [x] “重新加载配置”：先全量校验，通过才替换；校验失败保留旧配置并返回错误清单
  - 实现：
    - [x] 持久化接口的内存实现（只给本模式和测试用）
    - [x] 免登录入口，只监听本机地址
    - [x] 改了行为模块代码后重启并回到试验场不超过 10 秒
  - 完成标准：在一台没有连开发机的电脑上，`make range` 后能在浏览器里放技能打木桩（无头验证：`TestRangeEnterCastNoStoreConnections` 经免登录入口、`TestRangeBrowserPathEntersRange` 经客户端的注册、登录、建角、选角，都走 WebSocket 进私有试验场、对木桩放 `qmj_a0` 收到 `DamageDealt`；真浏览器未人工走）
  - 交付说明：`make range` → `tools/range/run.sh`：没有 `dist/maps` 先 `make maps`，缺 `node_modules` 先 `pnpm install`（首次需联网，与开发机无关；缺 `web/public/packs` 只提示 `make assets`）；起 web（127.0.0.1:5173，`VITE_SHJ_API_BASE` 指向本机游戏服）与 ops（127.0.0.1:5174）的 vite，端口可用 `RANGE_WEB_PORT`/`RANGE_OPS_PORT` 改；游戏服用 `-tags shjrange` 编到 `server/bin/shj-range`，跑 `shj-range range`（玩家 127.0.0.1:18030、GM 127.0.0.1:18040，GM 口令生成在 `var/range/gm-key`），在循环里跑：`make range-restart` 让它退出、重编、再起；Ctrl-C 全部退出。启动时用账号接口建测试账号 `range01`（口令每次随机、只在内存）与角色“试剑”（门派默认 qmj，`SHJ_RANGE_CLASS` 可改）。任何角色进世界后（`rangeSessions.Join`）以它自己的 GM 会话（`range-local-<角色>`）`OpenRange`、放一个木桩（生命 1000000、防御 0，工具值，试验场木桩死了原地满血复位）、`Teleport` 进去，客户端先收进图快照再收 `MAP_CHANGE` 快照。免登录入口 `POST /range/v1/enter` 回 `{ticket, gateway_path, character_id}`（自动顶掉前一次会话）；浏览器里客户端没有免登录按钮，注册任意账号建角进世界即进各自的试验场（内存里的账号一律带测试标记）。重新加载配置 `POST /range/v1/reload-config`：用当前文件整套 `prepare`（配置全量校验、绑定、地图烘焙、`world.Assemble`）并装好新的一套世界、账号接口、网关、GM 接口，成功才停旧的（在线角色断开重进）换新的，回 200 `{ok, config_hash}`；失败回 422 `{ok:false, config_hash:旧哈希, errors:[逐行]}`，旧的照跑。实测（本机负载高时）：首次 `make range` 到可进入 8 秒（已有依赖与编译缓存），改 `content/skill/qingming` 后 `make range-restart` 到免登录入口可用 1.5、1.5、3.6 秒；入口到进试验场再加不到 1 秒。
    - 红线（总指挥，不让本机试验场的资产进开发机数据库）：内存存储 `server/internal/persist/memstore` 只被 `//go:build shjrange` 的 `range_*.go` 导入；`make build`/`make deploy` 的构建里 `range` 与 `SHJ_STORAGE=memory` 启动即失败（`storage.go`、`range_off.go`；`TestRangeNotInDefaultBuild`），且不链接 memstore（`TestRangeMemstoreLinkedOnlyWithTag` 用 `go list -deps` 双向核对）；试验场构建只跑 `range`，`serve`、`migrate` 拒绝（`TestRangeBuildRefusesStoreCommands`），`SHJ_DATABASE_URL`、`SHJ_REDIS_URL` 对它整体屏蔽（`hideStores`），测试把两者指向一个计数监听，进场、施法、停机后连接数为 0（`TestRangeEnterCastNoStoreConnections`），`run.sh` 也 `env -u` 掉两者；只监听回环地址、`SHJ_ENV` 只许空或 dev（`TestRangeRefusesPublicAddressAndFormalEnv`）。测试标记：memstore 建的账号一律 `is_test`，试验场场景本身照 P1-A19 全部带测试标记，测试核对 `combat.damage.applied` 埋点逐条 `test_marked`。
    - 检查：`make check-range`（`-tags shjrange` 的 vet、staticcheck、`TestRange*` 带 -race），已接进 `check-go-tests` 与 `check-quick-go`（改动涉及 shj-gameserver 或 memstore 时）。memstore 自测在 `server/internal/persist/memstore`。
    - 为补依赖缺口多做的：`settings.go` 抽出 `withDataDirs`（行为不变）。试验场里不装资产内核、任务、教程、成长等 B 线读写（世界按 nil 用默认：无装备、出生节点、默认功法与技能栏），所以试验场里不能测背包、商店、任务；D16 的试验场页要用自己的 GM 会话开场地，与这里按角色开的场地不是同一张（D16 可改为调 `range-local-<角色>` 或在入口上加选项）。

  - 已知范围（总指挥 2026-12-29）：本机试验场不装资产内核、任务、成长，世界用默认值，不能测背包、商店、任务，等有具体验证需求再单独提；web 一键进入（调用 `/range/v1/enter`）交前端；D16 试验场页用 gmapi 会话开的场地与本模式按角色开的不是同一张，留到 D16 处理。
  - 后续（总指挥 2026-12-29）：默认试验场场地改成真地图数据。`data/maps/test_range/map.yaml`（100×100 米平地，无阻挡、无安全区、无刷新圆，出生点 `sp_range` 与复活点 `rp_range` 在中央，`navmesh_version: 1`），新增地图字段 `map_type: TEST_RANGE`（Schema、`mapbake`、`mapsrc`、`mapdata` 都认，烘焙产物原样带出，不写的地图没有该键、哈希不变；`data/maps/README.md`§2.8）。`make maps` 照常烘出 `dist/maps/test_range/map.bake.json`（`map_id` 不带 `#rN`），web 构建插件按目录带上，客户端照 w01 的方式取。服务端：`worldload` 加载 `TEST_RANGE` 地图（其余 `test_` 样例照旧跳过），`mapdata.LoadTestRange` 读它（不要 `world/maps` 行，`Load` 拒绝它）；`world.Assemble` 按类型把它放进 `rangeMaps`，不进运行地图表，所以没有公共线路、地图视图、传送路线、默认发现地图，地图视图与传送绑定另按类型跳过；`range.go` 删掉合成平地与 `rangeArenaSide`，默认场地与按地图开场都从地图取（开场不带 `map_id` 且没加载 `test_range` 时回 `GM_CONFIG_ID_UNKNOWN`，不再退回合成平地）；`make range` 的进场点与木桩按场地第一个出生点摆（不再写死 50 米）；`prepare` 不把它放进健康检查的地图列表与落点表。规则：距离类规则对 `TEST_RANGE` 地图不关（`shj-mapbake -distance auto`、data-check 都按类型判断，不按 `test_` 前缀整体豁免），全部规则对平地场地都通过，没有逐条豁免；哈希固定在 `stage_scope.yaml` 的新列表 `range_maps`（CFG-X-MAP-BAKE 检查，`range_maps` 只收 `TEST_RANGE`、`maps` 不收），`world/maps` 指向 `TEST_RANGE` 地图被 CFG-X-MAP-REFS 拒绝。不改协议。`tools/range/run.sh` 在缺 `dist/maps/test_range/map.bake.json` 时重烘。测试：`TestDefaultRangeIsMapData`、`TestDefaultRangeNeedsMapData`、`TestTestRangeMapsOutOfPlayerLists`（world）、`TestLoadTestRange` 等（mapdata）、`TestTestRangeMapPassesFormalRules`、`TestMapTypeAbsentKeepsKeyOut`（mapbake）、`TestDistanceRulesOnForTestRangeType`、`TestRepositoryTestRangeBakes`（shj-mapbake）、`TestRangeMapPinned`、`TestRangeMapTypeKeptApart`、`TestMapRefsRejectTestRangeType`（check）。
- [ ] **P1-D16 试验场页第一版**（M；依赖 P1-D08、P1-D15、P1-A20）
  - 依据：`docs/architecture/test-range.md`§2、§3 的 TR-05、TR-06、TR-09、TR-14 至 TR-17、TR-19 至 TR-24、TR-31、TR-32；`02_requirements/04`§4、§10；FR-GM-002
  - 测试先行：
    - [x] `gmapi`：试验场接口只对带权限的会话开放，只在试验场实例里生效；每次操作写审计日志（TR-31）（`TestRangeRoutesSucceed`/`TestRangeRoutesPermission`/`TestRangeRoutesChecks`：7 个路由逐个核成功、缺口令 401 不到 world、别的会话 403 记 REJECTED；只在试验场生效由 world 回 `GM_RANGE_ONLY`，见 P1-A20）
    - [ ] 试验场里的测试角色和产生的一切资产带测试标记，传不出试验场（TR-32）（本任务未新增：试验场场景与本机账号的测试标记已由 P1-A19、P1-D15 的测试覆盖；资产传不出试验场的端到端测试未做）
    - [ ] 给测试角色设门派、节点、功法，装上任意技能，不受解锁条件限制（TR-05、TR-06）；给自己或目标挂任意状态（TR-09）（页面接了已有的 `SwitchManual`、`UnlockSkills`、`SetAttributes`，节点用已有的 `SetTestRealmNode`；改门派与挂状态没有服务端接口，待 A 线）
  - 实现：
    - [x] 页面布局：左侧嵌入玩家客户端的试验场会话，右侧工具栏
    - [x] “场地”页签：放木桩或怪物（参数见 TR-02）、重置场地（木桩只有生命、防御：还手、移动、成群与怪物节点没有接口参数）
    - [ ] “装配”页签：角色、技能、状态（功法、技能、改属性已做；状态待接口）
    - [ ] “观测”页签：结算明细、属性来源、时间轴、统计、事件流（TR-14 至 TR-17、TR-19）（明细逐步项、属性来源与溢出行、事件流已做；统计只有明细里的生命伤害合计与次数；时间轴未做）
    - [ ] “控制”页签：暂停、单步、倍速、固定种子、强制暴击、作弊开关、重新加载配置（TR-20 至 TR-23）（暂停、单步、倍速、固定种子、强制暴击与强制不暴击、无敌、清冷却已做；重新加载配置只在本机试验场；无限资源、一击必杀无接口）
    - [ ] 自动循环：按出手策略打指定时长并出统计（TR-24）
  - 完成标准：F 线的人只用这个页面就能完成“改配置或行为 → 重新加载 → 放技能 → 看明细”一轮；开发机和 `make range` 两种环境都能用
  - 交付说明（2026-12-29，第一版，只求能用，不做手机）：
    - 路由（A20 他方请求的 7 个）：`gmapi.RangeObserver`（`range_routes.go`）把 `GetSettlementDetails`、`GetAttributeSources`、`SubscribeCombatEvents`（按行流）、`SetRangeTime`、`SetRangeRandom`、`ExportRangeRecord`、`ReplayRangeRecord` 挂在 `POST /shj.v1.GmDebugService/<方法>`，请求与回复是 A 线 `world_range.proto` 已有消息的 protojson，按名字挂路由、不在 `gm.proto` 加 rpc（同 P1-D17 的 `SaveRangeCase`，不动协议合同）；要 GM 口令与会话，每次写 `ops.action.executed`；world 实现了才挂（`contract_test.go` 核 `world.Service`）。`ReplayRangeRecord` 请求体上限 16 MiB（其余仍 64 KiB），`deploy/nginx.conf` 给它单独一个 location。
    - 页面重放用例：`RunRangeCase`（纯 JSON `{caseYaml}` → `{id, verdict: PASS|WARN|FAIL, error, warnings}`）经 `caserun` 走与 `make check-cases` 同一套无头执行，所以页面与持续集成结果一致；`DebugConfig.Cases` 目前只在本机试验场装配（开发机的游戏服不链接 combattest 夹具，总指挥 2026-12-29 裁定开发机不装配；跟进后页面在开发机模式下按 range 模式判断直接置灰，悬停提示“仅本机试验场可用”，不再点了才回 404）。
    - 本机试验场：`POST /range/v1/session` 回测试角色与其试验场实例；`POST /range/v1/gm/<方法>` 由游戏服以该角色的 GM 会话（`range-local-<角色>`）加口令转给 GM 调试服务（浏览器不拿口令）；保存用例仍走 `/range/v1/save-case`。`make range` 起 ops 时设 `SHJ_RANGE_GAME`（vite 把 `/range/` 同源转给游戏服）、`VITE_SHJ_RANGE=1`、`VITE_SHJ_RANGE_WEB`（左侧嵌入的玩家网页）。
    - 页面：ops `#/range`（`ops/src/range/`，单独分包 gzip 约 5.7 KB，不进玩家包），左侧 iframe 嵌玩家网页，右侧“场地、装配、观测、控制、用例”五个页签；开发机模式填 GM 口令、会话、操作者后“连接试验场”（`OpenRange`），再填角色 ID 与坐标“传送进场”；本机模式打开即连。“用例”页签：保存为用例（下载返回的文件）、读入用例文件重放、导出重放记录（解码成 JSON 下载）、上传记录离线重放。文案在 `ops/src/i18n/range.ts`，样式只用 tokens（沿用 ops 自己的 `.btn`/`.result` 类，未引 `web/src/ui`）。
    - 验证：Go 路由测试（gmapi 与 `-tags shjrange` 的 `TestRangeGMForward`、`TestRangeRunCase`）；vitest `RangePage.test.tsx` 三个按钮（本机与开发机两种保存、重放用例、导出记录，接口替身）；本机起 `shj-range` 与 ops vite，经 vite 代理实测 session、SetRangeTime、SetRangeRandom、GetSettlementDetails、ExportRangeRecord、RunRangeCase（仓库里的 `qmj_a3_dummy` 用例 PASS）。**开发机未验证**（开发机数据库磁盘满停着）；真浏览器里点页面未人工走。
    - 未做：TR-09 挂状态与改门派（无接口，待 A 线）；木桩还手、移动、成群；时间轴（TR-16）；统计只到伤害合计（每秒伤害、承伤、仇恨、资源曲线未做）；无限资源、一击必杀；开发机页面上的重新加载配置；自动循环（TR-24）；页面重放与试验场逐字相同的随机流口径（P1-D17 交付说明②，待 A 线统一）。注意：页面一旦用本机测试角色的 GM 会话发过请求，会话空闲 30 分钟后 gmapi 会结束该会话、收掉其试验场，角色需重新进入。
  - 剩余（总指挥 2026-12-29：按工作台界面低优先，等对账总表统一排期；资产传不出试验场的端到端测试属资产红线，排得靠前）：
    - [ ] 资产传不出试验场的端到端测试（TR-32，资产红线，排前）：试验场里产生的物品与货币进不了市场、交易、正式合成，带测试标记（2026-12-29 进展：离线部分已过，DB 部分已写未跑，开发机数据库恢复后跑通再勾。现状：试验场场景不装资产网关、击杀结算、地面掉落、归营符退还、任务记录，击杀不产出任何资产；`TestRangeReachesNoAssetPort`（world，离线）在接齐全部资产端口的世界里核：场内击杀、12 种资产命令、拾取、视图请求、资产刷新、死亡与复活、离场都不触达任何资产端口，资产命令答 NOT_IMPLEMENTED，同样动作在开放地图触达（对照）；试验场角色唯一能拿到的资产是 GM 测试发放（只发给测试账号，来源 TEST）：`TestTR32GrantedAssetsRefusedAtTransferEntries`、`TestTR32GrantedStackNeverMergesIntoFormal`（gmgrant，`*_db_test.go`）核发放实例带测试标记、四个转移入口都拒、不与正式堆叠合并；NPC 回收与测试来源入正式钱包分别由 shop `TestSellRefusals`、wallet `TestLedgerRejectionsLeaveNoTrace` 覆盖。市场、交易、邮件、正式合成尚无调用点（P5 起），落地时须调 `asset/eligibility`）
    - [ ] 挂状态（TR-09）：给自己或目标挂任意状态、设层数与时长（无服务端接口，待 A 线）
    - [ ] 改门派（TR-05）：页面设门派（无接口，门派建角时定）；节点目前只能经 `SetTestRealmNode`，页面未接
    - [ ] 木桩参数（TR-02）：还手、移动、成群，怪物境界节点（`PlaceDummy`/`SpawnMonster` 无这些参数）
    - [ ] 时间轴（TR-16）：前摇、提交、命中、后摇、冷却，状态挂上与到期
    - [ ] 统计（TR-17）：每秒伤害、每秒治疗、承伤、仇恨表、资源曲线（现在只有明细里的生命伤害合计与次数）
    - [ ] 作弊开关（TR-22）：无限资源、一击必杀（无接口）
    - [ ] 开发机页面上的重新加载配置（TR-23；现在开发机走部署）
    - [ ] 自动循环（TR-24）：按出手策略打指定时长并出统计
    - [ ] 页面重放与试验场逐字相同：试验场固定种子与 `combattest` 种子口径统一（P1-D17 交付说明②，待 A 线）
    - [ ] 开发机真环境验证与真浏览器人工走一轮（开发机数据库恢复后）；“重放用例”开发机不装配，页面置灰（P1-D16 跟进已做）

- [ ] **P1-D17 用例保存、重放与持续集成执行**（M；依赖 P1-D16、P1-A18）
  - 依据：`docs/architecture/test-range.md`§4、TR-25；`docs/tasks/README.md`§5
  - 测试先行：
    - [ ] 在页面里保存的用例文件通过 Schema 校验，在页面里重放与在 `combattest` 里无头执行的结果相同（后端部分已做：`TestRangeSaveCaseRunsHeadless` 在本机试验场施放后经保存接口存出的用例通过 Schema 校验、无头执行通过；页面按钮与页面重放留给 P1-D16，见交付说明）
    - [x] 用例的配置哈希与当前不一致时给出提示并仍可执行（`caserun.TestConfigHashMismatchWarnsAndStillRuns`、`shj-cases` 的 WARN 行；`on_mismatch: fail` 照常失败）
    - [x] 期望写成“等于公式库结果”的用例，在数值配置调整后不需要改文件就能通过（`caserun.TestFormulaCaseSurvivesCoefficientChange`：配置副本里把 `qmj_a3` 系数减半，只写公式期望的版本照常通过）
  - 实现：
    - [ ] “保存为用例”：把当前装配、场地、最近一段操作和观测到的结果整理成用例文件，下载或写到指定目录（后端已做：GM 调试路由 `POST /shj.v1.GmDebugService/SaveRangeCase` 与本机 `POST /range/v1/save-case`，请求与回复是纯 JSON（`rangecase.SaveRequest`/`SaveResponse`，不进 gm.proto：协议消息要走合同任务，D16 需要时在合同变更里提），返回用例全文供下载；**页面上的“保存为用例”按钮留给 P1-D16**）
    - [x] `make check` 增加一步：执行仓库里全部用例文件（P0 的 `make data-check` 只做用例的 Schema 校验，不执行）（`make check-cases`，在 `check-misc` 组；check-quick 在 Go 或 data/ 有改动时跑；本机约 0.8 秒）
  - 完成标准：存一条剑修技能的用例，故意把该技能系数改错，`make check` 失败并指出是哪条用例（已演示：把 `qmj_a3` 的 `coefficient_fp` 18000 改成 9000，`make check-cases` 报 `FAIL qingming.qmj_a3_dummy (server/internal/content/skill/qingming/testdata/qmj_a3_dummy.testcase.yaml): combattest: dps on "dummy" = 17, want in [27, 41]`，已改回；同一演示由 `TestFormulaCaseSurvivesCoefficientChange` 在配置副本里自动做）
  - 交付说明（2026-12-29，页面部分待 P1-D16）：
    - 用例格式沿用 P0-S08（`data/schema/testcase`），未改 Schema。用例放在所测内容旁边：剑修 `server/internal/content/skill/qingming/testdata/qmj_a3_dummy.testcase.yaml`（`qmj_a3` 一次伤害等于公式库结果，整段每秒伤害在保存时观测值 ±20% 内：公式期望经得起调数值，区间期望抓系数写错）。
    - 无头执行：`server/cmd/internal/caserun` 找出仓库里全部 `*.testcase.yaml`（跳过点目录、`node_modules`、`dist`、`design`、`art`、`reports`，与 `shj-cfg check` 同），在 `go test` 之外经 `combattest.RunCase` 用正式配置与 `contentreg` 的内容模块执行（只用 Helper/Fatalf/Logf 的 TB 适配，失败与崩溃都收成该用例的失败）；`server/cmd/shj-cases` 逐条报 PASS / WARN / FAIL。
    - 保存：`server/internal/gmapi/rangecase` 把试验场输入记录（P1-A20 `ExportRangeRecord`）与保留的结算明细整理成用例：进场装配（含调试切功法）、木桩与怪物及其到施法者的距离、无敌与施放期间的清冷却、结算了的施放（被拒的不进）、每次命中一条公式期望、可选的 dps 观测区间（`dps_band_bps`；装备、GM 改属性、固定种子或强制暴击下不加并提示）。只存一个施法者原地施放（可先传送定位），走动、施放中途传送或离场、记录截断时拒绝并写明原因。
    - 留给 P1-D16：页面“保存为用例”按钮（调 `SaveRangeCase`，下载返回的文件）与页面里重放用例。注意两处口径：①开发机的 GM 会话与本机试验场的会话（`range-local-<角色>`）不同，页面在本机试验场应调 `/range/v1/save-case`；②试验场的随机流按事件 ID 走，固定种子是“替换事件 ID”，`combattest` 的 `seed` 是“异或进事件 ID”，两边逐次伤害的数值只有随机流对齐后才会逐字相同，目前保证的是同一批施放、观测到的每次命中在无头执行里都有且等于公式库结果；要逐字相同需 A 线统一两边的种子口径（页面重放时一并处理）。A20 他方请求里 `ExportRangeRecord` 等 7 个路由仍待 D16 接。

> P1-D18 至 P1-D20 由 P1-S00 新增（P0 门禁结转，DEC-2026-104、105）。三条都只动仿真、报告与配置，不碰游戏服务，可与上面的任务并行。

- [x] **P1-D18 shj-sim 对局：高水平策略、远距离开局、地形与跨档，CBT-B05 报告**（M；依赖 P1-A21）
  - 依据：`02_requirements/04`§10.3；`02_requirements/23`§9.2；`07_qa/02`§4.3 的 CBT-B05；`docs/tasks/P0/gate-G05.md`§7.1、§8、§11 第 3、4、7 条；DEC-2026-012、DEC-2026-098、DEC-2026-105；ISS-118③；ISS-131
  - 测试先行：
    - [x] `sim`：三种高水平策略各有一条确定性测试，用 P1-A21 的移动接口：风筝（远程方保持在自己最远施放距离与对方最近施放距离之间）与贴身（近战方优先接近、用位移技能缩短距离）；打断前摇（对方施放可打断技能时，若己方有打断手段且在距离内，在前摇结束前打出）；躲预警（看到预警后按剩余前摇与移速判断能否走出几何，能则走出）
    - [x] 固定策略与高水平策略在近身开局、开阔地形下各跑一格，固定策略结果与 P0 的 `duel` 报告逐字相同（回归）
    - [x] 跨档对局 G2→G1、G3→G1：每对双方各当一次 A 方取平均，报告胜率与单向击杀时长，不套 35%–65%（DEC-2026-105⑤）
    - [x] 例外判定按 DEC-2026-105：固定策略越出 35%–65% 的格子用含反制手段的高水平策略重跑，回到区间内的列为软克制候选；任何组合、任何策略越出 25%–75% 直接标“越硬上限”；每功法作为强势方或弱势方的候选超过 2 条时标“定位需调整”
    - [x] 每个输入不少于 200 个种子（`make sim-combat` 默认 200；初版报告用 50，已注明）；`sim/side_neutral_test.go` 加远距离与障碍两种场景后仍通过（16 格全过；先失败于远距离青元镜像 80 : 3，即 ISS-177，A 线 `620a9c8` 修复后通过）
  - 实现：
    - [x] `shj-sim duel` 加 `-opening`（近身、远距离；远距离默认读 `COMBAT-MATRIX-V1`）、`-terrain`（开阔、障碍、目标争夺）、`-policy`（固定、高水平）、`-cross-tier` 参数；`make sim-combat` 加跑这几组
    - [x] 报告附远距离开局 6、10、14 米的敏感性对比一行（默认 10 米，DEC-2026-106⑦）
    - [x] 报告新增：八功法 × 两种开局 × 三种地形 × 两种策略的同档胜率表；跨档表；5v5 格的首杀用时、团灭用时、队伍胜率三列（只记录，ISS-131）；首杀 P50 不低于 12 秒、团灭 P90 不高于 180 秒为拟定标准，团队机制进内核后由门禁报告确认再生效（DEC-2026-106⑧）；软克制例外候选表，字段照 DEC-2026-105③（双方、开局距离、地形、克制机制、反制手段、两种策略胜率与种子数），由主持人审定后抄进 P1 门禁报告附表
    - [x] 重跑 G05 记为“开局距离未计入”的 4 格（御风→杀伐 G1/G2/G3 偏防端、御风→毒经 G3 偏防端，DEC-2026-098），远距离开局下单向 P90 仍超过 45 秒的，在报告里单列交主持人
    - [x] 重跑矩阵的“位移”列（剑修的 `displacement_m` 由 P1-F01 录入；其余门派待 P2-F01）
  - 完成标准：测试通过；`make sim-combat` 产出含上述各表的报告，复现命令、配置哈希、种子写在报告头；4 格重跑结论已列出；在 P1-A21 合入前本任务的判定列一律写“只记录”（DEC-2026-105⑥）
  - 依赖已就绪（P1-A21 合入，2026-12-01）：`timeline.Scenario.Space`（开局距离 `Start`、场地 `Bounds`、矩形障碍 `Obstacles`、目标圈 `Objective`、碰撞半径 `BodyRadius`；nil 即 P0 近身开局，结果逐字不变）；`Combatant.Pos`/`Facing` 可覆盖开局站位；移速取面板（`attr.EffectiveMoveSpeed`）；策略接口 `Policy.Move func(View) MoveIntent`（`MoveApproach`、`MoveRetreat`、`MoveCircle`、`MoveTo`、`MoveStop`，`HoldCasts` 暂不出手；`View` 给出全体单位的位置、生命、正在施放的技能与是否过提交点），nil 为默认接近；事件流新增 `EventMove`、`EventDisplace`、`EventDodge`（`Event.Pos`/`To`），`Breakdown.Travel`、`ObjectiveTime`、`FinalPos`；`matrix.DuelSpec.FarStart` 已留字段。使用前需要 D 线的绑定，见下面“他方请求”P1-A21 一行；三种地形的具体几何与计分口径见 ISS-175
  - 结果：`shj-sim duel -b05`（`make sim-combat` 最后一步，`B05_SEEDS` 默认 200），报告与结论见 `gate-CBT-B05.md`（初版每输入 50 种子，ISS-177 修复后重跑，数字不变）。按 DEC-2026-154② P1 门禁里 B05 出报告、不判定、不阻塞（按 DEC-2026-105 口径会不通过：1512 格中越硬上限 1497、失衡 6、软克制候选 4、通过 5）；软克制按同一对不同地形算 1 条，青元 1、金刚 2、血煞 1 条，两条候选暂时接受（DEC-2026-154③）；判定口径改连续指标转 P2（ISS-182）；高水平策略在开阔地形让远程方翻转压制近战，障碍地形翻回。跨档 G2>G1 平均 83–92%、G3>G1 90–100%（只记录）。御风→杀伐 G1/G2/G3 防远距离单向 P90 47.4–50.6 秒仍超 45 秒，单列交主持人；御风→毒经 G3 防降到 36 秒。5v5 首杀 P50 全部低于拟定 12 秒（只记录）。新登记 ISS-177（同步位移的编号偏置，已由 A 线 `620a9c8` 修复）、ISS-178（近身距离与高水平策略口径）、ISS-182（B05 判定口径改连续指标），并向 A 线提他方请求（策略接口扣技能、读冷却，转 P2）

- [x] **P1-D19 CBT-B03 八功法极端合法构筑扫描**（M；依赖 P1-S00）
  - 依据：`07_qa/02`§4.3 的 CBT-B03；`02_requirements/00`§9 第 2 条；`02_requirements/23`§5、§6；`02_requirements/07`§5、§6；`docs/tasks/P0/gate-G05.md`§5、§11 第 9 条；DEC-2026-037、DEC-2026-092、DEC-2026-104⑤；ISS-118⑥、ISS-121、ISS-124
  - 测试先行：
    - [x] `sim`：极端构筑生成器只产出合法实例：每件装备经 `rules/item` 的生成与校验（品阶、资质区间、词条互斥与条数、套装件位），兽魂经 `rules/soul`；任一件不合法时测试失败
    - [x] 每条功法至少四种极端：输出拉满（攻击、暴击、技能增伤词条与套装）、生存拉满（生命、防御、减伤、自盾）、冷却与灵力拉满、按该功法职责的综合最优；生成结果用固定种子可重放
    - [x] 同节点比较：G1 用标尺构筑（`combat/builds/ruler_loadout`），G3 用极端构筑，PVE DPS 比与 PVP EHP 比由时间轴内核算出（与 `make sim-combat` 的 G3/G1 扫描同一条装配链路）
    - [x] 比值越过硬上限（PVE DPS 1.80、PVP EHP 1.85，读 `combat/builds/band_ratio_limit`）的构筑在报告里列出完整装配与重放 ID
  - 实现：
    - [x] `shj-sim extreme` 子命令与 `make sim-extreme`；报告写到 `reports/sim/extreme.{md,json}`
    - [x] 标尺字段仍缺的部分（ISS-121、ISS-124 未裁决的项）用已录字段扫描，缺口在报告“未覆盖”一节逐条列出，不编数据
  - 完成标准：测试通过；报告覆盖八条功法，每条给出各极端的 G3/G1 两项比值；越过硬上限的条目为 0，或已列出并交主持人；P1-G03 引用本报告
  - 结果：`make sim-extreme`（96 个极端构筑＋80 个资质扫描构筑，768 件装备、288 颗魂全部合法）；资质取 G3 下限时 32 个构筑全部在硬上限内，资质取天然上限（仙品或神品）时 64 个构筑全部越界（PVP EHP 2.41–3.21、PVE DPS 1.88–2.48），1.15 及以下资质全部通过、1.30 起越界；成因与裁决建议见 `docs/tasks/P1/gate-CBT-B03.md`，已登记 ISS-158 交主持人；全量 37 秒（12 核，空闲）

- [x] **P1-D20 G2 周期调参、低级洞天凡品魂维修价目与毕业周期全量复测**（M；依赖 P1-S00）
  - 依据：`02_requirements/00`§5、§9 第 4 条；`02_requirements/23`§3、§7.3、§10；`02_requirements/10`§10.1、§10.2；`02_requirements/21`§6；`02_requirements/24`§5；`02_requirements/08`§15.2；`docs/tasks/P0/gate-report.md`§7、§8、§12 第 1、2、4 条；DEC-2026-088、DEC-2026-090、DEC-2026-097、DEC-2026-104①③⑤；ISS-125、ISS-130
  - 背景：P0 六条件口径 G2 金丹 P50 41.06 / P90 73.63，超主数值表§5 目标 30 / 60；G2 四件套基准 P50 34.26 不满足；瓶颈是精英及以上宝品条件概率与遭遇频次。凡品魂维修按价目最高为上限的 5.6 倍，靠封顶兜底。
  - 测试先行：
    - [x] `sim`：给定一组候选参数，`graduation` 的 G2 P50、P90 与 g2-four-set 结果可复现（固定种子、配置哈希写进报告）
    - [x] 约束检查各一条，任一违反即失败：没有暗保底、个人动态降概率或付费直售（23§10）；仙、神品兽魂仍只从场景池可达（`sim-loot` 的来源可达性）；150 杀灵石、奖励总账五境界零超限（P0-G02 九项回归）；强化有效时间占比七档仍在主数值表§9 第 4 条的区间内（DEC-2026-102 口径）
    - [x] `repair-cap`：按新价目，黄、玄两级洞天凡品魂“封顶前价格超上限”的格子为 0 或只剩边界格（DEC-2026-104③“基本不超过”）；封顶后实收仍为 0 格超限
  - 实现：
    - [x] 调参方案：只动精英及以上的宝品来源（`loot/quality_pools` 的精英及以上行、`set/sources` 的来源数或替换率，二选一或组合），用 `graduation` 网格找满足验收的最小改动；同时下调 `soul/params/SOUL-REPAIR-V1` 里黄、玄级洞天凡品魂的维修价目
    - [x] 方案（参数、旧值、新值、依据、仿真结果）先交主持人裁决；这些值来自设计文档（10§10.1、21§6、24§5），主持人回写设计文档并登记决策后，本任务再改配置（ISS-130），不自己定数
    - [x] 改配置后重跑 `make sim-loot sim-ledger sim-repair-cap sim-graduation`；`make check` 的 P0 回归全部通过
    - [x] 毕业周期 100 万角色全量单独跑一次（不与 `make check` 并行），记录用时与机器；超过 30 分钟（P0-D14 的完成标准）时在报告里写明，由主持人在阶段 README 的合同变更表登记并开 D 线性能任务（DEC-2026-104⑤）
  - 完成标准：六条件口径 G2 P50、P90 各不超过主数值表§5 目标 10%（P50 ≤ 33、P90 ≤ 66 有效小时），G3 同轮复测结果与目标 120 / 240 并列写进报告（DEC-2026-104 只要求复测，不另设判定线）；repair-cap 报告满足上面的测试；全量复测用时已记录；ISS-125 的来源占比随报告附上，只记录不判定（归 P7-S00）。已完成：DEC-2026-112 方案 K + 维修 R-B 落地，G2 32.64 / 58.18（2 万）、32.66 / 58.36（100 万），G3 114.18 / 261.33、114.12 / 260.10，黄、玄级凡品魂封顶前 0 格超上限（剩余黄级灵品 5 格见 ISS-146）；100 万全量单独 38 分 26 秒，超 30 分钟，交主持人；见 `proposal-d20.md`“第二步正式复测”

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-01 | C 线（P1-C14，经总指挥） | 核对登录限流：e2e 第 2 步只触发账号锁定、不挡同机后续登录。需给出 IP、账号、设备三个维度的阈值与注册每 IP 每小时上限；IP 阈值不高于账号阈值时先报总指挥，不改 | 已核对（主持人，2026-12-01）：账号＝15 分钟内失败 5 次锁 15 分钟（只计失败）；IP＝登录加注册合计每分钟 30 次、突发 30（计全部请求）；设备＝认证请求每分钟 10 次、突发 10；注册每 IP 每小时 10 次。IP 阈值高于账号阈值；注意设备维度每分钟 10 次，e2e 若用同一设备 ID 连发 5 次失败后再登录，一分钟内总数超过 10 会被设备限流挡，建议锁定用例单独设备 ID |
| 2026-12-01 | C 线（P1-C14，经总指挥） | w01 开发练功点加一只高伤害训练怪（第 14 步“站着让怪打死”须在 30 秒内死）：走 dev_only 机制（spawn_groups 新行，tags [dev_only]、environment_scope [dev, test]，数值标开发工具占位），在练功点圈内、远离营地与普通刷怪带；名字走文案表并写明测试用。完成后告知怪 ID 与位置 | 已完成（2026-12-01，P1-C14 支撑）：怪 `m_dev_brute`（名字键 `loc.monster.m_dev_brute.name`，文案“试炼凶傀（测试用）”写在 `web/src/i18n/locales/zh-CN-hud.ts`；贴图占位 `MON_MDEVBRUTE_DEFAULT_SPRITE_V001` 借用 minotaur，已进 `data/assets/registry.yaml` 与 `ASSET_LICENSES.csv`，前端清单需随 `make assets` 重生成）；刷新池 `qingqiu_brute_dev`（tags [dev_only]、environment_scope [dev, test]、alive_limit 1）；刷新圆 `sp_qh_brute`，w01 坐标 (72, 12) 米、半径 3 米，营地安全区外约 30 米、离练功点圈约 23 米、离普通刷怪带 30 米以上，8 米仇恨够不到它们。伤害做法：不改层级模型，只把出生节点 node_lo/node_hi 抬到 10（属性按节点锚点重算，节点 10 的攻击锚点约为节点 1 的 4.75 倍）；技能是与 n01_bite 同形的 `dev_brute_bite`（施放要求技能归属＝怪物模板，n01_bite 归 m101 不能共用；dev_only、不进阶段范围清单）。站着不动的 1 级剑修约 12 秒死（combattest 夹具，怪已在咬击距离）；怪从 8 米仇恨边缘走到咬击距离另需约 3 秒。staging、production：配置检查拒绝（dev_only 模板、池的 environment_scope 必须只含 dev/test；非 dev_only 池不得引用 dev_only 怪；dev_only 池不受阶段范围清单约束；不计入 40 只区域怪），装配时 `spawn.RowsInScope` 也把 dev_only 模板挡在正式环境外。w01 阶段范围清单的 `bake_content_hash` 已更新，导航网格版本不变 |
| 2026-12-01 | A 线（P1-A21，P1-D18 用） | 时间轴内核已有位置、移动与地形，以下绑定归 D 线（`data/`、`gamedata/bind`），P1-D18 用远距离开局与位移前要先做：①`COMBAT-MATRIX-V1` 加 `duels.far_start_m: {type: _m, value: 10}`（DEC-2026-106⑦，远距离开局），`bind.Matrix` 读进 `matrix.DuelSpec.FarStart`（毫米；`matrix.Params.Validate` 只要求不为负），`TestMatrixBindsFromFormalConfig` 加断言 10000；②`bind.contractOf` 把 `skills.movement_rule` 读进新字段 `skill.Contract.Movement`（`DASH`、`DASH_TO_TARGET`，常量 `skill.MovementDash`/`MovementDashToTarget`），`displacement_m` 读进 `Contract.Displacement`（现按 0 绑定，`bindContracts` 的缺口提示随之更新）；`Movement` 带 `json:",omitempty"`，不绑定时金样例不变，绑定后需重新生成 `server/internal/rules/combat/timeline/testdata/formal_manuals.json`：`go test ./internal/gamedata/bind -run TestFormalManualsGolden -update`（在 `server/` 下运行）；③仿真场景的 `Space.BodyRadius` 取 `WORLD-RUNTIME-V1` 的 `world_runtime.body_radius_m`（ISS-169），开局距离取①；④确认 `sim.CombatEnv` 装配的面板带 `MOVE_SPEED`（`matrix.BKit` 经 `rules/realm` 裸装来源应已带上 `CLASS-BASE-STATS-V1` 的 `base_move_speed_mm_s`），没有则单位走不动。A 线的矩阵测试夹具已按 4500 毫米/秒、10 米、0.5 米抄录 | 已完成（P1-D18）：①②③④均已绑定并有测试（`TestMatrixBindsFromFormalConfig`、`TestContractMovementBinds`、`sim.TestCombatEnvSpaceInputs`）；`movement_rule` 只绑 `DASH`、`DASH_TO_TARGET`，`RETURN_POINT` 等内核没有的规则不绑并报缺口；面板移速按门派系数（体修 4275、御兽 4725）；金样例已重新生成 |
| 2026-12-01 | A 线（DEC-2026-142④，P1-D13） | 循环指标已导出：`world.Service.LoopMetrics() map[port.MapID]zone.Metrics`（逐图，并发安全）。请在 GM 内网端口加只读接口供 `shj-bot report -server` 读取，字段照 `zone.Metrics`：`Ticks`、`LastTick`、`MaxTick`、`P50`/`P95`/`P99`（自启动起的单 tick 耗时分位，取直方图桶上界，落在开放桶时取 `MaxTick`）、`TickHist`（13 桶计数，桶上界 `zone.TickBuckets`：0.1/0.25/0.5/1/2/5/10/15/25/50/100/250 毫秒与开放桶）、`Overruns`（超过一个间隔的 tick 数）、`Lag`（最近一次追帧多跑的 tick 数）、`QueueLen`/`QueueCap`、`Rejected`、`LastAt`（最近 tick 的 `Tick.At`，Unix 毫秒，现随平台时钟，DEC-2026-142③）、`Players`/`Monsters`（tick 后在场数，死亡未移除的玩家计入，木桩不计）。时长字段是 Go `time.Duration`（纳秒），接口里建议换成微秒整数。`/healthz` 已改用它（循环最近 tick 超过 5 秒判 `stalled` → degraded）。`BenchmarkZoneTick`（`server/internal/world`，200 名移动并普攻的角色加 60 只怪，全员无敌不死）已补，可纳入 `tools/bench` 基线 | 只读接口已加（2026-12-01，主持人授权的试玩修复批）：GM 端口 `GET /gm/v1/loop-metrics`，带 GM 口令（`X-Shj-Gm-Key`），不要会话头，调试命令关闭的正式构建照样可读；JSON `{tick_buckets_us, maps:[{map_id, ticks, last_tick_us, max_tick_us, p50_us, p95_us, p99_us, tick_hist, overruns, lag, queue_len, queue_cap, rejected, last_at_unix_ms, players, monsters}]}`，时长为微秒整数，按 map_id 排序。`shj-bot report -server` 改读它、`BenchmarkZoneTick` 入基线仍待 D 线 |
| 2026-12-01 | A 线（P1-A20） | 试验场观测与控制已合入（合同变更“P1-A20”），消息在 A 线新文件 `proto/shj/v1/world_range.proto`。请：①在 `gm.proto` 的 `GmDebugService` 加 7 个 rpc（`GetSettlementDetails`、`GetAttributeSources`、`SubscribeCombatEvents`（服务端流，同 `SubscribeCombatLog` 按行输出）、`SetRangeTime`、`SetRangeRandom`、`ExportRangeRecord`、`ReplayRangeRecord`），`gmapi.WorldDebugger` 加对应方法（签名见 `server/internal/world/README.md`§1，`world.Service` 已实现）并接路由、写 `ops.action.executed`；②`SubscribeCombatLog` 现要求 GM 会话（`GMCaller.SessionID` 为空回 `PERMISSION_DENIED`），`CombatLogEntry.forced`（21）与 `seed`（取随机流实际用的事件 ID）已填；如需逐步因子，可在 `CombatLogEntry` 加 `SettlementDetail detail = 22` 由 A 线填，或页面改用 `GetSettlementDetails`；③P1-D08 试验场页：结算明细按 `terms` 逐步显示（`value_after = 上一步 × factor + add`）、属性页用 `StatLine`（来源行与灰色溢出行 `is_overflow_row`）、事件流页、暂停/单步/倍速（`speed_bps` 1000–80000）、固定种子与强制暴击开关、导出与上传重放记录。时间与随机控制、明细查询、事件流、导出只对本会话的试验场，普通地图回 `GM_RANGE_ONLY` | 已处理（P1-D16：①7 个路由已接，未在 gm.proto 加 rpc，按名字挂 protojson 路由；③页面第一版见 P1-D16 交付说明；②未在 CombatLogEntry 加 detail，页面改用 GetSettlementDetails） |
| 2026-12-01 | A 线（DEC-2026-141③，ISS-169） | 实体碰撞半径参数键：`WORLD-RUNTIME-V1` 新增 `world_runtime.body_radius_m`（玩家）与 `world_runtime.body_radius_monster_m`（怪物与木桩，按实体类型覆盖），均为 `_m`、占位 0.5 米、必须大于 0；Schema（`data/schema/world/params/WORLD-RUNTIME-V1.schema.yaml` 与样例）、正式行与 `bind.WorldRuntime.BodyRadius`/`BodyRadiusMonster` 同步；按怪物模板 `collision` 码映射不同半径留待设计给值后再加键 | 已由 A 线代做（总指挥指派） |
| 2026-12-01 | A 线（P1-A19） | 私有试验场已合入（合同变更“P1-A19 私有试验场”）。①试验场空闲销毁时长缺配置键：请在 `WORLD-RUNTIME-V1` 加 `world_runtime.test_range_idle_ms`（建议占位 1 800 000，即 30 分钟，设计未给）与 `bind.WorldRuntime.TestRangeIdle`；加上前 `world.Options.RangeIdle` 为 0 时取占位常量 `world.DefaultRangeIdle`（30 分钟），A 线随后改读配置。②装配：`shj-gameserver` 的 `world.Options.DebugUnlock` 同时是试验场开关（关时 `OpenRange` 回 `GM_DEBUG_DISABLED`）；`Service.Run` 自带每秒一次的空闲清扫（`SweepRanges`），不用另起。③P1-D08/D15：开场地后用 `TeleportRequest{map_instance_id: 试验场实例}` 把角色送进去，离开用传送回普通地图或 `CloseRange`，规则见 gm.proto `CloseRangeRequest` 注释；默认试验场地图 `test_range` 是 100×100 米平地、无烘焙产物（快照 `map_content_hash` 为空），嵌入的客户端需按平地渲染（C 线知会）；`map_id` 填在跑的地图（如 `w01`）得到带障碍的副本；`SubscribeCombatLog`、刷怪、放木桩、对实例内角色的命令只接受实例所属会话，其他会话 `PERMISSION_DENIED`；试验场关闭后其日志订阅不会自动结束，页面关场地时自行断开 | 待处理 |
| 2026-11-30 | 主持人（P1-D22 跟进） | `make check-main` 开头先确保环境与 main 同步：`make gen`（生成代码是否过期可按 proto 哈希判断）与 `pnpm install --frozen-lockfile`（node_modules 缺失或锁文件变化时），避免主检出目录生成代码或依赖过期造成假失败（2026-11-30 首次 check-main 因此误报 6 步） | 待处理 |
| 2026-11-30 | A 线（P1-A14） | 怪物行为参数缺配置键，请在 `MONSTER-MONSTER-TEMPLATES-V1`（或新参数集）加：`threat.decay_bps`（200，每间隔衰减，10§4）、`threat.decay_interval_ms`（1000）、`threat.switch_hysteresis_bps`（1000，10§4）、`leash.out_of_zone_ms`（3000，10§4）、`leash.stuck_ms`（3000，占位，设计未给）、`ai.repath_interval_ms`（500，占位）、`ai.decisions_per_tick`（64，占位），Schema、样例、正式数据与 `bind` 同步；A 线现用 `ai.DefaultRules` 同值，键到 main 后改读配置 | 待处理 |
| 2026-11-30 | A 线（P1-A10） | `server/internal/telemetry/events.yaml` 登记 `combat.counter.performed`（producer world，subject character，可选测试标记）：`telegraph_root_id` int（施法根事件 ID）、`counter_type` string（P1 只有 `DODGE`）、`success` bool、`entity_id` int（躲开的实体，怪物没有角色主体时用它）；另：`combat.skill.cast_submitted` 由玩家与怪物共用的施放机发出（P1-A14 起怪物也发，`Character` 为 0），subject 请同 `combat.skill.resolved` 改为 none 或允许缺主体 | 已完成：`combat.counter.performed` 按所列字段登记（`counter_type` 枚举 DODGE），subject 取 none（怪物也会躲，靠 `entity_id`）；`combat.skill.cast_submitted` subject 改为 none |
| 2026-11-30 | A 线（P1-A13） | ①`WORLD-SPAWN-GROUPS-V1` 加出生点参数键（09§6 第 2 条与 P1-A13“不在安全区边界规定距离内”）：建议 `placement.clearance_m`（与玩家、怪物的最小间距，A13 占位 1 米）、`placement.safe_zone_margin_m`（离安全区最小距离，占位 5 米）；设计没有给值，需主持人或设计定数，A 线到时改读配置；②`monster_templates` 的 m101–m103 仍为 draft，运行时 `ActiveRows` 取不到，P1-A16 正式装配刷新池前需转为 active（或裁定 P1 允许 draft 模板进运行时） | 已完成（29fb42b）：键放 WORLD-RUNTIME-V1（有 Schema、有 bind 结构），不放 SPAWN-GROUPS：`world_runtime.spawn_clearance_m`=1、`spawn_safe_zone_margin_m`=5、`spawn_max_attempts`=32，读 `bind.WorldRuntime` 的 SpawnClearance、SpawnSafeZoneMargin、SpawnMaxAttempts；m101–m103 已转 active，掉落指向 `loot_profile_p1_none`（掉落绑定跳过它，CFG-CHK-005 开发告警、发布阻塞） |
| 2026-11-30 | A 线（P1-A11） | `server/internal/telemetry/events.yaml` 登记 `combat.session.started`（DOMAIN，producer world，subject character，可选测试标记）：`combat_id` int（地图内递增的会话 ID）、`scene_type` string（`PVE`/`PVP` 等场景修正行）；`combat.session.ended`（同上）：`combat_id` int、`duration_ms` int、`end_reason` string（P1 只有 `OUT_OF_COMBAT`，死亡结束随 P1-A15）；`result`、`winner_side`、`participants`、`build_snapshot_id` P1 不填，请登记为可选。`combat.damage.applied` 按已登记字段发出（subject none，`Character` 为 0） | 已完成（29fb42b）：两条已登记（subject character，字段如所列，result 等 4 项可选） |
| 2026-11-30 | A 线（P1-A08 合同变更③） | 角色基础暴击、暴击倍率、灵力恢复三条来源 `world/attrs.Realm` 与 `sim.bodyKit.Naked` 各写一份：收进 `rules/realm.CharacterSources`（`realm.BaseStats`），两边改调同一函数，`attrs.Base` 改为 `realm.BaseStats` 的别名 | 已由 A 线代做（a/P1-A09），等价性：`shj-sim matrix -seed 1` 报告除生成时间外逐字节相同，world 属性面板测试不变；请 D 线复核 |
| 2026-11-30 | 主持人（DEC-2026-131） | 地图源 `respawn_points` 加可选 `name_key`（文案键，小写下划线；合同变更，Schema 与 data/maps/README.md 同步），w01 的 `respawn_qh` 录名称键并加文案；data-check 校验文案键存在 | 已完成（29fb42b）：Schema、README、烘焙产物、data-check（CFG-X-MAP-REFS 核对文案键）、w01 `respawn_qh` 名称键 `loc.world.respawn.respawn_qh`（“青丘驿”，占位）；w01 content_hash 变为 bf9730b9…，几何未动 |
| 2026-11-29 | C 线（P1-C06） | 客户端预测的表现副本 `web/src/world/predict/predict-config.json` 的 `correctionThresholdMm`（1000）取自 `govern/anti_cheat_rules.yaml` 的 `client_correction_m`（1 米），请 D 线在 `formal` 核对测试里加这一项的一致性检查（同 `reconnect-policy.json` 的做法）；服务端若以后能下发该阈值，客户端改为取下发值（ISS-151②） | 已完成（89ec2c8：`formal` 的 `TestISS151PredictCorrectionThresholdMatches`；握手下发后随副本一起删） |
| 2026-11-29 | B 线（P1-B03） | 账号接口按客户端 IP 限流（ACCOUNT-AUTH-RATE-V1）。经 nginx 转发时：① `deploy/nginx.conf` 给 `/shj.v1.AccountService/`（及以后的 `/ws`）加 `proxy_set_header X-Real-IP $remote_addr;`；② `shj-gameserver` 装配 `api.NewAccountServer` 时传 `api.TrustedProxyIP(<nginx 所在网段>)`，否则所有玩家共用 nginx 的地址、IP 维度一起被限；③ 装配 `account.NewService` 时：环境取 `account.ParseEnvironment`，实名直通只用 `account.NewDevPassthrough`（正式环境会返回错误，必须让进程拒绝启动），Argon2 参数与账号名密码长度见 ISS-150，会话参数用 `account.BindSessionParams`，限流参数用 `bind.BindAuthRate`，Redis 前缀 `shj:<env>:`（persist/README.md §6.1）；④建角规则用 `account.BindCharacterRules(src, words)`，`words` 取 `account.LoadSensitiveWords(env, os.Getenv)`（读 `SHJ_NAME_WORDLIST_PATH`，正式环境缺失或读不到会返回错误，进程必须拒绝启动，DEC-2026-113）；⑤网关（P1-B07）`gateway.New` 需要运行配置：`AllowedOrigins`（玩家站点的精确 Origin 列表，正式环境不得含 localhost）、`SendQueue`（每连接下行队列长度，设计未给，建议 256，满即按慢客户端断开）、`Net`（`bind.BindWorldNet`）、`ServerBuild`、`ConfigHash`；挂在同源 `/ws`，nginx 需透传 `Upgrade`/`Connection` 头 | ②–⑤已完成（P1-D11：`SHJ_TRUSTED_PROXIES` 非空时装配 `api.TrustedProxyIP`；`account.ParseEnvironment`、`NewDevPassthrough`（正式环境拒绝启动）、`BindSessionParams`、`bind.BindAuthRate`、Redis 前缀 `shj:<env>:`；`BindCharacterRules(src, LoadSensitiveWords(env, os.Getenv))`，正式环境缺词表拒绝启动；网关 `AllowedOrigins`（`SHJ_ALLOWED_ORIGINS`，正式环境拒 localhost）、`SendQueue` 256、`Net`、`ServerBuild`、`ConfigHash`）；①已完成（P1-D12：`deploy/nginx.conf` 给账号接口、`/ws`、`/telemetry/` 加 `X-Real-IP`，`/ws` 透传 `Upgrade`/`Connection`）。全部已完成 |
| 2026-11-29 | C 线（P1-C08） | 客户端世界页运行时读 `maps/<id>/map.bake.json`：`web/scripts/maps-plugin.ts` 在 `vite`/`vite build` 时把 `dist/maps/<id>/map.bake.json`（`make maps` 产物）放进页面。请 D 线的 `make deploy`/开发机部署流程在构建客户端前先跑 `make maps`，否则世界页报加载失败；`make check` 不依赖它（没烘焙时只是不带地图文件） | 已完成（P1-D12：`deploy.sh` 构建 web 前先 `make maps`，再 `make assets`） |
| 2026-11-29 | B 线（ISS-154 裁决） | 新增参数 `new_character_spawn`：`map_id` = `w01`，出生点为 `w01` 的玩家出生点 ID；按 DEC-2026-107 只写点位引用，不写坐标。放哪个配置域、参数集名由 D 线定，录入后告知 B 线读取接口。P1-B09 首次进图读它；B06 对从未进入世界的角色 `last_map_id` 仍返回空串 | 已完成（89ec2c8）：参数集 `NEW-CHARACTER-SPAWN-V1`（world 域，`data/config/world/params/`），键 `new_character_spawn.map_id`=`w01`、`new_character_spawn.spawn_point_id`=`spawn_qh`，类型 `_id`（字符串，经 `ParamSet.Params[key].Value.(string)` 读取，B 线按 `snapshot.ParamSet` 现有读取方式绑定）；`CFG-X-MAP-REFS` 核对地图与点位存在、点位是 `spawn_points`、地图不是 `test_` 样例 |
| 2026-11-29 | A 线（P1-A02） | 地图判定谓词（README §4.5 的叉积、线段相接、奇偶规则含边界）现在有两份：`gamedata/mapbake/geom.go`（未导出）与 `world/mapdata/geom.go`。A02 不改 D 线目录，只能各写一份，靠测试（样例图探针、w01 烘焙器当场生成的全部探针逐条比对）保证一致。请 D 线把这几个谓词导出到一个两边都能依赖的纯包（建议 `server/internal/rules` 下新建无依赖的几何包，归属与目录名请主持人定），`mapbake` 改用它；包到位后 A 线删掉 `world/mapdata/geom.go` 改为调用 | 已完成（3c77c63）：主持人裁决新建 `rules/geom`，两边都已改为调用并删掉副本 |
| 2026-11-30 | A 线（DEC-2026-129②） | `govern/anti_cheat_rules.path_max_points`（占位 32）与 `WORLD-RUNTIME-V1` 的 `world_runtime.zone_queue_cap`（占位 1024）：Schema、样例、正式数据、`bind` 与 `formal`/`check` 测试 | 已由 A 线代做（a/P1-A04），请 D 线复核 |
| 2026-11-30 | A 线（P1-A06） | `Makefile` 的 `check-go-norace` 加 `./internal/world/aoi/... ./internal/world/scene/...`：两包按 `//go:build !race` 放了大样本（网格与暴力比对 1000 tick、弱网 8 个种子），`-race` 步骤只跑冒烟样本 | 已由 A 线代做（a/P1-A07），请 D 线复核 |
| 2026-11-30 | A 线（P1-A07） | 下行预算缺配置键：请在 `WORLD-RUNTIME-V1`（或 `WORLD-NET-V1`）加单连接单 tick 下行字节上限（建议键名 `world_runtime.downlink_tick_budget_bytes`，`x-unit: bytes`，占位 2048，设计未给），Schema、样例、正式数据与 `bind` 同步；到位后 A 线把 `scene.Config.Sync.BudgetBytes` 改读该键、删去 `sync.PlaceholderBudgetBytes` | 已完成（29fb42b）：`world_runtime.downlink_tick_budget_bytes`=2048（`_bytes`，占位），读 `bind.WorldRuntime.DownlinkTickBudgetBytes` |
| 2026-11-29 | B 线（ISS-150 裁决） | ①按主持人裁决，B 线已新增账号基础域参数集 `ACCOUNT-PASSWORD-V1`（`data/schema/account/params/` 的 Schema 与样例、`data/config/account/params/` 的正式行；账号名与密码长度、Argon2id 参数），请 D 线复核并按需要补入 `schema` 包的参数集清单测试。②上面 P1-B03 那条装配说明更新：账号名密码长度与 Argon2 参数改用 `account.BindPasswordParams(src)`（填 `Config.Argon2`、`Config.Policy`）；新增运行配置 `Config.HashConcurrency`（Argon2 并发上限，建议 = CPU 核数）与 `Config.HashWait`（排队超时，建议 2 秒），缺失时 `NewService` 拒绝装配。③网关 `gateway.New` 新增必填运行配置 `WriteTimeout`（单次下行写超时，建议 10 秒）；`SendQueue` 建议 256 | ①已复核（89ec2c8：Schema 封闭、单位后缀与条目类型一致、取值下限合 OWASP，无需改；已补入 `schema` 包参数集清单测试与 `formal` 取值测试）；②③已完成（P1-D11：`BindPasswordParams` 填 `Argon2`、`Policy`；`HashConcurrency` 默认 CPU 核数（`SHJ_HASH_CONCURRENCY` 可改）、`HashWait` 2 秒；网关 `WriteTimeout` 10 秒、`SendQueue` 256） |

- [x] **P1-D21 毕业周期全量仿真提速与结论型测试改造**（M；依赖 P1-D20）
  - 依据：DEC-2026-104⑤（百万角色全量 30 分钟内）；`docs/tasks/P1/proposal-d20.md`“第二步正式复测”（单独计时 38 分 26 秒，P0 为 27 分 3 秒）；总指挥 2026-11-29 指示
  - 测试先行：
    - [x] 剖析结果先入报告：`go test -cpuprofile`/`pprof` 对 `shj-sim graduation -samples 100000` 取热点（预期 `band.Stock` 判定与装备生成），列出前十个函数的占比
    - [x] 每项优化前写等价性测试：同配置、同种子下 2 万样本报告除用时外逐字节相同；不得减样本、降精度、改随机流
    - [x] 结论型测试改造：`gmapi/calc` 等处钉死“满足/不满足”、维修比值等结论的测试，改为从当前配置算期望；确实需要钉死的，标明“配置快照测试”并在失败信息里提示“改配置时同步更新本期望”
  - 实现：
    - [x] 按剖析结果优化热点（例如判定结果缓存、避免重复分配、按部位预索引），保持 `rules` 无全局状态与确定性
    - [x] 百万全量在本机独占单独计时，写进报告
  - 完成标准：百万全量单独运行不超过 30 分钟；等价性测试通过；结论型测试改造完成；`make check` 通过。本任务不阻塞其他任务
  - 结果：百万全量独占单独计时 7 分 4 秒（优化前 38 分 26 秒），2 万、10 万、100 万报告与优化前除生成时间外逐字节相同；剖析、各优化项、等价性测试与结论型测试改造清单见 `docs/tasks/P1/perf-d21.md`

- [x] **P1-D22 检查提速**（S；高优先级；依赖无）
  - 依据：DEC-2026-134；AGENTS.md §3 第 5 步、§10
  - 测试先行：
    - [x] 缓存安全：离线单测读取的环境变量与输入文件都进入 Go 测试缓存键（改一个被读的配置文件或环境变量后，相关包的测试不命中缓存——写成脚本化检查）
    - [x] `make check-quick` 的范围计算：给定改动文件列表，算出的 Go 包集合包含改动包与依赖它们的包；只改 web 时不跑 Go 单测、只改 Go 时不跑前端；秒级检查（导入方向、禁用调用、gofmt、guard）总跑
  - 实现：
    - [x] check-go-test 离线单测去掉 `-count=1`；连开发机的集成测试仍强制重跑
    - [x] `make check` 的 Go 与 TS 两大块并行，日志按目标分开，失败时能看出是哪一步
    - [x] 新增 `make check-quick`（相对 origin/main）与 `make check-main`（在 main 上跑全量）
    - [x] 报告：改前改后完整检查冷缓存、热缓存墙钟时间，check-quick 典型时间
  - 完成标准：上述测试通过；`make check` 结果与改前等价（同一提交上两者都通过，失败用例相同）；文档同步（AGENTS.md 第 3 节第 5 步与第 10 节按 DEC-2026-134 改，用户已于 2026-11-30 确认）
  - 落地记录：Go 只跟踪 `server/` 以内的文件，测试读的 `data/`、`proto/`、`.env.example`（gmapi 测试）与 web 两份公用数据不进测试缓存键，实测改 `data/config` 后缓存照样命中；所以用这些文件的内容哈希（`tools/checks/data_stamp.sh`）作 `-ldflags -X` 传给 `go test`，缓存安全检查 `tools/checks/cache_safety.sh`（并入 `check-scripts`）含源码扫描，新测试读 `server/` 以外的文件而没进数据戳会失败；范围计算 `shj-check scope`（`server/cmd/shj-check/scope.go`）；`make check-quick SINCE=<变基前的 origin/main>`；时间对比见合入说明

；并行后 `tools/placeholder` 的 vitest 在 CPU 紧张时撞 5 秒默认超时（`p1d14.test.ts` 的 build 约 6.5 秒），脚本改为 `vitest run --testTimeout=30000`

- [ ] **P1-D23 收藏尾部压缩：资质边际递减与神品系数拟定**（M；依赖 P1-D12；不阻塞 P1 试玩）
  - 依据：DEC-2026-137；ISS-158；`docs/tasks/P1/gate-CBT-B03.md`；`02_requirements/23`§1、§6；`02_requirements/07`（资质与品阶系数章节）；`02_requirements/05`§10；RISK-BAL-001；ISS-130 流程
  - 第一步（只出报告，不改配置）：对资质 1.30 以上的边际递减系数 k（有效倍率＝1.30＋(资质−1.30)×k）与神品系数（现 1.65）给出保守、激进两套拟定值，交总指挥裁决；每套写明对 make sim-extreme 的 top_max、high_floor 与极品资质领先百分比的影响
  - 第二步（裁决并回写设计文档后）：
    - 测试先行：top_max（神品＋资质 1.80）八功法全部回到 CBT-B03 硬上限内；high_floor 结果逐项不变；极品资质（1.30–1.80）相对稀有档的领先百分比写进报告且大于 0
    - 实现：公式在 rules/item（或现有资质系数所在包），参数进配置；05§10 绝对上限保留
  - 完成标准：make sim-extreme 报告满足上述三条；make check 通过

