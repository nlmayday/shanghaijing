import { describe, expect, it, vi } from "vitest";
import { bindWorldControls, controlsOf, shouldAttackOnSelect, type WorldControlsTarget } from "./world-controls";

// 总指挥裁决（2026-12-02）：账号项里“左键点地移动”是纯客户端行为，现在就接；“选中后自动普攻”暂定为只管 Tab 或目标按钮
// 选中敌人时是否立即普攻，左键点怪不受影响，默认开（总指挥 2026-12-26 手感裁定①）、标“试用”。账号项暂存本地（同步即将开放）。
describe("操作设置交给世界层", () => {
  it("取值：点地移动默认开，选中后自动普攻默认开", () => {
    expect(controlsOf({})).toEqual({ clickMove: true, autoAttackOnSelect: true });
    expect(controlsOf({ click_move: false, auto_attack: true })).toEqual({ clickMove: false, autoAttackOnSelect: true });
  });

  it("绑定时推一遍，之后只推变了的项", () => {
    let values: Record<string, boolean> = {};
    const listeners: (() => void)[] = [];
    const target: WorldControlsTarget = { setClickMove: vi.fn(), setAutoAttackOnSelect: vi.fn() };
    const off = bindWorldControls({ get: () => values, subscribe: (l) => (listeners.push(l), () => undefined) }, target);
    expect(target.setClickMove).toHaveBeenCalledWith(true);
    expect(target.setAutoAttackOnSelect).toHaveBeenCalledWith(true);
    values = { click_move: false };
    for (const l of listeners) l();
    expect(target.setClickMove).toHaveBeenLastCalledWith(false);
    expect(target.setAutoAttackOnSelect).toHaveBeenCalledTimes(1);
    off();
  });

  it("Tab 或目标按钮选中：开关打开且选中的是敌人才立即普攻", () => {
    expect(shouldAttackOnSelect(true, true)).toBe(true);
    expect(shouldAttackOnSelect(false, true)).toBe(false);
    expect(shouldAttackOnSelect(true, false)).toBe(false);
  });
});
