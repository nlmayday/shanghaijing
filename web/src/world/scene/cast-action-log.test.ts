import { describe, expect, it } from "vitest";
import { createCastActionLog } from "./cast-action-log";

describe("出招动作记录（开发构建，验收换图集用）", () => {
  it("同一精灵连续帧播同一动作只记一条，换动作再记", () => {
    const log = createCastActionLog(true, 8);
    log.record("MON_M208_DEFAULT_SPRITE_V001", "attack_tide", "attack_tide", 100);
    log.record("MON_M208_DEFAULT_SPRITE_V001", "attack_tide", "attack_tide", 116);
    log.record("MON_M208_DEFAULT_SPRITE_V001", "swing", "attack", 900);
    expect(log.entries()).toEqual([
      { resourceId: "MON_M208_DEFAULT_SPRITE_V001", wanted: "attack_tide", shown: "attack_tide", atMs: 100 },
      { resourceId: "MON_M208_DEFAULT_SPRITE_V001", wanted: "swing", shown: "attack", atMs: 900 },
    ]);
  });
  it("不同精灵各记各的；超过容量丢最旧的", () => {
    const log = createCastActionLog(true, 2);
    log.record("A", "swing", "attack", 1);
    log.record("B", "swing", "attack", 2);
    log.record("A", "attack_miasma", "attack_miasma", 3);
    expect(log.entries().map((e) => `${e.resourceId}:${e.shown}`)).toEqual(["B:attack", "A:attack_miasma"]);
  });
  it("正式构建不记", () => {
    const log = createCastActionLog(false, 8);
    log.record("A", "swing", "attack", 1);
    expect(log.entries()).toEqual([]);
  });
});
