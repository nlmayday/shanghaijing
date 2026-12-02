# P1 A 线：世界与战斗（服务端）

本阶段目标：在 P0 公式库之上建成每秒 20 次的权威世界循环，让剑修能在青丘外围移动、放技能、打怪，怪物会追击和回位，所有非法移动被拒绝。

拥有目录：`server/internal/world/**`、`server/internal/rules/{attr,combat,skill}/**`（含 P0 的时间轴内核 `rules/combat/timeline` 与矩阵装配 `rules/combat/matrix`）、`proto/shj/v1/world*.proto`。数据库表结构需要变化时，在 B 线文件末尾的“他方请求”登记。

共同约定：

- 世界状态只由所在地图的循环修改；循环内不访问数据库、不阻塞。
- 时间与随机数只通过 `platform` 接口取；测试用假时钟和固定种子。
- 数值全部读 `gamedata`，公式全部调 `rules`；本线不在 `world` 里重写任何公式。
- P1 到 P3 玩家之间不结算伤害；目标合法性检查里保留“敌对关系”这一步，P1 固定返回“玩家对玩家不可攻击”。
- 完成标准里的基准阈值：写明“P0 实测”的按 P0 基准给出（Apple M4 Pro 本机）；其余是拆任务时定的工程初值，P1 首次实测后复核（ISS-046），复核结果由主持人记入阶段 README 的合同变更表。基准接入 `make check` 的回退检查（P1-D13 生成基线）。

## 任务

> P1-A12 已移到 F 线，编号改为 P1-F02。技能、装备效果与神通的逐个实现归 F 线（`F.md`），本线只做引擎和上下文能力。

- [x] **P1-A01 地图循环与命令队列**（M；依赖 P1-S04）
  - 依据：`05_technology/01`§3 第 2 条、§4、§4.1；`05_technology/02`§1.1“命令投递”；`AGENTS.md`§4“权威与确定性”；FR-CBT-001、NFR-PERF-001
  - 测试先行：
    - [x] `world/zone`：用假时钟推进 100 次，循环恰好执行 100 次，每次的 tick 序号连续
    - [x] 两个协程并发投递 1000 条命令，循环按接收顺序逐条处理，结果与单协程顺序投递相同（`-race` 无告警）
    - [x] 同一 tick 内的处理顺序固定为：命令、移动、技能时间轴、效果到期、AI、死亡、同步；用同一输入重放两次，输出事件序列逐字节相同
    - [x] 循环处理超时（单次超过一个 tick 间隔）时记录积压指标，不丢命令
  - 实现：
    - [x] `world/zone`：每张地图一个循环，频率读 `world_runtime.tick_hz`
    - [x] 有界命令队列；队列满时拒绝并返回错误码，不阻塞投递方
    - [x] 循环指标：tick 耗时、队列长度、积压次数（NFR-OBS-002 里 tick 与队列两项）
  - 完成标准：上述测试通过；`BenchmarkZoneTickEmpty` 空地图单次循环不超过 20 微秒且零内存分配（工程初值，P1 首次实测后复核）
  - 交付说明：`world/zone`：`Zone` 每个地图实例一个，`Stepper`（`Command`、`Phase`）是循环驱动的世界状态接口，阶段顺序由 `Phase` 常量固定；`Post` 不阻塞，满了回 `WORLD_BUSY`（共享错误值，零分配）；每个 tick 只处理它开始时已在队列里的命令，期间到达的留给下一 tick；`Tick.At` 由循环起点加序号乘间隔得出（Unix 毫秒，`floor`），不取执行时刻；`Pump` 按时钟补跑全部到期 tick，不跳不重；`Run(ctx, wake)` 由唤醒通道驱动（线上 `RunTicker`，测试用假时钟加手动唤醒）。指标 `Metrics`：tick 数、本次与最大耗时、队列长度与容量、超时次数（单 tick 超过一个间隔）、追赶 tick 数、拒绝次数。`world.Service.Deliver` 按角色查路由表投递，未绑定回 `WORLD_NOT_IN_MAP`；绑定与解绑留给 P1-A16 的 `Join`/`Leave`。队列容量 `DefaultQueueCap = 1024` 是工程常量（见合同变更）。实测（开发本机，GOMAXPROCS 12）：`BenchmarkZoneTickEmpty` 约 26 纳秒、零分配

- [x] **P1-A02 地图加载、场景类型与导航网格查询**（M；依赖 P1-S05、P1-D02）
  - 依据：`02_requirements/09`§3.1、§9；`03_content/10`§1、§2；`05_technology/01`§8.1“路径”一行；FR-WORLD-001、FR-MAP-001、FR-MOVE-001
  - 测试先行：
    - [x] `world/mapdata`：加载 P1-S05 的样例地图，点在阻挡多边形内返回不可站立，贴边 0.25 米外返回可站立
    - [x] 线段与阻挡多边形相交检测：穿过、擦角、贴边平行、端点落在边上四种情况
    - [x] 安全区判定：圆形安全区内外各一点；地图的场景类型（安全、普通、风险、赛事）能从配置读出，未标记场景类型的地图加载失败
    - [x] 烘焙产物哈希与源文件不一致时加载失败，不使用旧网格
    - [x] 0.5 米网格上的寻路：有路时返回折线，无路时返回明确的“不可达”
  - 实现：
    - [x] 读取 P1-D02 产出的烘焙产物（格式见 P1-S05 的 `data/maps/README.md`），建立阻挡边表的空间索引
    - [x] 导航网格上的 A* 寻路（供怪物和服务端校验点地移动的终点可达性）
    - [x] 安全区、出生点、复活点、刷新池的查询接口
  - 完成标准：测试通过；`BenchmarkSegmentBlocked` 单次不超过 1 微秒；`BenchmarkPath40m` 单次不超过 200 微秒（两项均为工程初值，P1 首次实测后复核）
  - 交付说明：`world/mapdata` 的 `SceneOf` 从 `world/maps` 读场景类型（取值须是 `pk/scene_rules` 里的 `scene_type`，代码不写死枚举），缺行、缺场景类型或不在该表里都拒绝；`Load` 重算 `content_hash`，给了 `map.yaml` 时再核 `source_hash`，`map_id`、`navmesh_version` 与配置不符也拒绝，失败不返回地图。站立与线段判定只用整数毫米边表（4 米桶的空间索引），样例图 254 个探针点、7 条探针线段与 D 线烘焙器对 w01 当场生成的全部探针逐条一致；安全区含边界。寻路在 `world/mapdata/nav`：`Mesh` 每张图建一次（八邻接、不切角，每一步再过边表），`Finder` 每个地图循环一个，结果折线逐段过 `SegmentBlocked`，无路或端点不可站立返回 `ErrUnreachable`，稳态零分配。实测（开发本机，GOMAXPROCS 12）：`BenchmarkSegmentBlocked` 约 16 纳秒、`BenchmarkPath40m` 约 125 微秒，均零分配。判定谓词与烘焙器私有实现是两份，已在 D 线他方请求登记合并到共享包

- [x] **P1-A03 实体、移动意图与权威位置**（M；依赖 P1-A01、P1-A02）
  - 依据：`05_technology/01`§4、§8.2“移动意图”一行；`02_requirements/05`§2.1 的 `MOVE_SPEED`、`MOVE_SPEED_BONUS`、§10.2 移速上限；`04_ux/01`§6.1；FR-MOVE-001、FR-CBT-001
  - 测试先行：
    - [x] `world/move`：角色按权威移速沿一段路径走 1 秒，位置等于移速乘时间（毫米取整方式写明）
    - [x] 移动意图带客户端序号；乱序到达的旧序号被丢弃
    - [x] 前摇期间和被动作锁定时的移动意图被拒绝并回报原因
    - [x] 点地移动：客户端提交的折线逐段校验，任一段不合法则从该段起拒绝，前面已合法的段照常执行
  - 实现：
    - [x] 实体表（玩家、怪物、木桩共用）；位置、朝向、移速、动作状态
    - [x] 移动意图处理：方向移动与折线移动两种；直接移动输入取消折线移动
    - [x] 权威移速从 `rules/attr` 聚合结果读（`attr.EffectiveMoveSpeed` 含地面移速上限），不信客户端
  - 完成标准：测试通过；移动意图处理路径上没有浮点累加误差导致的漂移（走 1000 段后与解析解相差不超过 1 毫米）
  - 交付说明：`world/entity` 是实体表（玩家、怪物、木桩共用 `Entity`：位置朝向与运动在 `Move`，属性快照 `Stats`，动作状态 `Action`，`Alive`），ID 递增不复用，遍历按 ID 顺序，同一角色在一张图里只有一个；`Lock()` 按 DEC-2026-120① 由存活与动作状态得出（非存活 `DEAD`，前摇与动作锁定 `ACTION_LOCKED`）。`world/move` 的 `Mover` 处理方向、折线、停步三种意图：序号不新于已见的丢弃（`Stale`），被拒的意图也占用序号但不推进 `LastAccepted`；锁定时意图被拒并停下，运动中被锁也立即停下（取消折线，`04_ux/01`§6.1）；停步任何状态都受理；折线从权威位置逐段查（出界 `OUT_OF_BOUNDS`，终点不可站立或穿阻挡 `BLOCKED`），合法前缀照走（`Partial` 带首个被拒路点下标）；方向输入取消折线，重复同一方向不重起一段。取整：距离按微米累计（移速毫米/秒 × 毫秒，精确），每段长度取微米四舍五入，坐标由段起点加向量乘距离除以段长、各轴四舍五入到毫米，段终点就是路点本身；方向只在受理意图时用一次 `math.Sincos` 整数化成长度约 2^24 的向量，朝向用一次 `math.Atan2`，都不累加。`world/scene` 实现 `zone.Stepper`：命令阶段解出 `MoveIntent`/`MoveStop` 交给该角色的实体（不在本图的角色、没有模式的意图丢弃），移动阶段按 ID 顺序以 `Entity.Speed()`（`attr.EffectiveMoveSpeed`）推进到 tick 时刻；每条意图的结果留在 `Reports()` 给 A05、A07 下发纠正。`reported_position` 本任务不用（A04、A05）。实测（开发本机）：`BenchmarkSceneMovement200`（200 个实体的移动阶段）约 6.6 微秒、零分配

- [x] **P1-A04 位移预算桶**（M；依赖 P1-A03）
  - 依据：`05_technology/01`§8.1“位移预算”“速度累计”“速度持续”“传送”四行；`06_data/04`§10 的 `anti_cheat_rules`；`06_data/03`§11；FR-MOVE-001、FR-MOVE-002
  - 测试先行：
    - [x] 单段位移超过桶内余额：该段被拒并回拉到最近权威位置，发 `security.movement.rejected`（SEC-001）
    - [x] 攒包 800 毫秒后一次性提交等量位移：不拒绝；攒包后一次性提交超过桶上限的位移：超出的那段被拒（SEC-001）
    - [x] 坐标跳变：按位移预算校验，原因记 `JUMP`（SEC-001）
    - [x] 每段都试图多拿一次固定余量：余量只在桶上限里算一次，长时间平均速度不超过补充速率（SEC-007）
    - [x] 距上次受理超过 1000 毫秒后的超限：只回拉，原因记 `LAG`，不计入违规窗口（SEC-004）
    - [x] 模拟 300 毫秒延迟、8% 丢包正常移动 10 分钟（假时钟）：非 `LAG` 拒绝为 0，不产生信号（SEC-004）
    - [x] 10 秒窗口内非 `LAG` 拒绝达到配置次数：发 `security.cheat.signal`；60 秒窗口达到配置次数：请求断开会话，不封禁
  - 实现：
    - [x] 每角色一个预算桶，按服务端时间补充；补充倍率、桶上限时间窗、一次性余量都读 `anti_cheat_rules`
    - [x] 违规窗口计数与两档处置；断开会话通过 P1-S04 的接口通知网关
    - [x] 服务端发起的传送和技能位移不扣玩家预算，客户端提交的坐标一律扣
  - 完成标准：SEC-001、SEC-004、SEC-007 对应测试通过；`BenchmarkMoveValidate` 单次不超过 2 微秒（工程初值，P1 首次实测后复核）
  - 交付说明：`world/move` 的 `Budget`（桶）与 `Guard`（每个玩家一份，`Entity.Guard`），参数由 `move.GuardRulesFrom(bind.AntiCheat, tick_hz)` 全部取自 `anti_cheat_rules`。桶上限 = 权威移速 × `move_tolerance_ratio_fp` × `move_bucket_window_ms`（向下取整到毫米）+ `move_bucket_slack_m` 一次；补充按服务端时间，每次向下取整到毫米、不足 1 毫米的余数留到下次（DEC-2026-107①，长期不少给）；权威移速取实体的 `attr.EffectiveMoveSpeed`（已含 `cap.move_speed.*` 封顶，DEC-2026-129①）。上报位置（`MoveIntent`/`MoveStop` 的 `reported_position`）查两样：①预算桶走客户端自己的轨迹——上一个受理的上报点到本点是一段客户端提交的位移，超余额拒绝并回拉（超满桶记 `JUMP`，否则 `BUDGET`，距上次受理超 `lag_threshold_ms` 记 `LAG` 不计违规）；②与权威近 2×`lag_threshold_ms` 的轨迹（每 tick 一点连成折线）比偏差，超 `client_correction_m` 发 `DRIFT` 纠正（不计违规，A05 补阻挡）。上报从不直接改权威位置；只在“改变运动”（换向、停步、折线）且上报点落在权威轨迹上、回溯不超过 `lag_threshold_ms` 时，新的一段从该点起并立刻补跑回溯的时长（`Verdict.Adopt`/`Rewind`，否则两边路径平行漂移、每次纠正后循环）。纠正或服务端放置后，客户端在收到前仍沿旧轨迹上报：最近 4 个纠正点都可作上报段起点，一个往返内不重复发 `DRIFT`。服务端放置走 `scene.Place`（传送、复活、技能位移），不扣预算。非 `LAG` 拒绝进两档窗口：10 秒 3 次发 `security.cheat.signal`（`action=OBSERVE`，同一窗口跨度内只发一次），60 秒 10 次再发一条 `action=DISCONNECT` 并经 `port.Downlink.Disconnect` 断开（码暂用 `RATE_ABUSE_DISCONNECTED`，见合同变更），不封禁。`security.movement.rejected` 字段：`reason`（`BUDGET` 记 `SPEED`，`OUT_OF_BOUNDS` 记 `BLOCKED`）、`from_pos`/`to_pos`（“x,y” 毫米）、`allowed_m`/`actual_m`（三位小数米）、`dt_ms`、`map_id`。折线超 `path_max_points` 整条拒绝、不移动、`Result.Code = PROTOCOL_VIOLATION`，暂不计信号（DEC-2026-129）。`zone.Config.QueueCap` 改读 `world_runtime.zone_queue_cap`，`DefaultQueueCap` 删除。弱网测试按 P1-C06 预测器的发包方式（变向即发、走动中每 tick 重发、收到纠正即对齐）：300 毫秒单程、8% 丢包（重传一个往返，队头阻塞），10 分钟；`-race` 跑 1 个种子，非 race 跑 8 个，另以 100 个种子手工验证均为 0。实测（开发本机，负载均值约 40）：`BenchmarkMoveValidate` 约 0.6 微秒、零分配；接受与拒绝路径零分配有测试

