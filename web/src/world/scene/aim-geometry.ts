// 指向预览的几何（世界坐标，米）。尺寸原样取技能数据，不放大不缩小；不含 PixiJS，可单测。
import type { SkillShape } from "../../app/panels/hud/skill-types";

export interface Pt {
  readonly x: number;
  readonly y: number;
}

/** 指向预览的几何：世界坐标（米）的折线；closed 为真时首尾相连并填充，否则只描线（直线位移）。 */
export interface AimGeometry {
  readonly closed: boolean;
  readonly points: readonly Pt[];
}

/** 弧与圆的折线段数：够平滑即可，预览不是判定。 */
const ARC_STEPS = 16;
const CIRCLE_STEPS = 32;
const HALF = 2;

const polar = (c: Pt, angle: number, r: number): Pt => ({ x: c.x + Math.cos(angle) * r, y: c.y + Math.sin(angle) * r });

function sector(origin: Pt, heading: number, radiusM: number, angleDeg: number): AimGeometry {
  const span = (angleDeg * Math.PI) / 180;
  const arc = Array.from({ length: ARC_STEPS + 1 }, (_, i) => polar(origin, heading - span / HALF + (span * i) / ARC_STEPS, radiusM));
  return { closed: true, points: [origin, ...arc] };
}

function circle(center: Pt, radiusM: number): AimGeometry {
  return { closed: true, points: Array.from({ length: CIRCLE_STEPS }, (_, i) => polar(center, (Math.PI * HALF * i) / CIRCLE_STEPS, radiusM)) };
}

function rect(origin: Pt, heading: number, lengthM: number, widthM: number): AimGeometry {
  const left = polar(origin, heading + Math.PI / HALF, widthM / HALF);
  const right = polar(origin, heading - Math.PI / HALF, widthM / HALF);
  const along = { x: Math.cos(heading) * lengthM, y: Math.sin(heading) * lengthM };
  return { closed: true, points: [left, { x: left.x + along.x, y: left.y + along.y }, { x: right.x + along.x, y: right.y + along.y }, right] };
}

/** shape 与朝向、落点 → 预览几何；单体技能没有预览返回 null。ground 为落点技能的落点，其余为 null。 */
export function aimGeometry(shape: SkillShape, origin: Pt, dir: Pt, ground: Pt | null): AimGeometry | null {
  const heading = Math.atan2(dir.y, dir.x);
  switch (shape.kind) {
    case "sector":
      return sector(origin, heading, shape.radiusM, shape.angleDeg);
    case "circle":
      return circle(ground ?? origin, shape.radiusM);
    case "rect":
      return rect(origin, heading, shape.lengthM, shape.widthM);
    case "dash":
      return { closed: false, points: [origin, polar(origin, heading, shape.lengthM)] };
    default:
      return null;
  }
}
