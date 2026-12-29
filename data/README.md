# data：配置合同

归属：D 线（`docs/tasks/README.md`§2）。本文件是合同任务 P0-S05 的交付物，规定配置的目录、表名、文件格式、公共字段、数值类型、引用写法和快照身份。改本文件走阶段 `README.md` 的“合同变更”。

依据：`06_data/04`§1–§8、§10、§10.1、§13、§14、§16；`02_requirements/23`§11.1；DEC-2026-041。本文件只写名字和结构，字段含义和取值读设计文档原文，不在这里抄。

## 1. 目录

```text
data/
  schema/
    _common/                 公共片段：元数据、后缀类型、取整枚举、坐标对象、状态机 ID 清单
    <域>/<表>.schema.yaml    一张表一份机器 Schema
    <域>/examples/           每张表一份合法样例（P0-D04）
    <域>/params/<参数集ID>.schema.yaml   参数集自己的 Schema（可选，第 6 节，P1-S02）
    <域>/params/examples/    每份参数集 Schema 一份合法样例
  config/
    <域>/<表>.yaml           一张表一个文件
    <域>/<表>/*.yaml         表太大时可拆成目录，加载时合并为一张表
    <域>/params/<参数集ID>.yaml   参数集（第 6 节）
    <域>/README.md           本域正式数据由哪个阶段录入（P0-D07）
    release.yaml             发布清单（第 7 节），开发时可以没有
  maps/                      地图源文件 <map_id>/map.yaml 与烘焙产物格式（P1-S05，见 data/maps/README.md）；
                             其 Schema 在 schema/maps/map.schema.yaml（不是配置表，不进配置快照）
```

目录名 = 域 ID 去掉 `CFG-` 后转小写。26 个域（`06_data/04`§2）：

| 目录 | 域 ID | 配置域 | 目录 | 域 ID | 配置域 |
|---|---|---|---|---|---|
| `realm` | CFG-REALM | 境界成长 | `pk` | CFG-PK | PK 死亡 |
| `class` | CFG-CLASS | 门派基础 | `quest` | CFG-QUEST | 任务内容 |
| `skill` | CFG-SKILL | 技能与状态 | `npc` | CFG-NPC | NPC 服务 |
| `combat` | CFG-COMBAT | 战斗全局（含 `builds/`） | `eco` | CFG-ECO | 经济市场 |
| `item` | CFG-ITEM | 物品装备 | `social` | CFG-SOCIAL | 社会系统 |
| `affix` | CFG-AFFIX | 资质词条 | `activity` | CFG-ACTIVITY | 活动 |
| `set` | CFG-SET | 套装唯一 | `commerce` | CFG-COMMERCE | 商业 |
| `prod` | CFG-PROD | 装备生产 | `account` | CFG-ACCOUNT | 账号基础 |
| `soul` | CFG-SOUL | 兽魂 | `achieve` | CFG-ACHIEVE | 成就收藏 |
| `monster` | CFG-MONSTER | 怪物 AI | `govern` | CFG-GOVERN | 举报处罚与反作弊 |
| `loot` | CFG-LOOT | 掉落 | `ux` | CFG-UX | 客户端体验 |
| `world` | CFG-WORLD | 世界地图 | `liveops` | CFG-LIVEOPS | 运营控制 |
| | | | `cross` | CFG-CROSS | 跨服赛事与迁移（只建占位，不补字段） |
| | | | `compliance` | CFG-COMPLIANCE | 合规规则 |

`schema/` 与 `config/` 两棵树的域目录一一对应，各放一个 `.gitkeep` 占位。不新增第 27 个域；工程参数的归属见 ISS-039。

## 2. 表名

1. 表名一律用 `06_data/04` 的名字。§5–§11 用代码格式写出的表名优先（如 `realm_nodes`、`equipment_templates`、`soul_quality_rules`）；§2 里的简称按所在域对上这些表（如 CFG-REALM 的 `nodes` 即 `realm_nodes`，CFG-SOUL 的 `species` 即 `soul_species`，`abilities` 是 `soul_species` 的神通字段组，`mutation` 在 `soul_quality_rules` 里）。§2 列了名字、§5–§11 没有对应表的，按 §2 的名字建表（如 `class/base_stats`）。
2. 专项里的阅读名按 `06_data/04`§2.1 换成本目录表名，字段取并集，取值以专项为准。§2.1 标为“业务数据”或“仿真输入”的不进配置。
3. 表的全名是 `<域目录>/<表名>`，例如 `skill/effects` 与 `set/effects` 是两张表。Schema、错误信息、哈希清单都用全名。
4. 文件名 = 表名：`data/config/<域>/<表名>.yaml`，Schema 为 `data/schema/<域>/<表名>.schema.yaml`。构筑八表多一层：`data/config/combat/builds/<表名>.yaml`。
5. 实例类对象（装备实例 `07`§15.1、兽魂实例 `08`§3、账号 `15`§15）是业务数据，不建配置 Schema。

