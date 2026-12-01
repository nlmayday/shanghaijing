// 程序化技能特效的 PixiJS 画法（P1 v0.1）：剑光弧、扇形剑气、冲刺拖尾、蓄力、落地冲击、剑影环绕。
// 不出图，全用 Graphics 按世界坐标投影后画；姿态取 fx/effect-pose.ts，参数取 fx-config.json 的 effectDraw。
import type { Graphics } from "pixi.js";
import { arcSweep, effectPhase, orbitAngle, shockRings } from "../fx/effect-pose";
import config from "../fx/fx-config.json";
import type { FxBurstSpec, FxEffectSpec, FxOrbitSpec, FxSweepSpec, FxTrailSpec } from "../fx/stage";
import { hash2 } from "./ground-noise";
import { worldCircleRadiiPx, worldToScreen, type ScreenPoint } from "../projection";

const d = config.effectDraw;
const MM_PER_M = 1000;
const MDEG_PER_RAD = 180_000 / Math.PI;
const FULL_TURN = Math.PI * 2;
const HALF = 0.5;
const PARTICLE_SEED = 31;
const CHARGE_CYCLES = 3;
const CRACK_REACH = 0.65;

export interface EffectColors {
  /** 剑气主色（自己：--world-fx-sword；敌方：危险色）。 */
  readonly main: number;
  /** 亮芯（--world-outline）。 */
  readonly core: number;
}

const at = (o: { xMm: number; yMm: number }, rM = 0, angle = 0, z = 0): ScreenPoint =>
  worldToScreen({ x: o.xMm / MM_PER_M + rM * Math.cos(angle), y: o.yMm / MM_PER_M + rM * Math.sin(angle), z });

const line = (g: Graphics, pts: readonly ScreenPoint[]): Graphics => {
  const [first, ...rest] = pts;
  if (first === undefined) return g;
  g.moveTo(first.sx, first.sy);
  for (const p of rest) g.lineTo(p.sx, p.sy);
  return g;
};

/** 弧线上从 a0 到 a1（弧度）的采样点。 */
function arcPoints(s: FxSweepSpec, rM: number, a0: number, a1: number): ScreenPoint[] {
  const n = Math.max(2, Math.ceil((d.segments * Math.abs(a1 - a0)) / Math.PI));
  return Array.from({ length: n + 1 }, (_, i) => at(s.origin, rM, a0 + ((a1 - a0) * i) / n));
}

function drawArc(g: Graphics, s: FxSweepSpec, t: number, c: EffectColors): void {
  const sweep = arcSweep(t);
  const half = s.spanMdeg / MDEG_PER_RAD / 2;
  const base = s.facingMdeg / MDEG_PER_RAD - half;
  const a0 = base + 2 * half * sweep.tail;
  const a1 = base + 2 * half * sweep.head;
  if (a1 - a0 <= 0) return;
  const rM = s.radiusMm / MM_PER_M;
  line(g, arcPoints(s, rM, a0, a1)).stroke({ width: d.arcWidthPx, color: c.main, alpha: sweep.alpha * HALF, cap: "round" });
  line(g, arcPoints(s, rM * d.arcInnerFrac, a0, a1)).stroke({ width: d.arcWidthPx * HALF, color: c.main, alpha: sweep.alpha * HALF, cap: "round" });
  line(g, arcPoints(s, rM, a0, a1)).stroke({ width: d.arcCorePx, color: c.core, alpha: sweep.alpha, cap: "round" });
}

function drawWave(g: Graphics, s: FxSweepSpec, t: number, c: EffectColors): void {
  const grow = 1 - (1 - t) * (1 - t);
  const rM = (s.radiusMm / MM_PER_M) * grow;
  const half = s.spanMdeg / MDEG_PER_RAD / 2;
  const mid = s.facingMdeg / MDEG_PER_RAD;
  const edge = arcPoints(s, rM, mid - half, mid + half);
  const full = s.spanMdeg >= 360_000;
  const fan = full ? edge : [at(s.origin), ...edge];
  line(g, fan).closePath().fill({ color: c.main, alpha: d.waveFillAlpha * (1 - t) });
  line(g, edge).stroke({ width: d.waveEdgePx, color: c.core, alpha: 1 - t, cap: "round" });
  for (let i = 0; i < d.waveStreaks; i += 1) {
    const a = mid - half + ((i + HALF) * 2 * half) / d.waveStreaks;
    line(g, [at(s.origin, rM * HALF, a), at(s.origin, rM, a)]).stroke({ width: d.arcCorePx, color: c.main, alpha: (1 - t) * HALF });
  }
}

function drawTrail(g: Graphics, s: FxTrailSpec, t: number, c: EffectColors): void {
  const headT = Math.min(1, t / d.trailTravelFrac);
  const from = at(s.from);
  const to = at(s.to);
  const p = (k: number): ScreenPoint => ({ sx: from.sx + (to.sx - from.sx) * k, sy: from.sy + (to.sy - from.sy) * k });
  const fade = 1 - t;
  line(g, [p(Math.max(0, headT - HALF - t * HALF)), p(headT)]).stroke({ width: d.trailWidthPx, color: c.main, alpha: fade * HALF, cap: "round" });
  line(g, [p(Math.max(0, headT - HALF * HALF)), p(headT)]).stroke({ width: d.trailCorePx, color: c.core, alpha: fade, cap: "round" });
  const lift = worldToScreen({ x: 0, y: 0, z: d.ghostHeightM }).sy;
  const { rx } = worldCircleRadiiPx(d.ghostRadiusM);
  for (let i = 1; i <= s.ghosts; i += 1) {
    const k = (headT * i) / (s.ghosts + 1);
    const q = p(k);
    g.roundRect(q.sx - rx, q.sy + lift, rx * 2, -lift, rx).fill({ color: c.main, alpha: d.ghostAlpha * fade * (i / s.ghosts) });
  }
}

