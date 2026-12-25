// 任务交互点光圈（总指挥 2026-12-26，美术到之前用程序画）：地上一圈与 F 键范围一样大的淡金色呼吸光圈，
// 中心一根一人高的淡金色光柱，光粒沿光柱往上飘（第二版：第一版只有人脚大，被人物挡住，远处看不见）；
// 进入 F 键范围外圈加光晕、光柱更亮；关动效（设置或系统减弱动效）时光圈与光柱都在，只是不动。颜色取 tokens 的 --world-quest。
// 画哪些点由 interactPointsOf 决定（服务端下发的任务进度），这里只管外观。
import { Container, Graphics } from "pixi.js";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import { INTERACT_NEAR_M, type InteractPoint } from "../interact/interact-model";
import config from "./interact-ring-config.json";

/** 光圈半径：就是 F 键范围，站进圈里就能调查。 */
export const RING_RADIUS_M = INTERACT_NEAR_M;

export interface RingLook {
  readonly alpha: number;
  readonly scale: number;
  /** 外圈光晕的透明度：F 键范围内才有。 */
  readonly glow: number;
}

const TAU = Math.PI * 2;
/** 0..1 的呼吸相位：正弦从最暗到最亮再回到最暗。 */
const breath = (nowMs: number): number => (1 - Math.cos((nowMs / config.breathePeriodMs) * TAU)) / 2;

/** 光圈此刻的透明度与缩放；near 为本人在 F 键范围内。 */
export function ringLook(nowMs: number, near: boolean, motion: boolean): RingLook {
  const boost = near ? config.nearBoost : 0;
  const glow = near ? config.glowAlpha : 0;
  if (!motion) return { alpha: Math.min(1, config.staticAlpha + boost), scale: 1, glow };
  const b = breath(nowMs);
  return {
    alpha: Math.min(1, config.alphaMin + (config.alphaMax - config.alphaMin) * b + boost),
    scale: config.scaleMin + (config.scaleMax - config.scaleMin) * b,
    glow,
  };
}

/** 光柱此刻的透明度：随呼吸轻微起伏，范围内加亮；关动效时为固定值。 */
export function pillarLook(nowMs: number, near: boolean, motion: boolean): number {
  const boost = near ? config.pillarNearBoost : 0;
  if (!motion) return Math.min(1, config.pillarStaticAlpha + boost);
  return Math.min(1, config.pillarAlpha * (0.8 + 0.2 * breath(nowMs)) + boost);
}

export interface RingParticle {
  /** 离光圈中心的水平偏移（米）与上升高度（米）。 */
  readonly dxM: number;
  readonly riseM: number;
  readonly alpha: number;
}

/** 小光粒：各自错开相位，沿光柱从地面升到柱顶，越高越淡，水平偏移不出光柱；关动效时没有。 */
export function ringParticles(nowMs: number, motion: boolean): readonly RingParticle[] {
  if (!motion) return [];
  const n = config.particles;
  return Array.from({ length: n }, (_, i) => {
    const phase = (nowMs / config.particlePeriodMs + i / n) % 1;
    return { dxM: (config.pillarWidthM / 2) * Math.sin(i * 2.4 + phase * 2), riseM: phase * config.particleRiseM, alpha: 1 - phase };
  });
}

interface RingNode {
  readonly root: Container;
  readonly glow: Graphics;
  readonly ring: Graphics;
  readonly pillar: Graphics;
  readonly sparks: Graphics;
}

export interface InteractRingLayer {
  /** 每帧调用：points 为要画的交互点，nearId 为 F 键范围内的那个（没有为 null）。 */
  frame(points: readonly InteractPoint[], nearId: string | null, nowMs: number, motion: boolean): void;
  count(): number;
  destroy(): void;
}

