// C12 客户端预备（总指挥 2026-12-26）：持续地面区域按敌我着色（stance，服务端按观察者算）。颜色取敌我关系色
// （tokens 的 --rel-*，AGENTS.md §7），敌方区域叠斜纹，不只靠颜色；区域在地上停得久，整体比技能预警淡（render-config groundAreas）。
import config from "../render-config.json";
import type { Stance } from "../skill-target";
import { parseCssColor } from "./palette";

export interface AreaPalette {
  readonly hostile: number;
  readonly friendly: number;
  readonly neutral: number;
}

export function readAreaPalette(read: (name: string) => string): AreaPalette {
  return { hostile: parseCssColor(read("--rel-enemy")), friendly: parseCssColor(read("--rel-party")), neutral: parseCssColor(read("--rel-neutral")) };
}

export function readDocumentAreaPalette(): AreaPalette {
  const style = getComputedStyle(document.documentElement);
  return readAreaPalette((name) => style.getPropertyValue(name));
}

export interface AreaStyle {
  readonly color: number;
  readonly fillAlpha: number;
  readonly strokeAlpha: number;
  readonly strokePx: number;
  readonly hatched: boolean;
  readonly hatchAlpha: number;
}

const colorOf = (stance: Stance, p: AreaPalette): number => (stance === "hostile" ? p.hostile : stance === "friendly" ? p.friendly : p.neutral);

export function areaStyle(stance: Stance, palette: AreaPalette): AreaStyle {
  const a = config.groundAreas;
  return { color: colorOf(stance, palette), fillAlpha: a.fillAlpha, strokeAlpha: a.strokeAlpha, strokePx: a.strokePx, hatched: stance === "hostile", hatchAlpha: a.hatchAlpha };
}
