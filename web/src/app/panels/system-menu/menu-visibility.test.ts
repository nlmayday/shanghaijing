import { describe, expect, it } from "vitest";
import { systemMenuShown } from "./menu-visibility";

// 2026-12-08 开发机 e2e（p1 第 16 步）：被顶号时“已在其他设备登录”对话框在 HUD 层，系统菜单的遮罩在更高的模态层，
// 先前按 Esc 打开的菜单盖住了“返回登录”，点不到。会话已失效时系统菜单一律不显示，也不能再打开。
describe("系统菜单何时显示", () => {
  it("打开且会话正常：显示", () => {
    expect(systemMenuShown({ open: true, sessionLost: false })).toBe(true);
  });

  it("会话已失效（被顶号、登录失效、断线不可恢复）：即使先前打开着也不显示", () => {
    expect(systemMenuShown({ open: true, sessionLost: true })).toBe(false);
  });

  it("没打开：不显示", () => {
    expect(systemMenuShown({ open: false, sessionLost: false })).toBe(false);
  });
});
