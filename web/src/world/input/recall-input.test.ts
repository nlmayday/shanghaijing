import { describe, expect, it } from "vitest";
import config from "./combat-config.json";
import { recallKeyIntent } from "./recall-input";

// 总指挥裁决（P2-C10）：回城键占位 H（键位放配置，待 UX 定）；读条期间再按一次回城键或按 Esc 都算取消（移动取消由移动输入发）。
describe("回城快捷键", () => {
  it("键位来自配置，占位是 H", () => {
    expect(config.recallKeys).toEqual(["KeyH"]);
  });

  it("没在读条时按回城键：开始回城", () => {
    expect(recallKeyIntent("KeyH", false)).toBe("start");
  });

  it("读条中再按回城键或按 Esc：取消回城", () => {
    expect(recallKeyIntent("KeyH", true)).toBe("cancel");
    expect(recallKeyIntent("Escape", true)).toBe("cancel");
  });

  it("没在读条时按 Esc 不涉及回城（照常取消目标）；别的键无关", () => {
    expect(recallKeyIntent("Escape", false)).toBeNull();
    expect(recallKeyIntent("KeyW", true)).toBeNull();
  });

  it("改键（UI-SET-002）：传入当前回城键时按它判断，原来的 H 不再算回城；Esc 照常取消", () => {
    expect(recallKeyIntent("KeyG", false, ["KeyG"])).toBe("start");
    expect(recallKeyIntent("KeyH", false, ["KeyG"])).toBeNull();
    expect(recallKeyIntent("Escape", true, ["KeyG"])).toBe("cancel");
  });
});