- [x] **P1-A05 路径与阻挡校验、位置纠正**（S；依赖 P1-A02、P1-A04）
  - 依据：`05_technology/01`§8.1“路径”“表现纠正”两行；`02_requirements/09`§9 末段；FR-MOVE-002
  - 测试先行：
    - [x] 沿阻挡多边形边缘贴边走：不误判（SEC-002）
    - [x] 穿角、穿墙：拒绝并回拉，原因记 `BLOCKED`（SEC-002）
    - [x] 终点在地图范围外：拒绝
    - [x] 客户端上报位置与权威位置偏差超过配置阈值：下发位置纠正，不单独记违规
  - 实现：
    - [x] 每段位移先过预算桶，再做线段与阻挡相交检测
    - [x] 位置纠正消息带原因码，供客户端显示与排查
  - 完成标准：SEC-002 对应测试通过。P1-D09 的机器人“非法移动”套件里穿墙、穿角两项在 D09 完成时回归，不阻塞本任务勾选
  - 交付说明：`move.Guard.Check` 多一个地图参数（`move.Terrain`，场景传自己的地图），预算通过后再查线段：上报点出图记 `OUT_OF_BOUNDS`，在阻挡内或从上一个受理的上报点与从权威轨迹最近点出发都碰阻挡记 `BLOCKED`（两个起点任一可达即放行，避免客户端绕过拐角时两次上报的弦切到角被误判），两者都是拒绝、计入违规窗口、回拉；不扣预算。阻挡判定用 `mapdata` 的边表规则（贴边、擦顶点、沿边都算碰，`rules/geom`），与客户端预测同一条规则。意图本身的折线逐段检查沿用 A03（`OUT_OF_BOUNDS`、`BLOCKED`、合法前缀照走）。偏差超 `client_correction_m` 发 `DRIFT`（A04 已实现，不计违规、不发拒绝事件）。纠正消息：`scene.Correction(MoveReport)` 给出 `PositionCorrection`（原因码取上报检查的原因，没有则取意图被拒或部分受理的原因；位置与朝向取权威当前值；`last_accepted_seq`，DEC-2026-120③），没有要纠正的返回空，A07 负责下发。测试：w01 的 `blk_qh_1` 东边外侧 100 毫米贴边走 38 米不误判；过其 (20,100) 顶点的切角记 `BLOCKED`；0.2 米薄墙穿越记 `BLOCKED`；出图记 `OUT_OF_BOUNDS`；四种纠正消息（`JUMP`、`DRIFT` 不发事件、`ACTION_LOCKED`、受理无纠正）。实测（开发本机）：`BenchmarkMoveValidate`（含地图检查）约 0.2–0.6 微秒、零分配

- [x] **P1-A06 可见范围**（M；依赖 P1-A03）
  - 依据：`05_technology/01`§4.1 的 `aoi_enter_radius_m`、`aoi_leave_radius_m`；`02_requirements/09`§3.3；`04_ux/02`§2 末段、§9；FR-AOI-001、NFR-CAP-001
  - 测试先行：
    - [x] 两实体距离从 45 米缩到 39.9 米时产生一次“进入”，再拉到 43.9 米不产生“离开”，拉到 44.1 米产生一次“离开”
    - [x] 在 40 到 44 米之间来回抖动 100 次，进入与离开事件各不超过 1 次
    - [x] 可见集合只由服务端位置决定，与客户端上报的窗口大小、画质无关（协议里没有这类字段）
    - [x] 200 个实体随机走 1000 个 tick，网格法结果与两两暴力比对完全一致
  - 实现：
    - [x] `world/aoi`：均匀网格，进入半径与离开半径分开
    - [x] 每个观察者维护可见集合；进入时发完整外观与状态，离开时发移除
  - 完成标准：测试通过；`BenchmarkAOI200` 200 个移动实体更新一次不超过 2 毫秒（工程初值，P1 首次实测后复核）
  - 交付说明：`world/aoi` 的 `AOI`：格子边长取离开半径，观察者周围 3×3 格即全部候选；判定用整数毫米平方距离，边界含在内（恰在进入半径上即进入，恰在离开半径上仍可见），已可见的目标在离开半径内保留、未可见的要进入半径内才进入；观察者看不见自己。`Update(objs)`（按 ID 有序）重算全部视野，返回本次变化（按观察者、目标 ID 排序，`Enter` 区分进入与离开）；不在 `objs` 里的目标从所有视野离开，消失的观察者直接丢弃视野不发事件；`Visible(id)` 取当前视野。热身后零分配。`world/scene`：`Config.AOI`（半径取 `WORLD-RUNTIME-V1` 的 `aoi_enter_radius_m`/`aoi_leave_radius_m`，加地图尺寸；零值不启用），同步阶段用移动后的权威位置更新，玩家是观察者，怪物与木桩只被看见；`ViewChanges()` 交给 A07 组 `entered`（完整外观与状态）与 `entities_left`，`Visible(e)` 供 A07 快照。`scene.New` 改为返回错误（视野参数非法时）。协议里客户端上行（`Envelope` 100–199 号负载及其内含消息、`HandshakeRequest`）没有窗口、分辨率、画质、视距类字段，有测试锁定。网格与两两暴力比对：200 实体随机走 1000 tick（非 race；`-race` 下 100 tick），事件与视野逐一相同。实测（开发本机，高负载）：`BenchmarkAOI200`（200 个观察者全部移动）约 54–108 微秒、零分配

- [x] **P1-A07 状态同步与下行消息预算**（M；依赖 P1-A06、P1-S01）
  - 依据：`05_technology/01`§4；`05_technology/02`§1.1“世界态”一行；FR-AOI-001、FR-NET-002
  - 测试先行：
    - [x] 进入世界后的第一条下行是完整快照：自身属性、位置、冷却到期时间、可见实体
    - [x] 每个 tick 只广播发生变化的实体；静止实体不产生移动消息
    - [x] 移动广播带服务端 tick，客户端可据此插值
    - [x] 单连接单 tick 下行超过配置上限时，移动更新按距离由近到远截断，战斗与死亡消息不截断
  - 实现：
    - [x] `world/sync`：按观察者汇总本 tick 的移动、进入、离开、战斗事件，合并成一个下行包
    - [x] 下行预算读配置（配置暂无该键，用占位常量，见合同变更与 D 线他方请求）
  - 完成标准：测试通过；200 名角色聚在 40 米内时，单 tick 汇总与编码总耗时不超过 5 毫秒（基准测试；工程初值，P1 首次实测后复核）
  - 交付说明：`world/sync` 的 `Syncer` 由 `scene` 在同步阶段调用（`scene.Config.Downlink` 非空即启用，参数在 `scene.Config.Sync`），帧只经 `port.Downlink.Send` 发出，`Send` 失败只计数（`Dropped()`）。每个玩家（`Entity.Conn` 非空）第一次同步收到 `WorldSnapshot`（`reason=ENTER`，自身属性 31 项、位置朝向、生命灵力与上限、冷却绝对到期时间与总时长、面板版本、当前视野内全部实体的完整外观），该 tick 不再发增量；之后每 tick 至多一帧 `WorldTickUpdate`，没有变化不发。信封 `server_tick` 取 tick 序号，快照与增量同一基准，每连接每 tick 一帧故严格递增（C05 ①②）。移动广播：实体的位置、朝向、状态（运动中 `WALKING`、否则 `IDLE`）、移速（仅运动中）与上次广播不同才发，停步后恰发一次 `IDLE`（C05 ③）；观察者看不见自己，`moves` 不含自己；本 tick 进入视野的实体只发外观（外观里带移动）不重复发移动；视野外瞬移由 A06 的离开事件发 `entities_left`（C05 ④）。战斗与死亡事件经 `scene.Emit(sync.Event)` 进入：看得见主体或本 tick 看着它离开的观察者与主体本人收到，`Private` 只给主体。纠正取本 tick 各移动报告的 `scene.Correction`。预算：单连接单 tick 的 `WorldTickUpdate` 编码字节上限，`entered`、`left`、`events`、`correction` 先算且不截断，剩下的字节按距离由近到远（同距按 ID）装 `moves`，装不下的置 `moves_truncated` 并记在该观察者的待发表里，下一 tick 以当时状态补发（防止远处实体停步后位置永久滞后）；键缺失，用 `sync.PlaceholderBudgetBytes = 2048`（约 75 条移动、20 tick/秒约 40 KB/秒）。同一 tick 的多帧共享同一实体的 `EntityMove`、`EntityAppearance`（每实体每 tick 各建一次），接收方只编码不修改（protobuf 编码并发只读安全）。`scene.Snapshot(e, reason)` 供 A16 进图回包。顺带：DEC-2026-130① 延迟补偿每用一次发 `security.cheat.signal`（`signal_types=LAG_COMP`、`rewind_ms`、`action=OBSERVE`，不计窗口、不断开），A04 弱网测试改为断言“除 `LAG_COMP` 外无信号”；`Makefile` 的 `check-go-norace` 加 `world/aoi`、`world/scene`（A04 弱网 10 分钟 8 种子、A06 网格对照 1000 tick 进 `make check`，D 线同意由 A 线代做）。移动锁定标记（DEC-2026-120①）协议里没有字段，已列给协议任务 b。实测（开发本机 Apple M4 Pro，负载均值 12–17）：`BenchmarkSync200`（200 名玩家在 40 米内全部移动，每观察者 199 个候选，含移动推进与视野更新约 0.1 毫秒，含逐帧 `proto.Marshal`）约 3.7–4.7 毫秒、每帧约 2049 字节、1603 次分配

- [x] **P1-A08 战斗实体与属性聚合接入**（S；依赖 P1-A03）
  - 依据：`02_requirements/05`§2、§3.1、§10；`02_requirements/06`§3、§4、§4.1；`02_requirements/10`§2；FR-CBT-001、FR-MOB-001
  - 测试先行：
    - [x] 节点 1 的剑修裸装：攻击、生命、防御、灵力、移速等于 `rules/attr` 按成长专项拆分公式算出的值（期望值由测试调用公式库得到，不手写）
    - [x] 怪物属性：给定强度节点和层级，生命、防御、攻击、普攻周期由怪物数值模型公式得到
    - [x] 最大生命下降时当前生命保留绝对值并截断（TC-HP-001 的输入）
    - [x] GM 改属性后重新聚合，不用逆运算
  - 实现：
    - [x] 战斗实体组件：当前生命、当前灵力、护盾列表、动作状态、冷却表
    - [x] 属性来源列表与聚合缓存；来源变化时重算（`attr.Aggregate` P0 实测约 36 微秒、10 次分配，不能每 tick 调用）
    - [x] 灵力按 `MP_REGEN` 每秒恢复
  - 完成标准：测试通过；TC-HP-001 在运行时路径上通过；聚合调用次数计数器断言：来源不变时推进 100 个 tick，`attr.Aggregate` 调用 0 次
  - 交付说明：`entity.Entity` 加 `Attrs`（`entity.Attributes`：来源提供者表按 `ProviderKey` 替换、节点锚点、可选基础面板、待重算标记、面板版本、永久层明细 `Panel`）与战斗组件 `Combat`（当前生命、灵力、灵力余数 `MPCarry`、护盾 `[]combat.Shield`、普攻周期 `Interval`、冷却表；动作状态沿用 `Entity.Action`）。改提供者只置待重算；`world/attrs.Aggregator.Refresh` 对待重算的实体 `attr.Collect` 后先聚合永久层（存 `Attrs.Panel`）再聚合战斗层（整体替换 `Entity.Stats`），版本加 1，当前生命、灵力只经 `attr.FollowMax` 跟随新上限（规则 A3）；`Calls()` 计数 `attr.Aggregate` 与 `attr.WithCombatSources` 调用。`scene.Config.Attr` 非空即启用：每 tick 在移动阶段开头重算一次（同 tick 移动即用新移速；效果阶段挂上的来源下一 tick 生效），玩家重算后只给本人发 `AttributesSync`（变化的属性与面板版本）；效果阶段按 `MP_REGEN` 回灵力（活着的实体，按距上一 tick 的毫秒数，`attr.RegenMP` 新增到公式库：万分比×毫秒为单位的余数精确结转，满了丢余数，与时间轴同口径）。提供者：`attrs.Realm`（`realm.NakedSources` 裸装加基础暴击、暴击倍率、灵力恢复 150，即 `attrs.Base`，`attrs.BaseFrom` 从 `crit.base_rate`、`crit.damage_multiplier` 与 `resource_rules.base_regen_bps_ref` 读，与 `sim` 的 `bodyKit.Naked` 同值）、`attrs.GM`（GM 改属性，键 `effect/gm`，清除即 `Drop`）。怪物：`attrs.Monster` 由 `matrix.MonsterPanel`（10§2）给出生命、防御、攻击上下限与普攻周期，作为实体的基础面板（`SetBase`），之后的战斗来源经 `attr.WithCombatSources` 叠加；怪物移速不在模型里，由 A13 按模板给。`attrs.Fill` 供新生实体满血满灵力。测试：剑修（`qmj`）节点 1 战斗层 7 项等于测试里 `attr.Aggregate(NakedSources+基础)` 的结果，且生命、防御、灵力、移速等于裸装来源原值；怪物 `NORMAL_MELEE`、`ELITE` 节点 3 等于 `MonsterPanel`；TC-HP-001（40000→30000→40000，当前 35000 → 30000 → 30000）；GM 加防御后清除，面板逐项回到原值、版本 3；场景内来源不变 100 tick 聚合 0 次，GM 改动当 tick 重算并发 `AttributesSync`；场景内 10 秒回灵力 13（90×1.5%×10 向下取整），死亡不回

