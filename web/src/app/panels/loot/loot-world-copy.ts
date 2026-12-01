// 世界层掉落标签的文案（P2-C13）：世界代码不静态引用文案表，由页面把这一份注入 SessionDeps.loot.copy。
import { tl } from "../../../i18n/loot";
import type { LootLabelCopy } from "../../../world/scene/loot-layer";

export const lootWorldCopy: LootLabelCopy = {
  owner: (owner) => tl(`loc.ui.loot.owner.${owner}`),
  protect: (seconds) => tl("loc.ui.loot.world.protect", { seconds }),
  expire: (seconds) => tl("loc.ui.loot.world.expire", { seconds }),
};
