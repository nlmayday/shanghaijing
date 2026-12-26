import { describe, expect, it } from "vitest";
import { placeSkill, remainingSeconds, removeSkill, switchBlock, type LoadoutSlot } from "./realm-model";

const slots = (...ids: (string | null)[]): readonly LoadoutSlot[] => ids.map((skillId) => ({ skillId, unlockNode: null }));

describe("境界与功法外壳的视图模型", () => {
  it("剩余时间只由绝对到期时间与当前时间得出，向上取整到秒，到期后为 0", () => {
    expect(remainingSeconds(10_500, 10_000)).toBe(1);
    expect(remainingSeconds(70_000, 10_000)).toBe(60);
    expect(remainingSeconds(10_000, 10_000)).toBe(0);
    expect(remainingSeconds(9_000, 10_000)).toBe(0);
    expect(remainingSeconds(null, 10_000)).toBe(0);
  });

  it("功法切换的界面挡板：战斗中优先，其次安全区外，再次冷却；都没有时为空（费用与是否免费不在客户端算）", () => {
    const base = { inCombat: false, outsideSafeZone: false, readyAtMs: null, nowMs: 0 };
    expect(switchBlock(base)).toBeNull();
    expect(switchBlock({ ...base, inCombat: true, outsideSafeZone: true })).toBe("combat");
    expect(switchBlock({ ...base, outsideSafeZone: true })).toBe("outside_safe_zone");
    expect(switchBlock({ ...base, readyAtMs: 5_000, nowMs: 1_000 })).toBe("cooldown");
    expect(switchBlock({ ...base, readyAtMs: 1_000, nowMs: 1_000 })).toBeNull();
  });

  it("境界节点低于功法试修节点：先挡“境界不足”（服务端会回 REALM_MANUAL_LOCKED）；节点未下发不挡", () => {
    const base = { inCombat: true, outsideSafeZone: true, readyAtMs: 5_000, nowMs: 1_000, unlockNode: 3 };
    expect(switchBlock({ ...base, realmNode: 2 })).toBe("manual_locked");
    expect(switchBlock({ ...base, realmNode: 3 })).toBe("combat");
    expect(switchBlock({ ...base, realmNode: null })).toBe("combat");
  });

  it("装配草稿：放进第一个空的已解锁槽；已装配或没有空槽时不变；返回新数组不改原数组", () => {
    const draft = [...slots("a1", null, null)];
    const locked: LoadoutSlot[] = [{ skillId: "a1", unlockNode: null }, { skillId: null, unlockNode: 2 }, { skillId: null, unlockNode: null }];
    const next = placeSkill(draft, "a2");
    expect(next.map((s) => s.skillId)).toEqual(["a1", "a2", null]);
    expect(draft.map((s) => s.skillId)).toEqual(["a1", null, null]);
    expect(placeSkill(draft, "a1")).toBe(draft);
    expect(placeSkill(locked, "a2").map((s) => s.skillId)).toEqual(["a1", null, "a2"]);
    const full = slots("a1", "a2", "a3");
    expect(placeSkill(full, "s1")).toBe(full);
  });

  it("卸下一个槽：该槽变空，其余不动", () => {
    const draft = slots("a1", "a2", "a3");
    expect(removeSkill(draft, 1).map((s) => s.skillId)).toEqual(["a1", null, "a3"]);
    expect(draft[1]?.skillId).toBe("a2");
  });
});
