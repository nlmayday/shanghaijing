import { describe, expect, it } from "vitest";
import { tb } from "../../../i18n/bag";
import type { BagItem } from "./bag-model";
import { menuEntries, type MenuContext } from "./bag-ops";

const item = (over: Partial<BagItem> = {}): BagItem => ({ instanceId: "x", name: "物品", quality: "fan", category: "material", count: 1, bound: false, locked: false, ...over });
const FREE: MenuContext = { full: false, blocked: () => null };

const actions = (i: BagItem, ctx: MenuContext = FREE): string[] => menuEntries(i, ctx).map((e) => e.action);
const reason = (i: BagItem, a: string, ctx: MenuContext = FREE): string | undefined => menuEntries(i, ctx).find((e) => e.action === a)?.disabledReason;

describe("背包右键菜单项（P2-C03）", () => {
  // 后端 874e9181：StackView.locked = 16，堆叠也能锁定（含义同实例）。
  it("消耗品堆叠：使用、拆分（数量大于 1）、锁定或解锁、丢弃", () => {
    expect(actions(item({ category: "consumable", count: 5 }))).toEqual(["use", "split", "lock", "discard"]);
    expect(actions(item({ category: "consumable", count: 1, locked: true }))).toEqual(["use", "unlock", "discard"]);
  });

  it("材料堆叠没有使用；装备有“穿上”（排第一），装备与兽魂有锁定或解锁，没有拆分", () => {
    expect(actions(item({ category: "material", count: 3 }))).toEqual(["split", "lock", "discard"]);
    expect(actions(item({ category: "equipment" }))).toEqual(["equip", "lock", "discard"]);
    expect(actions(item({ category: "soul", locked: true }))).toEqual(["unlock", "discard"]);
  });

  it("冷却中的消耗品：使用禁用并写剩余秒数（药品共享冷却，P2-C12）", () => {
    const cooling = item({ category: "consumable", count: 3, cooldown: { leftMs: 4100, totalMs: 30000 } });
    expect(reason(cooling, "use")).toBe(tb("loc.ui.bag.menu.use_cooldown", { seconds: 5 }));
    expect(reason(item({ category: "consumable", count: 3 }), "use")).toBeUndefined();
  });

  it("锁定物的丢弃禁用并写原因", () => {
    expect(reason(item({ category: "equipment", locked: true }), "discard")).toBe(tb("loc.ui.bag.menu.discard_locked"));
    expect(reason(item({ category: "equipment" }), "discard")).toBeUndefined();
  });

  it("背包已满：拆分禁用并说明“背包已满”", () => {
    expect(reason(item({ count: 4 }), "split", { full: true, blocked: () => null })).toBe(tb("loc.ui.bag.menu.split_full"));
  });

  it("待处理物品：全部禁用并说明；命令被挡住（断线）时用挡住的原因", () => {
    const pending = menuEntries(item({ category: "consumable", count: 2, pending: true }), FREE);
    expect(pending).toHaveLength(4);
    expect(pending.every((e) => e.disabledReason === tb("loc.ui.bag.menu.pending"))).toBe(true);
    const offline = menuEntries(item({ category: "consumable", count: 2 }), { full: false, blocked: () => "连接中断" });
    expect(offline).toHaveLength(4);
    expect(offline.every((e) => e.disabledReason === "连接中断")).toBe(true);
  });
});
