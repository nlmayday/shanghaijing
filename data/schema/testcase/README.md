# 试验场用例与装配方案的文件格式

归属：主持人（P0-S08）。改格式走阶段 `README.md` 的“合同变更”。依据 `docs/architecture/test-range.md`§4 与 `docs/architecture/combat-and-items.md`。

两种文件都是 YAML，用 JSON Schema 2020-12 校验，Schema 也写成 YAML：

| 文件 | Schema | 样例 |
|---|---|---|
| 装配方案 | `loadout.schema.yaml` | `examples/loadout.example.yaml` |
| 用例 | `testcase.schema.yaml` | `examples/testcase.example.yaml` |

它们不是配置表：不带 `data/README.md`§4 的 12 个元数据键，不进配置快照，不参与配置哈希。YAML 写法限制同 `data/README.md`§3。样例里的 ID 是示例，正式配置录入后换成真实 ID。

## 1. 放在哪

- 用例放在它所测内容的旁边，例如 `content/skill/<门派>/testdata/<名字>.testcase.yaml`。
- 装配方案放 `data/loadouts/` 或用例旁边，文件名 `<名字>.loadout.yaml`。用例用 `loadout.ref` 按相对路径引用，或用 `loadout.inline` 内联。

## 2. 用例

| 字段 | 含义 |
|---|---|
| `config.config_hash`、`config.formula_version` | 写用例时的配置哈希和公式版本。跑的时候不一致，`on_mismatch: warn` 只提示，`fail` 直接判失败 |
| `arena.scene_type` | 战斗场合，取值见 DEC-2026-050 |
| `arena.targets[]` | 木桩、怪物模板或玩家镜像；`name` 供脚本和期望引用 |
| `loadout` | 测试角色的装配 |
| `seed` | 种子，三条随机流都从它派生 |
| `controls` | 强制暴击或不暴击、无敌、无限资源、无冷却 |
| `script` | 按时间排列的操作，或一种出手策略加时长，二选一 |
| `expect[]` | 期望，见下 |

期望有四种写法：

1. **等于公式库结果**：`select` 选中一次结算，`equals_formula` 写公式库入口。执行器用这次结算记录下来的输入（面板快照、技能参数、场景、随机记录）重新调用公式库，逐字段比较。配置调整后不用改用例，优先用这种。
2. **具体数值**：`select` 加 `equals`。只用于设计文档写死的金标准样例。
3. **范围**：每秒伤害、承伤、对局时长等统计量落在 `min`–`max`。
4. **状态断言**：某时刻目标身上有没有某状态。

## 3. 装配方案与 `rules/build.Loadout`

| 文件字段 | `build.Loadout` | 说明 |
|---|---|---|
| `class_id` | `Class` | |
| `node` | `Node` | 1–20 |
| `manual_id` | `Manual` | |
| `skill_bar[]` | `SkillBar` | 试验场不受解锁条件限制（TR-06） |
| `equipment[]` | `Equipment`（`EquipmentInstance`） | 文件只写生成输入：部位、模板、装备等级、品阶、资质、词条编号与档位、套装或唯一、强化等级。转换时实例 ID 由试验场分配，`SourceType` 为测试，带测试标记；属性由 `rules/item` 推导，文件里不写 |
| `souls[]` | `Souls`（`SoulInstance`） | 同上；`affinity` 对应 `Compatibility` |
| `statuses[]` | 无 | 不属于构筑，由试验场挂到效果容器（TR-09） |
| `standard_build.band` | 无 | 先用 `item/band.RulerLoadout` 生成底稿，再用文件里的字段覆盖（TR-05，P3 起） |
| `test_mark` | 无 | 必须为 `true`（TR-32） |

反向转换（把一个 `build.Loadout` 存成方案，TR-10）只写上表左列的字段，实例 ID、来源、时间等不写。转换代码由 D 线随试验场任务实现。

## 4. 校验

P0-S08 用 Python `jsonschema` 校验了两份样例，另外构造了 6 个改坏的反例，都按预期被拒绝。正式的校验接进 D 线的 Schema 校验库（P0-D04 选定），`make data-check` 同时检查本目录的样例和仓库里所有 `*.testcase.yaml`、`*.loadout.yaml`。
