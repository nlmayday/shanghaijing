// 从 NPC 菜单选服务（P2-C14）：仓库、商店、出售回购分别打开哪个窗口、带哪个 NPC 与商店 ID；
// 资产窗口开关（asset-windows.json）关着时该服务显示“即将开放”；NPC 离开或自己倒下时关掉从 NPC 打开的窗口。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { NpcServiceEntrySchema, NpcServiceMenuSchema, NpcServiceType } from "../../gen/shj/v1/world_npc_pb";
import { appearance, snapshotEnvelope, TEST_PARAMS } from "../../state/world/testing/fixtures";
import { createWorldStore } from "../../state/world";
import { menuRows } from "../../app/panels/npc/npc-menu-model";
import type { AssetWindowFlags } from "../asset-windows";
import type { WorldState } from "../../state/world/types";
import { npcName } from "../../i18n/npc";
import { clientSupports, goSellRequest, npcWindowsStale, routeService, type NpcWindowRequest } from "./npc-route";

const NPC = 42n;
const OFF: AssetWindowFlags = { bag: true, character: true, warehouse: false, shop: false, teleport: false, realm: false, quest: false };
const ON: AssetWindowFlags = { bag: true, character: true, warehouse: true, shop: true, teleport: true, realm: false, quest: false };

const entry = (init: MessageInitShape<typeof NpcServiceEntrySchema>) => create(NpcServiceEntrySchema, { open: true, ...init });
const menuOf = (...services: ReturnType<typeof entry>[]) => create(NpcServiceMenuSchema, { npcEntityId: NPC, npcId: "npc_fx_merchant", services });
const WH = entry({ serviceId: "svc_wh", type: NpcServiceType.WAREHOUSE });
const SHOP = entry({ serviceId: "svc_shop", type: NpcServiceType.SHOP });
const BUYBACK = entry({ serviceId: "svc_bb", type: NpcServiceType.BUYBACK });

const route = (menu: ReturnType<typeof menuOf>, serviceId: string): NpcWindowRequest | null => {
  const row = menuRows(menu, clientSupports(ON)).find((r) => r.serviceId === serviceId);
  return row === undefined ? null : routeService(row, menu);
};

describe("客户端能打开哪些服务（按资产窗口开关）", () => {
  it("开关关着：仓库、商店、出售回购都不能开", () => {
    const can = clientSupports(OFF);
    expect([NpcServiceType.WAREHOUSE, NpcServiceType.SHOP, NpcServiceType.BUYBACK].map(can)).toEqual([false, false, false]);
  });

  it("开关开着：仓库看 warehouse，商店与出售回购看 shop，传送看 teleport；市场、炼器、兽魂修复、任务一律不能开", () => {
    expect(clientSupports(OFF)(NpcServiceType.TRANSPORT)).toBe(false);
    expect(clientSupports({ ...OFF, teleport: true, realm: false, quest: false })(NpcServiceType.TRANSPORT)).toBe(true);
    expect(clientSupports({ ...OFF, warehouse: true })(NpcServiceType.WAREHOUSE)).toBe(true);
    expect(clientSupports({ ...OFF, shop: true })(NpcServiceType.SHOP)).toBe(true);
    expect(clientSupports({ ...OFF, shop: true })(NpcServiceType.BUYBACK)).toBe(true);
    const can = clientSupports(ON);
    expect([NpcServiceType.MARKET, NpcServiceType.FORGE, NpcServiceType.SOUL_REPAIR, NpcServiceType.QUEST].map(can)).toEqual([false, false, false, false]);
  });
});

describe("选服务打开哪个窗口", () => {
  it("仓库：打开仓库窗口，带菜单里 NPC 的实体 ID", () => {
    expect(route(menuOf(WH), "svc_wh")).toEqual({ window: "warehouse", npcEntityId: NPC });
  });

  it("商店：同一 NPC 有出售回购服务时打开商店购买页，商店 ID 即服务 ID，出售与回购页照开", () => {
    expect(route(menuOf(SHOP, BUYBACK), "svc_shop")).toEqual({ window: "shop", npcEntityId: NPC, npcName: npcName("npc_fx_merchant"), shopId: "svc_shop", tab: "buy" });
  });

  it("商店：同一 NPC 没有出售回购服务时只开购买页（服务端只在有 BUYBACK 服务的 NPC 处收购，出售预览会回 WORLD_NPC_OUT_OF_RANGE）", () => {
    expect(route(menuOf(SHOP), "svc_shop")).toEqual({ window: "shop", npcEntityId: NPC, npcName: npcName("npc_fx_merchant"), shopId: "svc_shop", tab: "buy", buyOnly: true });
  });

  it("出售回购：打开商店出售页；同一 NPC 有商店时用那个商店的 ID", () => {
    expect(route(menuOf(WH, SHOP, BUYBACK), "svc_bb")).toEqual({ window: "shop", npcEntityId: NPC, npcName: npcName("npc_fx_merchant"), shopId: "svc_shop", tab: "sell" });
  });

  it("区域传送（P2-C10）：打开传送窗口，带菜单里 NPC 的实体 ID", () => {
    expect(route(menuOf(entry({ serviceId: "svc_tp", type: NpcServiceType.TRANSPORT })), "svc_tp")).toEqual({ window: "teleport", npcEntityId: NPC });
  });

  it("出售回购：同一 NPC 没有商店时不带商店 ID、只开出售与回购（服务端没有这个商店，要视图会回 WORLD_NPC_OUT_OF_RANGE；后端 2026-12-25）", () => {
    expect(route(menuOf(BUYBACK), "svc_bb")).toEqual({ window: "shop", npcEntityId: NPC, npcName: npcName("npc_fx_merchant"), shopId: "", tab: "sell", buybackOnly: true });
  });

  it("不可用的行不打开", () => {
    const menu = menuOf(WH);
    const row = menuRows(menu, clientSupports(OFF))[0];
    expect(row === undefined ? "none" : routeService(row, menu)).toBeNull();
  });
});

