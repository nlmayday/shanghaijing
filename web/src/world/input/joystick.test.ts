import { describe, expect, it } from "vitest";
import { createJoystick } from "./joystick";

// 04_ux/02 §9：屏幕左侧 40% 内按下处生成；底盘 120、摇杆头 56；死区为底盘半径的 15%（9px）
const sizes = (scale = 1) => ({ baseDiameterPx: 120 * scale, knobDiameterPx: 56 * scale });
const CFG = { zoneWidthRatio: 0.4, deadzoneRatio: 0.15 };

describe("触控摇杆", () => {
  it("在屏幕左侧规定宽度内按下处生成，右侧不生成", () => {
    const js = createJoystick(CFG, sizes());
    expect(js.press(1, 400, 300, 844)).toBe(false);
    expect(js.press(1, 300, 300, 844)).toBe(true);
    expect(js.state()).toMatchObject({ active: true, originX: 300, originY: 300 });
  });

  it("位移小于死区时不产生移动意图", () => {
    const js = createJoystick(CFG, sizes());
    js.press(1, 100, 200, 844);
    js.move(1, 108, 200);
    expect(js.state().direction).toBeNull();
    js.move(1, 110, 200);
    expect(js.state().direction).toEqual({ x: 1, y: 0 });
  });

  it("手指拖出底盘后摇杆头贴边，方向继续有效", () => {
    const js = createJoystick(CFG, sizes());
    js.press(1, 100, 200, 844);
    js.move(1, 100, 500);
    const s = js.state();
    expect(s.direction).toEqual({ x: 0, y: 1 });
    expect(s.knobX).toBe(0);
    expect(s.knobY).toBe(60);
  });

  it("其他手指不影响摇杆；松手后消失", () => {
    const js = createJoystick(CFG, sizes());
    js.press(1, 100, 200, 844);
    js.move(2, 300, 300);
    expect(js.state()).toMatchObject({ knobX: 0, knobY: 0 });
    js.release(2);
    expect(js.state().active).toBe(true);
    js.release(1);
    expect(js.state()).toMatchObject({ active: false, direction: null });
  });

  it("尺寸随界面缩放等比变化：死区与底盘半径一起放大", () => {
    const js = createJoystick(CFG, sizes(1.5));
    js.press(1, 100, 200, 1280);
    js.move(1, 113, 200);
    expect(js.state().direction).toBeNull();
    js.move(1, 114, 200);
    expect(js.state().direction).not.toBeNull();
    js.move(1, 400, 200);
    expect(js.state().knobX).toBe(90);
    expect(js.geometry()).toEqual({ baseRadiusPx: 90, knobRadiusPx: 42, deadzonePx: 13.5 });
  });
});
