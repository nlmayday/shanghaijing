import { describe, expect, it } from "vitest";
import { createMissingAnimWarner } from "./missing-anim";

describe("图集缺出招动作的告警", () => {
  it("开发构建里每个精灵加动作名只报一次，带资源 ID（含怪物模板）与动作名", () => {
    const got: string[] = [];
    const warn = createMissingAnimWarner(true, (id, anim) => got.push(`${id}:${anim}`));
    warn("MON_M208_DEFAULT_SPRITE_V001", "attack_tide");
    warn("MON_M208_DEFAULT_SPRITE_V001", "attack_tide");
    warn("MON_M208_DEFAULT_SPRITE_V001", "attack_pounce");
    expect(got).toEqual(["MON_M208_DEFAULT_SPRITE_V001:attack_tide", "MON_M208_DEFAULT_SPRITE_V001:attack_pounce"]);
  });
  it("正式构建不报", () => {
    const got: string[] = [];
    createMissingAnimWarner(false, (id) => got.push(id))("MON_M208_DEFAULT_SPRITE_V001", "attack_tide");
    expect(got).toEqual([]);
  });
});
