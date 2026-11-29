// @vitest-environment jsdom
import { describe, expect, it, vi } from "vitest";
import { bindDom, type CombatBindings } from "./bind-dom";
import { createJoystick } from "./joystick";
import { createMoveInput, type MoveIntent } from "./move-input";

function setup(pick: bigint | null) {
  const host = document.createElement("div");
  host.setPointerCapture = vi.fn();
  document.body.append(host);
  const intents: MoveIntent[] = [];
  const calls: string[] = [];
  const combat: CombatBindings = {
    pick: () => pick,
    attackKeys: ["Space"],
    clickEntity: (id) => calls.push(`click:${id}`),
    attackKey: () => calls.push("attack"),
    skillKeys: ["Digit1", "Digit2", "Digit3"],
    skillKey: (index, pointer) => calls.push(`skill:${index}:${pointer === null ? "none" : `${pointer.x},${pointer.y}`}`),
    cancelTarget: () => calls.push("cancel"),
    directMove: () => calls.push("direct"),
  };
  const input = createMoveInput({ now: () => 0, emit: (i) => intents.push(i) });
  const unbind = bindDom({
    host,
    input,
    joystick: createJoystick({ zoneWidthRatio: 0.4, deadzoneRatio: 0.15 }, { baseDiameterPx: 100, knobDiameterPx: 40 }),
    toWorld: () => ({ x: 1, y: 2 }),
    onJoystick: () => undefined,
    combat,
  });
  const mouse = (type: string, button: number): void => {
    host.dispatchEvent(Object.assign(new Event(type, { bubbles: true }), { pointerType: "mouse", button, pointerId: 1, clientX: 5, clientY: 5 }));
  };
  return { host, intents, calls, unbind, mouse };
}

describe("DOM 输入接选怪", () => {
  it("左键点到实体只选中，不产生移动意图", () => {
    const s = setup(7n);
    s.mouse("pointerdown", 0);
    expect(s.calls).toEqual(["click:7"]);
    expect(s.intents).toHaveLength(0);
    s.unbind();
  });

  it("左键点空地是直接移动：取消追击并发起点地", () => {
    const s = setup(null);
    s.mouse("pointerdown", 0);
    expect(s.calls).toEqual(["direct"]);
    expect(s.intents).toHaveLength(1);
    s.unbind();
  });

  it("右键取消目标；攻击键与方向键各走各的", () => {
    const s = setup(null);
    s.mouse("pointerdown", 2);
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Space" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyW" }));
    expect(s.calls).toEqual(["cancel", "attack", "direct"]);
    s.unbind();
  });
});

describe("DOM 输入接技能快捷键（一次输入一次意图）", () => {
  const key = (type: "keydown" | "keyup", code: string, repeat = false): KeyboardEvent => {
    const e = new KeyboardEvent(type, { code, repeat, cancelable: true });
    window.dispatchEvent(e);
    return e;
  };

  it("按下一次只发一次意图，按住的重复事件和松开都不发", () => {
    const s = setup(null);
    key("keydown", "Digit2");
    key("keydown", "Digit2", true);
    key("keydown", "Digit2", true);
    key("keyup", "Digit2");
    expect(s.calls).toEqual(["skill:1:none"]);
    s.unbind();
  });

  it("三个键对应三个技能位；别的按键不触发", () => {
    const s = setup(null);
    key("keydown", "Digit1");
    key("keydown", "Digit3");
    key("keydown", "Digit9");
    expect(s.calls).toEqual(["skill:0:none", "skill:2:none"]);
    s.unbind();
  });

  it("鼠标指向：带上鼠标最后的位置，供方向与落点类技能指向", () => {
    const s = setup(null);
    s.host.dispatchEvent(Object.assign(new Event("pointermove", { bubbles: true }), { pointerType: "mouse", pointerId: 1, clientX: 40, clientY: 50 }));
    key("keydown", "Digit1");
    expect(s.calls).toEqual(["skill:0:40,50"]);
    s.unbind();
  });

  it("技能键拦截默认行为，解绑后不再响应", () => {
    const s = setup(null);
    expect(key("keydown", "Digit1").defaultPrevented).toBe(true);
    s.unbind();
    key("keydown", "Digit1");
    expect(s.calls).toEqual(["skill:0:none"]);
  });
});