function makeNode(parent: Container, color: number): RingNode {
  const root = new Container({ label: "interact-ring" });
  const { rx, ry } = worldCircleRadiiPx(RING_RADIUS_M);
  const glow = new Graphics();
  glow.ellipse(0, 0, rx, ry).stroke({ width: config.glowWidthPx, color });
  glow.blendMode = "add";
  const ring = new Graphics();
  ring.ellipse(0, 0, rx, ry).fill({ color, alpha: config.fillAlpha });
  ring.ellipse(0, 0, rx, ry).stroke({ width: config.lineWidthPx, color });
  ring.ellipse(0, 0, rx * 0.55, ry * 0.55).stroke({ width: config.lineWidthPx / 2, color, alpha: 0.7 });
  const pillar = paintPillar(new Graphics(), color);
  const sparks = new Graphics();
  sparks.blendMode = "add";
  root.addChild(glow, ring, pillar, sparks);
  parent.addChild(root);
  return { root, glow, ring, pillar, sparks };
}

/** 光柱横向亮度：u 为离中线的距离占半宽的比例（0 正中、1 边缘），正中 1，边缘淡到 0（平滑曲线，没有硬边）。 */
export function pillarProfile(u: number): number {
  const a = Math.min(1, Math.abs(u));
  return (1 - a * a) ** 2;
}

/** 第 band 段（0 为最底）的半宽相对柱底：越往上越窄，柱顶为 pillarTopWidth。 */
export function pillarHalfWidth(band: number, bands: number): number {
  const t = bands <= 1 ? 0 : band / (bands - 1);
  return 1 - (1 - config.pillarTopWidth) * t;
}

/** 光柱：纵向分段（越高越淡、越窄），每段横向分条按 pillarProfile 取透明度，中间亮、两边透明。加色混合，看起来是光而不是色块。 */
function paintPillar(g: Graphics, color: number): Graphics {
  const base = worldCircleRadiiPx(config.pillarWidthM / 2).rx;
  const n = config.pillarBands;
  const strips = config.pillarStrips;
  for (let i = 0; i < n; i += 1) {
    const top = worldToScreen({ x: 0, y: 0, z: (config.pillarHeightM * (i + 1)) / n }).sy;
    const bottom = worldToScreen({ x: 0, y: 0, z: (config.pillarHeightM * i) / n }).sy;
    const fade = 1 - ((1 - config.pillarTopFade) * i) / n;
    const half = base * pillarHalfWidth(i, n);
    const w = (half * 2) / strips;
    for (let k = 0; k < strips; k += 1) {
      const center = -half + w * (k + 0.5);
      g.rect(center - w / 2, top, w, bottom - top).fill({ color, alpha: config.pillarCoreAlpha * fade * pillarProfile(center / half) });
    }
  }
  g.blendMode = "add";
  return g;
}

function paintSparks(g: Graphics, color: number, particles: readonly RingParticle[], alphaScale: number): void {
  g.clear();
  for (const p of particles) {
    const at = worldToScreen({ x: p.dxM, y: 0, z: p.riseM });
    g.circle(at.sx, at.sy, config.particleRadiusPx).fill({ color, alpha: p.alpha * alphaScale });
  }
}

export function createInteractRingLayer(parent: Container, color: number): InteractRingLayer {
  const nodes = new Map<string, RingNode>();
  const drop = (id: string): void => {
    nodes.get(id)?.root.destroy({ children: true });
    nodes.delete(id);
  };
  return {
    frame(points, nearId, nowMs, motion) {
      const keep = new Set(points.map((p) => p.markerId));
      for (const id of [...nodes.keys()]) if (!keep.has(id)) drop(id);
      const particles = ringParticles(nowMs, motion);
      for (const p of points) {
        const n = nodes.get(p.markerId) ?? makeNode(parent, color);
        nodes.set(p.markerId, n);
        const foot = worldToScreen({ x: p.xMm / 1000, y: p.yMm / 1000 });
        const near = p.markerId === nearId;
        const look = ringLook(nowMs, near, motion);
        n.root.position.set(foot.sx, foot.sy);
        n.ring.alpha = look.alpha;
        n.ring.scale.set(look.scale);
        n.glow.alpha = look.glow;
        n.glow.scale.set(look.scale);
        n.pillar.alpha = pillarLook(nowMs, near, motion);
        paintSparks(n.sparks, color, particles, look.alpha);
      }
    },
    count: () => nodes.size,
    destroy() {
      for (const id of [...nodes.keys()]) drop(id);
    },
  };
}
