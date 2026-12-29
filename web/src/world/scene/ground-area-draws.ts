// P2-C12：持续地面区域的绘制数据（纯函数）。形状与技能预警同一套几何（telegraph-geometry，单位换算、不放大），
// 样式按敌我与种类（ground-area-style）。没有范围的形状（单体）不画。
// 总指挥 2026-12-29：持续时间画成按剩余比例收缩的环、最后一段淡出；有跳动间隔的每跳轻脉冲；
// 同一根事件的几块区域（风缚场伤害区加减速区）填充按块数分摊，叠起来不糊成一片。
import config from "../render-config.json";
import type { GroundAreaView } from "../ground-areas";
import type { AimGeometry, Pt } from "./aim-geometry";
import { areaStyle, type AreaPalette, type AreaStyle } from "./ground-area-style";
import { telegraphGeometry } from "./telegraph-geometry";

export interface GroundAreaDraw {
  readonly areaId: bigint;
  readonly geometry: AimGeometry;
  readonly style: AreaStyle;
  /** 本帧的填充透明度（已含脉冲与同根分摊）。 */
  readonly fillAlpha: number;
  /** 整体透明度系数（到期前淡出），0 到 1。 */
  readonly alpha: number;
  /** 按剩余比例收缩的环（以形状原点为中心缩放外沿）；同一根事件只有第一块画。 */
  readonly ring: AimGeometry | null;
}

const MM_PER_M = 1000;

function pulseOf(v: GroundAreaView): number {
  const a = config.groundAreas;
  if (v.tickIntervalMs <= 0) return 1;
  const since = v.elapsedMs % v.tickIntervalMs;
  return since < a.pulseMs ? 1 + a.pulseGain * (1 - since / a.pulseMs) : 1;
}

function shrunk(geometry: AimGeometry, v: GroundAreaView): AimGeometry {
  const o: Pt = { x: (v.shape.origin?.xMm ?? 0) / MM_PER_M, y: (v.shape.origin?.yMm ?? 0) / MM_PER_M };
  const k = Math.max(0, 1 - v.progress);
  return { closed: true, points: geometry.points.map((p) => ({ x: o.x + (p.x - o.x) * k, y: o.y + (p.y - o.y) * k })) };
}

export function groundAreaDraws(views: readonly GroundAreaView[], palette: AreaPalette): GroundAreaDraw[] {
  const a = config.groundAreas;
  const perRoot = new Map<bigint, number>();
  for (const v of views) perRoot.set(v.rootEventId, (perRoot.get(v.rootEventId) ?? 0) + 1);
  const ringed = new Set<bigint>();
  const out: GroundAreaDraw[] = [];
  for (const v of views) {
    const geometry = telegraphGeometry(v.shape, null);
    if (geometry === null || !geometry.closed || geometry.points.length < 3) continue;
    const style = areaStyle(v.stance, v.kind, palette, v.shape.cueId);
    const first = !ringed.has(v.rootEventId);
    ringed.add(v.rootEventId);
    out.push({
      areaId: v.areaId,
      geometry,
      style,
      fillAlpha: (style.fillAlpha * pulseOf(v)) / (perRoot.get(v.rootEventId) ?? 1),
      alpha: a.fadeOutMs > 0 ? Math.min(1, Math.max(0, v.remainingMs / a.fadeOutMs)) : 1,
      ring: first ? shrunk(geometry, v) : null,
    });
  }
  return out;
}
