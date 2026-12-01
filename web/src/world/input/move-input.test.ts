import { describe, expect, it } from "vitest";
import { createMoveInput, screenDirToWorld, type MoveIntent } from "./move-input";

function setup() {
  const intents: MoveIntent[] = [];
  let now = 1000;
  const input = createMoveInput({ now: () => now, emit: (i) => intents.push(i) });
  return { input, intents, tick: (ms: number) => (now += ms) };
}

describe("屏幕方向到世界方向", () => {
  it("屏幕正上方是东北，正右方是东南", () => {
    const up = screenDirToWorld({ x: 0, y: -1 });
    expect(up.x).toBeCloseTo(Math.SQRT1_2);
    expect(up.y).toBeCloseTo(Math.SQRT1_2);
    const right = screenDirToWorld({ x: 1, y: 0 });
    expect(right.x).toBeCloseTo(Math.SQRT1_2);
    expect(right.y).toBeCloseTo(-Math.SQRT1_2);
  });
});

describe("PC 点地", () => {
  it("左键点地发起寻路，按住左键持续更新目标点", () => {
    const { input, intents, tick } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    tick(16);
    input.pointerMove({ x: 12, y: 22 });
    input.pointerUp("left");
    input.pointerMove({ x: 50, y: 50 }); // 松开后移动不再更新
    expect(intents).toEqual([
      { kind: "target", x: 10, y: 20, at: 1000 },
      { kind: "target", x: 12, y: 22, at: 1016 },
    ]);
  });

  it("按住时目标点变化不到 holdRetargetMinM 不重发（避免每次鼠标事件都重算寻路）", () => {
    const { input, intents } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    input.pointerMove({ x: 10.1, y: 20.1 });
    input.pointerMove({ x: 10.2, y: 20 });
    input.pointerMove({ x: 11, y: 20 });
    expect(intents.map((i) => (i.kind === "target" ? i.x : null))).toEqual([10, 11]);
  });

  it("按住期间到达目标（clearTarget）后仍在按住：鼠标下的新点照样发出，角色继续走", () => {
    const { input, intents } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    input.clearTarget();
    input.pointerMove({ x: 14, y: 20 });
    expect(intents.map((i) => (i.kind === "target" ? i.x : null))).toEqual([10, 14]);
  });

  it("右键点地只取消当前目标，不移动", () => {
    const { input, intents } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    input.pointerUp("left");
    input.pointerDown("right", { x: 99, y: 99 });
    expect(intents.at(-1)).toEqual({ kind: "stop", reason: "cancel", at: 1000 });
    expect(intents.filter((i) => i.kind === "target")).toHaveLength(1);
  });

  it("没有目标时右键什么也不发", () => {
    const { input, intents } = setup();
    input.pointerDown("right", { x: 1, y: 1 });
    expect(intents).toEqual([]);
  });
});

describe("直接移动输入", () => {
  it("方向键立即取消点地寻路，并发出方向意图", () => {
    const { input, intents } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    input.pointerUp("left");
    input.keyDown("KeyW");
    const last = intents.at(-1);
    expect(last?.kind).toBe("direction");
    if (last?.kind !== "direction") return;
    expect(last.dx).toBeCloseTo(Math.SQRT1_2);
    expect(last.dy).toBeCloseTo(Math.SQRT1_2);
    expect(input.hasTarget()).toBe(false);
  });

  it("摇杆位移同样取消点地寻路", () => {
    const { input } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    input.pointerUp("left");
    input.joystick({ x: 1, y: 0 });
    expect(input.hasTarget()).toBe(false);
  });

  it("按住左键点地时按方向键：方向键优先，松手前的拖动也不再改目标", () => {
    const { input, intents } = setup();
    input.pointerDown("left", { x: 10, y: 20 });
    input.keyDown("KeyD");
    input.pointerMove({ x: 30, y: 30 });
    expect(intents.filter((i) => i.kind === "target")).toHaveLength(1);
  });

  it("松开全部方向键发出停止", () => {
    const { input, intents } = setup();
    input.keyDown("ArrowLeft");
    input.keyDown("ArrowUp");
    input.keyUp("ArrowLeft");
    input.keyUp("ArrowUp");
    expect(intents.at(-1)).toEqual({ kind: "stop", reason: "release", at: 1000 });
  });

  it("相反方向键抵消为停止", () => {
    const { input, intents } = setup();
    input.keyDown("KeyA");
    input.keyDown("KeyD");
    expect(intents.at(-1)?.kind).toBe("stop");
  });

  it("同一方向不重复发意图", () => {
    const { input, intents } = setup();
    input.joystick({ x: 1, y: 0 });
    input.joystick({ x: 1, y: 0 });
    expect(intents).toHaveLength(1);
  });

  it("全部释放（失焦）：清空按住的键并发一次停止；之后松键不再发意图", () => {
    const { input, intents } = setup();
    input.keyDown("KeyW");
    input.keyDown("KeyA");
    const n = intents.length;
    input.releaseAll();
    expect(intents.slice(n)).toEqual([{ kind: "stop", reason: "lost-focus", at: 1000 }]);
    input.keyUp("KeyW");
    input.keyUp("KeyA");
    expect(intents).toHaveLength(n + 1);
    // 重新按下照常起步。
    input.keyDown("KeyD");
    expect(intents.at(-1)?.kind).toBe("direction");
  });

  it("全部释放：按住左键走（点地目标）也停下，之后的鼠标移动不再改目标", () => {
    const { input, intents } = setup();
    input.pointerDown("left", { x: 5, y: 5 });
    input.releaseAll();
    expect(intents.at(-1)).toMatchObject({ kind: "stop" });
    const n = intents.length;
    input.pointerMove({ x: 20, y: 20 });
    expect(intents).toHaveLength(n);
    expect(input.hasTarget()).toBe(false);
  });

  it("全部释放：本来就没在动时不发意图", () => {
    const { input, intents } = setup();
    input.releaseAll();
    expect(intents).toEqual([]);
  });

  it("意图只有方向或目标点与时间戳，不含位置结果", () => {
    const { input, intents } = setup();
    input.joystick({ x: 0, y: -1 });
    expect(Object.keys(intents[0] ?? {}).sort()).toEqual(["at", "dx", "dy", "kind"]);
  });
});
