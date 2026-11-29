# server/internal/content/equip

归属：F。

装备的特殊被动、套装计件效果、唯一装备效果的处理器（`api.EffectHandler`），P2 起。普通词条只是属性来源，不写代码。

触发上限与内置冷却由内核统一调度（`docs/architecture/combat-and-items.md`§5 规则 D3），处理器不自己计时；冷却按“角色加效果编号”记，穿脱不重置（规则 I3）。规则见上一级 `README.md`。