- [x] **P1-A09 技能施放状态机**（M；依赖 P1-A08、P1-S02）
  - 依据：`02_requirements/04`§2.2、§11；`02_requirements/05`§7.0、§10.4；`06_data/04`§5.3；`05_technology/01`§8.2“普攻/技能提交”一行；FR-CBT-001、FR-CBT-002
  - 测试先行：
    - [x] 状态迁移：空闲、前摇、提交、后摇、空闲；每一步的时刻等于技能合同的 `windup_ms`、`commit_at_ms`、`recovery_ms`
    - [x] 资源不足、冷却中、超距、目标非法、动作锁定中：拒绝并返回各自的错误码，不扣资源
    - [x] 冷却在提交时记录结束时刻；最终冷却与普攻间隔不低于底线（TC-CAP-003、TC-CAP-004 的输入）
    - [x] 前摇期间取消：按技能的取消规则处理；提交后不能取消
    - [x] 可打断技能在前摇期间收到足够强度的打断事件：不结算效果，按默认规则扣一半灵力并进入一半冷却；同一施法只接受第一个打断
    - [x] 前摇不足 0.6 秒的技能默认不可打断；断岳、青冥剑阵默认可打断
    - [x] 同一实体同一时刻只有一个主动技能在施放
    - [x] 未解锁的技能（按 `unlock_node`）被拒绝；调试解锁开关打开后放行，但只对带 GM 权限的会话与试验场实例放行：普通会话、正式构建配置下开关打开也被拒绝
    - [x] 调试解锁后装配规则照常校验：第 4 个主动槽、超过 2 个当前功法专属主动、终式在非对应功法下装配都被拒绝（04§2.2，DEC-2026-106①）
    - [x] 解锁状态不写入角色持久数据（保存再加载角色后仍按节点解锁）；GM 会话结束后解锁立即失效，后续施放被拒绝
    - [x] 带解锁状态产生的战斗记录与资产带测试标记（DEC-2026-106①）
  - 实现：
    - [x] `world/combat/cast`：数据驱动的施放状态机，玩家与怪物共用
    - [x] 与 P0 时间轴仿真内核共用技能合同的解释代码：合同校验与冷却用 `rules/skill`（`ValidateContract`、`CooldownEnd`、`FinalCooldown`、`BasicInterval`），功法机制读 `timeline.Mechanics`（由 `gamedata/bind.Timeline` 从正式配置生成）；需要从 `timeline` 内部提出可复用的函数时在本线内重构，不复制
    - [x] 发 `combat.skill.cast_submitted`、`combat.skill.resolved`（带 `interrupt_reason`）
  - 完成标准：测试通过；用同一技能配置跑运行时和 P0 仿真内核（`timeline.Run`），60 秒木桩的事件时刻序列一致
  - 交付说明：`world/combat/cast`：`Book`（`NewBook(src, bundle, bind.Timeline 的 kit)`）的技能合同直接取 `TimelineKit` 的 `ManualKit.Skills`（与时间轴内核同一份解释，普攻冷却即门派基础普攻间隔），其余行（怪物、神通）经 `kit.Contract`；功法机制 `Mechanics(manual, node)` 即 `kit.MechanicsAt`；技能显示数据 `SkillDisplay` 名称、图标、`movement_rule` 取技能行，距离、形状、尺寸、耗费、冷却取合同。`Machine` 玩家与怪物共用：`Submit` 依次校验存活、`cast_seq`（不新于已受理的回 `PROTOCOL_VIOLATION`）、技能存在（`SKILL_UNKNOWN`）、本门派且已解锁（`SKILL_NOT_UNLOCKED`）、已装配（`SKILL_NOT_EQUIPPED`，普攻不占槽）、无施法且非动作锁定（`SKILL_ACTION_LOCKED`）、冷却（普攻按 `BasicReady`）、灵力（`SKILL_INSUFFICIENT_RESOURCE`）、`Mechanics` 的 `Require` 资源（`SKILL_CONDITION_UNMET`，层数经 `World.Stacks`，A11 前恒为 0）、目标（指向类要存活的他人，`SKILL_INVALID_TARGET`）与距离（中心距 ≤ `range_m`，含边界；落点类量落点，`SKILL_OUT_OF_RANGE`；`range_m` 为 null 即 0 时不校验，见 ISS-163），拒绝不改任何状态；受理即 `skill.StartCast`，普攻按 `skill.BasicInterval` 记下次可用；`Step` 用 `skill.StepCast`，过提交点扣灵力、`skill.CooldownEnd` 记绝对到期；`Cancel` 按 `cancel_rule`（`DEFAULT`/`BEFORE_COMMIT` 前摇可取消，`NONE` 不可，提交后与其他序号回 `SKILL_NOT_CANCELLABLE`，ISS-163）；`Interrupt` 走 `combat.Interrupt`（`Mechanics.Interrupts` 覆盖默认比例），成功即结束施法、扣一半灵力、进入一半冷却，施法已结束故迟到的打断不再扣；`Abort` 用于死亡与离图。前摇加后摇为 0 的瞬发不置 `ActionCasting`（不打断移动），其余施法期间（前摇与后摇）锁定移动。可否打断取技能行 `interruptible`，测试核对剑修 8 技能与 `combat.DefaultInterruptible` 一致（断岳、青冥剑阵为真）。调试解锁（DEC-2026-106①）：`entity.Loadout.Debug` 只在会话内存，`Persistent()` 去掉它；只在 `Config.DebugUnlock`（正式构建关）且会话有 GM 权限（`Entity.GMSession`）或在试验场实例（`scene.Config.TestRange`）时生效；`Equip` 在调试解锁下照常调 `skill.ValidateBar`（槽位按最高槽位节点、解锁按调试范围放开，第 4 槽、他功法终式仍拒），`SwitchManual` 只改会话内功法，`CloseDebug`/`scene.EndGMSession` 立即回到持久的功法与技能栏；带调试解锁或在试验场的施法 `Casting.TestMarked`，埋点 `TestMarked`。`world/scene`：`SkillSubmit`/`SkillCancel` 命令进施放机，拒绝回带原 `request_id` 的 `ErrorReply`；施法开始给本人发带 `cast_seq` 的 `CastStarted`、给可见者发 `cast_seq=0` 的一份（`sync.Event.Others`），结束同样发 `SkillResolved`，提交时给本人发 `CooldownSync`；埋点 `combat.skill.cast_submitted`（`skill_id`、`cast_seq`、`resource_before`、`target_type`）与 `combat.skill.resolved`（`hit_count` 由 A10 填、`effective`、`interrupt_reason`）；技能时间轴阶段按实体顺序推进施法，非存活中止；灵力恢复改在每个 tick 开头（命令之前）结算，与时间轴内核先回灵后选技能同序。协议任务 b 的填值：`SelfState.skills`、`equipped_skill_ids`、`basic_attack_skill_id`、`unlocked_skill_ids`、`manual_id`、`realm_node`（取 `Entity.SkillView`，由场景在装配变化时重建）、`SelfState.casting`、`EntityAppearance.casting`（`windup_remaining_ms` 按观察时刻）、`SelfState.move_locks` 与 `WorldEvent.move_lock_sync`（施法、非存活、硬控三种原因，原因集合变化的 tick 只发本人）、`EntityAppearance.rank`（`Profile.Rank` 取 `monster_templates.rank`，玩家与木桩不填）、`PositionCorrection.server_tick`；新增 `WorldEvent.self_skills_changed = 12`（`SelfSkillsChanged`：`skills` 1、`equipped_skill_ids` 2、`basic_attack_skill_id` 3、`unlocked_skill_ids` 4、`manual_id` 5，`published.txt` 只追加），`scene.UnlockSkills`、`Equip`、`SwitchManual`、`SetNode`、`EndGMSession` 改变视图时发。与时间轴一致：节点 3 剑修按 `qmj_a1`、`qmj_a2`、`qmj_a3` 优先、其间普攻，60 秒木桩（末段灵力受限），运行时与 `timeline.Run` 的施法与提交时刻逐条相同（190 条）。`world.Service` 的 GM 接口（`UnlockSkills`、`SwitchManual`）仍是空实现，调度到地图循环随 P1-A16/D07 接 `scene` 的同名方法

- [x] **P1-A10 命中几何、目标合法性与预警**（M；依赖 P1-A09、P1-A02）
  - 依据：`02_requirements/04`§4.2；`02_requirements/05`§4.4 的前两步；`02_requirements/09`§3.1 末段、§3.3；`04_ux/02`§9；FR-CBT-001、FR-CBT-003
  - 测试先行：
    - [x] 单体、扇形、圆形、矩形四种形状：边界内、边界上、边界外各一例
    - [x] 目标上限：扇形内有 8 个目标而上限为 5 时只命中 5 个，选择顺序固定（按距离再按实体 ID）
    - [x] 命中在提交时刻按当时的权威位置判定；前摇期间走出范围的目标不被命中
    - [x] 施法开始消息里的预警形状、朝向、尺寸与提交时用于判定的形状完全相同
    - [x] 安全区内的玩家不能向外提交技能；攻击、持续区域进入安全区即失效
    - [x] 玩家对玩家：P1 固定判为不可攻击
  - 实现：
    - [x] 形状判定的纯函数放 `rules/combat`（平面米制坐标），`world/combat/hit` 与时间轴内核（P1-A21）调用同一份，不各写一份
    - [x] 施法开始时向可见者广播预警（形状、前摇剩余时间），带根事件 ID
    - [x] 发 `combat.counter.performed` 的服务端部分：目标在预警窗口内离开范围记一次有效躲避
  - 完成标准：测试通过；`BenchmarkHitFan5` 单次不超过 3 微秒（工程初值，P1 首次实测后复核）
  - 交付说明：形状判定在 `rules/combat.Shape.Contains`（单体、圆形、扇形、矩形；平面整数毫米坐标，与协议同单位；朝向千分之一度、0 为 +x、逆时针；边界算在内；单体 `Radius` 为 0 即配置未给距离时不限，ISS-163；扇形角度用一次 `math.Atan2` 取整到千分之一度后整数比较，矩形用长度 2^14 的整数朝向向量做点积叉积，尺寸上限 100 米），P1-A21 的时间轴内核调同一函数。`world/combat/hit`：`Hostile`（05§4.4 第一步：玩家打怪物与木桩、怪物打玩家，玩家对玩家 P1 固定不可攻击，怪物不打怪物，不打自己与非存活）；`Warning` 在施法开始时按合同与施放者位置、朝向、目标或落点定下 `WarningShape`（单体半径取 `range_m` 并带目标 ID，圆形以落点、目标或自身为心，扇形、矩形以施放者为顶点，`cue_id` 取 `telegraph_asset`；`shape: NONE` 没有预警）；`ShapeOf` 把预警转回 `rules/combat.Shape`，提交时就用这个形状判定，与广播的预警逐字段相同；`Select` 按距离再按实体 ID 选，取 `max_targets` 个（单体 1 个，0 为不限），复用缓冲零分配。施放机：`CastStarted.warning` 即 `Casting.Warning`；前摇大于 0 的施法开始时记下预警内的合法目标，提交时按当时权威位置重判，命中写进 `Casting.Hits`（`SkillResolved.hit_entity_ids` 与埋点 `hit_count`），开始时在预警内、提交时已离开且仍存活的目标各发一条 `combat.counter.performed`（`telegraph_root_id`、`counter_type=DODGE`、`success=true`、`entity_id`）；安全区（`World.InSafeZone`，场景从地图的 `InSafeZone` 取，边界算区内）内的施放者提交有命中区域或指向目标的技能回 `SKILL_IN_SAFE_ZONE`，指向安全区内的目标回 `SKILL_INVALID_TARGET`，站在安全区内的目标提交时不被命中；持续区域进入安全区失效随 P1-A17 的地面区域实现。实测（开发本机，负载均值约 40）：`BenchmarkHitFan5`（10 个候选、扇形内 8 个取 5 个）约 0.17 微秒、零分配