function drawCharge(g: Graphics, s: FxBurstSpec, t: number, c: EffectColors): void {
  const rM = s.radiusMm / MM_PER_M;
  const centre = at(s.origin);
  const glow = worldCircleRadiiPx(rM * (0.2 + 0.4 * t));
  g.ellipse(centre.sx, centre.sy, glow.rx, glow.ry).fill({ color: c.main, alpha: d.chargeGlowAlpha * t });
  const top = at(s.origin, 0, 0, d.chargePillarM * t);
  line(g, [centre, top]).stroke({ width: d.trailWidthPx * t, color: c.core, alpha: HALF * t, cap: "round" });
  for (let i = 0; i < d.chargeParticles; i += 1) {
    const phase = (t * CHARGE_CYCLES + i / d.chargeParticles) % 1;
    const a = FULL_TURN * hash2(i, 0, PARTICLE_SEED);
    const z = d.swordLiftM * hash2(i, 1, PARTICLE_SEED);
    const outer = at(s.origin, rM * (1 - phase), a, z);
    const inner = at(s.origin, rM * Math.max(0, 1 - phase - 0.15), a, z);
    line(g, [outer, inner]).stroke({ width: d.arcCorePx, color: c.core, alpha: phase });
  }
}

function drawShock(g: Graphics, s: FxBurstSpec, t: number, c: EffectColors): void {
  const rM = s.radiusMm / MM_PER_M;
  const centre = at(s.origin);
  const dust = worldCircleRadiiPx(rM * HALF);
  g.ellipse(centre.sx, centre.sy, dust.rx, dust.ry).fill({ color: c.main, alpha: 0.35 * (1 - t) });
  for (const ring of shockRings(t, d.shockRings)) {
    const r = worldCircleRadiiPx(rM * ring.scale);
    if (ring.alpha > 0) g.ellipse(centre.sx, centre.sy, r.rx, r.ry).stroke({ width: d.shockLinePx, color: c.core, alpha: ring.alpha });
  }
  const reach = rM * CRACK_REACH * Math.min(1, t * CHARGE_CYCLES);
  for (let i = 0; i < d.shockCracks; i += 1) {
    const a = (FULL_TURN * (i + hash2(i, 2, PARTICLE_SEED) * HALF)) / d.shockCracks;
    const mid = a + (hash2(i, 3, PARTICLE_SEED) - HALF) * HALF;
    line(g, [centre, at(s.origin, reach * HALF, mid), at(s.origin, reach, a)]).stroke({ width: d.arcCorePx, color: c.main, alpha: 1 - t });
  }
}

function drawOrbit(g: Graphics, s: FxOrbitSpec, t: number, elapsedMs: number, c: EffectColors): void {
  const fade = Math.min(1, t / d.orbitFadeFrac, (1 - t) / d.orbitFadeFrac);
  const rM = s.radiusMm / MM_PER_M;
  for (let i = 0; i < s.count; i += 1) {
    const a = orbitAngle(i, s.count, elapsedMs, s.periodMs);
    const tangent = a + Math.PI / 2;
    const base = { xMm: s.origin.xMm + rM * MM_PER_M * Math.cos(a), yMm: s.origin.yMm + rM * MM_PER_M * Math.sin(a) };
    const tip = at(base, d.swordLenM, tangent, d.swordLiftM);
    const hilt = at(base, -d.swordLenM * HALF, tangent, d.swordLiftM);
    const shadow = at(base);
    g.ellipse(shadow.sx, shadow.sy, d.swordWidthPx * 2, d.swordWidthPx).fill({ color: c.main, alpha: 0.25 * fade });
    line(g, [hilt, tip]).stroke({ width: d.swordWidthPx * 2, color: c.main, alpha: HALF * fade, cap: "round" });
    line(g, [hilt, tip]).stroke({ width: d.swordWidthPx * HALF, color: c.core, alpha: fade, cap: "round" });
  }
}

/** 画一帧；返回 false 表示已结束可以丢掉（还没开始的返回 true，不画）。 */
export function drawEffect(g: Graphics, s: FxEffectSpec, elapsedMs: number, c: EffectColors): boolean {
  const p = effectPhase(elapsedMs, s.delayMs, s.durationMs);
  if (p.phase === "done") return false;
  if (p.phase === "pending") return true;
  switch (s.kind) {
    case "arc":
      drawArc(g, s, p.t, c);
      break;
    case "wave":
      drawWave(g, s, p.t, c);
      break;
    case "trail":
      drawTrail(g, s, p.t, c);
      break;
    case "charge":
      drawCharge(g, s, p.t, c);
      break;
    case "shockwave":
      drawShock(g, s, p.t, c);
      break;
    case "orbit":
      drawOrbit(g, s, p.t, elapsedMs - s.delayMs, c);
      break;
  }
  return true;
}
