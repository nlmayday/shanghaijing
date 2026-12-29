# data/maps：地图源文件与烘焙产物格式

归属：D。本文件是合同任务 P1-S05 的交付物，规定地图源文件 `data/maps/<地图ID>/map.yaml` 的写法、烘焙产物的格式，以及服务端与客户端阻挡轮廓一致的检查方法。改本文件走阶段 `README.md` 的“合同变更”。

依据：`02_requirements/09`§9；`03_content/10`§1、§2；`05_technology/01`§8.1“路径”一行；`06_data/04`§8.2 末段（DEC-2026-107）；`docs/architecture/world-projection.md`§1、§2。本文件只写结构，取值读设计文档原文。

谁用它：P1-D02 写烘焙工具 `shj-mapbake`，P1-D03 录青丘外围 W01，P1-A02 在服务端加载烘焙产物，P1-C07、P1-C08 在客户端预测与渲染时加载同一份产物。

## 1. 目录

```text
data/maps/
  README.md                      本文件
  <地图ID>/map.yaml              地图源文件（手写或由白盒坐标表录入），进 git
  prop_footprints.yaml           摆件与地标的实体占地表（第 2.7 节，P2-D18），进 git
  test_range/map.yaml            试验场默认场地（100 米见方平地，map_type: TEST_RANGE，第 2.8 节）
  test_s05_square/               P1-S05 样例地图（20 米见方）
    map.yaml
    expected.bake.json           期望烘焙结果（逐字节）
    expected.probes.json         期望探针结果（第 5 节），由 map.yaml 烘焙生成，不是烘焙的输入
dist/maps/<地图ID>/              make maps 的输出（P1-D02），不进 git
  map.bake.json                  烘焙产物
  map.probes.json                探针
```

- 地图 ID 就是配置 `world/maps` 的 `map_id`，按 `data/README.md`§4 小写（DEC-2026-081）：白盒坐标表的 `W01` 在这里是 `w01`，目录是 `data/maps/w01/`。
- `test_` 开头的地图是测试样例，只供测试读；配置里任何字段引用它都被 data-check 拒绝。例外是标了 `map_type: TEST_RANGE` 的试验场场地（第 2.8 节）：配置同样不能引用它，但游戏服加载它、`make maps` 对它跑全部规则。
- Schema：`data/schema/maps/map.schema.yaml`；占地表 `data/schema/maps/prop_footprints.schema.yaml`。`make data-check` 校验每个地图源文件（第 2.5 节）以及配置对地图点位、区域的引用（第 6 节）。

## 2. 地图源文件 `map.yaml`

YAML 写法限制与配置文件相同（`data/README.md`§3：一个文档、无锚点别名、无重复键、键是字符串）。

### 2.1 坐标

- 单位米，`x` 向东、`y` 向北，原点在地图西南角（world-projection.md §1）。地图范围是 `[0, size_m.x_m] × [0, size_m.y_m]`，外沿本身是不可越界的边界，不另画阻挡（`03_content/10`§1）。
- 坐标写十进制数，最多三位小数（精确到毫米），不能为负；读入时换成整数毫米，之后一切判定都用整数毫米。`size_m` 必须是 0.5 的倍数（网格要铺满）。
- 点：`[x, y]`。多边形：顶点列表 `[[x1, y1], [x2, y2], …]`，至少 3 个顶点，按顺序首尾相连，**不重复写首顶点**；顺时针、逆时针都可以，烘焙时统一成逆时针。圆：`{x_m, y_m, radius_m}`。
- 设计文档白盒表的 `ID(x,y,r)` 对应点位对象的 `x_m`、`y_m`、`radius_m`；`BLK-ID[(x1,y1),…]` 对应 `blockers` 的一项，ID 转小写下划线（`BLK-QH-01` → `blk_qh_01`）。

### 2.2 顶层字段

| 字段 | 必填 | 说明 |
|---|---|---|
| `map_id` | 是 | 与目录名相同 |
| `format_version` | 是 | 本格式的版本，现为 `1` |
| `navmesh_version` | 是 | 正整数。几何（阻挡、地图范围）一改就加一；配置 `world/maps.navmesh_version` 必须等于它（第 6 节） |
| `sources` | 是 | 取值出处（文档编号与节号），同配置文件 |
| `size_m` | 是 | `{x_m, y_m}`，地图东西、南北的长度 |
| `map_type` | 否 | 地图类型。不写是普通地图；`TEST_RANGE` 是试验场场地（第 2.8 节） |
| `camera_zoom` | 否 | 场景镜头系数，默认 `1`，不低于 `0.6`，两位小数（第 3 节） |
| `camera_zones` | 否 | 场地镜头区域（第 3 节） |
| `ground` | 否 | 地表材质层（第 3.1 节，DEC-2026-149） |
| `blockers` | 是 | 阻挡多边形（L1） |
| `safe_zones` | 是 | 安全区 |
| `spawn_points` | 是 | 玩家出生点 |
| `respawn_points` | 是 | 复活点 |
| `spawn_circles` | 是 | 刷新池圆（L3），`world/spawn_groups.points` 引用它 |
| `routes` | 是 | 路线折线 |
| `markers` | 否 | 其他点位：出口、撤离点、精英点、妖王场地、洞天入口、渡劫台、地标、NPC 站位、交互点 |
| `props` | 否 | 摆件（第 2.6 节）：只有画面；美术件在占地表（第 2.7 节）里的才阻挡 |
| `probe_segments` | 否 | 手选探针线段（第 5.1 节，DEC-2026-111①）：每项 `{name, a, b}`，`name` 写法同对象 ID、在本列表内唯一（不与对象 ID 共用命名空间），`a`、`b` 是两端点 `[x, y]`（米）。只写端点，`blocked` 由烘焙工具算 |

