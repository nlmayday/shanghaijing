// 敌方预警的斜纹（形状纹理，不只靠颜色）：把一族 sx+sy=常数 的斜线裁到多边形内，返回线段。纯函数。
// 常数取间距的整数倍，所以图案固定在屏幕网格上，预警移动或缩放时纹路不跳。凹多边形按奇偶配对交点。
export interface ScreenPt {
  readonly sx: number;
  readonly sy: number;
}

export interface Segment {
  readonly a: ScreenPt;
  readonly b: ScreenPt;
}

const MIN_LENGTH_PX = 1e-6;

/** 线 sx+sy=c 与多边形各边的交点，按 sx 排序。边的端点按“是否在线的负侧”分侧，恰过顶点时不重复计数。 */
function crossings(polygon: readonly ScreenPt[], c: number): readonly ScreenPt[] {
  const hits: ScreenPt[] = [];
  polygon.forEach((p, i) => {
    const q = polygon[(i + 1) % polygon.length];
    if (!q) return;
    const fp = p.sx + p.sy - c;
    const fq = q.sx + q.sy - c;
    if (fp < 0 === fq < 0) return;
    const t = fp / (fp - fq);
    hits.push({ sx: p.sx + (q.sx - p.sx) * t, sy: p.sy + (q.sy - p.sy) * t });
  });
  return hits.sort((m, n) => m.sx - n.sx);
}

export function hatchSegments(polygon: readonly ScreenPt[], spacingPx: number): readonly Segment[] {
  if (polygon.length < 3 || spacingPx <= 0) return [];
  const sums = polygon.map((p) => p.sx + p.sy);
  const first = Math.ceil(Math.min(...sums) / spacingPx);
  const last = Math.floor(Math.max(...sums) / spacingPx);
  const out: Segment[] = [];
  for (let k = first; k <= last; k += 1) {
    const hits = crossings(polygon, k * spacingPx);
    for (let i = 0; i + 1 < hits.length; i += 2) {
      const a = hits[i];
      const b = hits[i + 1];
      // 只擦过一个顶点的线没有长度，丢掉。
      if (a && b && b.sx - a.sx > MIN_LENGTH_PX) out.push({ a, b });
    }
  }
  return out;
}
