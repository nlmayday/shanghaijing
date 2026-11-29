// 预警的画法参数（P1-C11）：纯函数，供 PixiJS 绘制与测试共用。
import config from "../render-config.json";

export type RenderQuality = "high" | "low";

export interface TelegraphStyle {
  readonly visible: boolean;
  readonly fillAlpha: number;
  readonly lineWidthPx: number;
  /** 敌方预警叠斜纹，让敌我不只靠颜色区分。 */
  readonly hatch: boolean;
}

const cfg = config.telegraph;
const clamp01 = (n: number): number => Math.min(1, Math.max(0, n));

/** 低画质只去掉随进度渐变的动态效果；预警本身（轮廓、填充、斜纹）任何画质都在。 */
export function telegraphStyle(quality: RenderQuality, hostile: boolean, progress: number): TelegraphStyle {
  const fillAlpha = quality === "low" ? cfg.fillAlphaLow : cfg.fillAlphaStart + (cfg.fillAlphaPeak - cfg.fillAlphaStart) * clamp01(progress);
  return { visible: true, fillAlpha, lineWidthPx: cfg.lineWidthPx, hatch: hostile };
}

export type FpsBand = "high" | "mid" | "low";

export function fpsBand(fps: number): FpsBand {
  if (fps >= cfg.fpsBandHigh) return "high";
  return fps >= cfg.fpsBandMid ? "mid" : "low";
}
