// 预警几何（P1-C11）：服务端 WarningShape（毫米、千分之一度）→ 世界坐标（米）折线。
// 只做单位换算，不加任何放大系数；形状、朝向、尺寸与服务端提交时刻判定用的是同一组数。
import { ShapeKind, type WarningShape } from "../../gen/shj/v1/world_combat_pb";
import config from "../render-config.json";
import { aimGeometry, type AimGeometry, type Pt } from "./aim-geometry";

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;
const MDEG_PER_RAD = (MDEG_PER_DEG * 180) / Math.PI;

/** 单体预警没有范围：在目标脚下画一圈标记（半径是表现参数）。target 为目标此刻的世界位置，没有时返回 null。 */
export function telegraphGeometry(shape: WarningShape, target: Pt | null): AimGeometry | null {
  const origin: Pt = { x: (shape.origin?.xMm ?? 0) / MM_PER_M, y: (shape.origin?.yMm ?? 0) / MM_PER_M };
  const heading = (shape.facing?.angleMdeg ?? 0) / MDEG_PER_RAD;
  const dir: Pt = { x: Math.cos(heading), y: Math.sin(heading) };
  switch (shape.kind) {
    case ShapeKind.CIRCLE:
      return aimGeometry({ kind: "circle", radiusM: shape.radiusMm / MM_PER_M }, origin, dir, origin);
    case ShapeKind.SECTOR:
      return aimGeometry({ kind: "sector", radiusM: shape.radiusMm / MM_PER_M, angleDeg: shape.angleMdeg / MDEG_PER_DEG }, origin, dir, null);
    case ShapeKind.RECT:
      return aimGeometry({ kind: "rect", lengthM: shape.lengthMm / MM_PER_M, widthM: shape.widthMm / MM_PER_M }, origin, dir, null);
    case ShapeKind.SINGLE:
      return target === null ? null : aimGeometry({ kind: "circle", radiusM: config.telegraph.singleRingRadiusM }, target, dir, target);
    default:
      return null;
  }
}

/**
 * 预警倒计时形状（P2-C15，UI-HUD-005：地面轮廓加倒计时）：同一个形状按前摇进度从起点长到满。
 * 半径与长度乘进度（向下取整毫米），宽度、角度、原点、朝向不变；进度不大于 0 或单体预警时为 null。
 */
export function countdownShape(shape: WarningShape, progress: number): WarningShape | null {
  if (shape.kind === ShapeKind.SINGLE || progress <= 0) return null;
  const p = Math.min(1, progress);
  return { ...shape, radiusMm: Math.floor(shape.radiusMm * p), lengthMm: Math.floor(shape.lengthMm * p) };
}