没有的对象写空列表。表里没列的键一律拒绝。

### 2.3 对象

每个对象都有 `id`：小写 ASCII，`[a-z][a-z0-9_.-]*`，**在整张地图内唯一**（跨所有类型，DEC-2026-107③）。配置只写 `map_id` 加这个 ID，坐标和几何只写在这里。

| 列表 | 字段 | 说明 |
|---|---|---|
| `blockers[]` | `id`、`polygon` | 内部为 L1 不可通行区（墙、深水、悬崖、炉体） |
| `safe_zones[]` | `id`、`polygon` 或 `circle`（二选一）、`projectile_rule`、`summon_rule`、`enter_exit_notice_key` | DEC-2026-082 的 `safe_zones` 归到地图名下（DEC-2026-107③）；原字段 `zone_id` 即这里的 `id`。`projectile_rule`、`summon_rule` 现只有 `VOID_ON_ENTER`（`09`§3.1“任何攻击、投射物、召唤物和持续区域进入安全区立即失效”，草案码）；`enter_exit_notice_key` 是本地化键 |
| `spawn_points[]` | `id`、`x_m`、`y_m`、`radius_m`、`rotation_deg` | 玩家出生点；`rotation_deg` 为 0–359 的整数，0 朝东、逆时针增加（与协议 `Direction` 同一约定，`proto/shj/v1/common_types.proto`） |
| `respawn_points[]` | 同上，另有可选 `name_key` | 复活点。`name_key`（DEC-2026-131②，合同变更）是复活点名称的本地化键，写法同其他文案键（小写、带点，如 `loc.world.respawn.respawn_qh`）；没写时客户端回退“就近复活点”。烘焙产物原样带出（没写则没有该键）；`make data-check` 在有文案表时核对键存在（CFG-X-MAP-REFS） |
| `spawn_circles[]` | `id`、`x_m`、`y_m`、`radius_m`、`enabled?`、`dev_only?`、`tutorial?` | 刷新池的刷怪圆。`dev_only: true` 是只在 dev/test 加载的开发练功点（引用它的刷新池必须标 `dev_only`、`environment_scope` 只含 dev/test，CFG-CHK-025）：与正式刷怪圆一样守营地间距规则（ISS-304，2026-12-15 起），烘焙产物原样带出（没写则没有该键），客户端正式构建的小地图不画。`tutorial: true` 是教学专用刷怪圆（ISS-330，总指挥 2026-12-25）：离安全区边缘只守 `WORLD-MAP-RULES-V1/map_rules.tutorial_spawn_safe_zone_gap_m`，不守普通怪的间距，烘焙产物不带这个键 |
| `routes[]` | `id`、`route_type`、`points`（至少 2 个点）、`enabled?` | `route_type`：`MAIN_LOOP` 主环路、`PATROL` 巡线、`PATH` 其他路径（草案码） |
| `markers[]` | `id`、`marker_type`、`x_m`、`y_m`、`radius_m`、`enabled?`、`art_id?`、`facing_deg?` | `art_id`：可选，点位的美术资源 ID（资源 ID 写法，如地标图 `ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001`），只影响画面；`make data-check` 在有资源清单时核对它在清单里（CFG-X-MAP-REFS），`make assets` 把它收进资源包。`facing_deg`：可选，朝向（NPC 站位面朝的方向，DEC-173 v3），整数度 0–359，0 朝东、逆时针增加，与 `rotation_deg` 和协议 `Direction` 同一约定（×1000 即 `angle_mdeg`）。`marker_type`：`GATE` 区域出口、`EXTRACTION` 撤离点、`ELITE` 精英点、`BOSS_ARENA` 妖王场地、`CAVE_ENTRANCE` 洞天入口、`TRIBULATION` 渡劫台、`LANDMARK` 地标、`NPC` NPC 站位、`INTERACT` 交互点、`VIEWPOINT` 观景点、`NARRATIVE` 叙事点、`EVENT` 事件点（草案码，取自 `03_content/10` 的对象类别） |
| `camera_zones[]` | `id`、`polygon` 或 `circle`、`zoom` | 第 3 节 |

`enabled` 默认 `true`。写 `false` 的对象只录位置、本阶段不启用（P1-D03 的精英点、稀有巡线等），烘焙照样带出，运行时不使用。

### 2.4 类型名

