// 输入层：触控摇杆、键盘、鼠标点地统一成“移动意图”（04_ux/01 §6.1、04_ux/02 §9）。
// 只产出意图（方向或目标点、时间戳），不碰位置；P1 起意图发给服务端，由服务端确认位置。
import { screenToWorld } from "../projection";
import config from "./combat-config.json";

export type MoveIntent =
  | { readonly kind: "direction"; readonly dx: number; readonly dy: number; readonly at: number }
  | { readonly kind: "target"; readonly x: number; readonly y: number; readonly at: number }
  /** lost-focus：失焦、切后台、指针锁丢失时的全部释放，需要不等下一帧马上发出。 */
  | { readonly kind: "stop"; readonly reason: "cancel" | "release" | "lost-focus"; readonly at: number };

export interface Vec {
  readonly x: number;
  readonly y: number;
}

/** 屏幕方向（y 向下）换成世界方向单位向量。 */
export function screenDirToWorld(dir: Vec): Vec {
  const w = screenToWorld(dir.x, dir.y, 0);
  const len = Math.hypot(w.x, w.y);
  return len === 0 ? { x: 0, y: 0 } : { x: w.x / len, y: w.y / len };
}

const KEY_DIRS: Readonly<Record<string, Vec>> = {
  KeyW: { x: 0, y: -1 },
  ArrowUp: { x: 0, y: -1 },
  KeyS: { x: 0, y: 1 },
  ArrowDown: { x: 0, y: 1 },
  KeyA: { x: -1, y: 0 },
  ArrowLeft: { x: -1, y: 0 },
  KeyD: { x: 1, y: 0 },
  ArrowRight: { x: 1, y: 0 },
};

export const isMoveKey = (code: string): boolean => code in KEY_DIRS;

/** 移动键位（设置页快捷键列表显示用）。 */
export const MOVE_KEYS: readonly string[] = Object.keys(KEY_DIRS);

export interface MoveInputDeps {
  readonly now: () => number;
  readonly emit: (intent: MoveIntent) => void;
}

export interface MoveInput {
  pointerDown(button: "left" | "right", world: Vec): void;
  pointerMove(world: Vec): void;
  pointerUp(button: "left" | "right"): void;
  keyDown(code: string): void;
  keyUp(code: string): void;
  /** 摇杆屏幕方向；null 表示在死区内或已松手。 */
  joystick(dir: Vec | null): void;
  hasTarget(): boolean;
  /** 到达、不可达或寻路失败后由移动模块调用，清掉当前目标。 */
  clearTarget(): void;
  /** 窗口失焦、切后台、指针锁丢失：清空按住的键、摇杆与左键按住状态，正在动就发一次停止。 */
  releaseAll(): void;
}

const SAME_EPS = 1e-6;

export function createMoveInput(deps: MoveInputDeps): MoveInput {
  const keys = new Set<string>();
  let stick: Vec | null = null;
  let holding = false;
  let hasTarget = false;
  let lastDir: Vec | null = null;
  let lastTarget: Vec | null = null;

  const directScreenDir = (): Vec | null => {
    if (stick) return stick;
    let x = 0;
    let y = 0;
    keys.forEach((k) => {
      x += KEY_DIRS[k]?.x ?? 0;
      y += KEY_DIRS[k]?.y ?? 0;
    });
    return x === 0 && y === 0 ? null : { x, y };
  };

  const update = (): void => {
    const screen = directScreenDir();
    if (!screen) {
      if (lastDir) deps.emit({ kind: "stop", reason: "release", at: deps.now() });
      lastDir = null;
      return;
    }
    // 任何直接移动输入立即取消点地寻路，按住左键的拖动也不再改目标。
    hasTarget = false;
    holding = false;
    const dir = screenDirToWorld(screen);
    if (lastDir && Math.abs(lastDir.x - dir.x) < SAME_EPS && Math.abs(lastDir.y - dir.y) < SAME_EPS) return;
    lastDir = dir;
    deps.emit({ kind: "direction", dx: dir.x, dy: dir.y, at: deps.now() });
  };

  const target = (p: Vec): void => {
    hasTarget = true;
    lastTarget = p;
    deps.emit({ kind: "target", x: p.x, y: p.y, at: deps.now() });
  };

  /** 按住时：新点离上次目标足够远才重发（避免每个鼠标事件都重算寻路）。 */
  const retarget = (p: Vec): void => {
    if (lastTarget !== null && Math.hypot(p.x - lastTarget.x, p.y - lastTarget.y) < config.holdRetargetMinM) return;
    target(p);
  };

  return {
    pointerDown(button, world) {
      if (button === "right") {
        holding = false;
        if (hasTarget) deps.emit({ kind: "stop", reason: "cancel", at: deps.now() });
        hasTarget = false;
        return;
      }
      if (directScreenDir()) return;
      holding = true;
      target(world);
    },
    pointerMove(world) {
      if (holding) retarget(world);
    },
    pointerUp(button) {
      if (button === "left") holding = false;
    },
    keyDown(code) {
      if (!isMoveKey(code) || keys.has(code)) return;
      keys.add(code);
      update();
    },
    keyUp(code) {
      if (!keys.delete(code)) return;
      update();
    },
    joystick(dir) {
      stick = dir;
      update();
    },
    hasTarget: () => hasTarget,
    // 到达或寻路失败：清掉目标；若左键仍按住，下一次取到的鼠标点照样发出（按住持续走）。
    clearTarget() {
      hasTarget = false;
      lastTarget = null;
    },
    releaseAll() {
      const moving = lastDir !== null || hasTarget || holding;
      keys.clear();
      stick = null;
      holding = false;
      hasTarget = false;
      lastDir = null;
      lastTarget = null;
      if (moving) deps.emit({ kind: "stop", reason: "lost-focus", at: deps.now() });
    },
  };
}