- [x] **P1-A11 伤害结算接入公式库**（M；依赖 P1-A10）
  - 依据：`02_requirements/05`§3.2、§3.3、§4、§5；`06_data/03`§4；FR-CBT-001
  - 测试先行：
    - [x] 玩家战斗状态标签：按 `02_requirements/05`§2.2 的条件进入；连续 5 秒无事件脱战，与玩家交战过的为 10 秒，时长读配置（DEC-2026-054）
    - [x] 用 TC-DMG-001 的输入在运行时结算一次普通命中和一次暴击命中，得到 106 与 159
    - [x] 用 TC-PEN-001、TC-CRIT-001 的输入结算，结果与公式库逐项相同
    - [x] 结算顺序与 `combat_rules.step_order` 一致；运行时不出现公式库以外的乘区
    - [x] 战斗随机只用 `RNG_COMBAT`，种子由战斗事件 ID、命中序号、用途标签派生；同一事件重放结果相同
    - [x] 护盾先于生命扣除；生命伤害为非负整数、向下取整
    - [x] 客户端提交里出现伤害数值字段时协议解析即失败（协议里根本没有这个字段）
  - 实现：
    - [x] 战斗状态标签的维护与查询接口，供回血、换装、换线、切磋等规则使用
    - [x] `world/combat/resolve`：组装公式库的输入，调用，写回生命与护盾
    - [x] 发 `combat.damage.applied`（公式版本、原始值、减免、护盾吸收、生命伤害、是否暴击）与 `combat.session.started`、`combat.session.ended`
    - [x] 逐次伤害明细的调试输出口（给 P1-D07）
  - 完成标准：测试通过；`world/combat/resolve` 的 `BenchmarkResolveHit` 单次不超过 5 微秒（公式部分 `rules/combat.BenchmarkResolveHit` P0 实测约 0.27 微秒、零分配）；内存分配不超过 1 次，即战斗随机流派生的那一次（`platform/rng.BenchmarkCombatDeriveAndDraw` P0 实测 1 次、112 字节；要做到零分配须改 `platform/rng`，走合同变更）
  - 交付说明：`world/combat/resolve`：`Resolver.Resolve(Input)` 从攻防双方的 `Stats`（有条件来源时先 `attr.ApplyConditions`，P1 面板没有）、目标的节点锚点 `K`、技能合同的 `coefficient_fp`、`flat_value`、`damage_type`、`blockable` 组装 `combat.ResolveHit` 的输入（可暴击恒为真，与时间轴内核同），再 `combat.ApplyDamageInto`（新增于 `rules/combat`：`ApplyDamage` 的带缓冲版本，结果与之逐字段相同，`ApplyDamage` 改为调用它）护盾按最早到期先扣、再扣生命，写回目标的 `Combat.HP` 与 `Combat.Shields`；运行时没有公式库以外的乘区。`Detail` 是一次结算的全部明细（`HitResult` 攻击采样到格挡、`DamageApplied` 转移到死亡的逐步值、三条随机记录、双方面板版本、公式版本、配置哈希、结算后生命与护盾总量），步骤与随机记录在结算器的复用缓冲里，`Clone` 留存。随机：`EventID` 取施法根事件 ID，`HitSeq` 取该施法命中序（从 1 起，按 A10 的选取顺序），经 `contract.Streams` 派生 `RNG_COMBAT`（`atk`、`crit`、`block`）。`world/combat/session`：玩家战斗状态（05§2.2，DEC-2026-054），`RulesFrom` 读 `combat_rules.out_of_combat_ms`（5000、10000 毫秒），`Engage` 进入或延长，期间与玩家交战过的窗口改为 10 秒，`Expire` 在“最后事件 + 窗口”时刻起脱战（半开区间，同 `combat.Expired`），`In` 供回血、换装、换线、切磋查询；状态存 `entity.Combat.State`（`entity.CombatState`）。`world/scene`：`Config.Resolver`、`Session`、`CombatScene`（非玩家对玩家的场景行，空为 PVE；两名玩家之间为 PVP）、`DamageLog`（逐次明细调试输出口，给 P1-D07）；技能时间轴阶段过提交点即按命中顺序结算，每次发 `DamageDealt`（`Subject` 为目标，目标与可见者收到；`event_id` 场景内递增，`root_event_id` 为施法根事件）、埋点 `combat.damage.applied`（已登记的字段：`formula_version`、`raw`、`mitigated`、`shielded`、`hp_damage`、`critical`、`skill_id`、`source_entity`、`target_entity`、`map_id`）；指向敌对目标的施放受理时施放者进入战斗，每次命中双方（玩家）进入战斗，新会话发 `combat.session.started`（`combat_id`、`scene_type`），效果阶段到期发 `combat.session.ended`（`combat_id`、`duration_ms`、`end_reason=OUT_OF_COMBAT`）；`Scene.InCombat` 查询，`SettleErrors` 计数被公式库拒绝的结算（如目标没有节点锚点）。生命归零只置 `Lethal`，死亡判定归 P1-A15。测试：TC-DMG-001 在运行时普通 106、暴击 159（真实随机流，取首个不暴击与暴击的事件 ID），TC-PEN-001（有效防御 350）、TC-CRIT-001（300 个事件，暴击 170、普通 106）与 `combat.ResolveHit`+`ApplyDamage` 逐项相同；记录的步骤等于配置 `step_order` 的第 3 至 16 步（合法性、几何由 A10 的选取完成，P1 无派生）；随机记录的流为 `RNG_COMBAT`、事件 ID、命中序与三个用途标签，同一事件重放逐字段相同；护盾先扣（护盾 50 + 生命 56）、生命不为负；上行消息（技能、移动、复活、进图、握手、心跳）递归没有伤害、生命、暴击、治疗、护盾字段，带 `damage` 的 `SkillSubmit` JSON 解析失败；场景内普攻提交后木桩生命恰好减少公式库给出的值。分配：结算器自身零分配（不分配的随机流下 `AllocsPerRun` 为 0），用 `contract.PlatformStreams` 时每次 3 次分配，恰为攻击、暴击、格挡三条流的派生各 1 次（`platform/rng` 派生把流放在堆上），测试按“分配数 = 派生数 = 3”断言；任务原文“不超过 1 次”按一次命中只派生一条流估算，与公式库每次命中派生三条不符，见合同变更（降到 0 需要 `platform/rng` 增加不分配的派生入口）。实测（开发本机）：`BenchmarkResolveHit` 约 0.6 微秒、336 字节、3 次分配

- [x] **P1-A13 怪物实例与刷新池**（M；依赖 P1-A08、P1-D04）
  - 依据：`02_requirements/10`§2、§7；`02_requirements/09`§6；`03_content/10`§5.1；`06_data/04`§8.2 的 `spawn_groups`；FR-MOB-001、FR-SPAWN-001
  - 测试先行：
    - [x] 刷新池启动后补到存活上限，不超过
    - [x] 怪物死亡后在刷新窗口内（用固定种子）重新生成，时刻落在窗口上下限之间
    - [x] 出生点从池内合法空点里选：不与玩家、其他怪重叠，不在安全区边界规定距离内
    - [x] 池预算耗尽后延后刷新，不超发；预算不随在场人数变化
    - [x] 同一池不出现两只怪叠在同一点
  - 实现：
    - [x] `world/spawn`：按 `spawn_groups` 建池，记录存活数、下次刷新时刻、本小时已用预算
    - [x] 怪物模板实例化：属性走 P1-A08
    - [x] 木桩实体（不动、不反击、生命可设），供 GM 试验场使用
  - 完成标准：测试通过；三条普通带同时运行 1 小时（假时钟）无超发、无泄漏实体
  - 交付说明：`world/spawn`：`PoolsFrom(src, mapID, map)` 读 `spawn_groups` 中该图的行（`monster_pool`、`points` 经地图源刷新圆、`alive_limit`、`return_radius_m`、`respawn_window_ref`、`budget.cap_ref`；预算只接受 `DEFER`、`PER_HOUR_PER_LINE`、不随人数缩放），`TemplatesFrom(rows)` 读 `monster_templates`（`rank`、`node_lo`、`move_speed_mm_s`、`display_name_key`；行集合由调用方给，见合同变更：m101–m103 仍是 draft）。`Spawner.Step(now, 实体表)`：首步把每个池补到存活上限；池内怪物死亡（`Alive` 为假或已不在表中）即从表中移除并按 `RNG_GEN` 在 `[下限, 上限]` 均匀取刷新延迟；到期的刷新在本时钟小时预算内生成，预算用尽延到下一小时整点（DEFER），在场人数不影响；始终“存活 + 待刷新 = 存活上限”。出生点在池的刷新圆内随机取（`RNG_GEN`，每个池按生成事件计数派生，地图实例 `Seed` 区分），要求可站立、离安全区不小于 `SafeMargin`（新增 `mapdata.Map.NearSafeZone`，圆与多边形精确距离）、与任何存活实体相距不小于 `Clearance`，取不到本步不刷、下步再试。`Factory.Monster`：节点取 `node_lo` 的锚点，`attrs.Monster` 按模板 `rank` 给模型面板（作基础面板并设为 `Stats`、满血），`MOVE_SPEED` 取模板 `move_speed_mm_s`（他方请求“怪物移速按模板设置”），`Profile.Rank` 取模板 `rank`、`Profile.Name` 取文案键（他方请求“生成怪物时从模板填 Profile.Rank”），`Combat.Interval` 取模型普攻周期，`entity.Home`（池、出生点、回位半径）给 P1-A14；`Factory.Dummy`：木桩不动（移速 0）、不反击（无技能与 AI）、生命可设、带节点锚点，供 P1-A19。`world/scene`：`Config.Spawner` 在死亡阶段调用。测试：首步补到 12 只、之后不超；固定种子下 20 次死亡的重生时刻都在死亡后 8–12 秒（按 tick 取整），延迟各不相同；出生点在圆内、可站立、不在安全区 5 米内、不与玩家和其他怪重叠（同池无两只同点）；预算 5、上限 3、每只生成即击杀，每小时恰 5 只、余下延到下一小时，60 名玩家在场结果相同；w01 三个普通带的池参数与正式配置一致，m101 的层级、移速、面板与模型一致；w01 三条普通带同跑 1 小时（假时钟，每秒击杀一只，非 race 步骤；race 下跑 2 分钟）每 tick 校验无超上限、无超预算、实体表只含存活的池内怪物、累计生成数与击杀数相符

- [x] **P1-A14 怪物行为：仇恨、追击、技能与回位**（M；依赖 P1-A13、P1-A11）
  - 依据：`02_requirements/10`§4 的 N01、N02 两行与仇恨段落；FR-MOB-002、FR-CBT-003
  - 测试先行：
    - [x] 玩家进入仇恨半径：怪物进入战斗并追击；半径外不理会
    - [x] 仇恨值按“有效生命伤害”累加，每秒衰减，当前目标有迟滞保护：新目标仇恨超过当前目标规定比例才换目标
    - [x] N01：到 2 米内出手，前摇与后摇等于配置；目标前摇期间走出范围则落空
    - [x] N02：6 米出手，弹道按弹速飞行，被阻挡多边形挡住时不命中；幼蛇的毒按配置跳数结算
    - [x] 超出追击距离或离开合法战区达到规定时间：脱战回位，回满生命，回位途中免伤，仇恨清空
    - [x] 寻路失败或卡住超过规定时间：直接回位（异常恢复），不原地抖动
    - [x] 目标死亡或离开地图：换下一个仇恨目标；没有目标则回位
  - 实现：
    - [x] `world/ai`：状态机（待机、追击、施放、回位）；每 tick 的决策预算有上限，分帧处理
    - [x] 怪物技能走 P1-A09 的同一施放状态机
    - [x] 有效首攻归属的记录（P2 掉落用；P1 只记录不使用）
  - 完成标准：测试通过；60 只怪同时追击时 AI 部分单 tick 不超过 2 毫秒（基准测试；工程初值，P1 首次实测后复核）
  - 交付说明：`world/ai`：`Brain.Step(host, now)` 在 AI 阶段按实体顺序轮转决策，每 tick 至多 `Rules.Budget` 只（其余沿用当前移动，下一 tick 接着），状态存 `entity.Mob`（待机 `MobIdle`、追击与施放 `MobChase`、回位 `MobReturn`）；`Brain.Hit` 由场景在每次结算后调用。待机时把仇恨半径（模板 `aggro_m`）内存活、不在安全区的玩家加入仇恨表（仇恨 0，玩家进入战斗）；仇恨按 `rules/combat.ThreatOfDamage`（有效生命伤害，护盾吸收不计，千分之一点为单位）累加，`DecayThreat` 每 1 秒衰减 2%，`TakesOver` 迟滞 10%（新目标超过当前目标 110% 才换）；首个造成有效伤害的玩家记 `Mob.FirstHit`（P2 掉落用，回位清空）。仇恨表剔除离图、死亡、进安全区、离出生点超过追击距离（模板 `leash_m`）的玩家，空了即回位；离开合法战区（池的 `return_radius_m` 圆）满 3 秒回位。进入施放距离（技能 `range_m`）即停步并经 `ai.Host.Cast` 交 P1-A09 同一施放机（`cast.Machine.Submit`），怪物出手间隔取模型的普攻周期（施放机对怪物按 `Combat.Interval` 设 `BasicReady`，怪物技能 `cooldown_ms` 为 0，ISS-148）；否则按 `Pather`（`*nav.Finder`，空为直线）每 0.5 秒重算路径追击。回位：取消施法、清仇恨、回满生命、清护盾与持续伤害，走回出生点，途中结算跳过（不扣血、不加仇恨）；寻路失败或卡住满规定时间直接放回出生点（异常恢复，`scene.Place`），不原地抖动。弹道（`collision: PROJECTILE`）：提交点命中的目标改为发射，飞行时间 = 距离 ÷ `projectile_speed_mm_per_s`（向上取整），发射时或落地时连线被阻挡则不命中；技能 `apply_effect_ids` 里带状态和跳间隔的伤害效果（幼蛇毒 `n02_venom_dot`）在命中后挂到目标（`combat.NewDot`，同源 `RefreshDot`），效果阶段按 `TicksUntil` 逐跳经新增的 `resolve.Resolver.Tick`（`combat.DotTick` + `ApplyDamageInto`）结算，随机种子为根事件、命中序 << 16 + 跳序。`spawn.Template` 加 `Aggro`、`Leash`、`Skill`（`skill_ids` 第一个），`Factory.Monster` 填 `entity.Mob`。数值：仇恨衰减、迟滞与 3 秒出自 10§4，但配置里没有对应键，与卡住时长、重算路径间隔、决策预算一起先放占位 `ai.DefaultRules`，已在 D 线登记参数键（见合同变更）。测试：仇恨半径内外、仇恨累加与衰减与迟滞、N01 2 米出手与 350/350 毫秒与 1.6 秒间隔与前摇走出落空、N02 5 米出手 500 毫秒后落地与毒 3 跳与墙后不中、超出追击距离回位回满且途中免伤、出合法战区 3 秒回位、无路径与卡住 3 秒直接回位不移动、目标离图换目标与无目标回位、三种怪模板的行为字段、决策预算轮转。实测（开发本机）：`ai.BenchmarkChase60` 约 2.9 微秒/tick、零分配
  - 跟进（总指挥 2026-12-01 真服反馈，ISS-173）：追击分散站位。射程内的怪物若与同目标的另一只追击怪相距小于最小间距（两个 `body_radius_monster_m`），就认领目标周围环上的一个站位槽（`ai.Spread`：槽数 `world_runtime.mob_spread_slots` 8、环半径 `mob_spread_ring_bps` 8000，取技能射程的比例，所以站槽必在射程内）并走过去再出手；槽取“可站立且与目标之间无墙、最朝向自己所处方位的空槽”，并列取编号小的，认领后在目标不变时保持，无随机；全无可站立槽或走不到时原地出手。不拥挤的怪（含单只）行为与此前相同，出手节奏与伤害未动。参数为占位，已登记 ISS-173。测试（`world/ai/spread_test.go`）：5 只叠在一起的怪稳定后两两间距不小于最小间距、全在射程内且都能出手；单只与关闭分散逐 tick 一致；射程环上有障碍时改取相邻可站立槽；同输入同结果。基准：`BenchmarkChase60` 不变（约 8–12 微秒，开发本机负载波动），新增 `BenchmarkSpreadCrowd60`（6 名玩家各被 10 只怪围住）约 11–15 微秒/tick、零分配
  - 跟进（试玩反馈，ISS-169/ISS-180）：青丘狐灵贴身 0.3 米、与角色重叠。怪物出手和占槽不再贴进双方体型半径之和（`ai.Rules.Contact` = `body_radius_m` + `body_radius_monster_m`，占位 1 米）：站位环半径取射程 80% 与半径之和（多留 10 毫米防取整）较大者；玩家走进怪物身体时怪物不后退（总指挥否决：会让玩家贴身免伤），射程内照常原地出手，下限只约束怪物自己走近的停步点与环位；射程短于半径之和时不设下限（施放按中心距离判射程，退出去就打不到）。射程、伤害与怪物间最小间距不变。基准 `BenchmarkChase60`、`BenchmarkSpreadCrowd60` 与改前同量级（本机噪声内，零分配）。
  - 跟进（P1-C14 e2e 第 12 步，ISS-179）：回位一开始即停掉追击路径、掉头回家（此前走完原追击路径才折返，回位头一两秒仍在远离出生点）；结算入口 `strike`、持续伤害跳 `dotTick`、效果施加 `applyEffect` 对回位中的怪一律不落（免伤、无仇恨、不进战斗）。测试（`world/scene/ai_test.go`）：`TestMobReturnHeadsHomeAtOnce`、`TestMobReturnIgnoresDamageOverTime`、`TestMobReturnEndsAtHomeThenFightsAgain`、`TestMobReturnWalkTakesNoDamage`
  - 跟进（试玩反馈，开发机 a3ae9dbe：狐灵离角色 0.7 米）：根因在分散站位的“走向槽位”这一段——停步点与环位都守住了半径之和，但走向环另一侧槽位时按直线走，直线横穿目标身体（8 只围一人时最近到 0.05 米；槽在身后 135° 时约 0.66 米，与实测相符）。修法（`ai.Brain.via`）：去槽位的直线若进入半径之和以内，就沿站位环一格一格绕过去（每一步走到朝向槽位方向的相邻环位，45° 弦离目标中心不少于环半径 × cos 22.5°），到相邻格再直走；无下限（`Contact` 为 0 或射程短于半径之和）与相邻环位不可站立时照旧直走。单只怪与玩家走开时的停步点本来就守住下限（场景测试实测 1.86–1.90 米），玩家自己走进怪物仍按总指挥裁决不后退。先失败的断言：`world/ai/trialplay_test.go` `TestSpreadWalkToSlotKeepsBodiesApartTrialPlay` “8 chasers: a monster came within 2536 mm² of the player, floor 1000 mm”；守护：`world/scene/trialplay_test.go` 单只怪追静止玩家、玩家三个方向走开再停（全程不小于 1 米）。基准：`BenchmarkChase60` 约 10.5 微秒、`BenchmarkSpreadCrowd60` 约 7.4 微秒/tick，零分配
  - 跟进（试玩反馈，开发机 a3ae9dbe：WASD 走动被怪打出现 5.4 米 DRIFT 拉回）：服务端不推开玩家——怪物站位与停步只改怪物自己的目标点，玩家权威位置只经移动意图、复活、GM 传送与玩家自己的位移技能改变；怪物普攻（n01、n02）无位移、无控制、不加移动锁。复现测试均为绿（服务端复现不出，不改代码）：`world/scene/drift_trialplay_test.go`（玩家走方块 10 秒被咬不少于 3 次，零纠正，权威轨迹与按意图推进的预测相差不超过一个 tick 的移动量且不增长）、`world/trialplay_test.go`（正式装配 w01 + 狐灵 m101，含先持续普攻再走开、每 200 毫秒重发方向、上行 100–200 毫秒：零纠正、零移动锁）。客户端侧嫌疑与要的日志已登记 C.md 他方请求

