// 把浏览器事件接到输入层：鼠标点地（PC）、触控摇杆（手机）、键盘方向。只转发，不做判定。
import type { Joystick, JoystickState } from "./joystick";
import { isMoveKey, type MoveInput, type Vec } from "./move-input";

export interface DomBindings {
  readonly host: HTMLElement;
  readonly input: MoveInput;
  readonly joystick: Joystick;
  /** 窗口像素 → 世界米坐标（地面）。 */
  readonly toWorld: (clientX: number, clientY: number) => Vec;
  readonly onJoystick: (state: JoystickState) => void;
}

export function bindDom({ host, input, joystick, toWorld, onJoystick }: DomBindings): () => void {
  let mouseLeft = false;

  const down = (e: PointerEvent): void => {
    if (e.pointerType === "mouse") {
      if (e.button === 0) {
        mouseLeft = true;
        host.setPointerCapture(e.pointerId);
        input.pointerDown("left", toWorld(e.clientX, e.clientY));
      } else if (e.button === 2) input.pointerDown("right", toWorld(e.clientX, e.clientY));
      return;
    }
    const rect = host.getBoundingClientRect();
    if (joystick.press(e.pointerId, e.clientX - rect.left, e.clientY - rect.top, rect.width)) {
      host.setPointerCapture(e.pointerId);
      onJoystick(joystick.state());
    }
  };

  const move = (e: PointerEvent): void => {
    if (e.pointerType === "mouse") {
      if (mouseLeft) input.pointerMove(toWorld(e.clientX, e.clientY));
      return;
    }
    const rect = host.getBoundingClientRect();
    joystick.move(e.pointerId, e.clientX - rect.left, e.clientY - rect.top);
    const s = joystick.state();
    if (s.active) {
      input.joystick(s.direction);
      onJoystick(s);
    }
  };

  const up = (e: PointerEvent): void => {
    if (e.pointerType === "mouse") {
      if (e.button === 0) mouseLeft = false;
      input.pointerUp(e.button === 2 ? "right" : "left");
      return;
    }
    const wasActive = joystick.state().active;
    joystick.release(e.pointerId);
    if (wasActive && !joystick.state().active) {
      input.joystick(null);
      onJoystick(joystick.state());
    }
  };

  const key = (e: KeyboardEvent): void => {
    if (e.repeat || !isMoveKey(e.code)) return;
    e.preventDefault();
    if (e.type === "keydown") input.keyDown(e.code);
    else input.keyUp(e.code);
  };

  const noMenu = (e: Event): void => e.preventDefault();

  host.addEventListener("pointerdown", down);
  host.addEventListener("pointermove", move);
  host.addEventListener("pointerup", up);
  host.addEventListener("pointercancel", up);
  host.addEventListener("contextmenu", noMenu);
  window.addEventListener("keydown", key);
  window.addEventListener("keyup", key);
  return () => {
    host.removeEventListener("pointerdown", down);
    host.removeEventListener("pointermove", move);
    host.removeEventListener("pointerup", up);
    host.removeEventListener("pointercancel", up);
    host.removeEventListener("contextmenu", noMenu);
    window.removeEventListener("keydown", key);
    window.removeEventListener("keyup", key);
  };
}
