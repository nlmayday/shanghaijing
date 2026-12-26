// @vitest-environment jsdom
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { AssetOperation, ContainerKind, StackCategory } from "../gen/shj/v1/asset_types_pb";
import { AssetResult } from "../gen/shj/v1/asset_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { lookupCopy } from "../i18n";
import { errorCopyKey } from "../i18n/errors";
import { sequentialRequestIds } from "../net/request-id";
import { createFakeClock } from "../net/testing/fake-clock";
import { createAssetSession } from "../state/asset";
import { createFakeAssetNet } from "../state/asset/testing/fake-net";
import { container, result, resultPayload, stack, sync, syncPayload } from "../state/asset/testing/fixtures";
import { createLocalHotbarStore, withItemAt } from "../app/panels/hud/hotbar-layout";
import { useWorldHotbar } from "./use-world-hotbar";

afterEach(cleanup);

const view = (pillA = 5n, pillB = 3n) =>
  sync({
    full: true,
    containers: [container(ContainerKind.BAG, "bag", 6, ["pa", "pb", "mat"])],
    stacks: [
      stack("pa", pillA, { templateId: "pill_hp", nameKey: "cfg.item.pill", category: StackCategory.CONSUMABLE, version: 3n, cooldownGroup: "CONSUMABLE", cooldownMs: 15_000n }),
      stack("pb", pillB, { templateId: "pill_hp", nameKey: "cfg.item.pill", category: StackCategory.CONSUMABLE, version: 4n, cooldownGroup: "CONSUMABLE", cooldownMs: 15_000n }),
      stack("mat", 9n, { templateId: "mat_herb", nameKey: "cfg.item.herb", category: StackCategory.MATERIAL, version: 1n }),
    ],
  });

function setup(cooldownLeftMs = 0) {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("h"), clientBuild: "test" });
  session.start();
  const store = createLocalHotbarStore(null, "r1");
  store.save(withItemAt(store.load(), "4", "pill_hp"), 0);
  const source = { session, catalog: { name: (k: string) => `名:${k}` }, cooldownOf: () => (cooldownLeftMs > 0 ? { leftMs: cooldownLeftMs, totalMs: 5000 } : undefined) };
  const hook = renderHook(() => useWorldHotbar(source, store));
  act(() => net.deliver(syncPayload(view()), net.sentOf("assetViewRequest")[0]?.requestId));
  return { net, session, store, hook };
}

const sentCommands = (net: ReturnType<typeof createFakeAssetNet>) => net.sentOf("assetCommand").map((s) => (s.payload as { value: { operation: AssetOperation; requestId: string; body: { value: Record<string, unknown> } } }).value);

