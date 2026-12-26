// 霸体光晕（总指挥 2026-12-26 E01 裁定⑤）：霸体期间人物身后一圈金色竖椭圆，透明度缓慢呼吸。
// 是否霸体只看服务端下发的状态分类（control-state.ts hasSuperArmor），这里只管画。只影响画面。
import { Graphics, type Container } from "pixi.js";
import config from "./fx-config.json";

const cfg = config.armor;
const TAU = Math.PI * 2;

/** 呼吸透明度：alphaLow 到 alphaHigh 之间按 pulseMs 一个来回。 */
export function armorAlpha(nowMs: number): number {
  const u = (Math.sin((nowMs / cfg.pulseMs) * TAU) + 1) / 2;
  return cfg.alphaLow + (cfg.alphaHigh - cfg.alphaLow) * u;
}

/** 在 g 上画一帧光晕：中心在身体中部（原点为脚底）。 */
export function drawArmorGlow(g: Graphics, halfWidthPx: number, heightPx: number, nowMs: number, color: number): void {
  g.clear();
  const rx = halfWidthPx * cfg.widthScale;
  const ry = heightPx * cfg.heightScale;
  const cy = -heightPx / 2;
  const a = armorAlpha(nowMs);
  g.ellipse(0, cy, rx, ry).fill({ color, alpha: cfg.fillAlpha }).stroke({ width: cfg.linePx, color, alpha: a });
}

/** 挂在角色节点最底层（身体后面）。 */
export function createArmorGlow(parent: Container): Graphics {
  const g = new Graphics({ label: "armor-glow" });
  parent.addChildAt(g, 0);
  return g;
}
