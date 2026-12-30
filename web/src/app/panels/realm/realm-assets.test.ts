import { describe, expect, it } from "vitest";
import { ContainerKind, ExpansionKind } from "../../../gen/shj/v1/asset_types_pb";
import { container, sync } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { nodeUpOf, realmViewOf } from "./realm-assets";

const name = (id: string) => `技:${id}`;

describe("境界页视图取自服务端（B09 CultivationState + 背包与仓库的下一次扩容）", () => {
  const cult = { current: 300, required: 1000, breakthroughReady: false, nodeNameKey: "loc.realm.node.3", breakthroughEnabled: false, nextUnlockIds: [], full: false, nextNode: 4 };

  it("当前节点、修为进度、下一节点；没有扩容信息与解锁时为空", () => {
    expect(realmViewOf({ realmNode: 3, cultivation: cult }, EMPTY_ASSETS, name)).toEqual({
      node: 3,
      cultivation: { current: 300, needed: 1000 },
      full: false,
      nextNode: 4,
      nextUnlocks: [],
      nextFreeExpand: null,
      breakthroughEntry: null,
    });
  });

  // P2-C12b：下一节点取服务端 CultivationState.next_node（不再按当前节点 +1 推算）；最后节点为 0，显示满级。
  it("下一节点取服务端 next_node；为 0（最后节点）时没有下一节点", () => {
    expect(realmViewOf({ realmNode: 3, cultivation: { ...cult, nextNode: 7 } }, EMPTY_ASSETS, name)?.nextNode).toBe(7);
    expect(realmViewOf({ realmNode: 20, cultivation: { ...cult, nextNode: 0 } }, EMPTY_ASSETS, name)?.nextNode).toBeNull();
  });

  it("没有修为状态时为空（窗口显示加载中）", () => {
    expect(realmViewOf({ realmNode: 3, cultivation: null }, EMPTY_ASSETS, name)).toBeNull();
  });

  // P2-B09c（总指挥 2026-12-15）：“已满”改取服务端 cultivation_full（入口关着时 breakthrough_ready 为假，但修为照样满了、会被截）。
  it("已满取 cultivation_full，与突破入口开关无关", () => {
    expect(realmViewOf({ realmNode: 4, cultivation: { ...cult, breakthroughReady: false, breakthroughEnabled: false, full: true } }, EMPTY_ASSETS, name)?.full).toBe(true);
    expect(realmViewOf({ realmNode: 4, cultivation: { ...cult, breakthroughReady: false, full: false } }, EMPTY_ASSETS, name)?.full).toBe(false);
  });

  it("已满取 cultivation_full；突破入口只看 breakthrough_enabled，标临时入口；下一节点解锁按技能 id 取名", () => {
    const v = realmViewOf({ realmNode: 4, cultivation: { ...cult, breakthroughReady: true, breakthroughEnabled: true, nextUnlockIds: ["zyw_a2"], full: true } }, EMPTY_ASSETS, name);
    expect(v).toMatchObject({ full: true, breakthroughEntry: { temporary: true }, nextUnlocks: ["技:zyw_a2"] });
    expect(realmViewOf({ realmNode: 4, cultivation: { ...cult, breakthroughReady: true, breakthroughEnabled: false } }, EMPTY_ASSETS, name)?.breakthroughEntry).toBeNull();
  });

  it("下一次免费扩容：取背包与角色仓库视图里的突破扩容（节点与格数）", () => {
    const bag = container(ContainerKind.BAG, "bag", 60, []);
    const wh = container(ContainerKind.CHAR_WAREHOUSE, "wh", 40, []);
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({
        full: true,
        containers: [
          { ...bag, nextExpansion: { $typeName: "shj.v1.NextExpansion", kind: ExpansionKind.REALM_BREAKTHROUGH, node: 5, bonusSlots: 10 } },
          { ...wh, nextExpansion: { $typeName: "shj.v1.NextExpansion", kind: ExpansionKind.REALM_BREAKTHROUGH, node: 5, bonusSlots: 8 } },
        ],
      }),
    );
    expect(realmViewOf({ realmNode: 3, cultivation: cult }, assets, name)?.nextFreeExpand).toEqual({ node: 5, bagSlots: 10, warehouseSlots: 8 });
  });
});

describe("节点提升提示（RealmNodeChanged + 同 tick 的 AttributesSync）", () => {
  it("属性按前后两次面板列出变化的项；解锁按技能 id 取名", () => {
    const before = [
      { id: "hp_max" as const, effective: 720, cap: null, overflow: 0, unit: "flat" as const },
      { id: "attack" as const, effective: 29, max: 37, cap: null, overflow: 0, unit: "flat" as const },
      { id: "defense" as const, effective: 15, cap: null, overflow: 0, unit: "flat" as const },
    ];
    const after = [
      { id: "hp_max" as const, effective: 800, cap: null, overflow: 0, unit: "flat" as const },
      { id: "attack" as const, effective: 33, max: 41, cap: null, overflow: 0, unit: "flat" as const },
      { id: "defense" as const, effective: 15, cap: null, overflow: 0, unit: "flat" as const },
    ];
    const label = (id: string) => `属:${id}`;
    expect(nodeUpOf({ fromNode: 4, toNode: 5, unlockIds: ["qmj_a3"], nameKey: "", tick: 9, statsBefore: new Map() }, before, after, name, label)).toEqual({
      node: 5,
      attrs: [
        { label: "属:hp_max", before: "720", after: "800" },
        { label: "属:attack", before: "29–37", after: "33–41" },
      ],
      unlocks: ["技:qmj_a3"],
    });
  });
});