## 3. 文件格式

一个配置文件只写一张表：

```yaml
table: realm_nodes            # 表名，必须与文件名一致
sources:                      # 取值出处：文档编号与节号，不写原文
  - 02_requirements/06§3
defaults:                     # 可选，只能放第 4 节的元数据键，行内同名键覆盖
  schema_version: 1
rows:
  - id: ...                   # 每行一个配置对象：第 4 节元数据 + 本表字段
```

YAML 写法限制（为了规范化哈希，第 7 节）：UTF-8 无 BOM；一个文件一个文档；不用锚点、别名、合并键 `<<` 和显式标签；不允许重复键；映射的键都是字符串；时间写成带引号的 RFC 3339 UTC 字符串，如 `"2026-11-27T00:00:00Z"`。

设计文档字段清单里的记号这样展开为机器字段：

| 记号 | 含义 | 例 |
|---|---|---|
| `a/b_x` | 拆成共用后缀的几个字段 | `aggro/leash_m` → `aggro_m`、`leash_m`；`min/max_bps` → `min_bps`、`max_bps` |
| `a/b`（无共用后缀） | 拆成同名字段，单位在 Schema 里用 `x-unit` 声明 | `radius/length/width/angle` |
| `x?` | 可选字段 | `trial_id?` |
| `x[]`、`x[8]` | 列表；方括号里是数字时为定长 | `active_skill_ids[8]` |
| `x{a, b}` | 嵌套对象 | `recovery_budget{window_ms_ref, cap_ref}` |
| `x{fan,ling,bao,xian,shen}` | 以品阶 ID（`item/qualities` 的 `id`：`fan`、`ling`、`bao`、`xian`、`shen`，DEC-2026-072）为键的映射，五个键都要有 | `quality_weights{…}` |
| `x(A\|B)` | 枚举，取值照文档原样 | `scene_type(PVE\|PVP\|…)` |
| `x=VALUE` | 文档定死的常量，Schema 用 `const`，写别的值即拒绝 | `direction=SAME_OR_UP` |
| `x{P3}`、`x(BATTLE_HIRE)` | 只对该类型必填，其他类型必须留空（`06_data/04`§10 末段） | `publicity_ms{P3}` |

字段名不改写、不新增。文档字段没有 §4 的后缀但有单位时，保留原名，单位写在 Schema 的 `x-unit`。枚举值照文档原样大小写（如 `status` 小写，`FLOOR` 大写）。

## 4. 公共元数据

每个配置对象带 `06_data/04`§3 的 12 个键，全部必填：`id`、`schema_version`、`content_version`、`status`、`display_name_key`、`owner_role`、`effective_at`、`expires_at`、`environment_scope`、`server_scope`、`tags`、`change_id`。

- `status` 只能是 `draft`、`active`、`disabled`、`deprecated`。`draft` 对象参与引用校验，但不进入运行快照的可用集合，`shj-cfg check` 单列草稿数（P0-D10）。
- `expires_at` 可以为 `null`；`tags` 可以为空列表；其余不能为 `null`。
- `id` 是全局引用键：小写 ASCII，`[a-z][a-z0-9_.-]*`，在同一张表内唯一，创建后不复用（删除用 `deprecated`）。不用中文名、数组下标或行号作引用。
- **大小写规则（DEC-2026-081）**：指向配置行的 ID（表的主键和外键）一律小写 ASCII，词之间用下划线；专项里的大写对象编号（如 `QMJ-A0`、`AFF_ATK`）在配置里写成小写下划线形式（`qmj_a0`、`aff_atk`），A、B 线期望文件与工作台按此互转。枚举常量一律大写（如 `DROP`、`NORMAL_FIELD`、`SPIRIT_STONE`）。`currency_id` 这类枚举式业务键按大写，作为独立业务键（`x-unique`）而不等于 `id`；品阶 `fan`、`ling` 这类行 ID 按小写。
- 文档字段清单里本表自己的主键（如 `skill_id`、`template_id`）照写：字符串主键必须与 `id` 相同；数字业务键（如 `realm_nodes.node_id` 的 1–20、`enhance_levels.level`）是独立字段，另须在表内唯一。

