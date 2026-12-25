import { describe, expect, it, vi } from "vitest";
import type { CueOutput } from "../fx/cues";
import { createFeelDriver } from "./feel-driver";

const SELF = 1n;
const store = { get: () => ({ self: { entityId: SELF } }) };
const entities = () => ({ hit: vi.fn(), cast: vi.fn() });
const out = (over: Partial<CueOutput>): CueOutput => ({ cues: [], hits: [], casts: [], ...over });

describe("打击感驱动：命中事实 → 顿帧、震屏、受击反馈", () => {
  it("自己打中怪物：目标受击、表现时间顿住；非暴击不震屏", () => {
    const e = entities();
    const d = createFeelDriver(store, e);
    d.present(0);
    d.apply(out({ hits: [{ targetId: 9n, sourceId: SELF, strength: "light", critical: false }] }), 100);
    expect(e.hit).toHaveBeenCalledTimes(1);
    expect(d.present(120)).toBe(100);
    expect(d.shake(120)).toEqual({ dx: 0, dy: 0 });
  });

  it("自己参与的暴击：震屏；别人之间的命中不顿帧", () => {
    const e = entities();
    const d = createFeelDriver(store, e);
    d.present(0);
    d.apply(out({ hits: [{ targetId: SELF, sourceId: 9n, strength: "heavy", critical: true }] }), 100);
    const s = d.shake(110);
    expect(Math.abs(s.dx) + Math.abs(s.dy)).toBeGreaterThan(0);
    const other = createFeelDriver(store, entities());
    other.present(0);
    other.apply(out({ hits: [{ targetId: 8n, sourceId: 9n, strength: "heavy", critical: true }] }), 100);
    expect(other.present(120)).toBe(120);
  });

  it("出招事实原样转给实体显示", () => {
    const e = entities();
    const d = createFeelDriver(store, e);
    d.apply(out({ casts: [{ kind: "cancel", casterId: 9n }] }), 5);
    expect(e.cast).toHaveBeenCalledWith({ kind: "cancel", casterId: 9n }, expect.any(Number));
  });

  it("镜头抖动关掉（设置 camera_shake，UI-SET-003）：暴击也不震屏，顿帧照常；再打开恢复", () => {
    const d = createFeelDriver(store, entities());
    d.present(0);
    d.setShakeEnabled(false);
    d.apply(out({ hits: [{ targetId: SELF, sourceId: 9n, strength: "heavy", critical: true }] }), 100);
    expect(d.shake(110)).toEqual({ dx: 0, dy: 0 });
    expect(d.present(110)).toBe(100);
    d.setShakeEnabled(true);
    d.apply(out({ hits: [{ targetId: SELF, sourceId: 9n, strength: "heavy", critical: true }] }), 500);
    const s = d.shake(510);
    expect(Math.abs(s.dx) + Math.abs(s.dy)).toBeGreaterThan(0);
  });
});

