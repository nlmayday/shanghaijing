import { describe, expect, it } from "vitest";
import { testDisplayOf } from "../testing/skill-displays";
import { hudCastAim, keyboardAim, previewGeometry, toWorldAim } from "./skill-aim";

describe("技能指向换算", () => {
  it("点按没有拖拽：方向为空，比例 0", () => {
    expect(toWorldAim({ kind: "quick" })).toEqual({ dir: null, fraction: 0 });
  });

  it("拖拽：屏幕向量换成世界单位方向，比例原样带上", () => {
    const a = toWorldAim({ kind: "drag", dxPx: 0, dyPx: -50, lengthPx: 50, fraction: 0.5 });
    expect(a.fraction).toBe(0.5);
    expect(Math.hypot(a.dir!.x, a.dir!.y)).toBeCloseTo(1, 9);
    expect(a.dir!.x).toBeCloseTo(a.dir!.y, 9);
  });

  it("键盘（鼠标指向）：指向点换成方向与比例；比例按施放距离折算并封顶 1", () => {
    const near = keyboardAim({ x: 12, y: 6 }, { x: 10, y: 6 }, 5);
    expect(near.dir).toEqual({ x: 1, y: 0 });
    expect(near.fraction).toBeCloseTo(0.4, 9);
    expect(keyboardAim({ x: 40, y: 6 }, { x: 10, y: 6 }, 5).fraction).toBe(1);
  });

  it("键盘没有鼠标位置，或鼠标正好在自己脚下：不指向", () => {
    expect(keyboardAim(null, { x: 1, y: 1 }, 5)).toEqual({ dir: null, fraction: 0 });
    expect(keyboardAim({ x: 1, y: 1 }, { x: 1, y: 1 }, 5)).toEqual({ dir: null, fraction: 0 });
  });

  it("预览：扇形技能画在自己脚下，朝拖拽方向，尺寸取技能数据", () => {
    const g = previewGeometry(testDisplayOf("qmj_a1"), { x: 10, y: 20 }, { dir: { x: 0, y: 1 }, fraction: 1 })!;
    expect(g.closed).toBe(true);
    expect(g.points[0]).toEqual({ x: 10, y: 20 });
  });

  it("预览：落点技能的圆画在 自己 + 方向 × 距离 × 比例 处", () => {
    const g = previewGeometry(testDisplayOf("qmj_q2"), { x: 10, y: 20 }, { dir: { x: 1, y: 0 }, fraction: 0.5 })!;
    const cx = g.points.reduce((s, p) => s + p.x, 0) / g.points.length;
    const cy = g.points.reduce((s, p) => s + p.y, 0) / g.points.length;
    expect(cx).toBeCloseTo(12.5, 6);
    expect(cy).toBeCloseTo(20, 6);
  });

  it("预览：单体技能没有预览；没有方向时不画", () => {
    expect(previewGeometry(testDisplayOf("qmj_s2"), { x: 0, y: 0 }, { dir: { x: 1, y: 0 }, fraction: 1 })).toBeNull();
    expect(previewGeometry(testDisplayOf("qmj_a1"), { x: 0, y: 0 }, { dir: null, fraction: 0 })).toBeNull();
  });
});

describe("点技能图标释放（快速释放）也朝鼠标（2026-12-15 用户试玩：破军斩没法往身后放）", () => {
  const origin = { x: 10, y: 10 };
  it("快速释放：有鼠标在画面上的地面点时，方向从自己指向鼠标，鼠标在身后就朝身后", () => {
    const aim = hudCastAim({ kind: "quick" }, { x: 7, y: 10 }, origin, 2.5);
    expect(aim.dir).toEqual({ x: -1, y: 0 });
    expect(aim.fraction).toBe(1);
  });
  it("快速释放：没有鼠标位置时不带方向（由施放逻辑退回朝目标或朝向）", () => {
    expect(hudCastAim({ kind: "quick" }, null, origin, 2.5)).toEqual({ dir: null, fraction: 0 });
  });
  it("拖拽释放仍按拖拽方向，不看鼠标地面点", () => {
    expect(hudCastAim({ kind: "drag", dxPx: 10, dyPx: 0, lengthPx: 10, fraction: 0.5 }, { x: 0, y: 0 }, origin, 2.5)).toEqual(toWorldAim({ kind: "drag", dxPx: 10, dyPx: 0, lengthPx: 10, fraction: 0.5 }));
  });
});