跨表校验和烘焙产物用列表名作对象类型：`blockers`、`safe_zones`、`spawn_points`、`respawn_points`、`spawn_circles`、`routes`、`camera_zones`、`props`；`markers` 按 `marker_type` 细分为 `markers/<marker_type>`，如 `markers/EXTRACTION`。

### 2.5 data-check 检查什么

`make data-check`（`shj-cfg check`）对每个 `data/maps/*/map.yaml`：

1. 通过 Schema（必填、类型、多余键、坐标精度、`camera_zoom ≥ 0.6`、`ground` 的材质枚举与 `width_m > 0`、`props` 的单件与成排二选一、`spacing_m > 0`）；
2. `map_id` 等于目录名；
3. 对象 ID 在整张地图内唯一；
4. 占地表 `data/maps/prop_footprints.yaml` 通过它的 Schema（第 2.7 节）；
5. 目录里有 `expected.bake.json`、`expected.probes.json` 时：其 `source_hash` 等于本源文件的哈希，`content_hash` 与文件内容一致，文件是规范 JSON（改了源文件忘了更新期望文件即失败）。

几何本身的检查（多边形自相交、顶点越界、点位落在阻挡里、可达性、距离规则）由烘焙工具做（P1-D02）。可达性按 DEC-2026-111②：0.5 米网格八邻接、斜走不切角，地图内所有出生点、复活点两两可达，失败时报出两个点的 ID；`enabled: false` 的对象只做边界检查（DEC-2026-111④）。

占地检查（`MAP-FOOTPRINT`，所有地图都做，只看 `enabled` 的对象）：依据 `docs/architecture/world-projection.md` §4“需要留出玩法空间的地方不要被建筑主体占住”。

- 占地对象：`markers` 里 `marker_type` 为 `LANDMARK`（地标）、`TRIBULATION`（渡劫台）的点位，占地范围取它的圆。`BOSS_ARENA`（妖王场地）是战斗区域标记、不是占地对象，场地内放妖王刷怪圆（ISS-337⑥，总指挥 2026-12-26）。
- 玩法空间：刷新圆（`spawn_circles`）、撤离读条圈（`markers/EXTRACTION`）、NPC 站位（`markers/NPC`）、出生点与复活点（`spawn_points`、`respawn_points`，取各自的圆）。刷怪带圈（另有刷新圆以 `<带 ID>_<编号>` 挂在它下面的那个圆，如 `sp_qh_c` 之于 `sp_qh_c_01`）只做小地图展示，不算玩法空间，营地间距也不查它，改查带下的固定点（ISS-371c，总指挥 2026-12-28）；带圈必须框住每个固定点并留 `WORLD-MAP-RULES-V1/map_rules.spawn_band_point_margin_m` 余量（CFG-X-SPAWN-BAND）。
- 占地对象的圆不得与任何玩法空间的圆重叠，两个占地对象的圆之间也不得重叠；圆心距小于两半径之和算重叠，恰好相切不算。失败时报出两个对象 ID。

距离类规则（参数集 `world/params/WORLD-MAP-RULES-V1`，`test_` 地图默认关闭）：

| 规则 | 检查 | 参数 |
|---|---|---|
| `MAP-SPAWN-SAFE` | 启用刷新圆边缘到每个安全区边缘不小于下限 | `map_rules.spawn_circle_safe_zone_gap_m`（`03_content/10`§6） |
| `MAP-BLOCKER-LOOP` | 阻挡多边形到启用主环路不小于下限 | `map_rules.blocker_main_loop_gap_m`（`03_content/10`§6） |
| `MAP-CAMP-WALK` | 每个出生点到最近的启用刷新圆圆心的步行时间不超过上限 | `map_rules.camp_to_pool_walk_max_ms`（`02_requirements/09`§3.1） |
| `MAP-EXTRACT-WALK` | 每个启用刷新圆圆心到最近的启用撤离点的步行时间不超过上限 | `map_rules.pool_to_extraction_walk_max_ms`（`02_requirements/09`§3.1） |

步行时间在导航网格上量：与可达性同一套走法，正交一步 500 毫米、斜走一步 707 毫米，格心到格心；步行距离（毫米）×1000 ≤ 上限（毫秒）× `CLASS-BASE-STATS-V1.base_move_speed_mm_s` 即通过。地图没有启用的刷新圆（或撤离点）时，对应规则无可量之物，不报。

### 2.6 摆件 `props`（DEC-173，D 线 2026-12-17 合同）

摆件是只为画面摆的美术件：帐篷、木栅、松树、岩石、草丛、出口门等。默认**不阻挡、不进导航网格、不参加任何检查和玩法**（占地检查、距离规则、探针都不读它），服务端加载烘焙产物时可以忽略 `props`。例外（P2-D18）：美术件列在占地表（第 2.7 节）里的摆件烘焙成阻挡，和其他阻挡一样进边表、网格和全部检查。要玩法就用 `markers`。摆件一律写 `props`（山海城 2026-12-17、W02 2026-12-18 已把原来用 `markers` 加 `enabled: false` 记的 `deco_*` 摆件改写成 `props`）。

