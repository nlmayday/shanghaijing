import { describe, expect, it } from "vitest";
import { createAuthoritativeStore } from "../../state/store";
import { parseWhiteboxMap } from "../map";
import { buildNavGrid } from "./navgrid";
import { createMover, type MoverNotice } from "./mover";

// 20×20 的小图，中间一堵南北向的墙（x 9–11，y 0–16），北边留口。
const MAP = parseWhiteboxMap({
  id: "t",
  unit: "m",
  bounds: { width: 20, height: 20 },
  spawn: { x: 2, y: 2 },
  blockers: [
    { id: "wall", polygon: [[9, 0], [11, 0], [11, 16], [9, 16]] },
    { id: "box", polygon: [[14, 14], [18, 14], [18, 18], [14, 18]] },
  ],
  zones: [],
  landmarks: [],
});
const CFG = { moveSpeedMmPerS: 5000, pathing: { cellSizeM: 1, maxReplans: 3, stuckCheckMs: 250, arriveRadiusM: 0.2 } };

function setup() {
  const store = createAuthoritativeStore<{ x: number; y: number }, { x: number; y: number }>();
  store.applyServer({ x: 2, y: 2 }, 1);
  const notices: MoverNotice[] = [];
  const mover = createMover({ map: MAP, nav: buildNavGrid(MAP, CFG.pathing.cellSizeM), config: CFG, store, notify: (n) => notices.push(n) });
  const run = (ms: number, step = 50) => {
    for (let t = 0; t < ms; t += step) mover.tick(step, t);
  };
  const pos = () => mover.position();
  return { store, mover, notices, run, pos };
}

describe("本地预测移动", () => {
  it("按方向移动，速度取假数据配置", () => {
    const { mover, run, pos } = setup();
    mover.apply({ kind: "direction", dx: 0, dy: 1, at: 0 });
    run(1000);
    expect(pos().x).toBeCloseTo(2);
    expect(pos().y).toBeCloseTo(7);
  });

  it("预测位置写进状态层并标注为本地预测，不改服务端快照", () => {
    const { mover, run, store } = setup();
    mover.apply({ kind: "direction", dx: 1, dy: 0, at: 0 });
    run(200);
    const p = store.get().predictions.get("self.position");
    expect(p?.source).toBe("local-prediction");
    expect(store.get().server?.value).toEqual({ x: 2, y: 2 });
  });

  it("撞墙沿墙滑动，不穿墙", () => {
    const { mover, run, pos } = setup();
    mover.apply({ kind: "direction", dx: Math.SQRT1_2, dy: Math.SQRT1_2, at: 0 });
    run(3000);
    expect(pos().x).toBeLessThanOrEqual(9);
    expect(pos().y).toBeGreaterThan(10);
  });

  it("点地寻路绕过墙到达目标", () => {
    const { mover, run, pos, notices } = setup();
    mover.apply({ kind: "target", x: 16, y: 4, at: 0 });
    run(15000);
    expect(pos().x).toBeCloseTo(16, 0);
    expect(pos().y).toBeCloseTo(4, 0);
    expect(notices).toEqual([{ kind: "arrived" }]);
  });

  it("目标点在阻挡里：立即停止并提示，不移动", () => {
    const { mover, run, pos, notices } = setup();
    mover.apply({ kind: "target", x: 10, y: 5, at: 0 });
    run(1000);
    expect(pos()).toEqual({ x: 2, y: 2 });
    expect(notices).toEqual([{ kind: "unreachable" }]);
  });

  it("目标点在地图外：同样不可达", () => {
    const { mover, notices } = setup();
    mover.apply({ kind: "target", x: -5, y: 5, at: 0 });
    expect(notices).toEqual([{ kind: "unreachable" }]);
  });

  it("连续三次重算失败时停止并提示，角色不原地抖动", () => {
    const { mover, run, pos, notices } = setup();
    mover.apply({ kind: "target", x: 16, y: 4, at: 0 });
    run(100);
    mover.setDynamicObstacle(() => true); // 模拟路被其他单位堵死：之后每次重算都找不到路，原路也走不动
    run(3000);
    expect(notices.at(-1)).toEqual({ kind: "path-failed" });
    expect(notices.filter((n) => n.kind === "path-failed")).toHaveLength(1);
    const stopped = pos();
    run(1000);
    expect(pos()).toEqual(stopped);
    expect(mover.hasTarget()).toBe(false);
  });

  it("停止意图让角色停下", () => {
    const { mover, run, pos } = setup();
    mover.apply({ kind: "direction", dx: 1, dy: 0, at: 0 });
    run(200);
    mover.apply({ kind: "stop", reason: "release", at: 200 });
    const p = pos();
    run(500);
    expect(pos()).toEqual(p);
  });
});
