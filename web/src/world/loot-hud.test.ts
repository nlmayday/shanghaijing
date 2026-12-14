// 拾取列表的世界接线（P2-C13）：按距离挑附近掉落给 HUD、单取全取走拾取控制、自动拾取按设置发意图。
// 能否拾取、距离最终都由服务端判定（ISS-215）；这里的距离只决定列表里列哪些。
import { describe, expect, it } from "vitest";
import type { AutoPickRules, LootNotice } from "../app/panels/loot/loot-model";
import type { GroundLoot } from "./scene/loot-labels";
import { bagFullOf, createLootHud, nearbyLoot, pickupRadiusM, type LootHudDeps } from "./loot-hud";

const NOW = 1_000_000;

const loot = (dropId: string, xM: number, yM: number, over: Partial<GroundLoot> = {}): GroundLoot => ({
  dropId,
  name: dropId,
  quality: "ling",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: null,
  expiresAtMs: NOW + 60_000,
  highValue: false,
  riskSoul: false,
  xM,
  yM,
  ...over,
});

const ALL_ON: AutoPickRules = { enabled: true, categories: ["equipment", "soul", "material"], minQuality: "fan" };

function rig(over: Partial<LootHudDeps> = {}) {
  let drops: readonly GroundLoot[] = [loot("near", 1, 1), loot("far", 10, 0)];
  let at: { x: number; y: number } | null = { x: 0, y: 0 };
  let pending: ReadonlySet<string> = new Set();
  let notices: readonly LootNotice[] = [];
  let bagFull = false;
  let rules: AutoPickRules = { ...ALL_ON, enabled: false };
  const picks: { ids: readonly string[]; requestId: string | undefined }[] = [];
  let now = NOW;
  const hud = createLootHud({
    read: () => drops,
    self: () => at,
    now: () => now,
    nearbyM: () => 3,
    auto: { backoffMs: 1000, backoffMaxMs: 4000, timeoutMs: 5000 },
    bagFull: () => bagFull,
    autoRules: () => rules,
    pickup: {
      pick: (ids, requestId) => {
        picks.push({ ids, requestId });
        return requestId ?? `auto${picks.length}`;
      },
      pending: () => pending,
      notices: () => notices,
    },
    ...over,
  });
  return {
    hud,
    picks,
    setDrops: (d: readonly GroundLoot[]) => (drops = d),
    moveTo: (p: { x: number; y: number } | null) => (at = p),
    setPending: (p: readonly string[]) => (pending = new Set(p)),
    setNotices: (n: readonly LootNotice[]) => (notices = n),
    setBagFull: (b: boolean) => (bagFull = b),
    setRules: (r: AutoPickRules) => (rules = r),
    advance: (ms: number) => (now += ms),
  };
}

describe("列表半径：用服务端下发的拾取距离，没下发时用配置兜底（总指挥 2026-12-10）", () => {
  it("下发了就用下发值（毫米换米），不管配置大小", () => {
    expect(pickupRadiusM(3000, 3)).toBe(3);
    expect(pickupRadiusM(2500, 3)).toBe(2.5);
    expect(pickupRadiusM(4000, 3)).toBe(4);
  });
  it("没下发（0）时用配置", () => {
    expect(pickupRadiusM(0, 3)).toBe(3);
  });
});

describe("附近掉落：按与自己的距离挑", () => {
  it("半径以内（含边界）的列出，以外的不列", () => {
    const d = [loot("a", 3, 0), loot("b", 2.2, 2.2), loot("c", 0, -1)];
    expect(nearbyLoot(d, { x: 0, y: 0 }, 3).map((x) => x.dropId)).toEqual(["a", "c"]);
  });
  it("自己的位置还没有时不列任何掉落", () => {
    const r = rig();
    r.moveTo(null);
    expect(r.hud.view()).toMatchObject({ phase: "ready", drops: [] });
  });
});

describe("列表视图", () => {
  it("给出附近掉落、背包满、在途与结果提示", () => {
    const r = rig();
    r.setPending(["near"]);
    r.setBagFull(true);
    const notice: LootNotice = { dropId: "x", name: "青锋剑", kind: "taken" };
    r.setNotices([notice]);
    expect(r.hud.view()).toEqual({ phase: "ready", drops: [expect.objectContaining({ dropId: "near" })], bagFull: true, pending: ["near"], notices: [notice] });
  });
  it("内容没变时返回同一个视图（HUD 不重渲染），走近别的掉落后才换", () => {
    const r = rig();
    const first = r.hud.view();
    expect(r.hud.view()).toBe(first);
    r.moveTo({ x: 9, y: 0 });
    expect(r.hud.view()).not.toBe(first);
    expect((r.hud.view() as { drops: readonly { dropId: string }[] }).drops.map((d) => d.dropId)).toEqual(["far"]);
  });
});

describe("单取、全取：带列表按钮的 request_id 交给拾取控制", () => {
  it("单取一件、全取一组", () => {
    const r = rig();
    r.hud.onPick("near", "rq1");
    r.hud.onPickAll(["near", "far"], "rq2");
    expect(r.picks).toEqual([
      { ids: ["near"], requestId: "rq1" },
      { ids: ["near", "far"], requestId: "rq2" },
    ]);
  });
});