- [x] **P1-A15 死亡与基础复活**（S；依赖 P1-A11）
  - 依据：`02_requirements/09`§7 第 4 条；`02_requirements/12`§10 第一句；`05_technology/02`§11 的状态名；FR-CBT-001
  - 测试先行：
    - [x] 生命归零：角色进入死亡状态，之后的伤害、治疗、移动、技能全部拒绝
    - [x] 同一 tick 两次致死伤害只产生一次死亡事件
    - [x] 复活请求：角色出现在所在地图最近的复活点，生命与灵力按 `respawn_rules` 恢复
    - [x] 没死的角色发复活请求被拒
    - [x] 怪物死亡：从可见者视野移除，通知刷新池
  - 实现：
    - [x] 角色生死状态用技术合同的状态名（`ALIVE`、`RESPAWNABLE` 等），P1 不做死亡事务与损失，状态只在内存
    - [x] 文件头注释写明：死亡事务、损失结算、复活保护在 P4 实现
  - 完成标准：测试通过；试玩清单第 14 步可完成
  - 交付说明：`world/death`：状态名照 `05_technology/02`§11（`entity.LifeState`：`ALIVE`、`DYING_LOCKED`、`DEATH_COMPUTED`、`DEATH_COMMITTED`、`RESPAWNABLE` 及提交失败分支三态），`Legal` 是合同的迁移表；`Lock` 在结算把生命打到 0 时（`scene.damaged` 之后，A11 只置 `Lethal`）把实体置 `DYING_LOCKED`、`Alive` 假，此后同 tick 的命中选取（`hit.Hostile`）、结算（`settle`、弹道落地、持续伤害跳）、移动（`move.Dead`）、施法（`WORLD_ENTITY_DEAD`）全部拒绝，第二次致死不再锁、不再出死亡事件；死亡阶段 `Settle` 走 `DEATH_COMPUTED`→`DEATH_COMMITTED`（P1 无事务），玩家再到 `RESPAWNABLE`（P1 无复活等待，`respawnable_at` = 死亡时刻），中止施法、清护盾与持续伤害，发 `EntityDied`（本人那份带 `respawn_point_name_key`，可见者那份为空；怪物 `DEATH_COMMITTED`）；`RulesFrom` 读 `pk/respawn_rules` 的 `respawn_default`（`NEAREST_ACTIVE_CAMP`、`restore_bps_ref` 5000），保护字段照录不读。复活：`RespawnRequest` 存活回 `RESPAWN_NOT_DEAD`、未到可复活回 `RESPAWN_NOT_READY`；到所在地图离死亡位置最近的复活点（`mapdata.Spot`，同距取源顺序第一个），生命与灵力按 `attr.RestoreShare`（新增于 `rules/attr`：上限 × bps ÷ 10000 向下取整，至少 1）恢复，`scene.Place` 不扣位移预算，`RespawnResult` 只发本人（带原 `request_id`，`server_tick` 取本 tick），仍看得见的可见者收 `EntityRespawned`（`wsync.Event.SeenOnly`：本 tick 看着它离开的不收），复活点在视野外的可见者收 `entities_left`（C05 ④⑤）。复活点名称键：`mapdata.Spot.NameKey` 读烘焙产物 `respawn_points[].name_key`，D 线未加字段前为空，客户端回退“就近复活点”。`SelfState` 非存活时填 `life_state`、`respawnable_at_unix_ms`、`respawn_point_name_key`；`wsync.LifeOf` 按状态机映射 `LifeState`。怪物：尸体不保留，死亡阶段由场景从实体表移除（刷新器随后按“已不在表中”安排重生），`EntityLeft.reason` 为 `LEAVE_REASON_DIED`（`wsync.Tick.Gone`）。`world/death` 文件头写明死亡事务、损失结算、复活保护在 P4。测试：致死后 `RESPAWNABLE`、本人与可见者两份 `EntityDied`、快照自身状态、之后移动与施法被拒、不再是合法目标；同 tick 两次致死只一次死亡；复活到最近复活点、生命 50%、灵力 50%、只发本人、可见者收 `EntityRespawned`，复活点在视野外时可见者只收离开；存活请求复活被拒；怪物死亡后离开实体表、可见者收 `EntityDied` 与原因为 `DIED` 的离开；状态迁移表、配置读取（5000）、`RestoreShare` 取整
  - 跟进（试玩反馈，开发机 a3ae9dbe：复活后血条很久不涨）：根因是设计没有生命自然回复（05§2.1 只有 `MP_REGEN`，无 `HP_REGEN` 与脱战回血规则或配置键），`scene.regen` 只回灵力，不是同步缺失：非命中的生命变化（复活、治疗、回位回满）按 6a37cde 给可见者与本人下发 `ResourceSync`，本人同 tick 收到（`world/scene/respawn_hp_test.go` `TestRespawnedPlayerHearsOwnHPRiseTrialPlay`，现状即绿）。回血规则登记 ISS-256 待裁决，裁决前不加。复活 8 秒保护在 P4（本任务文件头、P2 范围说明），服务端没有该状态可下发；只发显示不做效果会误导，协议与效果的建议登记 ISS-257，未改协议（该提交说明里写的 ISS-245、ISS-246 与 DEC-2026-168 撞号，以本处为准）

- [x] **P1-A16 进入与离开世界、世界态快照**（M；依赖 P1-A07、P1-S04；集成测试依赖 P1-B09）
  - 依据：`05_technology/02`§1.1“世界态”一行与失败回滚第 3 条；`05_technology/01`§4.1 的 `snapshot_interval_ms`；`02_requirements/15`§4；`06_data/03`§3；FR-NET-001、FR-NET-002
  - 测试先行：
    - [x] 进入世界：从存档读出位置、生命、灵力、冷却到期时间戳；新角色落在出生点
    - [x] 冷却按绝对到期时间恢复：存档时还剩 10 秒的冷却，离线 4 秒后进入，剩 6 秒；离线 20 秒后进入，已就绪
    - [x] 存档位置不可站立（地图改过）时落到最近复活点
    - [x] 周期快照：到间隔时把角色世界态交给存档接口，循环本身不等待写库
    - [x] 离开世界（主动退出、断线、被顶号）：先出一份快照再移除实体
    - [x] 重连：同一角色再次进入时拿到与离开时一致的位置、生命、冷却
    - [x] 循环崩溃后重启：角色回到最近一次快照，不早于一个快照间隔
  - 实现：
    - [x] 加入与离开地图的命令；快照导出为不可变结构后投递到循环外
    - [x] 发 `world.session.entered`、`world.session.ended`
  - 完成标准：测试通过（集成测试连真实 PostgreSQL）；试玩清单第 15 步可完成
  - 交付说明：`world.Assemble(src, Options)` 是正式装配（`Runtime`）：每张图一份 `scene.Config`——`cast.New`（`Options.DebugUnlock`，正式构建关）、`resolve.New`、`session.RulesFrom`（`Session`）、`CombatScene` 取 PVE、`ai.New(ai.DefaultRules, 地图, nav.NewFinder(每图一份 nav.Mesh))`、`spawn.New`（池取 `PoolsFrom`，模板只取 `ActiveRows`，DEC-2026-135② 不加读草稿分支）、`death.RulesFrom`、`move.GuardRulesFrom`、AOI 与同步参数取 `WORLD-RUNTIME-V1`、`SnapshotInterval` 取 `snapshot_interval_ms`；新角色出生点由世界侧读 `NEW-CHARACTER-SPAWN-V1`（B09 说明）。`world.NewService(Deps)` 每张图一个实例（`<map>#1`），`Run(ctx)` 跑各图循环与 2 个存档工作者。`zone.Exec(fn)` 是循环任务队列（与命令队列同容量，不阻塞，满了回 `WORLD_BUSY`），任务在 tick 开头、命令之前按到达顺序执行；`Join`/`Leave`/GM 调试都经它进循环，调用方等结果（ctx 先结束且任务未开始则不执行）。`Join`：调用方协程里 `Store.Load`（数据库错误回 `UNAVAILABLE`，不按“无行”处理）→ 存档所在图（无行用出生图，图不在运行回 `WORLD_MAP_UNAVAILABLE`）→ 循环里 `scene.Join`：有存档恢复位置、生命、灵力（不超上限）和仍未到期的冷却（绝对到期时间；`total_ms` 取当前减冷却后的技能冷却），存档位置不可站立或存档生命为 0（死着离开）落最近复活点（后者按复活比例恢复），无存档落出生点满血满灵；属性当场聚合；P1 不存境界、功法与技能栏，进图用初始节点（最低节点，DEC-2026-108）、门派第一个功法、能装配的已解锁技能（合同变更）；回包快照取上一 tick 同步时的状态（`server_tick` 早于下一帧增量，C05②），并 `sync.Syncer.MarkSnapped` 让同步阶段不再发快照（A07⑤）；绑定路由；已在世界回 `WORLD_ALREADY_ENTERED`。`Leave` 只在连接仍绑定时生效，否则 `WORLD_NOT_IN_MAP`（B10/B11 的迟到离开）；`ForceLeave` 不看连接；都在循环里先导出最终快照、中止施法、移除实体（可见者收 `LEFT_MAP` 离开），再解绑路由，在调用方协程存档后返回（存档失败回 `UNAVAILABLE`、`Saved` 假）。周期快照：同步阶段对上次导出满 `snapshot_interval_ms` 的玩家导出不可变 `port.CharacterState`（冷却按键排序、剔除已到期），非阻塞投进存档队列（满了丢弃计数，下一间隔再导），存档工作者调 `Store.Save`；`Deps.Store` 由装配包 `persist.RetryingStateStore`（重试与告警日志在装饰器里），世界侧对重试后仍失败的存档再记错误日志并计入 `Metrics().SaveFailures`。埋点：`world.session.entered`（`map_id`、`spawn_id`：出生点或复活点，恢复存档位置时为空、`queue_ms` 恒 0）、`world.session.ended`（`duration_s`、`effective_s`：P1 无活跃采样取全程、`exit_reason`：`LOGOUT`/`DISCONNECT`/`TAKEOVER`/`REVOKED`/`VIOLATION`），带 `server_tick`。`ResumeAck` 由网关消费（B11④），世界不处理。B09 的端到端集成测试 `TestEnterWorldOnDevStores` 改用真实 `world.Service`（正式配置、w01、`RetryingStateStore`，连开发机 PostgreSQL 与 Redis）；顶号与重连的集成测试仍用 `storeSessions` 替身（依赖其固定位移的最终快照）。接线收尾（D 线数据批次 29fb42b、78428fb 之后）：出生点约束改读 `WORLD-RUNTIME-V1` 的 `spawn_clearance_m`、`spawn_safe_zone_margin_m`、`spawn_max_attempts`（`spawn.PlacementFrom`，删去 `spawn.DefaultPlacement`，`spawn.New` 不再有代码默认值），下行预算读 `downlink_tick_budget_bytes`（删去 `sync.PlaceholderBudgetBytes`，`sync.New` 预算必填），怪物 AI 参数读 `aggro_decay_per_s_bps`、`aggro_hysteresis_bps`、`leash_return_ms`、`stuck_detect_ms`、`repath_interval_ms`、`ai_decision_budget_per_tick`（`ai.RulesFrom`，删去 `ai.DefaultRules`；衰减间隔按 `_per_s` 单位取 1 秒）；`TestRuntimeReadsWorldRuntimeKeys` 断言正式装配读到的是配置值，并核 m101 来自 active 行、w01 复活点名称键为 `loc.world.respawn.respawn_qh`。A11 按需派生（DEC-2026-135①）：在世界侧结算器 `world/combat/resolve` 实现（`lazyStreams`，三个槽位每次结算复用，自身不分配）：公式库 `ResolveHit` 不改，概率为 0 的抽取（暴击率 0）和不可格挡技能的格挡抽取直接为假、不派生流，其余照常派生；每条流只由（战斗事件 ID、命中序、用途标签）定种，跳过一条不改变其余流的抽取，派生与否只看输入不看结果，重放一致（`TestOnDemandStreamsMatchEager` 在四种暴击、格挡组合下 200 个命中序与公式库总是派生三条的结果逐次相同）；`Rolls` 仍是三项，未派生的一项值为假、流审计只有用途、事件、命中序与标签（无算法、抽取数 0）。没有改公式库是因为数值工作台（`gmapi/calc`，D 线）靠替换流强行展示暴击与格挡分支，在公式库里按需派生会让暴击率 0 时无法展示暴击分支。分配次数：每次命中等于派生次数，攻击流 1 次 + 按需的暴击、格挡各 1 次，至多 3 次（`TestResolveAllocations` 锁住 1/2/3 三种情形，新增流须同步改断言）；怪物打玩家（怪物暴击率 0、玩家无格挡）与玩家打怪物（怪物无格挡）多为 1–2 次

