# server/internal/content

归属：F（技能与装备内容线）。

技能、装备效果、兽魂神通的行为模块（P1-S06；`docs/architecture/combat-and-items.md`§7）。

| 目录 | 内容 |
|---|---|
| `skill/<门派>/` | 有独有机制的技能与功法被动（P1 是 `skill/qingming/`） |
| `equip/` | 特殊被动、套装、唯一装备的效果处理器（P2 起） |
| `soul/` | 兽魂神通（P3 起） |

## 规则

- 只导入 `server/internal/world/combat/api`、`server/internal/rules/**`、`server/internal/platform/**`、标准库和 `content` 内的包；测试另可导入 `server/internal/world/combat/combattest`。`content` 以外只有 `server/cmd/**` 能导入它（具体装配在 `cmd/shj-gameserver`）。由 `shj-check imports` 与 `platform/importcheck` 的真实目录测试检查。
- 不取系统时间、不用 `math/rand`（`shj-check forbid` 覆盖本目录）。时间从 `Context.Now()` 取，随机只在内核的结算里发生。
- 行为模块实现 `api.SkillBehavior` 或 `api.EffectHandler`（可嵌入 `api.BaseSkill`、`api.BaseEffect` 只覆盖需要的时机），只通过 `api.Context` 操作世界；不保存 `Context`，不起协程，不持有可变的包级状态。
- 数值只在配置：系数、层数、阈值从 `Context.Skill`、`Context.Effect` 读；结算用 `api.SettleRef` 指向配置行，不传数字（规则 D3）。
- 每个包导出 `Register(r *api.Registry) error`，把自己的模块按配置里的 `behavior_id`、`handler_id` 登记；不在 `init` 里注册。
- 测试用 `combattest` 夹具写，`go test ./internal/content/...` 离线可跑。用例文件放在被测内容旁边的 `testdata/`（`docs/architecture/test-range.md`§4）。
- 上下文缺能力时在 `docs/tasks/P1/A.md` 的“他方请求”登记，不改 `server/internal/world/**`。
