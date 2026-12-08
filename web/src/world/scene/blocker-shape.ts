// 阻挡的形体（纯计算，不碰 PixiJS）：阻挡多边形画成矮石台，只需要朝镜头的侧面。
// 镜头从西南看向东北（world-projection.md），朝镜头 = 外法线指向 x + y 减小的方向。
import type { WorldPoint } from "../projection";

export type Ring = readonly (readonly [number, number])[];

export interface SideFace {
  /** 底边 a、b（z = 0），再到 b、a 抬高 heightM。 */
  readonly points: readonly WorldPoint[];
  /** 受光面（外法线偏向 x 减小，即屏幕左下）；另一侧是背光面。 */
  readonly lit: boolean;
}

/** 多边形有向面积的两倍：正为逆时针（x 向东、y 向北）。 */
function signedArea2(ring: Ring): number {
  let sum = 0;
  ring.forEach(([x0, y0], i) => {
    const [x1, y1] = ring[(i + 1) % ring.length] ?? [x0, y0];
    sum += x0 * y1 - x1 * y0;
  });
  return sum;
}

export function blockerSides(ring: Ring, heightM: number): SideFace[] {
  if (ring.length < 3 || heightM <= 0) return [];
  // 逆时针时边 (dx, dy) 的外法线是 (dy, −dx)；顺时针反过来。
  const sign = signedArea2(ring) >= 0 ? 1 : -1;
  const out: SideFace[] = [];
  ring.forEach(([ax, ay], i) => {
    const [bx, by] = ring[(i + 1) % ring.length] ?? [ax, ay];
    const nx = sign * (by - ay);
    const ny = sign * -(bx - ax);
    if (nx + ny >= 0) return;
    out.push({
      points: [
        { x: ax, y: ay, z: 0 },
        { x: bx, y: by, z: 0 },
        { x: bx, y: by, z: heightM },
        { x: ax, y: ay, z: heightM },
      ],
      lit: nx < ny,
    });
  });
  return out;
}
