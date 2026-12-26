// P2-C12：持续地面区域的绘制数据（纯函数）。形状与技能预警同一套几何（telegraph-geometry，单位换算、不放大），
// 颜色与斜纹按敌我（ground-area-style）。没有范围的形状（单体）不画。
import type { GroundAreaView } from "../ground-areas";
import type { AimGeometry } from "./aim-geometry";
import { areaStyle, type AreaPalette, type AreaStyle } from "./ground-area-style";
import { telegraphGeometry } from "./telegraph-geometry";

export interface GroundAreaDraw {
  readonly areaId: bigint;
  readonly geometry: AimGeometry;
  readonly style: AreaStyle;
}

export function groundAreaDraws(views: readonly GroundAreaView[], palette: AreaPalette): GroundAreaDraw[] {
  const out: GroundAreaDraw[] = [];
  for (const v of views) {
    const geometry = telegraphGeometry(v.shape, null);
    if (geometry === null || !geometry.closed || geometry.points.length < 3) continue;
    out.push({ areaId: v.areaId, geometry, style: areaStyle(v.stance, palette) });
  }
  return out;
}
