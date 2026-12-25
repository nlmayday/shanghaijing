import { describe, expect, it } from "vitest";
import { MonsterRank } from "../../gen/shj/v1/world_pb";
import { affixColor, entityNameParts, resolveEntityName } from "./overhead-label";

const table: Readonly<Record<string, string>> = { "loc.monster.m101.name": "青丘狐灵", "loc.monster.dummy.name": "木桩", "loc.monster.affix.echo.name": "回响" };
const copy = {
  has: (k: string): boolean => k in table,
  lookup: (k: string): string => table[k] ?? k,
};
const monster = (over: Partial<{ name: string; templateId: string; kind: "player" | "monster" | "dummy"; affixNameKey: string }> = {}) => ({
  name: "m101",
  templateId: "m101",
  kind: "monster" as "player" | "monster" | "dummy",
  ...over,
});

describe("头顶名字：怪物显示名字而不是模板 ID", () => {
  it("下发的名字就是文案键：直接查表", () => {
    expect(resolveEntityName(monster({ name: "loc.monster.m101.name" }), copy)).toBe("青丘狐灵");
  });

  it("没有名字键：按模板 ID 查 loc.monster.<模板ID>.name", () => {
    expect(resolveEntityName(monster({ name: "" }), copy)).toBe("青丘狐灵");
    expect(resolveEntityName(monster({ name: "m101", templateId: "m101" }), copy)).toBe("青丘狐灵");
  });

  it("查不到文案：回退显示模板 ID（再回退下发的名字）", () => {
    expect(resolveEntityName(monster({ name: "", templateId: "m999" }), copy)).toBe("m999");
    expect(resolveEntityName(monster({ name: "x", templateId: "" }), copy)).toBe("x");
  });

  it("木桩：取 loc.monster.dummy.name", () => {
    expect(resolveEntityName(monster({ name: "", templateId: "", kind: "dummy" }), copy)).toBe("木桩");
  });

  it("玩家：直接显示角色名，不查怪物文案", () => {
    expect(resolveEntityName(monster({ name: "m101", kind: "player" }), copy)).toBe("m101");
  });
});

describe("NPC 名字（P2-C14）", () => {
  it("按 npc_id 查 NPC 文案表；没有文案显示通用名“NPC”，不显示 npc_id", () => {
    expect(resolveEntityName({ name: "", templateId: "", kind: "npc", npcId: "npc_no_such" }, copy)).toBe("NPC");
  });
});

describe("异种词缀（P2-C24）：精英与稀有怪的名字前加词缀名", () => {
  it("带词缀：词缀名·怪物名", () => {
    expect(resolveEntityName(monster({ affixNameKey: "loc.monster.affix.echo.name" }), copy)).toBe("回响·青丘狐灵");
  });

  it("词缀名没有文案时只显示怪物名，不显示键名", () => {
    expect(resolveEntityName(monster({ affixNameKey: "loc.monster.affix.nope.name" }), copy)).toBe("青丘狐灵");
  });

  it("没有词缀（空串）照旧", () => {
    expect(resolveEntityName(monster({ affixNameKey: "" }), copy)).toBe("青丘狐灵");
  });
});

// 总指挥 2026-12-26：词缀前缀用品阶色、怪物名保持原色，所以头顶名字要分成两段画。
describe("头顶名字分段：词缀前缀与怪物名", () => {
  it("有词缀文案：前缀带分隔点，怪物名单独一段", () => {
    expect(entityNameParts(monster({ affixNameKey: "loc.monster.affix.echo.name" }), copy)).toEqual({ affix: "回响·", base: "青丘狐灵" });
  });

  it("没有词缀或词缀缺文案：前缀为空，不显示键名", () => {
    expect(entityNameParts(monster(), copy)).toEqual({ affix: "", base: "青丘狐灵" });
    expect(entityNameParts(monster({ affixNameKey: "loc.monster.affix.nope.name" }), copy)).toEqual({ affix: "", base: "青丘狐灵" });
  });
});

describe("词缀前缀的颜色按品阶", () => {
  it("稀有取稀有色，精英与其他取精英色", () => {
    const colors = { rare: 1, elite: 2 };
    expect(affixColor(MonsterRank.RARE, colors)).toBe(1);
    expect(affixColor(MonsterRank.ELITE, colors)).toBe(2);
    expect(affixColor(MonsterRank.NORMAL_MELEE, colors)).toBe(2);
  });
});
