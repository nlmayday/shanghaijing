// @vitest-environment jsdom
// P2-S07f：走到在等交互的点 2 m 内，技能栏上方出“F 调查”按钮；按交互键或点按钮发交互，被拒提示原因。
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../i18n";
import { errorCopyKey } from "../../i18n/errors";
import { th } from "../../i18n/hud";
import type { InteractCommands, InteractState } from "./interact-commands";
import { WorldInteract, type InteractSource } from "./WorldInteract";

afterEach(cleanup);

const IDLE: InteractState = { pendingMarkerId: null, lastError: null, groups: new Map(), lastReset: null };

function fakeCommands(): InteractCommands & { set(s: InteractState): void } {
  let state: InteractState = IDLE;
  const listeners = new Set<() => void>();
  return {
    get: () => state,
    subscribe: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    interact: vi.fn(),
    clearGroups: vi.fn(),
    dispose: () => undefined,
    set(s) {
      state = s;
      listeners.forEach((l) => l());
    },
  };
}

const source = (near: string | null): InteractSource => ({ near: () => (near === null ? null : { markerId: near, distM: 1 }) });

describe("任务交互按钮", () => {
  it("身边没有在等的交互点：不显示", () => {
    render(<WorldInteract source={source(null)} commands={fakeCommands()} keys={["KeyF"]} onNotice={vi.fn()} />);
    expect(screen.queryByTestId("world-interact")).toBeNull();
  });

  it("有：显示按钮，按交互键或点按钮都发交互；输入框里打字不算", () => {
    const commands = fakeCommands();
    render(<WorldInteract source={source("int_a")} commands={commands} keys={["KeyF"]} onNotice={vi.fn()} />);
    const button = screen.getByTestId("world-interact");
    expect(button.textContent).toContain("F");
    fireEvent.keyDown(window, { code: "KeyF" });
    expect(commands.interact).toHaveBeenLastCalledWith("int_a");
    fireEvent.click(button);
    expect(commands.interact).toHaveBeenCalledTimes(2);
    const input = document.createElement("input");
    document.body.appendChild(input);
    fireEvent.keyDown(input, { code: "KeyF" });
    expect(commands.interact).toHaveBeenCalledTimes(2);
  });

  it("处理中按钮禁用；被拒时提示错误码文案", () => {
    const commands = fakeCommands();
    const onNotice = vi.fn();
    render(<WorldInteract source={source("int_a")} commands={commands} keys={["KeyF"]} onNotice={onNotice} />);
    act(() => commands.set({ ...IDLE, pendingMarkerId: "int_a" }));
    expect(screen.getByTestId("world-interact").getAttribute("aria-disabled")).toBe("true");
    act(() => commands.set({ ...IDLE, lastError: { markerId: "int_a", code: ErrorCode.WORLD_INTERACT_OUT_OF_RANGE } }));
    expect(onNotice).toHaveBeenCalledWith(lookupCopy(errorCopyKey(ErrorCode.WORLD_INTERACT_OUT_OF_RANGE)));
  });

  // P2-A19：顺序错误重置时提示一次（每次重置是新对象）；同一次重置不重复提示。
  it("交互组顺序错误重置：提示一次", () => {
    const commands = fakeCommands();
    const onNotice = vi.fn();
    render(<WorldInteract source={source("int_a")} commands={commands} keys={["KeyF"]} onNotice={onNotice} />);
    const reset = { groupId: "grp", markerId: "int_a" };
    act(() => commands.set({ ...IDLE, lastReset: reset }));
    act(() => commands.set({ ...IDLE, lastReset: reset, pendingMarkerId: "int_a" }));
    expect(onNotice).toHaveBeenCalledTimes(1);
    expect(onNotice).toHaveBeenCalledWith(th("loc.ui.hud.interact.order_reset"));
  });
});
