// 不可达红叉（总指挥 2026-12-26 手感裁定⑦）：点到走不过去的地方，在落点画一个红叉，先略放大弹出再淡出。只影响画面。
import { Graphics, type Container } from "pixi.js";
import config from "../render-config.json";
import { worldToScreen } from "../projection";
import type { Palette } from "./palette";

const m = config.marks;
export const CLICK_MARK_MS: number = m.unreachableMs;
/** 后半段才开始淡出。 */
const FADE_FROM = 0.5;

export function clickMarkPose(ageMs: number): { readonly alpha: number; readonly scale: number } | null {
  const t = Math.max(0, ageMs);
  if (t >= CLICK_MARK_MS) return null;
  const scale = t < m.unreachablePopMs ? m.unreachablePopScale - (m.unreachablePopScale - 1) * (t / m.unreachablePopMs) : 1;
  const u = t / CLICK_MARK_MS;
  const alpha = u < FADE_FROM ? 1 : 1 - (u - FADE_FROM) / (1 - FADE_FROM);
  return { alpha, scale };
}

export interface ClickMark {
  show(x: number, y: number, nowMs: number): void;
  frame(nowMs: number): void;
}

export function createClickMark(parent: Container, palette: Palette): ClickMark {
  const hx = worldToScreen({ x: m.unreachableHalfM, y: 0 }).sx;
  const g = new Graphics({ label: "unreachable-mark" });
  g.moveTo(-hx, -hx / 2).lineTo(hx, hx / 2).moveTo(-hx, hx / 2).lineTo(hx, -hx / 2).stroke({ width: m.unreachableLinePx, color: palette.boss, cap: "round" });
  g.visible = false;
  parent.addChild(g);
  let bornMs: number | null = null;
  return {
    show(x, y, nowMs) {
      const p = worldToScreen({ x, y });
      g.position.set(p.sx, p.sy);
      bornMs = nowMs;
    },
    frame(nowMs) {
      const pose = bornMs === null ? null : clickMarkPose(nowMs - bornMs);
      g.visible = pose !== null;
      if (pose === null) {
        bornMs = null;
        return;
      }
      g.alpha = pose.alpha;
      g.scale.set(pose.scale);
    },
  };
}
