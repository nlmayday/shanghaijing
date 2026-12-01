import { describe, expect, it } from "vitest";
import { createDefaultFx } from "../../default-fx";
import { createFxRegistry } from "../../registry";
import skillFx from "../../skill-fx.json";
import { fxKeysOf } from "../../skill-fx";
import { recordingStage, type FxSpecLog } from "../../testing/stage-log";
import type { FxCue } from "../../types";
import { qingmingLoaders } from "./index";

const SWORD_SKILLS = Object.keys(skillFx.skills).filter((id) => id.startsWith("qmj_"));

const emptyLog = (): FxSpecLog => ({ telegraph: [], flash: [], projectile: [], effect: [] });

const cue = (key: string, over: Partial<FxCue> = {}): FxCue => ({
  kind: "cast",
  key,
  sourceId: 1n,
  targetIds: [9n],
  serverTick: 1n,
  origin: { xMm: 0, yMm: 0 },
  targetPoint: { xMm: 2000, yMm: 0 },
  commitInMs: 300,
  ...over,
});

async function play(skillId: string, over: Partial<FxCue> = {}): Promise<FxSpecLog> {
  const key = fxKeysOf(skillId)?.cast ?? "";
  const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
  const log = emptyLog();
  (await registry.resolve(key)).play(cue(key, over), recordingStage(log));
  return log;
}

const kinds = (log: FxSpecLog): string[] => (log.effect ?? []).map((e) => e.kind);

describe("剑修技能程序化特效：按技能 ID 取到模块，每个技能可辨认", () => {
  it("每个剑修技能的施放键都登记了专属模块（不是默认表现）", async () => {
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
    const fallback = createDefaultFx();
    expect(SWORD_SKILLS.length).toBeGreaterThanOrEqual(8);
    for (const id of SWORD_SKILLS) {
      const key = fxKeysOf(id)?.cast;
      expect(key, id).toBeTruthy();
      expect(Object.keys(qingmingLoaders), id).toContain(key);
      expect(await registry.resolve(key ?? ""), id).not.toBe(fallback);
    }
  });

  it("普攻（单体，无扇形角）：一道剑光弧，在提交时刻挥出", async () => {
    const log = await play("qmj_a0", { commitInMs: 0, area: { radiusMm: 2200 } });
    expect(kinds(log)).toContain("arc");
    expect(kinds(log)).not.toContain("wave");
    expect(log.effect?.[0]?.delayMs).toBe(0);
  });

  it("破军斩（扇形）：扇形剑气，尺寸与角度取事件里的判定范围，提交时刻出", async () => {
    const log = await play("qmj_a1", { area: { radiusMm: 2500, angleMdeg: 90000 }, facingMdeg: 0 });
    const wave = (log.effect ?? []).find((e) => e.kind === "wave");
    expect(wave).toMatchObject({ radiusMm: 2500, spanMdeg: 90000, delayMs: 300 });
  });

  it("御剑突进：从施放者到目标的冲刺拖尾", async () => {
    const log = await play("qmj_a2");
    const trail = (log.effect ?? []).find((e) => e.kind === "trail");
    expect(trail).toMatchObject({ from: { xMm: 0, yMm: 0 }, to: { xMm: 2000, yMm: 0 } });
  });

  it("断岳：前摇里蓄力光，提交时在目标处落地冲击", async () => {
    const log = await play("qmj_s1", { commitInMs: 650 });
    const charge = (log.effect ?? []).find((e) => e.kind === "charge");
    const shock = (log.effect ?? []).find((e) => e.kind === "shockwave");
    expect(charge?.durationMs).toBe(650);
    expect(shock).toMatchObject({ origin: { xMm: 2000, yMm: 0 }, delayMs: 650 });
  });

  it("青冥剑阵：起手剑影环绕，持续区域里剑影一直绕阵转", async () => {
    const cast = await play("qmj_q2", { commitInMs: 800 });
    expect(kinds(cast)).toContain("orbit");
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
    const log = emptyLog();
    const zone = cue("fx_qmj_q2_zone", { kind: "zone", origin: { xMm: 4000, yMm: 0 }, area: { radiusMm: 2500 }, durationMs: 3000 });
    (await registry.resolve("fx_qmj_q2_zone")).play(zone, recordingStage(log));
    expect(log.telegraph).toHaveLength(1);
    const orbit = (log.effect ?? []).find((e) => e.kind === "orbit");
    expect(orbit).toMatchObject({ origin: { xMm: 4000, yMm: 0 }, radiusMm: 2500, durationMs: 3000 });
  });

  it("五个技能的特效组合两两不同", async () => {
    const sigs = await Promise.all(
      [
        ["qmj_a0", { area: { radiusMm: 2200 } }],
        ["qmj_a1", { area: { radiusMm: 2500, angleMdeg: 90000 } }],
        ["qmj_a2", {}],
        ["qmj_s1", {}],
        ["qmj_q2", {}],
      ].map(async ([id, over]) => kinds(await play(id as string, over as Partial<FxCue>)).sort().join(",")),
    );
    expect(new Set(sigs).size).toBe(5);
  });
});
