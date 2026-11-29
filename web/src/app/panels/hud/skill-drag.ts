// 技能键拖拽的状态机（04_ux/02 §9）：按住拖出超过阈值进入指向；松手提交；拖入取消区松手则取消。
// 进入指向后不再退回点按（手指拖回起点附近也按指向处理）。纯逻辑，不碰 DOM。
export interface DragConfig {
  /** 进入指向的拖出距离（屏幕像素，已按 HUD 缩放换算）。 */
  readonly thresholdPx: number;
}

export type DragPhase = "press" | "aiming" | "cancel";

export type DragResult =
  | { readonly kind: "tap" }
  | { readonly kind: "aim"; readonly dxPx: number; readonly dyPx: number; readonly lengthPx: number }
  | { readonly kind: "cancel" };

export interface DragTracker {
  down(x: number, y: number): void;
  move(x: number, y: number, overCancel: boolean): DragPhase;
  up(): DragResult;
  active(): boolean;
}

interface DragState {
  readonly ox: number;
  readonly oy: number;
  readonly dx: number;
  readonly dy: number;
  readonly aiming: boolean;
  readonly overCancel: boolean;
}

export function createDragTracker(cfg: DragConfig): DragTracker {
  let s: DragState | null = null;
  return {
    down(x, y) {
      s = { ox: x, oy: y, dx: 0, dy: 0, aiming: false, overCancel: false };
    },
    move(x, y, overCancel) {
      if (s === null) return "press";
      const dx = x - s.ox;
      const dy = y - s.oy;
      const aiming = s.aiming || Math.hypot(dx, dy) > cfg.thresholdPx;
      s = { ...s, dx, dy, aiming, overCancel: aiming && overCancel };
      if (!aiming) return "press";
      return s.overCancel ? "cancel" : "aiming";
    },
    up() {
      const cur = s;
      s = null;
      if (cur === null || !cur.aiming) return { kind: "tap" };
      if (cur.overCancel) return { kind: "cancel" };
      return { kind: "aim", dxPx: cur.dx, dyPx: cur.dy, lengthPx: Math.hypot(cur.dx, cur.dy) };
    },
    active: () => s?.aiming === true,
  };
}
