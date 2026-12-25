// 服务端地面掉落 → 世界层与拾取列表用的 GroundLoot（P2-C13）：只换单位与枚举，不算任何规则。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { DropKind, GroundDropOwnerKind, GroundDropSchema, GroundDropState } from "../gen/shj/v1/world_loot_pb";
import { createPersonalDropTracker, groundLootFrom, personalDropOf } from "./ground-loot";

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
      templateId: "eq_sword_01",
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

  it("强提示提前量取服务端逐件下发的 expiry_warning_lead_ms；0 表示没给，不带这个字段", () => {
    expect(groundLootFrom(create(GroundDropSchema, { ...base, expiryWarningLeadMs: 45_000 }), name).warnLeadMs).toBe(45_000);
    expect("warnLeadMs" in of()).toBe(false);
  });

  it("认不得的品阶按凡品；风险魂按服务端标记", () => {
    expect(of({ qualityId: "zz" }).quality).toBe("fan");
    expect(of({ riskSoul: true }).riskSoul).toBe(true);
  });
});

describe("从世界状态读地面掉落（P2-C13）", () => {
  it("逐条换成 GroundLoot；名称拿不到（空或回退成原键）时写“未鉴定物品”", async () => {
    const { readGroundLoot } = await import("./ground-loot");
    const { t } = await import("../i18n");
    const drops = new Map([
      ["d1", create(GroundDropSchema, { ...base })],
      ["d2", create(GroundDropSchema, { ...base, dropId: "d2", nameKey: "loc.item.missing" })],
    ]);
    const known = (k: string) => (k === base.nameKey ? "青锋剑" : k);
    expect(readGroundLoot({ groundDrops: drops }, known).map((g) => [g.dropId, g.name])).toEqual([
      ["d1", "青锋剑"],
      ["d2", t("loc.ui.item.unnamed_name")],
    ]);
  });
});

describe("每帧读取（P2-C13）", () => {
  it("掉落表没变时返回同一份结果，变了才重新换算", async () => {
    const { groundLootReader } = await import("./ground-loot");
    let state = { groundDrops: new Map([["d1", create(GroundDropSchema, { ...base })]]) };
    const read = groundLootReader(() => state, () => "剑");
    const a = read();
    expect(read()).toBe(a);
    state = { groundDrops: new Map() };
    expect(read()).toEqual([]);
  });
});

describe("兽魂掉落（总指挥 2026-12-09：DropKind 末尾追加 SOUL）", () => {
  it("SOUL（追加在末尾，值 5）归兽魂；自动拾取按兽魂开关挑选", async () => {
    const { autoPickTargets } = await import("../app/panels/loot/loot-model");
    const soul = groundLootFrom(create(GroundDropSchema, { ...base, dropId: "s1", kind: DropKind.SOUL, protectedUntilUnixMs: 0n }), name);
    expect(soul.category).toBe("soul");
    const ctx = { nowMs: 1_000_000, bagFull: false };
    const rules = { enabled: true, categories: ["equipment" as const], minQuality: "fan" as const };
    expect(autoPickTargets([soul], rules, ctx, new Set())).toEqual([]);
    expect(autoPickTargets([soul], { ...rules, categories: ["soul" as const] }, ctx, new Set())).toEqual(["s1"]);
  });

  it("认不得的种类按材料兜底，并报一次", async () => {
    const { groundLootFrom: from, setUnknownDropKindSink } = await import("./ground-loot");
    const seen: number[] = [];
    setUnknownDropKindSink((k) => seen.push(k));
    expect(from(create(GroundDropSchema, { ...base, kind: 99 as DropKind }), name).category).toBe("material");
    expect(from(create(GroundDropSchema, { ...base, kind: 99 as DropKind }), name).category).toBe("material");
    expect(seen).toEqual([99]);
  });
});

// ISS-331：教学武器掉在脚边，只有本人能捡，保护到期时刻等于消失时刻（不会转公开）。标为专属，界面不写“N 秒后转公开/可拾取”。
describe("专属掉落（保护到消失）", () => {
  it("保护到期不早于消失时刻：标 personal，保护时刻照旧（别人始终捡不了）", () => {
    const d = of({ protectedUntilUnixMs: 1_120_000n, expiresAtUnixMs: 1_120_000n });
    expect(d.personal).toBe(true);
    expect(d.protectUntilMs).toBe(1_120_000);
  });

  it("普通保护期（早于消失）：不标 personal", () => {
    expect(of().personal).toBeUndefined();
  });
});

describe("personalDropOf", () => {
  it("取自己的专属掉落的位置；别人的或普通保护的不算", () => {
    const mine = of({ protectedUntilUnixMs: 1_120_000n });
    const others = of({ dropId: "d2", protectedUntilUnixMs: 1_120_000n, ownedByYou: false });
    expect(personalDropOf([of(), others, mine])).toEqual({ dropId: "d1", templateId: "eq_sword_01", x: 12.5, y: -3 });
    expect(personalDropOf([of(), others])).toBeNull();
  });
});

// 总指挥 2026-12-26：“已拾取”用正向条件——见过的专属掉落不在地上了，且背包或暂存里确实有这件物品（服务端快照）。
describe("专属掉落是否已拾取", () => {
  const drop = { dropId: "d1", templateId: "eq_sword_01", x: 1, y: 2 };

  it("在地上：未拾取", () => {
    const t = createPersonalDropTracker();
    expect(t.observe(drop, () => true)).toEqual({ drop, picked: false });
  });

  it("见过、已不在地上、包里有：已拾取", () => {
    const t = createPersonalDropTracker();
    t.observe(drop, () => false);
    expect(t.observe(null, (id) => id === "eq_sword_01")).toEqual({ drop: null, picked: true });
  });

  it("见过、已不在地上、包里还没有（资产视图未到）：未拾取", () => {
    const t = createPersonalDropTracker();
    t.observe(drop, () => false);
    expect(t.observe(null, () => false).picked).toBe(false);
  });

  it("从没见过（掉落消息未到）：未拾取", () => {
    expect(createPersonalDropTracker().observe(null, () => true).picked).toBe(false);
  });
});
