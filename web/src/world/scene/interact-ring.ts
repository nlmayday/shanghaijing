// 任务交互点光圈（总指挥 2026-12-26，美术到之前用程序画）：地上一圈淡金色呼吸光圈，加几颗往上飘的小光粒；
// 进入 F 键范围亮一档；关动效（设置或系统减弱动效）时只画静态光圈。颜色取 tokens 的 --world-quest。
// 画哪些点由 interactPointsOf 决定（服务端下发的任务进度），这里只管外观。
import { Container, Graphics } from "pixi.js";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import type { InteractPoint } from "../interact/interact-model";
import config from "./interact-ring-config.json";

export interface RingLook {
  readonly alpha: number;
  readonly scale: number;
}

const TAU = Math.PI * 2;
/** 0..1 的呼吸相位：正弦从最暗到最亮再回到最暗。 */
const breath = (nowMs: number): number => (1 - Math.cos((nowMs / config.breathePeriodMs) * TAU)) / 2;

/** 光圈此刻的透明度与缩放；near 为本人在 F 键范围内。 */
export function ringLook(nowMs: number, near: boolean, motion: boolean): RingLook {
  const boost = near ? config.nearBoost : 0;
  if (!motion) return { alpha: Math.min(1, config.staticAlpha + boost), scale: 1 };
  const b = breath(nowMs);
  return {
    alpha: Math.min(1, config.alphaMin + (config.alphaMax - config.alphaMin) * b + boost),
    scale: config.scaleMin + (config.scaleMax - config.scaleMin) * b,
  };
}

export interface RingParticle {
  /** 离光圈中心的水平偏移（米）与上升高度（米）。 */
  readonly dxM: number;
  readonly riseM: number;
  readonly alpha: number;
}

/** 小光粒：各自错开相位，从地面升到配置高度，越高越淡；关动效时没有。 */
export function ringParticles(nowMs: number, motion: boolean): readonly RingParticle[] {
  if (!motion) return [];
  const n = config.particles;
  return Array.from({ length: n }, (_, i) => {
    const phase = (nowMs / config.particlePeriodMs + i / n) % 1;
    return { dxM: config.particleSpreadM * Math.sin(i * 2.4 + phase * 2), riseM: phase * config.particleRiseM, alpha: 1 - phase };
  });
}

interface RingNode {
  readonly root: Container;
  readonly ring: Graphics;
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
  const ring = new Graphics();
  const { rx, ry } = worldCircleRadiiPx(config.radiusM);
  ring.ellipse(0, 0, rx, ry).fill({ color, alpha: config.fillAlpha });
  ring.ellipse(0, 0, rx, ry).stroke({ width: config.lineWidthPx, color });
  ring.ellipse(0, 0, rx * 0.6, ry * 0.6).stroke({ width: config.lineWidthPx / 2, color, alpha: 0.6 });
  const sparks = new Graphics();
  root.addChild(ring, sparks);
  parent.addChild(root);
  return { root, ring, sparks };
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
        const look = ringLook(nowMs, p.markerId === nearId, motion);
        n.root.position.set(foot.sx, foot.sy);
        n.ring.alpha = look.alpha;
        n.ring.scale.set(look.scale);
        paintSparks(n.sparks, color, particles, look.alpha);
      }
    },
    count: () => nodes.size,
    destroy() {
      for (const id of [...nodes.keys()]) drop(id);
    },
  };
}
