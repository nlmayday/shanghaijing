import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EffectStateSchema, StatusCategory } from "../gen/shj/v1/world_combat_pb";
import { controlKindOf, controlOf, createControlLinger, hasSuperArmor } from "./control-state";

// 控制状态（P2-A02 接线，UI-HUD-003/005）：硬控、沉默、缴械、定身、击退由服务端放进实体状态列表，客户端只显示。
const fx = (statusId: string, expiresAtUnixMs: number, instanceId = 1n) => create(EffectStateSchema, { instanceId, statusId, stacks: 1, expiresAtUnixMs: BigInt(expiresAtUnixMs) });

describe("控制状态分类", () => {
  it("眩晕、击飞、恐惧、震慑是硬控；沉默、缴械、定身、击退各自一类；其余不是控制", () => {
    for (const id of ["stun", "knockup", "fear", "daze"]) expect(controlKindOf(id), id).toBe("hard");
    expect(controlKindOf("silence")).toBe("silence");
    expect(controlKindOf("disarm")).toBe("disarm");
    expect(controlKindOf("root")).toBe("root");
    expect(controlKindOf("knockback")).toBe("knockback");
    for (const id of ["slow", "shield", "flaw", "poison_dot"]) expect(controlKindOf(id), id).toBeNull();
  });
});

describe("当前最重的控制（失控提示用）", () => {
  it("没有控制时为 null；只有增益、减速也为 null", () => {
    expect(controlOf([], 1000)).toBeNull();
    expect(controlOf([fx("shield", 5000), fx("slow", 5000)], 1000)).toBeNull();
  });

  it("剩余时间 = 到期时刻 − 服务端现在；同一状态多份取最晚到期", () => {
    expect(controlOf([fx("stun", 2500), fx("stun", 3000, 2n)], 1000)).toEqual({ statusId: "stun", kind: "hard", remainingMs: 2000 });
  });

  it("几种控制同时在身上：硬控 > 沉默 > 缴械 > 定身 > 击退", () => {
    expect(controlOf([fx("root", 9000), fx("silence", 9000), fx("daze", 2000)], 1000)?.statusId).toBe("daze");
    expect(controlOf([fx("root", 9000), fx("disarm", 9000)], 1000)?.statusId).toBe("disarm");
    expect(controlOf([fx("knockback", 9000), fx("root", 9000)], 1000)?.statusId).toBe("root");
  });

  it("已经到期的不算；没有到期时刻（0）或服务端时钟未知时剩余时间为 null", () => {
    expect(controlOf([fx("stun", 900)], 1000)).toBeNull();
    expect(controlOf([fx("stun", 0)], 1000)).toEqual({ statusId: "stun", kind: "hard", remainingMs: null });
    expect(controlOf([fx("stun", 5000)], null)).toEqual({ statusId: "stun", kind: "hard", remainingMs: null });
  });
});

// 总指挥 2026-12-26 E01 裁定⑤：霸体期间人物加金色光晕；霸体按服务端下发的状态分类（SUPER_ARMOR）认，不看状态 ID。
describe("霸体", () => {
  const armor = (expires: number) => create(EffectStateSchema, { statusId: "qmj_a2_super_armor", category: StatusCategory.SUPER_ARMOR, expiresAtUnixMs: BigInt(expires) });
  it("身上有霸体分类的状态且未到期：是；到期或没有：否", () => {
    expect(hasSuperArmor([armor(2000)], 1000)).toBe(true);
    expect(hasSuperArmor([armor(1000)], 1000)).toBe(false);
    expect(hasSuperArmor([armor(0)], 1000)).toBe(true);
    expect(hasSuperArmor([create(EffectStateSchema, { statusId: "x", category: StatusCategory.SHIELD })], 1000)).toBe(false);
    expect(hasSuperArmor([], null)).toBe(false);
  });
});

// 控制提示最短显示（总指挥 2026-12-31 体验修复）：重击眩晕只有 600 毫秒，扣掉网络延迟后提示一闪而过看不清。
describe("控制提示最短显示时长", () => {
  const stun = { statusId: "stun", kind: "hard" as const, remainingMs: 500 };

  it("出现后即使服务端很快撤掉，也至少留 minShowMs（剩余秒数记 0）", () => {
    const l = createControlLinger(1000);
    expect(l.step(stun, 0)).toEqual(stun);
    expect(l.step(null, 500)).toEqual({ ...stun, remainingMs: 0 });
    expect(l.step(null, 999)).toEqual({ ...stun, remainingMs: 0 });
    expect(l.step(null, 1000)).toBeNull();
  });

  it("超过最短时长后撤掉就立即消失；没出现过的不补", () => {
    const l = createControlLinger(1000);
    expect(l.step(null, 0)).toBeNull();
    l.step(stun, 0);
    l.step(stun, 1500);
    expect(l.step(null, 1600)).toBeNull();
  });

  it("换了一种控制从头计时", () => {
    const l = createControlLinger(1000);
    l.step(stun, 0);
    const silence = { statusId: "silence", kind: "silence" as const, remainingMs: 300 };
    l.step(silence, 1200);
    expect(l.step(null, 1500)).toEqual({ ...silence, remainingMs: 0 });
    expect(l.step(null, 2200)).toBeNull();
  });
});