## 5. 数值类型与取整

后缀类型照 `06_data/04`§4，Schema 按后缀生成约束，公共定义放 `data/schema/_common/`：

| 后缀 | 类型 | 约束 |
|---|---|---|
| `_ms`、`_ttl` | 毫秒，int64 | 非负；同一含义不能再有秒字段 |
| `_s`、`_h` | 秒、小时，整数 | 只用于专项本身以秒、小时定义的长时限；同一含义不能再有 `_ms` 字段 |
| `_m` | 世界米 | YAML 里写十进制数，最多三位小数，加载时换成整数毫米（P0-S03 的毫米距离类型）；必须是 0.5 的倍数，Schema 标 `x-continuous: true` 的连续几何字段除外 |
| `_mm_s`、`_mm_per_s` | 毫米每秒，整数 | `06_data/04`§8.1 的 `move_speed_mm_s`；`skills.projectile_speed_mm_per_s`（DEC-2026-107） |
| `_per_s` | 速率，次每秒，整数 | 如 `anti_cheat_rules.rate_buckets[].rate_per_s`、`net.ws_max_msgs_per_s`（DEC-2026-107） |
| `_hz` | 频率，整数 | 如 `world_runtime.tick_hz`（DEC-2026-107） |
| `_bytes` | 字节，整数 | 如 `net.ws_max_frame_bytes`（DEC-2026-107） |
| `_bps` | 万分比，整数 | 100 = 1%；概率字段 0–10000；比例一律用它（0.5 录 5000，DEC-2026-107） |
| `_weight` | 抽取权重，非负整数 | 条件过滤后的池总和按表定义校验 |
| `_count` | 非负整数 | |
| `_amount` | 货币或材料数量，int64 | |
| `_fp`、`_ratio_fp` | 定点倍率，整数 | 缩放因子 10000 = 1.0，除非 Schema 另写 `x-scale` |
| `_key` | 本地化键 | 只作显示，不作逻辑判断 |
| `_id`、`_ids` | 稳定引用 | 第 6 节 |
| `_ref` | 引用 | 第 6 节 |

除 `_m` 外，配置里不出现小数。金额和概率不用浮点。

**取整。** 每个公式字段都必须声明结算取整方式，取值四选一：`FLOOR`、`CEIL`、`ROUND_HALF_UP`、`BANKERS`（`06_data/04`§4 的 floor、ceil、round_half_up、bankers）。写法：

- 文档里名字带 `formula`（如 `formula_ref`、`node_formula`、`spirit_formula_ref`、`stat_formula_ref`）的字段，写成对象 `{formula: <公式 ID>, rounding: <方式>}`；一个公式有多个取整点时 `rounding` 写成列表 `[{step: <步骤名>, mode: <方式>}, …]`，步骤名照公式库导出的名字。
- 文档已经给出取整字段的（如 `rounding=FLOOR`、`partial_unit_rounding=CEIL`、`pro_rata_rounding=CEIL`），就以那个字段为声明，值照文档。
- 文档在式子里写明取整的（如兽魂合成灵石 `ceil(base×r_soul)`，`06_data/04`§7），声明值必须与之相同。
- 公式 ID 由 `server/internal/rules` 的公式包导出，同时导出每个取整点。校验器检查公式 ID 存在、配置声明的取整与公式库一致，缺声明或不一致都拒绝加载（P0-D04 的测试项）。
- 只声明结算取整。显示取整属于客户端文案格式，不进配置；客户端不能用显示值反推结算。

## 6. 引用

配置里出现三种引用。

**对象引用。** `_id`、`_ids` 字段写目标对象的 `id` 原值，不加前缀；目标表在 Schema 里用 `x-target: <域>/<表>` 声明。文档里名字带 `_ref`、但注明指向某个对象或规则的字段（如 `death_rule_ref`、`quality_pool_ref`、`respawn_point_ref`、`entry_point_ref`、`valuation_ref=valuation_rules`）同样写目标 `id`，Schema 声明目标表。CFG-CHK-001 检查存在且类型匹配。`state_machine_ref` 照文档原样写（如 `TECH-DOMAIN-001§20.4`），按 `data/schema/_common/` 的状态机 ID 清单解析（CFG-CHK-017）。

