import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { entityAlpha, isPickable, PHANTOM_ALPHA } from "./phantom";

// P2-A11 幻影（后端 2026-12-26）：外观同所属妖王，不可选中、不出手；画成半透明，点选跳过（Tab 的候选只含怪物与木桩，本来就不含）。
describe("妖王幻影", () => {
  it("幻影不进点选候选，其他实体照常", () => {
    expect(isPickable(EntityKind.PHANTOM)).toBe(false);
    for (const k of [EntityKind.MONSTER, EntityKind.PLAYER, EntityKind.NPC, EntityKind.DUMMY]) expect(isPickable(k)).toBe(true);
  });

  it("幻影半透明，其他实体不透明", () => {
    expect(entityAlpha(EntityKind.PHANTOM)).toBe(PHANTOM_ALPHA);
    expect(PHANTOM_ALPHA).toBeGreaterThan(0);
    expect(PHANTOM_ALPHA).toBeLessThan(1);
    expect(entityAlpha(EntityKind.MONSTER)).toBe(1);
  });
});