```yaml
props:
  # 单件
  - {id: qh_tent_ne, art_id: ENV_W01CAMP_TENTA_LANDMARK_V001, x_m: 44, y_m: 45}
  # 可选 mirror: true：图片水平镜像
  - {id: qh_gate_city, art_id: ENV_GATEQHCITY_DEFAULT_LANDMARK_V001, x_m: 14, y_m: 38, mirror: true}
  # 成排：沿折线等距摆（木栅、一排芦苇……）
  - {id: qh_fence_nw, art_id: ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001, along: [[10, 44], [10, 48], [26, 48]], spacing_m: 4,
     corner_art_id: ENV_W01CAMP_FENCECORNER_LANDMARK_V001}
```

| 字段 | 说明 |
|---|---|
| `id` | 对象 ID，与其他对象共用地图内的 ID 空间（第 2.3 节） |
| `art_id` | 资源 ID；`make data-check` 在有资源清单时核对它在清单里（CFG-X-MAP-REFS），`make assets` 把它收进资源包 |
| `x_m`、`y_m` | 单件的位置（脚底锚点对应的世界坐标），与 `along` 二选一 |
| `mirror` | 可选，只用于单件：`true` 时图片水平镜像，默认 `false` |
| `along` | 成排的折线，至少 2 个点，与 `x_m`、`y_m` 二选一 |
| `spacing_m` | 成排必填，`> 0`：相邻两件的间距 |
| `corner_art_id` | 可选，只用于成排：每个中间顶点放一件转角件 |

成排的展开规则（烘焙工具做，客户端只读展开结果）：

1. 折线总长 `L`（各段长度取整到毫米后相加），放 `floor(L / spacing)` 件，第 `k` 件（从 0 数）在弧长 `(k + ½) × spacing` 处，也就是从起点半个间距开始，每件都整个落在折线上。坐标按段内线性插值，四舍五入到毫米。
2. 一件所在的那段主要是南北走向（`|Δy| > |Δx|`）时自动 `mirror: true`，主要是东西走向（含正好 45°）时 `mirror: false`。
3. 写了 `corner_art_id` 时每个中间顶点放一件转角件，`mirror: false`。
4. 展开后的 ID 是 `<id>#<n>`，`n` 从 1 起，按弧长顺序编号，转角件和直段件一起编（同一弧长直段件在前）。
5. 展开不出一件（折线比一个间距还短）是错误。

镜像规则的依据（`docs/architecture/world-projection.md` §2）：屏幕 x = (x − y) × 30、屏幕 y = −(x + y) × 15，向东一米在屏幕上是右上 (30, −15)，向北一米是左上 (−30, −15)，两者正好互为水平镜像。所以按东西轴画的直段图水平镜像后就沿南北走向，不用另画一张；同理，按东西轴画的门（如 `ENV_GATEQHCITY…` 占地 7.2×2.4，门道南北向）镜像后门道变东西向。代价是光照方向跟着镜像（左上光变右上光），细长件看不出来，体量大的件要另画南北版本时用新的资源 ID。斜着走的段（不是正东西、正南北）没有对应的图，展开时按主方向取镜像，摆木栅这类件请把折线画成东西、南北的直角折线。

### 2.7 实体摆件：占地表 `prop_footprints.yaml`（P2-D18，总指挥 2026-12-17）

`data/maps/prop_footprints.yaml` 按 `art_id` 写美术件的实体占地。地图里 `art_id` 在表里的**摆件**和**启用的标记**（`enabled` 不为 `false` 且带 `art_id`，如山海城的功能建筑 LANDMARK）烘焙时各变成一块阻挡，ID 为 `prop:<摆件或标记 ID>`（成排件是 `prop:<id>#<n>`），按 ID 字节序接在源文件 `blockers` 之后，进阻挡边表（第 4.4 节）和导航网格，服务端判定、客户端移动预测、可达性和距离规则都照常读。表里没有的美术件照旧只有画面。`make maps`、游戏服务端（进程内烘焙）与 `make data-check`（CFG-X-MAP-BAKE）读同一份表；目录里没有这个文件时没有实体摆件。

```yaml
format_version: 1
footprints:
  - {art_id: ENV_W01CAMP_TENTA_LANDMARK_V001, shape: rect, size_m: [6, 4]}
  - {art_id: ENV_TOWN01_FORGE_LANDMARK_V001, shape: rect, size_m: [7, 5], offset_m: [-3.5, 0]}
  - {art_id: ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001, shape: strip, thickness_m: 0.4}
  - {art_id: ENV_W01CAMP_FENCECORNER_LANDMARK_V001, shape: corner, arm_m: 1, thickness_m: 0.4}
```

| `shape` | 字段 | 阻挡多边形 |
|---|---|---|
| `rect` | `size_m: [东, 北]`，可选 `offset_m: [东, 北]` | 以“锚点 + 偏移”为中心的轴对齐矩形。锚点不在占地中心的件（山海城服务建筑的锚点在门所在的边上）用 `offset_m`。`mirror: true` 的件东北两轴互换，偏移也互换（第 2.6 节的镜像规则）。单件、成排件、标记都可以用 |
| `strip` | `thickness_m` | 只用于成排的直段件：沿该件所在的段、长度等于 `spacing_m`（从弧长 `(k+½)·spacing − ½·spacing` 到 `+½·spacing`，相邻件首尾相接）、厚 `thickness_m` 的细条。段必须正东西或正南北，斜段是烘焙错误 |
| `corner` | `arm_m`、`thickness_m` | 只用于成排的转角件：从顶点沿进、出两段各伸 `arm_m`、厚 `thickness_m` 的 L 形，外角补满。两段必须一东西一南北、成直角，否则烘焙错误 |