describe("从 NPC 打开的窗口什么时候关", () => {
  const stateWith = (npcVisible: boolean, life = LifeState.ALIVE) => {
    const store = createWorldStore(TEST_PARAMS);
    const npc = appearance(NPC);
    npc.ref = { $typeName: "shj.v1.EntityRef", entityId: NPC, kind: EntityKind.NPC };
    store.applyEnvelope(snapshotEnvelope(100, npcVisible ? [npc] : []), 0);
    const s = store.get();
    return s.self === null ? s : { ...s, self: { ...s.self, lifeState: life } };
  };

  it("NPC 还在、自己活着：不关", () => {
    expect(npcWindowsStale(stateWith(true), NPC)).toBe(false);
  });

  it("NPC 离开可见范围：关", () => {
    expect(npcWindowsStale(stateWith(false), NPC)).toBe(true);
  });

  it("自己倒下：关", () => {
    expect(npcWindowsStale(stateWith(true, LifeState.DEATH_COMMITTED), NPC)).toBe(true);
  });

  // P2-C05：仓库、商店、区域传送都要求不在战斗中（npc 服务 state_requirements 的 OUT_OF_COMBAT）：进战斗就关，与离开距离同一处理。
  it("自己进入战斗：关", () => {
    const s = stateWith(true);
    expect(npcWindowsStale(s.self === null ? s : { ...s, self: { ...s.self, inCombat: true } }, NPC)).toBe(true);
  });
});


// ISS-373（总指挥 2026-12-28）：服务条目带服务距离 distance_mm，自己走出这个距离就关掉从该服务打开的窗口；
// 0 表示服务端没给（旧版本），不按距离关。命令是否在距离内仍由服务端判。
describe("走出服务距离", () => {
  const visible = (): WorldState => {
    const store = createWorldStore(TEST_PARAMS);
    const npc = appearance(NPC, 10_000, 20_000);
    npc.ref = { $typeName: "shj.v1.EntityRef", entityId: NPC, kind: EntityKind.NPC };
    store.applyEnvelope(snapshotEnvelope(100, [npc]), 0);
    return store.get();
  };

  it("距离正好等于服务距离不关，超出 1 毫米就关", () => {
    expect(npcWindowsStale(visible(), NPC, { xMm: 13_000, yMm: 20_000 }, 3000)).toBe(false);
    expect(npcWindowsStale(visible(), NPC, { xMm: 10_000, yMm: 23_001 }, 3000)).toBe(true);
  });

  it("服务距离为 0 或拿不到自己的位置：不按距离关", () => {
    expect(npcWindowsStale(visible(), NPC, { xMm: 90_000, yMm: 0 }, 0)).toBe(false);
    expect(npcWindowsStale(visible(), NPC, null, 3000)).toBe(false);
  });

  it("打开窗口的请求带上所选服务自己的服务距离；没给距离的不带", () => {
    const wh = entry({ serviceId: "svc_wh", type: NpcServiceType.WAREHOUSE, distanceMm: 3000 });
    const shop = entry({ serviceId: "svc_shop", type: NpcServiceType.SHOP, distanceMm: 5000 });
    const bb = entry({ serviceId: "svc_bb", type: NpcServiceType.BUYBACK, distanceMm: 4000 });
    const tp = entry({ serviceId: "svc_tp", type: NpcServiceType.TRANSPORT, distanceMm: 2500 });
    const menu = menuOf(wh, shop, bb, tp);
    expect(route(menu, "svc_wh")).toMatchObject({ window: "warehouse", distanceMm: 3000 });
    expect(route(menu, "svc_shop")).toMatchObject({ window: "shop", tab: "buy", distanceMm: 5000 });
    expect(route(menu, "svc_bb")).toMatchObject({ window: "shop", tab: "sell", distanceMm: 4000 });
    expect(route(menu, "svc_tp")).toMatchObject({ window: "teleport", distanceMm: 2500 });
    expect(route(menuOf(WH), "svc_wh")).toEqual({ window: "warehouse", npcEntityId: NPC });
  });
});


// P2-C03：背包“去出售”——之前从商店 NPC 打开过（且这家能出售）就按出售页重开它；没有、或这家只能购买就不行（按钮禁用写原因）。
describe("背包“去出售”", () => {
  const shop = { npcEntityId: NPC, npcName: "货郎", shopId: "shop_a", tab: "buy" as const };
  it("从商店 NPC 打开过：按出售页重开同一家", () => {
    expect(goSellRequest(shop)).toEqual({ window: "shop", npcEntityId: NPC, npcName: "货郎", shopId: "shop_a", tab: "sell" });
  });
  it("只有出售回购的 NPC 照样按出售页开", () => {
    expect(goSellRequest({ ...shop, buybackOnly: true })).toEqual({ window: "shop", npcEntityId: NPC, npcName: "货郎", shopId: "shop_a", tab: "sell", buybackOnly: true });
  });
  it("没打开过商店、或这家只能购买：不行", () => {
    expect(goSellRequest(null)).toBeNull();
    expect(goSellRequest({ ...shop, buyOnly: true })).toBeNull();
  });
});
