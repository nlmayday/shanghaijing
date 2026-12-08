import { describe, expect, it } from "vitest";
import { overheadShown } from "./overhead-rule";

// 头顶名字与血条防重叠（P1-C19，总指挥：怪物挤在一起时名字条叠成一串）：
// 怪物只在选中、悬停或已受伤时显示；玩家与自己总显示。
describe("头顶名字条显示规则", () => {
  const monster = { isPlayer: false, isSelf: false, selected: false, hovered: false, hp: 100, hpMax: 100 };

  it("满血、没选中、没悬停的怪物不显示", () => {
    expect(overheadShown(monster)).toBe(false);
  });

  it("选中、悬停或血量不满的怪物显示", () => {
    expect(overheadShown({ ...monster, selected: true })).toBe(true);
    expect(overheadShown({ ...monster, hovered: true })).toBe(true);
    expect(overheadShown({ ...monster, hp: 99 })).toBe(true);
  });

  it("玩家与自己总显示", () => {
    expect(overheadShown({ ...monster, isPlayer: true })).toBe(true);
    expect(overheadShown({ ...monster, isSelf: true })).toBe(true);
  });
});

describe("NPC 名字（P2-C14）", () => {
  it("NPC 名字总显示（没有血条），玩家一眼看出是 NPC", () => {
    expect(overheadShown({ isPlayer: false, isSelf: false, isNpc: true, selected: false, hovered: false, hp: 0, hpMax: 0 })).toBe(true);
  });
});