describe("自动拾取：按设置挑附近能拾取的掉落发意图，仍由服务端判定", () => {
  it("关着不发", () => {
    const r = rig();
    r.hud.autoTick();
    expect(r.picks).toEqual([]);
  });
  it("开着：只挑附近的、符合品类与最低品阶的，一次发一条", () => {
    const r = rig();
    r.setRules({ enabled: true, categories: ["equipment"], minQuality: "ling" });
    r.setDrops([loot("eq", 1, 0), loot("mat", 1, 0, { category: "material" }), loot("low", 1, 0, { quality: "fan" }), loot("far", 10, 0)]);
    r.hud.autoTick();
    expect(r.picks).toEqual([{ ids: ["eq"], requestId: undefined }]);
  });
  it("他人保护中、背包满、在途的不发", () => {
    const r = rig();
    r.setRules(ALL_ON);
    r.setDrops([loot("other", 1, 0, { owner: "other", protectUntilMs: NOW + 5_000 }), loot("busy", 1, 0)]);
    r.setPending(["busy"]);
    r.hud.autoTick();
    r.setPending([]);
    r.setBagFull(true);
    r.setDrops([loot("x", 1, 0)]);
    r.hud.autoTick();
    expect(r.picks).toEqual([]);
  });
  it("同一件只自动发一次（被拒后留在地上不刷请求）；离开范围再回来才重试", () => {
    const r = rig();
    r.setRules(ALL_ON);
    r.hud.autoTick();
    r.hud.settled("auto1", false);
    r.advance(1000);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(1);
    r.moveTo({ x: 20, y: 20 });
    r.hud.autoTick();
    r.moveTo({ x: 0, y: 0 });
    r.hud.autoTick();
    expect(r.picks.map((p) => p.ids)).toEqual([["near"], ["near"]]);
  });
});

describe("背包满：取资产视图里背包容器的格数", () => {
  it("占用格数到容量为满；视图还没到（无容器或容量 0）不算满", () => {
    const slots = (n: number) => Array.from({ length: n }, () => ({}));
    expect(bagFullOf({ capacity: 2, slots: slots(2) })).toBe(true);
    expect(bagFullOf({ capacity: 2, slots: slots(1) })).toBe(false);
    expect(bagFullOf({ capacity: 0, slots: [] })).toBe(false);
    expect(bagFullOf(null)).toBe(false);
  });
});

describe("自动拾取限流：同一时间只有一单在途，被拒后退避", () => {
  it("在途时不再发新的；结果回来（成功）后下一次照常发", () => {
    const r = rig();
    r.setRules(ALL_ON);
    r.hud.autoTick();
    r.setDrops([loot("near", 1, 1), loot("new", 1, 0)]);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(1);
    r.hud.settled("auto1", true);
    r.hud.autoTick();
    expect(r.picks.map((p) => p.ids)).toEqual([["near"], ["new"]]);
  });
  it("被拒后按退避时间等，连续被拒翻倍到上限，成功后复位", () => {
    const r = rig();
    r.setRules(ALL_ON);
    const fresh = (id: string) => r.setDrops([loot(id, 1, 0)]);
    fresh("d1");
    r.hud.autoTick();
    r.hud.settled("auto1", false);
    fresh("d2");
    r.advance(999);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(1);
    r.advance(1);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(2);
    r.hud.settled("auto2", false);
    fresh("d3");
    r.advance(1999);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(2);
    r.advance(1);
    r.hud.autoTick();
    r.hud.settled("auto3", false);
    r.hud.settled("auto3", false);
    fresh("d4");
    r.advance(4000);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(4);
    r.hud.settled("auto4", true);
    fresh("d5");
    r.hud.autoTick();
    expect(r.picks).toHaveLength(5);
  });
  it("手动单取、全取的结果不影响自动拾取的在途与退避", () => {
    const r = rig();
    r.setRules(ALL_ON);
    r.hud.onPick("far", "rq1");
    r.hud.settled("rq1", false);
    r.hud.autoTick();
    expect(r.picks.map((p) => p.ids)).toEqual([["far"], ["near"]]);
  });
  it("在途过久没有结果：放开并按被拒退避", () => {
    const r = rig();
    r.setRules(ALL_ON);
    r.hud.autoTick();
    r.setDrops([loot("near", 1, 1), loot("new", 1, 0)]);
    r.advance(5000);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(1);
    r.advance(1000);
    r.hud.autoTick();
    expect(r.picks.map((p) => p.ids)).toEqual([["near"], ["new"]]);
  });

  it("超时没有结果的那件不换新 request_id 重发（拾取是资产命令，重试只能沿用原 ID，总指挥 2026-12-14）", () => {
    const r = rig();
    r.setRules(ALL_ON);
    r.hud.autoTick();
    // 拾取控制仍把它记为在途（没收到回复就不放开）。
    r.setPending(["near"]);
    for (let i = 0; i < 10; i++) {
      r.advance(5000);
      r.hud.autoTick();
    }
    expect(r.picks).toEqual([{ ids: ["near"], requestId: undefined }]);
    // 即使拾取控制放开了在途标记，自动拾取也不再对同一件发新请求（离开范围再回来才算新一轮）。
    r.setPending([]);
    r.advance(10_000);
    r.hud.autoTick();
    expect(r.picks).toHaveLength(1);
  });
});