- [x] **P1-A17 行为注册表、通用行为与战斗上下文**（M；依赖 P1-A11、P1-S06）
  - 依据：`02_requirements/04`§11；`02_requirements/05`§4.4、§6.2、§7.0.1、§8、§10.3；`05_technology/01`§8.1“位移技能”一行；FR-CBT-002、FR-MOVE-002；`docs/architecture/combat-and-items.md`§5–§7
  - 测试先行：
    - [x] 没有 `behavior_id` 的技能走通用行为：按配置的几何、系数和状态完成结算
    - [x] 注册了行为的技能在各个时机被调用，顺序固定；同一步里多个技能的调用顺序稳定，可重放
    - [x] 上下文能力各一条：直接伤害、位移（不穿墙，终点不可站立则失败，SEC-003）、护盾（不超过单盾上限）、霸体、门派资源的获得与消耗、条件增伤、地面持续区域、挂在目标身上的持续伤害
    - [x] 行为模块里发生的崩溃被隔离：该次施放按失败结算并记日志，世界循环不停
    - [x] 同一个键重复注册时启动失败；配置引用了没有注册的键时配置校验失败
  - 实现：
    - [x] 注册表与通用行为
    - [x] 战斗上下文的实现，内部调用 P1-A09 至 P1-A11 的施放、几何与结算
    - [x] 发 `combat.effect.applied`
  - 完成标准：测试通过；`content` 包拿不到世界循环的内部类型（导入方向检查保证）；`BenchmarkBehaviorDispatch` 单次分发的额外开销不超过 200 纳秒（工程初值，按实测复核）
  - 交付说明：战斗上下文是 `world/scene` 的 `kctx`（只交出 `api` 类型，每次钩子调用从场景的栈取，不分配）。时机：`cast.Gate`（施放机全部检查通过后）调 `Validate`，`*api.Rejection` 经 `world/combat.RejectCode` 回码，其他错误回 `INTERNAL`；提交点先由内核施加配置里落在施法者身上的效果与地面区域，再调 `OnCommit`，再按 A10 的选取顺序逐目标调 `OnHit`（通用行为即 `SettleDefault`：伤害走 A11 结算器，再施加落在目标身上的效果），弹道在落地时调 `OnHit`；施放结束（任何结果）调 `OnEnd`。同一 tick 的提交按实体 ID 顺序。钩子出错或崩溃（`recover`）：该次施放以 `ABORTED`、`interrupt_reason=BEHAVIOR_FAILED` 结束，`OnEnd` 收到 `CastFailed`，记错误日志（`scene.Config.Log`）并计入 `BehaviorFailures()`，循环继续。效果容器（`entity.Combat.Effects`，接管原 `entity.Dot`，他方请求 A14）：叠加走 `combat.StackStatus`，持续伤害锁快照走 `combat.NewDot`/`RefreshDot`/`DotTick`（跳的种子仍为 `Seq<<16 + 跳序`），护盾走 `combat.ResolveShield`（单盾上限、同类取高、总容量在公式库）；处理器效果按 `handler_id` 调 `OnApply`/`OnTick`/`OnExpire`，`Sources` 汇成一个属性提供者整体重算（下一 tick 生效）；条件标签取 `TARGET_HAS_<状态>`（目标带该状态时成立）。通用行为放置效果的规则同时间轴绑定：护盾、霸体、增益、门派资源落施法者，持续伤害、印记、控制与无状态的处理器效果落目标，无状态的持续伤害是提交点的地面区域（以预警形状为区域）；控制类状态 P1 不施加（需控制管线，P2）；`handler_id` 未注册的效果通用行为跳过。位移：`DASH` 朝瞄准点、`DASH_TO_TARGET` 朝目标，取技能 `displacement_m` 与单次位移上限（终式取长位移上限）的较小者，路径被挡或终点不可站立返回 `ErrDestinationBlocked` 不移动，成功经 `Scene.Place`（不扣位移预算）。霸体是标签：`Scene.Interrupt` 遇 `SUPER_ARMOR` 不打断。`AddSchoolResource` 只接受 `SCHOOL_RESOURCE` 状态、层数夹在 `max_stacks`，到 0 即消耗，实例无到期时间。地面区域与施放者所在安全区：站在安全区内的目标不被区域命中。`cast.CheckRegistry(src, reg)` 报出未注册的 `behavior_id`/`handler_id`（未接进启动与 data-check，见合同变更）。事件流：`scene.Config.Events` 按内核顺序收 `combat.effect.applied`、`combat.damage.applied`、`combat.skill.resolved` 与模块 `Emit`。实测（开发本机）：`BenchmarkBehaviorDispatch` 约 9 纳秒、零分配

- [x] **P1-A18 `combattest` 夹具**（M；依赖 P1-A17）
  - 依据：`docs/tasks/README.md`§5“确定性”；`02_requirements/05`§14；FR-CBT-006；`docs/architecture/test-range.md`§4；`docs/architecture/combat-and-items.md`§7
  - 测试先行：
    - [x] 同一份脚本、同一种子跑两次，事件流水逐条相同
    - [x] 同一份脚本在夹具里和在真实地图循环的单元环境里结算结果相同（两边用的是同一套结算代码）
    - [x] 夹具不需要数据库、Redis 和网络
  - 实现：
    - [x] 能直接执行试验场保存的用例文件（P0-S08 的格式），期望里写“等于公式库结果”的由夹具现算
    - [x] 一行建施法者（门派、节点、功法、装备、兽魂，可直接用标准构筑），一行放木桩或指定怪物模板（装备、兽魂、标准构筑随 TR-07/08/05，P2/P3，见合同变更）
    - [x] 施放技能、推进毫秒、断言伤害、状态、位置、资源和事件
    - [x] 木桩可设生命、防御、是否还手、是否移动
  - 完成标准：写一个技能的完整测试不超过 15 行；`go test ./internal/content/...` 离线可跑
  - 交付说明：`combattest.New(tb, Options)` 从正式 `data/config`（`ConfigDir` 可换，每目录每进程只加载一次）按 `world.Runtime` 的方式装一个场景：施放机（调试解锁开、试验场实例，技能不受解锁限制，不在技能栏的技能施放时自动加入）、A11 结算器、战斗状态、A17 效果容器与 `Options.Registry` 的模块、怪物 AI，平地试验场，`Downlink` 只收错误回复。时间从 0 起，`Cast` 在当前时刻生效（被拒即以错误码让测试失败），`Advance` 按 `world_runtime.tick_hz` 逐 tick 依循环的阶段顺序推进。`Options.Seed` 把种子异或进战斗事件 ID（0 即线上的流）；`Options.Behaviors` 在配置之上设 `behavior_id`（键进配置前试模块）。`Caster`：门派默认 `qmj`、节点默认最低、功法默认门派第一个；`Band` 非空让测试失败（TR-05，P3）。`Dummy`：生命默认节点标准生命，设防御；`FightsBack`/`Moves` 时以怪物模板 `m101` 的普攻与移速出手、走动（回位圈放大），否则是 A13 的木桩。`Monster` 按模板放怪（AI 开）。观察：`HP`/`MP`/`Position`/`Stacks`/`CooldownEnd`，`Hits` 取自场景战斗日志，`Events` 取自 A17 事件流；`AssertFormula` 用结算记录的输入（`resolve.Detail` 新增 `In`，持续伤害为 `Tick`/`Dot`）重调 `combat.ResolveHit`/`DotTick` 逐字段比对。`RunCase` 执行 P0-S08 用例：木桩与怪物目标、内联或引用的装配（门派、节点、功法、技能栏、状态）、`cast`/`move`/`wait`/`apply_status` 脚本、无敌/无限资源/无冷却控制、伤害的等于公式库（`ResolveHit`、无护盾的 `ApplyDamage`）、具体值、`dps`/`damage_taken`/`duration_ms`/`kill_time_ms` 范围与状态断言（可带 `at_ms`）；配置哈希或公式版本不符按 `on_mismatch` 提示或失败；玩家镜像、装备、兽魂、标准构筑、出手策略、强制暴击、治疗类期望让测试失败并写明归属任务。场景新增 `Scene.ApplyStatus`（TR-09 挂状态）。`internal/content` 下目前没有测试；夹具自测在 `world/combat/combattest`，不连数据库、Redis 与网络

- [x] **P1-A19 私有试验场实例**（S；依赖 P1-A02、P1-A13、P1-S06）
  - 依据：`docs/tasks/README.md`§7；`05_technology/01`§3 第 2 条；FR-WORLD-001；`docs/architecture/test-range.md` 的 TR-01、TR-02、TR-22
  - 测试先行：
    - [x] 每个 GM 会话可以开一张独立的试验场实例，两个实例里的角色互相不可见、互不影响
    - [x] 实例里可以放木桩和任意怪物模板；击杀不产生正式掉落和修为
    - [x] 实例空闲超过配置时长后销毁；只有带 GM 权限的会话能开
  - 实现：
    - [x] 试验场地图（平地加可选障碍）与实例生命周期
    - [x] 场景类型标为试验场，死亡没有任何损失
  - 完成标准：测试通过；两个人同时在各自的试验场里测技能互不干扰（`TestRangeIsolation`：两会话各一张、各打各的木桩）
  - 交付说明：`world/range.go`：`OpenRange` 只给调试构建（`Options.DebugUnlock`，否则 `GM_DEBUG_DISABLED`）里带 GM 会话 ID 的调用（否则 `PERMISSION_DENIED`）开实例，每会话一张（再开返回已有的并顺延），上限 64 张；实例是独立 `zone` 循环加独立场景（`TestRange`、`ResetDummies`，无刷新池、无周期快照），默认地图 `test_range` 为 100×100 米平地，`map_id` 填在跑的地图则复制其地形与障碍（未知 `GM_CONFIG_ID_UNKNOWN`）；空闲到期时刻为绝对时间戳，实例上的每个 GM 命令与实例内角色的每条命令都顺延，`Service.Run` 每秒 `SweepRanges`；`CloseRange` 只许所属会话（`PERMISSION_DENIED`）、只对试验场（`GM_RANGE_ONLY`），`EndGMSession` 先关该会话的试验场。别的会话对试验场实例或其中角色的刷怪、放木桩、属性、传送、日志订阅一律 `PERMISSION_DENIED`。`world/transfer.go`：跨实例 `Teleport` 与离开规则（合同变更“P1-A19 私有试验场”）。场景：试验场里木桩死后下一 tick 原地满血复位（`death.Revive`），玩家复活原地满血满灵力、不要复活点；`PlaceDummy` 的 `fights_back`/`moves` 按 `m101` 普攻与移速（与 combattest 同口径）。击杀奖励：P1 没有掉落与修为管线，P2 的管线须跳过 `Scene.TestRange()` 的场景（`scene/rangeplay.go` 注释），测试锁定击杀不写存档、无掉落物品修为类埋点、全部埋点带测试标记

