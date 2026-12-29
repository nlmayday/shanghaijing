// @vitest-environment jsdom
// 从 NPC 打开资产窗口（P2-C14）：仓库带菜单里 NPC 的实体 ID，商店带商店 ID 与页签；NPC 离开或自己倒下时关掉这些窗口；
// 背包“去仓库”只有仓库已从 NPC 打开时可用。开关按注入的值（提交的 asset-windows.json 里仓库、商店仍关）。
import { createAttrDetailStore } from "../../state/asset/attr-detail";
import { act, cleanup, render, renderHook, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { EntityKind, EntityRefSchema } from "../../gen/shj/v1/common_types_pb";
import { create } from "@bufbuild/protobuf";
import { tsp } from "../../i18n/shop";
import { tw } from "../../i18n/warehouse";
import { sequentialRequestIds } from "../../net/request-id";
import { createFakeClock } from "../../net/testing/fake-clock";
import { createAssetSession } from "../../state/asset";
import { createShopStore } from "../../state/asset/shop";
import { createItemCompare } from "../../state/asset/compare";
import { createTeleportStore } from "../../state/asset/teleport";
import { tm } from "../../i18n/map";
import { createFakeAssetNet, type FakeAssetNet } from "../../state/asset/testing/fake-net";
import { createWorldStore } from "../../state/world";
import { appearance, snapshotEnvelope, TEST_PARAMS } from "../../state/world/testing/fixtures";
import type { WorldState } from "../../state/world/types";
import { AssetWindows } from "../AssetWindows";
import type { AssetWindowFlags } from "../asset-windows";
import { useGameWindows } from "../GameWindows";
import type { WorldAssets } from "../world-assets";
import { useNpcWindows } from "./use-npc-windows";

afterEach(cleanup);

const NPC = 42n;
const ON: AssetWindowFlags = { bag: true, character: true, warehouse: true, shop: true, teleport: true, realm: false, quest: false };
const OFF: AssetWindowFlags = { bag: true, character: true, warehouse: false, shop: false, teleport: false, realm: false, quest: false };

/** 商店窗口懒加载，冷启动的模块导入在满载机器上会超过 findBy 默认的 1 秒。 */
const LAZY_MS = 5000;
const REALM_LIVE = { realmNode: 0, cultivation: null, inCombat: false, inSafeZone: true, lastNodeUp: null, arts: null };
const QUEST_LIVE = { log: { entries: [], trackLimit: 8 }, tracker: { phase: "ready" as const, entries: [], navigatingId: null, navigationFailed: false }, pins: [], objectiveKeys: new Map() };
const IDENTITY = { name: "", classId: "", realmNode: 0, attrs: [] };
function worldWith(npcVisible: boolean): WorldState {
  const store = createWorldStore(TEST_PARAMS);
  const npc = appearance(NPC);
  npc.ref = create(EntityRefSchema, { entityId: NPC, kind: EntityKind.NPC });
  store.applyEnvelope(snapshotEnvelope(100, npcVisible ? [npc] : []), 0);
  return store.get();
}

function fakeAssets(): { readonly assets: WorldAssets; readonly net: FakeAssetNet } {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  const shop = createShopStore(net);
  const teleport = createTeleportStore(net);
  return { net, assets: { session, shop, attrDetail: createAttrDetailStore(net), teleport, compare: createItemCompare(net), catalog: { name: (k) => k }, identity: () => IDENTITY, subscribeIdentity: () => () => undefined, realmLive: () => REALM_LIVE, questLive: () => QUEST_LIVE, cooldownOf: () => undefined, dispose: () => undefined } };
}

const useRig = (flags: AssetWindowFlags) => {
  const windows = useGameWindows(false, flags);
  const npc = useNpcWindows(windows);
  return { windows, npc };
};

describe("从 NPC 打开窗口", () => {
  it("仓库：打开仓库窗口并记下 NPC；“去仓库”此时可用", () => {
    const { result } = renderHook(() => useRig(ON));
    expect(result.current.npc.warehouseFromNpc).toBe(false);
    act(() => result.current.npc.open({ window: "warehouse", npcEntityId: NPC }));
    expect([...result.current.windows.open]).toEqual(["warehouse"]);
    expect(result.current.npc.context.warehouse).toBe(NPC);
    expect(result.current.npc.warehouseFromNpc).toBe(true);
  });

  it("仓库窗口被关掉后“去仓库”又禁用", () => {
    const { result } = renderHook(() => useRig(ON));
    act(() => result.current.npc.open({ window: "warehouse", npcEntityId: NPC }));
    act(() => result.current.windows.close("warehouse"));
    expect(result.current.npc.warehouseFromNpc).toBe(false);
  });

  it("开关关着：不打开", () => {
    const { result } = renderHook(() => useRig(OFF));
    act(() => result.current.npc.open({ window: "shop", npcName: "店主", npcEntityId: NPC, shopId: "svc_shop", tab: "buy" }));
    expect([...result.current.windows.open]).toEqual([]);
  });

  it("NPC 离开可见范围或自己倒下：关掉从 NPC 打开的窗口；NPC 还在时不关", () => {
    const { result } = renderHook(() => useRig(ON));
    act(() => {
      result.current.npc.open({ window: "warehouse", npcEntityId: NPC });
      result.current.npc.open({ window: "shop", npcName: "店主", npcEntityId: NPC, shopId: "svc_shop", tab: "sell" });
      result.current.npc.open({ window: "teleport", npcEntityId: NPC });
    });
    act(() => result.current.npc.prune(worldWith(true)));
    expect([...result.current.windows.open].sort()).toEqual(["shop", "teleport", "warehouse"]);
    act(() => result.current.npc.prune(worldWith(false)));
    expect([...result.current.windows.open]).toEqual([]);
    expect(result.current.npc.context).toEqual({ warehouse: null, shop: null, teleport: null });
  });

  it("走出服务距离（ISS-373）：只关超出距离的那个服务的窗口，没带距离的不按距离关", () => {
    const { result } = renderHook(() => useRig(ON));
    act(() => {
      result.current.npc.open({ window: "warehouse", npcEntityId: NPC, distanceMm: 3000 });
      result.current.npc.open({ window: "shop", npcName: "店主", npcEntityId: NPC, shopId: "svc_shop", tab: "sell", distanceMm: 5000 });
      result.current.npc.open({ window: "teleport", npcEntityId: NPC });
    });
    act(() => result.current.npc.prune(worldWith(true), { xMm: 3000, yMm: 0 }));
    expect([...result.current.windows.open].sort()).toEqual(["shop", "teleport", "warehouse"]);
    act(() => result.current.npc.prune(worldWith(true), { xMm: 4000, yMm: 0 }));
    expect([...result.current.windows.open].sort()).toEqual(["shop", "teleport"]);
    expect(result.current.npc.context.warehouse).toBeNull();
    act(() => result.current.npc.prune(worldWith(true), { xMm: 60_000, yMm: 0 }));
    expect([...result.current.windows.open]).toEqual(["teleport"]);
  });
});

describe("资产窗口挂载（开关开着）", () => {
  it("商店：挂商店窗口，向服务端要视图时带商店 ID 与 NPC", async () => {
    const { assets, net } = fakeAssets();
    const { result } = renderHook(() => useRig(ON));
    act(() => result.current.npc.open({ window: "shop", npcName: "店主", npcEntityId: NPC, shopId: "svc_shop", tab: "sell" }));
    render(<AssetWindows state={result.current.windows} assets={assets} npc={result.current.npc} at={() => ({ x: 0, y: 0 })} />);
    expect(await screen.findByRole("dialog", { name: tsp("loc.ui.shop.title_npc", { npc: "店主" }) }, { timeout: LAZY_MS })).toBeTruthy();
    await waitFor(() => expect(net.sentOf("shopViewRequest")[0]?.payload.value).toMatchObject({ shopId: "svc_shop", npcEntityId: NPC }));
  });

  it("仓库：从 NPC 打开时挂仓库窗口", async () => {
    const { assets } = fakeAssets();
    const { result } = renderHook(() => useRig(ON));
    act(() => result.current.npc.open({ window: "warehouse", npcEntityId: NPC }));
    render(<AssetWindows state={result.current.windows} assets={assets} npc={result.current.npc} at={() => ({ x: 0, y: 0 })} />);
    expect(await screen.findByRole("dialog", { name: tw("loc.ui.wh.title.window") })).toBeTruthy();
  });

  it("区域传送（P2-C10）：从传送 NPC 打开时挂传送窗口，带 NPC 要目的地视图", async () => {
    const { assets, net } = fakeAssets();
    const { result } = renderHook(() => useRig(ON));
    act(() => result.current.npc.open({ window: "teleport", npcEntityId: NPC }));
    render(<AssetWindows state={result.current.windows} assets={assets} npc={result.current.npc} at={() => ({ x: 0, y: 0 })} />);
    expect(await screen.findByRole("dialog", { name: tm("loc.ui.map.teleport.window_title") })).toBeTruthy();
    await waitFor(() => expect(net.sentOf("teleportDestinationsRequest")[0]?.payload.value).toMatchObject({ npcEntityId: NPC }));
  });
});
