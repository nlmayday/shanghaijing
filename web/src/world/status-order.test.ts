import { describe, expect, it } from "vitest";
import { orderStatuses, PRIORITY_STATUS_IDS } from "./status-order";

const s = (statusId: string, stacks = 1): { statusId: string; stacks: number } => ({ statusId, stacks });

describe("状态图标顺序", () => {
  it("护盾、霸体、破绽、剑气排在前面，其余保持服务端顺序", () => {
    expect(PRIORITY_STATUS_IDS).toEqual(["shield", "super_armor", "flaw", "sword_qi"]);
    const out = orderStatuses([s("slow"), s("sword_qi", 3), s("poison_dot"), s("shield"), s("flaw")]);
    expect(out.map((x) => x.statusId)).toEqual(["shield", "flaw", "sword_qi", "slow", "poison_dot"]);
  });

  it("层数原样保留，不改输入数组", () => {
    const input = [s("sword_qi", 3), s("shield")];
    const out = orderStatuses(input);
    expect(out.find((x) => x.statusId === "sword_qi")?.stacks).toBe(3);
    expect(input[0]?.statusId).toBe("sword_qi");
  });

  it("没有状态返回空", () => {
    expect(orderStatuses([])).toEqual([]);
  });

  it("控制状态排在最前（眩晕、沉默等一眼看到），再是护盾、霸体等优先状态", () => {
    const ids = orderStatuses([{ statusId: "shield", stacks: 1 }, { statusId: "poison_dot", stacks: 1 }, { statusId: "silence", stacks: 1 }, { statusId: "stun", stacks: 1 }]).map((s) => s.statusId);
    expect(ids).toEqual(["stun", "silence", "shield", "poison_dot"]);
  });
});

// P2-S07g：服务端给了状态分类，减益（控制以外的有害状态）排在普通增益前面；固定优先的几个照旧在前。
describe("减益排序", () => {
  it("控制与固定优先之后是减益，再是其余", () => {
    const out = orderStatuses([s("buff_stat"), { statusId: "slow", stacks: 1, harmful: true }, s("shield")]);
    expect(out.map((x) => x.statusId)).toEqual(["shield", "slow", "buff_stat"]);
  });
});