- [x] **P1-A20 结算明细、属性来源明细、时间控制与重放记录**（M；依赖 P1-A17、P1-A19）
  - 依据：`docs/architecture/combat-and-items.md`§3、§5 规则 D2、§7；`docs/architecture/test-range.md` 的 TR-14、TR-15、TR-19、TR-20、TR-21；`02_requirements/05`§10.5、§14；FR-CBT-006
  - 测试先行：
    - [x] 每次伤害、治疗、护盾的结果带逐步中间值、面板版本、公式版本、配置哈希和种子；各步相乘相加能还原最终值（伤害、持续伤害、护盾；治疗随 P2 治疗管线，P1 不做治疗，`SETTLEMENT_KIND_HEAL` 已留）
    - [x] 属性来源明细：面板上任一属性的来源合计等于有效值加溢出
    - [x] 一段战斗的输入记录（命令序列、初始状态、配置哈希、种子）重放后逐事件相同
    - [x] 私有试验场实例可以暂停、单步、设倍速；这些控制只在试验场实例里生效，对普通地图发出时被拒
    - [x] 固定种子、强制暴击与强制不暴击只在试验场实例里生效，结果带“已强制”标记
    - [x] 明细默认不下发给普通客户端，只发给有权限的试验场会话
  - 实现：
    - [x] 结算明细与属性来源明细的查询接口；事件流订阅
    - [x] 试验场实例的时间控制与随机控制
    - [x] 重放记录的导出与重放入口
  - 完成标准：测试通过；开着明细订阅时地图循环的耗时增加不超过 10%（工程初值，按实测复核）（`BenchmarkZoneTickDetail` 对 `BenchmarkZoneTick`，200 角色加 60 怪、整图日志订阅加明细留存，本机 6 次中位：单 tick P50 1.13 → 1.17 毫秒（+3%），平均 1.25 → 1.35 毫秒（+8%），分配 2899 → 3246 次/tick；本机多会话负载下单次波动达 ±20%，开发机复核随 P1-D13 基线）
  - 交付说明：公式库 `rules/combat/terms.go`：`HitTerms`/`ShieldTerms` 把一次结算写成逐步项（`value = 上一步 × Factor + Add`，因子取公式库自己的乘区与取整，末尾 `floor`，护盾末步 `shield_capacity` 记单盾上限、同类与总容量截掉的量），`Reconstruct` 逐步还原；`DotInstance.HitInput` 供持续伤害（`DotTick` 改调它，结果不变）。`resolve.Control{Seed, Crit}`：固定种子替换随机流的战斗事件 ID（命中序与用途标签不变），强制暴击只对可暴击的命中不抽签直接给结果，`Detail.RNGEvent/Control/Forced` 记下；`resolve.ShieldDetail`；`scene.SetRandomControl` 非试验场回 `ErrRangeOnly`，`Config.ShieldLog`，`Scene.AttributePanel`（`attrs.Aggregator.Panel` 按需聚合，基础面板实体以 `base` 行展示）。`zone.Config.Controllable` 给循环一只试验场时钟（`SetTime`：暂停时不跑 tick、GM 任务照跑在最近 tick 上，单步按整 tick，倍速 1000–80000 万分比；普通循环 `ErrNotControllable`），`zone.RunPhases` 循环与重放共用。world：试验场实例保留最近 4096 条 `SettlementDetail`（与日志同一序号）、事件流 `SubscribeCombatEvents`、输入记录（每 tick 时间、命令信封、GM 操作请求、进出角色带来的状态，上限 72000 tick / 200000 条，超了标截断）；`GetSettlementDetails`、`GetAttributeSources`（`StatLine` 带来源行与灰色溢出行）、`SetRangeTime`、`SetRangeRandom`、`ExportRangeRecord`（JSON）、`ReplayRangeRecord`（新建同图试验场场景逐 tick 重放，不碰在跑的地图，配置哈希或公式版本不同标 `config_mismatch`）。都要 GM 会话；控制、明细、事件流、导出只对本会话试验场，普通地图 `GM_RANGE_ONLY`、别的会话 `PERMISSION_DENIED`；`SubscribeCombatLog` 改为要求 GM 会话。GM 处理改为循环上的共用函数（`spawnOn`、`dummyOn`、`setAttrsOn`、`unlockOn`、`arrivalOf`/`joinOn`），线上与重放走同一段代码。路由与页面见 D.md 他方请求；`combattest` 用例的 `force_crit` 仍报未支持（场景已能强制，夹具接入与“等于公式库”期望的口径待后续）