**参数引用。** 文档说“取值读某专项”“只写参数引用”的 `_ref` 字段，以及只允许参数引用的表里的全部数值字段，写成字符串：

```text
param:<参数集ID>/<参数键>
参数集ID  [A-Z][A-Z0-9]*(-[A-Z0-9]+)*-V[1-9][0-9]*     例：AUTO-BATTLE-V1
参数键    [a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*           例：account_daily_budget
```

参数集文件 `data/config/<域>/params/<参数集ID>.yaml`，放在权威专项所属的域：

```yaml
param_set: AUTO-BATTLE-V1        # 与文件名一致，全仓库唯一
sources: [02_requirements/06§7.1]
meta: { ... }                    # 第 4 节的 12 个键，id 等于参数集 ID 的小写
params:
  account_daily_budget:
    type: _s                     # 第 5 节的后缀类型之一，必填
    value: ...                   # 标量、同类型列表，或以品阶等 ID 为键的映射
```

- 参数集 ID：文档已给版本名的照用（`AUTO-BATTLE-V1`、`SOUL-REPAIR-V1`、`AFFIX-ROLL-V1`、`LUCK-EQUIP-V1`）；文档没给名字的，用 `<域目录大写>-<表名大写，下划线换连字符>-V<n>`，如 `COMBAT-COMBAT-RULES-V1`。
- 参数键：由 `xxx_ref` 字段引用时取 `xxx`；在只允许参数引用的表里由无后缀字段引用时取字段名本身。
- **参数集 Schema（P1-S02，ISS-135）**：不被表字段引用、由代码直接读取的参数集（工程参数 `WORLD-RUNTIME-V1`、`WORLD-NET-V1`，ISS-039；登录限流 `ACCOUNT-AUTH-RATE-V1`，DEC-2026-106②）有自己的 Schema `data/schema/<域>/params/<参数集ID>.schema.yaml`，写明全部参数键与每个键的类型。规则：`properties.params` 是封闭对象（`additionalProperties: false`，必填键写 `required`）；每个键 `$ref` `_common/param_entry.schema.yaml` 里对应类型的条目；键名末段带第 5 节后缀的，条目类型必须与后缀一致，不带后缀的必须写 `x-unit`；参数集文件必须放在 Schema 所在的域。有 Schema 的参数集加载时逐键校验，缺键、多键、类型或单位不符都拒绝加载；没有 Schema 的参数集照旧只按 `_common/param_set.schema.yaml` 校验。
- 参数集 `active` 后不改值。改值就发新版本（`-V2`），并改引用它的行；旧版本保留，供历史事件按当时的配置哈希重放。

校验器解析步骤：

1. 扫描全部 `params/` 目录建索引；参数集 ID 重复、文件名与 `param_set` 不一致都是 CFG-CHK-001 失败。
2. 对 Schema 标为参数引用（`x-ref: param`）的字段：字符串必须符合上面的语法，参数集存在且不是 `deprecated`，参数键存在，`type` 与字段要求的类型一致，取值形状（标量、列表、映射及其键集合）与字段一致。
3. 行里有 `param_version` 字段的（`auto_battle_rules`、`soul_repair_rules`），该行所有参数引用必须指向同一个参数集。
4. 快照里同时保存引用串和解析后的值。运行时只读解析后的值；工作台和报告显示引用串，便于对照设计文档。
5. **CFG-CHK-016**：`realm/auto_battle_rules` 与 `soul/soul_repair_rules` 的每个叶子值只能是参数引用串、文档定死的常量（`x=VALUE`）、枚举或文档给出的布尔值。出现任何数字字面量即拒绝加载，报告校验编号、文件、行 `id` 和字段路径。

**列引用。** 文档注明引用另一张表某一列的（如 `combat_rules.defense_k_ref` 注“节点 K”），写 `col:<域>/<表>/<字段>`，例：`col:realm/realm_nodes/K`。运行时按上下文的业务键（如节点）取该列的值；校验器只检查表和字段存在、类型一致。