- 长度换毫米同第 4.2 节（十进制精确），半厚、半长取整到毫米（向下）。
- 尺寸取 `art/map_landmarks/BATCH.md` 与 `data/assets/landmark_fits.yaml` 行尾注释的“占地 东×北”；木栅细条统一 0.4 米厚。
- 现在列入的件：w01 营地木栅（直段 `strip`、转角 `corner`）、帐篷两种、驿棚、补给、火塘；山海城屋舍两种、摊位两种、巷口门，以及十处功能建筑（山海碑、书院、议事堂、观星台、市场、仓库、城内工坊、驿站、宗门登记、天阙）；黑水泽泽畔寨吊脚木棚、摊棚、火盆与玄蛇碑（2026-12-18）。
- 不列入（不挡路）：树、草、灌丛、岩石（贴崖摆，崖面已是阻挡）、街灯、盆栽、营地复活地印与驿路界台（平板）、出口门与城门（门墩由城墙阻挡管）、城墙件（城墙另有阻挡）、归命地印（5×5 地印，可走）、昆仑主门（身后城墙阻挡已封住）。
- 实体摆件和其他阻挡守同样的规则：营地木栅内、城墙内不留 <2.5 米死缝（不够宽的缝用 ID 以 `pfill_` 开头的补缝阻挡填实），门前 6×6 空地、城门缺口保持可走，出生点、复活点、NPC 站位、出口、门前空地按游戏的碰撞半径（`WORLD-RUNTIME-V1.world_runtime.body_radius_m`）从出生点可达（`mapbake` 的 `maps_propblock_test`）。
- 画法：ID 以 `prop:` 开头的阻挡（实体摆件）和以 `pfill_` 开头的阻挡（摆件补缝，藏在摆件背后或之间）由摆件美术表现，客户端不把它们画成岩台或矮石台；移动判定、寻路、小地图照常读它们。
- 改表或改实体摆件的位置就是改几何：`navmesh_version` 加一，`stage_scope` 的哈希一起更新（第 2.2 节）。

### 2.8 地图类型 `map_type`：试验场场地（P1-D15 后续，总指挥 2026-12-29）

`map_type: TEST_RANGE` 标明这张图是试验场的场地，不是玩家的世界地图。现在只有 `test_range`（试验场默认场地，开场不带 `map_id` 时用它）。

- 烘焙产物原样带出 `map_type`（不写则没有该键，已有地图的哈希不变）；`map_id` 就是目录名，不带实例后缀 `#rN`。
- 游戏服（`worldload`）照常烘焙并加载它，但只拿它开私有试验场：不开公共线路，不进运行地图表、地图视图（区域、地点、界碑）、传送路线、健康检查的地图列表与落点表。过滤按类型，不按地图 ID。
- 配置不能引用它：`world/maps`、`world/portals` 等引用 `test_` 地图本来就被拒绝，另外 `world/maps` 指向任何 `TEST_RANGE` 地图都被 CFG-X-MAP-REFS 拒绝（不论 ID）。它没有 `world/maps` 行，所以没有场景类型、区域与刷新池。
- 规则：`make maps`、`make data-check` 对它跑全部烘焙规则（含距离类规则，不因 `test_` 前缀关掉）；它的烘焙产物哈希固定在 `data/schema/_common/stage_scope.yaml` 的 `range_maps`（与 `maps` 同一写法，CFG-X-MAP-BAKE 检查；`range_maps` 只收 `TEST_RANGE` 地图，`maps` 不收）。
- 场地尺寸只写在 `size_m`；试验场进场点与木桩按它的第一个出生点摆。

## 3. 场景镜头系数

只影响画面，服务端不读（world-projection.md §2）。

- `camera_zoom`：地图级系数，默认 `1`，不低于 `0.6`，最多两位小数。
- `camera_zones[]`：场地区域（首领场地等），每项一个圆或多边形加系数 `zoom`（同样不低于 `0.6`）。角色脚底位置落在某个区域内（含边界）时用该区域的系数；同时落在几个区域里时取列表里靠前的那个；都不在时用 `camera_zoom`。区域不能越出地图范围（P1-D02 检查）。
- 同一场地所有玩家、所有设备用同一个系数，玩家不能自己拉远；切换在 `sceneZoomTransitionMs` 内平滑过渡（客户端渲染常量）。

### 3.1 地表材质层 `ground`（DEC-2026-149）

只供客户端铺贴地面，**服务端判定不读**：不影响阻挡、网格、可站立、安全区、移动速度或任何结算。

