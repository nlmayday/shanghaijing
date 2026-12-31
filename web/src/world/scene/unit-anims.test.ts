import { describe, expect, it } from "vitest";
import fxConfig from "../fx/fx-config.json";
import { hitFeel } from "../fx/hit-feel";
import { createUnitAnims } from "./unit-anims";

const start = (casterId: bigint, skillId: string, windupMs: number) => ({
  kind: "start" as const,
  casterId,
  targetId: 9n,
  skillId,
  windupMs,
  commitAtMs: windupMs,
  recoveryMs: 0,
  windupRemainingMs: windupMs,
  commitAtUnixMs: 0,
  recoveryEndUnixMs: 0,
});

describe("单位动作状态（每个实体一份）", () => {
  it("施法开始后播对应动作，取消后立即收招", () => {
    const a = createUnitAnims();
    a.cast(start(1n, "qmj_s1", 600), 0, true);
    expect(a.frameOf(1n, 100, false).action).toBe("cast");
    expect(a.castTargetOf(1n, 100)).toBe(9n);
    a.cancel(1n);
    expect(a.frameOf(1n, 120, false).action).toBe("stance");
    expect(a.castTargetOf(1n, 120)).toBeNull();
  });

  it("出招带服务端动作名（CastStarted.anim）时，出招帧带上它；没有时照本地登记", () => {
    const a = createUnitAnims();
    a.cast({ ...start(2n, "w02_tide_m208", 600), anim: "attack_tide" }, 0, false);
    expect(a.frameOf(2n, 100, false).variant).toBe("attack_tide");
    a.cast(start(3n, "n02_bolt_m208", 600), 0, false);
    expect(a.frameOf(3n, 100, false).variant).toBeUndefined();
  });

  it("活着到死亡记下死亡时刻并播死亡；进入视野时已死直接停在最后一帧；复活恢复", () => {
    const a = createUnitAnims();
    a.life(2n, true, 0);
    a.life(2n, false, 500);
    expect(a.frameOf(2n, 600, false)).toMatchObject({ action: "die", elapsedMs: 100 });
    a.life(3n, false, 500);
    expect(a.frameOf(3n, 600, false).elapsedMs).toBeGreaterThan(10_000);
    a.life(2n, true, 900);
    expect(a.frameOf(2n, 950, false).action).toBe("stance");
  });

  it("受击：受击动作、闪白、沿受击方向推开再回位，到时结束", () => {
    const a = createUnitAnims();
    const feel = hitFeel("heavy", false, true);
    a.hit(4n, "heavy", feel, { x: 1, y: 0 }, 0);
    expect(a.frameOf(4n, 10, false).action).toBe("hit");
    const r = a.reactOf(4n, feel.knockbackMs * 0.25);
    expect(r?.dx ?? 0).toBeGreaterThan(0);
    expect(r?.tilt ?? 0).toBeGreaterThan(0);
    const end = Math.max(feel.knockbackMs, fxConfig.hitReact.heavy.shakeMs, fxConfig.hitReact.heavy.whiteMs) + 1;
    expect(a.reactOf(4n, end)).toBeNull();
  });
});

