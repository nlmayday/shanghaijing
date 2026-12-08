// 悬停与选中标记（P1 v0.1）：纯函数。选中强于悬停；悬停颜色按关系（怪物色、其他玩家的关系色），取自 tokens。
import type { PaletteKey } from "./palette";

export type MarkKind = "selected" | "hover";
export type UnitKind = "player" | "monster" | "dummy" | "npc";

/** 实体 id 此刻该画哪种标记：选中优先，其次悬停，都不是为 null。 */
export function markOf(id: bigint, hovered: bigint | null, selected: bigint | null): MarkKind | null {
  if (selected !== null && id === selected) return "selected";
  if (hovered !== null && id === hovered) return "hover";
  return null;
}

/** 悬停圈的调色板键：怪物与木桩用怪物色（--rel-monster），其他玩家用玩家关系色，NPC 用 NPC 色（--world-npc）。 */
export function hoverColorKey(kind: UnitKind): PaletteKey {
  if (kind === "npc") return "npc";
  return kind === "player" ? "hover-player" : "unit";
}
