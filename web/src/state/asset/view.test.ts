import { describe, expect, it } from "vitest";
import { AssetViewKind } from "../../gen/shj/v1/asset_pb";
import { AssetOperation, ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { container, fullView, instance, mark, stack, sync, wallet } from "./testing/fixtures";
import { applyAssetViewSync, containerEntries, containerOf, EMPTY_ASSETS, isLoaded, setEmptyKindsSink, walletOf } from "./view";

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

  // proto AssetViewSync.full 注释：带了的容器整个覆盖，原在格里、新视图里不在的物品已离开（丢弃、喝掉最后一瓶不另发 removed_item_ids）。
  // 2026-12-31 C16 实跑：丢弃一堆归血散后背包格没了它，堆叠表里却一直留着（开发探针与按堆叠表计数的地方读到旧值）。
  it("增量覆盖的容器里不再有的堆叠与实例从表里删掉（没带 removed_item_ids 也删）", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const next = applyAssetViewSync(base, sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1"], 2n)] }));
    expect(ids(next, ContainerKind.BAG)).toEqual(["eq-1"]);
    expect(next.stacks.has("st-1")).toBe(false);
    expect(next.items.has("eq-1")).toBe(true);
  });

  it("从一个容器移到另一个容器（两个容器都在本次增量里）的不删", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const next = applyAssetViewSync(
      base,
      sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1"], 2n), container(ContainerKind.CHAR_WAREHOUSE, "wh-char", 40, ["eq-3", "eq-1"], 2n)] }),
    );
    expect(next.items.has("eq-1")).toBe(true);
    expect(ids(next, ContainerKind.CHAR_WAREHOUSE)).toEqual(["eq-3", "eq-1"]);
  });

  it("本次增量里带了详情的不删（移到容器以外的地方由详情的位置说明）；旧版本的容器视图不生效也不删", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const moved = applyAssetViewSync(base, sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1"], 2n)], stacks: [stack("st-1", 12n, { version: 2n })] }));
    expect(moved.stacks.has("st-1")).toBe(true);
    const newer = applyAssetViewSync(base, sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1", "st-1"], 5n)] }));
    const stale = applyAssetViewSync(newer, sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1"], 3n)] }));
    expect(stale.stacks.has("st-1")).toBe(true);
  });

  it("增量不带钱包（只带账本行的推送、钱包为空）时余额保留，不清成 0（P2-C12b）", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const next = applyAssetViewSync(base, sync({ full: false, wallets: [] }));
    expect(walletOf(next, "lingshi")?.balance).toBe(1200n);
    expect(isLoaded(next, AssetViewKind.WALLETS)).toBe(true);
    expect(ids(next, ContainerKind.BAG)).toEqual(["eq-1", "st-1"]);
  });

  it("旧版本不覆盖新版本（乱序到达的增量）", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, wallets: [wallet("lingshi", 900n, 5n)], items: [instance("eq-9", { version: 4n, enhanceLevel: 3 })] }));
    const next = applyAssetViewSync(base, sync({ full: false, wallets: [wallet("lingshi", 1000n, 4n)], items: [instance("eq-9", { version: 3n, enhanceLevel: 1 })] }));
    expect(walletOf(next, "lingshi")?.balance).toBe(900n);
    expect(next.items.get("eq-9")?.enhanceLevel).toBe(3);
  });

  it("整份视图 kinds_included 为空：什么都不动并告警一次，不退回全部种类（proto 注释 a13d4401）", () => {
    const warned: string[] = [];
    setEmptyKindsSink((detail) => warned.push(detail));
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const next = applyAssetViewSync(base, sync({ full: true, kindsIncluded: [], configHash: "cfg-2" }));
    expect(walletOf(next, "lingshi")?.balance).toBe(1200n);
    expect(ids(next, ContainerKind.BAG)).toEqual(["eq-1", "st-1"]);
    expect(next.configHash).toBe("cfg-1");
    expect(warned).toHaveLength(1);
    setEmptyKindsSink(null);
  });

  it("待处理标记随视图保存", () => {
    const s = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, pending: [mark("r-1", AssetOperation.ITEM_DISCARD, ["eq-1"])] }));
    expect(s.pendingMarks.get("r-1")?.targetIds).toEqual(["eq-1"]);
    expect(isLoaded(s, AssetViewKind.PENDING_MARKS)).toBe(true);
  });

  it("整份视图只替换 kinds_included 列出的种类，不看当初请求的种类（S07b）", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, fullView());
    // 请求时给的是全部种类，但服务端这条只列了钱包：容器必须保留。
    const next = applyAssetViewSync(base, sync({ full: true, kindsIncluded: [AssetViewKind.WALLETS], wallets: [wallet("lingshi", 50n, 9n)] }));
    expect(walletOf(next, "lingshi")?.balance).toBe(50n);
    expect(ids(next, ContainerKind.BAG)).toEqual(["eq-1", "st-1"]);
  });

  it("列出的种类即使为空也整体替换（PENDING_MARKS 为空＝没有进行中命令）", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, pending: [mark("r-1", AssetOperation.ITEM_DISCARD, ["eq-1"])] }));
    const next = applyAssetViewSync(base, sync({ full: true, kindsIncluded: [AssetViewKind.PENDING_MARKS] }));
    expect(next.pendingMarks.size).toBe(0);
  });

  it("pending_cleared：删掉对应的待处理标记与实例、堆叠上的待处理标记；增量里的 pending 只加不删", () => {
    const base = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, pending: [mark("r-1", AssetOperation.ITEM_DISCARD, ["eq-1"]), mark("r-2", AssetOperation.ITEM_DISCARD, ["st-1"])], items: [instance("eq-1", { pendingRequestId: "r-1" })], stacks: [stack("st-1", 2n, { pendingRequestId: "r-2" })] }),
    );
    const next = applyAssetViewSync(base, sync({ full: false, pendingCleared: ["r-1"] }));
    expect(next.pendingMarks.has("r-1")).toBe(false);
    expect(next.pendingMarks.has("r-2")).toBe(true);
    expect(next.items.get("eq-1")?.pendingRequestId).toBe("");
    expect(next.stacks.get("st-1")?.pendingRequestId).toBe("r-2");
    expect(base.pendingMarks.has("r-1")).toBe(true);
  });
});

// P2-B16：本角色的快捷栏布局随资产视图下发；kinds_included 含 HOTBAR 时整体替换，命令结果里带了就更新。
describe("资产视图：快捷栏布局", () => {
  it("整份视图含 HOTBAR 时替换；不含时保持；命令结果增量里带了就更新", () => {
    const hotbar = { version: 2n, slots: [], barCount: 2, slotsPerBar: 10 };
    const full = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, kindsIncluded: [AssetViewKind.HOTBAR], hotbar }));
    expect(full.hotbar?.version).toBe(2n);
    const other = applyAssetViewSync(full, sync({ full: true, kindsIncluded: [AssetViewKind.WALLETS] }));
    expect(other.hotbar?.version).toBe(2n);
    const delta = applyAssetViewSync(other, sync({ hotbar: { ...hotbar, version: 3n } }));
    expect(delta.hotbar?.version).toBe(3n);
  });
});
