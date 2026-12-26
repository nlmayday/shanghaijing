// @vitest-environment jsdom
import { describe, expect, it, vi } from "vitest";
import { bindDom, type CombatBindings, type CombatKeyset } from "./bind-dom";
import { createJoystick } from "./joystick";
import { createMoveInput, type MoveIntent } from "./move-input";

function setup(pick: bigint | null, clickMove = true, recallKey?: (code: string) => boolean) {
  const host = document.createElement("div");
  host.setPointerCapture = vi.fn();
  document.body.append(host);
  const intents: MoveIntent[] = [];
  const calls: string[] = [];
  let keyset: CombatKeyset = { attack: ["Space"], skills: ["Digit1", "Digit2", "Digit3"], cycle: ["Tab"] };
  const combat: CombatBindings = {
    pick: () => pick,
    clickEntity: (id) => calls.push(`click:${id}`),
    attackKey: () => calls.push("attack"),
    keys: () => keyset,
    skillKey: (index, pointer) => calls.push(`skill:${index}:${pointer === null ? "none" : `${pointer.x},${pointer.y}`}`),
    cancelTarget: () => calls.push("cancel"),
    cancelKeys: ["Escape"],
    directMove: () => calls.push("direct"),
    directMoveEnd: () => calls.push("direct-end"),
    rightCast: (pointer) => calls.push(`right:${pointer.x},${pointer.y}`),
    hover: (id) => calls.push(`hover:${id === null ? "none" : id}`),
    clickMove: () => clickMove,
    cycleTarget: () => calls.push("cycle"),
    ...(recallKey === undefined ? {} : { recallKey }),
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
  const setKeys = (k: CombatKeyset): void => {
    keyset = k;
  };
  return { setKeys, host, intents, calls, unbind, mouse };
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

  it("设置里关掉“左键点地移动”：左键点空地不走，点怪照常选中（总指挥 2026-12-02）", () => {
    const ground = setup(null, false);
    ground.mouse("pointerdown", 0);
    expect(ground.intents).toHaveLength(0);
    expect(ground.calls).toEqual([]);
    ground.unbind();
    const monster = setup(7n, false);
    monster.mouse("pointerdown", 0);
    expect(monster.calls).toEqual(["click:7"]);
    monster.unbind();
  });

  it("Tab 切换目标（键位读配置），不让浏览器把焦点移走", () => {
    const s = setup(null);
    const e = new KeyboardEvent("keydown", { code: "Tab", key: "Tab", bubbles: true, cancelable: true });
    window.dispatchEvent(e);
    expect(s.calls).toContain("cycle");
    expect(e.defaultPrevented).toBe(true);
    s.unbind();
  });

  it("Esc 来自窗口或对话框内部时让给它们自己关（不再取消目标、不开系统菜单）", () => {
    const s = setup(null);
    const dialog = document.createElement("div");
    dialog.setAttribute("role", "dialog");
    const inner = document.createElement("button");
    dialog.append(inner);
    document.body.append(dialog);
    inner.dispatchEvent(new KeyboardEvent("keydown", { code: "Escape", key: "Escape", bubbles: true }));
    expect(s.calls).not.toContain("cancel");
    dialog.remove();
    s.unbind();
  });

  it("焦点在界面控件里时 Tab 让给界面（键盘导航），不切换目标", () => {
    const s = setup(null);
    const select = document.createElement("select");
    document.body.append(select);
    const e = new KeyboardEvent("keydown", { code: "Tab", key: "Tab", bubbles: true, cancelable: true });
    select.dispatchEvent(e);
    expect(s.calls).not.toContain("cycle");
    expect(e.defaultPrevented).toBe(false);
    select.remove();
    s.unbind();
  });

  it("右键对鼠标位置放当前技能（PC，P1-C18），不产生移动意图；Esc 取消目标", () => {
    const s = setup(null);
    s.mouse("pointerdown", 2);
    s.mouse("pointerup", 2);
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Escape" }));
    expect(s.calls).toEqual(["right:5,5", "cancel"]);
    expect(s.intents).toHaveLength(0);
    s.unbind();
  });

  it("回城键（P2-C10）：先问回城层，它收下的键（读条中的 Esc）不再取消目标；按住重复与输入框里的按键不算", () => {
    const seen: string[] = [];
    const s = setup(null, true, (code) => {
      seen.push(code);
      return code === "KeyH" || code === "Escape";
    });
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyH" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyH", repeat: true }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Escape" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Space" }));
    const box = document.createElement("input");
    document.body.append(box);
    box.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyH", bubbles: true }));
    expect(seen).toEqual(["KeyH", "Escape", "Space"]);
    expect(s.calls).toEqual(["attack"]);
    box.remove();
    s.unbind();
  });

  it("攻击键与方向键各走各的", () => {
    const s = setup(null);
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Space" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyW" }));
    expect(s.calls).toEqual(["attack", "direct"]);
    s.unbind();
  });

  it("没按键时移动鼠标：报告悬停的实体；移到空处报告 null，相同结果不重复报告", () => {
    const s = setup(7n);
    const move = (): void => {
      s.host.dispatchEvent(Object.assign(new Event("pointermove", { bubbles: true }), { pointerType: "mouse", pointerId: 1, clientX: 9, clientY: 9 }));
    };
    move();
    move();
    expect(s.calls).toEqual(["hover:7"]);
    s.host.dispatchEvent(new Event("pointerleave"));
    expect(s.calls).toEqual(["hover:7", "hover:none"]);
    s.unbind();
  });
});