**行字段定位（只用于工作台的参数覆盖，不写进配置表）。** `row:<域>/<表>/<行id>/<字段路径>`，字段路径用 `.` 分隔，例：`row:loot/loot_profiles/normal_field/equipment_roll_bps`（示例里的行 ID 和字段名以录入后的实际数据为准）。覆盖只作用于请求内的内存副本，覆盖后的整份快照仍要通过全部校验器，不通过就拒绝这次覆盖。

## 7. 配置快照身份

`06_data/04`§1 第 4 条与 CFG-CHK-013 要求的快照身份字段：

| 字段 | 来源 | 格式 |
|---|---|---|
| `config_version` | 发布清单 `data/config/release.yaml` | `CV-YYYYMMDD-NN`；没有发布清单时为 `dev-<哈希前 12 位>` |
| `config_hash` | 加载器计算，不写进仓库 | 64 位小写十六进制 SHA-256；日志与界面可显示前 12 位 |
| `effective_at` | 发布清单 | RFC 3339 UTC；开发快照取加载时间 |
| `change_id` | 发布清单 | `CHG-` 开头（`06_data/04`§3 的示例格式） |
| `validation_id` | `shj-cfg check` 通过后生成 | `VAL-<哈希前 12 位>-<YYYYMMDDTHHMMSSZ>`，对应的校验报告必须写着同一个 `config_hash` |
| `change_levels` | 发布清单 | 本次发布含的改动等级列表，取值 `C0`–`C4`（`06_data/04`§13，DEC-2026-081）；发布模式必填 |
| `approval_ids` | 发布清单 | 审批单号列表；`change_levels` 含 C3 或 C4 时至少两个，否则至少一个 |

`approval_ids` 来自 CFG-CHK-013 的“approval”，`06_data/04`§1 没有给字段名，本合同定名。

**哈希的计算。**

