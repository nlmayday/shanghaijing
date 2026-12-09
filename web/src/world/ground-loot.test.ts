// 服务端地面掉落 → 世界层与拾取列表用的 GroundLoot（P2-C13）：只换单位与枚举，不算任何规则。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { DropKind, GroundDropOwnerKind, GroundDropSchema, GroundDropState } from "../gen/shj/v1/world_loot_pb";
import { groundLootFrom } from "./ground-loot";

const base = {
  dropId: "d1",
  kind: DropKind.EQUIPMENT,
  templateId: "eq_sword_01",
  nameKey: "loc.item.eq_sword_01",
  qualityId: "bao",
  position: { xMm: 12_500, yMm: -3_000 },
  protectedUntilUnixMs: 1_010_000n,
  expiresAtUnixMs: 1_120_000n,
  state: GroundDropState.PROTECTED,
  ownedByYou: true,
  amount: 1n,
  bound: false,
  owner: { kind: GroundDropOwnerKind.ENTITY, entityId: 7n },
  highValue: true,
  riskSoul: false,
};
const name = (key: string) => `名:${key}`;
const of = (patch: Partial<typeof base> = {}) => groundLootFrom(create(GroundDropSchema, { ...base, ...patch }), name);

describe("地面掉落换成 GroundLoot（P2-C13）", () => {
  it("自己的保护期装备：位置毫米换米，到期时刻原样，名称取文案", () => {
    expect(of()).toEqual({
      dropId: "d1",
      name: "名:loc.item.eq_sword_01",
      quality: "bao",
      category: "equipment",
      count: 1,
      bound: false,
      owner: "self",
      protectUntilMs: 1_010_000,
      expiresAtMs: 1_120_000,
      highValue: true,
      riskSoul: false,
      xM: 12.5,
      yM: -3,
    });
  });

  it("归属：别人的（实体或队伍）、无归属；已公开的不再有保护", () => {
    expect(of({ ownedByYou: false }).owner).toBe("other");
    expect(of({ ownedByYou: false, owner: { kind: GroundDropOwnerKind.PARTY, entityId: 0n } }).owner).toBe("other");
    expect(of({ ownedByYou: false, owner: { kind: GroundDropOwnerKind.NONE, entityId: 0n } }).owner).toBe("none");
    const pub = of({ ownedByYou: false, state: GroundDropState.PUBLIC });
    expect(pub.owner).toBe("none");
    expect(pub.protectUntilMs).toBeNull();
  });

  it("品类：装备归装备，材料、消耗品、任务物归材料；数量取 amount", () => {
    expect(of({ kind: DropKind.MATERIAL, amount: 12n })).toMatchObject({ category: "material", count: 12 });
    expect(of({ kind: DropKind.CONSUMABLE }).category).toBe("material");
    expect(of({ kind: DropKind.QUEST_ITEM }).category).toBe("material");
  });

  it("认不得的品阶按凡品；风险魂按服务端标记", () => {
    expect(of({ qualityId: "zz" }).quality).toBe("fan");
    expect(of({ riskSoul: true }).riskSoul).toBe(true);
  });
});