```yaml
ground:
  default: grass            # 默认材质，缺省 grass
  areas:                    # 带材质的多边形，米制坐标，写法同 2.1（顶点不重复首点）
    - {material: stone, polygon: [[10, 28], [28, 46], [46, 28], [28, 10]]}
  paths:                    # 带宽度的折线，宽度是整条带宽
    - {material: dirt, width_m: 3, points: [[42, 35], [86, 30], [112, 58]]}
```

- 材质枚举：`grass`、`dirt`、`stone`、`shallow_water`，以及城市铺地 `street`（街面）、`plaza`（广场）、`courtyard`（坊院）、`verge`（路肩）（P2-D17，山海城铺地图集 `ENV_TOWN01_CITY_ATLAS_V001`），以及黑水泽沼泽地表 `dry`（干土）、`mud`（泥滩）、`bank`（堤岸土路）、`bog`（深泽烂泥）、`deep`（深水）、`plank`（铺板路，可走、不减速，图集第 6 行，与浅水、堤岸、干土、泥滩有过渡格）（w02，图集 `ENV_W02_MARSH_ATLAS_V001`），以及赤炎山火山地表 `ash`（灰烬土）、`cinder`（赤渣路）、`basalt`（玄武岩面）、`crust`（冷凝熔壳，可走无伤）、`magma`（活熔岩，只铺在阻挡内）、`rift`（熔隙，只铺在服务端伤害区上）、`slab`（关前石板）（w03，图集待画，暂定 `ENV_W03_VOLCANO_ATLAS_V001`）；Schema 与解析都拒绝别的值。城市铺地、沼泽地表与火山地表同样只供客户端，服务端判定不读；客户端不认识的材质按默认材质画。
- `areas[]`：`{material, polygon}`，多边形至少 3 个顶点。`paths[]`：`{material, width_m, points}`，`width_m` 大于 0，`points` 至少 2 个点。三者都不带 `id`，不进对象 ID 命名空间。
- 铺贴顺序：先用 `default` 铺满，再按 `areas`、`paths` 列表顺序依次覆盖（后写的在上）。
- 检查（烘焙工具，`MAP-GROUND`）：多边形顶点和路线点都在地图范围内，多边形不自交、不退化；材质合法与宽度大于 0 由 Schema 与解析拒绝。路线带的两侧边缘允许越出地图外沿（只检查点列）。
- 没写 `ground` 的地图，烘焙产物没有 `ground` 键（已有产物哈希不变）。写了它，内容哈希随之改变，但这一层不是几何，`navmesh_version` 不变。
- **有玩法意义的地表（如 P2 深泽减速区）需服务端判定时另开字段，不复用本层。**

## 4. 烘焙产物 `map.bake.json`

由 `shj-mapbake` 从 `map.yaml` 生成，服务端（P1-A02）与客户端（P1-C07、P1-C08）读同一份文件，谁也不再读源文件。

### 4.1 文件格式

规范 JSON（`data/README.md`§7 第 1 条的写法：键按 UTF-8 字节序、无多余空白、整数十进制），末尾一个换行。同一源文件烘焙两次，输出逐字节相同。产物里除 `camera_zoom` 与 `camera_zones[].zoom`（原样带出的小数）外全是整数毫米、字符串和布尔。

### 4.2 字段

| 字段 | 内容 |
|---|---|
| `bake_format` | 本格式版本，现为 `1` |
| `map_id`、`navmesh_version` | 照抄源文件 |
| `source_hash` | 源文件哈希：按 `data/README.md`§7 第 1、2 条，把 `map.yaml` 解析后的树写成规范 JSON 再取 SHA-256（64 位小写十六进制）。注释和缩进不影响它 |
| `size_mm` | `{x_mm, y_mm}` |
| `grid` | 导航网格，见 4.3 |
| `blockers[]` | 阻挡边表，见 4.4 |
| `camera_zoom` | 源文件的值；没写为 `1` |
| `camera_zones[]` | `{id, zoom, circle_mm: {x_mm, y_mm, radius_mm}}` 或 `{id, zoom, polygon_mm: [[x, y], …]}` |
| `ground` | 可选：源文件写了才有。`{default, areas: [{material, polygon_mm: [[x, y], …]}], paths: [{material, width_mm, points_mm: [[x, y], …]}]}`；`default` 缺省补成 `"grass"`，`areas`、`paths` 总是数组；多边形转逆时针，路线保持点序；只供客户端铺贴（第 3.1 节） |
| `safe_zones[]` | `{id, circle_mm 或 polygon_mm, projectile_rule, summon_rule, enter_exit_notice_key}` |
| `spawn_points[]`、`respawn_points[]` | `{id, x_mm, y_mm, radius_mm, rotation_deg}`；复活点源文件写了 `name_key` 时多一个 `name_key`（字符串），没写则没有 |
| `spawn_circles[]` | `{id, x_mm, y_mm, radius_mm, enabled}` |
| `routes[]` | `{id, route_type, enabled, points_mm: [[x, y], …]}` |
| `markers[]` | `{id, marker_type, enabled, x_mm, y_mm, radius_mm}`；源文件写了 `art_id` 时多一个 `art_id`（字符串），没写则没有该键；写了 `facing_deg` 时多一个 `facing_deg`（整数度），没写则没有该键 |
| `props[]` | 可选：源文件有摆件才有。展开后的每一件 `{id, art_id, x_mm, y_mm, mirror}`（第 2.6 节），单件的 `id` 照抄，成排的是 `<id>#<n>`；按源 `id`（字节序）再按件号 `n` 排序，与源文件里的顺序无关。只供客户端画，服务端可以忽略（实体摆件的阻挡已在 `blockers[]` 里） |
| `content_hash` | 去掉 `content_hash` 键后整份产物的规范 JSON 的 SHA-256 |

