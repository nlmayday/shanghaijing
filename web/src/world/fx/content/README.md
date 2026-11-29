# web/src/world/fx/content

归属：F。

技能与效果的专属表现模块，按门派分目录（P1 是 `qingming/`，P1-F03），每个门派单独分包，懒加载。

- 模块实现 `../types.ts` 的 `FxModule`，按配置里的表现键（`cast_cue`、`impact_cue`、`vfx_cue` 等）在注册表登记；没有登记的键用默认表现（`../registry.ts`，P1-C15 实现默认表现）。
- 只读事件，不改状态层，不计算伤害（`AGENTS.md`§6）。
- 资源只通过资源清单按 ID 加载；颜色、时长用 `tokens.css` 的变量。
- 包体积：每个门派的表现分包有单独预算（P1-C15 在 `web/budget.config.json` 加类别），不计入世界模块。
