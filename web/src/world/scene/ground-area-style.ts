// P2-C12 持续地面区域的样式：颜色按敌我（tokens 的 --rel-*，服务端按观察者算 stance），纹理与外沿按种类与敌我
// （总指挥 2026-12-29：不按技能分支，不能只靠颜色）：敌对伤害与状态斜纹，减速一律点阵，治疗柔边。
// 区域在地上停得久，整体比技能预警淡（render-config groundAreas，ground-area-style.test 钉住）。
import config from "../render-config.json";
import type { GroundAreaKind } from "../ground-areas";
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

export type AreaPattern = "hatch" | "dots" | "none";
export type AreaEdge = "solid" | "soft";

export interface AreaStyle {
  readonly color: number;
  readonly fillAlpha: number;
  readonly strokeAlpha: number;
  readonly strokePx: number;
  readonly pattern: AreaPattern;
  readonly patternAlpha: number;
  readonly edge: AreaEdge;
}

const colorOf = (stance: Stance, p: AreaPalette): number => (stance === "hostile" ? p.hostile : stance === "friendly" ? p.friendly : p.neutral);

function patternOf(stance: Stance, kind: GroundAreaKind): AreaPattern {
  if (kind === "slow") return "dots";
  if (kind === "heal") return "none";
  return stance === "hostile" ? "hatch" : "none";
}

export function areaStyle(stance: Stance, kind: GroundAreaKind, palette: AreaPalette): AreaStyle {
  const a = config.groundAreas;
  const pattern = patternOf(stance, kind);
  return {
    color: colorOf(stance, palette),
    fillAlpha: a.fillAlpha,
    strokeAlpha: a.strokeAlpha,
    strokePx: a.strokePx,
    pattern,
    patternAlpha: pattern === "dots" ? a.dotAlpha : a.hatchAlpha,
    edge: kind === "heal" ? "soft" : "solid",
  };
}
