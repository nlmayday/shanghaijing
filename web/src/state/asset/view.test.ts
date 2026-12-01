import { describe, expect, it } from "vitest";
import { AssetViewKind } from "../../gen/shj/v1/asset_pb";
import { AssetOperation, ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { container, fullView, instance, mark, stack, sync, wallet } from "./testing/fixtures";
import { applyAssetViewSync, containerEntries, containerOf, EMPTY_ASSETS, isLoaded, walletOf } from "./view";

const ids = (state: typeof EMPTY_ASSETS, kind: ContainerKind) => containerEntries(state, kind).map((e) => e.itemId);

describe("资产视图：快照与增量", () => {
  it("整份快照后，背包、仓库、装备栏、钱包与服务端一致", () => {
    const s = applyAssetViewSync(EMPTY_ASSETS, fullView());
    expect(ids(s, ContainerKind.BAG)).toEqual(["eq-1", "st-1"]);
    expect(containerEntries(s, ContainerKind.BAG)[1]?.stack?.amount).toBe(12n);
    expect(ids(s, ContainerKind.EQUIPPED)).toEqual(["eq-2"]);
    expect(containerEntries(s, ContainerKind.EQUIPPED)[0]?.equipSlot).toBe("slot_0");
    expect(ids(s, ContainerKind.CHAR_WAREHOUSE)).toEqual(["eq-3"]);
    expect(ids(s, ContainerKind.ACCOUNT_WAREHOUSE)).toEqual([]);
    expect(containerOf(s, ContainerKind.BAG)?.capacity).toBe(30);
    expect(walletOf(s, "lingshi")?.balance).toBe(1200n);
    expect(s.configHash).toBe("cfg-1");
    expect(isLoaded(s, AssetViewKind.CONTAINERS)).toBe(true);
    expect(isLoaded(s, AssetViewKind.WALLETS)).toBe(true);
  });

  it("没收到快照前什么都没有加载（显示加载中，不显示 0）", () => {
    expect(isLoaded(EMPTY_ASSETS, AssetViewKind.WALLETS)).toBe(false);
    expect(walletOf(EMPTY_ASSETS, "lingshi")).toBeNull();
    expect(containerOf(EMPTY_ASSETS, ContainerKind.BAG)).toBeNull();
  });

  it("增量按 ID 覆盖：容器、堆叠、钱包；移出的物品删掉；其余不动", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const next = applyAssetViewSync(
      base,
      sync({
        full: false,
        containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "st-2"], 2n)],
        stacks: [stack("st-1", 5n, { version: 2n }), stack("st-2", 1n)],
        removedItemIds: ["eq-1"],
        wallets: [wallet("lingshi", 1150n, 2n)],
      }),
    );
    expect(ids(next, ContainerKind.BAG)).toEqual(["st-1", "st-2"]);
    expect(containerEntries(next, ContainerKind.BAG)[0]?.stack?.amount).toBe(5n);
    expect(next.items.has("eq-1")).toBe(false);
    expect(ids(next, ContainerKind.EQUIPPED)).toEqual(["eq-2"]);
    expect(walletOf(next, "lingshi")?.balance).toBe(1150n);
    // 不改原状态（不可变）。
    expect(walletOf(base, "lingshi")?.balance).toBe(1200n);
  });

  it("旧版本不覆盖新版本（乱序到达的增量）", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, wallets: [wallet("lingshi", 900n, 5n)], items: [instance("eq-9", { version: 4n, enhanceLevel: 3 })] }));
    const next = applyAssetViewSync(base, sync({ full: false, wallets: [wallet("lingshi", 1000n, 4n)], items: [instance("eq-9", { version: 3n, enhanceLevel: 1 })] }));
    expect(walletOf(next, "lingshi")?.balance).toBe(900n);
    expect(next.items.get("eq-9")?.enhanceLevel).toBe(3);
  });

  it("整份替换只替换请求的种类：只要钱包时容器原样保留", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const next = applyAssetViewSync(base, sync({ full: true, wallets: [wallet("lingshi", 50n, 9n)] }), [AssetViewKind.WALLETS]);
    expect(walletOf(next, "lingshi")?.balance).toBe(50n);
    expect(ids(next, ContainerKind.BAG)).toEqual(["eq-1", "st-1"]);
  });

  it("待处理标记随视图保存", () => {
    const s = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, pending: [mark("r-1", AssetOperation.ITEM_DISCARD, ["eq-1"])] }));
    expect(s.pendingMarks.get("r-1")?.targetIds).toEqual(["eq-1"]);
    expect(isLoaded(s, AssetViewKind.PENDING_MARKS)).toBe(true);
  });
});