describe("物品快捷栏接资产会话", () => {
  // 世界包减重（2026-12-26）：物品提示的生成不进世界包，进世界后懒加载；加载完格子带上提示。
  it("格子带物品提示（提示生成懒加载完后）", async () => {
    const { hook } = setup();
    await waitFor(() => expect(hook.result.current?.cells.get("4")?.tip?.kind).toBe("stack"));
  });

  it("数量是同模板各堆叠之和；背包里的材料不算", () => {
    const { hook } = setup();
    expect(hook.result.current?.cells.get("4")).toMatchObject({ templateId: "pill_hp", name: "名:cfg.item.pill", count: 8 });
  });

  it("按键使用：发一条 ItemUse，数量 1，对第一堆；等结果期间不再发第二条", () => {
    const { net, hook } = setup();
    act(() => hook.result.current?.onUse("4"));
    const sent = sentCommands(net);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.operation).toBe(AssetOperation.ITEM_USE);
    expect(sent[0]?.body.value).toMatchObject({ itemId: "pa", amount: 1n });
    act(() => hook.result.current?.onUse("4"));
    expect(sentCommands(net)).toHaveLength(1);
    expect(hook.result.current?.cells.get("4")?.pending).toBe(true);
  });

  it("服务端拒绝：原因带到那一格，使用命令从命令表清掉", () => {
    const { net, session, hook } = setup();
    act(() => hook.result.current?.onUse("4"));
    const sent = sentCommands(net)[0];
    act(() => net.deliver(resultPayload(result(sent?.requestId ?? "", AssetResult.REJECTED, { errorCode: ErrorCode.BAG_ITEM_NOT_USABLE, operation: AssetOperation.ITEM_USE })), sent?.requestId));
    expect(hook.result.current?.failure).toMatchObject({ key: "4", text: lookupCopy(errorCopyKey(ErrorCode.BAG_ITEM_NOT_USABLE)) });
    expect([...session.get().commands.keys()].filter((k) => k.startsWith("use:"))).toEqual([]);
  });

  it("冷却中不发命令；冷却值来自服务端冷却列表", () => {
    const { net, hook } = setup(2000);
    expect(hook.result.current?.cells.get("4")?.cooldown).toEqual({ leftMs: 2000, totalMs: 5000 });
    act(() => hook.result.current?.onUse("4"));
    expect(sentCommands(net)).toHaveLength(0);
  });

  it("用完后格子保留、数量 0 且仍显示名字；再获得后恢复", () => {
    const { net, hook } = setup();
    act(() => net.deliver(syncPayload(sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 6, [])] }))));
    expect(hook.result.current?.cells.get("4")).toMatchObject({ count: 0, name: "名:cfg.item.pill" });
    act(() => net.deliver(syncPayload(view(2n, 0n))));
    expect(hook.result.current?.cells.get("4")).toMatchObject({ count: 2 });
  });

  it("放入与移出写进存储", () => {
    const { store, hook } = setup();
    act(() => hook.result.current?.onAssign("9", { templateId: "pill_mp", category: "consumable" }));
    expect(store.load().slots).toHaveLength(2);
    act(() => hook.result.current?.onClear("4"));
    expect(store.load().slots.map((c) => c.slot)).toEqual([8]);
  });

  it("没有存储时没有快捷栏", () => {
    expect(renderHook(() => useWorldHotbar(null, null)).result.current).toBeUndefined();
  });
});

// 总指挥 2026-12-26：用掉以后格子立即转冷却；服务端冷却（CooldownSync，自己状态通知）到达后以它为准。
describe("用掉后的冷却显示", () => {
  function live() {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("c"), clientBuild: "test" });
    session.start();
    const store = createLocalHotbarStore(null, "r2");
    store.save(withItemAt(store.load(), "4", "pill_hp"), 0);
    let server: { leftMs: number; totalMs: number } | undefined;
    const listeners = new Set<() => void>();
    const source = {
      session,
      catalog: { name: (k: string) => k },
      cooldownOf: () => server,
      subscribeIdentity: (fn: () => void) => {
        listeners.add(fn);
        return () => listeners.delete(fn);
      },
    };
    const hook = renderHook(() => useWorldHotbar(source, store));
    act(() => net.deliver(syncPayload(view()), net.sentOf("assetViewRequest")[0]?.requestId));
    const serverSends = (cd: { leftMs: number; totalMs: number }): void => {
      server = cd;
      act(() => listeners.forEach((fn) => fn()));
    };
    return { net, hook, serverSends };
  }

  it("按键后立即显示预测冷却，时长取物品的冷却时长，标为预测", () => {
    const { hook } = live();
    act(() => hook.result.current?.onUse("4"));
    const cd = hook.result.current?.cells.get("4")?.cooldown;
    expect(cd?.predicted).toBe(true);
    expect(cd?.totalMs).toBe(15_000);
    expect(cd?.leftMs).toBeGreaterThan(14_000);
  });

  it("服务端冷却到达（自己状态通知）：改用服务端的值，不再是预测", () => {
    const { hook, serverSends } = live();
    act(() => hook.result.current?.onUse("4"));
    serverSends({ leftMs: 14_700, totalMs: 15_000 });
    expect(hook.result.current?.cells.get("4")?.cooldown).toEqual({ leftMs: 14_700, totalMs: 15_000 });
  });

  it("使用被拒：预测清掉，不显示冷却", () => {
    const { net, hook } = live();
    act(() => hook.result.current?.onUse("4"));
    const sent = sentCommands(net)[0];
    act(() => net.deliver(resultPayload(result(sent?.requestId ?? "", AssetResult.REJECTED, { errorCode: ErrorCode.BAG_ITEM_NOT_USABLE, operation: AssetOperation.ITEM_USE })), sent?.requestId));
    expect(hook.result.current?.cells.get("4")?.cooldown).toBeUndefined();
  });
});