// 总指挥 2026-12-30：同一个目标在 whiteMinGapMs 内最多闪一次白，多段伤害不连闪；抖动和推开照常。
describe("受击闪白限频", () => {
  const feel = hitFeel("light", false, false);
  const gap = fxConfig.hitReact.whiteMinGapMs;

  it("间隔内的第二下不闪白，但照样抖", () => {
    const a = createUnitAnims();
    a.hit(6n, "light", feel, { x: 1, y: 0 }, 0);
    expect(a.reactOf(6n, 0)?.white ?? 0).toBeGreaterThan(0);
    a.hit(6n, "light", feel, { x: 1, y: 0 }, 100);
    const r = a.reactOf(6n, 101);
    expect(r?.white ?? 0).toBe(0);
    expect(r).not.toBeNull();
  });

  it("过了间隔再挨打又会闪；别的目标不受影响", () => {
    const a = createUnitAnims();
    a.hit(7n, "light", feel, { x: 1, y: 0 }, 0);
    a.hit(8n, "light", feel, { x: 1, y: 0 }, 50);
    expect(a.reactOf(8n, 50)?.white ?? 0).toBeGreaterThan(0);
    a.hit(7n, "light", feel, { x: 1, y: 0 }, gap);
    expect(a.reactOf(7n, gap)?.white ?? 0).toBeGreaterThan(0);
  });

  it("被限掉的那一下不顺延计时", () => {
    const a = createUnitAnims();
    a.hit(9n, "light", feel, { x: 1, y: 0 }, 0);
    a.hit(9n, "light", feel, { x: 1, y: 0 }, gap - 10);
    a.hit(9n, "light", feel, { x: 1, y: 0 }, gap + 5);
    expect(a.reactOf(9n, gap + 5)?.white ?? 0).toBeGreaterThan(0);
  });
});

// 手感裁定⑧：不画地面红圈的小怪普攻，出手时在怪身上闪一下（只闪白，不抖不推），提醒它要打了。
describe("出手闪", () => {
  it("只闪白：有白、没有位移和倾斜；闪完消失", () => {
    const a = createUnitAnims();
    a.flash(5n, 1000);
    const r = a.reactOf(5n, 1000);
    expect(r?.white).toBeCloseTo(fxConfig.hitReact.castFlashPeak, 5);
    expect(r?.dx).toBe(0);
    expect(r?.dy).toBe(0);
    expect(r?.tilt).toBe(0);
    expect(a.reactOf(5n, 1000 + fxConfig.hitReact.castFlashMs)).toBeNull();
  });
});

// 手感裁定⑨：没有施法动作帧前，玩家出手用程序做一个通用的短前倾：起手到提交时前倾到最大，提交后 leanBackMs 内回正。
describe("出手前倾", () => {
  it("起手时为 0，提交那一刻最大（1），收回后为 0；没在出招为 0", () => {
    const a = createUnitAnims();
    expect(a.leanOf(1n, 0)).toBe(0);
    a.cast(start(1n, "qmj_a1", 300), 1000, true);
    expect(a.leanOf(1n, 1000)).toBeCloseTo(0, 5);
    expect(a.leanOf(1n, 1300)).toBeCloseTo(1, 5);
    expect(a.leanOf(1n, 1300 + fxConfig.actions.leanBackMs)).toBe(0);
  });

  // 总指挥 2026-12-26 E01 裁定②：怪物前摇期间身体逐渐提亮（蓄力），提交那一刻短前倾，时长跟服务端前摇一致。
  it("怪物前摇不前倾；提交那一刻前倾到最大，leanBackMs 内回正", () => {
    const a = createUnitAnims();
    a.cast(start(2n, "m101_a0", 300), 1000, false);
    expect(a.leanOf(2n, 1150)).toBe(0);
    expect(a.leanOf(2n, 1300)).toBeCloseTo(1, 5);
    expect(a.leanOf(2n, 1300 + fxConfig.actions.leanBackMs)).toBe(0);
  });

  it("怪物蓄力：起手为 0，随前摇进度升到 1，提交后为 0；玩家没有", () => {
    const a = createUnitAnims();
    a.cast(start(2n, "e01_m104", 900), 1000, false);
    expect(a.chargeOf(2n, 1000)).toBeCloseTo(0, 5);
    expect(a.chargeOf(2n, 1450)).toBeCloseTo(0.5, 5);
    expect(a.chargeOf(2n, 1899)).toBeGreaterThan(0.99);
    expect(a.chargeOf(2n, 1901)).toBe(0);
    a.cast(start(1n, "qmj_a1", 300), 1000, true);
    expect(a.chargeOf(1n, 1150)).toBe(0);
  });
});
