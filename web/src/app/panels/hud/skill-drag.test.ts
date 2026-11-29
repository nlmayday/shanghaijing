import { describe, expect, it } from "vitest";
import { createDragTracker } from "./skill-drag";

const CFG = { thresholdPx: 24 };

describe("技能键拖拽（04_ux/02 §9）", () => {
  it("没拖出 24 像素：松手是点按", () => {
    const d = createDragTracker(CFG);
    d.down(100, 100);
    expect(d.move(120, 100, false)).toBe("press");
    expect(d.move(124, 100, false)).toBe("press");
    expect(d.up()).toEqual({ kind: "tap" });
  });

  it("拖出超过 24 像素进入指向，松手提交带方向向量的意图", () => {
    const d = createDragTracker(CFG);
    d.down(100, 100);
    expect(d.move(100, 124.5, false)).toBe("aiming");
    expect(d.active()).toBe(true);
    d.move(100, 160, false);
    expect(d.up()).toEqual({ kind: "aim", dxPx: 0, dyPx: 60, lengthPx: 60 });
    expect(d.active()).toBe(false);
  });

  it("指向后手指拖回起点附近仍算指向（不会退回点按）", () => {
    const d = createDragTracker(CFG);
    d.down(0, 0);
    d.move(40, 0, false);
    expect(d.move(3, 0, false)).toBe("aiming");
    expect(d.up().kind).toBe("aim");
  });

  it("拖入取消区松手：取消，不是提交", () => {
    const d = createDragTracker(CFG);
    d.down(0, 0);
    d.move(0, -80, false);
    expect(d.move(0, -120, true)).toBe("cancel");
    expect(d.up()).toEqual({ kind: "cancel" });
  });

  it("拖入取消区又拖出来，松手按指向提交", () => {
    const d = createDragTracker(CFG);
    d.down(0, 0);
    d.move(0, -80, true);
    expect(d.move(50, 0, false)).toBe("aiming");
    expect(d.up().kind).toBe("aim");
  });

  it("没按下时松手是点按的空操作，不产生指向", () => {
    const d = createDragTracker(CFG);
    expect(d.up()).toEqual({ kind: "tap" });
  });
});