1. 文件规范化：按第 3 节的限制解析 YAML，得到由映射、列表、字符串、整数、十进制数、布尔、空值组成的树，再序列化成规范 JSON：映射的键按 UTF-8 字节序排序；无多余空白；字符串只转义 `"`、`\` 和 U+0000–U+001F（写成小写 `\u00xx`），其余字符原样输出 UTF-8；整数用十进制，无前导零和正号；十进制数用普通记数法，去掉小数部分末尾的零，小数部分为空时去掉小数点（`12.50` → `12.5`，`3.0` → `3`）；末尾不加换行。
2. 文件哈希 = 规范 JSON 字节的 SHA-256。注释、缩进、键的先后顺序、引号风格不影响哈希；任何值、键名或行的改变都会改变哈希。
3. 表哈希：单文件表等于文件哈希；拆成目录的表，对其各文件按第 4 步的格式拼行后取 SHA-256。
4. `config_hash`：取 `data/config/` 下全部 `*.yaml`（含 `params/`，不含 `release.yaml`），每个文件一行 `<相对 data/config 的路径，用 / 分隔>\t<文件哈希>\n`，按路径的字节序排序后拼接，取 SHA-256。

P0-D05 测试里“改一个字节哈希不同”按值的字节理解：改注释或空白不改变哈希，这是有意的。

CFG-CHK-013 在发布模式（有 `release.yaml`，或 `shj-cfg` 以发布方式运行）下是阻塞级：缺 `config_hash`、`change_id`、`validation_id`、`change_levels` 或应有数量的 `approval_ids` 即失败。开发模式（`make data-check`、单元测试）没有发布清单，报告“开发快照”，不阻塞。

快照身份的去向：加载器的快照对象（P0-D05）、结构化日志的配置哈希字段（P0-S02）、工作台响应（P0-S06）、构建产物版本信息（P0-D01），以及之后各阶段事件里记录的配置哈希（`06_data/04`§1 第 5 条）。

## 8. P0 录入正式数据的表

范围取自 P0-D08～P0-D10。“字段”列是机器字段清单的出处，“取值”列是录入数值的出处；表内字段只写到出处列出的为止。“缺口”指出处没有机器字段名，见第 10 节。

| 表 | 任务 | 字段 | 取值 |
|---|---|---|---|
| `realm/realm_nodes` | D08 | `06_data/04`§5.1 | `02_requirements/06`§3、§6；主数值表§2 |
| `realm/realms` | D08 | 缺口 | `06`§2、§3 |
| `realm/cultivation_sources`（含 `offline_meditation`） | D08 | `06_data/04`§5.5 | `06`§7；主数值表§3.3 |
| `realm/catchup` | D08 | `06_data/04`§5.5 | `06`§10 |
| `realm/auto_battle_rules` | D08 | `06_data/04`§10（只写参数引用） | 参数集 `AUTO-BATTLE-V1`，`06`§7.1 |
| `class/classes` | D08 | `06_data/04`§5.2 | `04`§2.2、§5–§8 |
| `class/base_stats` | D08 | 缺口 | `06`§4.1；`05`§2 |
| `class/resource_rules` | D08 | 缺口 | `05`§2.1；`04`§9.2 |
| `skill/skills` | D08 | `06_data/04`§5.3（与 `04`§11 的差异见第 10 节） | `04`§5–§8、§9.2、§11 |
| `skill/manuals` | D08 | 缺口 | `04`§5.3、§6.3、§7.3、§8.3 |
| `skill/status`、`skill/effects` | D08 | 缺口 | `05`§7.0.1、§8 |
| `combat/combat_rules` | D08 | `06_data/04`§5.4（只写参数引用和列引用） | `05`§4、§6.4、§7、§9、§10 |
| `commerce/monthly_pass`（只录修行加成相关字段） | D08 | `06_data/04`§11.2 | `20`§6；主数值表§3.3 |
| `item/equipment_templates` | D09 | `06_data/04`§6.1；`21`§9 | `21`§2、§3、§4 |
| `item/qualities` | D09 | `06_data/04`§6.2 | `07`§4 |
| `item/slots` | D09 | 缺口 | `07`§2；`22`§2（部位权重） |
| `affix/aptitude_bands` | D09 | `06_data/04`§6.2 | `07`§5 |
| `affix/affixes` | D09 | `06_data/04`§6.3 | `07`§7、§7.1 |
| `affix/affix_roll_tables` | D09 | `06_data/04`§6.2（只引用 `AFFIX-ROLL-V1`） | `07`§7.3 |
| `set/sets`、`set/unique_items` | D09 | `21`§9 末段（不全，见缺口） | `07`§9、§10；`21`§5–§7 |
| `prod/enhance_levels`、`inherit_rules`、`craft_recipes`、`reforge_rules`、`refine_material`、`salvage_rules` | D09 | `06_data/04`§6.4 与 `22`§10 取并集 | `22`§1–§5、§7；`07`§11–§14；主数值表§8 |
| `soul/soul_species` | D10 | `06_data/04`§7（只有中文字段组，缺口） | `08`§2、§7、§8 |
| `soul/soul_quality_rules` | D10 | 同上，缺口 | `08`§5、§6、§9、§11 |
| `soul/soul_craft_rules` | D10 | 同上，缺口（`spirit_stone_cost` 已有机器名） | `08`§12 |
| `soul/soul_wash_rules` | D10 | `06_data/04`§7 | `08`§13 |
| `soul/soul_repair_rules` | D10 | `06_data/04`§10（只写参数引用；归域见第 10 节） | 参数集 `SOUL-REPAIR-V1`，`24`§5 |
| `monster/monster_templates` | D10 | `06_data/04`§8.1（与 `10`§13.3 的差异见第 10 节） | `10`§2、§3；行为、技能、资源字段留空，对象为 `draft` |
| `loot/loot_profiles` | D10 | `06_data/04`§8.3 | `10`§8、§9 |
| `loot/quality_pools` | D10 | `06_data/04`§6.2 | `10`§10.1；DEC-2026-019 |
| 兽魂品质池 | D10 | 缺口：无对应表 | `10`§10.2；`08`§11.1 |
| `world/spawn_groups`（只录预算与刷新窗口） | D10 | `06_data/04`§8.2 | `10`§7；地图与点位引用留到 P1、P2 |
| `pk/scene_rules`、`pk/sin_rules`、`pk/gray_name_rules` | D10 | `06_data/04`§10，并入 `12`§14 的 `scene_pvp_rule`、`crime_profile` | `12`§2、§4、§5、§6 |
| `pk/death_rules` | D10 | `06_data/04`§10，并入 `12`§14 的 `death_rule` | `12`§7；`08`§15.1、§16；`05_technology/01`§4.1 |
| `pk/risk_collateral_rules` | D10 | `06_data/04`§10 | `12`§8；`08`§16.1 |
| `eco/currencies`、`eco/tax_rules`、`eco/valuation_rules` | D10 | `06_data/04`§10.1 | `11`§2、§7.4、§7.6 |
| `combat/builds/` 十张表 | D10 | 缺口（第 9 节） | `23`§3、§4、§5、§6、§7.3、§7.4 |

`commerce/monthly_pass` 与 `world/spawn_groups` 所在的域由 P0-D07 建 Schema，P0-D08、P0-D10 录入这两张表前要等 D07 交付对应 Schema，或由 D 线调整内部顺序。

## 9. 构筑十表（`combat/builds/`）

按 DEC-2026-041 归 CFG-COMBAT，放 `data/config/combat/builds/`、`data/schema/combat/builds/`。表名照 `02_requirements/23`§11.1：

| 表 | 内容出处 |
|---|---|
| `build_band` | `23`§3（G0–G3 档位与硬条件） |
| `role_weight_profile` | `23`§4.2（职责权重） |
| `build_recommendation` | `23`§5（八条标准构筑） |
| `qualified_affix_rule` | `23`§2、§3（合格词条） |
| `graduation_target` | `23`§7.3（正式目标周期） |
| `source_contribution_target` | `23`§7.4（周期构成约束） |
| `simulation_scenario` | `23`§10（周期仿真） |
| `power_formula_version` | `23`§4.1、§4.2（战力指标与展示评分） |
| `band_attribute_range` | `23`§6（标准属性带，DEC-2026-063） |
| `band_ratio_limit` | `23`§6（G3/G1 比值的观察线、阻塞线与下限线，DEC-2026-063、072） |

约束（`23`§11.1）：`build_recommendation` 引用技能、套装、唯一、词条、兽魂物种时用 `_id`/`_ids` 对象引用，删除或改名被 CFG-CHK-001 拦下；配置只存目标与版本，不存脱离公式的静态战力。机器字段见 `06_data/04`§5.9（DEC-2026-046、055～072）。注意 `combat/builds/simulation_scenario` 与经济专项的仿真输入 `simulation_scenario` 同名，后者按 `06_data/04`§2.1 不进运行配置，两者无关。

## 10. 缺口

ISS-052～055 已裁决（DEC-2026-046～048、055～072），字段已补进 `06_data/04`，第 8 节表里写“缺口”的各行改按 `06_data/04` 现行字段。录入中新发现的缺口登记在 `docs/tasks/ISSUES.md`，不在本文件重复。

## 11. P2 增量（P2-S02）

本节只列表和规则，字段含义读各 Schema 的注释。字段名、取值码多为草案，登记在 ISS-222–224。

新增或由骨架填成的表：`item/item_templates`、`npc/recall_rules`、`quest/objectives`（十种目标的判别联合，`event_type` 判别）、`quest/dialogue_refs`、`quest/tutorial_flows`、`quest/tutorial_steps`、`realm/temp_breakthrough`、`ux/settings`、`world/landmarks`、`world/hazard_zones`、`world/portals`。

地图源文件加可选列表 `slow_zones`（圆或多边形加 `hazard_id`），服务端判定的减速区；形状在地图源，效果在 `world/hazard_zones`。

写法规则：

- 坐标仍只在地图源文件。NPC 站位写 `map_id`＋`stand_marker_id`（`markers/NPC`），界碑写 `marker_id`（`markers/LANDMARK`），区域出口写 `gate_marker_id`（`markers/GATE`），教学世界标记写 `map_id`＋`world_marker_ids`。出口与传送的落点是目的地图 `spawn_points` 的 ID，由 `CFG-X-PORTAL` 核对。
- 临时突破入口：`realm/temp_breakthrough` 的行 `enabled: true` 时 `environment_scope` 只能含 `dev`、`test`；P3 上线试炼资格后改 `false` 并发新内容版本。
- `realm_nodes.unlock_ids` 除技能 ID 外只能取 `check_targets.yaml` 的 `unlock_ids` 九项（含 `map.enter`、`shop.npc`，ISS-385）；同一项只在一个节点解锁。
- 设置项的 `setting_name` 就是协议 `SettingValue.key` 的值，`default_is_placeholder=true` 表示默认值待设计确认。

新增校验（`shj-cfg check` 的附加项）：`CFG-X-UNLOCK-IDS`、`CFG-X-DIALOGUE`（连续对话不超过 `check_targets.counts.dialogue_max_screens` 屏且无环）、`CFG-X-TUTORIAL`、`CFG-X-SETTINGS`、`CFG-X-HAZARD`、`CFG-X-PORTAL`。
