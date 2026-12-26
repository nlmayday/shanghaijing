// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetOperation, Binding, CapacitySourceKind, ContainerKind, ExpansionKind, ItemClass, StackCategory } from "../../../gen/shj/v1/asset_types_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, fullView, instance, mark, stack, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { bagViewFromAssets, type BagCatalog } from "./bag-assets";
import { ConnectedBagWindow } from "./ConnectedBagWindow";

afterEach(cleanup);

const CATALOG: BagCatalog = { name: (key) => `名:${key}` };

const notBusy = () => false;

describe("背包视图由资产状态层填充（P2-C01 接线）", () => {
  it("没有背包快照时为空（窗口显示加载中，不显示 0 格）", () => {
    expect(bagViewFromAssets(EMPTY_ASSETS, CATALOG, notBusy)).toBeNull();
  });

  it("按服务端格位排物品；装备与堆叠的名称、品阶、品类、数量、绑定、锁定都取自视图", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({
        full: true,
        containers: [container(ContainerKind.BAG, "bag", 30, ["st-2", "eq-1", "st-1"])],
        items: [instance("eq-1", { qualityId: "bao", locked: true, binding: Binding.UNBOUND })],
        stacks: [stack("st-1", 12n, { templateId: "mat_herb", category: StackCategory.MATERIAL, qualityId: "fan" }), stack("st-2", 3n, { templateId: "pill_hp", binding: Binding.UNBOUND, category: StackCategory.CONSUMABLE, qualityId: "ling" })],
      }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.capacity).toMatchObject({ used: 3, total: 30 });
    expect(bag?.items.map((i) => [i.instanceId, i.name, i.quality, i.category, i.count, i.bound, i.locked])).toEqual([
      ["st-2", "名:cfg.item.mat_herb", "ling", "consumable", 3, false, false],
      ["eq-1", "名:cfg.item.eq_sword", "bao", "equipment", 1, false, true],
      ["st-1", "名:cfg.item.mat_herb", "fan", "material", 12, true, false],
    ]);
  });

  it("兽魂实例（item_class）归“兽魂”品类，不再按装备显示；品阶与品类不靠目录（S07b）", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["so-1", "eq-1", "st-9"])], items: [instance("so-1", { itemClass: ItemClass.BEAST_SOUL, qualityId: "xian" }), instance("eq-1", { itemClass: ItemClass.EQUIPMENT })], stacks: [stack("st-9", 1n, { category: StackCategory.UNSPECIFIED, qualityId: "" })] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => [i.instanceId, i.category, i.quality])).toEqual([
      ["so-1", "soul", "xian"],
      ["eq-1", "equipment", "ling"],
      ["st-9", "material", null],
    ]);
  });

  it("堆叠的冷却组取自视图（StackView.cooldown_group，后端 0ed9bf30）；没有为空串时不给", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "st-2"])], stacks: [stack("st-1", 5n, { cooldownGroup: "CONSUMABLE" }), stack("st-2", 1n)] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => i.cooldownGroup ?? null)).toEqual(["CONSUMABLE", null]);
  });

  it("堆叠的冷却时长取自视图（StackView.cooldown_ms），快捷栏用它先显示预测冷却；没有冷却不给", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "st-2"])], stacks: [stack("st-1", 5n, { cooldownGroup: "CONSUMABLE", cooldownMs: 15_000n }), stack("st-2", 1n)] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => i.cooldownMs ?? null)).toEqual([15_000, null]);
  });

  it("堆叠带模板 ID（快捷栏按模板认物品）；装备实例不给", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "eq-1"])], items: [instance("eq-1", {})], stacks: [stack("st-1", 5n, { templateId: "pill_hp" })] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => i.templateId ?? null)).toEqual(["pill_hp", null]);
  });

  it("堆叠的阶数（realm_tier，0 为无阶）与锁定取自视图（后端 bffb6be0）", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "st-2"])], stacks: [stack("st-1", 5n, { realmTier: 3, locked: true }), stack("st-2", 1n, { realmTier: 0 })] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => [i.instanceId, i.tier ?? null, i.locked])).toEqual([
      ["st-1", 3, true],
      ["st-2", null, false],
    ]);
  });

  it("装备实例的阶数（realm_tier）与穿戴所需节点（required_realm_node）取自视图，0 时不给（ISS-357，后端 662ad7f1）", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1", "eq-2"])], items: [instance("eq-1", { realmTier: 2, requiredRealmNode: 7 }), instance("eq-2", {})] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => [i.instanceId, i.tier ?? null, i.requiredNode ?? null])).toEqual([
      ["eq-1", 2, 7],
      ["eq-2", null, null],
    ]);
  });

  // 总指挥 2026-12-08：物品模板（item_templates）录入前堆叠没有 name_key 与品阶。名称不显示模板 ID，显示“未鉴定物品”
  // 并加淡灰角标；拿不到品阶时不画品阶色框。
  // 总指挥 2026-12-14：装备名由客户端用模板 ID 查文案表，服务端不必下发 name_key。
  // 后端 302d198c：ItemInstanceView.icon_asset_id = 29、StackView.icon_asset_id = 18，取模板原值。
  it("图标取视图的 icon_asset_id；空或不是合法资源 ID 时不给（格子画占位字）", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({
        full: true,
        containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1", "eq-2", "st-1", "st-2"])],
        items: [instance("eq-1", { iconAssetId: "EQP_EQLQWPNQM_DEFAULT_ICON_V001" }), instance("eq-2", { iconAssetId: "" })],
        stacks: [stack("st-1", 3n, { iconAssetId: "MAT_QINGSHISHA_DEFAULT_ICON_V001" }), stack("st-2", 1n, { iconAssetId: "not an id" })],
      }),
    );
    const icons = Object.fromEntries((bagViewFromAssets(assets, CATALOG, notBusy)?.items ?? []).map((i) => [i.instanceId, i.iconId]));
    expect(icons).toEqual({ "eq-1": "EQP_EQLQWPNQM_DEFAULT_ICON_V001", "eq-2": undefined, "st-1": "MAT_QINGSHISHA_DEFAULT_ICON_V001", "st-2": undefined });
  });

  it("装备实例没有 name_key 时按模板 ID 取名（loc.item.<模板>.name）", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1"])], items: [instance("eq-1", { templateId: "eq_lq_wpn_qm", nameKey: "" })] }),
    );
    expect(bagViewFromAssets(assets, CATALOG, notBusy)?.items[0]?.name).toBe("名:loc.item.eq_lq_wpn_qm.name");
  });

  it("堆叠没有名称：显示“未鉴定物品”并标 unnamed，不显示模板 ID；没有品阶时 quality 为 null", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "st-2"])], stacks: [stack("st-1", 5n, { templateId: "mat_raw", nameKey: "", qualityId: "" }), stack("st-2", 1n, { nameKey: "cfg.item.mat_herb", qualityId: "ling" })] }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.items.map((i) => [i.instanceId, i.name, i.unnamed === true, i.quality])).toEqual([
      ["st-1", "未鉴定物品", true, null],
      ["st-2", "名:cfg.item.mat_herb", false, "ling"],
    ]);
  });

  it("容量来源、下一次扩容、总上限取自容器视图（S07b）；各项之和等于容量", () => {
    const base = container(ContainerKind.BAG, "bag", 70, ["st-1"], 1n, [], {
      capacitySources: [{ kind: CapacitySourceKind.BASE, slots: 60 }, { kind: CapacitySourceKind.REALM_BREAKTHROUGH, slots: 10 }],
      nextExpansion: { kind: ExpansionKind.REALM_BREAKTHROUGH, node: 9, bonusSlots: 5 },
      capacityLimit: 120,
    });
    const assets = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, containers: [base], stacks: [stack("st-1", 1n)] }));
    const cap = bagViewFromAssets(assets, CATALOG, notBusy)?.capacity;
    expect(cap).toMatchObject({ used: 1, total: 70, sources: [{ kind: "base", slots: 60 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 9, limit: 120, nextExpansion: { kind: "realm", node: 9, bonusSlots: 5 } });
  });

  it("没有后续突破节点（付费或不再扩容）时免费扩容节点为 null；服务端没给来源的旧视图保持不显示", () => {
    const paid = container(ContainerKind.BAG, "bag", 120, [], 1n, [], { capacitySources: [{ kind: CapacitySourceKind.BASE, slots: 120 }], nextExpansion: { kind: ExpansionKind.PAID_CONVENIENCE, node: 0, bonusSlots: 10 } });
    const cap = bagViewFromAssets(applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, containers: [paid] })), CATALOG, notBusy)?.capacity;
    expect(cap).toMatchObject({ nextFreeExpandNode: null, nextExpansion: { kind: "paid", bonusSlots: 10 } });
    const old = container(ContainerKind.BAG, "bag", 30, []);
    const oldCap = bagViewFromAssets(applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, containers: [old] })), CATALOG, notBusy)?.capacity;
    expect(oldCap?.sources).toEqual([]);
    expect(oldCap?.nextFreeExpandNode).toBeUndefined();
  });

  it("待处理的实例标为 pending（格子显示锁定角标）", () => {
    const assets = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const bag = bagViewFromAssets(assets, CATALOG, (id) => id === "st-1");
    expect(bag?.items.map((i) => i.pending)).toEqual([false, true]);
  });

  it("接到会话的背包窗口：快照前加载中，快照后显示物品，待处理物品带角标", () => {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
    session.start();
    render(<ConnectedBagWindow session={session} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
    expect(screen.queryByTestId("bag-grid")).toBeNull();
    const view = fullView();
    view.pending = [mark("x-1", AssetOperation.ITEM_DISCARD, ["eq-1"])];
    act(() => net.deliver(syncPayload(view), net.sentOf("assetViewRequest")[0]?.requestId));
    const grid = screen.getByTestId("bag-grid");
    expect(grid.querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(2);
    expect(grid.querySelectorAll(".ui-slot")).toHaveLength(30);
    expect(grid.querySelectorAll("[data-badge='pending']")).toHaveLength(1);
  });
});
