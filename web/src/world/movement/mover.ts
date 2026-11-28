// 本地预测移动（只为原型手感；P1 换成服务端确认）。吃移动意图，算出预测位置写进状态层，
// 位置标注为 local-prediction，不碰服务端快照。速度等参数取本地假数据。
import type { AuthoritativeStore } from "../../state/store";
import type { MoveIntent } from "../input/move-input";
import type { WhiteboxMap } from "../map";
import type { NavGrid } from "./navgrid";

export interface MoverConfig {
  readonly moveSpeedMmPerS: number;
  readonly pathing: {
    readonly maxReplans: number;
    readonly stuckCheckMs: number;
    readonly arriveRadiusM: number;
  };
}

export type MoverNotice = { readonly kind: "arrived" } | { readonly kind: "unreachable" } | { readonly kind: "path-failed" };

export interface Pos {
  readonly x: number;
  readonly y: number;
}

export const SELF_POSITION_KEY = "self.position";

export interface MoverDeps {
  readonly map: WhiteboxMap;
  readonly nav: NavGrid;
  readonly config: MoverConfig;
  readonly store: AuthoritativeStore<Pos, Pos>;
  readonly notify: (notice: MoverNotice) => void;
}

export interface Mover {
  apply(intent: MoveIntent): void;
  tick(dtMs: number, nowMs: number): void;
  position(): Pos;
  hasTarget(): boolean;
  /** 其他单位等动态阻挡（P0 原型里由场景提供）。 */
  setDynamicObstacle(blocked: (x: number, y: number) => boolean): void;
}

type Mode =
  | { readonly kind: "idle" }
  | { readonly kind: "direction"; readonly dx: number; readonly dy: number }
  | { readonly kind: "path"; readonly target: Pos; waypoints: Pos[] };

/** 进度低于应走距离的这个比例算“卡住”。 */
const STUCK_RATIO = 0.1;

export function createMover(deps: MoverDeps): Mover {
  const { nav, config, store } = deps;
  const speedMps = config.moveSpeedMmPerS / 1000;
  let pos: Pos = store.get().server?.value ?? deps.map.spawn;
  let mode: Mode = { kind: "idle" };
  let dynamic: (x: number, y: number) => boolean = () => false;
  let replans = 0;
  let checkPos: Pos = pos;
  let sinceCheck = 0;

  const free = (x: number, y: number): boolean => nav.walkable(x, y) && !dynamic(x, y);

  /** 朝 (dx,dy) 走 dist 米；撞墙时沿墙滑动（只走一个轴），都不行就不动。 */
  const stepToward = (dx: number, dy: number, dist: number): void => {
    const nx = pos.x + dx * dist;
    const ny = pos.y + dy * dist;
    if (free(nx, ny)) pos = { x: nx, y: ny };
    else if (free(nx, pos.y)) pos = { x: nx, y: pos.y };
    else if (free(pos.x, ny)) pos = { x: pos.x, y: ny };
  };

  const stop = (notice?: MoverNotice): void => {
    mode = { kind: "idle" };
    replans = 0;
    if (notice) deps.notify(notice);
  };

  const plan = (target: Pos): Pos[] | null => nav.findPath(pos, target, dynamic);

  const startPath = (target: Pos): void => {
    const waypoints = plan(target);
    if (!waypoints) {
      stop({ kind: "unreachable" });
      return;
    }
    mode = { kind: "path", target, waypoints };
    replans = 0;
    sinceCheck = 0;
    checkPos = pos;
  };

  const followPath = (m: Extract<Mode, { kind: "path" }>, dist: number): void => {
    let left = dist;
    while (left > 0 && m.waypoints.length > 0) {
      const wp = m.waypoints[0] as Pos;
      const d = Math.hypot(wp.x - pos.x, wp.y - pos.y);
      if (d <= config.pathing.arriveRadiusM) {
        m.waypoints.shift();
        continue;
      }
      const step = Math.min(left, d);
      const before = pos;
      stepToward((wp.x - pos.x) / d, (wp.y - pos.y) / d, step);
      if (before === pos) return;
      left -= step;
    }
    if (m.waypoints.length === 0) stop({ kind: "arrived" });
  };

  /** 定期检查进度：走不动就重算；连续重算失败到上限就停下并提示，不原地抖动。 */
  const checkStuck = (m: Extract<Mode, { kind: "path" }>, dtMs: number): void => {
    sinceCheck += dtMs;
    if (sinceCheck < config.pathing.stuckCheckMs) return;
    const expected = (speedMps * sinceCheck) / 1000;
    const moved = Math.hypot(pos.x - checkPos.x, pos.y - checkPos.y);
    sinceCheck = 0;
    checkPos = pos;
    if (moved >= expected * STUCK_RATIO) {
      replans = 0;
      return;
    }
    replans += 1;
    const again = plan(m.target);
    if (again) m.waypoints = again;
    if (replans >= config.pathing.maxReplans) stop({ kind: "path-failed" });
  };

  return {
    apply(intent) {
      if (intent.kind === "direction") mode = { kind: "direction", dx: intent.dx, dy: intent.dy };
      else if (intent.kind === "stop") stop();
      else startPath({ x: intent.x, y: intent.y });
    },
    tick(dtMs, nowMs) {
      const before = pos;
      const dist = (speedMps * dtMs) / 1000;
      if (mode.kind === "direction") stepToward(mode.dx, mode.dy, dist);
      else if (mode.kind === "path") {
        followPath(mode, dist);
        if (mode.kind === "path") checkStuck(mode, dtMs);
      }
      if (pos !== before) store.predict(SELF_POSITION_KEY, pos, nowMs);
    },
    position: () => pos,
    hasTarget: () => mode.kind === "path",
    setDynamicObstacle(blocked) {
      dynamic = blocked;
    },
  };
}