- 除 `props` 外，所有列表保持源文件里的顺序；`blockers` 是源文件的阻挡在前、实体摆件的 `prop:*` 阻挡（第 2.7 节）按 ID 字节序在后；`enabled` 一律写出（默认 `true`）。
- 所有多边形（`polygon_mm` 和阻挡）都转成逆时针：源文件是顺时针时保留首顶点、其余顶点倒序。
- 米换毫米是十进制精确换算（`3.5` → `3500`），不经浮点。
- 加载时必须重算 `content_hash`，并在能拿到源文件时（开发环境、测试、data-check）核对 `source_hash`；任一不符拒绝加载，不退回旧产物（P1-A02）。

### 4.3 导航网格（0.5 米可走位图）

- 格边长 `cell_mm = 500`；`cols = size_mm.x_mm / 500`，`rows = size_mm.y_mm / 500`。格 `(c, r)` 覆盖 `[500c, 500c+500) × [500r, 500r+500)` 毫米，格心 `(500c+250, 500r+250)`。
- `grid.walkable` 是 `rows` 个字符串，第 `r` 个字符串是第 `r` 行（**自南向北**，第 0 行贴着南边），其中第 `c` 个字符是格 `(c, r)`：`.` 可走，`#` 不可走。直接打开文件看，图是上下颠倒的。
- 一格可走，当且仅当格心按 4.5 的判定可站立。
- 网格只用来寻路（A*、可达性、怪物导航）。“能不能站在这里”“这一步能不能走”的最终判定一律用 4.4 的边表按 4.5 算，不用网格；网格上找到的路径要用边表逐段复核（`05_technology/01`§8.1）。

### 4.4 阻挡边表

`blockers[]` 每项：`{id, bbox_mm: [min_x, min_y, max_x, max_y], edges_mm: [[x1, y1, x2, y2], …]}`。第 `i` 条边从逆时针第 `i` 个顶点连到第 `i+1` 个（最后一条回到第 0 个），所以多边形内部在每条边的左侧。地图外沿不在边表里，按 4.5 单独判定。

### 4.5 判定（服务端与客户端必须一样）

全部用整数毫米，不用浮点：

- **可站立**：点在地图范围内（`0 ≤ x ≤ x_mm`、`0 ≤ y ≤ y_mm`），并且不在任何阻挡多边形的内部或边上。内部按奇偶规则：从点向东的射线与边相交奇数次为内部；对边 `(a, b)`，当 `(a.y > p.y) ≠ (b.y > p.y)` 时，若 `(p.x − a.x)(b.y − a.y)` 与 `(p.y − a.y)(b.x − a.x)` 比较满足“点在交点西侧”（`b.y > a.y` 时前者小于后者，否则前者大于后者）则翻转一次。点在某条边上（叉积为 0 且在两端点的包围盒内）直接算不可站立。
- **线段被挡**：两端点有一个不可站立，或线段与任一阻挡边相交；相交包含擦过顶点、与边共线重叠、端点落在边上（边界算阻挡）。
- **安全区**：点在安全区内，当且仅当点在圆内（到圆心距离的平方不大于半径的平方）或在多边形内部或边上（同上面的奇偶规则，边上算内）。边界算在区内，与烘焙器和镜头区一致。
- 坐标最大约 22 万毫米，叉积在 int64 内不会溢出。
- 以上判定的唯一实现是 `server/internal/rules/geom`；烘焙器（`gamedata/mapbake`）与世界运行时（`world/mapdata`）都调用它，不各写一份。

## 5. 服务端与客户端阻挡轮廓差异不超过 0.25 米的检查方法

`03_content/10`§2 对 L1 阻挡要求“服务端与客户端轮廓差异不超过 0.25m”。两端用同一份烘焙产物、同一条判定，检查分三步：

1. **同一份数据**：两端加载同一个 `map.bake.json` 并各自重算 `content_hash`，与文件里的值一致（P1-A02、P1-C07 的加载测试）。边表一致，轮廓差异按定义为 0。
2. **同一条判定（探针）**：烘焙工具对每张地图另写 `map.probes.json`；样例地图的期望值是 `expected.probes.json`。服务端（Go）与客户端（TypeScript）各写一个测试，加载产物，对每个探针点算“可站立”、对每条探针线段算“被挡”，结果必须与文件逐条相同。探针在每条阻挡边两侧 0.25 米、沿边每 0.25 米一对，任一端的判定轮廓偏出 0.25 米都会让某个探针翻转。
3. **画出来的轮廓**：客户端画在屏幕上的阻挡轮廓（白盒调试层，以及以后美术交付的碰撞轮廓）与边表之间的双向豪斯多夫距离不超过 250 毫米：把两条轮廓各按每 250 毫米取点，取每点到另一条轮廓的最短距离，两个方向的最大值都不超过 250 毫米。白盒直接按边表画，距离为 0；美术轮廓由 E 线交付时按此检查。