describe("按住左键持续走（P1-C18）", () => {
  it("鼠标不动也按间隔重新取鼠标下的世界点（镜头跟着角色走，鼠标下的点在变）；松开后停止", () => {
    vi.useFakeTimers();
    try {
      const host = document.createElement("div");
      host.setPointerCapture = vi.fn();
      document.body.append(host);
      const moves: number[] = [];
      let wx = 0;
      const input = { ...createMoveInput({ now: () => 0, emit: () => undefined }), pointerMove: () => moves.push(wx) };
      const unbind = bindDom({
        host,
        input,
        joystick: createJoystick({ zoneWidthRatio: 0.4, deadzoneRatio: 0.15 }, { baseDiameterPx: 100, knobDiameterPx: 40 }),
        toWorld: () => ({ x: (wx += 1), y: 0 }),
        onJoystick: () => undefined,
        holdRepathMs: 100,
      });
      const mouse = (type: string): void => {
        host.dispatchEvent(Object.assign(new Event(type, { bubbles: true }), { pointerType: "mouse", button: 0, pointerId: 1, clientX: 5, clientY: 5 }));
      };
      mouse("pointerdown");
      vi.advanceTimersByTime(350);
      expect(moves.length).toBe(3);
      mouse("pointerup");
      vi.advanceTimersByTime(500);
      expect(moves.length).toBe(3);
      unbind();
    } finally {
      vi.useRealTimers();
    }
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

  it("键位按技能位顺序；别的按键不触发", () => {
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

  it("窗口失焦、页面切到后台、指针锁丢失：都释放按住的移动键并发停止", () => {
    const hidden = vi.spyOn(document, "hidden", "get");
    const triggers: readonly (() => void)[] = [
      () => window.dispatchEvent(new Event("blur")),
      () => {
        hidden.mockReturnValue(true);
        document.dispatchEvent(new Event("visibilitychange"));
        hidden.mockReturnValue(false);
      },
      () => document.dispatchEvent(new Event("pointerlockchange")),
    ];
    for (const trigger of triggers) {
      const s = setup(null);
      key("keydown", "KeyW");
      expect(s.intents.at(-1)?.kind).toBe("direction");
      trigger();
      expect(s.intents.at(-1)?.kind).toBe("stop");
      // 回来后松开的键不会再发一次停止。
      const n = s.intents.length;
      key("keyup", "KeyW");
      expect(s.intents).toHaveLength(n);
      s.unbind();
    }
    hidden.mockRestore();
  });

  it("页面重新可见不算释放", () => {
    const s = setup(null);
    key("keydown", "KeyW");
    const n = s.intents.length;
    document.dispatchEvent(new Event("visibilitychange"));
    expect(s.intents).toHaveLength(n);
    key("keyup", "KeyW");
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

describe("改键（UI-SET-002）：每次按键读当前键位，改了立即生效", () => {
  it("普攻改成 F、技能 1 改成 Z 之后：F 普攻、Z 放技能 1，原来的 Space 与 1 不再响应", () => {
    const h = setup(null);
    h.setKeys({ attack: ["KeyF"], skills: ["KeyZ", "Digit2", "Digit3"], cycle: ["Tab"] });
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyF" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyZ" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Space" }));
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Digit1" }));
    expect(h.calls.filter((c) => c === "attack" || c.startsWith("skill:"))).toEqual(["attack", "skill:0:none"]);
    h.unbind();
  });
});


// 方向键躲技能（总指挥 2026-12-26）：方向键全部松开才报一次 direct-end（调用方据此恢复自动攻击）；只松一个不报；失焦释放也报。
describe("方向键松开", () => {
  const key = (type: "keydown" | "keyup", code: string) => window.dispatchEvent(new KeyboardEvent(type, { code, key: code, bubbles: true, cancelable: true }));

  it("两个方向键都松开才报一次", () => {
    const s = setup(null);
    key("keydown", "KeyW");
    key("keydown", "KeyD");
    key("keyup", "KeyW");
    expect(s.calls.filter((c) => c === "direct-end")).toHaveLength(0);
    key("keyup", "KeyD");
    expect(s.calls.filter((c) => c === "direct-end")).toHaveLength(1);
    s.unbind();
  });

  it("没按方向键时松开别的键不报；失焦时还按着方向键也报", () => {
    const s = setup(null);
    key("keyup", "KeyQ");
    expect(s.calls).not.toContain("direct-end");
    key("keydown", "KeyA");
    window.dispatchEvent(new Event("blur"));
    expect(s.calls.filter((c) => c === "direct-end")).toHaveLength(1);
    s.unbind();
  });
});
