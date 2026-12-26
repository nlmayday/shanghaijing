// 被硬控时的表现（总指挥 2026-12-26 E01 裁定③）：头顶原创的灵光环（一圈淡光加几颗绕头转的光点），人物略暗、轻微摇晃。
// 是否被控只看服务端下发的状态（control-state.ts 归类为 hard 的），这里只管显示多久与怎么画。只影响画面。
import { Graphics, type Container } from "pixi.js";
import config from "./fx-config.json";
import { worldCircleRadiiPx } from "../projection";

const cfg = config.stun;
const TAU = Math.PI * 2;
const MS_PER_S = 1000;

export interface StunShow {
  /** 本次标记已显示的毫秒数（绕圈相位用）。 */
  readonly ageMs: number;
}

export interface StunMarks {
  /** 推进一帧：hard 为此刻是否被硬控；返回该不该显示（控制全程，且至少 minShowMs）。 */
  update(id: bigint, hard: boolean, nowMs: number): StunShow | null;
  retain(ids: ReadonlySet<bigint>): void;
}

export function createStunMarks(): StunMarks {
  const since = new Map<bigint, number>();
  return {
    update(id, hard, nowMs) {
      const start = since.get(id);
      if (start === undefined) {
        if (!hard) return null;
        since.set(id, nowMs);
        return { ageMs: 0 };
      }
      if (hard || nowMs - start < cfg.minShowMs) return { ageMs: nowMs - start };
      since.delete(id);
      return null;
    },
    retain(ids) {
      for (const id of since.keys()) if (!ids.has(id)) since.delete(id);
    },
  };
}

/** 被控时的左右轻晃（像素，基准尺寸）。 */
export function stunSway(ageMs: number): number {
  return Math.sin((ageMs / MS_PER_S) * cfg.swayHz * TAU) * cfg.swayPx;
}

/** 画一帧灵光环：淡光圈加 orbs 颗光点按 orbitMs 绕圈，在近侧的光点亮、远侧的暗。g 在头顶原点。 */
export function drawStunRing(g: Graphics, ageMs: number, color: number): void {
  g.clear();
  const rx = cfg.ringRadiusPx;
  const ry = rx * (worldCircleRadiiPx(1).ry / worldCircleRadiiPx(1).rx);
  g.ellipse(0, 0, rx, ry).stroke({ width: cfg.linePx, color, alpha: cfg.ringAlpha * 0.5 });
  const turn = (ageMs / cfg.orbitMs) * TAU;
  for (let i = 0; i < cfg.orbs; i += 1) {
    const a = turn + (i / cfg.orbs) * TAU;
    const near = (Math.sin(a) + 1) / 2;
    g.circle(Math.cos(a) * rx, Math.sin(a) * ry, cfg.orbPx * (0.7 + 0.3 * near)).fill({ color, alpha: cfg.ringAlpha * (0.45 + 0.55 * near) });
  }
}

export function createStunRing(parent: Container): Graphics {
  const g = new Graphics({ label: "stun-ring" });
  parent.addChild(g);
  return g;
}