导航网格不受 0.25 米约束：它只用于寻路，斜边处的阶梯最多偏出半格对角线（约 0.354 米），所以第 4.3 节规定最终判定只用边表。

### 5.1 探针文件 `map.probes.json`

规范 JSON，末尾一个换行：

| 字段 | 内容 |
|---|---|
| `map_id`、`source_hash` | 同烘焙产物 |
| `probe_mm` | `250` |
| `points[]` | `{blocker_id, edge, k, side, x_mm, y_mm, standable}` |
| `segments[]` | `{name, a_mm: [x, y], b_mm: [x, y], blocked}` |

`points` 的生成：按阻挡顺序、边的顺序（4.4 的逆时针编号），边从 `A` 到 `B`、长 `L = √(dx² + dy²)`（双精度），对 `k = 1, 2, …` 只要 `250k ≤ L − 250`：基点 `A + (B − A)·(250k / L)`，外法向 `(dy, −dx) / L`；`side=out` 点为基点加 250 毫米外法向，`side=in` 点为基点减 250 毫米外法向，两个坐标各自四舍五入到整毫米（0.5 远离零进位，同 Go `math.Round`）。`standable` 按 4.5 算，不预设：内侧点通常不可站立、外侧点通常可站立，靠近别的阻挡或地图外沿时以判定为准。离顶点不足 0.25 米的位置不取探针（凹角处两侧都可能在阻挡里）。

`segments` 是源文件 `probe_segments` 里手挑的线段，按源文件顺序，端点换成毫米，`blocked` 按 4.5 算（DEC-2026-111①）；没写 `probe_segments` 时为空列表。样例地图覆盖穿过、擦角、贴边平行、端点落在边上，以及畅通的对照（P1-A02 的四种情况）。

`expected.probes.json`、`expected.bake.json` 是烘焙结果的期望值，只用来比对，烘焙工具不读它们。改了 `probe_segments` 也就改了源文件哈希，两份期望文件都要重新生成。

## 6. 配置与地图源文件的对应（DEC-2026-107③）

配置只写 `map_id` 和点位、区域 ID，Schema 在字段上用 `x-map-ref: <对象类型>` 声明，ID 按同一行的 `map_id` 到那张地图里找：

| 配置字段 | 对象类型 |
|---|---|
| `world/maps.respawn_refs[]` | `respawn_points` |
| `world/maps.extraction_refs[]` | `markers/EXTRACTION` |
| `world/spawn_groups.points[]` | `spawn_circles` |

data-check 的 `CFG-X-MAP-REFS`：引用的 ID 必须存在、类型匹配，所在行的 `map_id` 不为空且有地图源文件，不是 `test_` 样例；`world/maps` 的每一行必须有对应的地图源文件，`navmesh_version` 相等，`bounds_m` 等于 `{min_x: 0, min_y: 0, max_x: size_m.x_m, max_y: size_m.y_m}`。以后别的表要引用点位，照样在 Schema 上加 `x-map-ref`。

CFG-CHK-009 的点位部分（复活点、撤离点在地图范围内，且不与该图刷新池的刷怪圆重叠，`06_data/04`§8.2 末段）同样按 ID 到地图源文件取坐标。两项检查都只在 `shj-cfg check` 读入 `data/maps` 时运行；游戏服的配置加载器不读地图源文件，跳过它们（它读烘焙产物，第 4.2 节）。

`world/instance_rules.entry_point_ref`、`respawn_point_ref` 指向哪类点位文档未定（`06_data/04`§8.2 DEC-2026-082 段“待确认”），该表也没有 `map_id`；P4 录洞天时再接入（ISS-140）。

## 7. 样例地图 `test_s05_square`

20 米见方，手写。两块阻挡：轴对齐矩形 `blk_wall`（顶点在格线上，网格与多边形重合）与故意按顺时针写的直角三角形 `blk_rock`（烘焙后逆时针；斜边上有 8 个格心，按“边界算阻挡”标为不可走）；多边形安全区 `safe_camp` 与圆形安全区 `safe_shrine`；出生点、复活点、刷新池圆、主环路各一；撤离点与一个未启用的精英点；不写 `camera_zoom`（产物按 1 写入）、两块镜头区域（圆、多边形各一）。

期望结果：`expected.bake.json`（40×40 网格，不可走 132 格：矩形 8×12 格、三角形 36 格）与 `expected.probes.json`（254 个探针点、7 条探针线段，线段写在 `map.yaml` 的 `probe_segments`）。D 线的 `shj-mapbake` 对它的输出必须与期望文件逐字节相同（P1-D02）；A 线、C 线用它写加载、判定与寻路测试。本图很小，距离类规则（普通怪出生点距安全边界 18 米等，`09`§3.1）不适用，烘焙工具的这类阈值要能按地图或参数关掉。