- [x] **P1-A21 时间轴内核：位置、移动、开局距离与地形**（M；依赖 P1-A10）
  - 依据：`02_requirements/04`§10.3、§8 的御风距离带；`02_requirements/05`§2.1 的 `MOVE_SPEED`、§10.2 移速上限；`05_technology/01`§8.1“位移技能”一行；`docs/tasks/P0/gate-G05.md`§8、§10、§11 第 4、7 条；DEC-2026-098、DEC-2026-105⑥；ISS-118③；CBT-B05
  - 背景：P0 的时间轴内核（`rules/combat/timeline`）只有近身开局、不模拟移动，御风距离带拿不到、风筝与躲预警无从谈起，CBT-B05 因此只能出报告不判定。本任务给内核加位置与移动，D 线在此之上写高水平策略（P1-D18）。
  - 测试先行：
    - [x] `timeline`：近身开局、不给位置的旧输入，`make sim-combat` 的矩阵与对局结果与本任务之前逐字相同（回归）
    - [x] 远距离开局：双方从场景给定的距离开始（默认值读 `COMBAT-MATRIX-V1`，初值 10 米，DEC-2026-106⑦，见阶段 README 已裁决项），超出施放距离的技能不施放，按权威移速接近；移速与上限取 `rules/attr`
    - [x] 距离带按实时距离生效：御风金丹节点 5–8 米内加成，出带即失效（读 `SKILL-MANUALS-V1` 的 `node.wly_feng_jindan.min_m/max_m`）
    - [x] 位移技能改变双方距离，位移量读技能的 `displacement_m`，终点不越过场景边界与障碍
    - [x] 命中按提交时刻的位置用 `rules/combat` 的形状判定（与 P1-A10 同一份）：前摇期间离开范围即落空，记一次有效躲避
    - [x] 三种地形：开阔；障碍（矩形障碍挡住视线时 `line_of_sight` 技能不能施放、弹道不命中）；目标争夺（场景给一个目标圈，策略须在圈内停留才计分，报告停留时长）
    - [x] 策略接口能下达移动意图（接近、远离、绕行、停步），P0 的两种固定策略不受影响
    - [x] 确定性与阵营无关：同一输入同一种子两次结果逐事件相同；`rules/combat/matrix/side_neutral_test.go` 加远距离与障碍两种场景后仍通过（`server/internal/sim` 那一份归 D 线，在 P1-D18 加）
  - 实现：
    - [x] `Scenario` 加开局距离与地形字段，`Combatant` 加位置、朝向与移速；移动按内核步长推进，用 `rules/num` 的整数毫米，不做浮点累加
    - [x] 地形用场景输入里的简化几何（矩形障碍、目标圈），不读地图烘焙产物，`rules` 仍不依赖 `world`
    - [x] 移动与位移事件写进事件流，供重放与报告
  - 完成标准：测试通过；`timeline.BenchmarkDuel120s` 近身场景回退不超过 20%（P0 实测约 2.6 毫秒/局），远距离场景单局不超过 5 毫秒（工程初值，P1 首次实测后复核）；P1-D18 能用它跑远距离开局与三种地形
  - 交付说明：`timeline.Scenario.Space`（`Start`、`Bounds`、矩形 `Obstacles`、目标圈 `Objective`、`BodyRadius`）为 nil 时就是 P0 内核，所有新逻辑都在它不为 nil 时才走；回归由 `matrix.TestLegacyNearStartUnchanged`（8×8 近身对局 3 种子的事件与结果摘要，取自改动前的内核）锁定，`shj-sim matrix`、`rotation`、`duel` 报告与改动前逐字相同（只差生成时间）。`Combatant.Pos`/`Facing` 覆盖开局站位，移速取 `attr.EffectiveMoveSpeed`；`Policy.Move func(View) MoveIntent`（接近、远离、绕行、走到某点、停步，`HoldCasts`），nil 为默认接近（走到策略下一个要放技能的施放距离且看得见）。几何类技能要目标在施放距离内、要视线的不被挡；施放开始按 A10 口径定区域，提交时用 `rules/combat.Shape.Contains` 按当时位置判，离开的记 `EventDodge`；弹道被障碍挡住不中。位移按 DEC-140②/141/143：`skill.Contract.Movement`（新增）、`skill.DashLimit`、`rules/combat.Land`/`Toward`/`Front`/`OnPath`（由 `world/combat/cast` 移来，运行时改调同一份）。障碍按碰撞半径外扩挡行走与位移、按原尺寸挡视线，场地边界内缩一个碰撞半径，绕行走外扩障碍角点的最短路。距离带按实时距离。事件 `EventMove`、`EventDisplace`、`EventDodge`，`Breakdown.Travel`、`ObjectiveTime`、`FinalPos`。`matrix.DuelSpec.FarStart` 已加字段（测试夹具 10 米），`COMBAT-MATRIX-V1 duels.far_start_m` 与 `movement_rule`/`displacement_m` 的绑定归 D 线（D.md 他方请求）。落地选择见 README 合同变更“P1-A21”；施放距离为空与地形几何口径登记 ISS-174、ISS-175。实测（本机 M4 Pro，多会话负载）：`BenchmarkDuel120s` 1.55–1.91 毫秒/局（P0 约 2.6），`BenchmarkDuelFar120s`（10 米开局、2 米近战普攻）1.92–2.31 毫秒/局

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-01 | D 线（开发训练怪 a947d22） | `combattest` 夹具的 `straight` 寻路只返回 `[b]`（长度小于 2），怪物在夹具里从不主动走向目标，无法测“仇恨后走过来再出手”；请让夹具寻路返回起点加终点的直线路径（或接入真实导航），并补一条怪物走近后出手的夹具测试 | 待处理 |
| 2026-12-01 | D 线（P1-D18） | 时间轴内核（P1-A21）两项：①**同一步多个位移提交与阵营编号有关**（ISS-177）：`advance` 按单位 ID 顺序逐个提交，`dash` 立即改 `u.pos`，后提交的一方的命中区按施放开始时的瞄准点定、判定时对方已被先位移的一方带走（重放：`shj-sim replay 'duel:v.far.0.open.fixed./G1/MID/qmj_qing/qmj_qing/ab:6246936492812759038'`，1.25 秒双方同刻提交 `soul_qiongqi`，只有 a 位移并命中）；远距离开局青元镜像 0 号阵营 80 胜、1 号 3 胜（`sim/side_neutral_test.go` 位置场景，现以 `ISS-177` 跳过该格）。建议同一步的位移按步初位置同时算落点、再统一判定（与 DEC-2026-098 的同步结算同理），待设计确认后修。②**策略接口**：`Policy.Move` 只能 `HoldCasts` 扣住全部出手，`View` 不给己方冷却，高水平策略无法“留着打断技能等对方前摇”，只能把打断技能排在优先级最前（DEC-2026-105⑥ 的打断前摇因此只做到“对方前摇时走进打断距离”）；请考虑在 `MoveIntent` 加按技能扣住（如 `Hold []build.SkillID`）或在 `View.Self` 给出冷却就绪时刻。另：`castRange`、施放开始的瞄准区域（`aimAt`）未导出，D 线策略在 `sim` 里照抄了一份做预判（只预判、不结算），导出后改调同一份 | ①已完成（69f42f1，DEC-2026-154①）；②与导出待处理 |
| 2026-12-01 | F 线（P1-F02） | 剑修技能与炼气被动只能经战斗上下文实现，A17/A18 交付的内核缺下面五项，F02 的测试先行与 60 秒木桩完成标准都依赖它们（F02 未开工实现，等这几项）：①**功法节点被动挂到角色**：按当前功法（含 GM 切功法）与节点所在境界，把 `manuals.passive_nodes[].effect_ids` 的效果行作为常驻处理器实例（无到期）放进玩家效果容器；切功法、换节点时整体替换；死亡清容器后复活要重新挂上（现 `death.go` 清空全部效果，被动随之丢失）。②**处理器的命中时机**：`api.EffectHandler` 的 `OnHit`（持有者命中他人）、`OnTakeHit`、`OnKill` 内核从未调用；需要在每次直接命中、持续伤害跳与模块结算落地后，按持有者效果容器的稳定顺序调用，`HitEvent` 带 `Ref`（技能或效果行）、`Critical`、`HPDamage`、`Root`/`Depth`，触发深度、频率上限与配置 `trigger.icd_ms` 由内核先行过滤（规则 D3 第 2 种）。破绽（三次有效剑击，`qmj_sha_lianqi` 的 `flat_value`，未配 `node.qmj_sha_lianqi.skill_ids` 时按时间轴绑定计功法全部技能）与剑气（`node.qmj_qing_lianqi.skill_ids` 即普攻）只能在这个时机里产生。③**单次命中的系数折算与增伤**：上下文现在只能按配置行原样结算（`SettleDefault`、`Damage{From}`），模块无法表达“万剑横扫/剑气回环只命中 1 个目标 ×0.7”（`single_target_factor`）、“剑气回环无剑气 ×0.8”（`without_status_factor`）、“断岳消耗破绽 +30% 增伤组”（`consume_target_status_bonus`，时间轴绑定口径为攻击方 `DAMAGE_BONUS` 加 `coefficient_fp`）。条件来源（`TARGET_HAS_FLAW`）不够：它对施法者全部技能生效，且经 `effectsChanged` 到下一 tick 移动阶段才进面板，同一提交点用不上。建议在 `api` 加不带数字的折算引用，例如 `SettleDefault`/`DamageSpec` 带 `Mods []api.HitMod{Effect, Use: FACTOR\|DAMAGE_BONUS}`，数值由内核从效果行 `coefficient_fp` 取，明细（规则 D2）记下用了哪些行；或给条件来源加本次施放技能、本次命中目标数等条件标签并当场生效——由 A 线定，属 S06 接口变更请走合同变更。另需 `Cast` 或上下文给出本次施放选中的目标数（`len(Hits)`），单目标折算要用。④**脱战清除**：`combat.session.ended` 时清掉该玩家持有的与他施加在别人身上的 `SCHOOL_RESOURCE` 状态（破绽在目标身上、按施加者区分），处理器收 `OnExpire(EndOutOfCombat)`（A17 合同变更⑤记为 P1 未做）。⑤**`combattest` 的地形**：夹具场地全图可站、无墙，SEC-003（御剑突进不穿墙、终点不可站立时失败且无位移）在内容测试里无法构造；请给 `Options` 加可选地形（矩形障碍与不可站立区即可）。另：`cast.CheckRegistry` 对正式配置会报出全部门派的处理器键（`zyw_*`、`bcd_*`、`wly_*` 及 `ability_*` 等），F02 只注册剑修用到的键，接进启动与 data-check 前需要 A 线给它加范围（例如只查本阶段可创建门派 `classes.creatable_this_phase` 的技能、功法与其引用的效果行），否则启动必失败 | 部分完成（A 线 2026-12-01，README 合同变更“P1-A17 跟进”）：①已完成（节点被动常驻实例，切功法、换节点整体替换，复活重挂）；②已完成（`OnTakeHit`→`OnHit`→`OnKill`，内核按 `trigger` 的时机、条件、同根同目标一次、`icd_ms` 与深度先过滤，派生结算受频率上限）；③已完成（DEC-2026-140①：`api.HitMod`、`DamageSpec.Mods`、`SettleDefault(target, mods...)`、`Cast.Selected`，合同变更“单次命中修正”）；④已完成；⑤已完成（`Options.Terrain`）；范围检查已完成（`cast.CheckRegistryCreatable`，由 F02 接入） |
| 2026-12-01 | D 线（P1-D09 实测） | 世界时钟与墙钟分叉：开发机（构建 373bd34）上世界帧里的时间（`WorldSnapshot.server_time_unix_ms`、`EntityDied.respawnable_at_unix_ms`、冷却 `ready_at_unix_ms`，都取 `zone` 的 `Tick.At = originMs + seq × interval`）比同一时刻网关握手 `HandshakeResponse.server_time_unix_ms`（`clk.Now()` 墙钟）快约 161 秒（机器人死亡时 `respawnable_at` 比按握手估算的服务器当前时间晚 161 351 毫秒，两个机器人一致）。`Tick.At` 按单调钟推进，进程启动后墙钟回拨或漂移就分叉；客户端若按握手时间估算服务器时钟，复活按钮与冷却倒计时会差出这么多。机器人已改用快照时间并计数 `warn.world_clock_skew`。请 A 线确认并定口径（例如 `Tick.At` 定期按墙钟校正，或握手、心跳回包给世界时钟），C 线同步检查客户端用的是哪个时钟 | 已完成（DEC-2026-142③）：根因是 `zone` 用起点墙钟加 Go 单调钟流逝推 `Tick.At`，开发机 colima 虚拟机的单调钟比真实时间快约 0.7%（实测 124 秒快 0.89 秒），墙钟由 systemd-timesyncd 不断往回拨，两者分叉随进程运行时长累积（约 6.4 小时到 161 秒）；开发机宿主与虚拟机墙钟本身与 NTP 相差不到 0.2 秒。现 `Tick.At` 每 tick 以平台时钟为准：排定时间夹在 [时钟 − 一个间隔, 时钟] 内，越界即移动墙钟锚点，追帧时序号照跑、`Tick.At` 不超前；节拍仍用单调钟，墙钟回拨不卡循环、前跳不突发（假时钟回拨时下一 tick 立即到期）。测试 `zone/clock_test.go`（追帧、10 分钟每 32 秒回拨 220 毫秒、冷却/复活/保护绝对到期不漂）。握手时间与世界帧时间现在同源，客户端两者皆可；要部署后在开发机复测偏差 |
| 2026-12-01 | D 线（P1-D13） | P1-G04 第一项（一张图 200 角色加 60 怪，单次循环 P99 ≤15 毫秒、10 分钟无积压）在开发机实测要服务端循环指标：①`zone.Metrics` 加单 tick 耗时分布（固定桶直方图或最近 N 个 tick 的环形缓冲，可算 P50/P95/P99）与在场实体数（玩家、怪物）；②按上面 D11 那条导出 `Service.LoopMetrics()`。D 线据此在 GM 内网端口加只读的循环指标接口供 `shj-bot report` 读取。另：G04 点名的 `BenchmarkZoneTick`（200 名持续移动并攻击的角色加 60 只怪）仓库里只有 `BenchmarkZoneTickEmpty`，world 目录归 A，请补；补上后 D 线把它纳入 `tools/bench` 基线 | 已完成（DEC-2026-142④）：`zone.Metrics` 加 `TickHist`（13 桶固定直方图，`zone.TickBuckets`）、`P50`/`P95`/`P99`（最近邻秩取桶上界，开放桶取 `MaxTick`）、`LastAt`、`Players`/`Monsters`（`zone.Census`，`scene.Scene` 实现）；超时 tick 数即原 `Overruns`。`world.Service.LoopMetrics()` 逐图导出。`BenchmarkZoneTick` 在 `server/internal/world/bench_zone_test.go`（w01，200 名来回走动并按普攻间隔攻击的角色加 60 只怪，全员无敌，普攻被拒不过半）；本机（M4 Pro）约 1.1 毫秒/tick、P99 约 1.7 毫秒，分配约 3100 次/tick，八成在 `world/sync` 逐玩家构造帧（零分配要给同步层做消息复用，另立任务）；循环交命令给场景原来每条命令一次分配，已去掉。GM 端口只读接口已登记 D.md 他方请求 |
| 2026-11-30 | D 线（P1-D12 部署验证） | 开发机部署上走试玩清单第 8 步：甲先进入世界，乙后进入（两人都在青丘驿附近，相距约 7 米）。甲的画面出现乙（调试层“单位 2”），乙的画面一直只有自己（“单位 1”），甲走动后乙仍看不见。疑为后进入者没有收到已在视野内实体的进入事件或进图快照不带视野内实体；请 A 线先查服务端（必要时转 C 线查客户端状态层） | 已完成（fix/P1-visibility-skills）：进图快照不带视野内实体，而进图那一 tick 的增量（含“进入视野”）常先于进图回包到达客户端，客户端在拿到快照前丢弃增量，静止的先在线者此后不再进入视野。`scene.Join` 经 `aoi.Admit` 当场给新进入者算视野（只取上一次同步已描述的实体），进图快照带上这些实体，下一 tick 不重复进入；`world` 单测与 `shj-gameserver` 两条 WebSocket 连接的集成测试（单处理器，开发机上的先后顺序）锁定 |
| 2026-11-30 | D 线（P1-D12 部署验证） | 进世界后 HUD 其他部分都在，右下角技能按钮区缺失（试玩清单第 5 步） | 已完成（fix/P1-visibility-skills）：服务端进图快照已带 `skills`、`equipped_skill_ids`、`basic_attack_skill_id`（剑修节点 1：`qmj_a0`、`qmj_a1`，有单测与集成测试断言）；根因在客户端样式：技能区五格的锚点是 `bottom-right`，`hud.css` 没有这条规则，格子按默认 `top` 落到左上角被自身框盖住。补上规则，vitest 核对每种锚点都有样式，e2e 在样张页量普攻格在右下四分之一 |
| 2026-11-30 | D 线（P1-D11） | `/healthz` 要报各地图循环状态，`world.Service` 没有导出按地图的循环指标：请加只读方法（例如 `LoopMetrics() map[port.MapID]zone.Metrics`，或只给 tick 数与最近一次 tick 的服务端时间），D 线据此判断循环卡死（tick 数不再增长）。现在 D11 只按 `Service.Run` 是否仍在运行报 running/stopped | 已完成（DEC-2026-142④）：`world.Service.LoopMetrics() map[port.MapID]zone.Metrics`；`/healthz` 逐图状态改由它判定（世界未运行或无该图 stopped，最近 tick 的 `LastAt` 落后平台时钟超过 5 秒 stalled，二者都回 degraded） |
| 2026-11-30 | D 线（P1-D07） | GM 调试接口的 gmapi 层已合入（HTTP、内网口令、GM 会话、审计、日志流、每秒伤害），world 侧需要：①`world.Service` 实现 `gmapi.WorldDebugger` 全部方法（现为 S04 空实现，gmapi 把 `errors.ErrUnsupported` 报成 UNAVAILABLE）：每个方法转成调试命令投递到目标所在地图循环，`port.GMCaller` 原样带进命令；`SpawnMonster`/`PlaceDummy` 刷怪与木桩（模板不存在 `GM_CONFIG_ID_UNKNOWN`）；`Teleport` 目的地不可站立或在图外回 `GM_DESTINATION_BLOCKED`，经 `scene.Place` 不扣预算；`SetAttributes` 走 `effect/gm` 属性来源整体重算（A08⑥），属性 ID 与 0..10^12 工程安全界 gmapi 已先校验；`ClearCooldowns`；`SetInvincible` 照常结算记明细、不扣生命，离图失效；`UnlockSkills`/`SwitchManual` 按 `GMCaller.SessionID` 存内存（A09 的 `DebugUnlock.Session` 已是此形），只在 GM 会话与试验场实例生效（否则 `GM_RANGE_ONLY`），不写角色持久数据；`OpenRange`/`CloseRange`（DEC-2026-110，A19）；`SubscribeCombatLog` 的 sink 在地图循环外调用、慢订阅者丢弃并计数；带调试状态或在试验场实例内产生的 `CombatLogEntry.test_marked` 与 telemetry `TestMarked` 为真。②新方法 `EndGMSession(ctx, port.GMCaller) error`（gmapi 的可选接口 `SessionEnder`，GM 会话空闲超时时调用）：清掉该会话的调试解锁、切功法、无敌、GM 属性来源，关闭它开的试验场实例。③新方法 `ResolveTarget(ctx, port.GMCaller, *pb.GmTarget) (instance string, entity uint64, err error)`（可选接口 `TargetResolver`，按角色查每秒伤害时把角色换成实体）。②③在 gmapi 里按运行时类型断言接入，world 实现后不用改 gmapi；实现前会话结束记一条 FAILED 的 `ops.action.executed`、按角色查每秒伤害回 UNAVAILABLE（按实体查可用） | 已完成（P1-A16；`OpenRange`/`CloseRange`、跨实例传送、木桩还手与移动、木桩复位、离开实例的规则由 P1-A19 完成，见合同变更“P1-A19 私有试验场”）：①除 `OpenRange`/`CloseRange`（私有试验场，归 P1-A19）外全部方法经 `zone.Exec` 进目标地图循环，调 `scene` 同名方法（`AddGM`、`Teleport`、`SetGMAttributes`、`ClearCooldowns`、`SetInvincible`、`UnlockSkills`、`SwitchManual`）；`SubscribeCombatLog` 由场景 `CombatLog` 输出、每订阅者 1024 条缓冲、慢订阅者丢弃计数，`test_marked` 取 GM 调试状态（`Entity.GMDebug`、调试解锁）或试验场；②`EndGMSession` 清该会话的调试解锁、切功法、无敌、GM 属性来源与 `GMSession`；③`ResolveTarget` 按在世角色查实例与实体。`Entity.GMSession` 在该 GM 会话首次对角色解锁或切功法时置真（`JoinRequest` 没有 GM 权限字段），会话结束清除 |
| 2026-11-30 | 主持人（DEC-2026-131） | A09 另做：新增 `WorldEvent.self_skills_changed`（完整 skills 列表，协议增量、published.txt 追加），GM 解锁、切功法、境界节点解锁等任何改变已装配技能的操作都发；客户端整体替换技能栏并删掉 range_mm=0“距离未知”的过渡分支（A09 合入时一并改 web/ 或登记 C 线）。A15 读地图源 `respawn_points.name_key` 填复活点名称键 | A09 部分已完成（a/P1-A09）：`self_skills_changed = 12` 与五处发送、web 删去 `rangeKnown` 分支；客户端收到该事件整体替换技能栏已登记 C 线；A15 部分已完成（P1-A15：`mapdata.Spot.NameKey` 读烘焙产物的 `name_key`，D 线加字段前为空） |
| 2026-11-30 | 协议任务 b（1230245，DEC-2026-128b） | 新字段由 A 线填值：A09 随做——`EntityAppearance.rank`（world/sync/build.go）、`SelfState.move_locks` 与 `WorldEvent.move_lock_sync` 的施法/非存活/硬控原因、`PositionCorrection.server_tick`（world/scene/scene.go 组装处），以及 `SelfState.skills`（SkillDisplay，含 range_mm）；A15 填 `SelfState.respawn_point_name_key` 与发给死者本人的 `EntityDied.respawn_point_name_key`。A09 合入前客户端把 range_mm=0 当“距离未知”、不做超距提示、普攻不追击 | A09 部分已完成（a/P1-A09）；A15 部分已完成（P1-A15） |
| 2026-11-29 | C 线（P1-C05，120c750） | 世界下行口径，A06/A07/A15/A16 实现时按此写测试：① 快照里 self 与实体位置以同一 `server_tick` 为基准，`moves` 不含自己（自身位置只经快照、复活结果、纠正更新）；② `WorldTickUpdate` 信封 `server_tick` 严格递增（客户端丢弃不递增的增量）；③ 实体停止时最后发一次 `state=IDLE` 的移动；④ 复活点在视野外时发 `entities_left`，视野内复活按瞬移；⑤ `RespawnResult` 只发本人，`server_tick` 不要求递增 | ①–④ 已按此实现并有测试（P1-A07，`world/sync`）；⑤ 已完成（P1-A15，`RespawnResult` 只发本人，复活点在视野外时可见者收 `entities_left`） |
| 2026-11-29 | C 线（P1-C07，ISS-152） | 客户端追击要知道自身普攻的合法距离：请在 `SelfState`（或进图握手）下发普攻技能的 `range_mm`（取自技能表，同一份数据），P1-A09 之前定字段；客户端在此之前用占位 2000 毫米，服务端距离校验不受影响 | 已完成（a/P1-A09，`SelfState.skills` 普攻行的 `range_mm`） |
| 2026-11-29 | C 线（P1-C09，ISS-156） | 目标框要显示怪物层级（普通、精英、首领），客户端不镜像配置表也不读 `data/config`：请在 `EntityAppearance` 下发 `rank`（取自怪物模板的层级字段，枚举或字符串由协议任务定），归 S04/S06 之后的协议任务；下发前目标框不显示层级，位置已留出 | 已完成（a/P1-A09 按 `Profile.Rank` 填值；a/P1-A13 生成怪物时从模板填 `Profile.Rank`，移速取模板 `move_speed_mm_s`） |
| 2026-11-29 | C 线（P1-C10，ISS-159） | 技能区要显示与预览技能，客户端不读 `data/config`：请在 `SelfState`（或进图握手）按装配与解锁的技能下发每个技能的 `aim_kind`（目标、方向、落点、自身）、`shape` 与尺寸（`radius_mm`、`angle_mdeg`、`length_mm`、`width_mm`，与 `WarningShape` 同口径）、`range_mm`、耗费与资源种类；P1-A09 之前定字段。下发前客户端用 `web/src/world/skill-display.json` 的占位副本；另请把 `SKILL_CONDITION_UNMET` 随 s/P1-S04-S06 合入 main | 已完成（a/P1-A09 填 `SelfState.skills`；`qmj_s1` 的 `range_m` 仍为 null，见 ISS-163） |
