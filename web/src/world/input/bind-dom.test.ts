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
