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
