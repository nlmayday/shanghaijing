// 屏幕点选实体：命中框以实体脚底为锚点向上延伸；重叠时取脚底更靠前（屏幕更下方）者，与按脚底排序一致。
export interface PickCandidate {
  readonly id: bigint;
  /** 脚底的屏幕逻辑坐标。 */
  readonly sx: number;
  readonly sy: number;
}

export interface PickBox {
  readonly halfWidthPx: number;
  readonly heightPx: number;
}

export function pickEntity(candidates: readonly PickCandidate[], click: { readonly sx: number; readonly sy: number }, box: PickBox): bigint | null {
  let best: PickCandidate | null = null;
  for (const c of candidates) {
    const inX = Math.abs(click.sx - c.sx) <= box.halfWidthPx;
    const inY = click.sy <= c.sy && click.sy >= c.sy - box.heightPx;
    if (inX && inY && (!best || c.sy > best.sy)) best = c;
  }
  return best ? best.id : null;
}
